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
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultLogFileName is the file name used when FileOptions.FileName is empty.
	DefaultLogFileName = "logy.log"

	// DefaultLogFilePath is the directory used when FileOptions.FilePath is empty.
	DefaultLogFilePath = "./"

	// DefaultMaxFileSize is the rotation size used when Rotation.MaxFileSize is empty.
	DefaultMaxFileSize = "10MB"
)

// FileOptions configures a FileHandler.
type FileOptions struct {
	// Enabled turns the handler on or off. A disabled handler does not
	// create or hold a file.
	Enabled bool `json:"enabled" yaml:"enabled"`

	// FileName is the name of the log file. Empty means DefaultLogFileName.
	FileName string `json:"file-name" yaml:"file-name"`

	// FilePath is the directory of the log file. It is created if missing.
	// Empty means DefaultLogFilePath.
	FilePath string `json:"file-path" yaml:"file-path"`

	// Format is the pattern used for text output.
	Format string `json:"format" yaml:"format"`

	// Level is the most verbose level the handler accepts.
	// Zero means LevelInfo.
	Level Level `json:"level" yaml:"level"`

	// Rotation configures size-based and time-based rotation.
	Rotation Rotation `json:"rotation" yaml:"rotation"`

	// JSON configures the JSON output, used when JSON.Enabled is true.
	JSON JSONOptions `json:"json" yaml:"json"`
}

// Rotation configures size-based and time-based rotation of log files.
type Rotation struct {
	// Enabled turns rotation on or off.
	Enabled bool `json:"enabled" yaml:"enabled"`

	// MaxFileSize is the size limit, such as "512KB", "10MB" or "1GB".
	// Empty means DefaultMaxFileSize. Zero disables size-based rotation.
	MaxFileSize string `json:"max-file-size" yaml:"max-file-size"`

	// MaxBackupIndex is the number of size-based backups to keep
	// within each rotation period. Zero keeps no size-based backups.
	MaxBackupIndex int `json:"max-backup-index" yaml:"max-backup-index"`

	// FileSuffix is a Go time layout appended to rotated file names.
	// Rotation occurs when the formatted suffix changes.
	// Empty disables time-based rotation.
	FileSuffix string `json:"file-suffix" yaml:"file-suffix"`

	// RotateOnStart rotates an existing non-empty log file when
	// the handler first opens a file.
	RotateOnStart bool `json:"rotate-on-start" yaml:"rotate-on-start"`
}

// DefaultFileOptions returns options that log at trace level to
// DefaultLogFileName as plain text. The handler is disabled by default
// so that importing the package does not create a file.
func DefaultFileOptions() FileOptions {
	return FileOptions{
		Enabled:  false,
		FileName: DefaultLogFileName,
		FilePath: DefaultLogFilePath,
		Format:   DefaultPatternFormat,
		JSON:     DefaultJSONOptions(),
		Level:    LevelTrace,
	}
}

// fileHandlerState is an immutable snapshot of the handler's configuration.
// Configure replaces it as a whole, allowing logging to read it without
// acquiring a lock.
type fileHandlerState struct {
	enabled   bool
	level     Level
	formatter Formatter
}

// FileHandler writes records to a file and optionally rotates it by size
// or time. It is safe for concurrent use and can be reconfigured while
// logging.
//
// A log file and its backups must not be managed by multiple handlers
// or external rotation processes at the same time.
type FileHandler struct {
	state atomic.Pointer[fileHandlerState]

	// mu serializes configuration changes, file operations and rotation.
	mu sync.Mutex

	path string
	file *os.File
	size int64

	// maxSize is the size limit. Zero disables size-based rotation.
	maxSize int64

	// backups is the maximum number of size-based backups.
	backups int

	// suffix is the time layout used for rotated file names.
	suffix string

	// currentSuffix identifies the active rotation period.
	currentSuffix string

	// opened reports whether the handler has successfully opened a file.
	opened bool
}

// NewFileHandler creates a FileHandler. It panics if opts are invalid
// or the log file cannot be opened.
func NewFileHandler(opts FileOptions) *FileHandler {
	handler := &FileHandler{}

	if err := handler.Configure(opts); err != nil {
		panic("failed to configure FileHandler: " + err.Error())
	}

	return handler
}

// Configure applies opts. If validation fails or a new file cannot
// be opened, the previous configuration remains active.
//
// Disabling the handler closes its current file. Rotation may modify
// existing backup files before an error is returned.
func (f *FileHandler) Configure(opts FileOptions) error {
	state, err := f.newState(opts)
	if err != nil {
		return err
	}

	var (
		maxSize       int64
		backups       int
		suffix        string
		rotateOnStart bool
	)

	if opts.Rotation.Enabled {
		maxSize, err = parseFileSize(opts.Rotation.MaxFileSize)
		if err != nil {
			return err
		}

		backups = opts.Rotation.MaxBackupIndex
		if backups < 0 {
			return fmt.Errorf(
				"invalid max backup index %d",
				backups,
			)
		}

		suffix = opts.Rotation.FileSuffix

		if err := validateFileSuffix(
			time.Now().Format(suffix),
		); err != nil {
			return err
		}

		rotateOnStart = opts.Rotation.RotateOnStart
	}

	if !opts.Enabled {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.state.Store(state)

		return f.closeFile()
	}

	name := opts.FileName
	if name == "" {
		name = DefaultLogFileName
	}

	dir := opts.FilePath
	if dir == "" {
		dir = DefaultLogFilePath
	}

	path, err := filepath.Abs(filepath.Join(dir, name))
	if err != nil {
		return fmt.Errorf("resolve log file path: %w", err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	err = f.openFile(
		path,
		suffix,
		backups,
		rotateOnStart,
	)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}

	f.maxSize = maxSize
	f.backups = backups
	f.suffix = suffix

	f.state.Store(state)

	return nil
}

// newState validates options and builds a new immutable file state.
func (f *FileHandler) newState(opts FileOptions) (*fileHandlerState, error) {
	state := &fileHandlerState{
		enabled: opts.Enabled,
	}

	if opts.Level == 0 {
		state.level = LevelInfo
	} else if !opts.Level.IsValid() {
		return nil, fmt.Errorf("invalid level %d", int(opts.Level))
	} else {
		state.level = opts.Level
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
		})
	}

	return state, nil
}

// IsLoggable reports whether the handler would write the record.
func (f *FileHandler) IsLoggable(record Record) bool {
	state := f.state.Load()

	return state != nil &&
		state.enabled &&
		record.Level.IsValid() &&
		record.Level <= state.level
}

// Handle formats the record and appends it to the log file.
// Records already being formatted may use the previous formatter
// and be written to the new file when reconfigured concurrently.
func (f *FileHandler) Handle(ctx context.Context, record Record) error {
	state := f.state.Load()

	if state == nil ||
		!state.enabled ||
		!record.Level.IsValid() ||
		record.Level > state.level {
		return nil
	}

	var output []byte
	if bf, ok := state.formatter.(bufferFormatter); ok {
		buf := newBuffer()
		defer buf.Free()

		bf.appendRecord(ctx, buf, record)
		output = buf.Bytes()
	} else {
		var err error
		output, err = state.formatter.Format(ctx, record)
		if err != nil {
			return fmt.Errorf("format file error: %w", err)
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	// The handler may have been disabled or closed during formatting.
	state = f.state.Load()

	if state == nil ||
		!state.enabled ||
		record.Level > state.level {
		return nil
	}

	return f.write(output)
}

// Close disables the handler and closes the current log file.
// Configure can be called to enable the handler again.
func (f *FileHandler) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.state.Store(nil)

	return f.closeFile()
}

// openFile points the handler at path. If the same file is already open,
// it remains in use. The caller must hold mu.
func (f *FileHandler) openFile(path string, suffix string, backups int, rotateOnStart bool) error {
	if f.path == path && f.file != nil {
		// Changing the suffix does not require reopening the file.
		if f.suffix != suffix {
			info, err := f.file.Stat()
			if err != nil {
				return err
			}

			currentSuffix := fileSuffix(info, suffix, time.Now())

			if err := validateFileSuffix(currentSuffix); err != nil {
				return err
			}

			f.currentSuffix = currentSuffix
		}

		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	now := time.Now()

	file, info, err := openLogFile(path)
	if err != nil {
		return err
	}

	currentSuffix := fileSuffix(info, suffix, now)

	if err := validateFileSuffix(currentSuffix); err != nil {
		_ = file.Close()
		return err
	}

	// Rotate an existing non-empty file only on the first open.
	if rotateOnStart && !f.opened && info.Size() > 0 {
		if err := file.Close(); err != nil {
			return err
		}

		if suffix != "" && currentSuffix != now.Format(suffix) {
			err = archivePeriod(path, currentSuffix, backups)
		} else {
			err = shiftBackups(path, currentSuffix, backups)
		}

		if err != nil {
			return err
		}

		file, info, err = openLogFile(path)
		if err != nil {
			return err
		}

		currentSuffix = fileSuffix(info, suffix, now)

		if err := validateFileSuffix(currentSuffix); err != nil {
			_ = file.Close()
			return err
		}
	}

	// Keep the previous file open until the new file has been
	// successfully opened.
	if f.file != nil {
		_ = f.file.Close()
	}

	f.path = path
	f.file = file
	f.size = info.Size()
	f.currentSuffix = currentSuffix
	f.opened = true

	return nil
}

// write appends p to the current file. Time-based rotation is checked
// before writing, while size-based rotation is checked after writing.
// The caller must hold mu.
func (f *FileHandler) write(p []byte) error {
	if f.path == "" {
		return os.ErrClosed
	}

	if len(p) == 0 {
		return nil
	}

	// Reopen the file after an earlier failed rotation.
	if f.file == nil {
		if err := f.reopenFile(); err != nil {
			return err
		}
	}

	var rotateErr error

	// Rotate the previous period before writing the new record.
	if f.suffix != "" {
		suffix := time.Now().Format(f.suffix)

		if suffix != f.currentSuffix {
			if err := validateFileSuffix(suffix); err != nil {
				return err
			}

			if f.size > 0 {
				rotateErr = f.rotatePeriod()
				if f.file == nil {
					return rotateErr
				}
			}

			f.currentSuffix = suffix
		}
	}

	n, err := f.file.Write(p)
	f.size += int64(n)

	if err != nil {
		return errors.Join(rotateErr, err)
	}

	// Rotate after writing when the file exceeds its size limit.
	if f.maxSize > 0 && f.size > f.maxSize {
		return errors.Join(rotateErr, f.rotateSize())
	}

	return rotateErr
}

// rotateSize rotates the active file using numbered backups.
// The caller must hold mu.
func (f *FileHandler) rotateSize() error {
	return f.rotateFile(func() error {
		return shiftBackups(
			f.path,
			f.currentSuffix,
			f.backups,
		)
	})
}

// rotatePeriod archives the active file using its current time suffix.
// The caller must hold mu.
func (f *FileHandler) rotatePeriod() error {
	return f.rotateFile(func() error {
		return archivePeriod(
			f.path,
			f.currentSuffix,
			f.backups,
		)
	})
}

// rotateFile closes the active file, performs rotation and reopens
// the active path. The caller must hold mu.
func (f *FileHandler) rotateFile(rotate func() error) error {
	var rotateErr error

	if f.file != nil {
		rotateErr = f.file.Close()
		f.file = nil
	}

	if rotateErr == nil {
		rotateErr = rotate()
	}

	// Attempt to reopen the active file even if rotation fails.
	return errors.Join(rotateErr, f.reopenFile())
}

// reopenFile reopens the active file and restores its metadata.
// The caller must hold mu.
func (f *FileHandler) reopenFile() error {
	file, info, err := openLogFile(f.path)
	if err != nil {
		return err
	}

	currentSuffix := fileSuffix(info, f.suffix, time.Now())

	if err = validateFileSuffix(currentSuffix); err != nil {
		_ = file.Close()
		return err
	}

	f.file = file
	f.size = info.Size()
	f.currentSuffix = currentSuffix

	return nil
}

// closeFile closes the current file and clears its state.
// The caller must hold mu.
func (f *FileHandler) closeFile() error {
	file := f.file

	f.path = ""
	f.file = nil
	f.size = 0
	f.maxSize = 0
	f.backups = 0
	f.suffix = ""
	f.currentSuffix = ""

	if file == nil {
		return nil
	}

	return file.Close()
}

// openLogFile opens path for appending and returns its metadata.
func openLogFile(path string) (*os.File, fs.FileInfo, error) {
	file, err := os.OpenFile(
		path,
		os.O_CREATE|os.O_APPEND|os.O_WRONLY,
		0o644,
	)
	if err != nil {
		return nil, nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}

	if !info.Mode().IsRegular() {
		_ = file.Close()

		return nil, nil, fmt.Errorf(
			"log file %q is not a regular file",
			path,
		)
	}

	return file, info, nil
}

// fileSuffix returns the rotation suffix of an existing file.
// Empty files belong to the current rotation period.
func fileSuffix(
	info fs.FileInfo,
	layout string,
	now time.Time,
) string {
	if layout == "" {
		return ""
	}

	if info.Size() == 0 {
		return now.Format(layout)
	}

	return info.ModTime().In(now.Location()).Format(layout)
}

// shiftBackups shifts numbered backups by one and moves the active
// file to the first backup. With no backups it removes the active file.
//
// A time suffix groups numbered backups within a rotation period.
func shiftBackups(path, suffix string, backups int) error {
	if err := validateFileSuffix(suffix); err != nil {
		return err
	}

	if backups <= 0 {
		return removeLogFile(path)
	}

	base := path + suffix

	// Remove the oldest backup before shifting the remaining files.
	if err := removeLogFile(
		base + "." + strconv.Itoa(backups),
	); err != nil {
		return err
	}

	for i := backups - 1; i > 0; i-- {
		from := base + "." + strconv.Itoa(i)
		to := base + "." + strconv.Itoa(i+1)

		if err := renameLogFile(from, to); err != nil {
			return err
		}
	}

	return renameLogFile(path, base+".1")
}

// archivePeriod archives the active file under its time suffix.
// If the archive already exists, numbered backups are used to
// avoid silently overwriting an existing period archive.
func archivePeriod(path, suffix string, backups int) error {
	if err := validateFileSuffix(suffix); err != nil {
		return err
	}

	if suffix == "" {
		return fmt.Errorf("cannot archive an empty file suffix")
	}

	target := path + suffix

	info, err := os.Lstat(target)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return renameLogFile(path, target)

	case err != nil:
		return err

	case !info.Mode().IsRegular():
		return fmt.Errorf(
			"archive %q is not a regular file",
			target,
		)

	default:
		if backups <= 0 {
			return fmt.Errorf(
				"archive %q already exists",
				target,
			)
		}

		return shiftBackups(path, suffix, backups)
	}
}

// renameLogFile renames a regular log file.
// Missing source files are ignored.
func renameLogFile(from, to string) error {
	info, err := os.Lstat(from)

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf(
			"log file %q is not a regular file",
			from,
		)
	}

	// Do not replace an unexpected file or directory.
	_, err = os.Lstat(to)

	if err == nil {
		return fmt.Errorf("backup %q already exists", to)
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return os.Rename(from, to)
}

// removeLogFile removes a regular log file.
// Missing files are ignored.
func removeLogFile(path string) error {
	info, err := os.Lstat(path)

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf(
			"log file %q is not a regular file",
			path,
		)
	}

	return os.Remove(path)
}

// validateFileSuffix validates that a formatted suffix does not
// contain characters that are invalid in portable file names.
func validateFileSuffix(suffix string) error {
	if strings.ContainsAny(suffix, `/\:*?"<>|`) ||
		strings.ContainsRune(suffix, 0) {
		return fmt.Errorf("invalid file suffix %q", suffix)
	}

	return nil
}

// parseFileSize parses sizes such as "512", "64KB", "10MB" or "1GB".
// Units are case-insensitive and use powers of 1024.
// An empty string means DefaultMaxFileSize.
// Zero disables size-based rotation.
func parseFileSize(s string) (int64, error) {
	value := strings.ToUpper(strings.TrimSpace(s))

	if value == "" {
		value = DefaultMaxFileSize
	}

	units := []struct {
		suffix string
		size   int64
	}{
		{"KB", 1 << 10},
		{"MB", 1 << 20},
		{"GB", 1 << 30},
		{"B", 1},
	}

	unit := int64(1)

	for _, u := range units {
		if rest, ok := strings.CutSuffix(value, u.suffix); ok {
			value = strings.TrimSpace(rest)
			unit = u.size
			break
		}
	}

	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 || n > math.MaxInt64/unit {
		return 0, fmt.Errorf("invalid max file size %q", s)
	}

	return n * unit, nil
}
