// Copyright 2027 Codnect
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
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
	"unicode/utf8"
)

// Default keys of the JSON formatter. They can be renamed with
// JSONOptions.KeyOverrides or dropped with JSONOptions.ExcludedKeys.
const (
	// TimestampKey identifies the record timestamp.
	TimestampKey = "timestamp"

	// LevelKey identifies the logging level.
	LevelKey = "level"

	// LoggerKey identifies the logger name.
	LoggerKey = "logger"

	// MessageKey identifies the log message.
	MessageKey = "message"

	// ErrorKey identifies the error message.
	ErrorKey = "error"

	// StackTraceKey identifies the stack trace.
	StackTraceKey = "stackTrace"

	// CallerKey identifies the caller information.
	CallerKey = "caller"

	// ContextKey identifies the contextual fields carried by context.Context.
	ContextKey = "context"
)

const (
	callerFileKey     = `"file":`
	callerLineKey     = `"line":`
	callerFunctionKey = `"function":`
	jsonHexDigits     = "0123456789abcdef"
)

// safeJSONBytes[c] reports whether byte c can be copied into a JSON string
// literal without escaping or UTF-8 validation.
var safeJSONBytes = func() [256]bool {
	var t [256]bool
	for c := 0x20; c < utf8.RuneSelf; c++ {
		if c != '"' && c != '\\' {
			t[c] = true
		}
	}
	return t
}()

// jsonLevelLiterals holds pre-quoted JSON strings for valid log levels.
var jsonLevelLiterals [LevelTrace + 1]string

func init() {
	for level := LevelError; level <= LevelTrace; level++ {
		jsonLevelLiterals[level] = `"` + level.String() + `"`
	}
}

// JSONOptions configures a JSONFormatter.
type JSONOptions struct {
	// Enabled enables JSON output when used as part of a handler's
	// configuration.
	Enabled bool `json:"enabled" yaml:"enabled"`

	// ExcludedKeys lists default keys (TimestampKey, LevelKey, ...)
	// to leave out of the output.
	ExcludedKeys []string `json:"excluded-keys" yaml:"excluded-keys"`

	// ExcludedContextKeys lists contextual attribute keys (added via WithAttr or
	// WithAttrs) to leave out of the context object.
	ExcludedContextKeys []string `json:"excluded-context-keys" yaml:"excluded-context-keys"`

	// KeyOverrides renames default keys, for example
	// {LevelKey: "severity"}.
	KeyOverrides map[string]string `json:"key-overrides" yaml:"key-overrides"`

	// AdditionalFields are written with every record. Values are encoded
	// once, when the formatter is created.
	AdditionalFields map[string]any `json:"additional-fields" yaml:"additional-fields"`
}

// DefaultJSONOptions returns options that emit every available key
// under its default name.
func DefaultJSONOptions() JSONOptions {
	return JSONOptions{}
}

// JSONFormatter renders records as one JSON object per line.
//
//	{"timestamp":"...","level":"INFO","logger":"...","message":"..."}
//
// Error, stack trace, caller, and context keys appear only when the
// corresponding information is available. Keys and additional fields are
// encoded once when the formatter is created. A JSONFormatter is safe for
// concurrent use.
type JSONFormatter struct {
	// Keys are pre-encoded as `"name":`, or nil when excluded.
	timestampKey  []byte
	levelKey      []byte
	loggerKey     []byte
	messageKey    []byte
	errorKey      []byte
	stackTraceKey []byte
	callerKey     []byte
	contextKey    []byte

	// excludedContext holds contextual attribute keys to omit, or nil when none.
	excludedContext map[string]struct{}

	// additional contains pre-encoded additional fields without surrounding braces.
	additional []byte
}

// NewJSONFormatter creates a JSONFormatter from opts.
//
// It returns an error if an excluded or overridden key is unknown, an output
// key is duplicated, or an additional field cannot be encoded.
func NewJSONFormatter(opts JSONOptions) (*JSONFormatter, error) {
	formatter, err := newJSONFormatter(opts)
	if err != nil {
		return nil, fmt.Errorf("logy: %w", err)
	}

	return formatter, nil
}

// newJSONFormatter validates opts and creates a JSONFormatter with unprefixed
// error messages so callers can wrap them at package boundaries without
// repeating the "logy: " prefix.
func newJSONFormatter(opts JSONOptions) (*JSONFormatter, error) {
	keys := [...]string{
		TimestampKey,
		LevelKey,
		LoggerKey,
		MessageKey,
		ErrorKey,
		StackTraceKey,
		CallerKey,
		ContextKey,
	}

	known := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		known[key] = struct{}{}
	}

	excluded := make(map[string]struct{}, len(opts.ExcludedKeys))
	for _, key := range opts.ExcludedKeys {
		if _, ok := known[key]; !ok {
			return nil, fmt.Errorf("cannot exclude unknown JSON key %q", key)
		}
		excluded[key] = struct{}{}
	}

	for key, name := range opts.KeyOverrides {
		if _, ok := known[key]; !ok {
			return nil, fmt.Errorf("cannot override unknown JSON key %q", key)
		}
		if name == "" {
			return nil, fmt.Errorf("empty override for JSON key %q", key)
		}
		if !utf8.ValidString(name) {
			return nil, fmt.Errorf("override for JSON key %q contains invalid UTF-8", key)
		}
	}

	used := make(map[string]struct{}, len(keys)+len(opts.AdditionalFields))
	encoded := make(map[string][]byte, len(keys))

	for _, key := range keys {
		if _, ok := excluded[key]; ok {
			continue
		}

		name := key
		if override, ok := opts.KeyOverrides[key]; ok {
			name = override
		}

		if _, ok := used[name]; ok {
			return nil, fmt.Errorf("duplicate JSON key %q", name)
		}

		used[name] = struct{}{}
		encoded[key] = encodeJSONKey(name)
	}

	for key := range opts.AdditionalFields {
		if key == "" {
			return nil, errors.New("empty additional JSON key")
		}
		if !utf8.ValidString(key) {
			return nil, fmt.Errorf("additional JSON key %q contains invalid UTF-8", key)
		}
		if _, ok := used[key]; ok {
			return nil, fmt.Errorf("duplicate JSON key %q", key)
		}
		used[key] = struct{}{}
	}

	additional, err := encodeAdditionalFields(opts.AdditionalFields)
	if err != nil {
		return nil, err
	}

	var excludedContext map[string]struct{}
	if len(opts.ExcludedContextKeys) > 0 {
		excludedContext = make(map[string]struct{}, len(opts.ExcludedContextKeys))
		for _, key := range opts.ExcludedContextKeys {
			excludedContext[key] = struct{}{}
		}
	}

	return &JSONFormatter{
		timestampKey:    encoded[TimestampKey],
		levelKey:        encoded[LevelKey],
		loggerKey:       encoded[LoggerKey],
		messageKey:      encoded[MessageKey],
		errorKey:        encoded[ErrorKey],
		stackTraceKey:   encoded[StackTraceKey],
		callerKey:       encoded[CallerKey],
		contextKey:      encoded[ContextKey],
		excludedContext: excludedContext,
		additional:      additional,
	}, nil
}

// Format appends the JSON-encoded record followed by a newline to dst.
func (j *JSONFormatter) Format(ctx context.Context, dst []byte, record Record) ([]byte, error) {
	buf := buffer(dst)
	j.appendRecord(ctx, &buf, &record)
	return buf, nil
}

// appendRecord renders record into buf without copying.
func (j *JSONFormatter) appendRecord(ctx context.Context, buf *buffer, record *Record) {
	buf.AppendByte('{')

	first := true

	if j.timestampKey != nil {
		appendJSONKey(buf, j.timestampKey, &first)
		appendJSONTimestamp(buf, record.Time)
	}

	if j.levelKey != nil {
		appendJSONKey(buf, j.levelKey, &first)
		if record.Level.IsValid() {
			buf.AppendString(jsonLevelLiterals[record.Level])
		} else {
			appendJSONString(buf, record.Level.String())
		}
	}

	if j.loggerKey != nil {
		appendJSONKey(buf, j.loggerKey, &first)
		appendJSONString(buf, record.Logger)
	}

	if j.messageKey != nil {
		appendJSONKey(buf, j.messageKey, &first)
		appendJSONString(buf, record.Message)
	}

	if j.errorKey != nil && record.Error != nil {
		appendJSONKey(buf, j.errorKey, &first)
		appendJSONError(buf, record.Error)
	}

	if j.stackTraceKey != nil && record.StackTrace != "" {
		appendJSONKey(buf, j.stackTraceKey, &first)
		appendJSONString(buf, record.StackTrace)
	}

	if j.callerKey != nil && record.Caller.Defined() {
		appendJSONKey(buf, j.callerKey, &first)
		appendJSONCaller(buf, record.Caller)
	}

	if j.contextKey != nil && ctx != nil {
		if attrs := AttrsFrom(ctx); attrs != nil && len(attrs.entries) > 0 {
			appendJSONContextAttrs(buf, j.contextKey, attrs, j.excludedContext, &first)
		}
	}

	if len(j.additional) != 0 {
		if !first {
			buf.AppendByte(',')
		}
		buf.Append(j.additional)
	}

	buf.AppendByte('}')
	buf.AppendByte('\n')
}

// encodeJSONKey encodes a key as `"name":`.
func encodeJSONKey(key string) []byte {
	buf := newBuffer()
	defer buf.Free()

	appendJSONString(buf, key)
	buf.AppendByte(':')

	return append([]byte(nil), buf.Bytes()...)
}

// encodeAdditionalFields encodes fields as `"k":v,...` with sorted keys for
// deterministic output.
func encodeAdditionalFields(fields map[string]any) ([]byte, error) {
	if len(fields) == 0 {
		return nil, nil
	}

	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	buf := newBuffer()
	defer buf.Free()

	for i, key := range keys {
		if i != 0 {
			buf.AppendByte(',')
		}

		appendJSONString(buf, key)
		buf.AppendByte(':')

		if errVal, ok := fields[key].(error); ok {
			if _, custom := errVal.(json.Marshaler); !custom {
				appendJSONError(buf, errVal)
				continue
			}
		}

		value, err := json.Marshal(fields[key])
		if err != nil {
			return nil, fmt.Errorf("encode additional JSON field %q: %w", key, err)
		}

		buf.Append(value)
	}

	return append([]byte(nil), buf.Bytes()...), nil
}

// appendJSONContextAttrs writes non-excluded contextual attributes as a nested
// JSON object under contextKey. When excluded is nil it writes directly on
// first use and reuses the cached snapshot on subsequent calls.
func appendJSONContextAttrs(buf *buffer, contextKey []byte, attrs *Attrs, excluded map[string]struct{}, first *bool) {
	if excluded == nil {
		appendJSONKey(buf, contextKey, first)
		buf.AppendByte('{')
		attrs.appendJSON(buf)
		buf.AppendByte('}')
		return
	}

	opened := false
	for _, entry := range attrs.entries {
		if _, skip := excluded[entry.key]; skip {
			continue
		}
		if !opened {
			appendJSONKey(buf, contextKey, first)
			buf.AppendByte('{')
			opened = true
		} else {
			buf.AppendByte(',')
		}
		appendJSONString(buf, entry.key)
		buf.AppendByte(':')
		appendJSONAny(buf, entry.value)
	}

	if opened {
		buf.AppendByte('}')
	}
}

// appendJSONKey writes a leading comma when needed, followed by key.
func appendJSONKey(buf *buffer, key []byte, first *bool) {
	if !*first {
		buf.AppendByte(',')
	}
	*first = false
	buf.Append(key)
}

// appendJSONTimestamp writes timestamp as a quoted RFC3339Nano string.
func appendJSONTimestamp(buf *buffer, timestamp time.Time) {
	buf.AppendByte('"')
	buf.AppendRFC3339Nano(timestamp)
	buf.AppendByte('"')
}

// appendJSONError writes err as a panic-safe quoted JSON string.
func appendJSONError(buf *buffer, err error) {
	defer func() {
		if r := recover(); r != nil {
			errBuf := newBuffer()
			defer errBuf.Free()
			if isNilPointer(err) {
				errBuf.AppendString("<nil>")
			} else {
				errBuf.AppendString("%!v(PANIC=Error method: ")
				*errBuf = fmt.Append(*errBuf, r)
				errBuf.AppendByte(')')
			}
			appendJSONString(buf, errBuf.String())
		}
	}()

	appendJSONString(buf, err.Error())
}

// appendJSONCaller writes caller information as a JSON object.
func appendJSONCaller(buf *buffer, caller Caller) {
	buf.AppendByte('{')
	buf.AppendString(callerFileKey)
	appendJSONString(buf, caller.File())
	buf.AppendByte(',')
	buf.AppendString(callerLineKey)
	buf.AppendInt(int64(caller.Line()))
	buf.AppendByte(',')
	buf.AppendString(callerFunctionKey)
	appendJSONString(buf, caller.Function())
	buf.AppendByte('}')
}

// appendJSONString writes s as a quoted, escaped JSON string.
// Invalid UTF-8 is replaced with U+FFFD, and U+2028/U+2029 are escaped.
func appendJSONString(buf *buffer, s string) {
	out := append(*buf, '"')

	i := 0
	for i+4 <= len(s) && safeJSONBytes[s[i]] && safeJSONBytes[s[i+1]] && safeJSONBytes[s[i+2]] && safeJSONBytes[s[i+3]] {
		i += 4
	}
	for i < len(s) && safeJSONBytes[s[i]] {
		i++
	}
	if i == len(s) {
		out = append(out, s...)
		*buf = append(out, '"')
		return
	}

	out = append(out, s[:i]...)
	start := i

	for i < len(s) {
		c := s[i]

		if safeJSONBytes[c] {
			i++
			continue
		}

		if c < utf8.RuneSelf {
			out = append(out, s[start:i]...)

			switch c {
			case '"', '\\':
				out = append(out, '\\', c)
			case '\b':
				out = append(out, '\\', 'b')
			case '\f':
				out = append(out, '\\', 'f')
			case '\n':
				out = append(out, '\\', 'n')
			case '\r':
				out = append(out, '\\', 'r')
			case '\t':
				out = append(out, '\\', 't')
			default:
				out = append(out, '\\', 'u', '0', '0', jsonHexDigits[c>>4], jsonHexDigits[c&0xf])
			}

			i++
			start = i
			continue
		}

		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			out = append(out, s[start:i]...)
			out = append(out, `\ufffd`...)
			i += size
			start = i
			continue
		}

		if r == '\u2028' || r == '\u2029' {
			out = append(out, s[start:i]...)
			out = append(out, '\\', 'u', '2', '0', '2', jsonHexDigits[r&0xf])
			i += size
			start = i
			continue
		}

		i += size
	}

	out = append(out, s[start:]...)
	*buf = append(out, '"')
}

// appendJSONAny writes a JSON-encoded representation of value into buf.
// Common scalars and slices are encoded directly without reflection. Plain
// errors that do not implement json.Marshaler are encoded as JSON strings.
// If json.Marshal fails, value falls back to its text form as a JSON string.
func appendJSONAny(buf *buffer, value any) {
	switch val := value.(type) {
	case nil:
		buf.AppendString("null")
	case string:
		appendJSONString(buf, val)
	case bool:
		buf.AppendBool(val)
	case int:
		buf.AppendInt(int64(val))
	case int8:
		buf.AppendInt(int64(val))
	case int16:
		buf.AppendInt(int64(val))
	case int32:
		buf.AppendInt(int64(val))
	case int64:
		buf.AppendInt(val)
	case uint:
		buf.AppendUint(uint64(val))
	case uint8:
		buf.AppendUint(uint64(val))
	case uint16:
		buf.AppendUint(uint64(val))
	case uint32:
		buf.AppendUint(uint64(val))
	case uint64:
		buf.AppendUint(val)
	case float32:
		appendJSONFloat(buf, float64(val), 32)
	case float64:
		appendJSONFloat(buf, val, 64)
	case time.Time:
		appendJSONTimestamp(buf, val)
	case []string:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			appendJSONString(buf, item)
		}
		buf.AppendByte(']')
	case []bool:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendBool(item)
		}
		buf.AppendByte(']')
	case []int:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendInt(int64(item))
		}
		buf.AppendByte(']')
	case []int64:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendInt(item)
		}
		buf.AppendByte(']')
	case []uint64:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendUint(item)
		}
		buf.AppendByte(']')
	case []float64:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			appendJSONFloat(buf, item, 64)
		}
		buf.AppendByte(']')
	case []time.Time:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			appendJSONTimestamp(buf, item)
		}
		buf.AppendByte(']')
	case error:
		if _, ok := val.(json.Marshaler); ok {
			if appendJSONEncoded(buf, val) == nil {
				return
			}
		}
		appendJSONError(buf, val)
	default:
		if appendJSONEncoded(buf, val) != nil {
			fallback := newBuffer()
			defer fallback.Free()
			fallback.AppendAny(val)
			appendJSONString(buf, fallback.String())
			return
		}
	}
}

// jsonEncodeWriter pairs a pooled json.Encoder with its own reusable buffer.
type jsonEncodeWriter struct {
	buf buffer
	enc *json.Encoder
}

// Write appends encoded JSON bytes to the writer's internal buffer.
func (w *jsonEncodeWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	return len(p), nil
}

// jsonEncoderPool reuses jsonEncodeWriter instances across JSON encodings.
var jsonEncoderPool = sync.Pool{
	New: func() any {
		w := &jsonEncodeWriter{
			buf: make(buffer, 0, 256),
		}
		w.enc = json.NewEncoder(w)
		w.enc.SetEscapeHTML(false)
		return w
	},
}

// appendJSONEncoded writes value into buf using a pooled json.Encoder.
func appendJSONEncoded(buf *buffer, value any) error {
	w := jsonEncoderPool.Get().(*jsonEncodeWriter)
	w.buf = w.buf[:0]
	err := w.enc.Encode(value)

	if err == nil {
		out := w.buf
		if len(out) > 0 && out[len(out)-1] == '\n' {
			out = out[:len(out)-1]
		}
		buf.Append(out)
	}

	const maxBufferSize = 16 << 10

	if err == nil && cap(w.buf) <= maxBufferSize {
		w.buf = w.buf[:0]
		jsonEncoderPool.Put(w)
	}

	return err
}

// appendJSONFloat writes f as a JSON number, or as a quoted string for NaN/Inf.
func appendJSONFloat(buf *buffer, f float64, bitSize int) {
	switch {
	case math.IsNaN(f):
		buf.AppendString(`"NaN"`)
	case math.IsInf(f, 1):
		buf.AppendString(`"+Inf"`)
	case math.IsInf(f, -1):
		buf.AppendString(`"-Inf"`)
	default:
		buf.AppendFloat(f, bitSize)
	}
}
