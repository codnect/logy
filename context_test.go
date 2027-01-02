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
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithAttr(t *testing.T) {
	testCases := []struct {
		name        string
		parent      context.Context
		key         string
		value       any
		wantText    string
		wantEntries string
		wantJSON    string
		wantPanic   error
	}{
		{
			name:      "nil parent panics",
			parent:    nil,
			key:       "req",
			value:     "123",
			wantPanic: errors.New("logy: nil parent context"),
		},
		{
			name:      "empty key panics",
			parent:    context.Background(),
			key:       "",
			value:     "123",
			wantPanic: errors.New("logy: empty attribute key"),
		},
		{
			name:        "first attr",
			parent:      context.Background(),
			key:         "req",
			value:       "123",
			wantText:    "123",
			wantEntries: "req=123",
			wantJSON:    `"req":"123"`,
		},
		{
			name:        "appends second attr",
			parent:      WithAttr(context.Background(), "req", "123"),
			key:         "user",
			value:       42,
			wantText:    "123, 42",
			wantEntries: "req=123, user=42",
			wantJSON:    `"req":"123","user":42`,
		},
		{
			name:        "replaces single existing attr",
			parent:      WithAttr(context.Background(), "req", "old"),
			key:         "req",
			value:       "new",
			wantText:    "new",
			wantEntries: "req=new",
			wantJSON:    `"req":"new"`,
		},
		{
			name:        "replaces existing attr in multi-attr context",
			parent:      WithAttr(WithAttr(context.Background(), "req", "old"), "user", "alice"),
			key:         "req",
			value:       "new",
			wantText:    "new, alice",
			wantEntries: "req=new, user=alice",
			wantJSON:    `"req":"new","user":"alice"`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					WithAttr(tc.parent, tc.key, tc.value)
				})
				return
			}

			// when
			ctx := WithAttr(tc.parent, tc.key, tc.value)
			attrs := AttrsFrom(ctx)

			// then
			require.NotNil(t, attrs)
			assert.Equal(t, tc.wantText, attrs.valuesSnapshot())
			assert.Equal(t, tc.wantEntries, attrs.entriesSnapshot())
			assert.Equal(t, tc.wantJSON, string(attrs.jsonSnapshot()))

			attr, ok := attrs.Get(tc.key)
			assert.True(t, ok)
			assert.Equal(t, tc.key, attr.Key())
			assert.Equal(t, tc.value, attr.Value())
		})
	}
}

func TestWithAttr_DoesNotMutateParent(t *testing.T) {
	// given
	parent := WithAttr(context.Background(), "req", "original")

	// when
	child := WithAttr(parent, "req", "updated")

	// then
	parentAttr, ok := AttrsFrom(parent).Get("req")
	require.True(t, ok)
	assert.Equal(t, "original", parentAttr.Value())
	assert.Equal(t, "req=original", parentAttr.String())

	childAttr, ok := AttrsFrom(child).Get("req")
	require.True(t, ok)
	assert.Equal(t, "updated", childAttr.Value())
	assert.Equal(t, "req=updated", childAttr.String())
}

func TestWithAttrs(t *testing.T) {
	testCases := []struct {
		name        string
		parent      context.Context
		keyValues   []any
		wantNil     bool
		wantText    string
		wantEntries string
		wantJSON    string
		wantPanic   error
	}{
		{
			name:      "nil parent panics",
			parent:    nil,
			keyValues: []any{"a", 1},
			wantPanic: errors.New("logy: nil parent context"),
		},
		{
			name:      "odd number of arguments panics",
			parent:    context.Background(),
			keyValues: []any{"a", 1, "orphan"},
			wantPanic: errors.New("logy: odd number of attribute arguments"),
		},
		{
			name:      "non-string key panics",
			parent:    context.Background(),
			keyValues: []any{123, "val"},
			wantPanic: errors.New("logy: attribute key must be a string"),
		},
		{
			name:      "non-string key with existing parent panics",
			parent:    WithAttr(context.Background(), "keep", 1),
			keyValues: []any{123, "val"},
			wantPanic: errors.New("logy: attribute key must be a string"),
		},
		{
			name:      "empty key panics",
			parent:    context.Background(),
			keyValues: []any{"", 1},
			wantPanic: errors.New("logy: empty attribute key"),
		},
		{
			name:      "empty key with existing parent panics",
			parent:    WithAttr(context.Background(), "keep", 1),
			keyValues: []any{"", 1},
			wantPanic: errors.New("logy: empty attribute key"),
		},
		{
			name:      "no arguments returns parent unchanged",
			parent:    context.Background(),
			keyValues: nil,
			wantNil:   true,
		},
		{
			name:        "single key",
			parent:      context.Background(),
			keyValues:   []any{"a", "only"},
			wantText:    "only",
			wantEntries: "a=only",
			wantJSON:    `"a":"only"`,
		},
		{
			name:        "preserves insertion order",
			parent:      context.Background(),
			keyValues:   []any{"b", 2, "a", "x"},
			wantText:    "2, x",
			wantEntries: "b=2, a=x",
			wantJSON:    `"b":2,"a":"x"`,
		},
		{
			name:        "duplicate key in same call replaces in place",
			parent:      context.Background(),
			keyValues:   []any{"a", 1, "b", 2, "a", 3},
			wantText:    "3, 2",
			wantEntries: "a=3, b=2",
			wantJSON:    `"a":3,"b":2`,
		},
		{
			name:        "merges and replaces existing keys",
			parent:      WithAttr(WithAttr(context.Background(), "a", "old"), "keep", 1),
			keyValues:   []any{"a", "new", "b", true},
			wantText:    "new, 1, true",
			wantEntries: "a=new, keep=1, b=true",
			wantJSON:    `"a":"new","keep":1,"b":true`,
		},
		{
			name:   "more than 16 keys",
			parent: context.Background(),
			keyValues: []any{
				"k01", 1, "k02", 2, "k03", 3, "k04", 4,
				"k05", 5, "k06", 6, "k07", 7, "k08", 8,
				"k09", 9, "k10", 10, "k11", 11, "k12", 12,
				"k13", 13, "k14", 14, "k15", 15, "k16", 16,
				"k17", 17,
			},
			wantText:    "1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17",
			wantEntries: "k01=1, k02=2, k03=3, k04=4, k05=5, k06=6, k07=7, k08=8, k09=9, k10=10, k11=11, k12=12, k13=13, k14=14, k15=15, k16=16, k17=17",
			wantJSON:    `"k01":1,"k02":2,"k03":3,"k04":4,"k05":5,"k06":6,"k07":7,"k08":8,"k09":9,"k10":10,"k11":11,"k12":12,"k13":13,"k14":14,"k15":15,"k16":16,"k17":17`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					WithAttrs(tc.parent, tc.keyValues...)
				})
				return
			}

			// when
			ctx := WithAttrs(tc.parent, tc.keyValues...)
			attrs := AttrsFrom(ctx)

			// then
			if tc.wantNil {
				assert.Equal(t, tc.parent, ctx)
				assert.Nil(t, attrs)
				return
			}

			require.NotNil(t, attrs)
			assert.Equal(t, tc.wantText, attrs.valuesSnapshot())
			assert.Equal(t, tc.wantEntries, attrs.entriesSnapshot())
			assert.Equal(t, tc.wantJSON, string(attrs.jsonSnapshot()))
		})
	}
}

func TestAttrs_Methods(t *testing.T) {
	testCases := []struct {
		name      string
		attrs     *Attrs
		lookupKey string
		wantLen   int
		wantEmpty bool
		wantFound bool
		wantKeys  []string
	}{
		{
			name:      "nil attrs",
			attrs:     nil,
			lookupKey: "req",
			wantLen:   0,
			wantEmpty: true,
			wantFound: false,
		},
		{
			name:      "populated attrs",
			attrs:     AttrsFrom(WithAttr(WithAttr(context.Background(), "req", "1"), "user", "bob")),
			lookupKey: "user",
			wantLen:   2,
			wantEmpty: false,
			wantFound: true,
			wantKeys:  []string{"req", "user"},
		},
		{
			name:      "missing key",
			attrs:     AttrsFrom(WithAttr(context.Background(), "req", "1")),
			lookupKey: "missing",
			wantLen:   1,
			wantEmpty: false,
			wantFound: false,
			wantKeys:  []string{"req"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			length := tc.attrs.Len()
			empty := tc.attrs.IsEmpty()
			_, found := tc.attrs.Get(tc.lookupKey)

			var keys []string
			for attr := range tc.attrs.All() {
				keys = append(keys, attr.Key())
			}

			// then
			assert.Equal(t, tc.wantLen, length)
			assert.Equal(t, tc.wantEmpty, empty)
			assert.Equal(t, tc.wantFound, found)
			assert.Equal(t, tc.wantKeys, keys)
		})
	}
}

func TestAttrs_AllStopsEarly(t *testing.T) {
	// given
	ctx := WithAttr(WithAttr(context.Background(), "a", 1), "b", 2)
	attrs := AttrsFrom(ctx)

	// when
	var keys []string
	for attr := range attrs.All() {
		keys = append(keys, attr.Key())
		break
	}

	// then
	assert.Equal(t, []string{"a"}, keys)
}

func TestAttrsFrom_NilContext(t *testing.T) {
	// given

	// when
	attrs := AttrsFrom(nil)

	// then
	assert.Nil(t, attrs)
}

func TestAttrsFrom_WrappedContextPreservesValues(t *testing.T) {
	// given
	type customKey struct{}
	parent := context.WithValue(context.Background(), customKey{}, "parent-val")
	withAttrs := WithAttr(parent, "req", "123")
	wrapped := context.WithValue(withAttrs, "other", "val")

	// when
	attrs := AttrsFrom(wrapped)

	// then
	require.NotNil(t, attrs)
	assert.Equal(t, "req=123", attrs.entriesSnapshot())
	assert.Equal(t, "parent-val", withAttrs.Value(customKey{}))
	assert.Equal(t, "val", wrapped.Value("other"))
}

func TestAttrs_AppendJSONCachesOnSecondUse(t *testing.T) {
	// given
	ctx := WithAttrs(context.Background(), "a", 1, "b", "two")
	attrs := AttrsFrom(ctx)
	require.NotNil(t, attrs)

	// when: first call writes directly without caching
	buf := newBuffer()
	defer buf.Free()
	attrs.appendJSON(buf)

	// then
	assert.Equal(t, `"a":1,"b":"two"`, buf.String())
	assert.Equal(t, jsonSeenOnce, attrs.jsonState.Load())
	assert.Nil(t, attrs.jsonBytes)

	// when: second call populates the cache
	buf.Reset()
	attrs.appendJSON(buf)

	// then
	assert.Equal(t, `"a":1,"b":"two"`, buf.String())
	assert.Equal(t, jsonCached, attrs.jsonState.Load())
	assert.Equal(t, `"a":1,"b":"two"`, string(attrs.jsonBytes))

	// when: third call reuses cached bytes
	buf.Reset()
	attrs.appendJSON(buf)

	// then
	assert.Equal(t, `"a":1,"b":"two"`, buf.String())
}

func TestAttrs_ConcurrentLazyInit(t *testing.T) {
	// given
	ctx := WithAttrs(context.Background(), "a", 1, "b", "two", "c", true)
	attrs := AttrsFrom(ctx)
	require.NotNil(t, attrs)

	// when
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.Equal(t, "1, two, true", attrs.valuesSnapshot())
			assert.Equal(t, "a=1, b=two, c=true", attrs.entriesSnapshot())
			buf := newBuffer()
			defer buf.Free()
			attrs.appendJSON(buf)
			assert.Equal(t, `"a":1,"b":"two","c":true`, buf.String())
			assert.Equal(t, `"a":1,"b":"two","c":true`, string(attrs.jsonSnapshot()))
			attr, ok := attrs.Get("b")
			assert.True(t, ok)
			assert.Equal(t, "two", attr.Value())
			assert.Equal(t, "b=two", attr.String())
			child := WithAttr(ctx, "d", 4)
			assert.Equal(t, 4, AttrsFrom(child).Len())
		}()
	}
	wg.Wait()
}
