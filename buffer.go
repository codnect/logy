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
	"encoding"
	"fmt"
	"reflect"
	"strconv"
	"sync"
	"time"
)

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

const spaces64 = "                                                                "

// AppendPadding appends n spaces. It does nothing if n <= 0.
func (b *buffer) AppendPadding(n int) {
	for n > len(spaces64) {
		*b = append(*b, spaces64...)
		n -= len(spaces64)
	}
	if n > 0 {
		*b = append(*b, spaces64[:n]...)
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
		panic("negative int")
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

// defaultTimeLayout is the Go time layout used in DefaultPatternFormat.
const defaultTimeLayout = "2006-01-02 15:04:05.000000"

// twoDigits maps 0..99 to two ASCII decimal digits without division.
const twoDigits = "00010203040506070809" +
	"10111213141516171819" +
	"20212223242526272829" +
	"30313233343536373839" +
	"40414243444546474849" +
	"50515253545556575859" +
	"60616263646566676869" +
	"70717273747576777879" +
	"80818283848586878889" +
	"90919293949596979899"

// AppendTime appends t formatted as RFC 3339.
func (b *buffer) AppendTime(t time.Time) {
	b.appendRFC3339(t, false)
}

// AppendRFC3339Nano appends t formatted as RFC 3339 with fractional seconds.
func (b *buffer) AppendRFC3339Nano(t time.Time) {
	b.appendRFC3339(t, true)
}

// AppendDateTimeMicro appends t formatted as "2006-01-02 15:04:05.000000".
func (b *buffer) AppendDateTimeMicro(t time.Time) {
	year, month, day := t.Date()
	if year < 0 || year > 9999 {
		*b = t.AppendFormat(*b, defaultTimeLayout)
		return
	}

	hour, min, sec := t.Clock()
	usec := t.Nanosecond() / 1000

	yHi, yLo := (year/100)*2, (year%100)*2
	mIdx, dIdx := int(month)*2, day*2
	hIdx, minIdx, sIdx := hour*2, min*2, sec*2
	uHi := (usec / 10000) * 2
	uMid := ((usec / 100) % 100) * 2
	uLo := (usec % 100) * 2

	var tmp [26]byte
	tmp[0] = twoDigits[yHi]
	tmp[1] = twoDigits[yHi+1]
	tmp[2] = twoDigits[yLo]
	tmp[3] = twoDigits[yLo+1]
	tmp[4] = '-'
	tmp[5] = twoDigits[mIdx]
	tmp[6] = twoDigits[mIdx+1]
	tmp[7] = '-'
	tmp[8] = twoDigits[dIdx]
	tmp[9] = twoDigits[dIdx+1]
	tmp[10] = ' '
	tmp[11] = twoDigits[hIdx]
	tmp[12] = twoDigits[hIdx+1]
	tmp[13] = ':'
	tmp[14] = twoDigits[minIdx]
	tmp[15] = twoDigits[minIdx+1]
	tmp[16] = ':'
	tmp[17] = twoDigits[sIdx]
	tmp[18] = twoDigits[sIdx+1]
	tmp[19] = '.'
	tmp[20] = twoDigits[uHi]
	tmp[21] = twoDigits[uHi+1]
	tmp[22] = twoDigits[uMid]
	tmp[23] = twoDigits[uMid+1]
	tmp[24] = twoDigits[uLo]
	tmp[25] = twoDigits[uLo+1]

	*b = append(*b, tmp[:]...)
}

// appendRFC3339 formats t in RFC 3339 (or RFC 3339 Nano when nano is true)
// without parsing a layout string.
func (b *buffer) appendRFC3339(t time.Time, nano bool) {
	year, month, day := t.Date()
	_, offset := t.Zone()
	if year < 0 || year > 9999 || offset%60 != 0 {
		if nano {
			*b = t.AppendFormat(*b, time.RFC3339Nano)
		} else {
			*b = t.AppendFormat(*b, time.RFC3339)
		}
		return
	}

	hour, min, sec := t.Clock()

	yHi, yLo := (year/100)*2, (year%100)*2
	mIdx, dIdx := int(month)*2, day*2
	hIdx, minIdx, sIdx := hour*2, min*2, sec*2

	var tmp [35]byte
	tmp[0] = twoDigits[yHi]
	tmp[1] = twoDigits[yHi+1]
	tmp[2] = twoDigits[yLo]
	tmp[3] = twoDigits[yLo+1]
	tmp[4] = '-'
	tmp[5] = twoDigits[mIdx]
	tmp[6] = twoDigits[mIdx+1]
	tmp[7] = '-'
	tmp[8] = twoDigits[dIdx]
	tmp[9] = twoDigits[dIdx+1]
	tmp[10] = 'T'
	tmp[11] = twoDigits[hIdx]
	tmp[12] = twoDigits[hIdx+1]
	tmp[13] = ':'
	tmp[14] = twoDigits[minIdx]
	tmp[15] = twoDigits[minIdx+1]
	tmp[16] = ':'
	tmp[17] = twoDigits[sIdx]
	tmp[18] = twoDigits[sIdx+1]
	pos := 19

	if nano {
		if nsec := t.Nanosecond(); nsec > 0 {
			tmp[pos] = '.'
			pos++
			p1 := nsec / 10000000
			r1 := nsec % 10000000
			p2 := r1 / 100000
			r2 := r1 % 100000
			p3 := r2 / 1000
			r3 := r2 % 1000
			p4 := r3 / 10
			p5 := r3 % 10

			tmp[pos] = twoDigits[p1*2]
			tmp[pos+1] = twoDigits[p1*2+1]
			tmp[pos+2] = twoDigits[p2*2]
			tmp[pos+3] = twoDigits[p2*2+1]
			tmp[pos+4] = twoDigits[p3*2]
			tmp[pos+5] = twoDigits[p3*2+1]
			tmp[pos+6] = twoDigits[p4*2]
			tmp[pos+7] = twoDigits[p4*2+1]
			tmp[pos+8] = byte('0' + p5)

			end := pos + 9
			for end > pos && tmp[end-1] == '0' {
				end--
			}
			pos = end
		}
	}

	if offset == 0 {
		tmp[pos] = 'Z'
		pos++
	} else {
		sign := byte('+')
		if offset < 0 {
			sign = '-'
			offset = -offset
		}
		zoneMin := offset / 60
		zh := zoneMin / 60
		zm := zoneMin % 60
		if zh > 99 {
			if nano {
				*b = t.AppendFormat(*b, time.RFC3339Nano)
			} else {
				*b = t.AppendFormat(*b, time.RFC3339)
			}
			return
		}
		zhIdx, zmIdx := zh*2, zm*2
		tmp[pos] = sign
		tmp[pos+1] = twoDigits[zhIdx]
		tmp[pos+2] = twoDigits[zhIdx+1]
		tmp[pos+3] = ':'
		tmp[pos+4] = twoDigits[zmIdx]
		tmp[pos+5] = twoDigits[zmIdx+1]
		pos += 6
	}

	*b = append(*b, tmp[:pos]...)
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
// without allocating. Errors, fmt.Stringer and encoding.TextMarshaler
// values are written using their method; a panic in it, such as one caused
// by a nil pointer receiver, is recovered like fmt does. Everything else
// goes through fmt.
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
				b.appendSafeError(item)
			}
		}
		b.AppendByte(']')
	case error:
		b.appendSafeError(val)
	case encoding.TextAppender:
		b.appendSafeTextAppender(val)
	case fmt.Stringer:
		b.appendSafeStringer(val)
	case encoding.TextMarshaler:
		b.appendSafeTextMarshaler(val)
	default:
		*b = fmt.Append(*b, val)
	}
}

// appendSafeError appends err.Error(), recovering panics like fmt does.
func (b *buffer) appendSafeError(err error) {
	defer b.recoverMethod(err, "Error")
	b.AppendString(err.Error())
}

// appendSafeTextAppender appends a.AppendText directly into b, recovering panics like fmt does.
func (b *buffer) appendSafeTextAppender(a encoding.TextAppender) {
	defer b.recoverMethod(a, "AppendText")
	out, err := a.AppendText(*b)
	if err != nil {
		return
	}
	*b = out
}

// appendSafeStringer appends s.String(), recovering panics like fmt does.
func (b *buffer) appendSafeStringer(s fmt.Stringer) {
	defer b.recoverMethod(s, "String")
	b.AppendString(s.String())
}

// appendSafeTextMarshaler appends m.MarshalText(), recovering panics like fmt does.
func (b *buffer) appendSafeTextMarshaler(m encoding.TextMarshaler) {
	defer b.recoverMethod(m, "MarshalText")
	text, err := m.MarshalText()
	if err != nil {
		return
	}
	b.Append(text)
}

// recoverMethod recovers a panic raised while calling method on v.
// A nil pointer receiver is written as "<nil>", any other panic as
// "%!v(PANIC=<method> method: ...)".
func (b *buffer) recoverMethod(v any, method string) {
	r := recover()
	if r == nil {
		return
	}

	if value := reflect.ValueOf(v); value.Kind() == reflect.Pointer && value.IsNil() {
		b.AppendString("<nil>")
		return
	}

	*b = fmt.Appendf(*b, "%%!v(PANIC=%s method: %v)", method, r)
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
