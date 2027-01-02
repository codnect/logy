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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type AnyHandler struct {
	mock.Mock
}

func (m *AnyHandler) IsLoggable(record Record) bool {
	return m.Called(record).Bool(0)
}

func (m *AnyHandler) Handle(ctx context.Context, record Record) error {
	return m.Called(ctx, record).Error(0)
}

type AnyClosableHandler struct {
	AnyHandler
}

func (m *AnyClosableHandler) Close() error {
	return m.Called().Error(0)
}

func unregisterTestHandler(t *testing.T, name string) {
	t.Helper()

	trimmed := strings.TrimSpace(name)
	t.Cleanup(func() {
		handlerMu.Lock()
		delete(handlers, trimmed)
		handlerMu.Unlock()
	})
}

func TestRegister(t *testing.T) {
	testCases := []struct {
		name        string
		setup       func(t *testing.T)
		handlerName string
		handler     Handler
		wantName    string
		wantPanic   error
	}{
		{
			name:        "empty name",
			handlerName: "",
			handler:     &AnyHandler{},
			wantPanic:   errors.New("logy: empty handler name"),
		},
		{
			name:        "whitespace only name",
			handlerName: " \t\n ",
			handler:     &AnyHandler{},
			wantPanic:   errors.New("logy: empty handler name"),
		},
		{
			name:        "reserved console name",
			handlerName: ConsoleHandlerName,
			handler:     &AnyHandler{},
			wantPanic:   errors.New(`logy: handler name "console" is reserved`),
		},
		{
			name:        "reserved file name",
			handlerName: FileHandlerName,
			handler:     &AnyHandler{},
			wantPanic:   errors.New(`logy: handler name "file" is reserved`),
		},
		{
			name:        "reserved name with whitespace",
			handlerName: "  console  ",
			handler:     &AnyHandler{},
			wantPanic:   errors.New(`logy: handler name "console" is reserved`),
		},
		{
			name:        "nil handler",
			handlerName: "any-handler",
			handler:     nil,
			wantPanic:   errors.New("logy: nil handler"),
		},
		{
			name:        "typed nil handler",
			handlerName: "any-handler",
			handler:     (*AnyHandler)(nil),
			wantPanic:   errors.New("logy: nil handler"),
		},
		{
			name:        "custom handler",
			handlerName: "any-handler",
			handler:     &AnyHandler{},
			wantName:    "any-handler",
		},
		{
			name:        "trims handler name",
			handlerName: "  any-handler  ",
			handler:     &AnyHandler{},
			wantName:    "any-handler",
		},
		{
			name: "duplicate handler",
			setup: func(t *testing.T) {
				unregisterTestHandler(t, "any-handler")
				Register("any-handler", &AnyHandler{})
			},
			handlerName: "any-handler",
			handler:     &AnyHandler{},
			wantPanic:   errors.New(`logy: handler "any-handler" already registered`),
		},
		{
			name: "duplicate handler with whitespace",
			setup: func(t *testing.T) {
				unregisterTestHandler(t, "any-handler")
				Register("any-handler", &AnyHandler{})
			},
			handlerName: "  any-handler  ",
			handler:     &AnyHandler{},
			wantPanic:   errors.New(`logy: handler "any-handler" already registered`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			if tc.setup != nil {
				tc.setup(t)
			}
			if tc.wantName != "" {
				unregisterTestHandler(t, tc.wantName)
			}

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					Register(tc.handlerName, tc.handler)
				})
				return
			}

			// when
			Register(tc.handlerName, tc.handler)

			// then
			got, ok := lookupHandler(tc.wantName)
			assert.True(t, ok)
			assert.Same(t, tc.handler, got)
		})
	}
}

func TestLookupHandler(t *testing.T) {
	testCases := []struct {
		name        string
		handlerName string
		wantFound   bool
		wantHandler Handler
	}{
		{
			name:        "console handler",
			handlerName: ConsoleHandlerName,
			wantFound:   true,
			wantHandler: consoleHandler,
		},
		{
			name:        "file handler",
			handlerName: FileHandlerName,
			wantFound:   true,
			wantHandler: fileHandler,
		},
		{
			name:        "unknown handler",
			handlerName: "missing",
			wantFound:   false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			got, ok := lookupHandler(tc.handlerName)

			// then
			assert.Equal(t, tc.wantFound, ok)
			if tc.wantHandler == nil {
				assert.Nil(t, got)
			} else {
				assert.Same(t, tc.wantHandler, got)
			}
		})
	}
}

func TestClose(t *testing.T) {
	testCases := []struct {
		name         string
		preCondition func(h *AnyClosableHandler)
		wantErr      error
	}{
		{
			name: "closes registered io.Closer handler",
			preCondition: func(h *AnyClosableHandler) {
				h.On("Close").Return(nil).Once()
			},
		},
		{
			name: "returns close error",
			preCondition: func(h *AnyClosableHandler) {
				h.On("Close").Return(errors.New("close failed")).Once()
			},
			wantErr: errors.New("close failed"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			require.NoError(t, fileHandler.Configure(*DefaultFileOptions()))
			t.Cleanup(func() {
				require.NoError(t, fileHandler.Configure(*DefaultFileOptions()))
			})
			h := &AnyClosableHandler{}
			if tc.preCondition != nil {
				tc.preCondition(h)
			}
			unregisterTestHandler(t, "closable-handler")
			Register("closable-handler", h)

			// when
			err := Close()

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
			} else {
				assert.NoError(t, err)
			}
			h.AssertExpectations(t)
		})
	}
}
