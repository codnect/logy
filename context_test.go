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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithValue(t *testing.T) {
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
			wantPanic: errors.New("logy: empty context field key"),
		},
		{
			name:        "first field",
			parent:      context.Background(),
			key:         "req",
			value:       "123",
			wantText:    "123",
			wantEntries: "req=123",
			wantJSON:    `"req":"123"`,
		},
		{
			name:        "appends second field",
			parent:      WithValue(context.Background(), "req", "123"),
			key:         "user",
			value:       42,
			wantText:    "123, 42",
			wantEntries: "req=123, user=42",
			wantJSON:    `"req":"123","user":42`,
		},
		{
			name:        "replaces single existing field",
			parent:      WithValue(context.Background(), "req", "old"),
			key:         "req",
			value:       "new",
			wantText:    "new",
			wantEntries: "req=new",
			wantJSON:    `"req":"new"`,
		},
		{
			name:        "replaces existing field in multi-field context",
			parent:      WithValue(WithValue(context.Background(), "req", "old"), "user", "alice"),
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
					WithValue(tc.parent, tc.key, tc.value)
				})
				return
			}

			// when
			ctx := WithValue(tc.parent, tc.key, tc.value)
			cf := ContextFieldsFrom(ctx)

			// then
			require.NotNil(t, cf)
			assert.Equal(t, tc.wantText, cf.valuesText)
			assert.Equal(t, tc.wantEntries, cf.entriesText)
			assert.Equal(t, tc.wantJSON, string(cf.jsonBytes))

			field, ok := cf.Field(tc.key)
			assert.True(t, ok)
			assert.Equal(t, tc.key, field.Key())
			assert.Equal(t, tc.value, field.Value())
		})
	}
}

func TestWithValue_DoesNotMutateParent(t *testing.T) {
	// given
	parent := WithValue(context.Background(), "req", "original")

	// when
	child := WithValue(parent, "req", "updated")

	// then
	parentField, ok := ContextFieldsFrom(parent).Field("req")
	require.True(t, ok)
	assert.Equal(t, "original", parentField.Text())

	childField, ok := ContextFieldsFrom(child).Field("req")
	require.True(t, ok)
	assert.Equal(t, "updated", childField.Text())
}

func TestWithValues(t *testing.T) {
	testCases := []struct {
		name        string
		parent      context.Context
		values      map[string]any
		wantNil     bool
		wantText    string
		wantEntries string
		wantJSON    string
		wantPanic   error
	}{
		{
			name:      "nil parent panics",
			parent:    nil,
			values:    map[string]any{"a": 1},
			wantPanic: errors.New("logy: nil parent context"),
		},
		{
			name:      "empty key panics",
			parent:    context.Background(),
			values:    map[string]any{"": 1},
			wantPanic: errors.New("logy: empty context field key"),
		},
		{
			name:    "empty map returns parent unchanged",
			parent:  context.Background(),
			values:  map[string]any{},
			wantNil: true,
		},
		{
			name:        "single key",
			parent:      context.Background(),
			values:      map[string]any{"a": "only"},
			wantText:    "only",
			wantEntries: "a=only",
			wantJSON:    `"a":"only"`,
		},
		{
			name:        "adds multiple keys in sorted order",
			parent:      context.Background(),
			values:      map[string]any{"b": 2, "a": "x"},
			wantText:    "x, 2",
			wantEntries: "a=x, b=2",
			wantJSON:    `"a":"x","b":2`,
		},
		{
			name:        "merges and replaces existing keys",
			parent:      WithValue(WithValue(context.Background(), "a", "old"), "keep", 1),
			values:      map[string]any{"a": "new", "b": true},
			wantText:    "new, 1, true",
			wantEntries: "a=new, keep=1, b=true",
			wantJSON:    `"a":"new","keep":1,"b":true`,
		},
		{
			name:   "more than 16 keys",
			parent: context.Background(),
			values: map[string]any{
				"k01": 1, "k02": 2, "k03": 3, "k04": 4,
				"k05": 5, "k06": 6, "k07": 7, "k08": 8,
				"k09": 9, "k10": 10, "k11": 11, "k12": 12,
				"k13": 13, "k14": 14, "k15": 15, "k16": 16,
				"k17": 17,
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
					WithValues(tc.parent, tc.values)
				})
				return
			}

			// when
			ctx := WithValues(tc.parent, tc.values)
			cf := ContextFieldsFrom(ctx)

			// then
			if tc.wantNil {
				assert.Equal(t, tc.parent, ctx)
				assert.Nil(t, cf)
				return
			}

			require.NotNil(t, cf)
			assert.Equal(t, tc.wantText, cf.valuesText)
			assert.Equal(t, tc.wantEntries, cf.entriesText)
			assert.Equal(t, tc.wantJSON, string(cf.jsonBytes))
		})
	}
}

func TestContextFields_Methods(t *testing.T) {
	testCases := []struct {
		name      string
		cf        *ContextFields
		lookupKey string
		wantLen   int
		wantEmpty bool
		wantFound bool
		wantKeys  []string
	}{
		{
			name:      "nil context fields",
			cf:        nil,
			lookupKey: "req",
			wantLen:   0,
			wantEmpty: true,
			wantFound: false,
		},
		{
			name:      "populated context fields",
			cf:        ContextFieldsFrom(WithValue(WithValue(context.Background(), "req", "1"), "user", "bob")),
			lookupKey: "user",
			wantLen:   2,
			wantEmpty: false,
			wantFound: true,
			wantKeys:  []string{"req", "user"},
		},
		{
			name:      "missing key",
			cf:        ContextFieldsFrom(WithValue(context.Background(), "req", "1")),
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
			length := tc.cf.Len()
			empty := tc.cf.IsEmpty()
			_, found := tc.cf.Field(tc.lookupKey)

			var keys []string
			for field := range tc.cf.All() {
				keys = append(keys, field.Key())
			}

			// then
			assert.Equal(t, tc.wantLen, length)
			assert.Equal(t, tc.wantEmpty, empty)
			assert.Equal(t, tc.wantFound, found)
			assert.Equal(t, tc.wantKeys, keys)
		})
	}
}

func TestContextFields_AllStopsEarly(t *testing.T) {
	// given
	ctx := WithValue(WithValue(context.Background(), "a", 1), "b", 2)
	cf := ContextFieldsFrom(ctx)

	// when
	var keys []string
	for field := range cf.All() {
		keys = append(keys, field.Key())
		break
	}

	// then
	assert.Equal(t, []string{"a"}, keys)
}

func TestContextFieldsFrom_NilContext(t *testing.T) {
	// given

	// when
	cf := ContextFieldsFrom(nil)

	// then
	assert.Nil(t, cf)
}
