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
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type sampleLoggerType struct{}

func TestNew(t *testing.T) {
	// given

	// when
	first := New()
	second := New()

	// then
	assert.Equal(t, "go.codnect.io/logy", first.Name())
	assert.Same(t, first, second)
}

func TestFor(t *testing.T) {
	testCases := []struct {
		name      string
		call      func() *Logger
		wantName  string
		wantPanic error
	}{
		{
			name:     "named struct type",
			call:     func() *Logger { return For[sampleLoggerType]() },
			wantName: "go.codnect.io/logy.sampleLoggerType",
		},
		{
			name:     "pointer to named struct type",
			call:     func() *Logger { return For[*sampleLoggerType]() },
			wantName: "go.codnect.io/logy.sampleLoggerType",
		},
		{
			name:      "predeclared type panics",
			call:      func() *Logger { return For[int]() },
			wantPanic: errors.New("logy: requires a named type"),
		},
		{
			name:      "anonymous struct panics",
			call:      func() *Logger { return For[struct{}]() },
			wantPanic: errors.New("logy: requires a named type"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					tc.call()
				})
				return
			}

			// when
			logger := tc.call()

			// then
			assert.Equal(t, tc.wantName, logger.Name())
		})
	}
}

func TestNamed(t *testing.T) {
	testCases := []struct {
		name       string
		loggerName string
		wantName   string
		wantParent string
		wantRoot   bool
		wantPanic  error
	}{
		{
			name:       "root name returns root logger",
			loggerName: RootLoggerName,
			wantName:   RootLoggerName,
			wantRoot:   true,
		},
		{
			name:       "root prefix attaches directly under root",
			loggerName: "root/anyservice",
			wantName:   "root/anyservice",
			wantParent: RootLoggerName,
		},
		{
			name:       "nested hierarchy",
			loggerName: "go.codnect.io/anyproject/service",
			wantName:   "go.codnect.io/anyproject/service",
			wantParent: "go.codnect.io/anyproject",
		},
		{
			name:       "empty name panics",
			loggerName: "",
			wantPanic:  errors.New("logy: empty logger name"),
		},
		{
			name:       "whitespace only panics",
			loggerName: "   ",
			wantPanic:  errors.New(`logy: logger name "   " cannot contain empty path segments`),
		},
		{
			name:       "empty middle segment panics",
			loggerName: "a//b",
			wantPanic:  errors.New(`logy: logger name "a//b" cannot contain empty path segments`),
		},
		{
			name:       "leading slash panics",
			loggerName: "/a",
			wantPanic:  errors.New(`logy: logger name "/a" cannot contain empty path segments`),
		},
		{
			name:       "trailing slash panics",
			loggerName: "a/",
			wantPanic:  errors.New(`logy: logger name "a/" cannot contain empty path segments`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					Named(tc.loggerName)
				})
				return
			}

			// when
			logger := Named(tc.loggerName)

			// then
			assert.Equal(t, tc.wantName, logger.Name())
			if tc.wantRoot {
				assert.Same(t, rootLogger, logger)
			} else {
				require.NotNil(t, logger.parent)
				assert.Equal(t, tc.wantParent, logger.parent.Name())
			}
		})
	}
}

func TestCreateOrGetLogger_EmptyPkg(t *testing.T) {
	// given

	// when
	logger := createOrGetLogger("", "")

	// then
	assert.Same(t, rootLogger, logger)
}

func TestLoggerForFunction(t *testing.T) {
	testCases := []struct {
		name     string
		function string
		wantName string
	}{
		{name: "empty function returns root", function: "", wantName: RootLoggerName},
		{name: "function without package returns root", function: ".Test", wantName: RootLoggerName},
		{name: "malformed empty segment returns root", function: "a//b.Test", wantName: RootLoggerName},
		{name: "qualified function returns package logger", function: "go.codnect.io/anyproject.Test", wantName: "go.codnect.io/anyproject"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			logger := loggerForFunction(tc.function)

			// then
			assert.Equal(t, tc.wantName, logger.Name())
		})
	}
}

func TestLogger_LevelAndEnabled(t *testing.T) {
	testCases := []struct {
		name        string
		storedLevel Level
		checkLevel  Level
		wantLevel   Level
		wantEnabled bool
	}{
		{name: "zero stored level defaults to info", storedLevel: 0, checkLevel: LevelInfo, wantLevel: LevelInfo, wantEnabled: true},
		{name: "warn disables info", storedLevel: LevelWarn, checkLevel: LevelInfo, wantLevel: LevelWarn, wantEnabled: false},
		{name: "warn enables error", storedLevel: LevelWarn, checkLevel: LevelError, wantLevel: LevelWarn, wantEnabled: true},
		{name: "invalid check level disabled", storedLevel: LevelTrace, checkLevel: Level(0), wantLevel: LevelTrace, wantEnabled: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			logger := &Logger{name: "test"}
			logger.level.Store(int32(tc.storedLevel))

			// when
			level := logger.Level()
			enabled := logger.Enabled(tc.checkLevel)

			// then
			assert.Equal(t, tc.wantLevel, level)
			assert.Equal(t, tc.wantEnabled, enabled)
		})
	}
}

func TestLogger_ExpandMessage(t *testing.T) {
	testCases := []struct {
		name     string
		msg      string
		args     []any
		wantMsg  string
		wantUsed int
	}{
		{name: "no placeholders", msg: "hello", args: []any{1, 2}, wantMsg: "hello", wantUsed: 0},
		{name: "fills placeholders", msg: "a={} b={}", args: []any{"x", 42}, wantMsg: "a=x b=42", wantUsed: 2},
		{name: "missing args keeps placeholder", msg: "a={} b={}", args: []any{"x"}, wantMsg: "a=x b={}", wantUsed: 1},
		{name: "non-placeholder brace preserved", msg: `payload: {"id": {}}`, args: []any{42}, wantMsg: `payload: {"id": 42}`, wantUsed: 1},
		{name: "json without placeholder preserved", msg: `{"id": 1}`, args: []any{42}, wantMsg: `{"id": 1}`, wantUsed: 0},
		{name: "trailing brace preserved", msg: "hello {", args: []any{1}, wantMsg: "hello {", wantUsed: 0},
		{name: "typed nil error argument", msg: "err={}", args: []any{(*AnyError)(nil)}, wantMsg: "err=<nil>", wantUsed: 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			logger := newLogger("test", LevelInfo, nil)

			// when
			msg, used := logger.expandMessage(tc.msg, tc.args...)

			// then
			assert.Equal(t, tc.wantMsg, msg)
			assert.Equal(t, tc.wantUsed, used)
		})
	}
}

func TestLogger_LogMethods(t *testing.T) {
	ctx := WithValue(context.Background(), "req", "1")

	testCases := []struct {
		name      string
		call      func(l *Logger)
		wantLevel Level
		wantCtx   context.Context
	}{
		{name: "Error", call: func(l *Logger) { l.Error("msg {}", 1) }, wantLevel: LevelError, wantCtx: context.Background()},
		{name: "ErrorContext", call: func(l *Logger) { l.ErrorContext(ctx, "msg {}", 1) }, wantLevel: LevelError, wantCtx: ctx},
		{name: "Warn", call: func(l *Logger) { l.Warn("msg {}", 1) }, wantLevel: LevelWarn, wantCtx: context.Background()},
		{name: "WarnContext", call: func(l *Logger) { l.WarnContext(ctx, "msg {}", 1) }, wantLevel: LevelWarn, wantCtx: ctx},
		{name: "Info", call: func(l *Logger) { l.Info("msg {}", 1) }, wantLevel: LevelInfo, wantCtx: context.Background()},
		{name: "InfoContext", call: func(l *Logger) { l.InfoContext(ctx, "msg {}", 1) }, wantLevel: LevelInfo, wantCtx: ctx},
		{name: "Debug", call: func(l *Logger) { l.Debug("msg {}", 1) }, wantLevel: LevelDebug, wantCtx: context.Background()},
		{name: "DebugContext", call: func(l *Logger) { l.DebugContext(ctx, "msg {}", 1) }, wantLevel: LevelDebug, wantCtx: ctx},
		{name: "Trace", call: func(l *Logger) { l.Trace("msg {}", 1) }, wantLevel: LevelTrace, wantCtx: context.Background()},
		{name: "TraceContext", call: func(l *Logger) { l.TraceContext(ctx, "msg {}", 1) }, wantLevel: LevelTrace, wantCtx: ctx},
		{name: "Log", call: func(l *Logger) { _ = l.Log(LevelInfo, "msg {}", 1) }, wantLevel: LevelInfo, wantCtx: context.Background()},
		{name: "LogContext", call: func(l *Logger) { _ = l.LogContext(ctx, LevelWarn, "msg {}", 1) }, wantLevel: LevelWarn, wantCtx: ctx},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &AnyHandler{}
			handler.On("IsLoggable", mock.MatchedBy(func(r Record) bool {
				return r.Level == tc.wantLevel && r.Message == "msg 1" && r.Logger == "test"
			})).Return(true).Once()
			handler.On("Handle", tc.wantCtx, mock.MatchedBy(func(r Record) bool {
				return r.Level == tc.wantLevel && r.Message == "msg 1"
			})).Return(nil).Once()

			logger := newLogger("test", LevelTrace, nil)
			list := handlerList{{name: "mock", handler: handler}}
			logger.handlers.Store(&list)

			// when
			tc.call(logger)

			// then
			handler.AssertExpectations(t)
		})
	}
}

func TestLogger_LogBehavior(t *testing.T) {
	cause := errors.New("root cause")

	testCases := []struct {
		name           string
		loggerLevel    Level
		includeCaller  bool
		noHandlers     bool
		logLevel       Level
		msg            string
		args           []any
		preCondition   func(h *AnyHandler)
		wantErr        error
		wantCaller     bool
		wantStackTrace bool
		wantCause      error
		wantMessage    string
	}{
		{
			name:        "invalid level returns error",
			loggerLevel: LevelTrace,
			logLevel:    Level(99),
			msg:         "hello",
			wantErr:     errors.New("logy: invalid level 99"),
		},
		{
			name:        "level above logger level skips handlers",
			loggerLevel: LevelWarn,
			logLevel:    LevelInfo,
			msg:         "hello",
		},
		{
			name:        "no active handlers skips dispatch",
			loggerLevel: LevelTrace,
			noHandlers:  true,
			logLevel:    LevelInfo,
			msg:         "hello",
		},
		{
			name:        "handler not loggable skips Handle",
			loggerLevel: LevelTrace,
			logLevel:    LevelInfo,
			msg:         "hello",
			preCondition: func(h *AnyHandler) {
				h.On("IsLoggable", mock.Anything).Return(false).Once()
			},
		},
		{
			name:          "include caller attaches caller metadata",
			loggerLevel:   LevelTrace,
			includeCaller: true,
			logLevel:      LevelInfo,
			msg:           "hello",
			wantCaller:    true,
			wantMessage:   "hello",
			preCondition: func(h *AnyHandler) {
				h.On("IsLoggable", mock.Anything).Return(true).Once()
				h.On("Handle", mock.Anything, mock.Anything).Return(nil).Once()
			},
		},
		{
			name:           "trailing error attaches cause, stack trace, and caller",
			loggerLevel:    LevelTrace,
			includeCaller:  true,
			logLevel:       LevelError,
			msg:            "failed {}",
			args:           []any{"op", cause},
			wantCaller:     true,
			wantStackTrace: true,
			wantCause:      cause,
			wantMessage:    "failed op",
			preCondition: func(h *AnyHandler) {
				h.On("IsLoggable", mock.Anything).Return(true).Once()
				h.On("Handle", mock.Anything, mock.Anything).Return(nil).Once()
			},
		},
		{
			name:        "error filling placeholder is not treated as cause",
			loggerLevel: LevelTrace,
			logLevel:    LevelError,
			msg:         "failed: {}",
			args:        []any{cause},
			wantMessage: "failed: root cause",
			preCondition: func(h *AnyHandler) {
				h.On("IsLoggable", mock.Anything).Return(true).Once()
				h.On("Handle", mock.Anything, mock.Anything).Return(nil).Once()
			},
		},
		{
			name:        "handler error is returned",
			loggerLevel: LevelTrace,
			logLevel:    LevelInfo,
			msg:         "hello",
			wantErr:     errors.New("write failed"),
			wantMessage: "hello",
			preCondition: func(h *AnyHandler) {
				h.On("IsLoggable", mock.Anything).Return(true).Once()
				h.On("Handle", mock.Anything, mock.Anything).Return(errors.New("write failed")).Once()
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &AnyHandler{}
			var captured Record
			if tc.preCondition != nil {
				tc.preCondition(handler)
				for _, call := range handler.ExpectedCalls {
					if call.Method == "Handle" {
						call.Run(func(args mock.Arguments) {
							captured = args.Get(1).(Record)
						})
					}
				}
			}

			logger := newLogger("test/behavior", tc.loggerLevel, nil)
			logger.includesCaller.Store(tc.includeCaller)
			if !tc.noHandlers {
				list := handlerList{{name: "mock", handler: handler}}
				logger.handlers.Store(&list)
			}

			// when
			err := logger.Log(tc.logLevel, tc.msg, tc.args...)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
			} else {
				assert.NoError(t, err)
			}

			if tc.wantMessage != "" {
				assert.Equal(t, tc.wantMessage, captured.Message)
				assert.Equal(t, tc.wantCause, captured.Error)
				assert.Equal(t, tc.wantCaller, captured.Caller.Defined())
				if tc.wantCaller {
					assert.Equal(t, "logger_test.go", captured.Caller.File())
					assert.Equal(t, "go.codnect.io/logy", captured.Caller.Package())
				}
				if tc.wantStackTrace {
					assert.Contains(t, captured.StackTrace, "logger_test.go")
				} else {
					assert.Empty(t, captured.StackTrace)
				}
			}

			handler.AssertExpectations(t)
		})
	}
}

func TestLogger_ApplyConfigAndPackageHandlers(t *testing.T) {
	// given
	resetDefaultConfig(t)
	custom := &AnyHandler{}
	unregisterTestHandler(t, "custom-logger-test")
	Register("custom-logger-test", custom)

	parent := Named("go.codnect.io/anyproject/pkgtest")
	child := Named("go.codnect.io/anyproject/pkgtest/child")
	isolated := Named("go.codnect.io/anyproject/isolated")

	// when
	err := LoadConfig(&Config{
		Level:    LevelWarn,
		Handlers: []string{ConsoleHandlerName},
		Package: map[string]*PackageConfig{
			"go.codnect.io/anyproject/pkgtest": {
				Level:             0,
				UseParentHandlers: true,
				Handlers:          []string{"custom-logger-test"},
			},
			"go.codnect.io/anyproject/isolated": {
				Level:             LevelDebug,
				UseParentHandlers: false,
				Handlers:          []string{"custom-logger-test"},
			},
		},
	})
	require.NoError(t, err)

	// then
	assert.Equal(t, LevelWarn, parent.Level())
	assert.Len(t, parent.activeHandlers(), 2)
	assert.True(t, parent.activeHandlers().contains(ConsoleHandlerName))
	assert.True(t, parent.activeHandlers().contains("custom-logger-test"))

	assert.Equal(t, LevelWarn, child.Level())
	assert.Equal(t, parent.activeHandlers(), child.activeHandlers())

	assert.Equal(t, LevelDebug, isolated.Level())
	assert.Len(t, isolated.activeHandlers(), 1)
	assert.True(t, isolated.activeHandlers().contains("custom-logger-test"))
}

func TestLogger_PrepareHandlersDeduplicates(t *testing.T) {
	// given
	parent := newLogger("parent", LevelInfo, nil)
	parentList := handlerList{{name: ConsoleHandlerName, handler: consoleHandler}}
	parent.handlers.Store(&parentList)
	child := newLogger("parent/child", LevelInfo, parent)

	// when
	child.prepareHandlers([]string{ConsoleHandlerName, FileHandlerName, FileHandlerName}, true)

	// then
	got := child.activeHandlers()
	assert.Len(t, got, 2)
	assert.Equal(t, ConsoleHandlerName, got[0].name)
	assert.Equal(t, FileHandlerName, got[1].name)
}

func TestResetMaxLevel_ZeroDefaultsToTrace(t *testing.T) {
	// given
	resetDefaultConfig(t)
	orig := maxLevel.Load()
	t.Cleanup(func() { maxLevel.Store(orig) })

	// when
	configMu.Lock()
	loggerCacheMu.RLock()
	resetMaxLevel(&Config{Level: LevelError, Package: map[string]*PackageConfig{"a": {Level: LevelDebug}}})
	loggerCacheMu.RUnlock()
	configMu.Unlock()

	// then
	assert.GreaterOrEqual(t, Level(maxLevel.Load()), LevelDebug)
}
