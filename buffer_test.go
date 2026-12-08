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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type AnyStringer struct {
	value string
}

func (s AnyStringer) String() string {
	return s.value
}

type AnyTextMarshaler struct {
	value string
	error error
}

func (m AnyTextMarshaler) MarshalText() ([]byte, error) {
	if m.error != nil {
		return nil, m.error
	}

	return []byte(m.value), nil
}

func TestBuffer_AppendPadding(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendPadding(10)

	// then
	assert.Equal(t, 10, buf.Len())
	assert.Equal(t, strings.Repeat(" ", 10), buf.String())
}

func TestBuffer_Append(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.Append([]byte{'a', 'b', 'c'})

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "abc", buf.String())
}

func TestBuffer_AppendByte(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendByte('a')
	buf.AppendByte('b')
	buf.AppendByte('c')

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "abc", buf.String())
}

func TestBuffer_AppendString(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendString("abc")

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "abc", buf.String())
}

func TestBuffer_AppendInt(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendInt(123)

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "123", buf.String())
}

func TestBuffer_AppendIntWidth(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendIntWidth(5, 3)

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "005", buf.String())
}

func TestBuffer_AppendUint(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendUint(123)

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "123", buf.String())
}

func TestBuffer_AppendBool(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendBool(true)

	// then
	assert.Equal(t, 4, buf.Len())
	assert.Equal(t, "true", buf.String())
}

func TestBuffer_AppendFloat(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	buf.AppendFloat(3.14, 64)

	// then
	assert.Equal(t, 4, buf.Len())
	assert.Equal(t, "3.14", buf.String())
}

func TestBuffer_AppendTime(t *testing.T) {
	// when
	buf := newBuffer()

	// given
	tm := time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)
	buf.AppendTime(tm)

	// then
	assert.Equal(t, 20, buf.Len())
	assert.Equal(t, "2024-06-01T12:00:00Z", buf.String())
}

func TestBuffer_AppendTimeLayout(t *testing.T) {
	testCases := []struct {
		name     string
		time     time.Time
		layout   string
		expected string
	}{
		{
			name:     "RFC3339",
			time:     time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC),
			layout:   time.RFC3339,
			expected: "2024-06-01T12:00:00Z",
		},
		{
			name:     "CustomLayout",
			time:     time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC),
			layout:   "2006-01-02 15:04:05",
			expected: "2024-06-01 12:00:00",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()

			// when
			buf.AppendTimeLayout(tc.time, tc.layout)

			// then
			assert.Equal(t, tc.expected, buf.String())
		})
	}
}

func TestBuffer_AppendAny(t *testing.T) {
	testCases := []struct {
		name     string
		value    any
		expected string
	}{
		{
			name:     "nil",
			value:    nil,
			expected: "<nil>",
		},
		{
			name:     "string",
			value:    "abc",
			expected: "abc",
		},
		{
			name:     "bytes",
			value:    []byte{'a', 'b', 'c'},
			expected: "abc",
		},
		{
			name:     "bool true",
			value:    true,
			expected: "true",
		},
		{
			name:     "bool false",
			value:    false,
			expected: "false",
		},
		{
			name:     "int",
			value:    123,
			expected: "123",
		},
		{
			name:     "int8",
			value:    int8(123),
			expected: "123",
		},
		{
			name:     "int16",
			value:    int16(123),
			expected: "123",
		},
		{
			name:     "int32",
			value:    int32(123),
			expected: "123",
		},
		{
			name:     "int64",
			value:    int64(123),
			expected: "123",
		},
		{
			name:     "negative int",
			value:    -123,
			expected: "-123",
		},
		{
			name:     "uint",
			value:    uint(123),
			expected: "123",
		},
		{
			name:     "uint8",
			value:    uint8(123),
			expected: "123",
		},
		{
			name:     "uint16",
			value:    uint16(123),
			expected: "123",
		},
		{
			name:     "uint32",
			value:    uint32(123),
			expected: "123",
		},
		{
			name:     "uint64",
			value:    uint64(123),
			expected: "123",
		},
		{
			name:     "float32",
			value:    float32(3.14),
			expected: "3.14",
		},
		{
			name:     "float64",
			value:    float64(3.14),
			expected: "3.14",
		},
		{
			name:     "time",
			value:    time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC),
			expected: "2024-06-01T12:00:00Z",
		},
		{
			name:     "error",
			value:    errors.New("something went wrong"),
			expected: "something went wrong",
		},
		{
			name: "stringer",
			value: AnyStringer{
				value: "any value",
			},
			expected: "any value",
		},
		{
			name: "text marshaler",
			value: AnyTextMarshaler{
				value: "any value",
			},
			expected: "any value",
		},
		{
			name: "text marshaler error",
			value: AnyTextMarshaler{
				error: errors.New("marshal error"),
			},
			expected: "",
		},
		{
			name:     "struct",
			value:    struct{ Name string }{Name: "abc"},
			expected: "{abc}",
		},
		{
			name:     "slice",
			value:    []int{1, 2, 3},
			expected: "[1 2 3]",
		},
		{
			name:     "map",
			value:    map[string]int{"a": 1, "b": 2},
			expected: "map[a:1 b:2]",
		},
		{
			name:     "complex64",
			value:    complex64(1 + 2i),
			expected: "(1+2i)",
		},
		{
			name:     "complex128",
			value:    complex128(1 + 2i),
			expected: "(1+2i)",
		},
		{
			name:     "duration",
			value:    5 * time.Second,
			expected: "5s",
		},
		{
			name:     "empty String",
			value:    "",
			expected: "",
		},
		{
			name:     "empty bytes",
			value:    []byte{},
			expected: "",
		},
		{
			name:     "nil bytes",
			value:    []byte(nil),
			expected: "",
		},
		{
			name:     "nil pointer error",
			value:    (*pointerError)(nil),
			expected: "<nil>",
		},
		{
			name:     "non-nil pointer error",
			value:    &pointerError{message: "failed"},
			expected: "failed",
		},
		{
			name:     "nil pointer Stringer",
			value:    (*pointerStringer)(nil),
			expected: "<nil>",
		},
		{
			name:     "panicking Stringer",
			value:    panickingStringer{},
			expected: "%!v(PANIC=String method: boom)",
		},
		{
			name:     "nil pointer TextMarshaler",
			value:    (*pointerTextMarshaler)(nil),
			expected: "<nil>",
		},
		{
			name:     "failing TextMarshaler",
			value:    failingTextMarshaler{},
			expected: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()

			// when
			buf.AppendAny(tc.value)

			// then
			assert.Equal(t, len(tc.expected), buf.Len())
			assert.Equal(t, tc.expected, buf.String())
		})
	}
}

func TestBuffer_Len(t *testing.T) {
	// given
	buf := newBuffer()

	// when
	buf.AppendString("abc")

	// then
	assert.Equal(t, 3, buf.Len())
}

func TestBuffer_Cap(t *testing.T) {
	// given
	buf := newBuffer()

	// when
	capacity := buf.Cap()

	// then
	assert.Equal(t, cap(*buf), capacity)
	assert.GreaterOrEqual(t, capacity, buf.Len())
}

func TestBuffer_Bytes(t *testing.T) {
	// given
	buf := newBuffer()
	buf.AppendString("abc")

	// when
	data := buf.Bytes()

	// then
	assert.Equal(t, []byte{'a', 'b', 'c'}, data)
}

func TestBuffer_String(t *testing.T) {
	// given
	buf := newBuffer()
	buf.AppendString("abc")

	// when
	value := buf.String()

	// then
	assert.Equal(t, "abc", value)
}

func TestBuffer_Reset(t *testing.T) {
	// given
	buf := newBuffer()
	buf.AppendString("abc")
	capacity := buf.Cap()

	// when
	buf.Reset()

	// then
	assert.Zero(t, buf.Len())
	assert.Empty(t, buf.Bytes())
	assert.Empty(t, buf.String())
	assert.Equal(t, capacity, buf.Cap())

}

func TestBuffer_AppendTimeFastPaths(t *testing.T) {
	times := []time.Time{
		time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC),
		time.Date(2026, 1, 2, 3, 4, 5, 500000000, time.UTC),
		time.Date(2026, 1, 2, 3, 4, 5, 1, time.UTC),
		time.Date(2026, 12, 31, 23, 59, 59, 999999999, time.FixedZone("UTC+3", 3*3600)),
		time.Date(2026, 6, 15, 8, 30, 0, 42000, time.FixedZone("UTC-5:30", -(5*3600+30*60))),
		time.Date(2026, 6, 15, 8, 30, 0, 42000, time.FixedZone("LMT", 19*60+32)),
		time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
	}

	for _, tm := range times {
		buf := newBuffer()
		buf.AppendTime(tm)
		assert.Equal(t, tm.Format(time.RFC3339), buf.String())

		buf.Reset()
		buf.AppendRFC3339Nano(tm)
		assert.Equal(t, tm.Format(time.RFC3339Nano), buf.String())

		buf.Reset()
		buf.AppendDateTimeMicro(tm)
		assert.Equal(t, tm.Format(defaultTimeLayout), buf.String())

		buf.Free()
	}
}

func TestBuffer_AppendAnySlices(t *testing.T) {
	tm := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	testCases := []struct {
		name     string
		value    any
		expected string
	}{
		{"strings", []string{"a", "b", "c"}, "[a b c]"},
		{"empty strings", []string{}, "[]"},
		{"bools", []bool{true, false}, "[true false]"},
		{"ints", []int{1, -2, 3}, "[1 -2 3]"},
		{"int64s", []int64{10, 20}, "[10 20]"},
		{"uint64s", []uint64{1, 2}, "[1 2]"},
		{"float64s", []float64{1.5, 2.25}, "[1.5 2.25]"},
		{"times", []time.Time{tm, tm}, "[2026-01-02T03:04:05Z 2026-01-02T03:04:05Z]"},
		{"errors", []error{errors.New("a"), nil, errors.New("b")}, "[a <nil> b]"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			buf := newBuffer()
			defer buf.Free()

			buf.AppendAny(tc.value)
			assert.Equal(t, tc.expected, buf.String())
		})
	}
}

type anyTextAppender struct {
	value string
	err   error
}

func (a anyTextAppender) AppendText(b []byte) ([]byte, error) {
	if a.err != nil {
		return nil, a.err
	}
	return append(b, a.value...), nil
}

type pointerTextAppender struct {
	value string
}

func (a *pointerTextAppender) AppendText(b []byte) ([]byte, error) {
	return append(b, a.value...), nil
}

func TestBuffer_AppendAnyTextAppender(t *testing.T) {
	buf := newBuffer()
	defer buf.Free()

	buf.AppendAny(anyTextAppender{value: "zero-alloc"})
	assert.Equal(t, "zero-alloc", buf.String())

	buf.Reset()
	buf.AppendAny(anyTextAppender{err: errors.New("fail")})
	assert.Equal(t, "", buf.String())

	buf.Reset()
	buf.AppendAny((*pointerTextAppender)(nil))
	assert.Equal(t, "<nil>", buf.String())

	buf.Reset()
	buf.AppendAny(&pointerTextAppender{value: "ok"})
	assert.Equal(t, "ok", buf.String())
}

type pointerError struct {
	message string
}

func (e *pointerError) Error() string {
	return e.message
}

type pointerStringer struct {
	value string
}

func (s *pointerStringer) String() string {
	return s.value
}

type panickingStringer struct{}

func (panickingStringer) String() string {
	panic("boom")
}

type pointerTextMarshaler struct {
	value string
}

func (m *pointerTextMarshaler) MarshalText() ([]byte, error) {
	return []byte(m.value), nil
}

type failingTextMarshaler struct{}

func (failingTextMarshaler) MarshalText() ([]byte, error) {
	return nil, errors.New("cannot marshal")
}
