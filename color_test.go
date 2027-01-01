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
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnsiColor_Escape(t *testing.T) {
	testCases := []struct {
		name       string
		color      ansiColor
		wantEscape string
	}{
		{name: "black", color: colorBlack, wantEscape: "\x1b[30m"},
		{name: "red", color: colorRed, wantEscape: "\x1b[31m"},
		{name: "green", color: colorGreen, wantEscape: "\x1b[32m"},
		{name: "yellow", color: colorYellow, wantEscape: "\x1b[33m"},
		{name: "blue", color: colorBlue, wantEscape: "\x1b[34m"},
		{name: "magenta", color: colorMagenta, wantEscape: "\x1b[35m"},
		{name: "cyan", color: colorCyan, wantEscape: "\x1b[36m"},
		{name: "white", color: colorWhite, wantEscape: "\x1b[37m"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.color.escape()

			// then
			assert.Equal(t, tc.wantEscape, result)
		})
	}
}

func TestAnsiColor_Wrap(t *testing.T) {
	testCases := []struct {
		name     string
		color    ansiColor
		text     string
		wantText string
	}{
		{name: "red", color: colorRed, text: "ERROR", wantText: "\x1b[31mERROR\x1b[0m"},
		{name: "green", color: colorGreen, text: "INFO", wantText: "\x1b[32mINFO\x1b[0m"},
		{name: "cyan", color: colorCyan, text: "logger", wantText: "\x1b[36mlogger\x1b[0m"},
		{name: "empty text", color: colorYellow, text: "", wantText: "\x1b[33m\x1b[0m"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.color.wrap(tc.text)

			// then
			assert.Equal(t, tc.wantText, result)
		})
	}
}

func TestColorMode_IsValid(t *testing.T) {
	testCases := []struct {
		name       string
		mode       ColorMode
		wantResult bool
	}{
		{name: "zero", mode: ColorMode(0), wantResult: false},
		{name: "auto", mode: ColorAuto, wantResult: true},
		{name: "always", mode: ColorAlways, wantResult: true},
		{name: "never", mode: ColorNever, wantResult: true},
		{name: "negative", mode: ColorMode(-1), wantResult: false},
		{name: "out of range", mode: ColorMode(99), wantResult: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.mode.IsValid()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestColorMode_String(t *testing.T) {
	testCases := []struct {
		name     string
		mode     ColorMode
		wantText string
	}{
		{name: "auto", mode: ColorAuto, wantText: "auto"},
		{name: "always", mode: ColorAlways, wantText: "always"},
		{name: "never", mode: ColorNever, wantText: "never"},
		{name: "zero", mode: ColorMode(0), wantText: "ColorMode(0)"},
		{name: "negative", mode: ColorMode(-1), wantText: "ColorMode(-1)"},
		{name: "out of range", mode: ColorMode(99), wantText: "ColorMode(99)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.mode.String()

			// then
			assert.Equal(t, tc.wantText, result)
		})
	}
}

func TestColorMode_MarshalText(t *testing.T) {
	testCases := []struct {
		name     string
		mode     ColorMode
		wantText string
		wantErr  error
	}{
		{name: "auto", mode: ColorAuto, wantText: "auto"},
		{name: "always", mode: ColorAlways, wantText: "always"},
		{name: "never", mode: ColorNever, wantText: "never"},
		{name: "zero", mode: ColorMode(0), wantErr: errors.New("logy: invalid color mode 0")},
		{name: "invalid", mode: ColorMode(99), wantErr: errors.New("logy: invalid color mode 99")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			data, err := tc.mode.MarshalText()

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

func TestColorMode_UnmarshalText(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		wantMode ColorMode
		wantErr  error
	}{
		{name: "auto", input: "auto", wantMode: ColorAuto},
		{name: "always", input: "always", wantMode: ColorAlways},
		{name: "never", input: "never", wantMode: ColorNever},
		{name: "case insensitive with spaces", input: "  ALWAYS  ", wantMode: ColorAlways},
		{name: "empty", input: "", wantErr: errors.New(`logy: unknown color mode ""`)},
		{name: "unknown", input: "invalid", wantErr: errors.New(`logy: unknown color mode "invalid"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			mode := ColorNever

			// when
			err := mode.UnmarshalText([]byte(tc.input))

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Equal(t, ColorNever, mode)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantMode, mode)
		})
	}
}

func TestColorMode_JSON(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		wantMode ColorMode
		wantErr  error
	}{
		{name: "auto", input: `"auto"`, wantMode: ColorAuto},
		{name: "always", input: `"always"`, wantMode: ColorAlways},
		{name: "never", input: `"never"`, wantMode: ColorNever},
		{name: "invalid", input: `"invalid"`, wantErr: errors.New(`logy: unknown color mode "invalid"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			var decoded ColorMode

			// when
			err := json.Unmarshal([]byte(tc.input), &decoded)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantMode, decoded)

			encoded, err := json.Marshal(decoded)
			assert.NoError(t, err)
			assert.Equal(t, tc.input, string(encoded))
		})
	}
}

func setColorTestEnv(t *testing.T, key string, value *string) {
	t.Helper()

	t.Setenv(key, "")
	if value == nil {
		require.NoError(t, os.Unsetenv(key))
		return
	}
	require.NoError(t, os.Setenv(key, *value))
}

func TestShouldUseColor(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	file, err := os.CreateTemp(t.TempDir(), "stream")
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	pipeR, pipeW, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = pipeR.Close()
		_ = pipeW.Close()
	})

	testCases := []struct {
		name       string
		mode       ColorMode
		stream     *os.File
		noColor    *string
		forceColor *string
		emulator   *string
		ideaDir    *string
		bundleID   *string
		wantResult bool
	}{
		{name: "nil stream disables color", mode: ColorAlways, stream: nil, wantResult: false},
		{name: "never disables color", mode: ColorNever, stream: file, wantResult: false},
		{name: "always enables color on non-tty", mode: ColorAlways, stream: file, wantResult: true},
		{name: "NO_COLOR beats ColorAlways", mode: ColorAlways, stream: file, noColor: strPtr(""), wantResult: false},
		{name: "NO_COLOR beats FORCE_COLOR", mode: ColorAuto, stream: file, noColor: strPtr("1"), forceColor: strPtr("1"), wantResult: false},
		{name: "FORCE_COLOR=1 enables ColorAuto", mode: ColorAuto, stream: file, forceColor: strPtr("1"), wantResult: true},
		{name: "FORCE_COLOR empty enables ColorAuto", mode: ColorAuto, stream: file, forceColor: strPtr(""), wantResult: true},
		{name: "FORCE_COLOR=0 disables ColorAuto", mode: ColorAuto, stream: file, forceColor: strPtr("0"), wantResult: false},
		{name: "FORCE_COLOR=false disables ColorAuto", mode: ColorAuto, stream: file, forceColor: strPtr(" FALSE "), wantResult: false},
		{name: "ColorAuto disables color on regular file even in JetBrains", mode: ColorAuto, stream: file, emulator: strPtr(jetBrainsTerminal), wantResult: false},
		{name: "ColorAuto enables color on pipe in JetBrains JediTerm", mode: ColorAuto, stream: pipeW, emulator: strPtr(jetBrainsTerminal), wantResult: true},
		{name: "ColorAuto enables color on pipe in JetBrains Run via IDEA_INITIAL_DIRECTORY", mode: ColorAuto, stream: pipeW, ideaDir: strPtr("/tmp"), wantResult: true},
		{name: "ColorAuto enables color on pipe in JetBrains Run via bundle ID", mode: ColorAuto, stream: pipeW, bundleID: strPtr("com.jetbrains.goland"), wantResult: true},
		{name: "ColorAuto disables color on plain pipe", mode: ColorAuto, stream: pipeW, wantResult: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			setColorTestEnv(t, envNoColor, tc.noColor)
			setColorTestEnv(t, envForceColor, tc.forceColor)
			setColorTestEnv(t, envTerminalEmulator, tc.emulator)
			setColorTestEnv(t, envIdeaInitialDir, tc.ideaDir)
			setColorTestEnv(t, envBundleID, tc.bundleID)

			// when
			got := shouldUseColor(tc.mode, tc.stream)

			// then
			assert.Equal(t, tc.wantResult, got)
		})
	}
}

func TestSupportsColorFor_NilStream(t *testing.T) {
	// given

	// when
	got := supportsColorFor(nil)

	// then
	assert.False(t, got)
}

func TestSupportsColorFromEnv(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	testCases := []struct {
		name        string
		colorTerm   *string
		termProgram *string
		wantResult  bool
	}{
		{name: "nothing set", wantResult: false},
		{name: "COLORTERM set", colorTerm: strPtr("truecolor"), wantResult: true},
		{name: "iTerm", termProgram: strPtr("iTerm.app"), wantResult: true},
		{name: "vscode", termProgram: strPtr("vscode"), wantResult: true},
		{name: "unknown program", termProgram: strPtr("unknown"), wantResult: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			setColorTestEnv(t, envColorTerm, tc.colorTerm)
			setColorTestEnv(t, envTermProgram, tc.termProgram)

			// when
			got := supportsColorFromEnv()

			// then
			assert.Equal(t, tc.wantResult, got)
		})
	}
}

func TestSupportsColorOnWindows(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	testCases := []struct {
		name       string
		wtSession  *string
		ansicon    *string
		conEmu     *string
		wantResult bool
	}{
		{name: "nothing set", wantResult: false},
		{name: "Windows Terminal", wtSession: strPtr("1"), wantResult: true},
		{name: "ANSICON", ansicon: strPtr("1"), wantResult: true},
		{name: "ConEmu on", conEmu: strPtr("ON"), wantResult: true},
		{name: "ConEmu off", conEmu: strPtr("OFF"), wantResult: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			setColorTestEnv(t, envWTSession, tc.wtSession)
			setColorTestEnv(t, envANSICON, tc.ansicon)
			setColorTestEnv(t, envConEmuANSI, tc.conEmu)

			// when
			got := supportsColorOnWindows()

			// then
			assert.Equal(t, tc.wantResult, got)
		})
	}
}

func TestSupportsColorFromTerm(t *testing.T) {
	testCases := []struct {
		name       string
		term       string
		wantResult bool
	}{
		{name: "empty", term: "", wantResult: false},
		{name: "dumb", term: "dumb", wantResult: false},
		{name: "xterm", term: "xterm-256color", wantResult: true},
		{name: "screen", term: "screen", wantResult: true},
		{name: "upper case with spaces", term: "  TMUX-256COLOR ", wantResult: true},
		{name: "unknown", term: "unknown", wantResult: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			got := supportsColorFromTerm(tc.term)

			// then
			assert.Equal(t, tc.wantResult, got)
		})
	}
}
