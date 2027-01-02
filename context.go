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
)

// attrsKey is the context key type used to look up Attrs in wrapped contexts.
type attrsKey struct{}

// attrsContextKey is the pre-boxed context key for Attrs lookups.
var attrsContextKey any = attrsKey{}

// logCtx embeds context.Context and stores Attrs inline for single-alloc
// construction and fast type-assertion lookup.
type logCtx struct {
	context.Context
	attrs Attrs
}

// Value returns the attached Attrs for attrsContextKey, delegating all other
// keys to the parent context.
func (c *logCtx) Value(key any) any {
	if key == attrsContextKey {
		return &c.attrs
	}

	return c.Context.Value(key)
}

// WithAttr returns a copy of parent with key set to value, replacing any
// existing entry in place without modifying parent. It panics if parent is
// nil or key is empty.
func WithAttr(parent context.Context, key string, value any) context.Context {
	if parent == nil {
		panic("logy: nil parent context")
	}

	if key == "" {
		panic("logy: empty attribute key")
	}

	entry := attrEntry{key: key, value: value}
	existing := AttrsFrom(parent)

	if existing == nil || len(existing.entries) == 0 {
		return &logCtx{
			Context: parent,
			attrs:   Attrs{entries: []attrEntry{entry}},
		}
	}

	copied := make([]attrEntry, len(existing.entries), len(existing.entries)+1)
	replaced := false

	for i, current := range existing.entries {
		if current.key == key {
			copied[i] = entry
			replaced = true
		} else {
			copied[i] = current
		}
	}

	if !replaced {
		copied = append(copied, entry)
	}

	return &logCtx{
		Context: parent,
		attrs:   Attrs{entries: copied},
	}
}

// WithAttrs returns a copy of parent with alternating string key and value
// pairs added in order, replacing duplicates in place. It panics if parent
// is nil, len(keyValues) is odd, or any key is empty or not a string.
func WithAttrs(parent context.Context, keyValues ...any) context.Context {
	if parent == nil {
		panic("logy: nil parent context")
	}

	if len(keyValues)%2 != 0 {
		panic("logy: odd number of attribute arguments")
	}

	if len(keyValues) == 0 {
		return parent
	}

	pairCount := len(keyValues) / 2
	existing := AttrsFrom(parent)

	var entries []attrEntry
	if existing == nil || len(existing.entries) == 0 {
		entries = make([]attrEntry, 0, pairCount)
	} else {
		entries = make([]attrEntry, len(existing.entries), len(existing.entries)+pairCount)
		copy(entries, existing.entries)
	}

	for i := 0; i < len(keyValues); i += 2 {
		key, ok := keyValues[i].(string)
		if !ok {
			panic("logy: attribute key must be a string")
		}
		if key == "" {
			panic("logy: empty attribute key")
		}

		val := keyValues[i+1]
		replaced := false

		for j := range entries {
			if entries[j].key == key {
				entries[j].value = val
				replaced = true
				break
			}
		}

		if !replaced {
			entries = append(entries, attrEntry{key: key, value: val})
		}
	}

	return &logCtx{
		Context: parent,
		attrs:   Attrs{entries: entries},
	}
}

// AttrsFrom returns the contextual log attributes attached to ctx, or nil
// if ctx is nil or carries no attributes.
func AttrsFrom(ctx context.Context) *Attrs {
	if ctx == nil {
		return nil
	}

	if ac, ok := ctx.(*logCtx); ok {
		return &ac.attrs
	}

	attrs, ok := ctx.Value(attrsContextKey).(*Attrs)
	if ok {
		return attrs
	}

	return nil
}
