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
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestDefaultFileOptions(t *testing.T) {
	// given

	// when
	opts := DefaultFileOptions()

	// then
	require.NotNil(t, opts)
	assert.False(t, opts.Enabled)
	assert.Equal(t, DefaultLogFileName, opts.FileName)
	assert.Equal(t, DefaultLogFilePath, opts.FilePath)
	assert.Equal(t, DefaultPatternFormat, opts.Format)
	assert.Equal(t, DefaultJSONOptions(), opts.JSON)
	assert.Equal(t, LevelTrace, opts.Level)
}

func TestNewFileHandler(t *testing.T) {
	testCases := []struct {
		name      string
		opts      FileOptions
		wantPanic error
	}{
		{
			name: "default disabled options",
			opts: *DefaultFileOptions(),
		},
		{
			name:      "invalid level panics",
			opts:      FileOptions{Level: Level(99)},
			wantPanic: errors.New("logy: failed to configure FileHandler: invalid level 99"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when / then
			if tc.wantPanic != nil {
				assert.PanicsWithValue(t, tc.wantPanic.Error(), func() {
					NewFileHandler(tc.opts)
				})
				return
			}

			// when
			handler := NewFileHandler(tc.opts)
			defer func() { assert.NoError(t, handler.Close()) }()

			// then
			assert.NotNil(t, handler)
			assert.NotNil(t, handler.state.Load())
		})
	}
}

func TestFileHandler_Configure(t *testing.T) {
	testCases := []struct {
		name    string
		build   func(t *testing.T) FileOptions
		wantErr error
		check   func(t *testing.T, handler *FileHandler)
	}{
		{
			name: "disabled does not create file",
			build: func(t *testing.T) FileOptions {
				return FileOptions{
					Enabled:  false,
					FilePath: t.TempDir(),
					FileName: "disabled.log",
				}
			},
			check: func(t *testing.T, handler *FileHandler) {
				assert.Nil(t, handler.file)
				assert.Equal(t, LevelInfo, handler.state.Load().level)
			},
		},
		{
			name: "enabled creates nested directory and file",
			build: func(t *testing.T) FileOptions {
				return FileOptions{
					Enabled:  true,
					FilePath: filepath.Join(t.TempDir(), "nested", "logs"),
					FileName: "app.log",
					Format:   "%s%n",
					Level:    LevelDebug,
				}
			},
			check: func(t *testing.T, handler *FileHandler) {
				assert.NotNil(t, handler.file)
				assert.Equal(t, LevelDebug, handler.state.Load().level)
				_, err := os.Stat(handler.path)
				assert.NoError(t, err)
			},
		},
		{
			name: "json formatter enabled",
			build: func(t *testing.T) FileOptions {
				return FileOptions{
					Enabled:  true,
					FilePath: t.TempDir(),
					FileName: "json.log",
					JSON:     JSONOptions{Enabled: true},
				}
			},
			check: func(t *testing.T, handler *FileHandler) {
				_, ok := handler.state.Load().formatter.(*JSONFormatter)
				assert.True(t, ok)
			},
		},
		{
			name: "invalid level",
			build: func(t *testing.T) FileOptions {
				return FileOptions{Level: Level(99)}
			},
			wantErr: errors.New("invalid level 99"),
		},
		{
			name: "invalid json options",
			build: func(t *testing.T) FileOptions {
				return FileOptions{JSON: JSONOptions{Enabled: true, ExcludedKeys: []string{"unknown"}}}
			},
			wantErr: errors.New(`cannot exclude unknown JSON key "unknown"`),
		},
		{
			name: "invalid rotation max file size",
			build: func(t *testing.T) FileOptions {
				return FileOptions{
					Rotation: Rotation{Enabled: true, MaxFileSize: "bad"},
				}
			},
			wantErr: errors.New(`invalid max file size "bad"`),
		},
		{
			name: "negative max backup index",
			build: func(t *testing.T) FileOptions {
				return FileOptions{
					Rotation: Rotation{Enabled: true, MaxBackupIndex: -1},
				}
			},
			wantErr: errors.New("invalid max backup index -1"),
		},
		{
			name: "invalid rotation file suffix",
			build: func(t *testing.T) FileOptions {
				return FileOptions{
					Rotation: Rotation{Enabled: true, FileSuffix: "/bad"},
				}
			},
			wantErr: errors.New(`invalid file suffix "/bad"`),
		},
		{
			name: "target path is a directory",
			build: func(t *testing.T) FileOptions {
				dir := t.TempDir()
				sub := filepath.Join(dir, "asdir")
				require.NoError(t, os.Mkdir(sub, 0o755))
				return FileOptions{
					Enabled:  true,
					FilePath: dir,
					FileName: "asdir",
				}
			},
			wantErr: errors.New("open log file:"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := NewFileHandler(*DefaultFileOptions())
			defer func() { assert.NoError(t, handler.Close()) }()
			opts := tc.build(t)

			// when
			err := handler.Configure(opts)

			// then
			if tc.wantErr != nil {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr.Error())
				return
			}

			require.NoError(t, err)
			if tc.check != nil {
				tc.check(t, handler)
			}
		})
	}
}

func TestFileHandler_ReconfigureAndClose(t *testing.T) {
	// given
	dir := t.TempDir()
	handler := NewFileHandler(FileOptions{
		Enabled:  true,
		FilePath: dir,
		FileName: "first.log",
		Format:   "%s%n",
		Level:    LevelInfo,
	})
	defer func() { assert.NoError(t, handler.Close()) }()

	// when: change suffix on same file
	err := handler.Configure(FileOptions{
		Enabled:  true,
		FilePath: dir,
		FileName: "first.log",
		Format:   "%s%n",
		Level:    LevelInfo,
		Rotation: Rotation{Enabled: true, FileSuffix: ".2006-01-02"},
	})
	require.NoError(t, err)

	// when: switch to a second file
	err = handler.Configure(FileOptions{
		Enabled:  true,
		FilePath: dir,
		FileName: "second.log",
		Format:   "%s%n",
		Level:    LevelInfo,
	})
	require.NoError(t, err)
	require.NoError(t, handler.Handle(context.Background(), Record{Level: LevelInfo, Message: "second"}))

	// when: disable closes file
	err = handler.Configure(FileOptions{Enabled: false})
	require.NoError(t, err)

	// then
	assert.Nil(t, handler.file)
	content, err := os.ReadFile(filepath.Join(dir, "second.log"))
	require.NoError(t, err)
	assert.Equal(t, "second\n", string(content))
}

func TestFileHandler_IsLoggable(t *testing.T) {
	testCases := []struct {
		name       string
		state      *fileHandlerState
		record     Record
		wantResult bool
	}{
		{name: "nil state", state: nil, record: Record{Level: LevelInfo}, wantResult: false},
		{name: "disabled", state: &fileHandlerState{enabled: false, level: LevelTrace}, record: Record{Level: LevelInfo}, wantResult: false},
		{name: "invalid level", state: &fileHandlerState{enabled: true, level: LevelTrace}, record: Record{Level: 0}, wantResult: false},
		{name: "above threshold", state: &fileHandlerState{enabled: true, level: LevelWarn}, record: Record{Level: LevelInfo}, wantResult: false},
		{name: "loggable", state: &fileHandlerState{enabled: true, level: LevelInfo}, record: Record{Level: LevelError}, wantResult: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			handler := &FileHandler{}
			handler.state.Store(tc.state)

			// when
			result := handler.IsLoggable(tc.record)

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestFileHandler_Handle(t *testing.T) {
	record := Record{Level: LevelInfo, Message: "hello"}

	testCases := []struct {
		name         string
		enabled      bool
		level        Level
		preCondition func(formatter *AnyFormatter)
		wantContent  string
		wantErr      error
	}{
		{
			name:    "disabled skips write",
			enabled: false,
			level:   LevelTrace,
		},
		{
			name:    "level above threshold skips write",
			enabled: true,
			level:   LevelError,
		},
		{
			name:    "writes formatted record",
			enabled: true,
			level:   LevelInfo,
			preCondition: func(formatter *AnyFormatter) {
				formatter.On("Format", mock.Anything, mock.Anything, record).
					Return([]byte("hello\n"), nil).Once()
			},
			wantContent: "hello\n",
		},
		{
			name:    "formatter error",
			enabled: true,
			level:   LevelInfo,
			preCondition: func(formatter *AnyFormatter) {
				formatter.On("Format", mock.Anything, mock.Anything, record).
					Return(nil, errors.New("format boom")).Once()
			},
			wantErr: errors.New("logy: format file record: format boom"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			handler := NewFileHandler(FileOptions{
				Enabled:  true,
				FilePath: dir,
				FileName: "handle.log",
				Level:    LevelTrace,
			})
			defer func() { assert.NoError(t, handler.Close()) }()

			formatter := &AnyFormatter{}
			if tc.preCondition != nil {
				tc.preCondition(formatter)
			}
			handler.state.Store(&fileHandlerState{
				enabled:   tc.enabled,
				level:     tc.level,
				formatter: formatter,
			})

			// when
			err := handler.Handle(context.Background(), record)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
			} else {
				assert.NoError(t, err)
				data, readErr := os.ReadFile(filepath.Join(dir, "handle.log"))
				require.NoError(t, readErr)
				assert.Equal(t, tc.wantContent, string(data))
			}
			formatter.AssertExpectations(t)
		})
	}
}

func TestFileHandler_SizeRotation(t *testing.T) {
	testCases := []struct {
		name           string
		maxBackupIndex int
		wantBackups    []string
	}{
		{
			name:           "keeps numbered backups up to limit",
			maxBackupIndex: 2,
			wantBackups:    []string{"rot.log.1", "rot.log.2"},
		},
		{
			name:           "zero backups removes rotated file",
			maxBackupIndex: 0,
			wantBackups:    nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			handler := NewFileHandler(FileOptions{
				Enabled:  true,
				FilePath: dir,
				FileName: "rot.log",
				Format:   "%s%n",
				Level:    LevelInfo,
				Rotation: Rotation{
					Enabled:        true,
					MaxFileSize:    "10B",
					MaxBackupIndex: tc.maxBackupIndex,
				},
			})
			defer func() { assert.NoError(t, handler.Close()) }()

			// when
			for _, msg := range []string{"0123456789a", "0123456789b", "0123456789c", "tail"} {
				require.NoError(t, handler.Handle(context.Background(), Record{
					Level:   LevelInfo,
					Message: msg,
				}))
			}

			// then
			data, err := os.ReadFile(filepath.Join(dir, "rot.log"))
			require.NoError(t, err)
			assert.Equal(t, "tail\n", string(data))

			for _, backup := range tc.wantBackups {
				_, statErr := os.Stat(filepath.Join(dir, backup))
				assert.NoError(t, statErr)
			}
			_, err = os.Stat(filepath.Join(dir, "rot.log.3"))
			assert.True(t, errors.Is(err, os.ErrNotExist))
		})
	}
}

func TestFileHandler_RotateOnStart(t *testing.T) {
	testCases := []struct {
		name           string
		suffix         string
		modTime        time.Time
		wantArchive    string
		wantArchiveTxt string
	}{
		{
			name:           "shifts backup when no time suffix",
			suffix:         "",
			modTime:        time.Now(),
			wantArchive:    "start.log.1",
			wantArchiveTxt: "previous\n",
		},
		{
			name:           "archives previous period when suffix differs",
			suffix:         ".2006-01-02",
			modTime:        time.Date(2020, 1, 2, 0, 0, 0, 0, time.Local),
			wantArchive:    "start.log.2020-01-02",
			wantArchiveTxt: "previous\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			logPath := filepath.Join(dir, "start.log")
			require.NoError(t, os.WriteFile(logPath, []byte("previous\n"), 0o644))
			require.NoError(t, os.Chtimes(logPath, tc.modTime, tc.modTime))

			// when
			handler := NewFileHandler(FileOptions{
				Enabled:  true,
				FilePath: dir,
				FileName: "start.log",
				Format:   "%s%n",
				Level:    LevelInfo,
				Rotation: Rotation{
					Enabled:        true,
					MaxBackupIndex: 1,
					FileSuffix:     tc.suffix,
					RotateOnStart:  true,
				},
			})
			defer func() { assert.NoError(t, handler.Close()) }()

			// then
			archived, err := os.ReadFile(filepath.Join(dir, tc.wantArchive))
			require.NoError(t, err)
			assert.Equal(t, tc.wantArchiveTxt, string(archived))
		})
	}
}

func TestFileHandler_TimePeriodRotation(t *testing.T) {
	// given
	dir := t.TempDir()
	handler := NewFileHandler(FileOptions{
		Enabled:  true,
		FilePath: dir,
		FileName: "period.log",
		Format:   "%s%n",
		Level:    LevelInfo,
		Rotation: Rotation{
			Enabled:        true,
			MaxBackupIndex: 1,
			FileSuffix:     ".2006-01-02",
		},
	})
	defer func() { assert.NoError(t, handler.Close()) }()

	require.NoError(t, handler.Handle(context.Background(), Record{Level: LevelInfo, Message: "old"}))

	// simulate previous period
	handler.mu.Lock()
	handler.currentSuffix = ".2020-01-01"
	handler.mu.Unlock()

	// when
	require.NoError(t, handler.Handle(context.Background(), Record{Level: LevelInfo, Message: "new"}))

	// then
	archived, err := os.ReadFile(filepath.Join(dir, "period.log.2020-01-01"))
	require.NoError(t, err)
	assert.Equal(t, "old\n", string(archived))

	current, err := os.ReadFile(filepath.Join(dir, "period.log"))
	require.NoError(t, err)
	assert.Equal(t, "new\n", string(current))
}

func TestParseFileSize(t *testing.T) {
	testCases := []struct {
		name     string
		input    string
		wantSize int64
		wantErr  error
	}{
		{name: "empty uses default", input: "", wantSize: 10 << 20},
		{name: "zero disables", input: "0", wantSize: 0},
		{name: "plain bytes", input: "512", wantSize: 512},
		{name: "bytes suffix", input: "512B", wantSize: 512},
		{name: "kilobytes", input: "64kb", wantSize: 64 << 10},
		{name: "megabytes with spaces", input: " 2 MB ", wantSize: 2 << 20},
		{name: "gigabytes", input: "1GB", wantSize: 1 << 30},
		{name: "negative", input: "-1MB", wantErr: errors.New(`invalid max file size "-1MB"`)},
		{name: "non-numeric", input: "abc", wantErr: errors.New(`invalid max file size "abc"`)},
		{name: "overflow", input: "9999999999999GB", wantErr: errors.New(`invalid max file size "9999999999999GB"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			size, err := parseFileSize(tc.input)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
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
		wantErr error
	}{
		{name: "empty", suffix: ""},
		{name: "date suffix", suffix: ".2026-01-02"},
		{name: "slash", suffix: "/2026", wantErr: errors.New(`invalid file suffix "/2026"`)},
		{name: "colon", suffix: "15:04", wantErr: errors.New(`invalid file suffix "15:04"`)},
		{name: "nul byte", suffix: "a\x00b", wantErr: errors.New(`invalid file suffix "a\x00b"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			err := validateFileSuffix(tc.suffix)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				return
			}

			assert.NoError(t, err)
		})
	}
}

func TestArchivePeriod(t *testing.T) {
	testCases := []struct {
		name    string
		setup   func(t *testing.T, dir string) (path, suffix string, backups int)
		wantErr error
		check   func(t *testing.T, dir string)
	}{
		{
			name: "empty suffix fails",
			setup: func(t *testing.T, dir string) (string, string, int) {
				return filepath.Join(dir, "app.log"), "", 1
			},
			wantErr: errors.New("cannot archive empty file suffix"),
		},
		{
			name: "invalid suffix fails",
			setup: func(t *testing.T, dir string) (string, string, int) {
				return filepath.Join(dir, "app.log"), "/bad", 1
			},
			wantErr: errors.New(`invalid file suffix "/bad"`),
		},
		{
			name: "existing archive with zero backups fails",
			setup: func(t *testing.T, dir string) (string, string, int) {
				p := filepath.Join(dir, "app.log")
				require.NoError(t, os.WriteFile(p, []byte("cur"), 0o644))
				require.NoError(t, os.WriteFile(p+".2026", []byte("arch"), 0o644))
				return p, ".2026", 0
			},
			wantErr: errors.New("already exists"),
		},
		{
			name: "existing archive with backups shifts numbered backup",
			setup: func(t *testing.T, dir string) (string, string, int) {
				p := filepath.Join(dir, "app.log")
				require.NoError(t, os.WriteFile(p, []byte("cur"), 0o644))
				require.NoError(t, os.WriteFile(p+".2026", []byte("arch"), 0o644))
				return p, ".2026", 2
			},
			check: func(t *testing.T, dir string) {
				data, err := os.ReadFile(filepath.Join(dir, "app.log.2026.1"))
				require.NoError(t, err)
				assert.Equal(t, "cur", string(data))
			},
		},
		{
			name: "existing non-regular archive fails",
			setup: func(t *testing.T, dir string) (string, string, int) {
				p := filepath.Join(dir, "app.log")
				require.NoError(t, os.WriteFile(p, []byte("cur"), 0o644))
				require.NoError(t, os.Mkdir(p+".2026", 0o755))
				return p, ".2026", 1
			},
			wantErr: errors.New("is not a regular file"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			dir := t.TempDir()
			path, suffix, backups := tc.setup(t, dir)

			// when
			err := archivePeriod(path, suffix, backups)

			// then
			if tc.wantErr != nil {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr.Error())
				return
			}

			require.NoError(t, err)
			if tc.check != nil {
				tc.check(t, dir)
			}
		})
	}
}

func TestFileHandler_OpenFileInvalidSuffixReturnsError(t *testing.T) {
	// given
	path := filepath.Join(t.TempDir(), "suffix.log")
	handler := &FileHandler{}

	// when
	handler.mu.Lock()
	err := handler.openFile(path, "/invalid", 1, false)
	handler.mu.Unlock()

	// then
	assert.EqualError(t, err, `invalid file suffix "/invalid"`)
	assert.Nil(t, handler.file)
}
