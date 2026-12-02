package glog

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

// IsValid reports whether l is one of the defined levels.
func (l *Level) IsValid() bool {
	return l != nil && *l >= LevelError && *l <= LevelTrace
}

// String returns the upper-case name of the level, such as "INFO".
// Undefined values are rendered as "Level(n)".
func (l *Level) String() string {
	if l == nil {
		return "unknown level"
	}
	switch *l {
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
		return "unknown level " + strconv.Itoa(int(*l))
	}
}

// ParseLevel converts a level name such as "info" or "DEBUG" to a Level.
// Matching is case-insensitive and ignores surrounding whitespace.
func ParseLevel(s string) (Level, error) {
	name := strings.ToUpper(strings.TrimSpace(s))
	if level, ok := levelValues[name]; ok {
		return level, nil
	}

	return 0, fmt.Errorf("unknown level %q", s)
}

// MarshalText implements encoding.TextMarshaler, so levels are written as
// names in JSON and YAML. It fails for undefined levels.
func (l *Level) MarshalText() ([]byte, error) {
	if !l.IsValid() {
		if l == nil {
			return nil, fmt.Errorf("invalid nil level")
		}

		return nil, fmt.Errorf("invalid level %d", int(*l))
	}

	return []byte(l.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. An empty string
// leaves the level unset (zero), so defaults can still be applied.
func (l *Level) UnmarshalText(text []byte) error {
	level, err := ParseLevel(string(text))
	if err != nil {
		return err
	}

	*l = level
	return nil
}
