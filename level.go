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
	"strconv"
	"strings"
)

// Level is a logging severity.
type Level int

const (
	// LevelError reports failures that need attention.
	LevelError Level = iota + 1
	// LevelWarn reports unexpected situations that are not failures.
	LevelWarn
	// LevelInfo reports normal, noteworthy events.
	LevelInfo
	// LevelDebug reports detailed information useful for debugging.
	LevelDebug
	// LevelTrace reports the most fine-grained information.
	LevelTrace
)

var levelValues = map[string]Level{
	"ERROR": LevelError,
	"WARN":  LevelWarn,
	"INFO":  LevelInfo,
	"DEBUG": LevelDebug,
	"TRACE": LevelTrace,
}

// ParseLevel converts a level name such as "info" or "DEBUG" to a Level.
// Matching is case-insensitive and ignores surrounding whitespace.
func ParseLevel(s string) (Level, error) {
	name := strings.ToUpper(strings.TrimSpace(s))
	if level, ok := levelValues[name]; ok {
		return level, nil
	}

	return 0, fmt.Errorf("logy: unknown level %q", s)
}

// IsValid reports whether l is one of the defined levels.
func (l Level) IsValid() bool {
	return l >= LevelError && l <= LevelTrace
}

// String returns the upper-case name of the level, such as "INFO".
// Undefined values are rendered as "Level(n)".
func (l Level) String() string {
	switch l {
	case LevelError:
		return "ERROR"
	case LevelWarn:
		return "WARN"
	case LevelInfo:
		return "INFO"
	case LevelDebug:
		return "DEBUG"
	case LevelTrace:
		return "TRACE"
	default:
		return "Level(" + strconv.Itoa(int(l)) + ")"
	}
}

// MarshalText implements encoding.TextMarshaler, so levels are written as
// names in JSON and YAML. It fails for undefined levels.
func (l Level) MarshalText() ([]byte, error) {
	if !l.IsValid() {
		return nil, fmt.Errorf("logy: invalid level %d", int(l))
	}

	return []byte(l.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. It fails for unknown
// and empty names. A level that is left out of the input is not
// unmarshaled, so it stays zero and defaults can still be applied.
func (l *Level) UnmarshalText(text []byte) error {
	level, err := ParseLevel(string(text))
	if err != nil {
		return err
	}

	*l = level
	return nil
}
