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
	"errors"
	"github.com/stretchr/testify/require"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestNewJSONFormatter(t *testing.T) {
	testCases := []struct {
		name    string
		options JSONOptions
		wantErr string
	}{
		{
			name:    "default options",
			options: DefaultJSONOptions(),
		},
		{
			name:    "unknown excluded key",
			options: JSONOptions{ExcludedKeys: []string{"missing"}},
			wantErr: `cannot exclude unknown JSON key "missing"`,
		},
		{
			name:    "unknown overridden key",
			options: JSONOptions{KeyOverrides: map[string]string{"missing": "x"}},
			wantErr: `cannot override unknown JSON key "missing"`,
		},
		{
			name:    "empty override",
			options: JSONOptions{KeyOverrides: map[string]string{LevelKey: ""}},
			wantErr: `override of JSON key "level" is empty`,
		},
		{
			name:    "invalid UTF-8 override",
			options: JSONOptions{KeyOverrides: map[string]string{LevelKey: "\xff"}},
			wantErr: `override of JSON key "level" contains invalid UTF-8`,
		},
		{
			name:    "override duplicates another key",
			options: JSONOptions{KeyOverrides: map[string]string{LevelKey: MessageKey}},
			wantErr: `duplicate JSON key "message"`,
		},
		{
			name: "override of an excluded key's name is allowed",
			options: JSONOptions{
				ExcludedKeys: []string{MessageKey},
				KeyOverrides: map[string]string{LevelKey: MessageKey},
			},
		},
		{
			name:    "empty additional key",
			options: JSONOptions{AdditionalFields: map[string]any{"": 1}},
			wantErr: "additional JSON field has an empty key",
		},
		{
			name:    "invalid UTF-8 additional key",
			options: JSONOptions{AdditionalFields: map[string]any{"\xff": 1}},
			wantErr: "contains invalid UTF-8",
		},
		{
			name:    "additional key duplicates a default key",
			options: JSONOptions{AdditionalFields: map[string]any{LevelKey: 1}},
			wantErr: `duplicate JSON key "level"`,
		},
		{
			name:    "additional value cannot be encoded",
			options: JSONOptions{AdditionalFields: map[string]any{"fn": func() {}}},
			wantErr: `cannot encode additional JSON field "fn"`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			formatter, err := NewJSONFormatter(tc.options)

			// then
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				assert.Nil(t, formatter)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, formatter)
		})
	}
}

func TestJSONFormatter_Format(t *testing.T) {
	testCases := []struct {
		name       string
		options    JSONOptions
		modify     func(record *Record)
		wantOutput string
	}{
		{
			name:    "default keys",
			options: DefaultJSONOptions(),
			modify: func(record *Record) {
				record.Caller = Caller{}
			},
			wantOutput: `{"timestamp":"2026-01-02T03:04:05.123456Z","level":"INFO","logger":"app","message":"hello"}` + "\n",
		},
		{
			name:    "error, stack trace and caller",
			options: JSONOptions{ExcludedKeys: []string{TimestampKey, LevelKey, LoggerKey}},
			modify: func(record *Record) {
				record.Error = errors.New("boom")
				record.StackTrace = "trace"
			},
			wantOutput: `{"message":"hello","error":"boom","stackTrace":"trace","caller":{"file":"main.go","line":42,"function":"Run"}}` + "\n",
		},
		{
			name: "renamed keys",
			options: JSONOptions{
				ExcludedKeys: []string{TimestampKey, LoggerKey, CallerKey},
				KeyOverrides: map[string]string{LevelKey: "severity", MessageKey: "msg"},
			},
			wantOutput: `{"severity":"INFO","msg":"hello"}` + "\n",
		},
		{
			name: "additional fields are sorted",
			options: JSONOptions{
				ExcludedKeys:     []string{TimestampKey, LevelKey, LoggerKey, CallerKey},
				AdditionalFields: map[string]any{"b": 1, "a": "x"},
			},
			wantOutput: `{"message":"hello","a":"x","b":1}` + "\n",
		},
		{
			name: "only additional fields",
			options: JSONOptions{
				ExcludedKeys: []string{
					TimestampKey, LevelKey, LoggerKey, MessageKey,
					ErrorKey, StackTraceKey, CallerKey,
				},
				AdditionalFields: map[string]any{"a": "x"},
			},
			wantOutput: `{"a":"x"}` + "\n",
		},
		{
			name: "all keys excluded",
			options: JSONOptions{
				ExcludedKeys: []string{
					TimestampKey, LevelKey, LoggerKey, MessageKey,
					ErrorKey, StackTraceKey, CallerKey,
				},
			},
			wantOutput: "{}\n",
		},
		{
			name:    "message is escaped",
			options: JSONOptions{ExcludedKeys: []string{TimestampKey, LevelKey, LoggerKey, CallerKey}},
			modify: func(record *Record) {
				record.Message = "say \"hi\"\n"
			},
			wantOutput: `{"message":"say \"hi\"\n"}` + "\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			record := testRecord()
			if tc.modify != nil {
				tc.modify(&record)
			}

			formatter, err := NewJSONFormatter(tc.options)
			assert.NoError(t, err)

			// when
			output, err := formatter.Format(context.Background(), record)

			// then
			assert.NoError(t, err)
			assert.Equal(t, tc.wantOutput, string(output))
			assert.True(t, json.Valid(output))
		})
	}
}

func TestAppendJSONString(t *testing.T) {
	const backslash = `\`

	testCases := []struct {
		name       string
		value      string
		wantOutput string
		wantValue  string
	}{
		{
			name:       "plain",
			value:      "hello",
			wantOutput: `"hello"`,
			wantValue:  "hello",
		},
		{
			name:       "empty",
			value:      "",
			wantOutput: `""`,
			wantValue:  "",
		},
		{
			name:       "quote and backslash",
			value:      `a"b\c`,
			wantOutput: `"a\"b\\c"`,
			wantValue:  `a"b\c`,
		},
		{
			name:       "control characters",
			value:      "\b\f\n\r\t",
			wantOutput: `"\b\f\n\r\t"`,
			wantValue:  "\b\f\n\r\t",
		},
		{
			name:       "other control character",
			value:      "a\x01b",
			wantOutput: `"a\u0001b"`,
			wantValue:  "a\x01b",
		},
		{
			name:       "multi-byte runes",
			value:      "ğüşiöç",
			wantOutput: `"ğüşiöç"`,
			wantValue:  "ğüşiöç",
		},
		{
			name:       "invalid UTF-8",
			value:      "a\xffb",
			wantOutput: `"a` + backslash + `ufffdb"`,
			wantValue:  "a" + string(utf8.RuneError) + "b",
		},
		{
			name:       "line and paragraph separators",
			value:      "a" + string(rune(0x2028)) + "b" + string(rune(0x2029)) + "c",
			wantOutput: `"a` + backslash + `u2028b` + backslash + `u2029c"`,
			wantValue:  "a" + string(rune(0x2028)) + "b" + string(rune(0x2029)) + "c",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			appendJSONString(buf, tc.value)

			// then
			assert.Equal(t, tc.wantOutput, buf.String())

			var decoded string
			assert.NoError(t, json.Unmarshal(buf.Bytes(), &decoded))
			assert.Equal(t, tc.wantValue, decoded)
		})
	}
}

func TestJSONCallerKeepsReceiver(t *testing.T) {
	formatter, err := NewJSONFormatter(DefaultJSONOptions())
	require.NoError(t, err)
	output, err := formatter.Format(context.Background(), Record{
		Level:  LevelInfo,
		Caller: Caller{defined: true, function: "codnect.io/logy.(*Logger).Info"},
	})
	require.NoError(t, err)
	require.Contains(t, string(output), `"function":"(*Logger).Info"`)
}

func TestFormattersHandleTypedNilAndPanickingErrors(t *testing.T) {
	var nilError *pointerError
	jsonFormatter, err := NewJSONFormatter(DefaultJSONOptions())
	require.NoError(t, err)
	for _, formatter := range []Formatter{NewPatternFormatter(DefaultPatternOptions()), jsonFormatter} {
		for _, tc := range []struct {
			err  error
			want string
		}{
			{nilError, "<nil>"},
			{panickingError{}, "%!v(PANIC=Error method: boom)"},
		} {
			require.NotPanics(t, func() {
				output, err := formatter.Format(context.Background(), Record{Level: LevelError, Error: tc.err})
				require.NoError(t, err)
				require.Contains(t, string(output), tc.want)
			})
		}
	}
}

type panickingError struct{}

func (panickingError) Error() string { panic("boom") }
