// Copyright 2026 Codnect
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package logy

import (
	"context"
	"io"
	"log"
	"log/slog"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// SetDefault routes Go's default log/slog logger and standard log package
// through logy. Each record is sent to the logger of the package that made
// the call, so package-level settings, handlers and caller options apply.
func SetDefault() {
	// slog.SetDefault redirects the standard log package to slog's own
	// writer, which only captures the caller when Lshortfile or Llongfile
	// is set. Replacing it with logWriter ensures caller resolution always
	// works so log.Print calls match their calling package's logger.
	slog.SetDefault(slog.New(&slogHandler{}))
	log.SetOutput(logWriter{})
}

// boundAttr pairs a pre-attached slog attribute with the dotted group prefix
// that was active when WithAttrs was called.
type boundAttr struct {
	prefix string
	attr   slog.Attr
}

// slogHandler implements slog.Handler by forwarding records to the logy
// logger of the calling package.
type slogHandler struct {
	attrs       []boundAttr
	groupPrefix string
}

var _ slog.Handler = (*slogHandler)(nil)

// Enabled reports whether the calling package's logger accepts level.
// A single atomic check against maxLevel rejects disabled records before
// inspecting the call stack.
func (h *slogHandler) Enabled(_ context.Context, level slog.Level) bool {
	target := slogLevel(level)
	if int32(target) > maxLevel.Load() {
		return false
	}

	caller := externalCallerFrame(1)
	return target <= loggerForFunction(caller.Function).Level()
}

// Handle converts r into a logy Record and dispatches it to the calling
// package's logger.
func (h *slogHandler) Handle(ctx context.Context, r slog.Record) error {
	var frame runtime.Frame
	if r.PC != 0 {
		frame, _ = runtime.CallersFrames([]uintptr{r.PC}).Next()
	}

	level := slogLevel(r.Level)
	logger, activeHandlers, ok := resolveExternalTarget(frame, level)
	if !ok {
		return nil
	}

	msg, cause := h.formatMessage(r)
	return dispatchExternal(ctx, logger, activeHandlers, r.Time, level, msg, cause, frame)
}

// WithAttrs returns a copy of h with attrs bound under the current group prefix.
func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}

	bound := make([]boundAttr, len(h.attrs), len(h.attrs)+len(attrs))
	copy(bound, h.attrs)
	for _, attr := range attrs {
		bound = append(bound, boundAttr{prefix: h.groupPrefix, attr: attr})
	}

	return &slogHandler{
		attrs:       bound,
		groupPrefix: h.groupPrefix,
	}
}

// WithGroup returns a copy of h that prefixes subsequent attributes with name.
func (h *slogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	return &slogHandler{
		attrs:       h.attrs,
		groupPrefix: h.groupPrefix + name + ".",
	}
}

// formatMessage appends handler and record attributes to r.Message as
// key=value pairs. The first error attribute is extracted as the record cause.
func (h *slogHandler) formatMessage(r slog.Record) (string, error) {
	if len(h.attrs) == 0 && r.NumAttrs() == 0 {
		return r.Message, nil
	}

	buf := newBuffer()
	defer buf.Free()

	buf.AppendString(r.Message)

	var cause error
	for _, item := range h.attrs {
		appendSlogAttr(buf, &cause, item.prefix, item.attr)
	}
	r.Attrs(func(attr slog.Attr) bool {
		appendSlogAttr(buf, &cause, h.groupPrefix, attr)
		return true
	})

	return buf.String(), cause
}

// appendSlogAttr formats attr into buf under prefix, or captures it in cause
// if it is the first error attribute seen.
func appendSlogAttr(buf *buffer, cause *error, prefix string, attr slog.Attr) {
	attr.Value = attr.Value.Resolve()
	if attr.Equal(slog.Attr{}) {
		return
	}

	if attr.Value.Kind() == slog.KindGroup {
		members := attr.Value.Group()
		if len(members) == 0 {
			return
		}

		nextPrefix := prefix
		if attr.Key != "" {
			nextPrefix += attr.Key + "."
		}
		for _, member := range members {
			appendSlogAttr(buf, cause, nextPrefix, member)
		}
		return
	}

	if *cause == nil && attr.Value.Kind() == slog.KindAny {
		if err, ok := attr.Value.Any().(error); ok {
			*cause = err
			return
		}
	}

	if buf.Len() > 0 {
		buf.AppendByte(' ')
	}
	buf.AppendString(prefix)
	buf.AppendString(attr.Key)
	buf.AppendByte('=')
	buf.AppendString(quoteIfNeeded(attrValueText(attr.Value)))
}

// slogLevel maps a slog.Level to the closest logy Level.
func slogLevel(level slog.Level) Level {
	switch {
	case level < slog.LevelDebug:
		return LevelTrace
	case level < slog.LevelInfo:
		return LevelDebug
	case level < slog.LevelWarn:
		return LevelInfo
	case level < slog.LevelError:
		return LevelWarn
	default:
		return LevelError
	}
}

// attrValueText formats a resolved, non-group slog.Value as text.
// Values of kind Any use buffer.AppendAny so Stringer, TextMarshaler, []byte,
// and panicking methods behave consistently with logy message arguments.
func attrValueText(value slog.Value) string {
	if value.Kind() != slog.KindAny {
		return value.String()
	}

	buf := newBuffer()
	defer buf.Free()

	buf.AppendAny(value.Any())
	return buf.String()
}

// quoteIfNeeded quotes s when it is empty or contains whitespace, quotes, '='
// or non-printable runes.
func quoteIfNeeded(s string) string {
	if s == "" {
		return `""`
	}

	for _, r := range s {
		if unicode.IsSpace(r) || r == '"' || r == '=' || !unicode.IsPrint(r) {
			return strconv.Quote(s)
		}
	}

	return s
}

// --- standard log package bridge ---

// logWriter forwards standard log.Logger output to the calling package's logger.
type logWriter struct{}

var _ io.Writer = logWriter{}

// Write logs p at LevelInfo using the first caller outside the log package.
func (logWriter) Write(p []byte) (int, error) {
	if int32(LevelInfo) > maxLevel.Load() {
		return len(p), nil
	}

	frame := externalCallerFrame(1)
	logger, activeHandlers, ok := resolveExternalTarget(frame, LevelInfo)
	if !ok {
		return len(p), nil
	}

	msg := strings.TrimSuffix(string(p), "\n")
	return len(p), dispatchExternal(context.Background(), logger, activeHandlers, time.Now(), LevelInfo, msg, nil, frame)
}

// --- shared external dispatch helpers ---

// resolveExternalTarget looks up the logger for frame and reports whether it
// accepts records at level and has active handlers.
func resolveExternalTarget(frame runtime.Frame, level Level) (*Logger, handlerList, bool) {
	logger := loggerForFunction(frame.Function)
	if level > logger.Level() {
		return nil, nil, false
	}

	activeHandlers := logger.activeHandlers()
	if len(activeHandlers) == 0 {
		return nil, nil, false
	}

	return logger, activeHandlers, true
}

// dispatchExternal builds a Record for an external (slog or log) call,
// attaching caller information and a stack trace when required.
func dispatchExternal(
	ctx context.Context,
	logger *Logger,
	activeHandlers handlerList,
	t time.Time,
	level Level,
	msg string,
	cause error,
	frame runtime.Frame,
) error {
	if t.IsZero() {
		t = time.Now()
	}

	record := Record{
		Time:    t,
		Level:   level,
		Message: msg,
		Logger:  logger.name,
		Error:   cause,
	}

	if frame.PC != 0 {
		if logger.shouldContainCaller() {
			record.Caller = Caller{
				defined:  true,
				function: frame.Function,
				file:     frame.File,
				line:     frame.Line,
			}
		}

		if cause != nil {
			record.StackTrace = stackTraceFrom(frame)
		}
	}

	return dispatch(ctx, activeHandlers, record)
}

// externalCallerFrame returns the first stack frame outside log and log/slog.
// skip is the number of frames to skip above externalCallerFrame itself.
func externalCallerFrame(skip int) runtime.Frame {
	var pcs [16]uintptr
	// Skip runtime.Callers, externalCallerFrame, and caller-requested frames.
	n := runtime.Callers(skip+2, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])

	for {
		frame, more := frames.Next()
		if pkg := packageOf(frame.Function); pkg != "log/slog" && pkg != "log" {
			return frame
		}

		if !more {
			return runtime.Frame{}
		}
	}
}

// stackTraceFrom formats the current call stack starting at start.
// It returns an empty string if start is not found on the stack.
func stackTraceFrom(start runtime.Frame) string {
	stack := captureStacktrace(1, stackTraceFull)
	defer stack.free()

	buf := newBuffer()
	defer buf.Free()

	found := false
	index := 0

	for more := true; more; {
		var frame runtime.Frame
		frame, more = stack.next()

		if !found {
			if frame.Function != start.Function || frame.Line != start.Line || frame.File != start.File {
				continue
			}
			found = true
		}

		formatFrame((*[]byte)(buf), index, frame)
		index++
	}

	return buf.String()
}
