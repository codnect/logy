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
	"encoding"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"
)

// defaultTimeLayout is the Go time layout used in DefaultPatternFormat.
const defaultTimeLayout = "2006-01-02 15:04:05.000000"

// buffer is a reusable byte buffer used to build log output without
// allocating on every call. Instances are pooled; obtain one with
// newBuffer and release it with Free.
type buffer []byte

// bufPool holds buffers for reuse across log calls.
var bufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 0, 1024)
		return (*buffer)(&b)
	},
}

// newBuffer returns an empty buffer from the pool.
// The caller must call Free when done and must not use the buffer afterwards.
func newBuffer() *buffer {
	return bufPool.Get().(*buffer)
}

// AppendPadding appends n spaces. It does nothing if n <= 0.
func (b *buffer) AppendPadding(n int) {
	if n <= 0 {
		return
	}

	*b = slices.Grow(*b, n)
	start := len(*b)
	*b = (*b)[:start+n]
	for i := start; i < len(*b); i++ {
		(*b)[i] = ' '
	}
}

// Append appends the bytes of p and returns the number of bytes appended.
func (b *buffer) Append(p []byte) int {
	*b = append(*b, p...)
	return len(p)
}

// AppendByte appends a single byte.
func (b *buffer) AppendByte(c byte) {
	*b = append(*b, c)
}

// AppendString appends the string s.
func (b *buffer) AppendString(s string) {
	*b = append(*b, s...)
}

// AppendInt appends i in base 10.
func (b *buffer) AppendInt(i int64) {
	*b = strconv.AppendInt(*b, i, 10)
}

// AppendIntWidth appends i in base 10, left-padded with zeros to at least
// width digits. width is capped at 20. It panics if i is negative.
func (b *buffer) AppendIntWidth(i, width int) {
	if i < 0 {
		panic("logy: negative int")
	}

	var bb [20]byte
	if width > len(bb) {
		width = len(bb)
	}
	bp := len(bb) - 1
	for i >= 10 || width > 1 {
		width--
		q := i / 10
		bb[bp] = byte('0' + i - q*10)
		bp--
		i = q
	}
	// i < 10
	bb[bp] = byte('0' + i)
	b.Append(bb[bp:])
}

// AppendUint appends i in base 10.
func (b *buffer) AppendUint(i uint64) {
	*b = strconv.AppendUint(*b, i, 10)
}

// AppendBool appends "true" or "false".
func (b *buffer) AppendBool(v bool) {
	*b = strconv.AppendBool(*b, v)
}

// AppendFloat appends f using the shortest decimal representation that
// round-trips for the given bitSize (32 or 64), without exponent notation.
func (b *buffer) AppendFloat(f float64, bitSize int) {
	*b = strconv.AppendFloat(*b, f, 'f', -1, bitSize)
}

// AppendTime appends t formatted as RFC 3339.
func (b *buffer) AppendTime(t time.Time) {
	*b = t.AppendFormat(*b, time.RFC3339)
}

// AppendRFC3339Nano appends t formatted as RFC 3339 with fractional seconds.
func (b *buffer) AppendRFC3339Nano(t time.Time) {
	*b = t.AppendFormat(*b, time.RFC3339Nano)
}

// AppendDateTimeMicro appends t formatted as "2006-01-02 15:04:05.000000".
func (b *buffer) AppendDateTimeMicro(t time.Time) {
	year, month, day := t.Date()
	if year < 0 || year > 9999 {
		*b = t.AppendFormat(*b, defaultTimeLayout)
		return
	}

	hour, minute, second := t.Clock()
	microsecond := t.Nanosecond() / 1000

	var tmp [26]byte
	putDigits(tmp[0:4], year)
	tmp[4] = '-'
	putDigits(tmp[5:7], int(month))
	tmp[7] = '-'
	putDigits(tmp[8:10], day)
	tmp[10] = ' '
	putDigits(tmp[11:13], hour)
	tmp[13] = ':'
	putDigits(tmp[14:16], minute)
	tmp[16] = ':'
	putDigits(tmp[17:19], second)
	tmp[19] = '.'
	putDigits(tmp[20:26], microsecond)

	*b = append(*b, tmp[:]...)
}

// AppendTimeLayout appends t formatted using the given time layout.
func (b *buffer) AppendTimeLayout(t time.Time, layout string) {
	switch layout {
	case time.RFC3339Nano:
		b.AppendRFC3339Nano(t)
	case time.RFC3339:
		b.AppendTime(t)
	case defaultTimeLayout:
		b.AppendDateTimeMicro(t)
	default:
		*b = t.AppendFormat(*b, layout)
	}
}

// AppendAny appends v. Common types (strings, byte slices, booleans,
// integers, floats, time.Time and slices of them) are encoded directly
// without allocating. Errors, encoding.TextAppender, fmt.Stringer and
// encoding.TextMarshaler values are written using their method; a panic in
// it, such as one caused by a nil pointer receiver, is recovered like fmt
// does. Everything else goes through fmt.
func (b *buffer) AppendAny(v any) {
	switch val := v.(type) {
	case nil:
		b.AppendString("<nil>")
	case string:
		b.AppendString(val)
	case []byte:
		b.Append(val)
	case bool:
		b.AppendBool(val)
	case int:
		b.AppendInt(int64(val))
	case int8:
		b.AppendInt(int64(val))
	case int16:
		b.AppendInt(int64(val))
	case int32:
		b.AppendInt(int64(val))
	case int64:
		b.AppendInt(val)
	case uint:
		b.AppendUint(uint64(val))
	case uint8:
		b.AppendUint(uint64(val))
	case uint16:
		b.AppendUint(uint64(val))
	case uint32:
		b.AppendUint(uint64(val))
	case uint64:
		b.AppendUint(val)
	case float32:
		b.AppendFloat(float64(val), 32)
	case float64:
		b.AppendFloat(val, 64)
	case time.Time:
		b.AppendTime(val)
	case []string:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendString(item)
		}
		b.AppendByte(']')
	case []bool:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendBool(item)
		}
		b.AppendByte(']')
	case []int:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendInt(int64(item))
		}
		b.AppendByte(']')
	case []int8:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendInt(int64(item))
		}
		b.AppendByte(']')
	case []int16:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendInt(int64(item))
		}
		b.AppendByte(']')
	case []int32:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendInt(int64(item))
		}
		b.AppendByte(']')
	case []int64:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendInt(item)
		}
		b.AppendByte(']')
	case []uint:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendUint(uint64(item))
		}
		b.AppendByte(']')
	case []uint16:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendUint(uint64(item))
		}
		b.AppendByte(']')
	case []uint32:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendUint(uint64(item))
		}
		b.AppendByte(']')
	case []uint64:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendUint(item)
		}
		b.AppendByte(']')
	case []float32:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendFloat(float64(item), 32)
		}
		b.AppendByte(']')
	case []float64:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendFloat(item, 64)
		}
		b.AppendByte(']')
	case []time.Time:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			b.AppendTime(item)
		}
		b.AppendByte(']')
	case []error:
		b.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				b.AppendByte(' ')
			}
			if item == nil {
				b.AppendString("<nil>")
			} else {
				b.appendError(item)
			}
		}
		b.AppendByte(']')
	case error:
		b.appendError(val)
	case encoding.TextAppender:
		b.appendTextAppender(val)
	case fmt.Stringer:
		b.appendStringer(val)
	case encoding.TextMarshaler:
		b.appendTextMarshaler(val)
	default:
		*b = fmt.Append(*b, val)
	}
}

// appendError appends err.Error(), recovering panics like fmt does.
func (b *buffer) appendError(err error) {
	defer b.recoverPanic(err, "Error")

	b.AppendString(err.Error())
}

// appendTextAppender appends a.AppendText directly into b, recovering panics
// like fmt does.
func (b *buffer) appendTextAppender(a encoding.TextAppender) {
	defer b.recoverPanic(a, "AppendText")

	if out, err := a.AppendText(*b); err == nil {
		*b = out
	}
}

// appendStringer appends s.String(), recovering panics like fmt does.
func (b *buffer) appendStringer(s fmt.Stringer) {
	defer b.recoverPanic(s, "String")
	b.AppendString(s.String())
}

// appendTextMarshaler appends m.MarshalText(), recovering panics like fmt does.
func (b *buffer) appendTextMarshaler(m encoding.TextMarshaler) {
	defer b.recoverPanic(m, "MarshalText")

	if text, err := m.MarshalText(); err == nil {
		b.Append(text)
	}
}

// recoverPanic recovers a panic raised while calling method on v.
// A nil pointer receiver is written as "<nil>", any other panic as
// "%!v(PANIC=<method> method: ...)".
func (b *buffer) recoverPanic(v any, method string) {
	r := recover()
	if r == nil {
		return
	}

	if isNilPointer(v) {
		b.AppendString("<nil>")
		return
	}

	b.AppendString("%!v(PANIC=")
	b.AppendString(method)
	b.AppendString(" method: ")
	*b = fmt.Append(*b, r)
	b.AppendByte(')')
}

// isNilPointer reports whether v holds a typed nil pointer.
func isNilPointer(v any) bool {
	val := reflect.ValueOf(v)
	return val.Kind() == reflect.Pointer && val.IsNil()
}

// Len returns the number of bytes currently in the buffer.
func (b *buffer) Len() int {
	return len(*b)
}

// Cap returns the capacity of the underlying byte slice.
func (b *buffer) Cap() int {
	return cap(*b)
}

// Bytes returns the buffer contents without copying. The slice is only
// valid until the next write, Reset or Free.
func (b *buffer) Bytes() []byte {
	return *b
}

// String returns a copy of the buffer contents as a string.
func (b *buffer) String() string {
	return string(*b)
}

// Reset empties the buffer but keeps its capacity.
func (b *buffer) Reset() {
	*b = (*b)[:0]
}

// Free resets the buffer and returns it to the pool. Buffers that have
// grown beyond 16 KiB are dropped so the pool does not retain large memory.
// The buffer must not be used after Free.
func (b *buffer) Free() {
	const maxBufferSize = 16 << 10
	if cap(*b) <= maxBufferSize {
		*b = (*b)[:0]
		bufPool.Put(b)
	}
}

// putDigits writes v as zero-padded ASCII decimal digits filling dst.
func putDigits(dst []byte, v int) {
	for i := len(dst) - 1; i >= 0; i-- {
		dst[i] = byte('0' + v%10)
		v /= 10
	}
}
