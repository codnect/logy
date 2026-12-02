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

package glog

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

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
	// supportColor indicates whether ANSI colors are supported.
	supportColor = supportsColor()

	// wslOnce ensures WSL detection runs only once.
	wslOnce sync.Once

	// isWSL indicates whether the process is running under WSL.
	isWSL bool
)

// SupportsColor reports whether ANSI colors are supported.
func SupportsColor() bool {
	return supportColor
}

// String returns the ANSI color code.
func (c logColor) String() string {
	return strconv.Itoa(int(c))
}

// print appends value using the color.
func (c logColor) print(buf *buffer, value string) {
	c.start(buf)
	buf.AppendString(value)
	c.end(buf)
}

// start begins the ANSI color sequence.
func (c logColor) start(buf *buffer) {
	if !supportColor {
		return
	}

	buf.AppendString(ansiEscape)
	buf.AppendString(c.String())
	buf.AppendByte('m')
}

// end resets the ANSI color sequence.
func (c logColor) end(buf *buffer) {
	if supportColor {
		buf.AppendString(ansiReset)
	}
}

// supportsColor detects ANSI color support.
func supportsColor() bool {
	if forced, enabled := forceColor(); forced {
		return enabled
	}

	if _, exists := os.LookupEnv(envNoColor); exists {
		return false
	}

	if detectWSL() {
		return true
	}

	if os.Getenv(envTerminalEmulator) == jetBrainsTerminal {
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
