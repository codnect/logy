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
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type AnyError struct {
	mock.Mock
}

func (m *AnyError) Error() string {
	return m.Called().String(0)
}

type AnyStringer struct {
	mock.Mock
}

func (m *AnyStringer) String() string {
	return m.Called().String(0)
}

type AnyTextAppender struct {
	mock.Mock
}

func (m *AnyTextAppender) AppendText(b []byte) ([]byte, error) {
	args := m.Called(b)
	if data, ok := args.Get(0).([]byte); ok {
		return data, args.Error(1)
	}
	return nil, args.Error(1)
}

type AnyTextMarshaler struct {
	mock mock.Mock
}

func (m *AnyTextMarshaler) MarshalText() ([]byte, error) {
	args := m.mock.Called()
	if data, ok := args.Get(0).([]byte); ok {
		return data, args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *AnyTextMarshaler) On(methodName string, arguments ...any) *mock.Call {
	return m.mock.On(methodName, arguments...)
}

func (m *AnyTextMarshaler) AssertExpectations(t mock.TestingT) bool {
	return m.mock.AssertExpectations(t)
}

func TestBuffer_AppendPadding(t *testing.T) {
	testCases := []struct {
		name     string
		count    int
		wantText string
	}{
		{
			name:     "positive count",
			count:    10,
			wantText: strings.Repeat(" ", 10),
		},
		{
			name:     "zero count",
			count:    0,
			wantText: "",
		},
		{
			name:     "negative count",
			count:    -5,
			wantText: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendPadding(tc.count)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_Append(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()

	// when
	n := buf.Append([]byte{'a', 'b', 'c'})

	// then
	assert.Equal(t, 3, n)
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "abc", buf.String())
}

func TestBuffer_AppendByte(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()

	// when
	buf.AppendByte('a')
	buf.AppendByte('b')
	buf.AppendByte('c')

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "abc", buf.String())
}

func TestBuffer_AppendString(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()

	// when
	buf.AppendString("abc")

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "abc", buf.String())
}

func TestBuffer_AppendInt(t *testing.T) {
	testCases := []struct {
		name     string
		value    int64
		wantText string
	}{
		{
			name:     "positive",
			value:    123,
			wantText: "123",
		},
		{
			name:     "zero",
			value:    0,
			wantText: "0",
		},
		{
			name:     "negative",
			value:    -123,
			wantText: "-123",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendInt(tc.value)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendIntWidth(t *testing.T) {
	testCases := []struct {
		name      string
		value     int
		width     int
		wantText  string
		wantPanic error
	}{
		{
			name:     "padded with zeros",
			value:    5,
			width:    3,
			wantText: "005",
		},
		{
			name:     "value wider than width",
			value:    1234,
			width:    2,
			wantText: "1234",
		},
		{
			name:     "width capped at 20",
			value:    5,
			width:    25,
			wantText: "00000000000000000005",
		},
		{
			name:      "negative panics",
			value:     -1,
			width:     3,
			wantPanic: errors.New("logy: negative int"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					buf.AppendIntWidth(tc.value, tc.width)
				})
				return
			}

			// when
			buf.AppendIntWidth(tc.value, tc.width)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendUint(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()

	// when
	buf.AppendUint(123)

	// then
	assert.Equal(t, 3, buf.Len())
	assert.Equal(t, "123", buf.String())
}

func TestBuffer_AppendBool(t *testing.T) {
	testCases := []struct {
		name     string
		value    bool
		wantText string
	}{
		{
			name:     "true",
			value:    true,
			wantText: "true",
		},
		{
			name:     "false",
			value:    false,
			wantText: "false",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendBool(tc.value)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendFloat(t *testing.T) {
	testCases := []struct {
		name     string
		value    float64
		bitSize  int
		wantText string
	}{
		{
			name:     "float32",
			value:    float64(float32(3.14)),
			bitSize:  32,
			wantText: "3.14",
		},
		{
			name:     "float64",
			value:    3.14,
			bitSize:  64,
			wantText: "3.14",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendFloat(tc.value, tc.bitSize)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendTime(t *testing.T) {
	testCases := []struct {
		name     string
		time     time.Time
		wantText string
	}{
		{
			name:     "UTC whole second",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			wantText: "2026-01-02T03:04:05Z",
		},
		{
			name:     "UTC microseconds",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC),
			wantText: "2026-01-02T03:04:05Z",
		},
		{
			name:     "positive offset",
			time:     time.Date(2026, 12, 31, 23, 59, 59, 999999999, time.FixedZone("UTC+3", 3*3600)),
			wantText: "2026-12-31T23:59:59+03:00",
		},
		{
			name:     "negative half-hour offset",
			time:     time.Date(2026, 6, 15, 8, 30, 0, 42000, time.FixedZone("UTC-5:30", -(5*3600+30*60))),
			wantText: "2026-06-15T08:30:00-05:30",
		},
		{
			name:     "sub-minute offset",
			time:     time.Date(2026, 6, 15, 8, 30, 0, 42000, time.FixedZone("LMT", 19*60+32)),
			wantText: "2026-06-15T08:30:00+00:19",
		},
		{
			name:     "five-digit year",
			time:     time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
			wantText: "10000-01-01T00:00:00Z",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendTime(tc.time)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendRFC3339Nano(t *testing.T) {
	testCases := []struct {
		name     string
		time     time.Time
		wantText string
	}{
		{
			name:     "UTC whole second",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			wantText: "2026-01-02T03:04:05Z",
		},
		{
			name:     "UTC microseconds",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC),
			wantText: "2026-01-02T03:04:05.123456Z",
		},
		{
			name:     "UTC half second",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 500000000, time.UTC),
			wantText: "2026-01-02T03:04:05.5Z",
		},
		{
			name:     "UTC 1 nanosecond",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 1, time.UTC),
			wantText: "2026-01-02T03:04:05.000000001Z",
		},
		{
			name:     "positive offset",
			time:     time.Date(2026, 12, 31, 23, 59, 59, 999999999, time.FixedZone("UTC+3", 3*3600)),
			wantText: "2026-12-31T23:59:59.999999999+03:00",
		},
		{
			name:     "negative half-hour offset",
			time:     time.Date(2026, 6, 15, 8, 30, 0, 42000, time.FixedZone("UTC-5:30", -(5*3600+30*60))),
			wantText: "2026-06-15T08:30:00.000042-05:30",
		},
		{
			name:     "sub-minute offset",
			time:     time.Date(2026, 6, 15, 8, 30, 0, 42000, time.FixedZone("LMT", 19*60+32)),
			wantText: "2026-06-15T08:30:00.000042+00:19",
		},
		{
			name:     "five-digit year",
			time:     time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
			wantText: "10000-01-01T00:00:00Z",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendRFC3339Nano(tc.time)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendDateTimeMicro(t *testing.T) {
	testCases := []struct {
		name     string
		time     time.Time
		wantText string
	}{
		{
			name:     "UTC whole second",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			wantText: "2026-01-02 03:04:05.000000",
		},
		{
			name:     "UTC microseconds",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC),
			wantText: "2026-01-02 03:04:05.123456",
		},
		{
			name:     "UTC half second",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 500000000, time.UTC),
			wantText: "2026-01-02 03:04:05.500000",
		},
		{
			name:     "UTC 1 nanosecond",
			time:     time.Date(2026, 1, 2, 3, 4, 5, 1, time.UTC),
			wantText: "2026-01-02 03:04:05.000000",
		},
		{
			name:     "positive offset",
			time:     time.Date(2026, 12, 31, 23, 59, 59, 999999999, time.FixedZone("UTC+3", 3*3600)),
			wantText: "2026-12-31 23:59:59.999999",
		},
		{
			name:     "negative half-hour offset",
			time:     time.Date(2026, 6, 15, 8, 30, 0, 42000, time.FixedZone("UTC-5:30", -(5*3600+30*60))),
			wantText: "2026-06-15 08:30:00.000042",
		},
		{
			name:     "five-digit year",
			time:     time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
			wantText: "10000-01-01 00:00:00.000000",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendDateTimeMicro(tc.time)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendTimeLayout(t *testing.T) {
	tm := time.Date(2024, 6, 1, 12, 0, 0, 123456000, time.UTC)

	testCases := []struct {
		name     string
		time     time.Time
		layout   string
		wantText string
	}{
		{
			name:     "RFC3339",
			time:     tm,
			layout:   time.RFC3339,
			wantText: "2024-06-01T12:00:00Z",
		},
		{
			name:     "RFC3339Nano",
			time:     tm,
			layout:   time.RFC3339Nano,
			wantText: "2024-06-01T12:00:00.123456Z",
		},
		{
			name:     "DefaultTimeLayout",
			time:     tm,
			layout:   defaultTimeLayout,
			wantText: "2024-06-01 12:00:00.123456",
		},
		{
			name:     "CustomLayout",
			time:     tm,
			layout:   "2006-01-02 15:04:05",
			wantText: "2024-06-01 12:00:00",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendTimeLayout(tc.time, tc.layout)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendAny(t *testing.T) {
	testCases := []struct {
		name     string
		value    any
		wantText string
	}{
		{
			name:     "nil",
			value:    nil,
			wantText: "<nil>",
		},
		{
			name:     "string",
			value:    "abc",
			wantText: "abc",
		},
		{
			name:     "bytes",
			value:    []byte{'a', 'b', 'c'},
			wantText: "abc",
		},
		{
			name:     "bool true",
			value:    true,
			wantText: "true",
		},
		{
			name:     "bool false",
			value:    false,
			wantText: "false",
		},
		{
			name:     "int",
			value:    123,
			wantText: "123",
		},
		{
			name:     "int8",
			value:    int8(123),
			wantText: "123",
		},
		{
			name:     "int16",
			value:    int16(123),
			wantText: "123",
		},
		{
			name:     "int32",
			value:    int32(123),
			wantText: "123",
		},
		{
			name:     "int64",
			value:    int64(123),
			wantText: "123",
		},
		{
			name:     "negative int",
			value:    -123,
			wantText: "-123",
		},
		{
			name:     "uint",
			value:    uint(123),
			wantText: "123",
		},
		{
			name:     "uint8",
			value:    uint8(123),
			wantText: "123",
		},
		{
			name:     "uint16",
			value:    uint16(123),
			wantText: "123",
		},
		{
			name:     "uint32",
			value:    uint32(123),
			wantText: "123",
		},
		{
			name:     "uint64",
			value:    uint64(123),
			wantText: "123",
		},
		{
			name:     "float32",
			value:    float32(3.14),
			wantText: "3.14",
		},
		{
			name:     "float64",
			value:    float64(3.14),
			wantText: "3.14",
		},
		{
			name:     "time",
			value:    time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC),
			wantText: "2024-06-01T12:00:00Z",
		},
		{
			name:     "error",
			value:    errors.New("something went wrong"),
			wantText: "something went wrong",
		},
		{
			name:     "struct",
			value:    struct{ Name string }{Name: "abc"},
			wantText: "{abc}",
		},
		{
			name:     "slice",
			value:    []int{1, 2, 3},
			wantText: "[1 2 3]",
		},
		{
			name:     "map",
			value:    map[string]int{"a": 1, "b": 2},
			wantText: "map[a:1 b:2]",
		},
		{
			name:     "complex64",
			value:    complex64(1 + 2i),
			wantText: "(1+2i)",
		},
		{
			name:     "complex128",
			value:    complex128(1 + 2i),
			wantText: "(1+2i)",
		},
		{
			name:     "duration",
			value:    5 * time.Second,
			wantText: "5s",
		},
		{
			name:     "empty string",
			value:    "",
			wantText: "",
		},
		{
			name:     "empty bytes",
			value:    []byte{},
			wantText: "",
		},
		{
			name:     "nil bytes",
			value:    []byte(nil),
			wantText: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendAny(tc.value)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendAnySlices(t *testing.T) {
	tm := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	testCases := []struct {
		name     string
		value    any
		wantText string
	}{
		{name: "strings", value: []string{"a", "b", "c"}, wantText: "[a b c]"},
		{name: "empty strings", value: []string{}, wantText: "[]"},
		{name: "booleans", value: []bool{true, false}, wantText: "[true false]"},
		{name: "ints", value: []int{1, -2, 3}, wantText: "[1 -2 3]"},
		{name: "int8s", value: []int8{1, -2}, wantText: "[1 -2]"},
		{name: "int16s", value: []int16{1, -2}, wantText: "[1 -2]"},
		{name: "int32s", value: []int32{1, -2}, wantText: "[1 -2]"},
		{name: "int64s", value: []int64{10, 20}, wantText: "[10 20]"},
		{name: "uints", value: []uint{1, 2}, wantText: "[1 2]"},
		{name: "uint16s", value: []uint16{1, 2}, wantText: "[1 2]"},
		{name: "uint32s", value: []uint32{1, 2}, wantText: "[1 2]"},
		{name: "uint64s", value: []uint64{1, 2}, wantText: "[1 2]"},
		{name: "float32s", value: []float32{1.5, 2.25}, wantText: "[1.5 2.25]"},
		{name: "float64s", value: []float64{1.5, 2.25}, wantText: "[1.5 2.25]"},
		{name: "times", value: []time.Time{tm, tm}, wantText: "[2026-01-02T03:04:05Z 2026-01-02T03:04:05Z]"},
		{name: "errors", value: []error{errors.New("a"), nil, errors.New("b")}, wantText: "[a <nil> b]"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			buf.AppendAny(tc.value)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestBuffer_AppendAnyError(t *testing.T) {
	testCases := []struct {
		name         string
		preCondition func(err *AnyError)
		wantText     string
	}{
		{
			name:     "nil pointer",
			wantText: "<nil>",
		},
		{
			name: "appends error",
			preCondition: func(err *AnyError) {
				err.On("Error").Return("any error text").Once()
			},
			wantText: "any error text",
		},
		{
			name: "panic",
			preCondition: func(err *AnyError) {
				err.On("Error").Panic("any error").Once()
			},
			wantText: "%!v(PANIC=Error method: any error)",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			var anyError *AnyError
			if tc.preCondition != nil {
				anyError = &AnyError{}
				tc.preCondition(anyError)
			}

			// when
			buf.AppendAny(anyError)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
			if anyError != nil {
				anyError.AssertExpectations(t)
			}
		})
	}
}

func TestBuffer_AppendAnyStringer(t *testing.T) {
	testCases := []struct {
		name         string
		preCondition func(stringer *AnyStringer)
		wantText     string
	}{
		{
			name:     "nil pointer",
			wantText: "<nil>",
		},
		{
			name: "appends string",
			preCondition: func(stringer *AnyStringer) {
				stringer.On("String").Return("any-value").Once()
			},
			wantText: "any-value",
		},
		{
			name: "panic",
			preCondition: func(stringer *AnyStringer) {
				stringer.On("String").Panic("any error").Once()
			},
			wantText: "%!v(PANIC=String method: any error)",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			var anyStringer *AnyStringer
			if tc.preCondition != nil {
				anyStringer = &AnyStringer{}
				tc.preCondition(anyStringer)
			}

			// when
			buf.AppendAny(anyStringer)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
			if anyStringer != nil {
				anyStringer.AssertExpectations(t)
			}
		})
	}
}

func TestBuffer_AppendAnyTextAppender(t *testing.T) {
	testCases := []struct {
		name         string
		preCondition func(appender *AnyTextAppender)
		wantText     string
	}{
		{
			name:     "nil pointer",
			wantText: "<nil>",
		},
		{
			name: "appends text",
			preCondition: func(appender *AnyTextAppender) {
				appender.On("AppendText", mock.Anything).Return([]byte("any-text"), nil).Once()
			},
			wantText: "any-text",
		},
		{
			name: "error appends nothing",
			preCondition: func(appender *AnyTextAppender) {
				appender.On("AppendText", mock.Anything).
					Return(nil, errors.New("any error")).Once()
			},
			wantText: "",
		},
		{
			name: "panic",
			preCondition: func(appender *AnyTextAppender) {
				appender.On("AppendText", mock.Anything).Panic("any error").Once()
			},
			wantText: "%!v(PANIC=AppendText method: any error)",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			var anyAppender *AnyTextAppender
			if tc.preCondition != nil {
				anyAppender = &AnyTextAppender{}
				tc.preCondition(anyAppender)
			}

			// when
			buf.AppendAny(anyAppender)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
			if anyAppender != nil {
				anyAppender.AssertExpectations(t)
			}
		})
	}
}

func TestBuffer_AppendAnyTextMarshaler(t *testing.T) {
	testCases := []struct {
		name         string
		preCondition func(marshaler *AnyTextMarshaler)
		wantText     string
	}{
		{
			name:     "nil pointer",
			wantText: "<nil>",
		},
		{
			name: "marshals text",
			preCondition: func(marshaler *AnyTextMarshaler) {
				marshaler.On("MarshalText").Return([]byte("any-text"), nil).Once()
			},
			wantText: "any-text",
		},
		{
			name: "error appends nothing",
			preCondition: func(marshaler *AnyTextMarshaler) {
				marshaler.On("MarshalText").Return(nil, errors.New("any error")).Once()
			},
			wantText: "",
		},
		{
			name: "panic",
			preCondition: func(marshaler *AnyTextMarshaler) {
				marshaler.On("MarshalText").Panic("any error").Once()
			},
			wantText: "%!v(PANIC=MarshalText method: any error)",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			var anyMarshaler *AnyTextMarshaler
			if tc.preCondition != nil {
				anyMarshaler = &AnyTextMarshaler{}
				tc.preCondition(anyMarshaler)
			}

			// when
			buf.AppendAny(anyMarshaler)

			// then
			assert.Equal(t, len(tc.wantText), buf.Len())
			assert.Equal(t, tc.wantText, buf.String())
			if anyMarshaler != nil {
				anyMarshaler.AssertExpectations(t)
			}
		})
	}
}

func TestBuffer_Len(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()

	// when
	buf.AppendString("abc")

	// then
	assert.Equal(t, 3, buf.Len())
}

func TestBuffer_Cap(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()

	// when
	capacity := buf.Cap()

	// then
	assert.Equal(t, cap(*buf), capacity)
	assert.GreaterOrEqual(t, capacity, buf.Len())
}

func TestBuffer_Bytes(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()
	buf.AppendString("abc")

	// when
	data := buf.Bytes()

	// then
	assert.Equal(t, []byte{'a', 'b', 'c'}, data)
}

func TestBuffer_String(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()
	buf.AppendString("abc")

	// when
	value := buf.String()

	// then
	assert.Equal(t, "abc", value)
}

func TestBuffer_Reset(t *testing.T) {
	// given
	buf := newBuffer()
	defer buf.Free()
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

func TestBuffer_Free(t *testing.T) {
	testCases := []struct {
		name    string
		size    int
		wantLen int
	}{
		{
			name:    "normal buffer is reset",
			size:    3,
			wantLen: 0,
		},
		{
			name:    "oversized buffer is dropped",
			size:    20 << 10,
			wantLen: 20 << 10,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			buf.AppendPadding(tc.size)

			// when
			buf.Free()

			// then
			assert.Equal(t, tc.wantLen, buf.Len())
		})
	}
}
