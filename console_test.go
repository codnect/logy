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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type AnyFormatter struct {
	mock.Mock
}

func (m *AnyFormatter) Format(ctx context.Context, dst []byte, record Record) ([]byte, error) {
	args := m.Called(ctx, dst, record)
	if data, ok := args.Get(0).([]byte); ok {
		return data, args.Error(1)
	}
	return nil, args.Error(1)
}

type failingWriter struct {
	err error
}

func (w failingWriter) Write(p []byte) (int, error) {
	return 0, w.err
}

func TestTarget_IsValid(t *testing.T) {
	testCases := []struct {
		name       string
		target     Target
		wantResult bool
	}{
		{name: "zero", target: Target(0), wantResult: false},
		{name: "stderr", target: TargetStderr, wantResult: true},
		{name: "stdout", target: TargetStdout, wantResult: true},
		{name: "discard", target: TargetDiscard, wantResult: true},
		{name: "out of range", target: Target(99), wantResult: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.target.IsValid()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestTarget_String(t *testing.T) {
	testCases := []struct {
		name     string
		target   Target
		wantText string
	}{
		{name: "stderr", target: TargetStderr, wantText: "stderr"},
		{name: "stdout", target: TargetStdout, wantText: "stdout"},
		{name: "discard", target: TargetDiscard, wantText: "discard"},
		{name: "invalid", target: Target(99), wantText: "Target(99)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.target.String()

			// then
			assert.Equal(t, tc.wantText, result)
		})
	}
}

func TestTarget_MarshalText(t *testing.T) {
	testCases := []struct {
		name     string
		target   Target
		wantText string
		wantErr  error
	}{
		{name: "stderr", target: TargetStderr, wantText: "stderr"},
		{name: "stdout", target: TargetStdout, wantText: "stdout"},
		{name: "discard", target: TargetDiscard, wantText: "discard"},
		{name: "invalid", target: Target(99), wantErr: errors.New("logy: invalid target 99")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			data, err := tc.target.MarshalText()

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Nil(t, data)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantText, string(data))
		})
	}
}

func TestTarget_UnmarshalText(t *testing.T) {
	testCases := []struct {
		name       string
		input      string
		wantTarget Target
		wantErr    error
	}{
		{name: "empty", input: "", wantErr: errors.New(`logy: unknown target ""`)},
		{name: "stderr", input: "stderr", wantTarget: TargetStderr},
		{name: "stdout", input: "STDOUT", wantTarget: TargetStdout},
		{name: "discard with spaces", input: "  Discard  ", wantTarget: TargetDiscard},
		{name: "unknown", input: "file", wantErr: errors.New(`logy: unknown target "file"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			target := TargetStdout

			// when
			err := target.UnmarshalText([]byte(tc.input))

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Equal(t, TargetStdout, target)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantTarget, target)
		})
	}
}

func TestTarget_JSON(t *testing.T) {
	testCases := []struct {
		name       string
		input      string
		wantText   string
		wantTarget Target
	}{
		{
			name:       "stderr",
			input:      `"stderr"`,
			wantText:   `"stderr"`,
			wantTarget: TargetStderr,
		},
		{
			name:       "discard",
			input:      `"discard"`,
			wantText:   `"discard"`,
			wantTarget: TargetDiscard,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			var target Target

			// when
			err := json.Unmarshal([]byte(tc.input), &target)

			// then
			require.NoError(t, err)
			assert.Equal(t, tc.wantTarget, target)

			encoded, err := json.Marshal(target)
			require.NoError(t, err)
			assert.Equal(t, tc.wantText, string(encoded))
		})
	}
}

func TestDefaultConsoleOptions(t *testing.T) {
	// given

	// when
	opts := DefaultConsoleOptions()

	// then
	require.NotNil(t, opts)
	assert.True(t, opts.Enabled)
	assert.Equal(t, TargetStdout, opts.Target)
	assert.Equal(t, DefaultPatternFormat, opts.Format)
	assert.Equal(t, DefaultJSONOptions(), opts.JSON)
	assert.Equal(t, ColorAuto, opts.Color)
	assert.Equal(t, LevelTrace, opts.Level)
}

func TestNewConsoleHandler(t *testing.T) {
	testCases := []struct {
		name      string
		opts      ConsoleOptions
		wantPanic error
	}{
		{
			name: "default options",
			opts: *DefaultConsoleOptions(),
		},
		{
			name:      "invalid options panics",
			opts:      ConsoleOptions{Color: ColorMode(99)},
			wantPanic: errors.New("logy: failed to configure ConsoleHandler: invalid color mode 99"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					NewConsoleHandler(tc.opts)
				})
				return
			}

			// when
			handler := NewConsoleHandler(tc.opts)

			// then
			assert.NotNil(t, handler)
			assert.NotNil(t, handler.state.Load())
		})
	}
}

func TestConsoleHandler_Configure(t *testing.T) {
	testCases := []struct {
		name       string
		opts       ConsoleOptions
		wantErr    error
		wantLevel  Level
		wantWriter io.Writer
		wantLock   bool
		wantJSON   bool
	}{
		{
			name:       "zero level and target use defaults",
			opts:       ConsoleOptions{Enabled: true},
			wantLevel:  LevelInfo,
			wantWriter: os.Stdout,
			wantLock:   true,
		},
		{
			name:       "stderr target",
			opts:       ConsoleOptions{Enabled: true, Target: TargetStderr, Level: LevelWarn},
			wantLevel:  LevelWarn,
			wantWriter: os.Stderr,
			wantLock:   true,
		},
		{
			name:       "discard target disables lock",
			opts:       ConsoleOptions{Enabled: true, Target: TargetDiscard, Level: LevelDebug},
			wantLevel:  LevelDebug,
			wantWriter: io.Discard,
			wantLock:   false,
		},
		{
			name:       "json formatter enabled",
			opts:       ConsoleOptions{Enabled: true, Target: TargetDiscard, JSON: JSONOptions{Enabled: true}},
			wantLevel:  LevelInfo,
			wantWriter: io.Discard,
			wantLock:   false,
			wantJSON:   true,
		},
		{
			name:    "invalid color mode",
			opts:    ConsoleOptions{Color: ColorMode(99)},
			wantErr: errors.New("logy: invalid color mode 99"),
		},
		{
			name:    "invalid level",
			opts:    ConsoleOptions{Level: Level(99)},
			wantErr: errors.New("logy: invalid level 99"),
		},
		{
			name:    "invalid target",
			opts:    ConsoleOptions{Target: Target(99)},
			wantErr: errors.New("logy: invalid target 99"),
		},
		{
			name:    "invalid json options",
			opts:    ConsoleOptions{JSON: JSONOptions{Enabled: true, ExcludedKeys: []string{"unknown"}}},
			wantErr: errors.New(`logy: cannot exclude unknown JSON key "unknown"`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := NewConsoleHandler(*DefaultConsoleOptions())
			previous := handler.state.Load()

			// when
			err := handler.Configure(tc.opts)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Same(t, previous, handler.state.Load())
				return
			}

			require.NoError(t, err)
			state := handler.state.Load()
			assert.Equal(t, tc.wantLevel, state.level)
			assert.Equal(t, tc.wantWriter, state.writer)
			assert.Equal(t, tc.wantLock, state.lock)
			if tc.wantJSON {
				_, ok := state.formatter.(*JSONFormatter)
				assert.True(t, ok)
			} else {
				_, ok := state.formatter.(*PatternFormatter)
				assert.True(t, ok)
			}
		})
	}
}

func TestConsoleHandler_IsLoggable(t *testing.T) {
	testCases := []struct {
		name       string
		state      *consoleHandlerState
		record     Record
		wantResult bool
	}{
		{
			name:       "nil state",
			state:      nil,
			record:     Record{Level: LevelInfo},
			wantResult: false,
		},
		{
			name:       "disabled handler",
			state:      &consoleHandlerState{enabled: false, level: LevelTrace},
			record:     Record{Level: LevelInfo},
			wantResult: false,
		},
		{
			name:       "invalid record level",
			state:      &consoleHandlerState{enabled: true, level: LevelTrace},
			record:     Record{Level: Level(0)},
			wantResult: false,
		},
		{
			name:       "record above handler level",
			state:      &consoleHandlerState{enabled: true, level: LevelWarn},
			record:     Record{Level: LevelInfo},
			wantResult: false,
		},
		{
			name:       "record at handler level",
			state:      &consoleHandlerState{enabled: true, level: LevelInfo},
			record:     Record{Level: LevelInfo},
			wantResult: true,
		},
		{
			name:       "record below handler level",
			state:      &consoleHandlerState{enabled: true, level: LevelInfo},
			record:     Record{Level: LevelError},
			wantResult: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &ConsoleHandler{}
			handler.state.Store(tc.state)

			// when
			result := handler.IsLoggable(tc.record)

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestConsoleHandler_Handle(t *testing.T) {
	record := Record{
		Time:    time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Level:   LevelInfo,
		Message: "hello",
		Logger:  "go.codnect.io/anyproject",
	}

	testCases := []struct {
		name         string
		lock         bool
		enabled      bool
		level        Level
		writerErr    error
		preCondition func(formatter *AnyFormatter)
		wantOutput   string
		wantErr      error
	}{
		{
			name:    "disabled skips write",
			enabled: false,
			level:   LevelTrace,
		},
		{
			name:    "level above threshold skips write",
			enabled: true,
			level:   LevelError,
		},
		{
			name:    "writes with lock",
			lock:    true,
			enabled: true,
			level:   LevelInfo,
			preCondition: func(formatter *AnyFormatter) {
				formatter.On("Format", mock.Anything, mock.Anything, record).
					Return([]byte("INFO hello\n"), nil).Once()
			},
			wantOutput: "INFO hello\n",
		},
		{
			name:    "writes without lock",
			lock:    false,
			enabled: true,
			level:   LevelInfo,
			preCondition: func(formatter *AnyFormatter) {
				formatter.On("Format", mock.Anything, mock.Anything, record).
					Return([]byte("INFO hello\n"), nil).Once()
			},
			wantOutput: "INFO hello\n",
		},
		{
			name:    "formatter error",
			lock:    true,
			enabled: true,
			level:   LevelInfo,
			preCondition: func(formatter *AnyFormatter) {
				formatter.On("Format", mock.Anything, mock.Anything, record).
					Return(nil, errors.New("format boom")).Once()
			},
			wantErr: errors.New("logy: format console record: format boom"),
		},
		{
			name:      "writer error",
			lock:      true,
			enabled:   true,
			level:     LevelInfo,
			writerErr: errors.New("write boom"),
			preCondition: func(formatter *AnyFormatter) {
				formatter.On("Format", mock.Anything, mock.Anything, record).
					Return([]byte("INFO hello\n"), nil).Once()
			},
			wantErr: errors.New("logy: write boom"),
		},
		{
			name:      "unlocked writer error",
			lock:      false,
			enabled:   true,
			level:     LevelInfo,
			writerErr: errors.New("write boom"),
			preCondition: func(formatter *AnyFormatter) {
				formatter.On("Format", mock.Anything, mock.Anything, record).
					Return([]byte("INFO hello\n"), nil).Once()
			},
			wantErr: errors.New("logy: write boom"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			formatter := &AnyFormatter{}
			if tc.preCondition != nil {
				tc.preCondition(formatter)
			}

			var out bytes.Buffer
			var w io.Writer = &out
			if tc.writerErr != nil {
				w = failingWriter{err: tc.writerErr}
			}

			handler := &ConsoleHandler{}
			handler.state.Store(&consoleHandlerState{
				enabled:   tc.enabled,
				level:     tc.level,
				lock:      tc.lock,
				writer:    w,
				formatter: formatter,
			})

			// when
			err := handler.Handle(context.Background(), record)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.wantOutput, out.String())
			}
			formatter.AssertExpectations(t)
		})
	}
}

func TestConsoleHandler_ConcurrentHandle(t *testing.T) {
	// given
	var out bytes.Buffer
	handler := &ConsoleHandler{}
	handler.state.Store(&consoleHandlerState{
		enabled:   true,
		level:     LevelInfo,
		lock:      true,
		writer:    &out,
		formatter: NewPatternFormatter(PatternOptions{Pattern: "%s%n"}),
	})

	const workers = 10
	var wg sync.WaitGroup
	wg.Add(workers)

	// when
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			assert.NoError(t, handler.Handle(context.Background(), Record{
				Level:   LevelInfo,
				Message: "msg",
			}))
		}()
	}
	wg.Wait()

	// then
	assert.Equal(t, workers, bytes.Count(out.Bytes(), []byte("msg\n")))
}
