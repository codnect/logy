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
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// testRecord returns a record with fixed values for formatter tests.
func testRecord() Record {
	return Record{
		Time:    time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC),
		Level:   LevelInfo,
		Message: "hello",
		Logger:  "app",
		Caller: Caller{
			defined:  true,
			file:     "/src/app/main.go",
			line:     42,
			function: "example.com/app.Run",
		},
	}
}

func TestPatternFormatter_Format(t *testing.T) {
	testCases := []struct {
		name       string
		options    PatternOptions
		modify     func(record *Record)
		wantOutput string
	}{
		{
			name:       "message",
			options:    PatternOptions{Pattern: "%s"},
			wantOutput: "hello",
		},
		{
			name:       "padded level",
			options:    PatternOptions{Pattern: "%p"},
			wantOutput: " INFO",
		},
		{
			name:       "level without padding",
			options:    PatternOptions{Pattern: "%p", NoPadding: true},
			wantOutput: "INFO",
		},
		{
			name:       "padded logger",
			options:    PatternOptions{Pattern: "%c|"},
			wantOutput: "app" + strings.Repeat(" ", loggerTargetLen-3) + "|",
		},
		{
			name:       "logger without padding",
			options:    PatternOptions{Pattern: "%c|", NoPadding: true},
			wantOutput: "app|",
		},
		{
			name:       "time with layout",
			options:    PatternOptions{Pattern: "%d{2006-01-02 15:04}"},
			wantOutput: "2026-01-02 03:04",
		},
		{
			name:       "time without layout",
			options:    PatternOptions{Pattern: "%d"},
			wantOutput: "2026-01-02T03:04:05Z",
		},
		{
			name:       "time with empty layout",
			options:    PatternOptions{Pattern: "%d{}"},
			wantOutput: "2026-01-02T03:04:05Z",
		},
		{
			name:       "time with unclosed layout",
			options:    PatternOptions{Pattern: "%d{2006"},
			wantOutput: "2026-01-02T03:04:05Z{2006",
		},
		{
			name:       "caller file and line",
			options:    PatternOptions{Pattern: "%F:%L"},
			wantOutput: "main.go:42",
		},
		{
			name:       "caller location",
			options:    PatternOptions{Pattern: "%l"},
			wantOutput: "main.go:42",
		},
		{
			name:       "caller function",
			options:    PatternOptions{Pattern: "%M"},
			wantOutput: "Run",
		},
		{
			name:    "undefined caller",
			options: PatternOptions{Pattern: "[%F%L%M%l]"},
			modify: func(record *Record) {
				record.Caller = Caller{}
			},
			wantOutput: "[]",
		},
		{
			name:       "no error",
			options:    PatternOptions{Pattern: "%e"},
			wantOutput: "",
		},
		{
			name:    "error",
			options: PatternOptions{Pattern: "%e"},
			modify: func(record *Record) {
				record.Error = errors.New("boom")
			},
			wantOutput: "\nError: boom",
		},
		{
			name:    "stack trace",
			options: PatternOptions{Pattern: "%T"},
			modify: func(record *Record) {
				record.StackTrace = "trace"
			},
			wantOutput: "\ntrace",
		},
		{
			name:    "stack trace starting with newline",
			options: PatternOptions{Pattern: "%T"},
			modify: func(record *Record) {
				record.StackTrace = "\ntrace"
			},
			wantOutput: "\ntrace",
		},
		{
			name:    "full message",
			options: PatternOptions{Pattern: "%m"},
			modify: func(record *Record) {
				record.Error = errors.New("boom")
				record.StackTrace = "trace"
			},
			wantOutput: "hello\nError: boom\ntrace",
		},
		{
			name:       "constant verbs",
			options:    PatternOptions{Pattern: "100%% %s%n"},
			wantOutput: "100% hello\n",
		},
		{
			name:       "process id",
			options:    PatternOptions{Pattern: "%i"},
			wantOutput: fmt.Sprintf("%04d", processID),
		},
		{
			name:       "process name",
			options:    PatternOptions{Pattern: "%N"},
			wantOutput: processName,
		},
		{
			name:       "unknown verb",
			options:    PatternOptions{Pattern: "%q %s"},
			wantOutput: "%q hello",
		},
		{
			name:       "trailing percent",
			options:    PatternOptions{Pattern: "%s%"},
			wantOutput: "hello%",
		},
		{
			name:       "empty pattern uses default",
			options:    PatternOptions{},
			wantOutput: "2026-01-02 03:04:05.123456  INFO app" + strings.Repeat(" ", loggerTargetLen-3) + " : hello\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			record := testRecord()
			if tc.modify != nil {
				tc.modify(&record)
			}

			formatter := NewPatternFormatter(tc.options)

			// when
			output, err := formatter.Format(context.Background(), record)

			// then
			assert.NoError(t, err)
			assert.Equal(t, tc.wantOutput, string(output))
		})
	}
}

func TestPatternFormatter_Color(t *testing.T) {
	testCases := []struct {
		name       string
		options    PatternOptions
		wantOutput string
	}{
		{
			name:       "colored level",
			options:    PatternOptions{Pattern: "%p", Color: true, NoPadding: true},
			wantOutput: "\x1b[32mINFO\x1b[0m",
		},
		{
			name:       "colored logger",
			options:    PatternOptions{Pattern: "%c", Color: true, NoPadding: true},
			wantOutput: "\x1b[36mapp\x1b[0m",
		},
		{
			name:       "color disabled in options",
			options:    PatternOptions{Pattern: "%p %c", NoPadding: true},
			wantOutput: "INFO app",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			formatter := NewPatternFormatter(tc.options)

			// when
			output, err := formatter.Format(context.Background(), testRecord())

			// then
			assert.NoError(t, err)
			assert.Equal(t, tc.wantOutput, string(output))
		})
	}
}

func TestDefaultPatternOptions(t *testing.T) {
	// when
	options := DefaultPatternOptions()

	// then
	assert.Equal(t, DefaultPatternFormat, options.Pattern)
	assert.False(t, options.Color)
	assert.False(t, options.NoPadding)
}

func TestAppendAbbreviated(t *testing.T) {
	testCases := []struct {
		name      string
		value     string
		targetLen int
		wantValue string
	}{
		{
			name:      "shorter than target",
			value:     "app",
			targetLen: 10,
			wantValue: "app",
		},
		{
			name:      "equal to target",
			value:     "aaaa/bbbb",
			targetLen: 9,
			wantValue: "aaaa/bbbb",
		},
		{
			name:      "no separator",
			value:     "abcdefghijk",
			targetLen: 5,
			wantValue: "abcdefghijk",
		},
		{
			name:      "partially abbreviated",
			value:     "aaaa/bbbb/cccc",
			targetLen: 10,
			wantValue: "a/bbb/cccc",
		},
		{
			name:      "last segment is kept",
			value:     "aa.bb.cccccccccc",
			targetLen: 5,
			wantValue: "a.b.cccccccccc",
		},
		{
			name:      "multi-byte runes",
			value:     "ğğğğ/şşşş/çççç",
			targetLen: 10,
			wantValue: "ğ/şşş/çççç",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			appendAbbreviated(buf, tc.value, tc.targetLen)

			// then
			assert.Equal(t, tc.wantValue, buf.String())
		})
	}
}

type testError struct{}

func (testError) Error() string {
	return "test error"
}

func TestErrorTypeName(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		wantName string
	}{
		{
			name:     "nil error",
			err:      nil,
			wantName: defaultErrorTypeName,
		},
		{
			name:     "errors.New",
			err:      errors.New("boom"),
			wantName: defaultErrorTypeName,
		},
		{
			name:     "wrapped error",
			err:      fmt.Errorf("wrap: %w", errors.New("boom")),
			wantName: "fmt.wrapError",
		},
		{
			name:     "pointer error type",
			err:      &fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist},
			wantName: "fs.PathError",
		},
		{
			name:     "value error type",
			err:      testError{},
			wantName: "logy.testError",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			name := errorTypeName(tc.err)

			// then
			assert.Equal(t, tc.wantName, name)
		})
	}
}
