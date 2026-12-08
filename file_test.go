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
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// readTestFile returns the content of path, or "<missing>" if it does not exist.
func readTestFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "<missing>"
	}

	assert.NoError(t, err)
	return string(data)
}

// writeTestFile creates path with the given content.
func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	assert.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// newTestFileHandler creates a file handler in a temporary directory and
// closes it when the test ends.
func newTestFileHandler(t *testing.T, opts FileOptions) (*FileHandler, string) {
	t.Helper()

	if opts.FilePath == "" {
		opts.FilePath = t.TempDir()
	}

	handler := NewFileHandler(opts)
	t.Cleanup(func() {
		_ = handler.Close()
	})

	return handler, filepath.Join(opts.FilePath, opts.FileName)
}

func TestParseFileSize(t *testing.T) {
	testCases := []struct {
		name     string
		value    string
		wantSize int64
		wantErr  bool
	}{
		{name: "empty uses default", value: "", wantSize: 10 << 20},
		{name: "bytes without unit", value: "512", wantSize: 512},
		{name: "bytes", value: "512B", wantSize: 512},
		{name: "kilobytes", value: "64KB", wantSize: 64 << 10},
		{name: "megabytes lower case", value: "10mb", wantSize: 10 << 20},
		{name: "gigabytes with spaces", value: " 1 GB ", wantSize: 1 << 30},
		{name: "zero", value: "0", wantSize: 0},
		{name: "negative", value: "-1MB", wantErr: true},
		{name: "not a number", value: "tenMB", wantErr: true},
		{name: "unknown unit", value: "10TB", wantErr: true},
		{name: "overflow", value: "9223372036854775807GB", wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			size, err := parseFileSize(tc.value)

			// then
			if tc.wantErr {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantSize, size)
		})
	}
}

func TestValidateFileSuffix(t *testing.T) {
	testCases := []struct {
		name    string
		suffix  string
		wantErr bool
	}{
		{name: "empty", suffix: ""},
		{name: "date", suffix: ".2026-01-02"},
		{name: "slash", suffix: ".2026/01/02", wantErr: true},
		{name: "backslash", suffix: `.2026\01`, wantErr: true},
		{name: "colon", suffix: ".15:04", wantErr: true},
		{name: "null byte", suffix: ".a\x00b", wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			err := validateFileSuffix(tc.suffix)

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestFileSuffix(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	modTime := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)

	testCases := []struct {
		name       string
		content    string
		layout     string
		wantSuffix string
	}{
		{name: "no layout", content: "x", layout: "", wantSuffix: ""},
		{name: "empty file uses now", content: "", layout: ".2006-01-02", wantSuffix: ".2026-01-02"},
		{name: "non-empty file uses modification time", content: "x", layout: ".2006-01-02", wantSuffix: ".2025-12-31"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			path := filepath.Join(t.TempDir(), "app.log")
			writeTestFile(t, path, tc.content)
			assert.NoError(t, os.Chtimes(path, modTime, modTime))

			info, err := os.Stat(path)
			assert.NoError(t, err)

			// when
			suffix := fileSuffix(info, tc.layout, now)

			// then
			assert.Equal(t, tc.wantSuffix, suffix)
		})
	}
}

func TestNewFileHandler(t *testing.T) {
	testCases := []struct {
		name      string
		options   FileOptions
		wantPanic bool
		wantFile  bool
	}{
		{
			name:    "disabled does not create a file",
			options: FileOptions{Enabled: false, FileName: "app.log"},
		},
		{
			name:     "enabled creates the file",
			options:  FileOptions{Enabled: true, FileName: "app.log"},
			wantFile: true,
		},
		{
			name:      "invalid level",
			options:   FileOptions{Enabled: true, FileName: "app.log", Level: -1},
			wantPanic: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			tc.options.FilePath = dir

			var handler *FileHandler

			// when
			create := func() {
				handler = NewFileHandler(tc.options)
			}

			// then
			if tc.wantPanic {
				assert.Panics(t, create)
				return
			}

			assert.NotPanics(t, create)
			t.Cleanup(func() { _ = handler.Close() })

			_, err := os.Stat(filepath.Join(dir, "app.log"))
			assert.Equal(t, tc.wantFile, err == nil)
		})
	}
}

func TestFileHandler_Configure(t *testing.T) {
	testCases := []struct {
		name    string
		options FileOptions
		wantErr bool
	}{
		{
			name:    "default rotation",
			options: FileOptions{Enabled: true, Rotation: Rotation{Enabled: true}},
		},
		{
			name:    "invalid max file size",
			options: FileOptions{Enabled: true, Rotation: Rotation{Enabled: true, MaxFileSize: "big"}},
			wantErr: true,
		},
		{
			name:    "negative backup index",
			options: FileOptions{Enabled: true, Rotation: Rotation{Enabled: true, MaxBackupIndex: -1}},
			wantErr: true,
		},
		{
			name:    "invalid file suffix",
			options: FileOptions{Enabled: true, Rotation: Rotation{Enabled: true, FileSuffix: ".2006/01/02"}},
			wantErr: true,
		},
		{
			name:    "invalid JSON options",
			options: FileOptions{Enabled: true, JSON: JSONOptions{Enabled: true, ExcludedKeys: []string{"missing"}}},
			wantErr: true,
		},
		{
			name:    "disable closes the file",
			options: FileOptions{Enabled: false},
		},
		{
			name:    "disabled handler still validates rotation options",
			options: FileOptions{Enabled: false, Rotation: Rotation{Enabled: true, MaxFileSize: "invalid"}},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler, path := newTestFileHandler(t, FileOptions{
				Enabled:  true,
				FileName: "app.log",
				Format:   "%s%n",
			})

			tc.options.FilePath = filepath.Dir(path)
			tc.options.FileName = "app.log"
			tc.options.Format = "%s%n"

			// when
			err := handler.Configure(tc.options)

			// then
			if tc.wantErr {
				assert.Error(t, err)
				// The previous configuration stays active.
				assert.NoError(t, handler.Handle(context.Background(), Record{Level: LevelInfo, Message: "kept"}))
				assert.Equal(t, "kept\n", readTestFile(t, path))
				return
			}

			assert.NoError(t, err)

			if !tc.options.Enabled {
				assert.Nil(t, handler.file)
				assert.False(t, handler.IsLoggable(Record{Level: LevelError}))
			}
		})
	}
}

func TestFileHandler_Handle(t *testing.T) {
	testCases := []struct {
		name        string
		options     FileOptions
		records     []Record
		wantContent string
	}{
		{
			name:    "writes records",
			options: FileOptions{Enabled: true, Format: "%p %s%n", Level: LevelDebug},
			records: []Record{
				{Level: LevelInfo, Message: "first"},
				{Level: LevelDebug, Message: "second"},
			},
			wantContent: " INFO first\nDEBUG second\n",
		},
		{
			name:    "zero level means info",
			options: FileOptions{Enabled: true, Format: "%s%n"},
			records: []Record{
				{Level: LevelInfo, Message: "info"},
				{Level: LevelDebug, Message: "debug"},
			},
			wantContent: "info\n",
		},
		{
			name: "JSON output",
			options: FileOptions{
				Enabled: true,
				JSON:    JSONOptions{Enabled: true, ExcludedKeys: []string{TimestampKey, LoggerKey, CallerKey}},
			},
			records:     []Record{{Level: LevelError, Message: "failed"}},
			wantContent: `{"level":"ERROR","message":"failed"}` + "\n",
		},
		{
			name:        "disabled",
			options:     FileOptions{Enabled: false, Format: "%s%n"},
			records:     []Record{{Level: LevelError, Message: "ignored"}},
			wantContent: "<missing>",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			tc.options.FileName = "app.log"
			handler, path := newTestFileHandler(t, tc.options)

			// when
			for _, record := range tc.records {
				assert.NoError(t, handler.Handle(context.Background(), record))
			}

			// then
			assert.Equal(t, tc.wantContent, readTestFile(t, path))
		})
	}
}

func TestFileHandler_Close(t *testing.T) {
	// given
	handler, path := newTestFileHandler(t, FileOptions{
		Enabled:  true,
		FileName: "app.log",
		Format:   "%s%n",
	})

	// when
	err := handler.Close()

	// then
	assert.NoError(t, err)
	assert.False(t, handler.IsLoggable(Record{Level: LevelError}))
	assert.NoError(t, handler.Handle(context.Background(), Record{Level: LevelError, Message: "ignored"}))
	assert.Equal(t, "", readTestFile(t, path))
}

func TestFileHandler_SizeRotation(t *testing.T) {
	testCases := []struct {
		name        string
		backups     int
		messages    []string
		wantActive  string
		wantBackup1 string
		wantBackup2 string
	}{
		{
			name:        "below the limit",
			backups:     2,
			messages:    []string{"short"},
			wantActive:  "short\n",
			wantBackup1: "<missing>",
			wantBackup2: "<missing>",
		},
		{
			name:        "keeps numbered backups",
			backups:     2,
			messages:    []string{"first-record", "second-record", "third-record"},
			wantActive:  "",
			wantBackup1: "third-record\n",
			wantBackup2: "second-record\n",
		},
		{
			name:        "no backups removes the file",
			backups:     0,
			messages:    []string{"first-record", "second-record"},
			wantActive:  "",
			wantBackup1: "<missing>",
			wantBackup2: "<missing>",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler, path := newTestFileHandler(t, FileOptions{
				Enabled:  true,
				FileName: "app.log",
				Format:   "%s%n",
				Rotation: Rotation{
					Enabled:        true,
					MaxFileSize:    "10B",
					MaxBackupIndex: tc.backups,
				},
			})

			// when
			for _, message := range tc.messages {
				assert.NoError(t, handler.Handle(context.Background(), Record{Level: LevelInfo, Message: message}))
			}

			// then
			assert.Equal(t, tc.wantActive, readTestFile(t, path))
			assert.Equal(t, tc.wantBackup1, readTestFile(t, path+".1"))
			assert.Equal(t, tc.wantBackup2, readTestFile(t, path+".2"))
		})
	}
}

func TestFileHandler_RotateOnStart(t *testing.T) {
	testCases := []struct {
		name          string
		existing      string
		rotateOnStart bool
		wantActive    string
		wantBackup    string
	}{
		{
			name:          "rotates an existing file",
			existing:      "old\n",
			rotateOnStart: true,
			wantActive:    "new\n",
			wantBackup:    "old\n",
		},
		{
			name:          "empty file is not rotated",
			existing:      "",
			rotateOnStart: true,
			wantActive:    "new\n",
			wantBackup:    "<missing>",
		},
		{
			name:          "rotation on start disabled",
			existing:      "old\n",
			rotateOnStart: false,
			wantActive:    "old\nnew\n",
			wantBackup:    "<missing>",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			path := filepath.Join(dir, "app.log")
			writeTestFile(t, path, tc.existing)

			handler, _ := newTestFileHandler(t, FileOptions{
				Enabled:  true,
				FilePath: dir,
				FileName: "app.log",
				Format:   "%s%n",
				Rotation: Rotation{
					Enabled:        true,
					MaxBackupIndex: 1,
					RotateOnStart:  tc.rotateOnStart,
				},
			})

			// when
			err := handler.Handle(context.Background(), Record{Level: LevelInfo, Message: "new"})

			// then
			assert.NoError(t, err)
			assert.Equal(t, tc.wantActive, readTestFile(t, path))
			assert.Equal(t, tc.wantBackup, readTestFile(t, path+".1"))
		})
	}
}

func TestArchivePeriod(t *testing.T) {
	testCases := []struct {
		name        string
		suffix      string
		backups     int
		existing    map[string]string
		wantErr     bool
		wantContent map[string]string
	}{
		{
			name:     "moves the file to its period",
			suffix:   ".2026-01-01",
			existing: map[string]string{"app.log": "current"},
			wantContent: map[string]string{
				"app.log":            "<missing>",
				"app.log.2026-01-01": "current",
			},
		},
		{
			name:    "existing archive without backups",
			suffix:  ".2026-01-01",
			wantErr: true,
			existing: map[string]string{
				"app.log":            "current",
				"app.log.2026-01-01": "archived",
			},
			wantContent: map[string]string{
				"app.log":            "current",
				"app.log.2026-01-01": "archived",
			},
		},
		{
			name:    "existing archive with backups",
			suffix:  ".2026-01-01",
			backups: 1,
			existing: map[string]string{
				"app.log":            "current",
				"app.log.2026-01-01": "archived",
			},
			wantContent: map[string]string{
				"app.log":              "<missing>",
				"app.log.2026-01-01":   "archived",
				"app.log.2026-01-01.1": "current",
			},
		},
		{
			name:        "empty suffix",
			suffix:      "",
			existing:    map[string]string{"app.log": "current"},
			wantErr:     true,
			wantContent: map[string]string{"app.log": "current"},
		},
		{
			name:        "invalid suffix",
			suffix:      ".a/b",
			existing:    map[string]string{"app.log": "current"},
			wantErr:     true,
			wantContent: map[string]string{"app.log": "current"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			for name, content := range tc.existing {
				writeTestFile(t, filepath.Join(dir, name), content)
			}

			// when
			err := archivePeriod(filepath.Join(dir, "app.log"), tc.suffix, tc.backups)

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			for name, content := range tc.wantContent {
				assert.Equal(t, content, readTestFile(t, filepath.Join(dir, name)), name)
			}
		})
	}
}

func TestShiftBackups(t *testing.T) {
	testCases := []struct {
		name        string
		backups     int
		existing    map[string]string
		wantContent map[string]string
	}{
		{
			name:     "no backups removes the file",
			backups:  0,
			existing: map[string]string{"app.log": "current"},
			wantContent: map[string]string{
				"app.log":   "<missing>",
				"app.log.1": "<missing>",
			},
		},
		{
			name:    "shifts and drops the oldest",
			backups: 2,
			existing: map[string]string{
				"app.log":   "current",
				"app.log.1": "one",
				"app.log.2": "two",
			},
			wantContent: map[string]string{
				"app.log":   "<missing>",
				"app.log.1": "current",
				"app.log.2": "one",
			},
		},
		{
			name:     "missing active file",
			backups:  1,
			existing: map[string]string{},
			wantContent: map[string]string{
				"app.log":   "<missing>",
				"app.log.1": "<missing>",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			for name, content := range tc.existing {
				writeTestFile(t, filepath.Join(dir, name), content)
			}

			// when
			err := shiftBackups(filepath.Join(dir, "app.log"), "", tc.backups)

			// then
			assert.NoError(t, err)

			for name, content := range tc.wantContent {
				assert.Equal(t, content, readTestFile(t, filepath.Join(dir, name)), name)
			}
		})
	}
}

func TestRenameLogFile(t *testing.T) {
	testCases := []struct {
		name    string
		setup   func(t *testing.T, from, to string)
		wantErr bool
		wantTo  string
	}{
		{
			name:   "missing source is ignored",
			setup:  func(t *testing.T, from, to string) {},
			wantTo: "<missing>",
		},
		{
			name: "renames the file",
			setup: func(t *testing.T, from, to string) {
				writeTestFile(t, from, "content")
			},
			wantTo: "content",
		},
		{
			name: "existing target",
			setup: func(t *testing.T, from, to string) {
				writeTestFile(t, from, "content")
				writeTestFile(t, to, "existing")
			},
			wantErr: true,
			wantTo:  "existing",
		},
		{
			name: "source is a directory",
			setup: func(t *testing.T, from, to string) {
				assert.NoError(t, os.Mkdir(from, 0o755))
			},
			wantErr: true,
			wantTo:  "<missing>",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			from := filepath.Join(dir, "from.log")
			to := filepath.Join(dir, "to.log")
			tc.setup(t, from, to)

			// when
			err := renameLogFile(from, to)

			// then
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.wantTo, readTestFile(t, to))
		})
	}
}

func TestRemoveLogFile(t *testing.T) {
	testCases := []struct {
		name    string
		setup   func(t *testing.T, path string)
		wantErr bool
	}{
		{
			name:  "missing file is ignored",
			setup: func(t *testing.T, path string) {},
		},
		{
			name: "removes the file",
			setup: func(t *testing.T, path string) {
				writeTestFile(t, path, "content")
			},
		},
		{
			name: "directory is not removed",
			setup: func(t *testing.T, path string) {
				assert.NoError(t, os.Mkdir(path, 0o755))
			},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			path := filepath.Join(t.TempDir(), "app.log")
			tc.setup(t, path)

			// when
			err := removeLogFile(path)

			// then
			if tc.wantErr {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, "<missing>", readTestFile(t, path))
		})
	}
}

func TestOpenLogFile_NotRegular(t *testing.T) {
	// given
	path := filepath.Join(t.TempDir(), "app.log")
	assert.NoError(t, os.Mkdir(path, 0o755))

	// when
	file, info, err := openLogFile(path)

	// then
	assert.Error(t, err)
	assert.Nil(t, file)
	assert.Nil(t, info)
}

func TestFileHandler_PeriodRotationExistingArchiveRecovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")

	oldPeriod := time.Now().Add(-48 * time.Hour)
	oldSuffix := oldPeriod.Format(".2006-01-02")

	// Pre-create both the active file (from an earlier period) and its archive.
	writeTestFile(t, path, "old\n")
	assert.NoError(t, os.Chtimes(path, oldPeriod, oldPeriod))
	writeTestFile(t, path+oldSuffix, "existing-archive\n")

	handler, _ := newTestFileHandler(t, FileOptions{
		Enabled:  true,
		FilePath: dir,
		FileName: "app.log",
		Format:   "%s%n",
		Rotation: Rotation{
			Enabled:        true,
			MaxBackupIndex: 0,
			FileSuffix:     ".2006-01-02",
		},
	})

	// First write reports the archive conflict error, preserves the archive,
	// and still writes the new record instead of losing it.
	err := handler.Handle(context.Background(), Record{Level: LevelInfo, Message: "first-new"})
	assert.Error(t, err)
	assert.Equal(t, "existing-archive\n", readTestFile(t, path+oldSuffix))
	assert.Contains(t, readTestFile(t, path), "first-new\n")

	// Subsequent writes in the new period succeed instead of failing forever.
	err = handler.Handle(context.Background(), Record{Level: LevelInfo, Message: "second-new"})
	assert.NoError(t, err)
	assert.Contains(t, readTestFile(t, path), "second-new\n")
}
