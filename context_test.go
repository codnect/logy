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
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithValue(t *testing.T) {
	// given
	parent := WithValue(context.Background(), "traceId", "t1")

	// when
	child := WithValue(parent, "spanId", "s1")
	replaced := WithValue(child, "traceId", "t2")

	// then
	parentFields := ContextFieldsFrom(parent)
	require.NotNil(t, parentFields)
	assert.Equal(t, 1, parentFields.Len())
	f, ok := parentFields.Field("traceId")
	assert.True(t, ok)
	assert.Equal(t, "t1", f.Value())
	assert.Equal(t, "t1", f.Text())

	childFields := ContextFieldsFrom(child)
	require.NotNil(t, childFields)
	assert.Equal(t, 2, childFields.Len())

	replacedFields := ContextFieldsFrom(replaced)
	require.NotNil(t, replacedFields)
	assert.Equal(t, 2, replacedFields.Len())
	f, ok = replacedFields.Field("traceId")
	assert.True(t, ok)
	assert.Equal(t, "t2", f.Value())
	assert.Equal(t, "t2", f.Text())
}

func TestWithValue_Panics(t *testing.T) {
	assert.Panics(t, func() {
		WithValue(nil, "k", "v")
	})

	assert.Panics(t, func() {
		WithValue(context.Background(), "", "v")
	})
}

func TestWithValues(t *testing.T) {
	// given
	parent := WithValue(context.Background(), "a", 1)

	// when
	ctx := WithValues(parent, map[string]any{
		"b": "two",
		"a": 10,
		"c": true,
	})

	// then
	cf := ContextFieldsFrom(ctx)
	require.NotNil(t, cf)
	assert.Equal(t, 3, cf.Len())

	var keys []string
	for field := range cf.All() {
		keys = append(keys, field.Key())
	}
	assert.Equal(t, []string{"a", "b", "c"}, keys)

	a, ok := cf.Field("a")
	assert.True(t, ok)
	assert.Equal(t, 10, a.Value())

	// parent remains unchanged
	parentA, ok := ContextFieldsFrom(parent).Field("a")
	assert.True(t, ok)
	assert.Equal(t, 1, parentA.Value())
}

func TestContextFieldsFrom_Empty(t *testing.T) {
	assert.Nil(t, ContextFieldsFrom(nil))
	assert.Nil(t, ContextFieldsFrom(context.Background()))
	assert.True(t, (*ContextFields)(nil).IsEmpty())
	assert.Equal(t, 0, (*ContextFields)(nil).Len())

	_, ok := (*ContextFields)(nil).Field("missing")
	assert.False(t, ok)
}

func TestJSONFormatter_ContextFields(t *testing.T) {
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("includes context fields", func(t *testing.T) {
		ctx := WithValue(context.Background(), "traceId", "abc")
		ctx = WithValue(ctx, "count", 42)
		ctx = WithValue(ctx, "err", errors.New("boom"))
		ctx = WithValue(ctx, "at", ts)

		formatter, err := NewJSONFormatter(DefaultJSONOptions())
		require.NoError(t, err)

		out, err := formatter.Format(ctx, testRecord())
		require.NoError(t, err)

		var parsed map[string]any
		require.NoError(t, json.Unmarshal(out, &parsed))

		ctxObj, ok := parsed[ContextKey].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "abc", ctxObj["traceId"])
		assert.Equal(t, float64(42), ctxObj["count"])
		assert.Equal(t, "boom", ctxObj["err"])
		assert.Equal(t, "2026-01-02T03:04:05Z", ctxObj["at"])
	})

	t.Run("omits context key when empty", func(t *testing.T) {
		formatter, err := NewJSONFormatter(DefaultJSONOptions())
		require.NoError(t, err)

		out, err := formatter.Format(context.Background(), testRecord())
		require.NoError(t, err)

		var parsed map[string]any
		require.NoError(t, json.Unmarshal(out, &parsed))
		_, exists := parsed[ContextKey]
		assert.False(t, exists)
	})

	t.Run("excludes entire context object", func(t *testing.T) {
		ctx := WithValue(context.Background(), "traceId", "abc")
		formatter, err := NewJSONFormatter(JSONOptions{
			ExcludedKeys: []string{ContextKey},
		})
		require.NoError(t, err)

		out, err := formatter.Format(ctx, testRecord())
		require.NoError(t, err)

		var parsed map[string]any
		require.NoError(t, json.Unmarshal(out, &parsed))
		_, exists := parsed[ContextKey]
		assert.False(t, exists)
	})

	t.Run("overrides context key name", func(t *testing.T) {
		ctx := WithValue(context.Background(), "traceId", "abc")
		formatter, err := NewJSONFormatter(JSONOptions{
			KeyOverrides: map[string]string{ContextKey: "mdc"},
		})
		require.NoError(t, err)

		out, err := formatter.Format(ctx, testRecord())
		require.NoError(t, err)

		var parsed map[string]any
		require.NoError(t, json.Unmarshal(out, &parsed))
		mdc, ok := parsed["mdc"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "abc", mdc["traceId"])
	})

	t.Run("excludes individual context keys without trailing comma", func(t *testing.T) {
		ctx := WithValue(context.Background(), "traceId", "abc")
		ctx = WithValue(ctx, "secret", "s3cr3t")

		formatter, err := NewJSONFormatter(JSONOptions{
			ExcludedContextKeys: []string{"secret"},
		})
		require.NoError(t, err)

		out, err := formatter.Format(ctx, testRecord())
		require.NoError(t, err)

		var parsed map[string]any
		require.NoError(t, json.Unmarshal(out, &parsed))
		ctxObj, ok := parsed[ContextKey].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, map[string]any{"traceId": "abc"}, ctxObj)
	})

	t.Run("omits context object when all fields are excluded", func(t *testing.T) {
		ctx := WithValue(context.Background(), "secret", "s3cr3t")

		formatter, err := NewJSONFormatter(JSONOptions{
			ExcludedContextKeys: []string{"secret"},
		})
		require.NoError(t, err)

		out, err := formatter.Format(ctx, testRecord())
		require.NoError(t, err)

		var parsed map[string]any
		require.NoError(t, json.Unmarshal(out, &parsed))
		_, exists := parsed[ContextKey]
		assert.False(t, exists)
	})

	t.Run("encodes plain error in additional fields as string", func(t *testing.T) {
		formatter, err := NewJSONFormatter(JSONOptions{
			AdditionalFields: map[string]any{"cause": errors.New("disk full")},
		})
		require.NoError(t, err)

		out, err := formatter.Format(context.Background(), testRecord())
		require.NoError(t, err)

		var parsed map[string]any
		require.NoError(t, json.Unmarshal(out, &parsed))
		assert.Equal(t, "disk full", parsed["cause"])
	})
}

func TestPatternFormatter_ContextFields(t *testing.T) {
	ctx := WithValue(context.Background(), "traceId", "t1")
	ctx = WithValue(ctx, "spanId", "s1")

	testCases := []struct {
		name       string
		ctx        context.Context
		pattern    string
		wantOutput string
	}{
		{
			name:       "single values with %x{key}",
			ctx:        ctx,
			pattern:    "[%x{traceId},%x{spanId}] %s",
			wantOutput: "[t1,s1] hello",
		},
		{
			name:       "missing key with %x{key}",
			ctx:        ctx,
			pattern:    "[%x{missing}] %s",
			wantOutput: "[] hello",
		},
		{
			name:       "single entries with %X{key}",
			ctx:        ctx,
			pattern:    "[%X{traceId},%X{spanId}] %s",
			wantOutput: "[traceId=t1,spanId=s1] hello",
		},
		{
			name:       "all values with %x",
			ctx:        ctx,
			pattern:    "[%x] %s",
			wantOutput: "[t1, s1] hello",
		},
		{
			name:       "all entries with %X",
			ctx:        ctx,
			pattern:    "[%X] %s",
			wantOutput: "[traceId=t1, spanId=s1] hello",
		},
		{
			name:       "empty context with %x and %X",
			ctx:        context.Background(),
			pattern:    "[%x][%X] %s",
			wantOutput: "[][] hello",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			formatter := NewPatternFormatter(PatternOptions{Pattern: tc.pattern})

			output, err := formatter.Format(tc.ctx, testRecord())
			require.NoError(t, err)
			assert.Equal(t, tc.wantOutput, string(output))
		})
	}
}
