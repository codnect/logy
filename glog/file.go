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
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

const (
	DefaultLogFileName = "logy.log"
	DefaultLogFilePath = "./"
)

type FileOptions struct {
	Enabled  bool   `json:"enabled" yaml:"enabled"`
	FileName string `json:"file-name" yaml:"file-name"`
	FilePath string `json:"file-path" yaml:"file-path"`
	Format   string `json:"format" yaml:"format"`
	Level    Level  `json:"level" yaml:"level"`
}

func DefaultFileOptions() FileOptions {
	return FileOptions{
		Enabled:  true,
		FileName: DefaultLogFileName,
		FilePath: DefaultLogFilePath,
		Format:   "text",
		Level:    LevelTrace,
	}
}

// FileHandler writes records to a file.
// It is safe for concurrent use and supports runtime reconfiguration.
type FileHandler struct {
	opts      atomic.Pointer[FileOptions]
	file      *os.File
	formatter Formatter

	// mu serializes writes and protects the file lifecycle.
	mu sync.Mutex
}

// NewFileHandler creates a FileHandler. It returns nil if the options
// are invalid or the log file cannot be opened.
func NewFileHandler(opts FileOptions) *FileHandler {
	handler := &FileHandler{}

	if err := handler.Configure(opts); err != nil {
		return nil
	}

	return handler
}

// Configure validates and applies the given options.
func (f *FileHandler) Configure(opts FileOptions) error {
	if opts.Level == 0 {
		opts.Level = LevelTrace
	}

	if !opts.Level.IsValid() {
		return fmt.Errorf("glog: invalid level %d", int(opts.Level))
	}

	if opts.FileName == "" {
		opts.FileName = DefaultLogFileName
	}

	if opts.FilePath == "" {
		opts.FilePath = DefaultLogFilePath
	}

	if opts.Format == "" {
		opts.Format = FormatText
	}

	if opts.Pattern == "" {
		opts.Pattern = DefaultTextFormat
	}

	var formatter Formatter

	switch opts.Format {
	case FormatText:
		formatter = NewPatternFormatter(PatternOptions{
			Format: opts.Pattern,
			Color:  false,
		})
	case FormatJSON:
		formatter = NewJSONFormatter(opts.JSON)
	default:
		return fmt.Errorf("glog: invalid format %q", opts.Format)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	var file *os.File

	if opts.Enabled {
		path := filepath.Join(opts.FilePath, opts.FileName)

		if f.file != nil && f.file.Name() == path {
			file = f.file
		} else {
			if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
				return err
			}

			var err error

			file, err = os.OpenFile(
				path,
				os.O_CREATE|os.O_WRONLY|os.O_APPEND,
				0640,
			)
			if err != nil {
				return err
			}
		}
	}

	previous := f.file

	f.file = file
	f.formatter = formatter
	f.opts.Store(&opts)

	if previous != nil && previous != file {
		return previous.Close()
	}

	return nil
}

// IsLoggable reports whether the handler would write the record.
func (f *FileHandler) IsLoggable(record Record) bool {
	opts := f.opts.Load()

	return opts != nil &&
		opts.Enabled &&
		record.Level.IsValid() &&
		record.Level <= opts.Level
}

// Handle formats the record and appends it to the log file.
func (f *FileHandler) Handle(ctx context.Context, record Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.IsLoggable(record) || f.file == nil {
		return nil
	}

	buf := newBuffer()
	defer buf.Free()

	if appender, ok := f.formatter.(recordAppender); ok {
		appender.appendRecord(buf, record)
	} else {
		text, err := f.formatter.Format(ctx, record)
		if err != nil {
			return err
		}

		buf.Append(text)
	}

	_, err := f.file.Write(buf.Bytes())
	return err
}

// Sync flushes the log file's contents to persistent storage.
func (f *FileHandler) Sync() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.file == nil {
		return nil
	}

	return f.file.Sync()
}

// Close closes the log file and disables the handler.
// The handler can be reopened by calling Configure.
func (f *FileHandler) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.opts.Store(nil)

	if f.file == nil {
		return nil
	}

	file := f.file
	f.file = nil

	return file.Close()
}
