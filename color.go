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
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// ansiColor represents an ANSI SGR foreground color code.
type ansiColor uint8

const (
	colorBlack ansiColor = iota + 30
	colorRed
	colorGreen
	colorYellow
	colorBlue
	colorMagenta
	colorCyan
	colorWhite
)

const (
	ansiReset = "\x1b[0m"

	envForceColor       = "FORCE_COLOR"
	envNoColor          = "NO_COLOR"
	envTerm             = "TERM"
	envColorTerm        = "COLORTERM"
	envTermProgram      = "TERM_PROGRAM"
	envTerminalEmulator = "TERMINAL_EMULATOR"
	envIdeaInitialDir   = "IDEA_INITIAL_DIRECTORY"
	envBundleID         = "__CFBundleIdentifier"
	envWSLDistroName    = "WSL_DISTRO_NAME"
	envWTSession        = "WT_SESSION"
	envANSICON          = "ANSICON"
	envConEmuANSI       = "ConEmuANSI"

	jetBrainsTerminal     = "JetBrains-JediTerm"
	jetBrainsBundlePrefix = "com.jetbrains."
)

var colorTerms = []string{
	"xterm",
	"screen",
	"tmux",
	"ansi",
	"cygwin",
	"linux",
	"vt100",
	"vt220",
	"rxvt",
	"color",
}

// escape returns the ANSI escape sequence that starts foreground color c.
func (c ansiColor) escape() string {
	return fmt.Sprintf("\x1b[%dm", uint8(c))
}

// wrap surrounds s with the ANSI escape sequence for color c and a reset code.
func (c ansiColor) wrap(s string) string {
	return fmt.Sprintf("\x1b[%dm%s%s", uint8(c), s, ansiReset)
}

// ColorMode controls ANSI colors in console text output.
type ColorMode int

const (
	// ColorAuto detects support on the selected output stream.
	ColorAuto ColorMode = iota + 1
	// ColorAlways enables colors even for redirected output or IDE consoles.
	ColorAlways
	// ColorNever disables colors.
	ColorNever
)

// IsValid reports whether m is a supported color mode.
func (m ColorMode) IsValid() bool { return m >= ColorAuto && m <= ColorNever }

// String returns auto, always, or never, or ColorMode(n) for an invalid mode.
func (m ColorMode) String() string {
	switch m {
	case ColorAuto:
		return "auto"
	case ColorAlways:
		return "always"
	case ColorNever:
		return "never"
	default:
		return "ColorMode(" + strconv.Itoa(int(m)) + ")"
	}
}

// MarshalText encodes m as auto, always or never.
func (m ColorMode) MarshalText() ([]byte, error) {
	if !m.IsValid() {
		return nil, fmt.Errorf("logy: invalid color mode %d", m)
	}
	return []byte(m.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. Matching is
// case-insensitive; it fails for unknown and empty names. A color mode
// left out of the input stays zero so defaults can still be applied.
func (m *ColorMode) UnmarshalText(text []byte) error {
	var mode ColorMode
	switch strings.ToLower(strings.TrimSpace(string(text))) {
	case "auto":
		mode = ColorAuto
	case "always":
		mode = ColorAlways
	case "never":
		mode = ColorNever
	default:
		return fmt.Errorf("logy: unknown color mode %q", text)
	}
	*m = mode
	return nil
}

// shouldUseColor reports whether ANSI colors should be enabled for mode on stream.
// NO_COLOR disables colors in every mode.
func shouldUseColor(mode ColorMode, stream *os.File) bool {
	if stream == nil || mode == ColorNever {
		return false
	}

	if _, disabled := os.LookupEnv(envNoColor); disabled {
		return false
	}

	if mode == ColorAlways {
		return true
	}

	return supportsColorFor(stream)
}

// supportsColorFor checks the selected stream and terminal environment.
// NO_COLOR takes precedence over FORCE_COLOR and terminal capability hints.
func supportsColorFor(stream *os.File) bool {
	if stream == nil {
		return false
	}

	if _, disabled := os.LookupEnv(envNoColor); disabled {
		return false
	}

	if forced, enabled := forceColor(); forced {
		return enabled
	}

	info, err := stream.Stat()
	if err != nil {
		return false
	}

	// Never emit ANSI escapes when output is redirected to a regular file.
	if info.Mode().IsRegular() {
		return false
	}

	// JetBrains Run/Terminal consoles render ANSI colors even when stdout is a pipe.
	if isJetBrainsIDE() {
		return true
	}

	if info.Mode()&os.ModeCharDevice == 0 {
		return false
	}

	if detectWSL() || supportsColorFromEnv() {
		return true
	}

	if runtime.GOOS == "windows" {
		return supportsColorOnWindows()
	}

	return supportsColorFromTerm(os.Getenv(envTerm))
}

// forceColor returns an explicit FORCE_COLOR setting.
func forceColor() (forced bool, enabled bool) {
	value, exists := os.LookupEnv(envForceColor)
	if !exists {
		return false, false
	}

	switch strings.ToLower(strings.TrimSpace(value)) {
	case "0", "false":
		return true, false
	default:
		return true, true
	}
}

// isJetBrainsIDE reports whether the process runs under a JetBrains terminal
// or Run console (GoLand, IntelliJ IDEA, etc.).
func isJetBrainsIDE() bool {
	if os.Getenv(envTerminalEmulator) == jetBrainsTerminal {
		return true
	}

	if os.Getenv(envIdeaInitialDir) != "" {
		return true
	}

	return strings.HasPrefix(strings.ToLower(os.Getenv(envBundleID)), jetBrainsBundlePrefix)
}

// detectWSL reports whether the process is running under Windows Subsystem for Linux.
func detectWSL() bool {
	if runtime.GOOS != "linux" {
		return false
	}

	if os.Getenv(envWSLDistroName) != "" {
		return true
	}

	data, err := os.ReadFile("/proc/version")
	if err != nil {
		return false
	}

	return strings.Contains(strings.ToLower(string(data)), "microsoft")
}

// supportsColorFromEnv checks terminal capability environment variables.
func supportsColorFromEnv() bool {
	if os.Getenv(envColorTerm) != "" {
		return true
	}

	switch os.Getenv(envTermProgram) {
	case "Apple_Terminal",
		"iTerm.app",
		"Hyper",
		"Terminus",
		"WezTerm",
		"vscode":
		return true
	default:
		return false
	}
}

// supportsColorOnWindows checks ANSI-capable Windows terminals.
func supportsColorOnWindows() bool {
	if os.Getenv(envWTSession) != "" {
		return true
	}

	if os.Getenv(envANSICON) != "" {
		return true
	}

	return os.Getenv(envConEmuANSI) == "ON"
}

// supportsColorFromTerm checks known ANSI-capable TERM values.
func supportsColorFromTerm(termVal string) bool {
	termVal = strings.ToLower(strings.TrimSpace(termVal))
	if termVal == "" || termVal == "dumb" {
		return false
	}

	for _, value := range colorTerms {
		if strings.Contains(termVal, value) {
			return true
		}
	}

	return false
}
