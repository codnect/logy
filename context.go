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
	"iter"
	"slices"
)

type contextFieldsKey struct{}

// Field is a named contextual value carried by a context.Context.
// Its text and JSON representations are pre-encoded when created so that
// repeated log calls using the same context do not re-encode or allocate.
type Field struct {
	key       string
	value     any
	textValue string
	entryText string // pre-encoded "key=value"; key and textValue slice into it
	jsonBytes []byte // pre-encoded `"key":<json-value>`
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
// Combined text and JSON snapshots are pre-joined on creation so logging all
// fields writes a single contiguous slice without looping or allocating.
type ContextFields struct {
	fields      []Field
	valuesText  string // pre-joined "v1, v2, ..."
	entriesText string // pre-joined "k1=v1, k2=v2, ..."
	jsonBytes   []byte // pre-joined `"k1":v1,"k2":v2,...`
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
		panic("logy: nil parent context")
	}

	if key == "" {
		panic("logy: empty context field key")
	}

	field := newField(key, value)
	existing := ContextFieldsFrom(parent)

	if existing == nil || len(existing.fields) == 0 {
		return context.WithValue(parent, contextFieldsKey{}, &ContextFields{
			fields:      []Field{field},
			valuesText:  field.textValue,
			entriesText: field.entryText,
			jsonBytes:   field.jsonBytes,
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
		return context.WithValue(parent, contextFieldsKey{}, appendContextField(existing, copied, field))
	}

	return context.WithValue(parent, contextFieldsKey{}, buildContextFields(copied))
}

// WithValues returns a copy of parent carrying all fields from values.
// Keys are added in sorted order for deterministic output, and existing keys
// in parent are replaced without modifying parent.
//
// WithValues panics if parent is nil or any key in values is empty.
func WithValues(parent context.Context, values map[string]any) context.Context {
	if parent == nil {
		panic("logy: nil parent context")
	}

	if len(values) == 0 {
		return parent
	}

	var keyBuf [16]string
	keys := keyBuf[:0]
	if len(values) > len(keyBuf) {
		keys = make([]string, 0, len(values))
	}

	for key := range values {
		if key == "" {
			panic("logy: empty context field key")
		}
		keys = append(keys, key)
	}
	slices.Sort(keys)

	existing := ContextFieldsFrom(parent)
	var copied []Field
	if existing != nil && len(existing.fields) > 0 {
		copied = make([]Field, len(existing.fields), len(existing.fields)+len(keys))
		copy(copied, existing.fields)
	} else {
		copied = make([]Field, 0, len(keys))
	}

	for _, key := range keys {
		val := values[key]
		replaced := false

		for i, current := range copied {
			if current.key == key {
				copied[i] = Field{key: key, value: val}
				replaced = true
				break
			}
		}

		if !replaced {
			copied = append(copied, Field{key: key, value: val})
		}
	}

	return context.WithValue(parent, contextFieldsKey{}, packContextFields(copied))
}

type fieldSpan struct {
	entryStart int
	entryEnd   int
	keyLen     int
	jsonStart  int
	jsonEnd    int
}

// packContextFields encodes any unencoded fields in place and packs all field
// representations into shared contiguous text and JSON buffers.
func packContextFields(fields []Field) *ContextFields {
	var spanBuf [16]fieldSpan
	spans := spanBuf[:0]
	if len(fields) > len(spanBuf) {
		spans = make([]fieldSpan, 0, len(fields))
	}

	buf := newBuffer()
	defer buf.Free()

	for i := range fields {
		if i > 0 {
			buf.AppendString(", ")
		}
		start := buf.Len()
		if fields[i].entryText != "" {
			buf.AppendString(fields[i].entryText)
		} else {
			buf.AppendString(fields[i].key)
			buf.AppendByte('=')
			buf.AppendAny(fields[i].value)
		}
		spans = append(spans, fieldSpan{
			entryStart: start,
			entryEnd:   buf.Len(),
			keyLen:     len(fields[i].key),
		})
	}
	entriesText := buf.String()

	for i := range fields {
		span := spans[i]
		entry := entriesText[span.entryStart:span.entryEnd]
		fields[i].entryText = entry
		fields[i].key = entry[:span.keyLen]
		fields[i].textValue = entry[span.keyLen+1:]
	}

	var valuesText string
	if len(fields) == 1 {
		valuesText = fields[0].textValue
	} else {
		buf.Reset()
		for i := range fields {
			if i > 0 {
				buf.AppendString(", ")
			}
			buf.AppendString(fields[i].textValue)
		}
		valuesText = buf.String()
	}

	buf.Reset()
	for i := range fields {
		if i > 0 {
			buf.AppendByte(',')
		}
		start := buf.Len()
		if fields[i].jsonBytes != nil {
			buf.Append(fields[i].jsonBytes)
		} else {
			appendJSONString(buf, fields[i].key)
			buf.AppendByte(':')
			appendJSONAny(buf, fields[i].value)
		}
		spans[i].jsonStart = start
		spans[i].jsonEnd = buf.Len()
	}
	jsonBytes := append([]byte(nil), buf.Bytes()...)

	for i := range fields {
		span := spans[i]
		fields[i].jsonBytes = jsonBytes[span.jsonStart:span.jsonEnd:span.jsonEnd]
	}

	return &ContextFields{
		fields:      fields,
		valuesText:  valuesText,
		entriesText: entriesText,
		jsonBytes:   jsonBytes,
	}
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

// appendContextField extends existing's pre-joined snapshots with one new field
// without re-iterating previous fields.
func appendContextField(existing *ContextFields, fields []Field, field Field) *ContextFields {
	buf := newBuffer()
	defer buf.Free()

	buf.AppendString(existing.valuesText)
	buf.AppendString(", ")
	buf.AppendString(field.textValue)
	valuesText := buf.String()

	buf.Reset()
	buf.AppendString(existing.entriesText)
	buf.AppendString(", ")
	buf.AppendString(field.entryText)
	entriesText := buf.String()

	jsonBytes := make([]byte, 0, len(existing.jsonBytes)+1+len(field.jsonBytes))
	jsonBytes = append(jsonBytes, existing.jsonBytes...)
	jsonBytes = append(jsonBytes, ',')
	jsonBytes = append(jsonBytes, field.jsonBytes...)

	return &ContextFields{
		fields:      fields,
		valuesText:  valuesText,
		entriesText: entriesText,
		jsonBytes:   jsonBytes,
	}
}

// buildContextFields builds the pre-joined text and JSON snapshots for fields.
func buildContextFields(fields []Field) *ContextFields {
	if len(fields) == 1 {
		f := fields[0]
		return &ContextFields{
			fields:      fields,
			valuesText:  f.textValue,
			entriesText: f.entryText,
			jsonBytes:   f.jsonBytes,
		}
	}

	buf := newBuffer()
	defer buf.Free()

	for i, f := range fields {
		if i > 0 {
			buf.AppendString(", ")
		}
		buf.AppendString(f.textValue)
	}
	valuesText := buf.String()

	buf.Reset()
	for i, f := range fields {
		if i > 0 {
			buf.AppendString(", ")
		}
		buf.AppendString(f.entryText)
	}
	entriesText := buf.String()

	jsonLen := len(fields) - 1
	for _, f := range fields {
		jsonLen += len(f.jsonBytes)
	}
	jsonBytes := make([]byte, 0, jsonLen)
	for i, f := range fields {
		if i > 0 {
			jsonBytes = append(jsonBytes, ',')
		}
		jsonBytes = append(jsonBytes, f.jsonBytes...)
	}

	return &ContextFields{
		fields:      fields,
		valuesText:  valuesText,
		entriesText: entriesText,
		jsonBytes:   jsonBytes,
	}
}

// newField constructs a Field with pre-encoded text and JSON representations.
func newField(key string, value any) Field {
	buf := newBuffer()
	defer buf.Free()

	buf.AppendString(key)
	buf.AppendByte('=')
	buf.AppendAny(value)
	entryText := buf.String()

	buf.Reset()
	appendJSONString(buf, key)
	buf.AppendByte(':')
	appendJSONAny(buf, value)
	jsonBytes := append([]byte(nil), buf.Bytes()...)

	return Field{
		key:       entryText[:len(key)],
		value:     value,
		textValue: entryText[len(key)+1:],
		entryText: entryText,
		jsonBytes: jsonBytes,
	}
}
