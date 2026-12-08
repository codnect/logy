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
	"log"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useDefault calls SetDefault and restores the previous slog and log
// defaults when the test ends.
func useDefault(t *testing.T) {
	t.Helper()

	previousSlog := slog.Default()
	previousWriter, previousFlags := log.Writer(), log.Flags()

	SetDefault()

	t.Cleanup(func() {
		slog.SetDefault(previousSlog)
		log.SetOutput(previousWriter)
		log.SetFlags(previousFlags)
	})
}

func TestSetDefault_Slog(t *testing.T) {
	cause := errors.New("boom")

	testCases := []struct {
		name           string
		includeCaller  bool
		log            func()
		wantMessages   []string
		wantLevels     []Level
		wantLogger     string
		wantError      error
		wantStackTrace bool
	}{
		{
			name: "levels",
			log: func() {
				slog.Debug("debug")
				slog.Info("info")
				slog.Warn("warn")
				slog.Error("error")
				slog.Log(context.Background(), slog.LevelDebug-1, "trace")
			},
			wantMessages: []string{"debug", "info", "warn", "error", "trace"},
			wantLevels:   []Level{LevelDebug, LevelInfo, LevelWarn, LevelError, LevelTrace},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "attributes",
			log: func() {
				slog.Info("request", "method", "GET", "path", "/a b", "status", 200)
			},
			wantMessages: []string{`request method=GET path="/a b" status=200`},
			wantLevels:   []Level{LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "groups and with attrs",
			log: func() {
				slog.With("app", "demo").WithGroup("http").With("env", "prod").Info("done",
					slog.Group("req", "id", 7), "empty", "")
			},
			wantMessages: []string{`done app=demo http.env=prod http.req.id=7 http.empty=""`},
			wantLevels:   []Level{LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "branching with loggers stay isolated",
			log: func() {
				base := slog.With("app", "demo")
				first := base.WithGroup("a").With("x", 1)
				second := base.WithGroup("b").With("y", 2)
				first.Info("first")
				second.Info("second")
			},
			wantMessages: []string{"first app=demo a.x=1", "second app=demo b.y=2"},
			wantLevels:   []Level{LevelInfo, LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name:           "error attribute becomes the cause",
			log:            func() { slog.Error("failed", "err", cause, "id", 1) },
			wantMessages:   []string{"failed id=1"},
			wantLevels:     []Level{LevelError},
			wantLogger:     "go.codnect.io/logy",
			wantError:      cause,
			wantStackTrace: true,
		},
		{
			name: "log attrs and resolved values",
			log: func() {
				slog.LogAttrs(context.Background(), slog.LevelWarn, "attrs",
					slog.Int("n", 1), slog.Any("v", testValuer("resolved")), slog.Bool("ok", true))
			},
			wantMessages: []string{"attrs n=1 v=resolved ok=true"},
			wantLevels:   []Level{LevelWarn},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "text marshaler and bytes",
			log: func() {
				slog.Info("values", "id", testText{id: 1}, "body", []byte("a b"))
			},
			wantMessages: []string{`values id=text-1 body="a b"`},
			wantLevels:   []Level{LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "quoting",
			log: func() {
				slog.Info("q", "eq", "a=b", "quote", `say "hi"`, "tab", "a\tb", "nl", "x\ny")
			},
			wantMessages: []string{`q eq="a=b" quote="say \"hi\"" tab="a\tb" nl="x\ny"`},
			wantLevels:   []Level{LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "empty groups and empty attributes are dropped",
			log: func() {
				slog.Default().WithGroup("").Info("empty", slog.Group("g"), slog.Attr{}, "k", "v")
			},
			wantMessages: []string{"empty k=v"},
			wantLevels:   []Level{LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "inline group without a key",
			log: func() {
				slog.Info("inline", slog.Group("", "a", 1, "b", 2))
			},
			wantMessages: []string{"inline a=1 b=2"},
			wantLevels:   []Level{LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
		{
			name: "only the first error is the cause",
			log: func() {
				slog.Error("two errors", "first", cause, "second", errors.New("other"))
			},
			wantMessages:   []string{"two errors second=other"},
			wantLevels:     []Level{LevelError},
			wantLogger:     "go.codnect.io/logy",
			wantError:      cause,
			wantStackTrace: true,
		},
		{
			name:           "error with caller",
			includeCaller:  true,
			log:            func() { slog.Error("failed", "err", cause) },
			wantMessages:   []string{"failed"},
			wantLevels:     []Level{LevelError},
			wantLogger:     "go.codnect.io/logy",
			wantError:      cause,
			wantStackTrace: true,
		},
		{
			name:         "empty message with attributes has no leading space",
			log:          func() { slog.Info("", "a", 1, "b", "two") },
			wantMessages: []string{"a=1 b=two"},
			wantLevels:   []Level{LevelInfo},
			wantLogger:   "go.codnect.io/logy",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupTestLogger(t, LevelTrace, tc.includeCaller)
			useDefault(t)

			// when
			tc.log()

			// then
			assert.Equal(t, tc.wantMessages, handler.messages())
			for i, record := range handler.records {
				assert.Equal(t, tc.wantLevels[i], record.Level)
				assert.Equal(t, tc.wantLogger, record.Logger)
				assert.Equal(t, tc.wantError, record.Error)
				assert.Equal(t, tc.includeCaller, record.Caller.Defined())
				if tc.includeCaller {
					assert.Equal(t, "support_test.go", record.Caller.File())
				}
				if tc.wantStackTrace {
					assert.Contains(t, record.StackTrace, "support_test.go")
					assert.NotContains(t, record.StackTrace, "log/slog")
				}
			}
		})
	}
}

// testValuer is a slog.LogValuer that resolves to a string.
type testValuer string

func (v testValuer) LogValue() slog.Value {
	return slog.StringValue(string(v))
}

// testText implements encoding.TextMarshaler only.
type testText struct{ id int }

func (v testText) MarshalText() ([]byte, error) {
	return []byte("text-" + strconv.Itoa(v.id)), nil
}

// testStringer implements fmt.Stringer only.
type testStringer struct{ id int }

func (v *testStringer) String() string {
	return "stringer-" + strconv.Itoa(v.id)
}

func TestAttrValueText(t *testing.T) {
	testCases := []struct {
		name  string
		value slog.Value
		want  string
	}{
		{name: "string", value: slog.StringValue("abc"), want: "abc"},
		{name: "int", value: slog.IntValue(-3), want: "-3"},
		{name: "duration", value: slog.DurationValue(1500 * time.Millisecond), want: "1.5s"},
		{name: "text marshaler", value: slog.AnyValue(testText{id: 7}), want: "text-7"},
		{name: "stringer", value: slog.AnyValue(&testStringer{id: 8}), want: "stringer-8"},
		{name: "nil stringer", value: slog.AnyValue((*testStringer)(nil)), want: "<nil>"},
		{name: "bytes", value: slog.AnyValue([]byte("hi")), want: "hi"},
		{name: "struct", value: slog.AnyValue(struct{ A int }{A: 1}), want: "{1}"},
		{name: "nil", value: slog.AnyValue(nil), want: "<nil>"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			got := attrValueText(tc.value)

			// then
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSetDefault_SlogEnabled(t *testing.T) {
	testCases := []struct {
		name         string
		config       *Config
		setLevel     map[string]Level
		wantMaxLevel Level
		wantEnabled  map[slog.Level]bool
		wantMessages []string
	}{
		{
			name:         "root info rejects debug early",
			config:       &Config{Level: LevelInfo},
			wantMaxLevel: LevelInfo,
			wantEnabled:  map[slog.Level]bool{slog.LevelDebug: false, slog.LevelInfo: true},
			wantMessages: []string{"info", "warn"},
		},
		{
			name: "debug for the calling package",
			config: &Config{
				Level:   LevelInfo,
				Package: map[string]*PackageConfig{"go.codnect.io/logy": {Level: LevelDebug}},
			},
			wantMaxLevel: LevelDebug,
			wantEnabled:  map[slog.Level]bool{slog.LevelDebug - 1: false, slog.LevelDebug: true},
			wantMessages: []string{"debug", "info", "warn"},
		},
		{
			name: "debug for another package does not enable the caller",
			config: &Config{
				Level:   LevelInfo,
				Package: map[string]*PackageConfig{"logy-test/other": {Level: LevelTrace}},
			},
			wantMaxLevel: LevelTrace,
			wantEnabled:  map[slog.Level]bool{slog.LevelDebug: false, slog.LevelInfo: true},
			wantMessages: []string{"info", "warn"},
		},
		{
			name:         "quiet calling package",
			config:       &Config{Level: LevelWarn},
			wantMaxLevel: LevelWarn,
			wantEnabled:  map[slog.Level]bool{slog.LevelInfo: false, slog.LevelWarn: true},
			wantMessages: []string{"warn"},
		},
		{
			name:         "SetLevel raises the max level",
			config:       &Config{Level: LevelInfo},
			setLevel:     map[string]Level{"logy-test/raised": LevelTrace},
			wantMaxLevel: LevelTrace,
			wantEnabled:  map[slog.Level]bool{slog.LevelDebug: false, slog.LevelInfo: true},
			wantMessages: []string{"info", "warn"},
		},
		{
			name:         "SetLevel on the calling package",
			config:       &Config{Level: LevelInfo},
			setLevel:     map[string]Level{"go.codnect.io/logy": LevelDebug},
			wantMaxLevel: LevelDebug,
			wantEnabled:  map[slog.Level]bool{slog.LevelDebug: true},
			wantMessages: []string{"debug", "info", "warn"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupTestLogger(t, LevelTrace, false)
			require.NoError(t, LoadConfig(tc.config))
			for name, level := range tc.setLevel {
				require.NoError(t, Named(name).SetLevel(level))
			}
			useDefault(t)

			// when
			slog.Debug("debug")
			slog.Info("info")
			slog.Warn("warn")

			// then
			assert.Equal(t, tc.wantMaxLevel, Level(maxLevel.Load()))
			for level, want := range tc.wantEnabled {
				assert.Equal(t, want, slog.Default().Enabled(context.Background(), level), level.String())
			}
			assert.Equal(t, tc.wantMessages, handler.messages())
		})
	}
}

func TestLoadConfig_LowersMaxLevel(t *testing.T) {
	// given
	setupTestLogger(t, LevelTrace, false)
	require.Equal(t, LevelTrace, Level(maxLevel.Load()))

	// when
	err := LoadConfig(&Config{Level: LevelWarn})

	// then
	require.NoError(t, err)
	assert.Equal(t, LevelWarn, Level(maxLevel.Load()))
}

func TestSetDefault_NoHandlers(t *testing.T) {
	// given
	resetConfig(t)
	require.NoError(t, LoadConfig(&Config{Level: LevelTrace, Handlers: map[string]any{}}))
	useDefault(t)

	// when / then
	assert.NotPanics(t, func() {
		slog.Info("nowhere", "k", "v")
		log.Print("nowhere")
	})
}

func TestSlogLevel(t *testing.T) {
	testCases := []struct {
		level slog.Level
		want  Level
	}{
		{level: slog.LevelDebug - 4, want: LevelTrace},
		{level: slog.LevelDebug - 1, want: LevelTrace},
		{level: slog.LevelDebug, want: LevelDebug},
		{level: slog.LevelInfo - 1, want: LevelDebug},
		{level: slog.LevelInfo, want: LevelInfo},
		{level: slog.LevelWarn - 1, want: LevelInfo},
		{level: slog.LevelWarn, want: LevelWarn},
		{level: slog.LevelError - 1, want: LevelWarn},
		{level: slog.LevelError, want: LevelError},
		{level: slog.LevelError + 4, want: LevelError},
	}

	for _, tc := range testCases {
		t.Run(tc.level.String(), func(t *testing.T) {
			// when
			got := slogLevel(tc.level)

			// then
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestQuoteIfNeeded(t *testing.T) {
	testCases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "plain", value: "abc", want: "abc"},
		{name: "empty", value: "", want: `""`},
		{name: "space", value: "a b", want: `"a b"`},
		{name: "equals", value: "a=b", want: `"a=b"`},
		{name: "quote", value: `a"b`, want: `"a\"b"`},
		{name: "control", value: "a\x00b", want: `"a\x00b"`},
		{name: "unicode", value: "çğü", want: "çğü"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			got := quoteIfNeeded(tc.value)

			// then
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSetDefault_LogPackage(t *testing.T) {
	testCases := []struct {
		name         string
		packageLevel Level
		log          func()
		wantMessages []string
	}{
		{
			name:         "print",
			log:          func() { log.Print("hello") },
			wantMessages: []string{"hello"},
		},
		{
			name: "println and printf",
			log: func() {
				log.Println("a", "b")
				log.Printf("n=%d", 3)
			},
			wantMessages: []string{"a b", "n=3"},
		},
		{
			name: "standard logger methods",
			log: func() {
				log.Default().Print("method")
				log.Default().Printf("method %s", "printf")
				_ = log.Default().Output(2, "direct output")
			},
			wantMessages: []string{"method", "method printf", "direct output"},
		},
		{
			name: "prefix is kept",
			log: func() {
				log.SetPrefix("[app] ")
				defer log.SetPrefix("")
				log.Print("prefixed")
			},
			wantMessages: []string{"[app] prefixed"},
		},
		{
			name:         "multi-line message keeps inner newlines",
			log:          func() { log.Print("a\nb\n") },
			wantMessages: []string{"a\nb"},
		},
		{
			name:         "package level applies",
			packageLevel: LevelWarn,
			log:          func() { log.Print("dropped") },
			wantMessages: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := setupTestLogger(t, LevelTrace, true)
			if tc.packageLevel != 0 {
				require.NoError(t, LoadConfig(&Config{
					Level:         LevelTrace,
					IncludeCaller: true,
					Package: map[string]*PackageConfig{
						"go.codnect.io/logy": {Level: tc.packageLevel},
					},
				}))
			}
			useDefault(t)

			// when
			tc.log()

			// then
			assert.Equal(t, tc.wantMessages, handler.messages())
			for _, record := range handler.records {
				assert.Equal(t, LevelInfo, record.Level)
				assert.Equal(t, "go.codnect.io/logy", record.Logger)
				assert.Equal(t, "support_test.go", record.Caller.File())
			}
		})
	}
}

func TestSlogHandler_EdgeCases(t *testing.T) {
	t.Run("empty WithAttrs and WithGroup return receiver", func(t *testing.T) {
		h := &slogHandler{}
		assert.Same(t, h, h.WithAttrs(nil))
		assert.Same(t, h, h.WithAttrs([]slog.Attr{}))
		assert.Same(t, h, h.WithGroup(""))
	})

	t.Run("zero record time defaults to now", func(t *testing.T) {
		handler := setupTestLogger(t, LevelTrace, false)
		h := &slogHandler{}

		record := slog.NewRecord(time.Time{}, slog.LevelInfo, "zero-time", 0)
		require.NoError(t, h.Handle(context.Background(), record))

		require.Len(t, handler.records, 1)
		assert.False(t, handler.records[0].Time.IsZero())
		assert.Equal(t, "zero-time", handler.records[0].Message)
		assert.Equal(t, RootLoggerName, handler.records[0].Logger)
	})
}
