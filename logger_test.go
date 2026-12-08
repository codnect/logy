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
	"fmt"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLogger_Message(t *testing.T) {
	testCases := []struct {
		name        string
		msg         string
		args        []any
		wantMessage string
		wantErr     error
	}{
		{
			name:        "no placeholders",
			msg:         "hello",
			wantMessage: "hello",
		},
		{
			name:        "single placeholder",
			msg:         "hello {}",
			args:        []any{"world"},
			wantMessage: "hello world",
		},
		{
			name:        "multiple placeholders",
			msg:         "a={} b={}",
			args:        []any{1, 2},
			wantMessage: "a=1 b=2",
		},
		{
			name:        "missing argument",
			msg:         "a={} b={}",
			args:        []any{1},
			wantMessage: "a=1 b={}",
		},
		{
			name:        "other braces are kept",
			msg:         "map {a} and {}",
			args:        []any{1},
			wantMessage: "map {a} and 1",
		},
		{
			name:        "JSON-like message",
			msg:         `payload {"id":{}}`,
			args:        []any{42},
			wantMessage: `payload {"id":42}`,
		},
		{
			name:        "nested braces",
			msg:         "{{}}",
			args:        []any{1},
			wantMessage: "{1}",
		},
		{
			name:        "lone braces",
			msg:         "{ } { }",
			args:        []any{1},
			wantMessage: "{ } { }",
		},
		{
			name:        "braces without arguments",
			msg:         "map {a} {}",
			wantMessage: "map {a} {}",
		},
		{
			name:        "placeholder at the end",
			msg:         "value: {}",
			args:        []any{"x"},
			wantMessage: "value: x",
		},
		{
			name:        "nil pointer error argument",
			msg:         "value: {}",
			args:        []any{(*pointerError)(nil), "extra"},
			wantMessage: "value: <nil>",
		},
		{
			name:        "trailing error",
			msg:         "failed {}",
			args:        []any{"job", errors.New("boom")},
			wantMessage: "failed job",
			wantErr:     errors.New("boom"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &AnyHandler{}
			registerTestHandler(t, "test-handler", handler)

			err := LoadConfig(&Config{
				Handlers: map[string]any{
					"test-handler":     AnyHandlerOptions{Enabled: true},
					ConsoleHandlerName: ConsoleOptions{Enabled: false},
				},
			})
			assert.NoError(t, err)

			// when
			Named("logy-test/message").Info(tc.msg, tc.args...)

			// then
			if assert.Len(t, handler.records, 1) {
				assert.Equal(t, tc.wantMessage, handler.records[0].Message)
				assert.Equal(t, tc.wantErr, handler.records[0].Error)
			}
		})
	}
}

func TestLogger_NilContext(t *testing.T) {
	// given
	handler := &contextHandler{}
	handlerMu.Lock()
	handlers["context-handler"] = handlerRegistration{handler: handler}
	handlerMu.Unlock()

	t.Cleanup(func() {
		handlerMu.Lock()
		delete(handlers, "context-handler")
		handlerMu.Unlock()
	})

	logger := Named("logy-test/context")
	logger.handlers.Store(&handlerList{handler})
	t.Cleanup(func() { logger.handlers.Store(nil) })

	// when
	logger.Info("hello")

	// then
	assert.NotNil(t, handler.ctx)
}

type contextHandler struct {
	ctx context.Context
}

func (h *contextHandler) IsLoggable(record Record) bool {
	return true
}

func (h *contextHandler) Handle(ctx context.Context, record Record) error {
	h.ctx = ctx
	return nil
}

// setupTestLogger loads a configuration that sends every record of the
// given level and above only to a test handler.
func setupTestLogger(t *testing.T, level Level, includeCaller bool) *AnyHandler {
	t.Helper()

	handler := &AnyHandler{}
	registerTestHandler(t, "test-handler", handler)

	err := LoadConfig(&Config{
		Level:         level,
		IncludeCaller: includeCaller,
		Handlers: map[string]any{
			"test-handler":     AnyHandlerOptions{Enabled: true},
			ConsoleHandlerName: ConsoleOptions{Enabled: false},
		},
	})
	assert.NoError(t, err)

	return handler
}

type testType struct{}

func TestPackageOf(t *testing.T) {
	testCases := []struct {
		name        string
		function    string
		wantPackage string
	}{
		{
			name:        "function",
			function:    "codnect.io/logy.New",
			wantPackage: "codnect.io/logy",
		},
		{
			name:        "method",
			function:    "codnect.io/logy/glog.(*Logger).Info",
			wantPackage: "codnect.io/logy/glog",
		},
		{
			name:        "main package",
			function:    "main.main",
			wantPackage: "main",
		},
		{
			name:        "closure",
			function:    "example.com/app.Run.func1",
			wantPackage: "example.com/app",
		},
		{
			name:        "no dot",
			function:    "example.com/app",
			wantPackage: "example.com/app",
		},
		{
			name:        "escaped dot in the last path element",
			function:    "gopkg.in/yaml%2ev3.Marshal",
			wantPackage: "gopkg.in/yaml.v3",
		},
		{
			name:        "empty",
			function:    "",
			wantPackage: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			pkg := packageOf(tc.function)

			// then
			assert.Equal(t, tc.wantPackage, pkg)
		})
	}
}

func TestLoggerConstructors(t *testing.T) {
	testCases := []struct {
		name       string
		create     func() *Logger
		wantName   string
		wantParent string
		wantPanic  bool
	}{
		{
			name:       "New uses the caller package",
			create:     New,
			wantName:   "go.codnect.io/logy",
			wantParent: "go.codnect.io",
		},
		{
			name:       "For uses the type name",
			create:     For[testType],
			wantName:   "go.codnect.io/logy.testType",
			wantParent: "go.codnect.io/logy",
		},
		{
			name:       "For with a pointer type",
			create:     For[*testType],
			wantName:   "go.codnect.io/logy.testType",
			wantParent: "go.codnect.io/logy",
		},
		{
			name:      "For with an unnamed type",
			create:    For[[]string],
			wantPanic: true,
		},
		{
			name:      "For with a builtin type",
			create:    For[int],
			wantPanic: true,
		},
		{
			name: "Named",
			create: func() *Logger {
				return Named("logy-test/a/b")
			},
			wantName:   "logy-test/a/b",
			wantParent: "logy-test/a",
		},
		{
			name: "Named top level",
			create: func() *Logger {
				return Named("logy-test")
			},
			wantName:   "logy-test",
			wantParent: RootLoggerName,
		},
		{
			name: "Named root",
			create: func() *Logger {
				return Named(RootLoggerName)
			},
			wantName: RootLoggerName,
		},
		{
			name: "Named under root avoids shadow root child",
			create: func() *Logger {
				return Named(RootLoggerName + "/child")
			},
			wantName:   RootLoggerName + "/child",
			wantParent: RootLoggerName,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// then
			if tc.wantPanic {
				assert.Panics(t, func() { tc.create() })
				return
			}

			// when
			logger := tc.create()

			// then
			assert.Equal(t, tc.wantName, logger.Name())
			assert.Same(t, logger, tc.create())

			if tc.wantParent == "" {
				assert.Nil(t, logger.parent)
			} else if assert.NotNil(t, logger.parent) {
				assert.Equal(t, tc.wantParent, logger.parent.Name())
			}
		})
	}
}

func TestLogger_SetLevel(t *testing.T) {
	testCases := []struct {
		name      string
		level     Level
		wantErr   bool
		wantLevel Level
	}{
		{name: "valid level", level: LevelDebug, wantLevel: LevelDebug},
		{name: "zero level", level: 0, wantErr: true, wantLevel: LevelWarn},
		{name: "out of range", level: LevelTrace + 1, wantErr: true, wantLevel: LevelWarn},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			logger := newLogger("logy-test/set-level", LevelWarn, nil)

			// when
			err := logger.SetLevel(tc.level)

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.wantLevel, logger.Level())
		})
	}
}

func TestLogger_Level(t *testing.T) {
	testCases := []struct {
		name        string
		parentLevel Level
		childLevel  Level
		wantLevel   Level
	}{
		{name: "own level", parentLevel: LevelWarn, childLevel: LevelDebug, wantLevel: LevelDebug},
		{name: "inherited level", parentLevel: LevelWarn, childLevel: 0, wantLevel: LevelWarn},
		{name: "no level in the hierarchy", parentLevel: 0, childLevel: 0, wantLevel: LevelInfo},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			parent := newLogger("parent", tc.parentLevel, nil)
			child := newLogger("parent/child", tc.childLevel, parent)

			// when
			level := child.Level()

			// then
			assert.Equal(t, tc.wantLevel, level)
		})
	}
}

func TestLogger_Enabled(t *testing.T) {
	testCases := []struct {
		name       string
		level      Level
		wantResult bool
	}{
		{name: "more severe", level: LevelError, wantResult: true},
		{name: "same level", level: LevelInfo, wantResult: true},
		{name: "less severe", level: LevelDebug},
		{name: "invalid level", level: 0},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			logger := newLogger("logy-test/enabled", LevelInfo, nil)

			// when
			result := logger.Enabled(tc.level)

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

type contextKey struct{}

func TestLogger_LevelMethods(t *testing.T) {
	ctx := context.WithValue(context.Background(), contextKey{}, "value")

	testCases := []struct {
		name      string
		log       func(logger *Logger)
		wantLevel Level
		wantCtx   bool
	}{
		{name: "Error", log: func(l *Logger) { l.Error("msg") }, wantLevel: LevelError},
		{name: "Warn", log: func(l *Logger) { l.Warn("msg") }, wantLevel: LevelWarn},
		{name: "Info", log: func(l *Logger) { l.Info("msg") }, wantLevel: LevelInfo},
		{name: "Debug", log: func(l *Logger) { l.Debug("msg") }, wantLevel: LevelDebug},
		{name: "Trace", log: func(l *Logger) { l.Trace("msg") }, wantLevel: LevelTrace},
		{name: "ErrorContext", log: func(l *Logger) { l.ErrorContext(ctx, "msg") }, wantLevel: LevelError, wantCtx: true},
		{name: "WarnContext", log: func(l *Logger) { l.WarnContext(ctx, "msg") }, wantLevel: LevelWarn, wantCtx: true},
		{name: "InfoContext", log: func(l *Logger) { l.InfoContext(ctx, "msg") }, wantLevel: LevelInfo, wantCtx: true},
		{name: "DebugContext", log: func(l *Logger) { l.DebugContext(ctx, "msg") }, wantLevel: LevelDebug, wantCtx: true},
		{name: "TraceContext", log: func(l *Logger) { l.TraceContext(ctx, "msg") }, wantLevel: LevelTrace, wantCtx: true},
		{name: "Log", log: func(l *Logger) { _ = l.Log(LevelTrace, "msg") }, wantLevel: LevelTrace},
		{name: "LogContext", log: func(l *Logger) { _ = l.LogContext(ctx, LevelTrace, "msg") }, wantLevel: LevelTrace, wantCtx: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupTestLogger(t, LevelTrace, false)
			logger := Named("logy-test/levels")

			// when
			tc.log(logger)

			// then
			if !assert.Len(t, handler.records, 1) {
				return
			}

			record := handler.records[0]
			assert.Equal(t, tc.wantLevel, record.Level)
			assert.Equal(t, "msg", record.Message)
			assert.Equal(t, "logy-test/levels", record.Logger)
			assert.False(t, record.Time.IsZero())

			if tc.wantCtx {
				assert.Equal(t, "value", handler.contexts[0].Value(contextKey{}))
			} else {
				assert.NotNil(t, handler.contexts[0])
			}
		})
	}
}

func TestLogger_Log(t *testing.T) {
	testCases := []struct {
		name        string
		configLevel Level
		level       Level
		handleErr   error
		wantErr     bool
		wantRecords int
	}{
		{name: "logged", configLevel: LevelInfo, level: LevelInfo, wantRecords: 1},
		{name: "below logger level", configLevel: LevelInfo, level: LevelDebug},
		{name: "invalid level", configLevel: LevelInfo, level: 0, wantErr: true},
		{
			name:        "handler error is returned",
			configLevel: LevelInfo,
			level:       LevelError,
			handleErr:   errors.New("write failed"),
			wantErr:     true,
			wantRecords: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupTestLogger(t, tc.configLevel, false)
			handler.handleErr = tc.handleErr

			// when
			err := Named("logy-test/log").Log(tc.level, "msg")

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.Len(t, handler.records, tc.wantRecords)
		})
	}
}

func TestLogger_CallerAndStackTrace(t *testing.T) {
	testCases := []struct {
		name           string
		includeCaller  bool
		args           []any
		wantCaller     bool
		wantStackTrace bool
	}{
		{name: "no caller", includeCaller: false},
		{name: "caller", includeCaller: true, wantCaller: true},
		{
			name:           "error without caller",
			includeCaller:  false,
			args:           []any{errors.New("boom")},
			wantStackTrace: true,
		},
		{
			name:           "error with caller",
			includeCaller:  true,
			args:           []any{errors.New("boom")},
			wantCaller:     true,
			wantStackTrace: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupTestLogger(t, LevelTrace, tc.includeCaller)

			// when
			Named("logy-test/caller").Info("msg", tc.args...)

			// then
			if !assert.Len(t, handler.records, 1) {
				return
			}

			record := handler.records[0]
			assert.Equal(t, tc.wantCaller, record.Caller.Defined())
			assert.Equal(t, tc.wantStackTrace, record.StackTrace != "")

			if tc.wantCaller {
				assert.Equal(t, "logger_test.go", record.Caller.File())
				assert.Equal(t, "go.codnect.io/logy", record.Caller.Package())
			}

			if tc.wantStackTrace {
				assert.Contains(t, record.StackTrace, "logger_test.go")
			}
		})
	}
}

func TestExtraArgumentsAndHandlerErrors(t *testing.T) {
	handler := &AnyHandler{}
	registerTestHandler(t, "fix-output", handler)
	require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{"fix-output": AnyHandlerOptions{Enabled: true}}}))
	logger := Named("fixes/output")
	logger.Info("x", 1, 2)
	require.Equal(t, "x", handler.records[0].Message)
	logger.Info("x {}", 1, 2, errors.New("cause"))
	require.Equal(t, "x 1", handler.records[1].Message)
	require.EqualError(t, handler.records[1].Error, "cause")
	// An error that fills a placeholder is part of the message.
	logger.Info("failure {}", errors.New("cause"))
	require.Equal(t, "failure cause", handler.records[2].Message)
	require.NoError(t, handler.records[2].Error)
	expected := errors.New("write failed")
	handler.handleErr = expected
	logger.Info("x")
	require.ErrorIs(t, logger.Log(LevelInfo, "x"), expected)
	require.ErrorIs(t, logger.LogContext(context.Background(), LevelInfo, "x"), expected)
}

func TestLoggerNameValidation(t *testing.T) {
	require.PanicsWithValue(t, "logy: logger name cannot be empty", func() { Named("") })
	require.PanicsWithValue(t, "logy: requires a named type", func() { For[int]() })
}

func TestIncludeStackTraceKeepsFinalFrame(t *testing.T) {
	stack := captureStacktrace(0, stackTraceFull)
	frame, more := stack.next()
	for more {
		frame, more = stack.next()
	}
	stack.free()
	var expected []byte
	formatFrame(&expected, 0, frame)
	var record Record
	newLogger("stack-test", LevelTrace, nil).includeStackTrace(0, &record)
	require.True(t, strings.HasSuffix(record.StackTrace, string(expected)), "missing final frame: %s", record.StackTrace)
}

func TestRegisterPreservesLoggerLevels(t *testing.T) {
	resetConfig(t)
	parent := Named("registration-level")
	child := Named("registration-level/child")
	inherited := Named("registration-level/inherited")
	require.NoError(t, parent.SetLevel(LevelWarn))
	require.NoError(t, child.SetLevel(LevelError))
	require.NoError(t, rootLogger.SetLevel(LevelDebug))
	first := &AnyHandler{options: AnyHandlerOptions{Enabled: true}}
	registerTestHandler(t, "level-preserving-handler", first)
	another := &AnyHandler{}
	registerTestHandler(t, "another-level-handler", another)
	require.Equal(t, LevelDebug, rootLogger.Level())
	require.Equal(t, LevelWarn, parent.Level())
	require.Equal(t, LevelError, child.Level())
	require.Equal(t, LevelWarn, inherited.Level())
	// Registering does not route records to the handlers.
	require.False(t, child.activeHandlers().contains(first))
	require.False(t, child.activeHandlers().contains(another))
}

func TestNamedRejectsEmptyPathSegments(t *testing.T) {
	for _, name := range []string{"/", "/service", "service/", "service//child", " \t", "service/ /child"} {
		t.Run(name, func(t *testing.T) {
			require.PanicsWithValue(t, "logy: logger name cannot contain empty path segments", func() { Named(name) })
		})
	}
	require.Same(t, Named("valid/service"), Named("valid/service"))
}

func TestLoggerTypedNilErrorDoesNotPanic(t *testing.T) {
	for _, jsonOutput := range []bool{false, true} {
		t.Run(fmt.Sprintf("json=%t", jsonOutput), func(t *testing.T) {
			resetConfig(t)
			opts := DefaultConsoleOptions()
			opts.Target = TargetDiscard
			opts.JSON.Enabled = jsonOutput
			require.NoError(t, LoadConfig(&Config{Handlers: map[string]any{ConsoleHandlerName: opts}}))
			var err *pointerError
			require.NotPanics(t, func() { require.NoError(t, Named("typed-nil/error").Log(LevelError, "failed", err)) })
		})
	}
}

func TestNamedUnderRoot_NoShadowRootChild(t *testing.T) {
	child := Named(RootLoggerName + "/direct-child")
	assert.Same(t, rootLogger, child.parent)

	_, hasShadowRoot := rootLogger.getChildLogger(RootLoggerName)
	assert.False(t, hasShadowRoot)
}

func TestLogger_SetLevelPropagatesToInheritingDescendants(t *testing.T) {
	resetConfig(t)

	parent := Named("prop-level")
	inherited := Named("prop-level/inherited")
	grandchild := Named("prop-level/inherited/grandchild")
	explicit := Named("prop-level/explicit")

	require.NoError(t, explicit.SetLevel(LevelError))
	require.NoError(t, parent.SetLevel(LevelDebug))

	assert.Equal(t, LevelDebug, parent.Level())
	assert.Equal(t, LevelDebug, inherited.Level())
	assert.Equal(t, LevelDebug, grandchild.Level())
	assert.Equal(t, LevelError, explicit.Level())

	require.NoError(t, parent.SetLevel(LevelWarn))
	assert.Equal(t, LevelWarn, inherited.Level())
	assert.Equal(t, LevelWarn, grandchild.Level())
	assert.Equal(t, LevelError, explicit.Level())
}

func TestLogger_SetLevelLowersMaxLevel(t *testing.T) {
	resetConfig(t)
	require.NoError(t, LoadConfig(&Config{Level: LevelInfo}))
	require.Equal(t, LevelInfo, Level(maxLevel.Load()))

	logger := Named("max-level-lower")
	require.NoError(t, logger.SetLevel(LevelTrace))
	assert.Equal(t, LevelTrace, Level(maxLevel.Load()))

	require.NoError(t, logger.SetLevel(LevelWarn))
	assert.Equal(t, LevelInfo, Level(maxLevel.Load()))
}
