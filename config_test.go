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
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestDefaultConfig_AppliedOnInit(t *testing.T) {
	// when
	active := rootLogger.activeHandlers()

	// then
	handlerMu.RLock()
	console := handlers[ConsoleHandlerName].handler
	file := handlers[FileHandlerName].handler
	handlerMu.RUnlock()

	assert.True(t, active.contains(console))
	assert.True(t, active.contains(file))
	assert.True(t, console.IsLoggable(Record{Level: LevelTrace}))
	assert.False(t, file.IsLoggable(Record{Level: LevelInfo}))
	assert.Equal(t, LevelInfo, rootLogger.Level())
	assert.False(t, Named("logy-test/defaults").Enabled(LevelDebug))
}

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

func TestLoadConfig_NilAndEmptyHandlers(t *testing.T) {
	testCases := []struct {
		name         string
		handlers     map[string]any
		wantHandlers []string
	}{
		{
			name:         "nil keeps the current handlers",
			handlers:     nil,
			wantHandlers: []string{ConsoleHandlerName, FileHandlerName},
		},
		{
			name:         "empty removes all handlers",
			handlers:     map[string]any{},
			wantHandlers: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			resetConfig(t)
			require.NoError(t, LoadConfig(DefaultConfig()))
			existing := Named("config-removal/existing")

			// when
			err := LoadConfig(&Config{Level: LevelWarn, Handlers: tc.handlers})

			// then
			require.NoError(t, err)
			assert.Equal(t, LevelWarn, rootLogger.Level())

			configMu.RLock()
			assert.Equal(t, tc.wantHandlers, sortedKeys(config.Handlers))
			configMu.RUnlock()

			assert.Len(t, rootLogger.activeHandlers(), len(tc.wantHandlers))
			assert.Len(t, existing.activeHandlers(), len(tc.wantHandlers))
			assert.Len(t, Named("config-removal/new").activeHandlers(), len(tc.wantHandlers))
		})
	}
}

func TestLoadConfig_Package(t *testing.T) {
	testCases := []struct {
		name         string
		loggerName   string
		packages     map[string]*PackageConfig
		wantLevel    Level
		wantMessages []string
	}{
		{
			name:         "no package config inherits root",
			loggerName:   "logy-test/none/child",
			wantLevel:    LevelWarn,
			wantMessages: []string{"warn"},
		},
		{
			name:       "package level is applied",
			loggerName: "logy-test/level",
			packages: map[string]*PackageConfig{
				"logy-test/level": {Level: LevelDebug},
			},
			wantLevel:    LevelDebug,
			wantMessages: []string{"warn", "debug"},
		},
		{
			name:       "package level is inherited by children",
			loggerName: "logy-test/parent/child",
			packages: map[string]*PackageConfig{
				"logy-test/parent": {Level: LevelError},
			},
			wantLevel:    LevelError,
			wantMessages: []string{},
		},
		{
			name:       "package handlers without parent handlers",
			loggerName: "logy-test/own",
			packages: map[string]*PackageConfig{
				"logy-test/own": {Level: LevelDebug, Handlers: []string{ConsoleHandlerName}},
			},
			wantLevel:    LevelDebug,
			wantMessages: []string{},
		},
		{
			name:       "package handlers with parent handlers",
			loggerName: "logy-test/both",
			packages: map[string]*PackageConfig{
				"logy-test/both": {
					Level:             LevelDebug,
					Handlers:          []string{ConsoleHandlerName},
					UseParentHandlers: true,
				},
			},
			wantLevel:    LevelDebug,
			wantMessages: []string{"warn", "debug"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &AnyHandler{}
			registerTestHandler(t, "test-handler", handler)

			// the logger exists before the config is loaded
			logger := Named(tc.loggerName)

			err := LoadConfig(&Config{
				Level: LevelWarn,
				Handlers: map[string]any{
					"test-handler":     AnyHandlerOptions{Enabled: true},
					ConsoleHandlerName: ConsoleOptions{Enabled: false},
				},
				Package: tc.packages,
			})
			assert.NoError(t, err)

			// when
			logger.Warn("warn")
			logger.Debug("debug")

			// then
			assert.Equal(t, tc.wantLevel, logger.Level())
			assert.Equal(t, tc.wantMessages, handler.messages())
		})
	}
}

func TestLoadConfig_Decoded(t *testing.T) {
	testCases := []struct {
		name        string
		decode      func(data string, cfg *Config) error
		data        string
		wantErr     bool
		wantLevel   Level
		wantConsole ConsoleOptions
	}{
		{
			name: "JSON",
			decode: func(data string, cfg *Config) error {
				return json.Unmarshal([]byte(data), cfg)
			},
			data: `{
				"level": "WARN",
				"handlers": {
					"console": {"target": "stderr", "level": "DEBUG"}
				}
			}`,
			wantLevel: LevelWarn,
			wantConsole: func() ConsoleOptions {
				opts := DefaultConsoleOptions()
				opts.Target = TargetStderr
				opts.Level = LevelDebug
				return opts
			}(),
		},
		{
			name: "YAML",
			decode: func(data string, cfg *Config) error {
				return yaml.Unmarshal([]byte(data), cfg)
			},
			data: `
level: ERROR
handlers:
  console:
    enabled: false
    json:
      enabled: true
      excluded-keys: [timestamp]
`,
			wantLevel: LevelError,
			wantConsole: func() ConsoleOptions {
				opts := DefaultConsoleOptions()
				opts.Enabled = false
				opts.JSON.Enabled = true
				opts.JSON.ExcludedKeys = []string{TimestampKey}
				return opts
			}(),
		},
		{
			name: "unknown handler field",
			decode: func(data string, cfg *Config) error {
				return yaml.Unmarshal([]byte(data), cfg)
			},
			data: `
handlers:
  console:
    targt: stderr
`,
			wantErr:     true,
			wantLevel:   LevelInfo,
			wantConsole: DefaultConsoleOptions(),
		},
		{
			name: "invalid handler option",
			decode: func(data string, cfg *Config) error {
				return json.Unmarshal([]byte(data), cfg)
			},
			data:        `{"handlers": {"console": {"target": "printer"}}}`,
			wantErr:     true,
			wantLevel:   LevelInfo,
			wantConsole: DefaultConsoleOptions(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			resetConfig(t)

			var cfg Config
			assert.NoError(t, tc.decode(tc.data, &cfg))

			// when
			err := LoadConfig(&cfg)

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			configMu.RLock()
			defer configMu.RUnlock()

			assert.Equal(t, tc.wantLevel, config.Level)
			assert.Equal(t, tc.wantConsole, config.Handlers[ConsoleHandlerName])
		})
	}
}

func TestLoadConfig_DecodedDoesNotChangeCurrentOptions(t *testing.T) {
	// given
	resetConfig(t)

	current := DefaultConsoleOptions()
	current.JSON.KeyOverrides = map[string]string{LevelKey: "severity"}
	current.JSON.ExcludedKeys = []string{TimestampKey}
	assert.NoError(t, LoadConfig(&Config{Handlers: map[string]any{ConsoleHandlerName: current}}))

	// when
	err := LoadConfig(&Config{
		Handlers: map[string]any{
			ConsoleHandlerName: map[string]any{
				"json": map[string]any{
					"key-overrides": map[string]any{MessageKey: "msg"},
					"excluded-keys": []any{CallerKey},
				},
			},
		},
	})

	// then
	assert.NoError(t, err)
	assert.Equal(t, map[string]string{LevelKey: "severity"}, current.JSON.KeyOverrides)
	assert.Equal(t, []string{TimestampKey}, current.JSON.ExcludedKeys)

	configMu.RLock()
	defer configMu.RUnlock()

	decoded := config.Handlers[ConsoleHandlerName].(ConsoleOptions)
	assert.Equal(t, map[string]string{LevelKey: "severity", MessageKey: "msg"}, decoded.JSON.KeyOverrides)
	assert.Equal(t, []string{CallerKey}, decoded.JSON.ExcludedKeys)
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

func TestLoadConfig_NestedAdditionalFieldsDoesNotMutateBase(t *testing.T) {
	resetConfig(t)

	current := DefaultConsoleOptions()
	current.JSON.Enabled = true
	current.JSON.AdditionalFields = map[string]any{
		"nested": map[string]any{"a": 1},
		"tags":   []any{"v1"},
	}
	require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{ConsoleHandlerName: current}}))

	err := LoadConfig(&Config{
		Handlers: map[string]any{
			ConsoleHandlerName: map[string]any{
				"json": map[string]any{
					"additional-fields": map[string]any{
						"nested": map[string]any{"b": 2},
					},
				},
			},
		},
	})
	require.NoError(t, err)

	// The original caller map must remain untouched.
	assert.Equal(t, map[string]any{"a": 1}, current.JSON.AdditionalFields["nested"])
	assert.Equal(t, []any{"v1"}, current.JSON.AdditionalFields["tags"])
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
