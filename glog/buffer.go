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

package glog

import (
	"encoding"
	"fmt"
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

// AppendPadding appends n spaces. It does nothing if n <= 0.
func (b *buffer) AppendPadding(n int) {
	if n <= 0 {
		return
	}

	for i := 0; i < n; i++ {
		*b = append(*b, ' ')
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

// AppendTime appends t formatted as RFC 3339.
func (b *buffer) AppendTime(t time.Time) {
	*b = t.AppendFormat(*b, time.RFC3339)
}

// AppendTimeLayout appends t formatted using the given time layout.
func (b *buffer) AppendTimeLayout(t time.Time, layout string) {
	*b = t.AppendFormat(*b, layout)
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

// AppendAny appends v. Common types (strings, byte slices, booleans,
// integers, floats and time.Time) are encoded directly without allocating;
// everything else, including errors and fmt.Stringer values, goes through
// fmt so that panicking or nil receivers are handled safely.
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
	case error:
		b.AppendString(val.Error())
	case fmt.Stringer:
		b.AppendString(val.String())
	case encoding.TextMarshaler:
		text, err := val.MarshalText()
		if err != nil {
			*b = fmt.Append(*b, v)
			return
		}

		b.Append(text)
	default:
		*b = fmt.Append(*b, val)
	}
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
