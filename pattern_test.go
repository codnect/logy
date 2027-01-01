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
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type customPatternError struct {
	msg string
}

func (e *customPatternError) Error() string {
	return e.msg
}

func testPatternRecord() Record {
	return Record{
		Time:    time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC),
		Level:   LevelInfo,
		Message: "hello world",
		Logger:  "go.codnect.io/anyproject",
		Caller: Caller{
			defined:  true,
			file:     "/home/user/anyproject/test.go",
			line:     42,
			function: "go.codnect.io/anyproject.Test",
		},
	}
}

func TestDefaultPatternOptions(t *testing.T) {
	// given

	// when
	opts := DefaultPatternOptions()

	// then
	assert.Equal(t, DefaultPatternFormat, opts.Pattern)
	assert.False(t, opts.Color)
}

func TestPatternFormatter_Format(t *testing.T) {
	testCases := []struct {
		name     string
		opts     PatternOptions
		ctx      context.Context
		modify   func(r *Record)
		wantText string
	}{
		{
			name:     "empty pattern uses default format",
			opts:     PatternOptions{},
			wantText: "2026-01-02 03:04:05.123456  INFO go.codnect.io/anyproject                 : hello world\n",
		},
		{
			name:     "date layouts",
			opts:     PatternOptions{Pattern: "%d|%d{}|%d{" + time.RFC3339 + "}|%d{" + time.RFC3339Nano + "}|%d{2006/01/02}"},
			wantText: "2026-01-02 03:04:05.123456|2026-01-02 03:04:05.123456|2026-01-02T03:04:05Z|2026-01-02T03:04:05.123456Z|2026/01/02",
		},
		{
			name:     "all caller verbs defined",
			opts:     PatternOptions{Pattern: "%F|%L|%M|%l"},
			wantText: "test.go|42|Test|test.go:42",
		},
		{
			name: "caller verbs when undefined",
			opts: PatternOptions{Pattern: "%F|%L|%M|%l"},
			modify: func(r *Record) {
				r.Caller = Caller{}
			},
			wantText: "|||",
		},
		{
			name: "error and stack trace verbs",
			opts: PatternOptions{Pattern: "%s%e%T"},
			modify: func(r *Record) {
				r.Error = errors.New("boom")
				r.StackTrace = "main.run()\n    main.go:10"
			},
			wantText: "hello world\nError: boom\nmain.run()\n    main.go:10",
		},
		{
			name: "full message verb with custom error and leading newline stack trace",
			opts: PatternOptions{Pattern: "%m"},
			modify: func(r *Record) {
				r.Error = &customPatternError{msg: "failed"}
				r.StackTrace = "\nmain.run()\n    main.go:10"
			},
			wantText: "hello world\nlogy.customPatternError: failed\nmain.run()\n    main.go:10",
		},
		{
			name:     "context values and entries",
			opts:     PatternOptions{Pattern: "%x|%x{req}|%x{missing}|%X|%X{user}|%X{missing}"},
			ctx:      WithValue(WithValue(context.Background(), "req", "r1"), "user", "alice"),
			wantText: "r1, alice|r1||req=r1, user=alice|user=alice|",
		},
		{
			name:     "context verbs with nil context",
			opts:     PatternOptions{Pattern: "%x|%X"},
			ctx:      nil,
			wantText: "|",
		},
		{
			name:     "constants and literals",
			opts:     PatternOptions{Pattern: "%i|%N|%%|%n|%z|abc%"},
			wantText: fmt.Sprintf("%04d|%s|%%|\n|%%z|abc%%", processID, processName),
		},
		{
			name:     "constant with width modifier",
			opts:     PatternOptions{Pattern: "%3%|%-3%"},
			wantText: "  %|%  ",
		},
		{
			name:     "format modifiers on message",
			opts:     PatternOptions{Pattern: "%15s|%-15s|%.5s|%.-5s|%7.5s|%-7.-5s"},
			wantText: "    hello world|hello world    |world|hello|  world|hello  ",
		},
		{
			name: "format modifiers on UTF-8 message",
			opts: PatternOptions{Pattern: "%.3s|%.-3s|%5.-3s|%-5.3s"},
			modify: func(r *Record) {
				r.Message = "ğüşiöç"
			},
			wantText: "iöç|ğüş|  ğüş|iöç  ",
		},
		{
			name:     "incomplete format modifiers treated as literal",
			opts:     PatternOptions{Pattern: "%-x|%.s|%-5.|%5"},
			wantText: "%-x|%.s|%-5.|%5",
		},
		{
			name:     "logger abbreviation ASCII and invalid brace arg",
			opts:     PatternOptions{Pattern: "%c{12}|%c{abc}|%c{0}"},
			wantText: "g.c.i/anyproject|go.codnect.io/anyproject{abc}|go.codnect.io/anyproject{0}",
		},
		{
			name: "logger abbreviation without separators and short name",
			opts: PatternOptions{Pattern: "%c{5}|%c{50}"},
			modify: func(r *Record) {
				r.Logger = "longlogger"
			},
			wantText: "longlogger|longlogger",
		},
		{
			name: "logger abbreviation UTF-8",
			opts: PatternOptions{Pattern: "%c{10}"},
			modify: func(r *Record) {
				r.Logger = "ğüşiöç.şirket/servis"
			},
			wantText: "ğ.ş/servis",
		},
		{
			name: "logger abbreviation UTF-8 short and no separator",
			opts: PatternOptions{Pattern: "%c{5}|%c{20}"},
			modify: func(r *Record) {
				r.Logger = "ğüşiöçğüş"
			},
			wantText: "ğüşiöçğüş|ğüşiöçğüş",
		},
		{
			name: "colored levels plain, padded, custom width, truncated, and invalid",
			opts: PatternOptions{Pattern: "%p|%5p|%-6p|%6.3p|%-6.-3p", Color: true},
			wantText: "\x1b[32mINFO\x1b[0m| \x1b[32mINFO\x1b[0m|\x1b[32mINFO\x1b[0m  |" +
				"   \x1b[32mNFO\x1b[0m|\x1b[32mINF\x1b[0m   ",
		},
		{
			name: "invalid level plain and colored",
			opts: PatternOptions{Pattern: "%p|%10p", Color: true},
			modify: func(r *Record) {
				r.Level = Level(99)
			},
			wantText: "Level(99)| Level(99)",
		},
		{
			name:     "colored logger fast path and general path",
			opts:     PatternOptions{Pattern: "%c|%-10c|%10c|%.4c|%-6.-4c", Color: true},
			modify:   func(r *Record) { r.Logger = "app/svc" },
			wantText: "\x1b[36mapp/svc\x1b[0m|\x1b[36mapp/svc\x1b[0m   |   \x1b[36mapp/svc\x1b[0m|\x1b[36m/svc\x1b[0m|\x1b[36mapp/\x1b[0m  ",
		},
		{
			name:     "colored UTF-8 logger fast path",
			opts:     PatternOptions{Pattern: "%-8c", Color: true},
			modify:   func(r *Record) { r.Logger = "ğüşi" },
			wantText: "\x1b[36mğüşi\x1b[0m    ",
		},
		{
			name:     "unclosed placeholder brace kept as literal",
			opts:     PatternOptions{Pattern: "%d{unclosed"},
			wantText: "2026-01-02 03:04:05.123456{unclosed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			record := testPatternRecord()
			if tc.modify != nil {
				tc.modify(&record)
			}
			formatter := NewPatternFormatter(tc.opts)

			// when
			output, err := formatter.Format(tc.ctx, nil, record)

			// then
			require.NoError(t, err)
			assert.Equal(t, tc.wantText, string(output))
		})
	}
}

func TestPatternFormatter_FormatAppendsToDst(t *testing.T) {
	// given
	formatter := NewPatternFormatter(PatternOptions{Pattern: "%p %s"})
	record := testPatternRecord()
	dst := []byte("prefix: ")

	// when
	output, err := formatter.Format(context.Background(), dst, record)

	// then
	require.NoError(t, err)
	assert.Equal(t, "prefix: INFO hello world", string(output))
}

func TestDefaultProcessName(t *testing.T) {
	testCases := []struct {
		name     string
		args     []string
		wantName string
	}{
		{name: "empty args", args: nil, wantName: ""},
		{name: "empty first arg", args: []string{""}, wantName: ""},
		{name: "path arg", args: []string{"/usr/local/bin/anyapp"}, wantName: "anyapp"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			origArgs := os.Args
			t.Cleanup(func() { os.Args = origArgs })
			os.Args = tc.args

			// when
			got := defaultProcessName()

			// then
			assert.Equal(t, tc.wantName, got)
		})
	}
}

func TestErrorTypeName(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		wantName string
	}{
		{name: "nil error", err: nil, wantName: defaultErrorTypeName},
		{name: "standard error", err: errors.New("boom"), wantName: defaultErrorTypeName},
		{name: "custom pointer error", err: &customPatternError{msg: "fail"}, wantName: "logy.customPatternError"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			got := errorTypeName(tc.err)

			// then
			assert.Equal(t, tc.wantName, got)
		})
	}
}

func TestParseFormatModifier_CapsHugeWidths(t *testing.T) {
	testCases := []struct {
		name     string
		pattern  string
		wantMin  int
		wantMax  int
		wantVerb byte
	}{
		{
			name:     "huge minWidth capped at maxFormatWidth",
			pattern:  "%999999999999999999999s",
			wantMin:  maxFormatWidth,
			wantMax:  0,
			wantVerb: 's',
		},
		{
			name:     "huge maxWidth capped at maxFormatWidth",
			pattern:  "%.999999999999999999999s",
			wantMin:  0,
			wantMax:  maxFormatWidth,
			wantVerb: 's',
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			mod, next, ok := parseFormatModifier(tc.pattern, 1)

			// then
			require.True(t, ok)
			assert.Equal(t, tc.wantMin, mod.minWidth)
			assert.Equal(t, tc.wantMax, mod.maxWidth)
			assert.Equal(t, tc.wantVerb, tc.pattern[next])
		})
	}
}
