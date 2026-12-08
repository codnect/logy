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
	"encoding/json"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

// setTestEnv sets or, when value is nil, unsets an environment variable
// for the duration of the test.
func setTestEnv(t *testing.T, key string, value *string) {
	t.Helper()

	// t.Setenv restores the original value when the test ends.
	t.Setenv(key, "")

	if value == nil {
		assert.NoError(t, os.Unsetenv(key))
		return
	}

	assert.NoError(t, os.Setenv(key, *value))
}

func ptr(value string) *string {
	return &value
}

func TestLogColor_String(t *testing.T) {
	testCases := []struct {
		name      string
		color     logColor
		wantValue string
	}{
		{
			name:      "red",
			color:     colorRed,
			wantValue: "31",
		},
		{
			name:      "cyan",
			color:     colorCyan,
			wantValue: "36",
		},
		{
			name:      "default",
			color:     colorDefault,
			wantValue: "39",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			value := tc.color.String()

			// then
			assert.Equal(t, tc.wantValue, value)
		})
	}
}

func TestLevelColors(t *testing.T) {
	testCases := []struct {
		name      string
		level     Level
		wantColor logColor
	}{
		{name: "error", level: LevelError, wantColor: colorRed},
		{name: "warn", level: LevelWarn, wantColor: colorYellow},
		{name: "info", level: LevelInfo, wantColor: colorGreen},
		{name: "debug", level: LevelDebug, wantColor: colorBlue},
		{name: "trace", level: LevelTrace, wantColor: colorMagenta},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// then
			assert.Equal(t, tc.wantColor, levelColors[tc.level])
		})
	}
}

func TestForceColor(t *testing.T) {
	testCases := []struct {
		name        string
		value       *string
		wantForced  bool
		wantEnabled bool
	}{
		{name: "not set", value: nil},
		{name: "zero", value: ptr("0"), wantForced: true},
		{name: "false", value: ptr(" FALSE "), wantForced: true},
		{name: "one", value: ptr("1"), wantForced: true, wantEnabled: true},
		{name: "empty", value: ptr(""), wantForced: true, wantEnabled: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			setTestEnv(t, envForceColor, tc.value)

			// when
			forced, enabled := forceColor()

			// then
			assert.Equal(t, tc.wantForced, forced)
			assert.Equal(t, tc.wantEnabled, enabled)
		})
	}
}

func TestSupportsColor(t *testing.T) {
	testCases := []struct {
		name       string
		forceColor *string
		noColor    *string
		term       *string
		wantResult bool
		skipOnWSL  bool
	}{
		{
			name:       "forced on",
			forceColor: ptr("1"),
			wantResult: true,
		},
		{
			name:       "NO_COLOR beats FORCE_COLOR",
			forceColor: ptr("1"),
			noColor:    ptr(""),
			wantResult: false,
		},
		{
			name:       "forced off",
			forceColor: ptr("0"),
			term:       ptr("xterm-256color"),
			wantResult: false,
		},
		{
			name:       "NO_COLOR set",
			noColor:    ptr(""),
			term:       ptr("xterm-256color"),
			wantResult: false,
			skipOnWSL:  true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			if tc.skipOnWSL && detectWSL() {
				t.Skip("WSL always supports color")
			}

			setTestEnv(t, envForceColor, tc.forceColor)
			setTestEnv(t, envNoColor, tc.noColor)
			setTestEnv(t, envTerm, tc.term)

			// when
			result := SupportsColor()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestSupportsColorFromEnv(t *testing.T) {
	testCases := []struct {
		name        string
		colorTerm   *string
		termProgram *string
		wantResult  bool
	}{
		{name: "nothing set"},
		{name: "COLORTERM set", colorTerm: ptr("truecolor"), wantResult: true},
		{name: "iTerm", termProgram: ptr("iTerm.app"), wantResult: true},
		{name: "vscode", termProgram: ptr("vscode"), wantResult: true},
		{name: "unknown program", termProgram: ptr("unknown")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			setTestEnv(t, envColorTerm, tc.colorTerm)
			setTestEnv(t, envTermProgram, tc.termProgram)

			// when
			result := supportsColorFromEnv()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestSupportsColorOnWindows(t *testing.T) {
	testCases := []struct {
		name       string
		wtSession  *string
		ansicon    *string
		conEmu     *string
		wantResult bool
	}{
		{name: "nothing set"},
		{name: "Windows Terminal", wtSession: ptr("1"), wantResult: true},
		{name: "ANSICON", ansicon: ptr("1"), wantResult: true},
		{name: "ConEmu on", conEmu: ptr("ON"), wantResult: true},
		{name: "ConEmu off", conEmu: ptr("OFF")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			setTestEnv(t, envWTSession, tc.wtSession)
			setTestEnv(t, envANSICON, tc.ansicon)
			setTestEnv(t, envConEmuANSI, tc.conEmu)

			// when
			result := supportsColorOnWindows()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestSupportsColorFromTerm(t *testing.T) {
	testCases := []struct {
		name       string
		term       string
		wantResult bool
	}{
		{name: "empty", term: ""},
		{name: "dumb", term: "dumb"},
		{name: "xterm", term: "xterm-256color", wantResult: true},
		{name: "screen", term: "screen", wantResult: true},
		{name: "upper case with spaces", term: "  TMUX-256COLOR ", wantResult: true},
		{name: "unknown", term: "unknown"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := supportsColorFromTerm(tc.term)

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestColorModeConfiguration(t *testing.T) {
	for _, mode := range []ColorMode{ColorAuto, ColorAlways, ColorNever} {
		t.Run(mode.String(), func(t *testing.T) {
			opts := DefaultConsoleOptions()
			opts.Color = mode
			data, err := json.Marshal(opts)
			require.NoError(t, err)
			var decoded ConsoleOptions
			require.NoError(t, json.Unmarshal(data, &decoded))
			require.Equal(t, mode, decoded.Color)
			require.NoError(t, yaml.Unmarshal([]byte("color: "+mode.String()), &decoded))
			require.Equal(t, mode, decoded.Color)
		})
	}
	var opts ConsoleOptions
	require.Error(t, json.Unmarshal([]byte(`{"color":"invalid"}`), &opts))
	require.Error(t, yaml.Unmarshal([]byte("color: invalid"), &opts))
	handler := NewConsoleHandler(DefaultConsoleOptions())
	previous := handler.state.Load()
	require.Error(t, handler.Configure(ConsoleOptions{Color: ColorMode(99)}))
	require.Same(t, previous, handler.state.Load())
}
