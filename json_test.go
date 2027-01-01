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
	"math"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type jsonMarshalerError struct {
	Code int `json:"code"`
}

func (e jsonMarshalerError) Error() string {
	return "marshaler error"
}

func (e jsonMarshalerError) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Code int `json:"code"`
	}{Code: e.Code})
}

func testJSONRecord() Record {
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

func TestDefaultJSONOptions(t *testing.T) {
	// given

	// when
	opts := DefaultJSONOptions()

	// then
	assert.Equal(t, JSONOptions{}, opts)
}

func TestNewJSONFormatter(t *testing.T) {
	testCases := []struct {
		name    string
		opts    JSONOptions
		wantErr error
	}{
		{
			name: "default options",
			opts: DefaultJSONOptions(),
		},
		{
			name:    "unknown excluded key",
			opts:    JSONOptions{ExcludedKeys: []string{"unknown"}},
			wantErr: errors.New(`logy: cannot exclude unknown JSON key "unknown"`),
		},
		{
			name:    "unknown override key",
			opts:    JSONOptions{KeyOverrides: map[string]string{"unknown": "x"}},
			wantErr: errors.New(`logy: cannot override unknown JSON key "unknown"`),
		},
		{
			name:    "empty override value",
			opts:    JSONOptions{KeyOverrides: map[string]string{LevelKey: ""}},
			wantErr: errors.New(`logy: empty override for JSON key "level"`),
		},
		{
			name:    "invalid UTF-8 override value",
			opts:    JSONOptions{KeyOverrides: map[string]string{LevelKey: "\xff"}},
			wantErr: errors.New(`logy: override for JSON key "level" contains invalid UTF-8`),
		},
		{
			name:    "duplicate key from override",
			opts:    JSONOptions{KeyOverrides: map[string]string{LevelKey: MessageKey}},
			wantErr: errors.New(`logy: duplicate JSON key "message"`),
		},
		{
			name:    "empty additional field key",
			opts:    JSONOptions{AdditionalFields: map[string]any{"": "v"}},
			wantErr: errors.New("logy: empty additional JSON key"),
		},
		{
			name:    "invalid UTF-8 additional field key",
			opts:    JSONOptions{AdditionalFields: map[string]any{"\xff": "v"}},
			wantErr: errors.New(`logy: additional JSON key "\xff" contains invalid UTF-8`),
		},
		{
			name:    "duplicate additional field key",
			opts:    JSONOptions{AdditionalFields: map[string]any{MessageKey: "v"}},
			wantErr: errors.New(`logy: duplicate JSON key "message"`),
		},
		{
			name:    "unmarshalable additional field value",
			opts:    JSONOptions{AdditionalFields: map[string]any{"bad": func() {}}},
			wantErr: errors.New(`logy: encode additional JSON field "bad": json: unsupported type: func()`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			formatter, err := NewJSONFormatter(tc.opts)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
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
		opts       JSONOptions
		ctx        context.Context
		modify     func(r *Record)
		wantOutput string
	}{
		{
			name:       "default record with caller",
			opts:       DefaultJSONOptions(),
			wantOutput: `{"timestamp":"2026-01-02T03:04:05.123456Z","level":"INFO","logger":"go.codnect.io/anyproject","message":"hello world","caller":{"file":"test.go","line":42,"function":"Test"}}` + "\n",
		},
		{
			name: "with error, stack trace, context, and additional fields",
			opts: JSONOptions{
				ExcludedKeys: []string{TimestampKey, LoggerKey, CallerKey},
				KeyOverrides: map[string]string{LevelKey: "severity"},
				AdditionalFields: map[string]any{
					"err":  errors.New("plain"),
					"jerr": jsonMarshalerError{Code: 500},
					"svc":  "api",
				},
			},
			ctx: WithValue(WithValue(context.Background(), "req", "123"), "user", "alice"),
			modify: func(r *Record) {
				r.Error = errors.New("boom")
				r.StackTrace = "main.run()\n    main.go:10"
			},
			wantOutput: `{"severity":"INFO","message":"hello world","error":"boom","stackTrace":"main.run()\n    main.go:10","context":{"req":"123","user":"alice"},"err":"plain","jerr":{"code":500},"svc":"api"}` + "\n",
		},
		{
			name: "excluded context keys partially omitted",
			opts: JSONOptions{
				ExcludedKeys:        []string{TimestampKey, LevelKey, LoggerKey, MessageKey, CallerKey},
				ExcludedContextKeys: []string{"secret"},
			},
			ctx:        WithValue(WithValue(WithValue(context.Background(), "req", "1"), "secret", "x"), "user", "bob"),
			wantOutput: `{"context":{"req":"1","user":"bob"}}` + "\n",
		},
		{
			name: "all context keys excluded omits context object",
			opts: JSONOptions{
				ExcludedKeys:        []string{TimestampKey, LevelKey, LoggerKey, MessageKey, CallerKey},
				ExcludedContextKeys: []string{"secret"},
			},
			ctx:        WithValue(context.Background(), "secret", "x"),
			wantOutput: "{}\n",
		},
		{
			name: "invalid level falls back to Level.String",
			opts: JSONOptions{ExcludedKeys: []string{TimestampKey, LoggerKey, MessageKey, CallerKey}},
			modify: func(r *Record) {
				r.Level = Level(99)
			},
			wantOutput: `{"level":"Level(99)"}` + "\n",
		},
		{
			name: "all keys excluded with additional fields only",
			opts: JSONOptions{
				ExcludedKeys:     []string{TimestampKey, LevelKey, LoggerKey, MessageKey, CallerKey},
				AdditionalFields: map[string]any{"env": "prod"},
			},
			wantOutput: `{"env":"prod"}` + "\n",
		},
		{
			name:       "all keys excluded produces empty object",
			opts:       JSONOptions{ExcludedKeys: []string{TimestampKey, LevelKey, LoggerKey, MessageKey, CallerKey}},
			wantOutput: "{}\n",
		},
		{
			name: "message is escaped",
			opts: JSONOptions{ExcludedKeys: []string{TimestampKey, LevelKey, LoggerKey, CallerKey}},
			modify: func(r *Record) {
				r.Message = "say \"hi\"\n"
			},
			wantOutput: `{"message":"say \"hi\"\n"}` + "\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			record := testJSONRecord()
			if tc.modify != nil {
				tc.modify(&record)
			}
			formatter, err := NewJSONFormatter(tc.opts)
			require.NoError(t, err)

			// when
			output, err := formatter.Format(tc.ctx, nil, record)

			// then
			require.NoError(t, err)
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
		{name: "plain", value: "hello", wantOutput: `"hello"`, wantValue: "hello"},
		{name: "empty", value: "", wantOutput: `""`, wantValue: ""},
		{name: "quote and backslash", value: `a"b\c`, wantOutput: `"a\"b\\c"`, wantValue: `a"b\c`},
		{name: "control characters", value: "\b\f\n\r\t", wantOutput: `"\b\f\n\r\t"`, wantValue: "\b\f\n\r\t"},
		{name: "other control character", value: "a\x01b", wantOutput: `"a\u0001b"`, wantValue: "a\x01b"},
		{name: "multi-byte runes", value: "ğüşiöç", wantOutput: `"ğüşiöç"`, wantValue: "ğüşiöç"},
		{name: "invalid UTF-8", value: "a\xffb", wantOutput: `"a` + backslash + `ufffdb"`, wantValue: "a" + string(utf8.RuneError) + "b"},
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
			require.NoError(t, json.Unmarshal(buf.Bytes(), &decoded))
			assert.Equal(t, tc.wantValue, decoded)
		})
	}
}

func TestAppendJSONAny(t *testing.T) {
	tm := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	testCases := []struct {
		name     string
		value    any
		wantJSON string
	}{
		{name: "nil", value: nil, wantJSON: "null"},
		{name: "string", value: "abc", wantJSON: `"abc"`},
		{name: "bool", value: true, wantJSON: "true"},
		{name: "int", value: -1, wantJSON: "-1"},
		{name: "int8", value: int8(2), wantJSON: "2"},
		{name: "int16", value: int16(3), wantJSON: "3"},
		{name: "int32", value: int32(4), wantJSON: "4"},
		{name: "int64", value: int64(5), wantJSON: "5"},
		{name: "uint", value: uint(1), wantJSON: "1"},
		{name: "uint8", value: uint8(2), wantJSON: "2"},
		{name: "uint16", value: uint16(3), wantJSON: "3"},
		{name: "uint32", value: uint32(4), wantJSON: "4"},
		{name: "uint64", value: uint64(5), wantJSON: "5"},
		{name: "float32", value: float32(1.5), wantJSON: "1.5"},
		{name: "float64", value: 2.25, wantJSON: "2.25"},
		{name: "NaN", value: math.NaN(), wantJSON: `"NaN"`},
		{name: "positive inf", value: math.Inf(1), wantJSON: `"+Inf"`},
		{name: "negative inf", value: math.Inf(-1), wantJSON: `"-Inf"`},
		{name: "time", value: tm, wantJSON: `"2026-01-02T03:04:05Z"`},
		{name: "nil strings", value: []string(nil), wantJSON: "null"},
		{name: "strings", value: []string{"a", "b"}, wantJSON: `["a","b"]`},
		{name: "nil bools", value: []bool(nil), wantJSON: "null"},
		{name: "bools", value: []bool{true, false}, wantJSON: `[true,false]`},
		{name: "nil ints", value: []int(nil), wantJSON: "null"},
		{name: "ints", value: []int{1, -2}, wantJSON: `[1,-2]`},
		{name: "nil int64s", value: []int64(nil), wantJSON: "null"},
		{name: "int64s", value: []int64{10, 20}, wantJSON: `[10,20]`},
		{name: "nil uint64s", value: []uint64(nil), wantJSON: "null"},
		{name: "uint64s", value: []uint64{1, 2}, wantJSON: `[1,2]`},
		{name: "nil float64s", value: []float64(nil), wantJSON: "null"},
		{name: "float64s", value: []float64{1.5, math.NaN()}, wantJSON: `[1.5,"NaN"]`},
		{name: "nil times", value: []time.Time(nil), wantJSON: "null"},
		{name: "times", value: []time.Time{tm, tm}, wantJSON: `["2026-01-02T03:04:05Z","2026-01-02T03:04:05Z"]`},
		{name: "plain error", value: errors.New("boom"), wantJSON: `"boom"`},
		{name: "typed nil error", value: (*AnyError)(nil), wantJSON: `"<nil>"`},
		{name: "json marshaler error", value: jsonMarshalerError{Code: 404}, wantJSON: `{"code":404}`},
		{name: "struct", value: struct{ A int }{A: 1}, wantJSON: `{"A":1}`},
		{name: "unmarshalable fallback", value: func() {}, wantJSON: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			appendJSONAny(buf, tc.value)

			// then
			assert.True(t, json.Valid(buf.Bytes()), buf.String())
			if tc.wantJSON != "" {
				assert.Equal(t, tc.wantJSON, buf.String())
			}
		})
	}
}
