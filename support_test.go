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
	"log"
	"log/slog"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type sampleLogValuer struct {
	text string
}

func (v sampleLogValuer) LogValue() slog.Value {
	return slog.StringValue(v.text)
}

func restoreStandardLoggers(t *testing.T) {
	t.Helper()

	origSlog := slog.Default()
	origWriter := log.Writer()
	origFlags := log.Flags()

	t.Cleanup(func() {
		slog.SetDefault(origSlog)
		log.SetOutput(origWriter)
		log.SetFlags(origFlags)
	})
}

func setupSupportHandler(t *testing.T, level Level, includeCaller bool) *AnyHandler {
	t.Helper()

	resetDefaultConfig(t)
	handler := &AnyHandler{}
	name := "support-test-handler"
	unregisterTestHandler(t, name)
	Register(name, handler)

	require.NoError(t, LoadConfig(&Config{
		Level:         level,
		IncludeCaller: includeCaller,
		Handlers:      []string{name},
	}))

	return handler
}

func TestSetDefault(t *testing.T) {
	// given
	restoreStandardLoggers(t)
	handler := setupSupportHandler(t, LevelInfo, true)

	var records []Record
	handler.On("IsLoggable", mock.Anything).Return(true)
	handler.On("Handle", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		records = append(records, args.Get(1).(Record))
	}).Return(nil)

	// when
	SetDefault()
	slog.Info("hello slog", "key", "val")
	log.Print("hello std log")

	// then
	require.Len(t, records, 2)

	assert.Equal(t, LevelInfo, records[0].Level)
	assert.Equal(t, "go.codnect.io/logy", records[0].Logger)
	assert.Equal(t, "hello slog key=val", records[0].Message)
	assert.True(t, records[0].Caller.Defined())
	assert.Equal(t, "support_test.go", records[0].Caller.File())

	assert.Equal(t, LevelInfo, records[1].Level)
	assert.Equal(t, "go.codnect.io/logy", records[1].Logger)
	assert.Equal(t, "hello std log", records[1].Message)
	assert.True(t, records[1].Caller.Defined())
	assert.Equal(t, "support_test.go", records[1].Caller.File())
}

func TestSlogHandler_Enabled(t *testing.T) {
	testCases := []struct {
		name        string
		configLevel Level
		packages    map[string]*PackageConfig
		slogLevel   slog.Level
		wantEnabled bool
	}{
		{name: "rejected by maxLevel fast path", configLevel: LevelWarn, slogLevel: slog.LevelInfo, wantEnabled: false},
		{name: "accepted at configured level without overrides", configLevel: LevelInfo, slogLevel: slog.LevelInfo, wantEnabled: true},
		{name: "accepted below configured level without overrides", configLevel: LevelInfo, slogLevel: slog.LevelError, wantEnabled: true},
		{
			name:        "accepted via package override raising level",
			configLevel: LevelWarn,
			packages:    map[string]*PackageConfig{"go.codnect.io/logy": {Level: LevelDebug}},
			slogLevel:   slog.LevelDebug,
			wantEnabled: true,
		},
		{
			name:        "rejected via package override lowering level",
			configLevel: LevelDebug,
			packages:    map[string]*PackageConfig{"go.codnect.io/logy": {Level: LevelError}},
			slogLevel:   slog.LevelInfo,
			wantEnabled: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			setupSupportHandler(t, tc.configLevel, false)
			if tc.packages != nil {
				require.NoError(t, LoadConfig(&Config{Level: tc.configLevel, Package: tc.packages}))
			}
			h := &slogHandler{}

			// when
			enabled := h.Enabled(context.Background(), tc.slogLevel)

			// then
			assert.Equal(t, tc.wantEnabled, enabled)
		})
	}
}

func TestSlogHandler_WithAttrsAndWithGroup(t *testing.T) {
	// given
	base := &slogHandler{}

	// when
	sameAttrs := base.WithAttrs(nil)
	sameGroup := base.WithGroup("")
	grouped := base.WithGroup("http").WithAttrs([]slog.Attr{slog.String("method", "GET")})

	// then
	assert.Same(t, base, sameAttrs)
	assert.Same(t, base, sameGroup)
	assert.NotSame(t, base, grouped)
}

func TestSlogHandler_FormatMessage(t *testing.T) {
	firstErr := errors.New("first boom")
	secondErr := errors.New("second boom")

	testCases := []struct {
		name         string
		buildHandler func(stringer *AnyStringer) *slogHandler
		msg          string
		attrs        []slog.Attr
		wantMsg      string
		wantCause    error
	}{
		{
			name:         "plain message without attrs",
			buildHandler: func(*AnyStringer) *slogHandler { return &slogHandler{} },
			msg:          "hello",
			wantMsg:      "hello",
		},
		{
			name:         "empty message with attrs has no leading space",
			buildHandler: func(*AnyStringer) *slogHandler { return &slogHandler{} },
			msg:          "",
			attrs:        []slog.Attr{slog.Int("a", 1), slog.String("b", "two words")},
			wantMsg:      `a=1 b="two words"`,
		},
		{
			name: "bound attrs and nested groups",
			buildHandler: func(*AnyStringer) *slogHandler {
				return (&slogHandler{}).
					WithGroup("req").
					WithAttrs([]slog.Attr{slog.String("id", "1")}).
					WithGroup("net").(*slogHandler)
			},
			msg: "done",
			attrs: []slog.Attr{
				slog.Attr{},
				slog.Group("empty"),
				slog.Group("", slog.String("inline", "yes")),
				slog.Group("peer", slog.String("ip", "127.0.0.1")),
				slog.Any("valuer", sampleLogValuer{text: "resolved"}),
			},
			wantMsg: "done req.id=1 req.net.inline=yes req.net.peer.ip=127.0.0.1 req.net.valuer=resolved",
		},
		{
			name:         "first error extracted as cause, second formatted as attr",
			buildHandler: func(*AnyStringer) *slogHandler { return &slogHandler{} },
			msg:          "failed",
			attrs:        []slog.Attr{slog.Any("err", firstErr), slog.Any("other", secondErr)},
			wantMsg:      `failed other="second boom"`,
			wantCause:    firstErr,
		},
		{
			name:         "formats all scalar slog kinds",
			buildHandler: func(*AnyStringer) *slogHandler { return &slogHandler{} },
			msg:          "kinds",
			attrs: []slog.Attr{
				slog.Int64("i", -42),
				slog.Uint64("u", 99),
				slog.Float64("f", 3.5),
				slog.Bool("b", true),
				slog.Duration("d", 1500*time.Millisecond),
				slog.Time("t", time.Date(2026, 12, 30, 10, 0, 0, 123456000, time.UTC)),
				slog.Any("list", []string{"a", "b"}),
			},
			wantMsg: `kinds i=-42 u=99 f=3.5 b=true d=1.5s t=2026-12-30T10:00:00.123456Z list="[a b]"`,
		},
		{
			name: "any value uses buffer AppendAny",
			buildHandler: func(s *AnyStringer) *slogHandler {
				s.On("String").Return("custom").Once()
				return &slogHandler{}
			},
			msg:     "val",
			attrs:   []slog.Attr{slog.Any("bytes", []byte("ok"))},
			wantMsg: "val bytes=ok s=custom",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			stringer := &AnyStringer{}
			h := tc.buildHandler(stringer)
			rec := slog.NewRecord(time.Now(), slog.LevelInfo, tc.msg, 0)
			if len(tc.attrs) > 0 {
				rec.AddAttrs(tc.attrs...)
			}
			if tc.name == "any value uses buffer AppendAny" {
				rec.AddAttrs(slog.Any("s", stringer))
			}

			// when
			msg, cause := h.formatMessage(rec)

			// then
			assert.Equal(t, tc.wantMsg, msg)
			assert.Equal(t, tc.wantCause, cause)
			stringer.AssertExpectations(t)
		})
	}
}

func TestSlogHandler_Handle(t *testing.T) {
	cause := errors.New("boom")

	testCases := []struct {
		name          string
		configLevel   Level
		packages      map[string]*PackageConfig
		noHandlers    bool
		withPC        bool
		useSlogLogger bool
		withCause     bool
		handleErr     error
		wantHandled   bool
		wantErr       error
	}{
		{
			name:        "disabled level skips handle via maxLevel",
			configLevel: LevelError,
			withPC:      true,
			wantHandled: false,
		},
		{
			name:        "disabled level skips handle via package override",
			configLevel: LevelDebug,
			packages:    map[string]*PackageConfig{"go.codnect.io/logy": {Level: LevelError}},
			withPC:      true,
			wantHandled: false,
		},
		{
			name:        "no active handlers skips handle",
			configLevel: LevelInfo,
			noHandlers:  true,
			withPC:      true,
			wantHandled: false,
		},
		{
			name:        "zero PC dispatches to root without caller or stacktrace",
			configLevel: LevelInfo,
			withPC:      false,
			withCause:   true,
			wantHandled: true,
		},
		{
			name:          "valid PC with cause attaches caller and stacktrace",
			configLevel:   LevelInfo,
			withPC:        true,
			useSlogLogger: true,
			withCause:     true,
			wantHandled:   true,
		},
		{
			name:        "handler error propagates",
			configLevel: LevelInfo,
			withPC:      true,
			handleErr:   errors.New("handler failed"),
			wantHandled: true,
			wantErr:     errors.New("handler failed"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupSupportHandler(t, tc.configLevel, true)
			if tc.noHandlers {
				require.NoError(t, LoadConfig(&Config{Level: tc.configLevel, Handlers: []string{}}))
			} else if tc.packages != nil {
				require.NoError(t, LoadConfig(&Config{Level: tc.configLevel, Package: tc.packages}))
			}

			var captured Record
			if tc.wantHandled {
				handler.On("IsLoggable", mock.Anything).Return(true).Once()
				handler.On("Handle", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					captured = args.Get(1).(Record)
				}).Return(tc.handleErr).Once()
			}

			h := &slogHandler{}

			// when
			var err error
			if tc.useSlogLogger {
				slog.New(h).Info("event", "err", cause)
			} else {
				var pc uintptr
				if tc.withPC {
					var pcs [1]uintptr
					runtime.Callers(1, pcs[:])
					pc = pcs[0]
				}
				rec := slog.NewRecord(time.Time{}, slog.LevelInfo, "event", pc)
				if tc.withCause {
					rec.AddAttrs(slog.Any("err", cause))
				}
				err = h.Handle(context.Background(), rec)
			}

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
			} else {
				assert.NoError(t, err)
			}

			if tc.wantHandled {
				assert.False(t, captured.Time.IsZero())
				assert.Equal(t, "event", captured.Message)
				if tc.withPC {
					assert.Equal(t, "go.codnect.io/logy", captured.Logger)
					assert.True(t, captured.Caller.Defined())
					if tc.withCause {
						assert.Equal(t, cause, captured.Error)
						assert.Contains(t, captured.StackTrace, "support_test.go")
					}
				} else {
					assert.Equal(t, RootLoggerName, captured.Logger)
					assert.False(t, captured.Caller.Defined())
					assert.Empty(t, captured.StackTrace)
				}
			}

			handler.AssertExpectations(t)
		})
	}
}

func TestSlogLevel(t *testing.T) {
	testCases := []struct {
		name      string
		input     slog.Level
		wantLevel Level
	}{
		{name: "below debug maps to trace", input: slog.LevelDebug - 4, wantLevel: LevelTrace},
		{name: "debug", input: slog.LevelDebug, wantLevel: LevelDebug},
		{name: "info", input: slog.LevelInfo, wantLevel: LevelInfo},
		{name: "warn", input: slog.LevelWarn, wantLevel: LevelWarn},
		{name: "error", input: slog.LevelError, wantLevel: LevelError},
		{name: "above error maps to error", input: slog.LevelError + 4, wantLevel: LevelError},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			got := slogLevel(tc.input)

			// then
			assert.Equal(t, tc.wantLevel, got)
		})
	}
}

func TestAppendQuotedString(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		wantText string
	}{
		{name: "plain", input: "simple", wantText: "simple"},
		{name: "empty", input: "", wantText: `""`},
		{name: "contains space", input: "two words", wantText: `"two words"`},
		{name: "contains quote", input: `a"b`, wantText: `"a\"b"`},
		{name: "contains equals", input: "a=b", wantText: `"a=b"`},
		{name: "contains control char", input: "a\nb", wantText: `"a\nb"`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			appendQuotedString(buf, tc.input)

			// then
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestAppendQuotedBytes(t *testing.T) {
	testCases := []struct {
		name     string
		input    []byte
		wantText string
	}{
		{name: "plain", input: []byte("simple"), wantText: "simple"},
		{name: "empty", input: nil, wantText: `""`},
		{name: "contains space", input: []byte("two words"), wantText: `"two words"`},
		{name: "contains quote", input: []byte(`a"b`), wantText: `"a\"b"`},
		{name: "contains equals", input: []byte("a=b"), wantText: `"a=b"`},
		{name: "contains control char", input: []byte("a\nb"), wantText: `"a\nb"`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			buf := newBuffer()
			defer buf.Free()

			// when
			appendQuotedBytes(buf, tc.input)

			// then
			assert.Equal(t, tc.wantText, buf.String())
		})
	}
}

func TestResolveSlogCaller_CachesByPC(t *testing.T) {
	// given
	slogCallerCache.Store(nil)
	var pcs [1]uintptr
	runtime.Callers(1, pcs[:])
	pc := pcs[0]

	// when
	firstFrame, firstLogger := resolveSlogCaller(pc)
	secondFrame, secondLogger := resolveSlogCaller(pc)
	zeroFrame, zeroLogger := resolveSlogCaller(0)

	// then
	assert.Equal(t, firstFrame, secondFrame)
	assert.Same(t, firstLogger, secondLogger)
	assert.Equal(t, "go.codnect.io/logy", firstLogger.Name())
	assert.Zero(t, zeroFrame.PC)
	assert.Same(t, rootLogger, zeroLogger)
}

func TestLogWriter_Write(t *testing.T) {
	testCases := []struct {
		name        string
		configLevel Level
		noHandlers  bool
		input       string
		wantHandled bool
		wantMessage string
	}{
		{
			name:        "trims trailing newline and logs",
			configLevel: LevelInfo,
			input:       "hello world\n",
			wantHandled: true,
			wantMessage: "hello world",
		},
		{
			name:        "rejected by maxLevel fast path",
			configLevel: LevelError,
			input:       "ignored\n",
			wantHandled: false,
		},
		{
			name:        "no active handlers skips write",
			configLevel: LevelInfo,
			noHandlers:  true,
			input:       "ignored\n",
			wantHandled: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupSupportHandler(t, tc.configLevel, false)
			if tc.noHandlers {
				require.NoError(t, LoadConfig(&Config{Level: tc.configLevel, Handlers: []string{}}))
			}

			var captured Record
			if tc.wantHandled {
				handler.On("IsLoggable", mock.Anything).Return(true).Once()
				handler.On("Handle", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					captured = args.Get(1).(Record)
				}).Return(nil).Once()
			}

			w := logWriter{}

			// when
			n, err := w.Write([]byte(tc.input))

			// then
			assert.NoError(t, err)
			assert.Equal(t, len(tc.input), n)
			if tc.wantHandled {
				assert.Equal(t, tc.wantMessage, captured.Message)
				assert.Equal(t, LevelInfo, captured.Level)
			}
			handler.AssertExpectations(t)
		})
	}
}

func TestStackTraceFrom_UnmatchedFrame(t *testing.T) {
	// given
	missing := runtime.Frame{Function: "nonexistent.Func", File: "missing.go", Line: 1}

	// when
	got := stackTraceFrom(missing)

	// then
	assert.Empty(t, got)
}
