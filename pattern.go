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
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// DefaultPatternFormat is the default pattern used by PatternFormatter.
	DefaultPatternFormat = "%d{2006-01-02 15:04:05.000000} %5p %-40c{40} : %s%e%T%n"

	levelTargetLen       = 5
	maxFormatWidth       = 1024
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

// segmentKind identifies the type of a compiled pattern token.
type segmentKind uint8

const (
	segmentLiteral segmentKind = iota
	segmentDate
	segmentLogger
	segmentLevel
	segmentMessage
	segmentFullMessage
	segmentError
	segmentStackTrace
	segmentContextValues
	segmentContextEntries
	segmentCallerFile
	segmentCallerLine
	segmentCallerFunction
	segmentCallerLocation
)

// formatModifier holds Logback-style width and alignment modifiers parsed
// between '%' and a pattern verb: %[-][minWidth][.[-]maxWidth]<verb>.
type formatModifier struct {
	minWidth    int
	maxWidth    int
	leftAlign   bool
	truncateEnd bool
}

// isZero reports whether no width or truncation modifier is set.
func (m formatModifier) isZero() bool {
	return m.minWidth == 0 && m.maxWidth == 0
}

// patternSegment represents a single compiled token in a pattern format.
type patternSegment struct {
	kind      segmentKind
	value     string
	targetLen int
	format    formatModifier
}

// parseFormatModifier parses optional Logback-style width/alignment modifiers
// starting at start (immediately after '%'). It returns the modifier and the
// index of the verb character. If the modifier syntax is incomplete (e.g. a
// trailing '.' without digits), it returns ok=false.
func parseFormatModifier(pattern string, start int) (mod formatModifier, next int, ok bool) {
	pos := start
	if pos >= len(pattern) {
		return mod, start, false
	}

	if pattern[pos] == '-' {
		mod.leftAlign = true
		pos++
	}

	minStart := pos
	for pos < len(pattern) && pattern[pos] >= '0' && pattern[pos] <= '9' {
		if mod.minWidth < maxFormatWidth {
			mod.minWidth = min(mod.minWidth*10+int(pattern[pos]-'0'), maxFormatWidth)
		}
		pos++
	}
	// A bare '-' without digits is not a valid alignment modifier unless followed by '.'.
	if mod.leftAlign && pos == minStart && (pos >= len(pattern) || pattern[pos] != '.') {
		return formatModifier{}, start, false
	}

	if pos < len(pattern) && pattern[pos] == '.' {
		pos++
		if pos < len(pattern) && pattern[pos] == '-' {
			mod.truncateEnd = true
			pos++
		}

		maxStart := pos
		for pos < len(pattern) && pattern[pos] >= '0' && pattern[pos] <= '9' {
			if mod.maxWidth < maxFormatWidth {
				mod.maxWidth = min(mod.maxWidth*10+int(pattern[pos]-'0'), maxFormatWidth)
			}
			pos++
		}
		if pos == maxStart {
			return formatModifier{}, start, false
		}
	}

	if pos >= len(pattern) {
		return formatModifier{}, start, false
	}

	return mod, pos, true
}

// appendConstantWithModifier appends s to literal, applying mod when non-zero.
func appendConstantWithModifier(literal []byte, s string, mod formatModifier) []byte {
	if mod.isZero() {
		return append(literal, s...)
	}

	b := buffer(literal)
	start := b.Len()
	b.AppendString(s)
	applyFormatModifier(&b, start, mod)
	return []byte(b)
}

// parsePattern compiles a pattern into segments.
func parsePattern(pattern string) []patternSegment {
	var (
		segments []patternSegment
		literal  []byte
	)

	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '%' || i+1 >= len(pattern) {
			literal = append(literal, pattern[i])
			continue
		}

		percentIdx := i
		mod, verbIdx, validMod := parseFormatModifier(pattern, i+1)
		if !validMod {
			literal = append(literal, pattern[percentIdx])
			continue
		}

		i = verbIdx
		segment := patternSegment{format: mod}

		switch pattern[i] {
		case 'd':
			segment.kind = segmentDate
			layout, width := getPlaceholderName(pattern[i+1:])
			i += width

			if layout == "" {
				segment.value = defaultTimeLayout
			} else {
				segment.value = layout
			}
		case 'c':
			segment.kind = segmentLogger
			if raw, width := getPlaceholderName(pattern[i+1:]); width > 0 {
				if n, err := strconv.Atoi(raw); err == nil && n > 0 {
					segment.targetLen = min(n, maxFormatWidth)
					i += width
				}
			}
		case 'p':
			segment.kind = segmentLevel
		case 's':
			segment.kind = segmentMessage
		case 'm':
			segment.kind = segmentFullMessage
		case 'e':
			segment.kind = segmentError
		case 'T':
			segment.kind = segmentStackTrace
		case 'x':
			segment.kind = segmentContextValues
			contextKey, width := getPlaceholderName(pattern[i+1:])
			i += width
			segment.value = contextKey
		case 'X':
			segment.kind = segmentContextEntries
			contextKey, width := getPlaceholderName(pattern[i+1:])
			i += width
			segment.value = contextKey
		case 'F':
			segment.kind = segmentCallerFile
		case 'L':
			segment.kind = segmentCallerLine
		case 'M':
			segment.kind = segmentCallerFunction
		case 'l':
			segment.kind = segmentCallerLocation
		case 'i':
			literal = appendConstantWithModifier(literal, fmt.Sprintf("%04d", processID), mod)
			continue
		case 'N':
			literal = appendConstantWithModifier(literal, processName, mod)
			continue
		case 'n':
			literal = appendConstantWithModifier(literal, "\n", mod)
			continue
		case '%':
			literal = appendConstantWithModifier(literal, "%", mod)
			continue
		default:
			literal = append(literal, pattern[percentIdx:i+1]...)
			continue
		}

		if len(literal) > 0 {
			segments = append(segments, patternSegment{kind: segmentLiteral, value: string(literal)})
			literal = literal[:0]
		}

		segments = append(segments, segment)
	}

	if len(literal) > 0 {
		segments = append(segments, patternSegment{kind: segmentLiteral, value: string(literal)})
	}

	return segments
}

// getPlaceholderName extracts a brace-delimited argument (e.g. "{...}")
// from the start of s and returns its content and consumed length.
func getPlaceholderName(s string) (string, int) {
	if len(s) == 0 || s[0] != '{' {
		return "", 0
	}

	for i := 1; i < len(s); i++ {
		if s[i] == '}' {
			return s[1:i], i + 1
		}
	}

	return "", 0
}

// PatternOptions configures a PatternFormatter.
type PatternOptions struct {
	// Pattern is the formatting pattern.
	// Empty means DefaultPatternFormat.
	Pattern string

	// Color colors the level and logger name with ANSI escape sequences.
	Color bool
}

// DefaultPatternOptions returns options that use DefaultPatternFormat.
func DefaultPatternOptions() PatternOptions {
	return PatternOptions{
		Pattern: DefaultPatternFormat,
	}
}

// PatternFormatter renders records as text according to a pattern.
type PatternFormatter struct {
	segments       []patternSegment
	color          bool
	includeContext bool
}

// NewPatternFormatter creates a PatternFormatter from opts.
func NewPatternFormatter(opts PatternOptions) *PatternFormatter {
	pattern := opts.Pattern

	if pattern == "" {
		pattern = DefaultPatternFormat
	}

	segments := parsePattern(pattern)
	includeContext := false

	for _, segment := range segments {
		if segment.kind == segmentContextValues || segment.kind == segmentContextEntries {
			includeContext = true
			break
		}
	}

	return &PatternFormatter{
		segments:       segments,
		color:          opts.Color,
		includeContext: includeContext,
	}
}

// Format appends the formatted record to dst according to the compiled pattern.
func (p *PatternFormatter) Format(ctx context.Context, dst []byte, record Record) ([]byte, error) {
	buf := buffer(dst)
	p.appendRecord(ctx, &buf, &record)
	return buf, nil
}

// appendRecord renders record into buf according to the compiled segments.
func (p *PatternFormatter) appendRecord(ctx context.Context, buf *buffer, record *Record) {
	var attrs *Attrs
	if p.includeContext && ctx != nil {
		attrs = AttrsFrom(ctx)
	}

	for _, segment := range p.segments {
		switch segment.kind {
		case segmentLiteral:
			buf.AppendString(segment.value)
		case segmentLogger:
			appendLogger(buf, record.Logger, segment.targetLen, p.color, segment.format)
		case segmentLevel:
			appendLevel(buf, record.Level, p.color, segment.format)
		default:
			start := buf.Len()
			switch segment.kind {
			case segmentDate:
				switch segment.value {
				case "", defaultTimeLayout:
					buf.AppendDateTimeMicro(record.Time)
				case time.RFC3339:
					buf.AppendTime(record.Time)
				case time.RFC3339Nano:
					buf.AppendRFC3339Nano(record.Time)
				default:
					buf.AppendTimeLayout(record.Time, segment.value)
				}
			case segmentMessage:
				buf.AppendString(record.Message)
			case segmentFullMessage:
				buf.AppendString(record.Message)
				appendError(buf, record.Error)
				appendStackTrace(buf, record.StackTrace)
			case segmentError:
				appendError(buf, record.Error)
			case segmentStackTrace:
				appendStackTrace(buf, record.StackTrace)
			case segmentContextValues:
				if attrs != nil {
					if segment.value == "" {
						buf.AppendString(attrs.valuesSnapshot())
					} else if attr, ok := attrs.Get(segment.value); ok {
						buf.AppendString(attr.textValue)
					}
				}
			case segmentContextEntries:
				if attrs != nil {
					if segment.value == "" {
						buf.AppendString(attrs.entriesSnapshot())
					} else if attr, ok := attrs.Get(segment.value); ok {
						buf.AppendString(attr.entryText)
					}
				}
			case segmentCallerFile:
				if record.Caller.Defined() {
					buf.AppendString(record.Caller.File())
				}
			case segmentCallerLine:
				if record.Caller.Defined() {
					buf.AppendInt(int64(record.Caller.Line()))
				}
			case segmentCallerFunction:
				if record.Caller.Defined() {
					buf.AppendString(record.Caller.Function())
				}
			case segmentCallerLocation:
				if record.Caller.Defined() {
					buf.AppendString(record.Caller.File())
					buf.AppendByte(':')
					buf.AppendInt(int64(record.Caller.Line()))
				}
			}

			if !segment.format.isZero() {
				applyFormatModifier(buf, start, segment.format)
			}
		}
	}
}

var (
	levelColors = [...]ansiColor{
		LevelError: colorRed,
		LevelWarn:  colorYellow,
		LevelInfo:  colorGreen,
		LevelDebug: colorBlue,
		LevelTrace: colorMagenta,
	}

	loggerColor = colorCyan.escape()

	plainLevels         [LevelTrace + 1]string
	coloredLevels       [LevelTrace + 1]string
	levelColorEscapes   [LevelTrace + 1]string
	paddedLevels        [LevelTrace + 1]string
	paddedColoredLevels [LevelTrace + 1]string
)

func init() {
	for level := LevelError; level <= LevelTrace; level++ {
		name := level.String()
		pad := strings.Repeat(" ", max(levelTargetLen-len(name), 0))
		plainLevels[level] = name
		coloredLevels[level] = levelColors[level].wrap(name)
		levelColorEscapes[level] = levelColors[level].escape()
		paddedLevels[level] = pad + name
		paddedColoredLevels[level] = pad + coloredLevels[level]
	}
}

// appendLevel writes the severity level with optional color and format modifiers.
func appendLevel(buf *buffer, level Level, color bool, mod formatModifier) {
	if level.IsValid() {
		if mod.isZero() {
			if color {
				buf.AppendString(coloredLevels[level])
			} else {
				buf.AppendString(plainLevels[level])
			}
			return
		}

		if mod.minWidth == levelTargetLen && mod.maxWidth == 0 && !mod.leftAlign {
			if color {
				buf.AppendString(paddedColoredLevels[level])
			} else {
				buf.AppendString(paddedLevels[level])
			}
			return
		}
	}

	name := level.String()
	if mod.maxWidth > 0 && len(name) > mod.maxWidth {
		if mod.truncateEnd {
			name = name[:mod.maxWidth]
		} else {
			name = name[len(name)-mod.maxWidth:]
		}
	}

	pad := max(mod.minWidth-len(name), 0)
	if !mod.leftAlign && pad > 0 {
		buf.AppendPadding(pad)
	}

	if color && level.IsValid() {
		buf.AppendString(levelColorEscapes[level])
		buf.AppendString(name)
		buf.AppendString(ansiReset)
	} else {
		buf.AppendString(name)
	}

	if mod.leftAlign && pad > 0 {
		buf.AppendPadding(pad)
	}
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

// appendLogger writes the logger name with optional abbreviation, color, and format modifiers.
func appendLogger(buf *buffer, name string, targetLen int, color bool, mod formatModifier) {
	ascii := isASCII(name)

	if !color {
		start := buf.Len()
		appendLoggerName(buf, name, targetLen, ascii)
		if !mod.isZero() {
			applyFormatModifierASCII(buf, start, mod, ascii)
		}
		return
	}

	// Fast path for colored output with no truncation and either no padding or left-aligned padding.
	if mod.maxWidth == 0 && (mod.minWidth == 0 || mod.leftAlign) {
		buf.AppendString(loggerColor)

		start := buf.Len()
		appendLoggerName(buf, name, targetLen, ascii)

		var length int
		if mod.minWidth > 0 {
			if ascii {
				length = buf.Len() - start
			} else {
				length = utf8.RuneCount(buf.Bytes()[start:])
			}
		}

		buf.AppendString(ansiReset)

		if mod.minWidth > length {
			buf.AppendPadding(mod.minWidth - length)
		}
		return
	}

	// General colored path: truncate plain text first so ANSI escapes are never split.
	start := buf.Len()
	appendLoggerName(buf, name, targetLen, ascii)
	runeLen := applyTruncation(buf, start, mod, ascii)
	textLen := buf.Len() - start

	pad := max(mod.minWidth-runeLen, 0)
	leftPad, rightPad := pad, 0
	if mod.leftAlign {
		leftPad, rightPad = 0, pad
	}

	prefixLen := leftPad + len(loggerColor)
	*buf = slices.Grow(*buf, prefixLen+len(ansiReset)+rightPad)
	*buf = (*buf)[:start+prefixLen+textLen]
	copy((*buf)[start+prefixLen:], (*buf)[start:start+textLen])
	for i := 0; i < leftPad; i++ {
		(*buf)[start+i] = ' '
	}
	copy((*buf)[start+leftPad:], loggerColor)

	buf.AppendString(ansiReset)
	if rightPad > 0 {
		buf.AppendPadding(rightPad)
	}
}

// appendLoggerName writes name, abbreviating toward targetLen when targetLen > 0.
func appendLoggerName(buf *buffer, name string, targetLen int, ascii bool) {
	if targetLen <= 0 {
		buf.AppendString(name)
		return
	}

	if ascii {
		appendAbbreviatedASCII(buf, name, targetLen)
	} else {
		appendAbbreviated(buf, name, targetLen)
	}
}

// applyFormatModifier applies truncation and padding in place to (*buf)[start:].
func applyFormatModifier(buf *buffer, start int, mod formatModifier) {
	ascii := isASCIIBytes((*buf)[start:])
	applyFormatModifierASCII(buf, start, mod, ascii)
}

// applyFormatModifierASCII applies truncation and padding to (*buf)[start:]
// using the caller-provided ASCII fast-path flag.
func applyFormatModifierASCII(buf *buffer, start int, mod formatModifier, ascii bool) {
	runeLen := applyTruncation(buf, start, mod, ascii)
	if mod.minWidth <= runeLen {
		return
	}

	pad := mod.minWidth - runeLen
	if mod.leftAlign {
		buf.AppendPadding(pad)
		return
	}

	textLen := buf.Len() - start
	*buf = slices.Grow(*buf, pad)
	*buf = (*buf)[:start+pad+textLen]
	copy((*buf)[start+pad:], (*buf)[start:start+textLen])
	for i := 0; i < pad; i++ {
		(*buf)[start+i] = ' '
	}
}

// applyTruncation enforces mod.maxWidth on (*buf)[start:] and returns the
// resulting rune length.
func applyTruncation(buf *buffer, start int, mod formatModifier, ascii bool) int {
	data := (*buf)[start:]
	if ascii {
		n := len(data)
		if mod.maxWidth <= 0 || n <= mod.maxWidth {
			return n
		}
		if mod.truncateEnd {
			*buf = (*buf)[:start+mod.maxWidth]
		} else {
			copy(data, data[n-mod.maxWidth:])
			*buf = (*buf)[:start+mod.maxWidth]
		}
		return mod.maxWidth
	}

	runeLen := utf8.RuneCount(data)
	if mod.maxWidth <= 0 || runeLen <= mod.maxWidth {
		return runeLen
	}

	if mod.truncateEnd {
		byteIdx := 0
		for count := 0; count < mod.maxWidth; count++ {
			_, size := utf8.DecodeRune(data[byteIdx:])
			byteIdx += size
		}
		*buf = (*buf)[:start+byteIdx]
		return mod.maxWidth
	}

	dropRunes := runeLen - mod.maxWidth
	byteIdx := 0
	for count := 0; count < dropRunes; count++ {
		_, size := utf8.DecodeRune(data[byteIdx:])
		byteIdx += size
	}
	remaining := len(data) - byteIdx
	copy(data, data[byteIdx:])
	*buf = (*buf)[:start+remaining]
	return mod.maxWidth
}

// isASCIIBytes reports whether every byte in b is a 7-bit ASCII byte.
func isASCIIBytes(b []byte) bool {
	i := 0
	for i+4 <= len(b) {
		if (b[i]|b[i+1]|b[i+2]|b[i+3])&0x80 != 0 {
			return false
		}
		i += 4
	}
	for i < len(b) {
		if b[i]&0x80 != 0 {
			return false
		}
		i++
	}
	return true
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

// appendAbbreviated shortens name toward targetLen by trimming leading
// dot- or slash-separated segments to their first rune, leaving the last
// segment intact.
func appendAbbreviated(buf *buffer, name string, targetLen int) {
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

// appendError writes "\nType: message" when err is non-nil.
func appendError(buf *buffer, err error) {
	if err == nil {
		return
	}

	buf.AppendByte('\n')
	buf.AppendString(errorTypeName(err))
	buf.AppendString(": ")
	buf.appendError(err)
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

// appendStackTrace writes a non-empty stack trace starting on a new line.
func appendStackTrace(buf *buffer, stackTrace string) {
	if stackTrace == "" {
		return
	}

	if stackTrace[0] != '\n' {
		buf.AppendByte('\n')
	}

	buf.AppendString(stackTrace)
}
