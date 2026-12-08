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
	"iter"
	"math"
	"sort"
	"time"
)

type contextFieldsKey struct{}

// Field is a named contextual value carried by a context.Context.
// Its text and JSON representations are pre-encoded when created so that
// repeated log calls using the same context do not re-encode or allocate.
type Field struct {
	key       string
	value     any
	textValue string
	jsonBytes []byte
}

// Key returns the field's name.
func (f Field) Key() string {
	return f.key
}

// Value returns the field's original value.
func (f Field) Value() any {
	return f.value
}

// Text returns the pre-encoded text representation of the field's value.
func (f Field) Text() string {
	return f.textValue
}

// ContextFields is an immutable, ordered collection of contextual log fields.
type ContextFields struct {
	fields []Field
}

// Field returns the field with the given key, if present.
func (cf *ContextFields) Field(key string) (Field, bool) {
	if cf == nil {
		return Field{}, false
	}

	for _, field := range cf.fields {
		if field.key == key {
			return field, true
		}
	}

	return Field{}, false
}

// Len returns the number of fields in cf.
func (cf *ContextFields) Len() int {
	if cf == nil {
		return 0
	}

	return len(cf.fields)
}

// IsEmpty reports whether cf contains no fields.
func (cf *ContextFields) IsEmpty() bool {
	return cf.Len() == 0
}

// All returns an iterator over all fields in insertion order.
func (cf *ContextFields) All() iter.Seq[Field] {
	return func(yield func(Field) bool) {
		if cf == nil {
			return
		}

		for _, field := range cf.fields {
			if !yield(field) {
				return
			}
		}
	}
}

// WithValue returns a copy of parent carrying the given contextual log field.
// If key already exists in parent's contextual fields, its value is replaced
// in the returned context without modifying parent.
//
// WithValue panics if parent is nil or key is empty.
func WithValue(parent context.Context, key string, value any) context.Context {
	if parent == nil {
		panic("logy: cannot create context from nil parent")
	}

	if key == "" {
		panic("logy: context field key cannot be empty")
	}

	field := newField(key, value)
	existing := ContextFieldsFrom(parent)

	if existing == nil || len(existing.fields) == 0 {
		return context.WithValue(parent, contextFieldsKey{}, &ContextFields{
			fields: []Field{field},
		})
	}

	copied := make([]Field, len(existing.fields), len(existing.fields)+1)
	replaced := false

	for i, current := range existing.fields {
		if current.key == key {
			copied[i] = field
			replaced = true
		} else {
			copied[i] = current
		}
	}

	if !replaced {
		copied = append(copied, field)
	}

	return context.WithValue(parent, contextFieldsKey{}, &ContextFields{
		fields: copied,
	})
}

// WithValues returns a copy of parent carrying all fields from values.
// Keys are added in sorted order for deterministic output, and existing keys
// in parent are replaced without modifying parent.
//
// WithValues panics if parent is nil or any key in values is empty.
func WithValues(parent context.Context, values map[string]any) context.Context {
	if parent == nil {
		panic("logy: cannot create context from nil parent")
	}

	if len(values) == 0 {
		return parent
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		if key == "" {
			panic("logy: context field key cannot be empty")
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	existing := ContextFieldsFrom(parent)
	var copied []Field
	if existing != nil && len(existing.fields) > 0 {
		copied = make([]Field, len(existing.fields), len(existing.fields)+len(keys))
		copy(copied, existing.fields)
	} else {
		copied = make([]Field, 0, len(keys))
	}

	for _, key := range keys {
		field := newField(key, values[key])
		replaced := false

		for i, current := range copied {
			if current.key == key {
				copied[i] = field
				replaced = true
				break
			}
		}

		if !replaced {
			copied = append(copied, field)
		}
	}

	return context.WithValue(parent, contextFieldsKey{}, &ContextFields{
		fields: copied,
	})
}

// ContextFieldsFrom returns the contextual log fields attached to ctx, or nil
// if ctx is nil or carries no fields.
func ContextFieldsFrom(ctx context.Context) *ContextFields {
	if ctx == nil {
		return nil
	}

	cf, _ := ctx.Value(contextFieldsKey{}).(*ContextFields)
	return cf
}

// newField constructs a Field with pre-encoded text and JSON representations.
func newField(key string, value any) Field {
	buf := newBuffer()
	defer buf.Free()

	buf.AppendAny(value)
	textValue := buf.String()

	buf.Reset()
	appendJSONString(buf, key)
	buf.AppendByte(':')
	appendJSONAny(buf, value)
	jsonBytes := append([]byte(nil), buf.Bytes()...)

	return Field{
		key:       key,
		value:     value,
		textValue: textValue,
		jsonBytes: jsonBytes,
	}
}

// appendJSONAny writes a JSON-encoded representation of value into buf.
// Plain errors that do not implement json.Marshaler are encoded as JSON strings.
// If json.Marshal fails, the value falls back to its text representation as a
// JSON string so the output always remains valid JSON.
func appendJSONAny(buf *buffer, value any) {
	switch val := value.(type) {
	case nil:
		buf.AppendString("null")
	case string:
		appendJSONString(buf, val)
	case bool:
		buf.AppendBool(val)
	case int:
		buf.AppendInt(int64(val))
	case int8:
		buf.AppendInt(int64(val))
	case int16:
		buf.AppendInt(int64(val))
	case int32:
		buf.AppendInt(int64(val))
	case int64:
		buf.AppendInt(val)
	case uint:
		buf.AppendUint(uint64(val))
	case uint8:
		buf.AppendUint(uint64(val))
	case uint16:
		buf.AppendUint(uint64(val))
	case uint32:
		buf.AppendUint(uint64(val))
	case uint64:
		buf.AppendUint(val)
	case float32:
		appendJSONFloat(buf, float64(val), 32)
	case float64:
		appendJSONFloat(buf, val, 64)
	case time.Time:
		appendJSONTimestamp(buf, val)
	case []string:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			appendJSONString(buf, item)
		}
		buf.AppendByte(']')
	case []bool:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendBool(item)
		}
		buf.AppendByte(']')
	case []int:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendInt(int64(item))
		}
		buf.AppendByte(']')
	case []int64:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendInt(item)
		}
		buf.AppendByte(']')
	case []uint64:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			buf.AppendUint(item)
		}
		buf.AppendByte(']')
	case []float64:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			appendJSONFloat(buf, item, 64)
		}
		buf.AppendByte(']')
	case []time.Time:
		if val == nil {
			buf.AppendString("null")
			return
		}
		buf.AppendByte('[')
		for i, item := range val {
			if i > 0 {
				buf.AppendByte(',')
			}
			appendJSONTimestamp(buf, item)
		}
		buf.AppendByte(']')
	case error:
		if _, ok := val.(json.Marshaler); ok {
			if data, err := json.Marshal(val); err == nil {
				buf.Append(data)
				return
			}
		}
		appendJSONString(buf, safeErrorText(val))
	default:
		data, err := json.Marshal(val)
		if err != nil {
			fallback := newBuffer()
			defer fallback.Free()
			fallback.AppendAny(val)
			appendJSONString(buf, fallback.String())
			return
		}
		buf.Append(data)
	}
}

// appendJSONFloat writes f as a JSON number, or as a quoted string for NaN/Inf.
func appendJSONFloat(buf *buffer, f float64, bitSize int) {
	switch {
	case math.IsNaN(f):
		buf.AppendString(`"NaN"`)
	case math.IsInf(f, 1):
		buf.AppendString(`"+Inf"`)
	case math.IsInf(f, -1):
		buf.AppendString(`"-Inf"`)
	default:
		buf.AppendFloat(f, bitSize)
	}
}
