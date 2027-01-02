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
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resetDefaultConfig(t *testing.T) {
	t.Helper()

	require.NoError(t, LoadConfig(DefaultConfig()))
	t.Cleanup(func() {
		require.NoError(t, LoadConfig(DefaultConfig()))
	})
}

func TestDefaultConfig(t *testing.T) {
	// given

	// when
	cfg := DefaultConfig()

	// then
	require.NotNil(t, cfg)
	assert.Equal(t, LevelInfo, cfg.Level)
	assert.False(t, cfg.IncludeCaller)
	assert.Equal(t, []string{ConsoleHandlerName}, cfg.Handlers)
	assert.Equal(t, DefaultConsoleOptions(), cfg.Console)
	assert.Equal(t, DefaultFileOptions(), cfg.File)
	assert.Empty(t, cfg.Package)
}

func TestLoadConfig(t *testing.T) {
	testCases := []struct {
		name     string
		setup    func(t *testing.T)
		buildCfg func(t *testing.T) *Config
		wantErr  error
		check    func(t *testing.T)
	}{
		{
			name: "nil config",
			buildCfg: func(t *testing.T) *Config {
				return nil
			},
			wantErr: errors.New("logy: nil config"),
		},
		{
			name: "invalid level",
			buildCfg: func(t *testing.T) *Config {
				return &Config{Level: Level(99)}
			},
			wantErr: errors.New("logy: invalid level 99"),
		},
		{
			name: "empty handler name",
			buildCfg: func(t *testing.T) *Config {
				return &Config{Handlers: []string{"  "}}
			},
			wantErr: errors.New("logy: empty handler name"),
		},
		{
			name: "duplicate handler name",
			buildCfg: func(t *testing.T) *Config {
				return &Config{Handlers: []string{ConsoleHandlerName, " console "}}
			},
			wantErr: errors.New(`logy: duplicate handler "console"`),
		},
		{
			name: "unknown handler name",
			buildCfg: func(t *testing.T) *Config {
				return &Config{Handlers: []string{"unknown"}}
			},
			wantErr: errors.New(`logy: unknown handler "unknown"`),
		},
		{
			name: "invalid package name",
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					Package: map[string]*PackageConfig{
						RootLoggerName: {Level: LevelDebug},
					},
				}
			},
			wantErr: errors.New(`logy: package name "root" is reserved`),
		},
		{
			name: "invalid console handler options",
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					Console: &ConsoleOptions{
						Enabled: true,
						Color:   ColorMode(99),
					},
				}
			},
			wantErr: errors.New("logy: configure console handler: invalid color mode 99"),
			check: func(t *testing.T) {
				assert.Equal(t, ColorAuto, config.Console.Color)
			},
		},
		{
			name: "invalid file handler rolls back console handler",
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					Level: LevelDebug,
					Console: &ConsoleOptions{
						Enabled: true,
						Target:  TargetStderr,
					},
					File: &FileOptions{
						Enabled: false,
						Level:   Level(99),
					},
				}
			},
			wantErr: errors.New("logy: configure file handler: invalid level 99"),
			check: func(t *testing.T) {
				assert.Equal(t, LevelInfo, config.Level)
				assert.Equal(t, TargetStdout, config.Console.Target)
				assert.Equal(t, os.Stdout, consoleHandler.state.Load().writer)
			},
		},
		{
			name: "updates level and include caller",
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					Level:         LevelDebug,
					IncludeCaller: true,
				}
			},
			check: func(t *testing.T) {
				assert.Equal(t, LevelDebug, config.Level)
				assert.True(t, config.IncludeCaller)
				assert.Equal(t, LevelDebug, rootLogger.Level())
				assert.True(t, rootLogger.shouldContainCaller())
				assert.Equal(t, []string{ConsoleHandlerName}, config.Handlers)
			},
		},
		{
			name: "zero level inherits current level",
			setup: func(t *testing.T) {
				require.NoError(t, LoadConfig(&Config{Level: LevelWarn}))
			},
			buildCfg: func(t *testing.T) *Config {
				return &Config{IncludeCaller: true}
			},
			check: func(t *testing.T) {
				assert.Equal(t, LevelWarn, config.Level)
				assert.Equal(t, LevelWarn, rootLogger.Level())
				assert.True(t, config.IncludeCaller)
			},
		},
		{
			name: "empty non-nil handlers detaches root handlers",
			buildCfg: func(t *testing.T) *Config {
				return &Config{Handlers: []string{}}
			},
			check: func(t *testing.T) {
				assert.Empty(t, config.Handlers)
				assert.Empty(t, rootLogger.activeHandlers())
			},
		},
		{
			name: "trims handler names",
			buildCfg: func(t *testing.T) *Config {
				return &Config{Handlers: []string{"  console  "}}
			},
			check: func(t *testing.T) {
				assert.Equal(t, []string{ConsoleHandlerName}, config.Handlers)
				assert.Len(t, rootLogger.activeHandlers(), 1)
			},
		},
		{
			name: "enabling file with nil handlers auto-appends file",
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					File: &FileOptions{
						Enabled:  true,
						FilePath: t.TempDir(),
						FileName: "app.log",
					},
				}
			},
			check: func(t *testing.T) {
				assert.Equal(t, []string{ConsoleHandlerName, FileHandlerName}, config.Handlers)
				assert.Len(t, rootLogger.activeHandlers(), 2)
			},
		},
		{
			name: "disabling file with nil handlers removes auto-appended file",
			setup: func(t *testing.T) {
				require.NoError(t, LoadConfig(&Config{
					File: &FileOptions{
						Enabled:  true,
						FilePath: t.TempDir(),
						FileName: "app.log",
					},
				}))
				require.Equal(t, []string{ConsoleHandlerName, FileHandlerName}, config.Handlers)
			},
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					File: &FileOptions{Enabled: false},
				}
			},
			check: func(t *testing.T) {
				assert.Equal(t, []string{ConsoleHandlerName}, config.Handlers)
				assert.Len(t, rootLogger.activeHandlers(), 1)
			},
		},
		{
			name: "enabling file with explicit handlers preserves explicit list",
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					Handlers: []string{ConsoleHandlerName},
					File: &FileOptions{
						Enabled:  true,
						FilePath: t.TempDir(),
						FileName: "app.log",
					},
				}
			},
			check: func(t *testing.T) {
				assert.Equal(t, []string{ConsoleHandlerName}, config.Handlers)
				assert.Len(t, rootLogger.activeHandlers(), 1)
			},
		},
		{
			name: "nil package keeps existing package overrides",
			setup: func(t *testing.T) {
				require.NoError(t, LoadConfig(&Config{
					Package: map[string]*PackageConfig{
						"go.codnect.io/anyproject": {Level: LevelDebug},
					},
				}))
			},
			buildCfg: func(t *testing.T) *Config {
				return &Config{Level: LevelWarn}
			},
			check: func(t *testing.T) {
				require.Contains(t, config.Package, "go.codnect.io/anyproject")
				assert.Equal(t, LevelDebug, config.Package["go.codnect.io/anyproject"].Level)
			},
		},
		{
			name: "empty package map clears existing package overrides",
			setup: func(t *testing.T) {
				require.NoError(t, LoadConfig(&Config{
					Package: map[string]*PackageConfig{
						"go.codnect.io/anyproject": {Level: LevelDebug},
					},
				}))
			},
			buildCfg: func(t *testing.T) *Config {
				return &Config{Package: map[string]*PackageConfig{}}
			},
			check: func(t *testing.T) {
				assert.Empty(t, config.Package)
			},
		},
		{
			name: "applies package level and handlers to logger hierarchy",
			buildCfg: func(t *testing.T) *Config {
				return &Config{
					Level:    LevelWarn,
					Handlers: []string{ConsoleHandlerName},
					File: &FileOptions{
						Enabled:  true,
						FilePath: t.TempDir(),
						FileName: "pkg.log",
					},
					Package: map[string]*PackageConfig{
						"go.codnect.io/anyproject": {
							Level:             LevelTrace,
							UseParentHandlers: true,
							Handlers:          []string{FileHandlerName},
						},
					},
				}
			},
			check: func(t *testing.T) {
				logger := Named("go.codnect.io/anyproject/sub")
				assert.Equal(t, LevelTrace, logger.Level())
				assert.Len(t, logger.activeHandlers(), 2)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			resetDefaultConfig(t)
			if tc.setup != nil {
				tc.setup(t)
			}
			cfg := tc.buildCfg(t)

			// when
			err := LoadConfig(cfg)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
			} else {
				assert.NoError(t, err)
			}

			if tc.check != nil {
				tc.check(t)
			}
		})
	}
}

func TestValidateHandlers(t *testing.T) {
	testCases := []struct {
		name         string
		names        []string
		wantHandlers []string
		wantErr      error
	}{
		{
			name:         "empty list",
			names:        []string{},
			wantHandlers: []string{},
		},
		{
			name:         "valid handlers",
			names:        []string{ConsoleHandlerName, FileHandlerName},
			wantHandlers: []string{ConsoleHandlerName, FileHandlerName},
		},
		{
			name:         "trims whitespace",
			names:        []string{" console ", "\tfile\n"},
			wantHandlers: []string{ConsoleHandlerName, FileHandlerName},
		},
		{
			name:    "empty name",
			names:   []string{""},
			wantErr: errors.New("empty handler name"),
		},
		{
			name:    "whitespace only name",
			names:   []string{" \t "},
			wantErr: errors.New("empty handler name"),
		},
		{
			name:    "duplicate name",
			names:   []string{ConsoleHandlerName, ConsoleHandlerName},
			wantErr: errors.New(`duplicate handler "console"`),
		},
		{
			name:    "duplicate after trim",
			names:   []string{ConsoleHandlerName, " console "},
			wantErr: errors.New(`duplicate handler "console"`),
		},
		{
			name:    "unknown handler",
			names:   []string{"syslog"},
			wantErr: errors.New(`unknown handler "syslog"`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result, err := validateHandlers(tc.names)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantHandlers, result)
		})
	}
}

func TestValidatePackageName(t *testing.T) {
	testCases := []struct {
		name    string
		pkgName string
		wantErr error
	}{
		{name: "single segment", pkgName: "anyproject"},
		{name: "nested path", pkgName: "go.codnect.io/anyproject/service"},
		{name: "type logger name", pkgName: "go.codnect.io/anyproject.Test"},
		{name: "empty name", pkgName: "", wantErr: errors.New("empty package name")},
		{name: "reserved root", pkgName: RootLoggerName, wantErr: errors.New(`package name "root" is reserved`)},
		{name: "reserved root with spaces", pkgName: " root ", wantErr: errors.New(`package name "root" is reserved`)},
		{name: "leading slash", pkgName: "/anyproject", wantErr: errors.New(`package name "/anyproject" cannot contain empty path segments`)},
		{name: "trailing slash", pkgName: "anyproject/", wantErr: errors.New(`package name "anyproject/" cannot contain empty path segments`)},
		{name: "consecutive slashes", pkgName: "a//b", wantErr: errors.New(`package name "a//b" cannot contain empty path segments`)},
		{name: "whitespace segment", pkgName: "a/ /b", wantErr: errors.New(`package name "a/ /b" cannot contain empty path segments`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			err := validatePackageName(tc.pkgName)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				return
			}

			assert.NoError(t, err)
		})
	}
}

func TestNormalizePackages(t *testing.T) {
	testCases := []struct {
		name     string
		packages map[string]*PackageConfig
		base     map[string]*PackageConfig
		want     map[string]*PackageConfig
		wantErr  error
	}{
		{
			name:     "nil packages clones base and skips nil entries",
			packages: nil,
			base: map[string]*PackageConfig{
				"go.codnect.io/anyproject": {
					Level:             LevelDebug,
					UseParentHandlers: true,
					Handlers:          []string{FileHandlerName},
				},
				"go.codnect.io/nilpkg": nil,
			},
			want: map[string]*PackageConfig{
				"go.codnect.io/anyproject": {
					Level:             LevelDebug,
					UseParentHandlers: true,
					Handlers:          []string{FileHandlerName},
				},
			},
		},
		{
			name:     "empty packages clears base",
			packages: map[string]*PackageConfig{},
			base: map[string]*PackageConfig{
				"go.codnect.io/anyproject": {Level: LevelDebug},
			},
			want: map[string]*PackageConfig{},
		},
		{
			name: "valid packages with trimmed handlers and nil entry skipped",
			packages: map[string]*PackageConfig{
				"go.codnect.io/anyproject": {
					Level:             LevelTrace,
					UseParentHandlers: true,
					Handlers:          []string{" console "},
				},
				"go.codnect.io/nilpkg": nil,
			},
			want: map[string]*PackageConfig{
				"go.codnect.io/anyproject": {
					Level:             LevelTrace,
					UseParentHandlers: true,
					Handlers:          []string{ConsoleHandlerName},
				},
			},
		},
		{
			name: "invalid package name",
			packages: map[string]*PackageConfig{
				"a//b": {Level: LevelDebug},
			},
			wantErr: errors.New(`package name "a//b" cannot contain empty path segments`),
		},
		{
			name: "invalid package level",
			packages: map[string]*PackageConfig{
				"go.codnect.io/anyproject": {Level: Level(99)},
			},
			wantErr: errors.New(`package "go.codnect.io/anyproject": invalid level 99`),
		},
		{
			name: "unknown handler in package",
			packages: map[string]*PackageConfig{
				"go.codnect.io/anyproject": {Handlers: []string{"unknown"}},
			},
			wantErr: errors.New(`package "go.codnect.io/anyproject": unknown handler "unknown"`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result, err := normalizePackages(tc.packages, tc.base)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.want, result)
		})
	}
}

func TestMergeConsoleOptions(t *testing.T) {
	base := &ConsoleOptions{
		Enabled: true,
		Target:  TargetStdout,
		Format:  DefaultPatternFormat,
		Color:   ColorAlways,
		Level:   LevelDebug,
		JSON: JSONOptions{
			Enabled:      true,
			ExcludedKeys: []string{"caller"},
		},
	}

	testCases := []struct {
		name string
		opts *ConsoleOptions
		want *ConsoleOptions
	}{
		{
			name: "nil opts copies base",
			opts: nil,
			want: base,
		},
		{
			name: "zero fields inherit from base",
			opts: &ConsoleOptions{
				Enabled: false,
				Format:  "   ",
			},
			want: &ConsoleOptions{
				Enabled: false,
				Target:  TargetStdout,
				Format:  DefaultPatternFormat,
				Color:   ColorAlways,
				Level:   LevelDebug,
			},
		},
		{
			name: "explicit ColorAuto overrides base ColorAlways",
			opts: &ConsoleOptions{
				Enabled: true,
				Color:   ColorAuto,
			},
			want: &ConsoleOptions{
				Enabled: true,
				Target:  TargetStdout,
				Format:  DefaultPatternFormat,
				Color:   ColorAuto,
				Level:   LevelDebug,
			},
		},
		{
			name: "explicit fields override base",
			opts: &ConsoleOptions{
				Enabled: true,
				Target:  TargetStderr,
				Format:  "%s%n",
				Color:   ColorNever,
				Level:   LevelError,
				JSON: JSONOptions{
					Enabled: true,
				},
			},
			want: &ConsoleOptions{
				Enabled: true,
				Target:  TargetStderr,
				Format:  "%s%n",
				Color:   ColorNever,
				Level:   LevelError,
				JSON: JSONOptions{
					Enabled:      true,
					ExcludedKeys: []string{"caller"},
				},
			},
		},
		{
			name: "enabled json inherits nil slices and maps from base",
			opts: &ConsoleOptions{
				Enabled: true,
				JSON:    JSONOptions{Enabled: true},
			},
			want: &ConsoleOptions{
				Enabled: true,
				Target:  TargetStdout,
				Format:  DefaultPatternFormat,
				Color:   ColorAlways,
				Level:   LevelDebug,
				JSON: JSONOptions{
					Enabled:      true,
					ExcludedKeys: []string{"caller"},
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			merged := mergeConsoleOptions(tc.opts, base)

			// then
			assert.Equal(t, tc.want, merged)
			assert.NotSame(t, base, merged)
			if tc.opts != nil {
				assert.NotSame(t, tc.opts, merged)
			}
		})
	}
}

func TestMergeFileOptions(t *testing.T) {
	base := &FileOptions{
		Enabled:  true,
		FileName: "base.log",
		FilePath: "/var/log/anyproject",
		Format:   DefaultPatternFormat,
		Level:    LevelDebug,
		Rotation: Rotation{
			Enabled:     true,
			MaxFileSize: "20MB",
		},
		JSON: JSONOptions{
			Enabled:      true,
			ExcludedKeys: []string{"caller"},
		},
	}

	testCases := []struct {
		name string
		opts *FileOptions
		want *FileOptions
	}{
		{
			name: "nil opts copies base",
			opts: nil,
			want: base,
		},
		{
			name: "zero fields inherit from base",
			opts: &FileOptions{
				Enabled: false,
				Format:  "   ",
			},
			want: &FileOptions{
				Enabled:  false,
				FileName: "base.log",
				FilePath: "/var/log/anyproject",
				Format:   DefaultPatternFormat,
				Level:    LevelDebug,
			},
		},
		{
			name: "explicit fields override base",
			opts: &FileOptions{
				Enabled:  true,
				FileName: "app.log",
				FilePath: "/tmp/logs",
				Format:   "%s%n",
				Level:    LevelWarn,
				Rotation: Rotation{
					Enabled:        true,
					MaxFileSize:    "5MB",
					MaxBackupIndex: 3,
				},
			},
			want: &FileOptions{
				Enabled:  true,
				FileName: "app.log",
				FilePath: "/tmp/logs",
				Format:   "%s%n",
				Level:    LevelWarn,
				Rotation: Rotation{
					Enabled:        true,
					MaxFileSize:    "5MB",
					MaxBackupIndex: 3,
				},
			},
		},
		{
			name: "enabled rotation inherits empty MaxFileSize from base",
			opts: &FileOptions{
				Enabled:  true,
				Rotation: Rotation{Enabled: true},
			},
			want: &FileOptions{
				Enabled:  true,
				FileName: "base.log",
				FilePath: "/var/log/anyproject",
				Format:   DefaultPatternFormat,
				Level:    LevelDebug,
				Rotation: Rotation{
					Enabled:     true,
					MaxFileSize: "20MB",
				},
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			merged := mergeFileOptions(tc.opts, base)

			// then
			assert.Equal(t, tc.want, merged)
			assert.NotSame(t, base, merged)
			if tc.opts != nil {
				assert.NotSame(t, tc.opts, merged)
			}
		})
	}
}

func TestCloneJSONOptions(t *testing.T) {
	// given
	orig := JSONOptions{
		Enabled:             true,
		ExcludedKeys:        []string{"caller"},
		ExcludedContextKeys: []string{"secret"},
		KeyOverrides:        map[string]string{"level": "severity"},
		AdditionalFields:    map[string]any{"env": "prod"},
	}

	// when
	cloned := cloneJSONOptions(orig)
	orig.ExcludedKeys[0] = "changed"
	orig.ExcludedContextKeys[0] = "changed"
	orig.KeyOverrides["level"] = "changed"
	orig.AdditionalFields["env"] = "dev"

	// then
	assert.True(t, cloned.Enabled)
	assert.Equal(t, []string{"caller"}, cloned.ExcludedKeys)
	assert.Equal(t, []string{"secret"}, cloned.ExcludedContextKeys)
	assert.Equal(t, map[string]string{"level": "severity"}, cloned.KeyOverrides)
	assert.Equal(t, map[string]any{"env": "prod"}, cloned.AdditionalFields)
}

func TestConfig_JSON(t *testing.T) {
	// given
	input := `{
		"level": "debug",
		"include-caller": true,
		"handlers": ["console", "file"],
		"console": {
			"enabled": true,
			"target": "stderr",
			"color": "never",
			"level": "warn"
		},
		"file": {
			"enabled": true,
			"file-name": "app.log",
			"file-path": "/tmp",
			"level": "info"
		},
		"package": {
			"go.codnect.io/anyproject": {
				"level": "trace",
				"use-parent-handlers": true,
				"handlers": ["file"]
			}
		}
	}`
	want := &Config{
		Level:         LevelDebug,
		IncludeCaller: true,
		Handlers:      []string{ConsoleHandlerName, FileHandlerName},
		Console: &ConsoleOptions{
			Enabled: true,
			Target:  TargetStderr,
			Color:   ColorNever,
			Level:   LevelWarn,
		},
		File: &FileOptions{
			Enabled:  true,
			FileName: "app.log",
			FilePath: "/tmp",
			Level:    LevelInfo,
		},
		Package: map[string]*PackageConfig{
			"go.codnect.io/anyproject": {
				Level:             LevelTrace,
				UseParentHandlers: true,
				Handlers:          []string{FileHandlerName},
			},
		},
	}

	var cfg Config

	// when
	err := json.Unmarshal([]byte(input), &cfg)

	// then
	require.NoError(t, err)
	assert.Equal(t, want, &cfg)
}
