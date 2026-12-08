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
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Target is the stream a ConsoleHandler writes to.
type Target int

const (
	// TargetStderr writes to standard error.
	TargetStderr Target = iota + 1
	// TargetStdout writes to standard output.
	TargetStdout
	// TargetDiscard drops every record.
	TargetDiscard
)

// IsValid reports whether t is one of the defined targets.
func (t Target) IsValid() bool {
	return t >= TargetStderr && t <= TargetDiscard
}

// String returns the lower-case name of the target, such as "stdout".
func (t Target) String() string {
	switch t {
	case TargetStderr:
		return "stderr"
	case TargetStdout:
		return "stdout"
	case TargetDiscard:
		return "discard"
	default:
		return "Target(" + strconv.Itoa(int(t)) + ")"
	}
}

// MarshalText implements encoding.TextMarshaler. It fails for undefined
// targets.
func (t Target) MarshalText() ([]byte, error) {
	if !t.IsValid() {
		return nil, fmt.Errorf("logy: invalid target %d", int(t))
	}

	return []byte(t.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. Matching is
// case-insensitive; an empty string leaves the target unset (zero).
func (t *Target) UnmarshalText(text []byte) error {
	name := strings.ToLower(strings.TrimSpace(string(text)))

	switch name {
	case "":
		*t = 0
	case "stderr":
		*t = TargetStderr
	case "stdout":
		*t = TargetStdout
	case "discard":
		*t = TargetDiscard
	default:
		return fmt.Errorf("logy: unknown target %q", string(text))
	}

	return nil
}

// ConsoleOptions configures a ConsoleHandler.
type ConsoleOptions struct {
	// Enabled turns the handler on or off.
	Enabled bool `json:"enabled" yaml:"enabled"`
	// Target is where records are written. Zero means TargetStdout.
	Target Target `json:"target" yaml:"target"`
	// Format is the text pattern used when JSON output is disabled.
	// An empty pattern uses DefaultPatternFormat.
	Format string `json:"format" yaml:"format"`
	// JSON configures the JSON output, used when JSON.Enabled is true.
	JSON JSONOptions `json:"json" yaml:"json"`
	// Color controls ANSI colors in text output. Zero means ColorAuto.
	// NO_COLOR disables colors in every mode. JSON output is never colored.
	Color ColorMode `json:"color" yaml:"color"`
	// Level is the most verbose level the handler accepts. Zero means
	// LevelInfo.
	Level Level `json:"level" yaml:"level"`
}

// DefaultConsoleOptions returns options that write every record the
// loggers let through to standard output as text, with colors when the
// target supports them. Loggers decide the level, so the handler does not
// filter further.
func DefaultConsoleOptions() ConsoleOptions {
	return ConsoleOptions{
		Enabled: true,
		Target:  TargetStdout,
		Format:  DefaultPatternFormat,
		JSON:    DefaultJSONOptions(),
		Color:   ColorAuto,
		Level:   LevelTrace,
	}
}

// consoleHandlerState is an immutable snapshot of the handler's configuration.
// Configure replaces it as a whole, so logging never takes a lock to read it.
type consoleHandlerState struct {
	enabled   bool
	level     Level
	lock      bool
	writer    io.Writer
	formatter Formatter
}

// ConsoleHandler writes records to standard output or standard error.
// It is safe for concurrent use and can be reconfigured while logging.
type ConsoleHandler struct {
	state atomic.Pointer[consoleHandlerState]
	mu    sync.Mutex
}

// NewConsoleHandler creates a ConsoleHandler. It fails if opts are invalid.
func NewConsoleHandler(opts ConsoleOptions) *ConsoleHandler {
	handler := &ConsoleHandler{}

	if err := handler.Configure(opts); err != nil {
		panic("failed to configure ConsoleHandler: " + err.Error())
	}

	return handler
}

// Configure applies opts. On error the previous configuration stays in
// effect.
func (c *ConsoleHandler) Configure(opts ConsoleOptions) error {
	state, err := c.newState(opts)
	if err != nil {
		return err
	}

	c.state.Store(state)
	return nil
}

// newState validates options and builds a new immutable console state.
func (c *ConsoleHandler) newState(opts ConsoleOptions) (*consoleHandlerState, error) {
	if !opts.Color.IsValid() {
		return nil, fmt.Errorf("logy: invalid color mode %d", opts.Color)
	}
	state := &consoleHandlerState{
		enabled: opts.Enabled,
	}

	if opts.Level == 0 {
		state.level = LevelInfo
	} else if !opts.Level.IsValid() {
		return nil, fmt.Errorf("invalid level %d", int(opts.Level))
	} else {
		state.level = opts.Level
	}

	target := opts.Target
	if target == 0 {
		target = TargetStdout
	}

	switch target {
	case TargetStdout:
		state.writer = os.Stdout
		state.lock = true
	case TargetStderr:
		state.writer = os.Stderr
		state.lock = true
	case TargetDiscard:
		state.writer = io.Discard
		state.lock = false
	default:
		return nil, fmt.Errorf("invalid target %d", int(opts.Target))
	}

	if opts.JSON.Enabled {
		formatter, err := NewJSONFormatter(opts.JSON)

		if err != nil {
			return nil, err
		}

		state.formatter = formatter
	} else {
		state.formatter = NewPatternFormatter(PatternOptions{
			Pattern: opts.Format,
			Color:   consoleSupportsColor(state.writer, opts.Color),
		})
	}

	return state, nil
}

// IsLoggable reports whether the handler would write the record.
func (c *ConsoleHandler) IsLoggable(record Record) bool {
	state := c.state.Load()
	return state != nil && state.enabled && record.Level.IsValid() && record.Level <= state.level
}

// Handle formats the record and writes it.
func (c *ConsoleHandler) Handle(ctx context.Context, record Record) error {
	state := c.state.Load()
	if state == nil || !state.enabled || !record.Level.IsValid() || record.Level > state.level {
		return nil
	}

	if bf, ok := state.formatter.(bufferFormatter); ok {
		buf := newBuffer()
		defer buf.Free()

		bf.appendRecord(ctx, buf, record)

		if !state.lock {
			_, err := state.writer.Write(buf.Bytes())
			return err
		}

		c.mu.Lock()
		_, err := state.writer.Write(buf.Bytes())
		c.mu.Unlock()
		return err
	}

	output, err := state.formatter.Format(ctx, record)
	if err != nil {
		return fmt.Errorf("format console error: %w", err)
	}

	if !state.lock {
		_, err = state.writer.Write(output)
		return err
	}

	c.mu.Lock()
	_, err = state.writer.Write(output)
	c.mu.Unlock()
	return err
}

// consoleSupportsColor resolves the configured color mode for writer.
// NO_COLOR disables every mode; automatic detection applies only in ColorAuto.
func consoleSupportsColor(writer io.Writer, mode ColorMode) bool {
	if _, exists := os.LookupEnv(envNoColor); exists {
		return false
	}
	if mode == ColorNever {
		return false
	}
	if mode == ColorAlways {
		return true
	}
	file, ok := writer.(*os.File)
	return ok && supportsColorFor(file)
}
