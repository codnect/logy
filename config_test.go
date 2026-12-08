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
	"bytes"
	"context"

	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	enabled := AnyHandlerOptions{Enabled: true}

	testCases := []struct {
		name          string
		config        *Config
		configureErr  error
		wantErr       bool
		wantCalls     int
		wantRootLevel Level
	}{
		{
			name:          "nil config",
			config:        nil,
			wantErr:       true,
			wantRootLevel: LevelInfo,
		},
		{
			name:          "invalid level",
			config:        &Config{Level: LevelTrace + 1},
			wantErr:       true,
			wantRootLevel: LevelInfo,
		},
		{
			name:          "zero level inherits current level",
			config:        &Config{},
			wantRootLevel: LevelInfo,
		},
		{
			name:          "level is applied",
			config:        &Config{Level: LevelWarn},
			wantRootLevel: LevelWarn,
		},
		{
			name: "unknown handler",
			config: &Config{
				Level:    LevelWarn,
				Handlers: map[string]any{"missing": enabled},
			},
			wantErr:       true,
			wantRootLevel: LevelInfo,
		},
		{
			name: "invalid option type configures nothing",
			config: &Config{
				Level: LevelWarn,
				Handlers: map[string]any{
					"test-handler":     enabled,
					ConsoleHandlerName: enabled,
				},
			},
			wantErr:       true,
			wantRootLevel: LevelInfo,
		},
		{
			name: "invalid package level",
			config: &Config{
				Package: map[string]*PackageConfig{"a": {Level: LevelTrace + 1}},
			},
			wantErr:       true,
			wantRootLevel: LevelInfo,
		},
		{
			name: "unknown package handler",
			config: &Config{
				Package: map[string]*PackageConfig{"a": {Handlers: []string{"missing"}}},
			},
			wantErr:       true,
			wantRootLevel: LevelInfo,
		},
		{
			name: "handler configure error keeps current config",
			config: &Config{
				Level:    LevelWarn,
				Handlers: map[string]any{"test-handler": enabled},
			},
			configureErr:  errors.New("configure failed"),
			wantErr:       true,
			wantCalls:     1,
			wantRootLevel: LevelInfo,
		},
		{
			name: "handler is configured",
			config: &Config{
				Handlers: map[string]any{"test-handler": enabled},
			},
			wantCalls:     1,
			wantRootLevel: LevelInfo,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &AnyHandler{configureErr: tc.configureErr}
			registerTestHandler(t, "test-handler", handler)

			// when
			err := LoadConfig(tc.config)

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.wantCalls, handler.configureCalls)
			assert.Equal(t, tc.wantRootLevel, rootLogger.Level())
		})
	}
}

type rollbackOptions struct{ Value int }
type rollbackHandler struct {
	value int
	fail  bool
}

func (h *rollbackHandler) Configure(o rollbackOptions) error {
	if h.fail && o.Value == 2 {
		return errors.New("rejected")
	}
	h.value = o.Value
	return nil
}
func (*rollbackHandler) IsLoggable(Record) bool               { return true }
func (*rollbackHandler) Handle(context.Context, Record) error { return nil }

func TestConfigHandlerRemovalAndCallerBool(t *testing.T) {
	resetConfig(t)
	require.NoError(t, LoadConfig(&Config{IncludeCaller: true}))
	require.True(t, Named("fixes/inherit").includesCaller.Load())
	require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{}}))
	require.Empty(t, rootLogger.activeHandlers())
	require.False(t, Named("fixes/inherit").includesCaller.Load())
	require.NoError(t, LoadConfig(&Config{IncludeCaller: false}))
	require.False(t, Named("fixes/inherit").includesCaller.Load())
}

func TestConfigRollsBackAndDuplicateRegisterKeepsOriginal(t *testing.T) {
	resetConfig(t)
	first, second := &rollbackHandler{}, &rollbackHandler{fail: true}
	Register[rollbackOptions]("fix-a", first)
	Register[rollbackOptions]("fix-b", second)
	// A registered handler is not used until the configuration lists it.
	require.False(t, Named("fixes/immediate").activeHandlers().contains(first))
	t.Cleanup(func() { handlerMu.Lock(); delete(handlers, "fix-a"); delete(handlers, "fix-b"); handlerMu.Unlock() })
	require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{"fix-a": rollbackOptions{1}, "fix-b": rollbackOptions{1}}}))
	logger := Named("fixes/rollback")
	require.Error(t, LoadConfig(&Config{Handlers: map[string]any{"fix-a": rollbackOptions{2}, "fix-b": rollbackOptions{2}}}))
	require.Equal(t, 1, first.value)
	require.Equal(t, 1, second.value)
	replacement := &rollbackHandler{}
	require.PanicsWithValue(t, `logy: handler "fix-a" is already registered`, func() { Register[rollbackOptions]("fix-a", replacement) })
	require.Equal(t, 0, replacement.value)
	require.True(t, logger.activeHandlers().contains(first))
	require.False(t, logger.activeHandlers().contains(replacement))
}

type nestedOptionNode struct {
	Value int               `json:"value"`
	Next  *nestedOptionNode `json:"next,omitempty"`
}
type nestedHandlerOptions struct {
	Level   *Level                       `json:"level"`
	Nested  *nestedOptionNode            `json:"nested"`
	Items   []*nestedOptionNode          `json:"items"`
	Values  map[string]*nestedOptionNode `json:"values"`
	Dynamic any                          `json:"dynamic"`
}

func TestLoadConfigFailureDoesNotMutateNestedOptions(t *testing.T) {
	resetConfig(t)
	handler := &optionCaptureHandler[nestedHandlerOptions]{}
	Register[nestedHandlerOptions]("nested-options", handler)
	t.Cleanup(func() { handlerMu.Lock(); delete(handlers, "nested-options"); handlerMu.Unlock() })
	original := nestedHandlerOptions{
		Nested:  &nestedOptionNode{Value: 1},
		Items:   []*nestedOptionNode{{Value: 1}},
		Values:  map[string]*nestedOptionNode{"key": {Value: 1}},
		Dynamic: &nestedOptionNode{Value: 1},
	}
	require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{"nested-options": original}}))
	cfg := &Config{Handlers: map[string]any{"nested-options": map[string]any{
		"nested":  map[string]any{"value": 2},
		"items":   []any{map[string]any{"value": 2}},
		"values":  map[string]any{"key": map[string]any{"value": 2}},
		"dynamic": map[string]any{"value": 2},
		"unknown": true,
	}}}
	require.Error(t, LoadConfig(cfg))
	require.Equal(t, original, handler.options)
	require.Equal(t, original, config.Handlers["nested-options"])
	// A successful partial update must retain all unspecified fields as well.
	delete(cfg.Handlers["nested-options"].(map[string]any), "unknown")
	require.NoError(t, LoadConfig(cfg))
	require.Equal(t, 2, handler.options.Nested.Value)
	require.Equal(t, 1, original.Nested.Value)
	require.Equal(t, 1, original.Items[0].Value)
	require.Equal(t, 1, original.Values["key"].Value)
	require.Equal(t, 1, original.Dynamic.(*nestedOptionNode).Value)
}

func TestDecodeOptions_DoesNotChangeBase(t *testing.T) {
	testCases := []struct {
		name  string
		input map[string]any
		check func(t *testing.T, base, decoded nestedHandlerOptions)
	}{
		{
			name:  "pointer that the input reaches is copied",
			input: map[string]any{"nested": map[string]any{"value": 2}},
			check: func(t *testing.T, base, decoded nestedHandlerOptions) {
				assert.Equal(t, 1, base.Nested.Value)
				assert.Equal(t, 2, decoded.Nested.Value)
				assert.NotSame(t, base.Nested, decoded.Nested)
			},
		},
		{
			name:  "pointer that the input does not reach is shared",
			input: map[string]any{"items": []any{map[string]any{"value": 2}}},
			check: func(t *testing.T, base, decoded nestedHandlerOptions) {
				assert.Same(t, base.Nested, decoded.Nested)
				assert.Equal(t, 1, base.Items[0].Value)
				assert.Equal(t, 2, decoded.Items[0].Value)
			},
		},
		{
			name:  "pointer inside an interface is copied",
			input: map[string]any{"dynamic": map[string]any{"value": 2}},
			check: func(t *testing.T, base, decoded nestedHandlerOptions) {
				assert.Equal(t, 1, base.Dynamic.(*nestedOptionNode).Value)
				assert.Equal(t, 2, decoded.Dynamic.(*nestedOptionNode).Value)
			},
		},
		{
			name:  "pointer with a custom decoder is copied",
			input: map[string]any{"level": "ERROR"},
			check: func(t *testing.T, base, decoded nestedHandlerOptions) {
				assert.Equal(t, LevelWarn, *base.Level)
				assert.Equal(t, LevelError, *decoded.Level)
				assert.NotSame(t, base.Level, decoded.Level)
			},
		},
		{
			name:  "map values are not changed",
			input: map[string]any{"values": map[string]any{"key": map[string]any{"value": 2}}},
			check: func(t *testing.T, base, decoded nestedHandlerOptions) {
				assert.Equal(t, 1, base.Values["key"].Value)
				assert.Equal(t, 2, decoded.Values["key"].Value)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			level := LevelWarn
			base := nestedHandlerOptions{
				Level:   &level,
				Nested:  &nestedOptionNode{Value: 1},
				Items:   []*nestedOptionNode{{Value: 1}},
				Values:  map[string]*nestedOptionNode{"key": {Value: 1}},
				Dynamic: &nestedOptionNode{Value: 1},
			}

			// when
			decoded, err := decodeOptions[nestedHandlerOptions]("nested", tc.input, base)

			// then
			require.NoError(t, err)
			tc.check(t, base, decoded)
		})
	}
}

type writerOptions struct {
	Enabled bool          `json:"enabled"`
	Prefix  string        `json:"prefix"`
	Output  *bytes.Buffer `json:"-"`
}

type writerHandler struct {
	options writerOptions
}

func (h *writerHandler) Configure(opts writerOptions) error {
	h.options = opts
	return nil
}

func (h *writerHandler) IsLoggable(Record) bool {
	return h.options.Enabled
}

func (h *writerHandler) Handle(_ context.Context, record Record) error {
	h.options.Output.WriteString(h.options.Prefix + record.Message)
	return nil
}

func TestLoadConfig_KeepsWriterIdentity(t *testing.T) {
	testCases := []struct {
		name       string
		update     any
		wantOutput string
	}{
		{
			name:       "typed options",
			update:     nil,
			wantOutput: "a:hello",
		},
		{
			name:       "decoded options merged onto the current ones",
			update:     map[string]any{"prefix": "b:"},
			wantOutput: "b:hello",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			resetConfig(t)

			handler := &writerHandler{}
			Register[writerOptions]("writer", handler)
			t.Cleanup(func() { handlerMu.Lock(); delete(handlers, "writer"); handlerMu.Unlock() })

			output := &bytes.Buffer{}
			opts := writerOptions{Enabled: true, Prefix: "a:", Output: output}
			require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{"writer": opts}}))

			if tc.update != nil {
				require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{"writer": tc.update}}))
			}

			// when
			Named("writer-test/identity").Info("hello")

			// then
			assert.Same(t, output, handler.options.Output)
			assert.Equal(t, tc.wantOutput, output.String())
		})
	}
}

type loggingConfigureHandler struct {
	configured bool
}

func (h *loggingConfigureHandler) Configure(int) error {
	// A handler may create and use loggers while it is configured.
	Named("configure-test/inner").Info("configuring")
	h.configured = true
	return nil
}

func (*loggingConfigureHandler) IsLoggable(Record) bool               { return true }
func (*loggingConfigureHandler) Handle(context.Context, Record) error { return nil }

func TestLoadConfig_ConfigureMayCreateLoggers(t *testing.T) {
	// given
	resetConfig(t)

	handler := &loggingConfigureHandler{}
	Register[int]("logging-configure", handler)
	t.Cleanup(func() { handlerMu.Lock(); delete(handlers, "logging-configure"); handlerMu.Unlock() })

	done := make(chan error, 1)

	// when
	go func() {
		done <- LoadConfig(&Config{Handlers: map[string]any{"logging-configure": 1}})
	}()

	// then
	select {
	case err := <-done:
		require.NoError(t, err)
		assert.True(t, handler.configured)
	case <-time.After(5 * time.Second):
		t.Fatal("LoadConfig deadlocked while the handler created a logger")
	}
}

func TestLoadConfig_RollbackSkipsHandlersNeverConfigured(t *testing.T) {
	// given
	resetConfig(t)

	first := &rollbackHandler{value: 7}
	second := &rollbackHandler{fail: true}
	Register[rollbackOptions]("never-configured-a", first)
	Register[rollbackOptions]("never-configured-b", second)
	t.Cleanup(func() {
		handlerMu.Lock()
		delete(handlers, "never-configured-a")
		delete(handlers, "never-configured-b")
		handlerMu.Unlock()
	})

	// when
	err := LoadConfig(&Config{Handlers: map[string]any{
		"never-configured-a": rollbackOptions{Value: 2},
		"never-configured-b": rollbackOptions{Value: 2},
	}})

	// then
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "rollback")
	// The first handler was not reset to zero options.
	assert.Equal(t, 2, first.value)
}

func TestLoadConfig_HandlerNameNormalizationAndPackageValidation(t *testing.T) {
	t.Run("trims handler names in Config.Handlers", func(t *testing.T) {
		handler := &AnyHandler{}
		registerTestHandler(t, "trimmed-handler", handler)

		err := LoadConfig(&Config{
			Handlers: map[string]any{
				"  trimmed-handler  ": AnyHandlerOptions{Enabled: true},
			},
		})
		require.NoError(t, err)

		configMu.RLock()
		_, hasTrimmed := config.Handlers["trimmed-handler"]
		configMu.RUnlock()
		assert.True(t, hasTrimmed)
	})

	t.Run("rejects duplicate handler names after trimming", func(t *testing.T) {
		handler := &AnyHandler{}
		registerTestHandler(t, "dup-handler", handler)

		err := LoadConfig(&Config{
			Handlers: map[string]any{
				"dup-handler":   AnyHandlerOptions{Enabled: true},
				" dup-handler ": AnyHandlerOptions{Enabled: false},
			},
		})
		assert.Error(t, err)
	})

	for _, pkgName := range []string{"", RootLoggerName, " root ", "/a", "a/", "a//b", "a/ /b"} {
		t.Run("rejects invalid package name "+pkgName, func(t *testing.T) {
			resetConfig(t)
			err := LoadConfig(&Config{
				Package: map[string]*PackageConfig{
					pkgName: {Level: LevelDebug},
				},
			})
			assert.Error(t, err)
		})
	}
}

func TestDecodeOptions_MapInsidePointerDoesNotMutateBase(t *testing.T) {
	type inner struct {
		Labels map[string]string `json:"labels"`
	}
	type outer struct {
		Inner *inner `json:"inner"`
	}

	base := outer{
		Inner: &inner{
			Labels: map[string]string{"a": "1"},
		},
	}

	decoded, err := decodeOptions[outer]("ptr-map", map[string]any{
		"inner": map[string]any{
			"labels": map[string]any{"b": "2"},
		},
	}, base)
	require.NoError(t, err)

	assert.Equal(t, map[string]string{"a": "1"}, base.Inner.Labels)
	assert.Equal(t, map[string]string{"a": "1", "b": "2"}, decoded.Inner.Labels)
}
