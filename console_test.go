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
	"github.com/stretchr/testify/require"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTarget_IsValid(t *testing.T) {
	testCases := []struct {
		name       string
		target     Target
		wantResult bool
	}{
		{name: "stderr", target: TargetStderr, wantResult: true},
		{name: "stdout", target: TargetStdout, wantResult: true},
		{name: "discard", target: TargetDiscard, wantResult: true},
		{name: "zero", target: 0},
		{name: "out of range", target: TargetDiscard + 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.target.IsValid()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestTarget_String(t *testing.T) {
	testCases := []struct {
		name      string
		target    Target
		wantValue string
	}{
		{name: "stderr", target: TargetStderr, wantValue: "stderr"},
		{name: "stdout", target: TargetStdout, wantValue: "stdout"},
		{name: "discard", target: TargetDiscard, wantValue: "discard"},
		{name: "undefined", target: 9, wantValue: "Target(9)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			value := tc.target.String()

			// then
			assert.Equal(t, tc.wantValue, value)
		})
	}
}

func TestTarget_MarshalText(t *testing.T) {
	testCases := []struct {
		name      string
		target    Target
		wantValue string
		wantErr   bool
	}{
		{name: "stdout", target: TargetStdout, wantValue: "stdout"},
		{name: "discard", target: TargetDiscard, wantValue: "discard"},
		{name: "zero", target: 0, wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			value, err := tc.target.MarshalText()

			// then
			if tc.wantErr {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantValue, string(value))
		})
	}
}

func TestTarget_UnmarshalText(t *testing.T) {
	testCases := []struct {
		name       string
		text       string
		wantTarget Target
		wantErr    bool
	}{
		{name: "empty", text: "", wantTarget: 0},
		{name: "stderr", text: "stderr", wantTarget: TargetStderr},
		{name: "upper case with spaces", text: " STDOUT ", wantTarget: TargetStdout},
		{name: "discard", text: "Discard", wantTarget: TargetDiscard},
		{name: "unknown", text: "file", wantTarget: TargetStderr, wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			target := TargetStderr

			// when
			err := target.UnmarshalText([]byte(tc.text))

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.wantTarget, target)
		})
	}
}

func TestNewConsoleHandler(t *testing.T) {
	testCases := []struct {
		name      string
		options   ConsoleOptions
		wantPanic bool
	}{
		{name: "default options", options: DefaultConsoleOptions()},
		{name: "zero options", options: ConsoleOptions{}},
		{name: "invalid level", options: ConsoleOptions{Level: LevelTrace + 1}, wantPanic: true},
		{name: "invalid target", options: ConsoleOptions{Target: TargetDiscard + 1}, wantPanic: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			create := func() {
				NewConsoleHandler(tc.options)
			}

			// then
			if tc.wantPanic {
				assert.Panics(t, create)
			} else {
				assert.NotPanics(t, create)
			}
		})
	}
}

func TestConsoleHandler_Configure(t *testing.T) {
	testCases := []struct {
		name       string
		options    ConsoleOptions
		wantErr    bool
		wantLevel  Level
		wantWriter io.Writer
	}{
		{
			name:       "zero target and level use defaults",
			options:    ConsoleOptions{Enabled: true},
			wantLevel:  LevelInfo,
			wantWriter: os.Stdout,
		},
		{
			name:       "stderr",
			options:    ConsoleOptions{Enabled: true, Target: TargetStderr, Level: LevelDebug},
			wantLevel:  LevelDebug,
			wantWriter: os.Stderr,
		},
		{
			name:       "discard",
			options:    ConsoleOptions{Enabled: true, Target: TargetDiscard, Level: LevelError},
			wantLevel:  LevelError,
			wantWriter: io.Discard,
		},
		{
			name:       "invalid level keeps previous config",
			options:    ConsoleOptions{Enabled: true, Level: -1},
			wantErr:    true,
			wantLevel:  LevelWarn,
			wantWriter: os.Stderr,
		},
		{
			name:       "invalid target keeps previous config",
			options:    ConsoleOptions{Enabled: true, Target: 99},
			wantErr:    true,
			wantLevel:  LevelWarn,
			wantWriter: os.Stderr,
		},
		{
			name: "invalid JSON options keep previous config",
			options: ConsoleOptions{
				Enabled: true,
				JSON:    JSONOptions{Enabled: true, ExcludedKeys: []string{"missing"}},
			},
			wantErr:    true,
			wantLevel:  LevelWarn,
			wantWriter: os.Stderr,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := NewConsoleHandler(ConsoleOptions{
				Enabled: true,
				Target:  TargetStderr,
				Level:   LevelWarn,
			})

			// when
			err := handler.Configure(tc.options)

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			state := handler.state.Load()
			assert.Equal(t, tc.wantLevel, state.level)
			assert.Equal(t, tc.wantWriter, state.writer)
		})
	}
}

func TestConsoleHandler_IsLoggable(t *testing.T) {
	testCases := []struct {
		name       string
		options    ConsoleOptions
		level      Level
		wantResult bool
	}{
		{
			name:       "level within limit",
			options:    ConsoleOptions{Enabled: true, Level: LevelInfo},
			level:      LevelWarn,
			wantResult: true,
		},
		{
			name:       "level equal to limit",
			options:    ConsoleOptions{Enabled: true, Level: LevelInfo},
			level:      LevelInfo,
			wantResult: true,
		},
		{
			name:    "level above limit",
			options: ConsoleOptions{Enabled: true, Level: LevelInfo},
			level:   LevelDebug,
		},
		{
			name:    "disabled",
			options: ConsoleOptions{Enabled: false, Level: LevelTrace},
			level:   LevelError,
		},
		{
			name:    "invalid record level",
			options: ConsoleOptions{Enabled: true, Level: LevelTrace},
			level:   0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := NewConsoleHandler(tc.options)

			// when
			result := handler.IsLoggable(Record{Level: tc.level})

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestConsoleHandler_Handle(t *testing.T) {
	testCases := []struct {
		name       string
		options    ConsoleOptions
		level      Level
		wantOutput string
	}{
		{
			name:       "pattern output",
			options:    ConsoleOptions{Enabled: true, Format: "%p %s%n"},
			level:      LevelInfo,
			wantOutput: " INFO hello\n",
		},
		{
			name: "JSON output",
			options: ConsoleOptions{
				Enabled: true,
				JSON: JSONOptions{
					Enabled:      true,
					ExcludedKeys: []string{TimestampKey, LoggerKey, CallerKey},
				},
			},
			level:      LevelWarn,
			wantOutput: `{"level":"WARN","message":"hello"}` + "\n",
		},
		{
			name:    "level above limit",
			options: ConsoleOptions{Enabled: true, Format: "%s", Level: LevelInfo},
			level:   LevelDebug,
		},
		{
			name:    "disabled",
			options: ConsoleOptions{Enabled: false, Format: "%s"},
			level:   LevelError,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			t.Setenv(envNoColor, "")

			handler := NewConsoleHandler(tc.options)

			var output bytes.Buffer
			state := *handler.state.Load()
			state.writer = &output
			handler.state.Store(&state)

			record := testRecord()
			record.Level = tc.level

			// when
			err := handler.Handle(context.Background(), record)

			// then
			assert.NoError(t, err)
			assert.Equal(t, tc.wantOutput, output.String())
		})
	}
}

func TestConsoleRedirectDoesNotColor(t *testing.T) {
	setTestEnv(t, envForceColor, nil)
	t.Setenv(envTerm, "xterm-256color")
	file, err := os.CreateTemp(t.TempDir(), "output")
	require.NoError(t, err)
	defer file.Close()
	old := os.Stdout
	os.Stdout = file
	defer func() { os.Stdout = old }()
	opts := DefaultConsoleOptions()
	opts.Color = ColorAuto
	handler := NewConsoleHandler(opts)
	output, err := handler.state.Load().formatter.Format(context.Background(), Record{Level: LevelInfo, Message: "hello"})
	require.NoError(t, err)
	require.False(t, strings.Contains(string(output), "\x1b["))
}

func TestConsoleForcedColorOnStderr(t *testing.T) {
	t.Setenv(envForceColor, "1")
	setTestEnv(t, envNoColor, nil)
	opts := DefaultConsoleOptions()
	opts.Color = ColorAuto
	opts.Target = TargetStderr
	handler := NewConsoleHandler(opts)
	output, err := handler.state.Load().formatter.Format(context.Background(), Record{Level: LevelInfo, Message: "hello"})
	require.NoError(t, err)
	require.Contains(t, string(output), "\x1b[")
}

func TestConsoleColorModes(t *testing.T) {
	for _, tc := range []struct {
		name           string
		mode           ColorMode
		force, noColor bool
		want           bool
	}{
		{name: "auto redirected", mode: ColorAuto},
		{name: "always redirected", mode: ColorAlways, want: true},
		{name: "never", mode: ColorNever},
		{name: "auto env override", mode: ColorAuto, force: true, want: true},
		{name: "never beats force env", mode: ColorNever, force: true},
		{name: "no color beats always", mode: ColorAlways, noColor: true},
		{name: "no color beats force env", mode: ColorAuto, noColor: true, force: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setTestEnv(t, envForceColor, nil)
			setTestEnv(t, envNoColor, nil)
			if tc.force {
				t.Setenv(envForceColor, "1")
			}
			if tc.noColor {
				t.Setenv(envNoColor, "")
			}
			file, err := os.CreateTemp(t.TempDir(), "console")
			require.NoError(t, err)
			defer file.Close()
			previous := os.Stdout
			os.Stdout = file
			defer func() { os.Stdout = previous }()
			opts := DefaultConsoleOptions()
			opts.Color = tc.mode
			handler := NewConsoleHandler(opts)
			output, err := handler.state.Load().formatter.Format(context.Background(), Record{Level: LevelInfo, Message: "hello"})
			require.NoError(t, err)
			if tc.want {
				require.Contains(t, string(output), "\x1b[")
			} else {
				require.NotContains(t, string(output), "\x1b[")
			}
		})
	}
}

func TestConsoleJSONIgnoresAlwaysColor(t *testing.T) {
	opts := DefaultConsoleOptions()
	opts.Color = ColorAlways
	opts.JSON.Enabled = true
	handler := NewConsoleHandler(opts)
	output, err := handler.state.Load().formatter.Format(context.Background(), Record{Level: LevelInfo, Message: "hello"})
	require.NoError(t, err)
	require.NotContains(t, string(output), "\x1b[")
	require.True(t, json.Valid(output))
}

func TestTarget_ErrorPrefix(t *testing.T) {
	_, err := Target(99).MarshalText()
	require.ErrorContains(t, err, "logy:")

	var target Target
	err = target.UnmarshalText([]byte("invalid"))
	require.ErrorContains(t, err, "logy:")
}

func TestConsoleHandler_ConcurrentHandle(t *testing.T) {
	handler := NewConsoleHandler(ConsoleOptions{
		Enabled: true,
		Format:  "%s%n",
		Color:   ColorNever,
	})

	var output bytes.Buffer
	state := *handler.state.Load()
	state.writer = &output
	handler.state.Store(&state)

	const goroutines = 8
	const perGoroutine = 50
	line := strings.Repeat("x", 200)

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for range goroutines {
		go func() {
			defer wg.Done()
			for range perGoroutine {
				assert.NoError(t, handler.Handle(context.Background(), Record{
					Level:   LevelInfo,
					Message: line,
				}))
			}
		}()
	}
	wg.Wait()

	lines := strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	require.Len(t, lines, goroutines*perGoroutine)
	for _, got := range lines {
		assert.Equal(t, line, got)
	}
}
