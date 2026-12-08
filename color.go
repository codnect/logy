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
	"fmt"
	"golang.org/x/term"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// ColorMode controls ANSI colors in console text output.
type ColorMode int

const (
	// ColorAuto detects support on the selected output stream.
	ColorAuto ColorMode = iota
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

// UnmarshalText decodes a case-insensitive color mode.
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

// logColor represents an ANSI foreground color.
type logColor int

const (
	// colorBlack represents the ANSI black foreground color.
	colorBlack logColor = iota + 30

	// colorRed represents the ANSI red foreground color.
	colorRed

	// colorGreen represents the ANSI green foreground color.
	colorGreen

	// colorYellow represents the ANSI yellow foreground color.
	colorYellow

	// colorBlue represents the ANSI blue foreground color.
	colorBlue

	// colorMagenta represents the ANSI magenta foreground color.
	colorMagenta

	// colorCyan represents the ANSI cyan foreground color.
	colorCyan

	// colorWhite represents the ANSI white foreground color.
	colorWhite

	// colorDefault represents the default ANSI foreground color.
	colorDefault logColor = 39
)

const (
	// ansiEscape starts an ANSI escape sequence.
	ansiEscape = "\x1b["

	// ansiReset resets ANSI formatting.
	ansiReset = "\x1b[0m"

	// ansiCyan is the precomputed ANSI escape sequence for cyan text.
	ansiCyan = ansiEscape + "36m"
)

const (
	// envForceColor forces color output when present.
	envForceColor = "FORCE_COLOR"

	// envNoColor disables color output when present.
	envNoColor = "NO_COLOR"

	// envTerm identifies the terminal type.
	envTerm = "TERM"

	// envColorTerm identifies terminal color capabilities.
	envColorTerm = "COLORTERM"

	// envTermProgram identifies the terminal application.
	envTermProgram = "TERM_PROGRAM"

	// envTerminalEmulator identifies the terminal emulator.
	envTerminalEmulator = "TERMINAL_EMULATOR"

	// envWSLDistroName identifies a Windows Subsystem for Linux distribution.
	envWSLDistroName = "WSL_DISTRO_NAME"

	// envWTSession identifies a Windows Terminal session.
	envWTSession = "WT_SESSION"

	// envANSICON indicates ANSI support provided by ANSICON.
	envANSICON = "ANSICON"

	// envConEmuANSI indicates ANSI support provided by ConEmu.
	envConEmuANSI = "ConEmuANSI"
)

const (
	// jetBrainsTerminal identifies the JetBrains terminal emulator.
	jetBrainsTerminal = "JetBrains-JediTerm"
)

var (
	// levelColors maps log levels to their default colors.
	levelColors = []logColor{
		colorDefault,
		colorRed,
		colorYellow,
		colorGreen,
		colorBlue,
		colorMagenta,
	}

	// levelColorEscapes maps log levels to their precomputed ANSI escape prefixes.
	levelColorEscapes = []string{
		ansiEscape + "39m",
		ansiEscape + "31m",
		ansiEscape + "33m",
		ansiEscape + "32m",
		ansiEscape + "34m",
		ansiEscape + "35m",
	}

	// colorTerms contains TERM values known to support ANSI colors.
	colorTerms = []string{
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
)

var (
	// wslOnce ensures WSL detection runs only once.
	wslOnce sync.Once

	// isWSL indicates whether the process is running under WSL.
	isWSL bool
)

// SupportsColor reports whether ANSI colors are supported on standard output.
func SupportsColor() bool {
	return supportsColor()
}

// String returns the ANSI color code.
func (c logColor) String() string {
	return strconv.Itoa(int(c))
}

// supportsColor detects ANSI color support.
func supportsColor() bool { return supportsColorFor(os.Stdout) }

// supportsColorFor checks the selected stream and terminal environment.
// NO_COLOR takes precedence over FORCE_COLOR and terminal capability hints.
func supportsColorFor(file *os.File) bool {
	if _, exists := os.LookupEnv(envNoColor); exists {
		return false
	}

	if forced, enabled := forceColor(); forced {
		return enabled
	}

	// The JetBrains terminal supports colors even where the output is not
	// detected as a terminal.
	if os.Getenv(envTerminalEmulator) == jetBrainsTerminal {
		return true
	}

	if file == nil || !term.IsTerminal(int(file.Fd())) {
		return false
	}

	if detectWSL() {
		return true
	}

	if supportsColorFromEnv() {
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

// detectWSL reports whether the process is running under WSL.
func detectWSL() bool {
	wslOnce.Do(func() {
		if os.Getenv(envWSLDistroName) != "" {
			isWSL = true
			return
		}

		data, err := os.ReadFile("/proc/version")
		if err != nil {
			return
		}

		isWSL = strings.Contains(
			strings.ToLower(string(data)),
			"microsoft",
		)
	})

	return isWSL
}

// supportsColorFromEnv checks terminal environment variables.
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
func supportsColorFromTerm(term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))

	if term == "" || term == "dumb" {
		return false
	}

	for _, value := range colorTerms {
		if strings.Contains(term, value) {
			return true
		}
	}

	return false
}
