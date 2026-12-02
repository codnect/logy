// Copyright 2025 Codnect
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

package glog

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultTextFormat is the default pattern used by PatternFormatter.
	DefaultTextFormat = "%d{2006-01-02 15:04:05.000000} %p %c : %s%e%n"

	// loggerTargetLen is the width the logger name is abbreviated or
	// padded to by the %c verb.
	loggerTargetLen = 40

	// levelTargetLen is the width the level name is padded to by %p.
	levelTargetLen = 5

	defaultErrorTypeName = "Error"
)

// Default keys of the JSON formatter. They can be renamed with
// JSONOptions.KeyOverrides or dropped with JSONOptions.ExcludedKeys.
const (
	TimestampKey = "timestamp"
	LevelKey     = "level"
	LoggerKey    = "logger"
	MessageKey   = "message"
	ErrorKey     = "error"
)

const hexDigits = "0123456789abcdef"

var (
	processID   = os.Getpid()
	processName = filepath.Base(os.Args[0])
)

// Formatter turns a record into bytes. Implementations must be safe for
// concurrent use, and the returned slice belongs to the caller.
type Formatter interface {
	Format(ctx context.Context, record Record) ([]byte, error)
}

// PatternOptions configures a PatternFormatter.
type PatternOptions struct {
	// Format is the pattern. Empty means DefaultTextFormat.
	Format string
	// Color colors the level and logger name with ANSI escape sequences.
	Color bool
	// NoPadding disables padding of the logger name to a fixed width.
	NoPadding bool
}

// DefaultPatternOptions returns options that use DefaultTextFormat.
func DefaultPatternOptions() PatternOptions {
	return PatternOptions{
		Format: DefaultTextFormat,
	}
}

type patternVerb uint8

const (
	verbLiteral patternVerb = iota
	verbTime
	verbLogger
	verbLevel
	verbMessage
	verbFullMessage
	verbError
)

// patternSegment is one parsed piece of a pattern. text is the literal for
// verbLiteral and the time layout for verbTime.
type patternSegment struct {
	verb patternVerb
	text string
}

// PatternFormatter renders records as text according to a pattern.
//
// Supported verbs:
//
//	%d        timestamp (RFC 3339), or %d{layout} with a Go time layout
//	%c        logger name, abbreviated and padded to 40 characters
//	%p        level, padded to 5 characters
//	%s        message
//	%m        message followed by the error, if any
//	%e        the error, if any, on a new line as "Type: text"
//	%i        process id, zero padded to 4 digits
//	%N        process name
//	%n        newline
//	%%        a percent sign
//
// Any other sequence is written as is. The pattern is parsed once, so
// formatting a record does no parsing work.
type PatternFormatter struct {
	segments  []patternSegment
	color     bool
	noPadding bool
}

// NewPatternFormatter creates a PatternFormatter from opts.
func NewPatternFormatter(opts PatternOptions) *PatternFormatter {
	format := opts.Format
	if format == "" {
		format = DefaultTextFormat
	}

	return &PatternFormatter{
		segments:  parsePattern(format),
		color:     opts.Color,
		noPadding: opts.NoPadding,
	}
}

// parsePattern compiles a pattern into segments. Constant verbs (%i, %N,
// %n, %%) are folded into the surrounding literals.
func parsePattern(format string) []patternSegment {
	var (
		segments []patternSegment
		literal  []byte
	)

	flush := func() {
		if len(literal) != 0 {
			segments = append(segments, patternSegment{verb: verbLiteral, text: string(literal)})
			literal = literal[:0]
		}
	}

	add := func(verb patternVerb, text string) {
		flush()
		segments = append(segments, patternSegment{verb: verb, text: text})
	}

	for i := 0; i < len(format); i++ {
		c := format[i]

		if c != '%' || i+1 >= len(format) {
			literal = append(literal, c)
			continue
		}

		i++

		switch format[i] {
		case 'd':
			layout := time.RFC3339

			if i+1 < len(format) && format[i+1] == '{' {
				if end := strings.IndexByte(format[i+2:], '}'); end >= 0 {
					if end > 0 {
						layout = format[i+2 : i+2+end]
					}

					i += end + 2
				}
			}

			add(verbTime, layout)
		case 'c':
			add(verbLogger, "")
		case 'p':
			add(verbLevel, "")
		case 's':
			add(verbMessage, "")
		case 'm':
			add(verbFullMessage, "")
		case 'e':
			add(verbError, "")
		case 'i':
			literal = fmt.Appendf(literal, "%04d", processID)
		case 'N':
			literal = append(literal, processName...)
		case 'n':
			literal = append(literal, '\n')
		case '%':
			literal = append(literal, '%')
		default:
			literal = append(literal, '%', format[i])
		}
	}

	flush()
	return segments
}

// Format renders the record.
func (p *PatternFormatter) Format(_ context.Context, record Record) ([]byte, error) {
	buf := newBuffer()
	defer buf.Free()

	p.appendRecord(buf, record)
	return append([]byte(nil), buf.Bytes()...), nil
}

// appendRecord renders the record into buf without copying.
func (p *PatternFormatter) appendRecord(buf *buffer, record Record) {
	for _, segment := range p.segments {
		switch segment.verb {
		case verbLiteral:
			buf.AppendString(segment.text)
		case verbTime:
			buf.AppendTimeLayout(record.Time, segment.text)
		case verbLogger:
			appendLogger(buf, record.Logger, p.color, p.noPadding)
		case verbLevel:
			appendLevel(buf, record.Level, p.color)
		case verbMessage:
			buf.AppendString(record.Message)
		case verbFullMessage:
			buf.AppendString(record.Message)
			appendError(buf, record.Error)
		case verbError:
			appendError(buf, record.Error)
		}
	}
}

// appendError writes "\nType: text" for a non-nil error.
func appendError(buf *buffer, err error) {
	if err == nil {
		return
	}

	typeName := defaultErrorTypeName

	typ := reflect.TypeOf(err)
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	if typ.Name() != "errorString" {
		typeName = typ.String()
	}

	buf.AppendByte('\n')
	buf.AppendString(typeName)
	buf.AppendString(": ")
	buf.AppendString(err.Error())
}

// appendLevel writes the level right-aligned to levelTargetLen.
func appendLevel(buf *buffer, level Level, color bool) {
	name := level.String()
	buf.AppendPadding(levelTargetLen - len(name))

	/*if c, ok := colorOf(level); color && ok {
		c.start(buf)
		buf.AppendString(name)
		c.end(buf)
		return
	}*/

	buf.AppendString(name)
}

// appendLogger writes the abbreviated logger name, padded unless noPadding.
func appendLogger(buf *buffer, name string, color bool, noPadding bool) {
	if color {
		colorCyan.start(buf)
	}

	start := buf.Len()
	appendAbbreviated(buf, name, loggerTargetLen)

	if color {
		colorCyan.end(buf)
	}

	if !noPadding {
		buf.AppendPadding(loggerTargetLen - (buf.Len() - start))
	}
}

// appendAbbreviated writes name shortened towards targetLen by cutting
// segments down to their first letter from the left, in the style of
// "c.i.l.glog". The last segment is never cut.
func appendAbbreviated(buf *buffer, name string, targetLen int) {
	nameLen := len(name)
	if nameLen <= targetLen {
		buf.AppendString(name)
		return
	}

	last := max(strings.LastIndexByte(name, '.'), strings.LastIndexByte(name, '/'))
	if last == -1 {
		buf.AppendString(name)
		return
	}

	lastSegmentLen := nameLen - last
	leftTargetLen := max(targetLen-lastSegmentLen, 0)
	maxTrim := (nameLen - lastSegmentLen) - leftTargetLen

	trimmed := 0
	atSegmentStart := true
	i := 0

	for ; i < last; i++ {
		c := name[i]

		switch {
		case c == '.' || c == '/':
			if trimmed >= maxTrim {
				buf.AppendString(name[i:])
				return
			}

			buf.AppendByte(c)
			atSegmentStart = true
		case atSegmentStart:
			buf.AppendByte(c)
			atSegmentStart = false
		default:
			trimmed++
		}
	}

	buf.AppendString(name[i:])
}

// JSONOptions configures a JSONFormatter.
type JSONOptions struct {
	Enabled bool `json:"enabled" yaml:"enabled"`
	// ExcludedKeys lists default keys (TimestampKey, LevelKey, ...) to
	// leave out of the output.
	ExcludedKeys []string `json:"excluded-keys" yaml:"excluded-keys"`
	// KeyOverrides renames default keys, for example
	// {LevelKey: "severity"}.
	KeyOverrides map[string]string `json:"key-overrides" yaml:"key-overrides"`
	// AdditionalFields are written with every record. Values are encoded
	// with encoding/json once, when the formatter is created.
	AdditionalFields map[string]any `json:"additional-fields" yaml:"additional-fields"`
}

// DefaultJSONOptions returns options that emit every key under its
// default name.
func DefaultJSONOptions() JSONOptions {
	return JSONOptions{}
}

// JSONFormatter renders records as one JSON object per line:
//
//	{"timestamp":"...","level":"INFO","logger":"...","message":"..."}
//
// The error key appears only for records that carry an error. Keys and
// additional fields are encoded once, when the formatter is created.
type JSONFormatter struct {
	timestampKey []byte // pre-encoded `"name":`, or nil when excluded
	levelKey     []byte
	loggerKey    []byte
	messageKey   []byte
	errorKey     []byte

	timeLayout string
	safeLayout bool   // layout needs no JSON escaping
	additional []byte // pre-encoded `"k":v,"k2":v2`, without braces
}

// NewJSONFormatter creates a JSONFormatter from opts. It fails if a key in
// ExcludedKeys or KeyOverrides is not a default key, or if an additional
// field cannot be encoded.
func NewJSONFormatter(opts JSONOptions) *JSONFormatter {
	/*known := map[string]bool{
			TimestampKey: true,
			LevelKey:     true,
			LoggerKey:    true,
			MessageKey:   true,
			ErrorKey:     true,
		}

		excluded := make(map[string]bool, len(opts.ExcludedKeys))
		for _, key := range opts.ExcludedKeys {
			if !known[key] {
				return nil, fmt.Errorf("glog: cannot exclude unknown JSON key %q", key)
			}

			excluded[key] = true
		}

		for key, name := range opts.KeyOverrides {
			if !known[key] {
				return nil, fmt.Errorf("glog: cannot override unknown JSON key %q", key)
			}

			if name == "" {
				return nil, fmt.Errorf("glog: override of JSON key %q is empty", key)
			}
		}

		keyOf := func(key string) []byte {
			if excluded[key] {
				return nil
			}

			if name, ok := opts.KeyOverrides[key]; ok {
				key = name
			}

			buf := newBuffer()
			defer buf.Free()

			appendJSONString(buf, key)
			buf.AppendByte(':')
			return append([]byte(nil), buf.Bytes()...)
		}

		layout := "" // opts.TimeLayout
		if layout == "" {
			layout = time.RFC3339Nano
		}

		additional, err := encodeAdditionalFields(opts.AdditionalFields)
		if err != nil {
			return nil, err
		}
	/*
		return &JSONFormatter{
			timestampKey: keyOf(TimestampKey),
			levelKey:     keyOf(LevelKey),
			loggerKey:    keyOf(LoggerKey),
			messageKey:   keyOf(MessageKey),
			errorKey:     keyOf(ErrorKey),
			timeLayout:   layout,
			safeLayout:   !strings.ContainsAny(layout, "\"\\\x00\x01\x02\x03\x04\x05\x06\x07\x08\t\n\v\f\r"),
			additional:   additional,
		}, nil*/
	return &JSONFormatter{}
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
		value, err := json.Marshal(fields[key])
		if err != nil {
			return nil, fmt.Errorf("glog: cannot encode additional field %q: %w", key, err)
		}

		if i != 0 {
			buf.AppendByte(',')
		}

		appendJSONString(buf, key)
		buf.AppendByte(':')
		buf.Append(value)
	}

	return append([]byte(nil), buf.Bytes()...), nil
}

// Format renders the record as a JSON object followed by a newline.
func (j *JSONFormatter) Format(_ context.Context, record Record) ([]byte, error) {
	buf := newBuffer()
	defer buf.Free()

	j.appendRecord(buf, record)
	return append([]byte(nil), buf.Bytes()...), nil
}

// appendRecord renders the record into buf without copying.
func (j *JSONFormatter) appendRecord(buf *buffer, record Record) {
	buf.AppendByte('{')
	first := true

	if j.timestampKey != nil {
		appendJSONKey(buf, j.timestampKey, &first)

		if j.safeLayout {
			buf.AppendByte('"')
			buf.AppendTimeLayout(record.Time, j.timeLayout)
			buf.AppendByte('"')
		} else {
			appendJSONString(buf, record.Time.Format(j.timeLayout))
		}
	}

	if j.levelKey != nil {
		appendJSONKey(buf, j.levelKey, &first)
		// Level names never need escaping.
		buf.AppendByte('"')
		buf.AppendString(record.Level.String())
		buf.AppendByte('"')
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
		appendJSONString(buf, record.Error.Error())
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

// appendJSONKey writes the separator, if needed, and the pre-encoded key.
func appendJSONKey(buf *buffer, key []byte, first *bool) {
	if !*first {
		buf.AppendByte(',')
	}

	*first = false
	buf.Append(key)
}

// appendJSONString writes s as a quoted, escaped JSON string. Invalid
// UTF-8 is replaced with U+FFFD, and U+2028/U+2029 are escaped so the
// output is also valid JavaScript.
func appendJSONString(buf *buffer, s string) {
	buf.AppendByte('"')

	start := 0
	for i := 0; i < len(s); {
		c := s[i]

		if c < utf8.RuneSelf {
			if c >= 0x20 && c != '"' && c != '\\' {
				i++
				continue
			}

			buf.AppendString(s[start:i])

			switch c {
			case '"', '\\':
				buf.AppendByte('\\')
				buf.AppendByte(c)
			case '\n':
				buf.AppendString(`\n`)
			case '\r':
				buf.AppendString(`\r`)
			case '\t':
				buf.AppendString(`\t`)
			default:
				buf.AppendString(`\u00`)
				buf.AppendByte(hexDigits[c>>4])
				buf.AppendByte(hexDigits[c&0xf])
			}

			i++
			start = i
			continue
		}

		r, size := utf8.DecodeRuneInString(s[i:])

		if r == utf8.RuneError && size == 1 {
			buf.AppendString(s[start:i])
			buf.AppendString(`�`)
			i += size
			start = i
			continue
		}

		if r == ' ' || r == ' ' {
			buf.AppendString(s[start:i])
			buf.AppendString(`\u202`)
			buf.AppendByte(hexDigits[r&0xf])
			i += size
			start = i
			continue
		}

		i += size
	}

	buf.AppendString(s[start:])
	buf.AppendByte('"')
}
