// Copyright 2025 Codnect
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
		return nil, fmt.Errorf("glog: invalid target %d", int(t))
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
		return fmt.Errorf("glog: unknown target %q", string(text))
	}

	return nil
}

// Output formats accepted by the Format option of the handlers.
const (
	// FormatText renders records with a PatternFormatter.
	FormatText = "text"
	// FormatJSON renders records with a JSONFormatter.
	FormatJSON = "json"
)

// ConsoleOptions configures a ConsoleHandler.
type ConsoleOptions struct {
	// Enabled turns the handler on or off.
	Enabled bool `json:"enabled" yaml:"enabled"`
	// Target is where records are written. Zero means TargetStdout.
	Target Target `json:"target" yaml:"target"`
	// Format is FormatText or FormatJSON. Empty means FormatText.
	Format string `json:"format" yaml:"format"`
	// Pattern is the text pattern, used when Format is FormatText.
	// Empty means DefaultTextFormat.
	Pattern string `json:"pattern" yaml:"pattern"`
	// JSON configures the JSON output, used when Format is FormatJSON.
	JSON JSONOptions `json:"json" yaml:"json"`
	// Color colors text output. It only takes effect when the target is a
	// terminal and the NO_COLOR environment variable is not set.
	Color bool `json:"color" yaml:"color"`
	// Level is the most verbose level the handler accepts. Zero means
	// LevelInfo.
	Level Level `json:"level" yaml:"level"`
}

// DefaultConsoleOptions returns options that log at info level to
// standard output as plain text.
func DefaultConsoleOptions() ConsoleOptions {
	return ConsoleOptions{
		Enabled: true,
		Target:  TargetStdout,
		Format:  FormatText,
		Pattern: DefaultTextFormat,
		JSON:    DefaultJSONOptions(),
		Color:   false,
		Level:   LevelInfo,
	}
}

// recordAppender is implemented by the formatters that can render a record
// straight into a buffer, which spares the copy Format has to make.
type recordAppender interface {
	appendRecord(buf *buffer, record Record)
}

// consoleState is an immutable snapshot of the handler's configuration.
// Configure replaces it as a whole, so logging never takes a lock to read it.
type consoleState struct {
	enabled   bool
	level     Level
	writer    io.Writer
	formatter Formatter
}

// ConsoleHandler writes records to standard output or standard error.
// It is safe for concurrent use and can be reconfigured while logging.
type ConsoleHandler struct {
	state atomic.Pointer[consoleState]

	// mu serializes writes so that records never interleave.
	mu sync.Mutex

	stdout io.Writer
	stderr io.Writer
}

// NewConsoleHandler creates a ConsoleHandler. It fails if opts are invalid.
func NewConsoleHandler(opts ConsoleOptions) *ConsoleHandler {
	return newConsoleHandler(opts)
}

func newConsoleHandler(opts ConsoleOptions) *ConsoleHandler {
	handler := &ConsoleHandler{}

	if err := handler.Configure(opts); err != nil {
		return nil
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

func (c *ConsoleHandler) newState(opts ConsoleOptions) (*consoleState, error) {
	level := opts.Level
	if level == 0 {
		level = LevelInfo
	}

	if !level.IsValid() {
		//	return nil, fmt.Errorf("%w: %d", ErrInvalidLevel, int(level))
	}

	target := opts.Target
	if target == 0 {
		target = TargetStdout
	}

	var writer io.Writer

	switch target {
	case TargetStdout:
		writer = os.Stdout
	case TargetStderr:
		writer = os.Stderr
	case TargetDiscard:
		writer = io.Discard
	default:
		return nil, fmt.Errorf("glog: invalid target %d", int(target))
	}

	var formmatter Formatter
	if opts.JSON.Enabled {
		formmatter = NewJSONFormatter(opts.JSON)
	} else {
		formmatter = NewPatternFormatter(PatternOptions{
			Format: opts.Format,
			Color:  opts.Color && supportsColor(),
		})
	}

	return &consoleState{
		enabled:   opts.Enabled && target != TargetDiscard,
		level:     level,
		writer:    writer,
		formatter: formmatter,
	}, nil
}

// IsLoggable reports whether the handler would write the record.
func (c *ConsoleHandler) IsLoggable(record Record) bool {
	state := c.state.Load()
	return state.enabled && record.Level.IsValid() && record.Level <= state.level
}

// Handle formats the record and writes it.
func (c *ConsoleHandler) Handle(ctx context.Context, record Record) error {
	state := c.state.Load()
	if !state.enabled {
		return nil
	}

	buf := newBuffer()
	defer buf.Free()

	state.formatter.Format(ctx, record)

	c.mu.Lock()
	defer c.mu.Unlock()

	_, err := state.writer.Write(buf.Bytes())
	return err
}
