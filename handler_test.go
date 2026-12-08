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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type AnyHandlerOptions struct {
	Enabled bool
	Level   Level
}

type AnyHandler struct {
	options        AnyHandlerOptions
	configureErr   error
	configureCalls int
	handleErr      error
	records        []Record
	contexts       []context.Context
}

func (h *AnyHandler) IsLoggable(record Record) bool {
	return h.options.Enabled
}

func (h *AnyHandler) Handle(ctx context.Context, record Record) error {
	h.records = append(h.records, record)
	h.contexts = append(h.contexts, ctx)
	return h.handleErr
}

// messages returns the messages of the handled records.
func (h *AnyHandler) messages() []string {
	messages := make([]string, 0, len(h.records))
	for _, record := range h.records {
		messages = append(messages, record.Message)
	}

	return messages
}

// registerTestHandler registers handler under name and removes it, along
// with any configuration that refers to it, when the test ends.
func registerTestHandler(t *testing.T, name string, handler *AnyHandler) {
	t.Helper()

	Register[AnyHandlerOptions](name, handler)
	resetConfig(t)

	t.Cleanup(func() {
		handlerMu.Lock()
		delete(handlers, name)
		handlerMu.Unlock()
	})
}

// resetConfig restores the default configuration when the test ends.
func resetConfig(t *testing.T) {
	t.Helper()

	t.Cleanup(func() {
		configMu.Lock()
		config = DefaultConfig()
		configMu.Unlock()

		if err := LoadConfig(DefaultConfig()); err != nil {
			t.Fatalf("reset config: %v", err)
		}
	})
}

func (h *AnyHandler) Configure(opts AnyHandlerOptions) error {
	h.configureCalls++

	if h.configureErr != nil {
		return h.configureErr
	}

	h.options = opts
	return nil
}

func TestRegister(t *testing.T) {
	testCases := []struct {
		name        string
		handlerName string
		existing    *AnyHandler
		handler     *AnyHandler
		wantPanic   bool
	}{
		{
			name:        "reserved console",
			handlerName: ConsoleHandlerName,
			handler:     &AnyHandler{},
			wantPanic:   true,
		},
		{
			name:        "reserved file",
			handlerName: FileHandlerName,
			handler:     &AnyHandler{},
			wantPanic:   true,
		},
		{
			name:        "custom handler",
			handlerName: "test-handler",
			handler:     &AnyHandler{},
		},
		{
			name:        "reject existing handler",
			wantPanic:   true,
			handlerName: "test-handler",
			existing:    &AnyHandler{},
			handler:     &AnyHandler{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			if tc.existing != nil {
				registerTestHandler(t, tc.handlerName, tc.existing)
			}

			handlerMu.RLock()
			previous, hadPrevious := handlers[tc.handlerName]
			handlerMu.RUnlock()

			// when
			register := func() {
				registerTestHandler(t, tc.handlerName, tc.handler)
			}

			// then
			if tc.wantPanic {
				assert.Panics(t, register)

				handlerMu.RLock()
				current, exists := handlers[tc.handlerName]
				handlerMu.RUnlock()

				assert.Equal(t, hadPrevious, exists)
				assert.Same(t, previous.handler, current.handler)
				return
			}

			assert.NotPanics(t, register)

			handlerMu.RLock()
			current, exists := handlers[tc.handlerName]
			handlerMu.RUnlock()

			assert.True(t, exists)
			assert.Same(t, tc.handler, current.handler)
		})
	}
}

func TestRegister_ConfigTypes(t *testing.T) {
	testCases := []struct {
		name        string
		current     *AnyHandlerOptions
		options     any
		wantErr     bool
		wantCalls   int
		wantOptions AnyHandlerOptions
	}{
		{
			name:        "value options",
			options:     AnyHandlerOptions{Enabled: true},
			wantCalls:   1,
			wantOptions: AnyHandlerOptions{Enabled: true},
		},
		{
			name:        "pointer options",
			options:     &AnyHandlerOptions{Enabled: true},
			wantCalls:   1,
			wantOptions: AnyHandlerOptions{Enabled: true},
		},
		{
			name:    "nil pointer options",
			options: (*AnyHandlerOptions)(nil),
			wantErr: true,
		},
		{
			name:        "decoded map",
			options:     map[string]any{"enabled": true, "level": "debug"},
			wantCalls:   1,
			wantOptions: AnyHandlerOptions{Enabled: true, Level: LevelDebug},
		},
		{
			name:        "decoded map is merged onto current options",
			current:     &AnyHandlerOptions{Enabled: true, Level: LevelWarn},
			options:     map[string]any{"level": "ERROR"},
			wantCalls:   2,
			wantOptions: AnyHandlerOptions{Enabled: true, Level: LevelError},
		},
		{
			name:        "value options replace current options",
			current:     &AnyHandlerOptions{Enabled: true, Level: LevelWarn},
			options:     AnyHandlerOptions{Level: LevelError},
			wantCalls:   2,
			wantOptions: AnyHandlerOptions{Level: LevelError},
		},
		{
			name:    "unknown field",
			options: map[string]any{"enabled": true, "levle": "debug"},
			wantErr: true,
		},
		{
			name:    "invalid field value",
			options: map[string]any{"level": "verbose"},
			wantErr: true,
		},
		{
			name:    "wrong options type",
			options: "enabled",
			wantErr: true,
		},
		{
			name:    "value that cannot be encoded",
			options: map[string]any{"enabled": func() {}},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &AnyHandler{}
			registerTestHandler(t, "test-handler", handler)

			if tc.current != nil {
				err := LoadConfig(&Config{
					Handlers: map[string]any{"test-handler": *tc.current},
				})
				assert.NoError(t, err)
			}

			previous := handler.options

			// when
			err := LoadConfig(&Config{
				Handlers: map[string]any{"test-handler": tc.options},
			})

			// then
			if tc.wantErr {
				assert.Error(t, err)
				assert.Equal(t, previous, handler.options)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.wantOptions, handler.options)

				configMu.RLock()
				assert.Equal(t, tc.wantOptions, config.Handlers["test-handler"])
				configMu.RUnlock()
			}

			assert.Equal(t, tc.wantCalls, handler.configureCalls)
		})
	}
}

// optionCaptureHandler exposes applied options for configuration regression tests.
type optionCaptureHandler[C any] struct{ options C }

func (h *optionCaptureHandler[C]) Configure(opts C) error             { h.options = opts; return nil }
func (*optionCaptureHandler[C]) IsLoggable(Record) bool               { return true }
func (*optionCaptureHandler[C]) Handle(context.Context, Record) error { return nil }

func TestRegisterNormalizesHandlerNames(t *testing.T) {
	resetConfig(t)
	handler := &AnyHandler{options: AnyHandlerOptions{Enabled: true}}
	Register[AnyHandlerOptions]("  normalized-handler  ", handler)
	t.Cleanup(func() { handlerMu.Lock(); delete(handlers, "normalized-handler"); handlerMu.Unlock() })
	assert.NoError(t, LoadConfig(&Config{Handlers: map[string]any{
		"normalized-handler": AnyHandlerOptions{Enabled: true},
	}}))
	Named("registration/normalized").Info("message")
	assert.Equal(t, []string{"message"}, handler.messages())
	assert.PanicsWithValue(t, "logy: handler name cannot be empty", func() { Register[AnyHandlerOptions](" \t", handler) })
	assert.Panics(t, func() { Register[AnyHandlerOptions](" console ", handler) })
}

type closerHandler struct {
	AnyHandler
	closed   bool
	closeErr error
}

func (h *closerHandler) Close() error {
	h.closed = true
	return h.closeErr
}

func TestClose(t *testing.T) {
	resetConfig(t)

	okCloser := &closerHandler{}
	errCloser := &closerHandler{closeErr: errors.New("close failed")}

	Register[AnyHandlerOptions]("closer-ok", okCloser)
	Register[AnyHandlerOptions]("closer-err", errCloser)
	t.Cleanup(func() {
		handlerMu.Lock()
		delete(handlers, "closer-ok")
		delete(handlers, "closer-err")
		handlerMu.Unlock()
	})

	fileOpts := DefaultFileOptions()
	fileOpts.Enabled = true
	fileOpts.FilePath = t.TempDir()
	require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{FileHandlerName: fileOpts}}))

	err := Close()
	require.ErrorContains(t, err, "close failed")
	assert.True(t, okCloser.closed)
	assert.True(t, errCloser.closed)

	handlerMu.RLock()
	fileHandler := handlers[FileHandlerName].handler.(*FileHandler)
	handlerMu.RUnlock()
	assert.False(t, fileHandler.IsLoggable(Record{Level: LevelError}))
}

func TestLoadConfigRejectsNilInterfaceOptions(t *testing.T) {
	resetConfig(t)
	handler := &optionCaptureHandler[any]{}
	Register[any]("interface-options", handler)
	t.Cleanup(func() { handlerMu.Lock(); delete(handlers, "interface-options"); handlerMu.Unlock() })
	assert.NotPanics(t, func() {
		assert.ErrorContains(t, LoadConfig(&Config{Handlers: map[string]any{"interface-options": nil}}), "nil config")
	})
	// Nil is also handled safely at the erased registration boundary.
	registration := newHandlerRegistration[any]("nil-interface", handler)
	assert.NoError(t, registration.applyConfig(nil))
	assert.NotPanics(t, func() { registration.commit(nil) })
}

func TestDuplicateRegisterAfterConfigRemoval(t *testing.T) {
	handler := &AnyHandler{options: AnyHandlerOptions{Enabled: true}}
	registerTestHandler(t, "duplicate-removed", handler)
	assert.NoError(t, LoadConfig(&Config{Handlers: map[string]any{}}))
	duplicate := &AnyHandler{}
	assert.PanicsWithValue(t, `logy: handler "duplicate-removed" is already registered`, func() { Register[AnyHandlerOptions](" duplicate-removed ", duplicate) })
	assert.Empty(t, config.Handlers)
	assert.Empty(t, rootLogger.activeHandlers())
	assert.Zero(t, duplicate.configureCalls)
	handlerMu.RLock()
	registered := handlers["duplicate-removed"].handler
	handlerMu.RUnlock()
	assert.Same(t, handler, registered)
}
