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
	"encoding/json"
	"fmt"
	"sort"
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

// Default keys of the caller object.
const (
	callerFileKey     = `"file":`
	callerLineKey     = `"line":`
	callerFunctionKey = `"function":`
)

const hexDigits = "0123456789abcdef"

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
var jsonLevelLiterals = [...]string{
	LevelError: `"ERROR"`,
	LevelWarn:  `"WARN"`,
	LevelInfo:  `"INFO"`,
	LevelDebug: `"DEBUG"`,
	LevelTrace: `"TRACE"`,
}

// JSONOptions configures a JSONFormatter.
type JSONOptions struct {
	// Enabled enables JSON output when used as part of a handler's
	// configuration.
	Enabled bool `json:"enabled" yaml:"enabled"`

	// ExcludedKeys lists default keys (TimestampKey, LevelKey, ...)
	// to leave out of the output.
	ExcludedKeys []string `json:"excluded-keys" yaml:"excluded-keys"`

	// ExcludedContextKeys lists contextual field keys (added via WithValue or
	// WithValues) to leave out of the context object.
	ExcludedContextKeys []string `json:"excluded-context-keys" yaml:"excluded-context-keys"`

	// KeyOverrides renames default keys, for example
	// {LevelKey: "severity"}.
	KeyOverrides map[string]string `json:"key-overrides" yaml:"key-overrides"`

	// AdditionalFields are written with every record. Values are encoded
	// with encoding/json once, when the formatter is created.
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
// Error, stack trace and caller keys appear only when the corresponding
// information is available in the record.
//
// Keys and additional fields are encoded once, when the formatter is
// created. A JSONFormatter is safe for concurrent use.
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

	// excludedContext holds context field keys to omit, or nil when none.
	excludedContext map[string]struct{}

	// additional contains pre-encoded additional fields without
	// the surrounding object braces.
	additional []byte
}

// NewJSONFormatter creates a JSONFormatter from opts.
//
// It returns an error if an excluded or overridden key is unknown,
// an output key is duplicated, or an additional field cannot be encoded.
func NewJSONFormatter(opts JSONOptions) (*JSONFormatter, error) {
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
			return nil, fmt.Errorf(
				"cannot exclude unknown JSON key %q",
				key,
			)
		}

		excluded[key] = struct{}{}
	}

	for key, name := range opts.KeyOverrides {
		if _, ok := known[key]; !ok {
			return nil, fmt.Errorf(
				"cannot override unknown JSON key %q",
				key,
			)
		}

		if name == "" {
			return nil, fmt.Errorf(
				"override of JSON key %q is empty",
				key,
			)
		}

		if !utf8.ValidString(name) {
			return nil, fmt.Errorf(
				"override of JSON key %q contains invalid UTF-8",
				key,
			)
		}
	}

	// used tracks the final output names, including renamed keys
	// and additional fields.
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
			return nil, fmt.Errorf(
				"duplicate JSON key %q",
				name,
			)
		}

		used[name] = struct{}{}
		encoded[key] = encodeJSONKey(name)
	}

	for key := range opts.AdditionalFields {
		if key == "" {
			return nil, fmt.Errorf(
				"additional JSON field has an empty key",
			)
		}

		if !utf8.ValidString(key) {
			return nil, fmt.Errorf(
				"additional JSON key %q contains invalid UTF-8",
				key,
			)
		}

		if _, ok := used[key]; ok {
			return nil, fmt.Errorf(
				"duplicate JSON key %q",
				key,
			)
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

// encodeJSONKey encodes a key as `"name":`.
func encodeJSONKey(key string) []byte {
	buf := newBuffer()
	defer buf.Free()

	appendJSONString(buf, key)
	buf.AppendByte(':')

	return append([]byte(nil), buf.Bytes()...)
}

// encodeAdditionalFields encodes fields as `"k":v,...` with sorted keys,
// so that the output is deterministic.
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
				appendJSONString(buf, safeErrorText(errVal))
				continue
			}
		}

		value, err := json.Marshal(fields[key])
		if err != nil {
			return nil, fmt.Errorf(
				"cannot encode additional JSON field %q: %w",
				key,
				err,
			)
		}

		buf.Append(value)
	}

	return append([]byte(nil), buf.Bytes()...), nil
}

// Format renders the record as a JSON object followed by a newline.
func (j *JSONFormatter) Format(
	ctx context.Context,
	record Record,
) ([]byte, error) {
	buf := newBuffer()
	defer buf.Free()

	j.appendRecord(ctx, buf, record)

	return append([]byte(nil), buf.Bytes()...), nil
}

// appendRecord renders the record into buf without copying.
func (j *JSONFormatter) appendRecord(ctx context.Context, buf *buffer, record Record) {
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

		appendJSONString(buf, safeErrorText(record.Error))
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
		if cf := ContextFieldsFrom(ctx); cf != nil && len(cf.fields) > 0 {
			appendJSONContextFields(buf, j.contextKey, cf.fields, j.excludedContext, &first)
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

// appendJSONContextFields writes non-excluded contextual fields as a nested
// JSON object under contextKey. If every field is excluded, nothing is written.
func appendJSONContextFields(
	buf *buffer,
	contextKey []byte,
	fields []Field,
	excluded map[string]struct{},
	first *bool,
) {
	if excluded == nil {
		appendJSONKey(buf, contextKey, first)
		buf.AppendByte('{')
		for i, field := range fields {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.Append(field.jsonBytes)
		}
		buf.AppendByte('}')
		return
	}

	opened := false
	for _, field := range fields {
		if _, skip := excluded[field.key]; skip {
			continue
		}
		if !opened {
			appendJSONKey(buf, contextKey, first)
			buf.AppendByte('{')
			opened = true
		} else {
			buf.AppendByte(',')
		}
		buf.Append(field.jsonBytes)
	}

	if opened {
		buf.AppendByte('}')
	}
}

// appendJSONTimestamp writes the timestamp as an RFC3339Nano string.
func appendJSONTimestamp(buf *buffer, timestamp time.Time) {
	buf.AppendByte('"')
	buf.AppendRFC3339Nano(timestamp)
	buf.AppendByte('"')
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

// appendJSONKey writes the separator, if needed, and the pre-encoded key.
func appendJSONKey(buf *buffer, key []byte, first *bool) {
	if !*first {
		buf.AppendByte(',')
	}

	*first = false

	buf.Append(key)
}

// appendJSONString writes s as a quoted, escaped JSON string.
//
// Invalid UTF-8 is replaced with U+FFFD. U+2028 and U+2029 are escaped
// for compatibility with JavaScript environments.
func appendJSONString(buf *buffer, s string) {
	out := append(*buf, '"')

	// Fast path: scan safe ASCII bytes four at a time.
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
				out = append(out, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xf])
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
			out = append(out, '\\', 'u', '2', '0', '2', hexDigits[r&0xf])

			i += size
			start = i
			continue
		}

		i += size
	}

	out = append(out, s[start:]...)
	*buf = append(out, '"')
}

// safeErrorText uses the same panic-safe error formatting as message arguments.
func safeErrorText(err error) string {
	buf := newBuffer()
	defer buf.Free()
	buf.AppendAny(err)
	return buf.String()
}
