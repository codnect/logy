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
	"iter"
	"sync"
	"sync/atomic"
)

const (
	// jsonUnencoded indicates that JSON members have not been encoded yet.
	jsonUnencoded uint32 = iota

	// jsonSeenOnce indicates that JSON members were encoded directly once
	// without allocating a cached copy.
	jsonSeenOnce

	// jsonCached indicates that the encoded JSON members are cached in jsonBytes.
	jsonCached
)

// Attr is a named contextual attribute carried by a context.Context.
type Attr struct {
	key       string
	value     any
	textValue string
	entryText string
}

// Key returns the attribute's name.
func (a Attr) Key() string {
	return a.key
}

// Value returns the attribute's original value.
func (a Attr) Value() any {
	return a.value
}

// String returns the attribute formatted as "key=value".
func (a Attr) String() string {
	return a.entryText
}

// attrEntry stores a raw key-value pair before format-specific encoding.
type attrEntry struct {
	key   string
	value any
}

// attrEntryRange records a single entry's byte range inside entriesText.
type attrEntryRange struct {
	start  int
	end    int
	keyLen int
}

// textAttr stores pre-formatted text views of an attribute entry.
type textAttr struct {
	textValue string
	entryText string
}

// Attrs is an immutable, ordered collection of contextual log attributes.
// Text and JSON representations are encoded lazily on demand.
type Attrs struct {
	entries []attrEntry

	textReady   atomic.Bool
	textOnce    sync.Once
	valuesText  string     // pre-joined "v1, v2, ..."
	entriesText string     // pre-joined "k1=v1, k2=v2, ..."
	textAttrs   []textAttr // parallel to entries

	jsonState atomic.Uint32
	jsonOnce  sync.Once
	jsonBytes []byte // pre-joined `"k1":v1,"k2":v2,...`
}

// Get returns the attribute with the given key, if present.
func (a *Attrs) Get(key string) (Attr, bool) {
	if a == nil {
		return Attr{}, false
	}

	for i, entry := range a.entries {
		if entry.key == key {
			a.ensureText()
			ta := a.textAttrs[i]
			return Attr{
				key:       entry.key,
				value:     entry.value,
				textValue: ta.textValue,
				entryText: ta.entryText,
			}, true
		}
	}

	return Attr{}, false
}

// Len returns the number of attributes in a.
func (a *Attrs) Len() int {
	if a == nil {
		return 0
	}

	return len(a.entries)
}

// IsEmpty reports whether a contains no attributes.
func (a *Attrs) IsEmpty() bool {
	return a.Len() == 0
}

// All returns an iterator over all attributes in insertion order.
func (a *Attrs) All() iter.Seq[Attr] {
	return func(yield func(Attr) bool) {
		if a == nil || len(a.entries) == 0 {
			return
		}

		a.ensureText()

		for i, entry := range a.entries {
			ta := a.textAttrs[i]
			if !yield(Attr{
				key:       entry.key,
				value:     entry.value,
				textValue: ta.textValue,
				entryText: ta.entryText,
			}) {
				return
			}
		}
	}
}

// valuesSnapshot returns the cached comma-separated attribute values text.
func (a *Attrs) valuesSnapshot() string {
	a.ensureText()
	return a.valuesText
}

// entriesSnapshot returns the cached comma-separated key=value entries text.
func (a *Attrs) entriesSnapshot() string {
	a.ensureText()
	return a.entriesText
}

// appendJSON writes the JSON object members into buf, encoding directly on
// first use and caching the snapshot from the second call onward.
func (a *Attrs) appendJSON(buf *buffer) {
	if a.jsonState.Load() == jsonCached {
		buf.Append(a.jsonBytes)
		return
	}

	if a.jsonState.CompareAndSwap(jsonUnencoded, jsonSeenOnce) {
		a.writeJSON(buf)
		return
	}

	a.initJSON()
	buf.Append(a.jsonBytes)
}

// jsonSnapshot returns the cached JSON object members without surrounding braces.
func (a *Attrs) jsonSnapshot() []byte {
	if a.jsonState.Load() != jsonCached {
		a.initJSON()
	}

	return a.jsonBytes
}

// ensureText initializes the text representations once.
func (a *Attrs) ensureText() {
	if !a.textReady.Load() {
		a.initText()
	}
}

// initText builds the text snapshot once and marks it ready.
func (a *Attrs) initText() {
	a.textOnce.Do(func() {
		a.buildText()
		a.textReady.Store(true)
	})
}

// initJSON builds the JSON snapshot once and marks it cached.
func (a *Attrs) initJSON() {
	a.jsonOnce.Do(func() {
		a.buildJSON()
		a.jsonState.Store(jsonCached)
	})
}

// buildText encodes all attributes into shared contiguous entries and values strings.
func (a *Attrs) buildText() {
	n := len(a.entries)
	if n == 0 {
		return
	}

	var rangeBuf [16]attrEntryRange
	ranges := rangeBuf[:0]
	if n > len(rangeBuf) {
		ranges = make([]attrEntryRange, 0, n)
	}

	buf := newBuffer()
	defer buf.Free()

	for i := range a.entries {
		if i > 0 {
			buf.AppendString(", ")
		}

		start := buf.Len()
		buf.AppendString(a.entries[i].key)
		buf.AppendByte('=')
		buf.AppendAny(a.entries[i].value)
		ranges = append(ranges, attrEntryRange{
			start:  start,
			end:    buf.Len(),
			keyLen: len(a.entries[i].key),
		})
	}

	entriesText := buf.String()

	textAttrs := make([]textAttr, n)
	for i := range a.entries {
		r := ranges[i]
		entry := entriesText[r.start:r.end]
		textAttrs[i] = textAttr{
			entryText: entry,
			textValue: entry[r.keyLen+1:],
		}
	}

	var valuesText string
	if n == 1 {
		valuesText = textAttrs[0].textValue
	} else {
		buf.Reset()

		for i := range textAttrs {
			if i > 0 {
				buf.AppendString(", ")
			}
			buf.AppendString(textAttrs[i].textValue)
		}

		valuesText = buf.String()
	}

	a.entriesText = entriesText
	a.valuesText = valuesText
	a.textAttrs = textAttrs
}

// writeJSON encodes all attributes into buf as comma-separated JSON members.
func (a *Attrs) writeJSON(buf *buffer) {
	for i := range a.entries {
		if i > 0 {
			buf.AppendByte(',')
		}

		appendJSONString(buf, a.entries[i].key)
		buf.AppendByte(':')
		appendJSONAny(buf, a.entries[i].value)
	}
}

// buildJSON encodes all attributes into a single contiguous JSON members buffer.
func (a *Attrs) buildJSON() {
	if len(a.entries) == 0 {
		return
	}

	buf := newBuffer()
	defer buf.Free()

	a.writeJSON(buf)
	a.jsonBytes = append([]byte(nil), buf.Bytes()...)
}
