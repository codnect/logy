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
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultPatternFormat is the default pattern used by PatternFormatter.
	DefaultPatternFormat = "%d{2006-01-02 15:04:05.000000} %p %c : %s%e%T%n"

	// loggerTargetLen is the width the logger name is abbreviated or
	// padded to by the %c verb.
	loggerTargetLen = 40

	// levelTargetLen is the width the level name is padded to by the %p verb.
	levelTargetLen = 5

	// defaultErrorTypeName is the display name of a standard Go error.
	defaultErrorTypeName = "Error"
)

var (
	processID   = os.Getpid()
	processName = defaultProcessName()
)

// defaultProcessName returns the executable base name, or an empty string
// when the process argument list does not provide one.
func defaultProcessName() string {
	if len(os.Args) == 0 || os.Args[0] == "" {
		return ""
	}

	return filepath.Base(os.Args[0])
}

// PatternOptions configures a PatternFormatter.
type PatternOptions struct {
	// Pattern is the formatting pattern.
	// Empty means DefaultPatternFormat.
	Pattern string

	// Color colors the level and logger name with ANSI escape sequences.
	Color bool

	// NoPadding disables padding of the level and logger name.
	NoPadding bool
}

// DefaultPatternOptions returns options that use DefaultPatternFormat.
func DefaultPatternOptions() PatternOptions {
	return PatternOptions{
		Pattern: DefaultPatternFormat,
	}
}

type patternVerb uint8

const (
	verbLiteral patternVerb = iota
	verbTime
	verbTimeDefault
	verbTimeRFC3339
	verbTimeRFC3339Nano
	verbLogger
	verbLevel
	verbMessage
	verbFullMessage
	verbError
	verbStackTrace
	verbContextValues
	verbContextValue
	verbContextEntries
	verbContextEntry
	verbCallerFile
	verbCallerLine
	verbCallerFunction
	verbCallerLocation
)

// patternSegment is one parsed piece of a pattern. text is the literal
// for verbLiteral and the time layout for verbTime.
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
//	%m        message followed by the error and stack trace, if any
//	%e        the error, if any, on a new line as "Type: text"
//	%T        stack trace, if available
//	%x        all contextual field values as "v1, v2", or %x{key} for one value
//	%X        all contextual fields as "k1=v1, k2=v2", or %X{key} for "key=value"
//	%F        caller file
//	%L        caller line
//	%M        caller function
//	%l        caller location as "file:line"
//	%i        process ID, zero padded to 4 digits
//	%N        process name
//	%n        newline
//	%%        a percent sign
//
// Undefined caller information is omitted. Any unrecognized sequence
// is written as is.
//
// The pattern is parsed once, so formatting a record does no pattern
// parsing work. A PatternFormatter is safe for concurrent use.
type PatternFormatter struct {
	segments   []patternSegment
	color      bool
	noPadding  bool
	hasContext bool
}

// NewPatternFormatter creates a PatternFormatter from opts.
func NewPatternFormatter(opts PatternOptions) *PatternFormatter {
	pattern := opts.Pattern

	if pattern == "" {
		pattern = DefaultPatternFormat
	}

	segments := parsePattern(pattern)
	hasContext := false
	for _, seg := range segments {
		switch seg.verb {
		case verbContextValues, verbContextValue, verbContextEntries, verbContextEntry:
			hasContext = true
		}
	}

	return &PatternFormatter{
		segments:   segments,
		color:      opts.Color,
		noPadding:  opts.NoPadding,
		hasContext: hasContext,
	}
}

// parsePattern compiles a pattern into segments. Constant verbs (%i, %N,
// %n, %%) are folded into the surrounding literals.
func parsePattern(pattern string) []patternSegment {
	var (
		segments []patternSegment
		literal  []byte
	)

	flush := func() {
		if len(literal) == 0 {
			return
		}

		segments = append(segments, patternSegment{
			verb: verbLiteral,
			text: string(literal),
		})

		literal = literal[:0]
	}

	add := func(verb patternVerb, text string) {
		flush()

		segments = append(segments, patternSegment{
			verb: verb,
			text: text,
		})
	}

	for i := 0; i < len(pattern); i++ {
		c := pattern[i]

		if c != '%' || i+1 >= len(pattern) {
			literal = append(literal, c)
			continue
		}

		i++

		switch pattern[i] {
		case 'd':
			layout := time.RFC3339

			if i+1 < len(pattern) && pattern[i+1] == '{' {
				end := strings.IndexByte(pattern[i+2:], '}')

				if end >= 0 {
					if end > 0 {
						layout = pattern[i+2 : i+2+end]
					}

					i += end + 2
				}
			}

			switch layout {
			case defaultTimeLayout:
				add(verbTimeDefault, "")
			case time.RFC3339:
				add(verbTimeRFC3339, "")
			case time.RFC3339Nano:
				add(verbTimeRFC3339Nano, "")
			default:
				add(verbTime, layout)
			}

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

		case 'T':
			add(verbStackTrace, "")

		case 'x':
			key := ""
			if i+1 < len(pattern) && pattern[i+1] == '{' {
				end := strings.IndexByte(pattern[i+2:], '}')
				if end >= 0 {
					key = pattern[i+2 : i+2+end]
					i += end + 2
				}
			}

			if key != "" {
				add(verbContextValue, key)
			} else {
				add(verbContextValues, "")
			}

		case 'X':
			key := ""
			if i+1 < len(pattern) && pattern[i+1] == '{' {
				end := strings.IndexByte(pattern[i+2:], '}')
				if end >= 0 {
					key = pattern[i+2 : i+2+end]
					i += end + 2
				}
			}

			if key != "" {
				add(verbContextEntry, key)
			} else {
				add(verbContextEntries, "")
			}

		case 'F':
			add(verbCallerFile, "")

		case 'L':
			add(verbCallerLine, "")

		case 'M':
			add(verbCallerFunction, "")

		case 'l':
			add(verbCallerLocation, "")

		case 'i':
			literal = fmt.Appendf(literal, "%04d", processID)

		case 'N':
			literal = append(literal, processName...)

		case 'n':
			literal = append(literal, '\n')

		case '%':
			literal = append(literal, '%')

		default:
			literal = append(literal, '%', pattern[i])
		}
	}

	flush()

	return segments
}

// Format renders the record according to the compiled pattern.
func (p *PatternFormatter) Format(
	ctx context.Context,
	record Record,
) ([]byte, error) {
	buf := newBuffer()
	defer buf.Free()

	p.appendRecord(ctx, buf, record)

	return append([]byte(nil), buf.Bytes()...), nil
}

// appendRecord renders the record into buf without copying.
func (p *PatternFormatter) appendRecord(ctx context.Context, buf *buffer, record Record) {
	var cf *ContextFields
	if p.hasContext && ctx != nil {
		cf = ContextFieldsFrom(ctx)
	}

	for _, segment := range p.segments {
		switch segment.verb {
		case verbLiteral:
			buf.AppendString(segment.text)

		case verbTime:
			buf.AppendTimeLayout(record.Time, segment.text)

		case verbTimeDefault:
			buf.AppendDateTimeMicro(record.Time)

		case verbTimeRFC3339:
			buf.AppendTime(record.Time)

		case verbTimeRFC3339Nano:
			buf.AppendRFC3339Nano(record.Time)

		case verbLogger:
			appendLogger(
				buf,
				record.Logger,
				p.color,
				p.noPadding,
			)

		case verbLevel:
			appendLevel(
				buf,
				record.Level,
				p.color,
				p.noPadding,
			)

		case verbMessage:
			buf.AppendString(record.Message)

		case verbFullMessage:
			buf.AppendString(record.Message)
			appendError(buf, record.Error)
			appendStackTrace(buf, record.StackTrace)

		case verbError:
			appendError(buf, record.Error)

		case verbStackTrace:
			appendStackTrace(buf, record.StackTrace)

		case verbContextValues:
			appendContextFieldsText(buf, cf, false)

		case verbContextValue:
			if field, ok := cf.Field(segment.text); ok {
				buf.AppendString(field.textValue)
			}

		case verbContextEntries:
			appendContextFieldsText(buf, cf, true)

		case verbContextEntry:
			if field, ok := cf.Field(segment.text); ok {
				buf.AppendString(field.key)
				buf.AppendByte('=')
				buf.AppendString(field.textValue)
			}

		case verbCallerFile:
			if record.Caller.Defined() {
				buf.AppendString(record.Caller.File())
			}

		case verbCallerLine:
			if record.Caller.Defined() {
				buf.AppendInt(int64(record.Caller.Line()))
			}

		case verbCallerFunction:
			if record.Caller.Defined() {
				buf.AppendString(record.Caller.Function())
			}

		case verbCallerLocation:
			appendCallerLocation(buf, record.Caller)
		}
	}
}

// appendContextFieldsText writes all fields in cf separated by ", ".
// When withKeys is true each entry is written as "key=value".
func appendContextFieldsText(buf *buffer, cf *ContextFields, withKeys bool) {
	if cf == nil || len(cf.fields) == 0 {
		return
	}

	for i, field := range cf.fields {
		if i > 0 {
			buf.AppendString(", ")
		}
		if withKeys {
			buf.AppendString(field.key)
			buf.AppendByte('=')
		}
		buf.AppendString(field.textValue)
	}
}

// appendError writes "\nType: text" for a non-nil error.
func appendError(buf *buffer, err error) {
	if err == nil {
		return
	}

	buf.AppendByte('\n')
	buf.AppendString(errorTypeName(err))
	buf.AppendString(": ")
	buf.AppendAny(err)
}

// errorTypeName returns the display name of an error's concrete type.
func errorTypeName(err error) string {
	typ := reflect.TypeOf(err)

	if typ == nil {
		return defaultErrorTypeName
	}

	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	if typ.PkgPath() == "errors" && typ.Name() == "errorString" {
		return defaultErrorTypeName
	}

	return typ.String()
}

// appendStackTrace writes a non-empty stack trace on a new line.
func appendStackTrace(buf *buffer, stackTrace string) {
	if stackTrace == "" {
		return
	}

	if stackTrace[0] != '\n' {
		buf.AppendByte('\n')
	}

	buf.AppendString(stackTrace)
}

// appendCallerLocation writes the caller location as "file:line".
func appendCallerLocation(buf *buffer, caller Caller) {
	if !caller.Defined() {
		return
	}

	buf.AppendString(caller.File())
	buf.AppendByte(':')
	buf.AppendInt(int64(caller.Line()))
}

var (
	plainLevels = [...]string{
		LevelError: "ERROR",
		LevelWarn:  "WARN",
		LevelInfo:  "INFO",
		LevelDebug: "DEBUG",
		LevelTrace: "TRACE",
	}
	paddedLevels = [...]string{
		LevelError: "ERROR",
		LevelWarn:  " WARN",
		LevelInfo:  " INFO",
		LevelDebug: "DEBUG",
		LevelTrace: "TRACE",
	}
	coloredLevels = [...]string{
		LevelError: levelColorEscapes[LevelError] + "ERROR" + ansiReset,
		LevelWarn:  levelColorEscapes[LevelWarn] + "WARN" + ansiReset,
		LevelInfo:  levelColorEscapes[LevelInfo] + "INFO" + ansiReset,
		LevelDebug: levelColorEscapes[LevelDebug] + "DEBUG" + ansiReset,
		LevelTrace: levelColorEscapes[LevelTrace] + "TRACE" + ansiReset,
	}
	paddedColoredLevels = [...]string{
		LevelError: levelColorEscapes[LevelError] + "ERROR" + ansiReset,
		LevelWarn:  " " + levelColorEscapes[LevelWarn] + "WARN" + ansiReset,
		LevelInfo:  " " + levelColorEscapes[LevelInfo] + "INFO" + ansiReset,
		LevelDebug: levelColorEscapes[LevelDebug] + "DEBUG" + ansiReset,
		LevelTrace: levelColorEscapes[LevelTrace] + "TRACE" + ansiReset,
	}
)

// appendLevel writes the level right-aligned to levelTargetLen,
// unless noPadding is true.
func appendLevel(buf *buffer, level Level, color bool, noPadding bool) {
	if level.IsValid() {
		if color {
			if noPadding {
				buf.AppendString(coloredLevels[level])
			} else {
				buf.AppendString(paddedColoredLevels[level])
			}
			return
		}
		if noPadding {
			buf.AppendString(plainLevels[level])
		} else {
			buf.AppendString(paddedLevels[level])
		}
		return
	}

	name := level.String()
	if !noPadding {
		buf.AppendPadding(max(levelTargetLen-len(name), 0))
	}
	buf.AppendString(name)
}

// isASCII reports whether every byte in s is a 7-bit ASCII byte.
func isASCII(s string) bool {
	i := 0
	for i+4 <= len(s) {
		if (s[i]|s[i+1]|s[i+2]|s[i+3])&0x80 != 0 {
			return false
		}
		i += 4
	}
	for i < len(s) {
		if s[i]&0x80 != 0 {
			return false
		}
		i++
	}
	return true
}

// appendLogger writes the abbreviated logger name, padded unless noPadding.
func appendLogger(buf *buffer, name string, color bool, noPadding bool) {
	if color {
		buf.AppendString(ansiCyan)
	}

	start := buf.Len()
	ascii := isASCII(name)
	if ascii {
		appendAbbreviatedASCII(buf, name, loggerTargetLen)
	} else {
		appendAbbreviated(buf, name, loggerTargetLen)
	}

	var length int
	if !noPadding {
		if ascii {
			length = buf.Len() - start
		} else {
			length = utf8.RuneCount(buf.Bytes()[start:])
		}
	}

	if color {
		buf.AppendString(ansiReset)
	}

	if !noPadding && length < loggerTargetLen {
		buf.AppendPadding(loggerTargetLen - length)
	}
}

// appendAbbreviatedASCII is the ASCII fast path of appendAbbreviated.
func appendAbbreviatedASCII(buf *buffer, name string, targetLen int) {
	if len(name) <= targetLen {
		buf.AppendString(name)
		return
	}

	last := -1
	for i := len(name) - 1; i >= 0; i-- {
		if name[i] == '.' || name[i] == '/' {
			last = i
			break
		}
	}

	if last == -1 {
		buf.AppendString(name)
		return
	}

	maxTrim := len(name) - targetLen
	trimmed := 0
	atSegmentStart := true
	out := *buf

	for i := 0; i < last; i++ {
		if trimmed >= maxTrim {
			out = append(out, name[i:]...)
			*buf = out
			return
		}

		c := name[i]
		switch {
		case c == '.' || c == '/':
			out = append(out, c)
			atSegmentStart = true
		case atSegmentStart:
			out = append(out, c)
			atSegmentStart = false
		default:
			trimmed++
		}
	}

	*buf = append(out, name[last:]...)
}

// appendAbbreviated writes name shortened towards targetLen by cutting
// segments down to their first rune from the left.
//
// Both dots and slashes are treated as segment separators. The last
// segment is never abbreviated. The resulting name may exceed targetLen
// if no further abbreviation is possible.
func appendAbbreviated(
	buf *buffer,
	name string,
	targetLen int,
) {
	nameLen := utf8.RuneCountInString(name)

	if nameLen <= targetLen {
		buf.AppendString(name)
		return
	}

	last := max(
		strings.LastIndexByte(name, '.'),
		strings.LastIndexByte(name, '/'),
	)

	if last == -1 {
		buf.AppendString(name)
		return
	}

	maxTrim := nameLen - targetLen
	trimmed := 0
	atSegmentStart := true

	for i := 0; i < last; {
		if trimmed >= maxTrim {
			buf.AppendString(name[i:])
			return
		}

		r, size := utf8.DecodeRuneInString(name[i:])

		switch {
		case r == '.' || r == '/':
			buf.AppendString(name[i : i+size])
			atSegmentStart = true

		case atSegmentStart:
			buf.AppendString(name[i : i+size])
			atSegmentStart = false

		default:
			trimmed++
		}

		i += size
	}

	buf.AppendString(name[last:])
}
