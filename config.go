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
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

var (
	// config holds the currently active logging configuration.
	config = DefaultConfig()

	// configMu protects access to the logging configuration.
	configMu sync.RWMutex
)

func init() {
	if err := loadConfig(DefaultConfig()); err != nil {
		panic("logy: failed to load default config: " + err.Error())
	}
}

// Config defines the logging configuration, including the default log level,
// caller information, handler-specific options and package overrides.
type Config struct {
	// Level is the default logging severity level.
	Level Level `json:"level" yaml:"level"`

	// IncludeCaller indicates whether caller information should be included.
	IncludeCaller bool `json:"include-caller" yaml:"include-caller"`

	// Handlers lists the handler names attached to the root logger.
	Handlers []string `json:"handlers" yaml:"handlers"`

	// Console configures the built-in console handler.
	Console *ConsoleOptions `json:"console" yaml:"console"`

	// File configures the built-in file handler.
	File *FileOptions `json:"file" yaml:"file"`

	// Package overrides levels and handler routing by logger name.
	Package map[string]*PackageConfig `json:"package" yaml:"package"`
}

// PackageConfig overrides logging options for a logger and its descendants.
type PackageConfig struct {
	// Level sets this logger's severity threshold. Zero inherits from its parent.
	Level Level `json:"level" yaml:"level"`

	// UseParentHandlers includes the parent's handlers alongside Handlers.
	UseParentHandlers bool `json:"use-parent-handlers" yaml:"use-parent-handlers"`

	// Handlers selects handlers by name. When empty, the parent's handlers are inherited.
	Handlers []string `json:"handlers" yaml:"handlers"`
}

// DefaultConfig returns a new configuration with default logging options.
func DefaultConfig() *Config {
	return &Config{
		Level:         LevelInfo,
		IncludeCaller: false,
		Handlers:      []string{ConsoleHandlerName},
		Console:       DefaultConsoleOptions(),
		File:          DefaultFileOptions(),
		Package:       map[string]*PackageConfig{},
	}
}

// LoadConfig validates and applies cfg as the active logging configuration.
//
// Zero fields in cfg, Console, and File inherit values from the currently
// active configuration. When JSON.Enabled or Rotation.Enabled is true, nil or
// empty sub-fields (JSON slices/maps and Rotation.MaxFileSize) inherit from
// the current configuration; boolean fields (Enabled, IncludeCaller,
// RotateOnStart) are applied as provided so they can be disabled explicitly.
// A nil Handlers slice keeps the current handler list (auto-adding "file" when
// File.Enabled is true and removing it when File.Enabled is false), while an
// empty non-nil slice detaches all handlers from the root logger. A nil
// Package map keeps the current package overrides; an empty non-nil map clears
// them. If configuring a handler fails, the previous configuration remains
// active.
func LoadConfig(cfg *Config) error {
	if err := loadConfig(cfg); err != nil {
		return fmt.Errorf("logy: %w", err)
	}

	return nil
}

// loadConfig validates and applies cfg with unprefixed error messages so
// callers at package boundaries add the "logy: " prefix once.
func loadConfig(cfg *Config) error {
	if cfg == nil {
		return errors.New("nil config")
	}

	configMu.Lock()
	defer configMu.Unlock()

	level := cfg.Level
	if level == 0 {
		level = config.Level
	}

	if !level.IsValid() {
		return fmt.Errorf("invalid level %d", int(level))
	}

	handlerNames := cfg.Handlers
	if handlerNames == nil {
		handlerNames = config.Handlers
	}

	normalizedHandlers, err := validateHandlers(handlerNames)
	if err != nil {
		return err
	}

	if cfg.Handlers == nil && cfg.File != nil {
		if cfg.File.Enabled && !slices.Contains(normalizedHandlers, FileHandlerName) {
			normalizedHandlers = append(normalizedHandlers, FileHandlerName)
		} else if !cfg.File.Enabled {
			normalizedHandlers = slices.DeleteFunc(normalizedHandlers, func(name string) bool {
				return name == FileHandlerName
			})
		}
	}

	packages, err := normalizePackages(cfg.Package, config.Package)
	if err != nil {
		return err
	}

	consoleOpts := mergeConsoleOptions(cfg.Console, config.Console)
	fileOpts := mergeFileOptions(cfg.File, config.File)

	if err = consoleHandler.configure(*consoleOpts); err != nil {
		return fmt.Errorf("configure console handler: %w", err)
	}

	if err = fileHandler.configure(*fileOpts); err != nil {
		if rollbackErr := consoleHandler.configure(*config.Console); rollbackErr != nil {
			return errors.Join(
				fmt.Errorf("configure file handler: %w", err),
				fmt.Errorf("rollback console handler: %w", rollbackErr),
			)
		}

		return fmt.Errorf("configure file handler: %w", err)
	}

	updated := &Config{
		Level:         level,
		IncludeCaller: cfg.IncludeCaller,
		Handlers:      normalizedHandlers,
		Console:       consoleOpts,
		File:          fileOpts,
		Package:       packages,
	}

	config = updated
	applyConfigToLoggers(updated)
	return nil
}

// validateHandlers trims, deduplicates and checks that every handler name exists.
func validateHandlers(names []string) ([]string, error) {
	normalized := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))

	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			return nil, errors.New("empty handler name")
		}

		if _, exists := seen[name]; exists {
			return nil, fmt.Errorf("duplicate handler %q", name)
		}
		seen[name] = struct{}{}

		if _, ok := lookupHandler(name); !ok {
			return nil, fmt.Errorf("unknown handler %q", name)
		}

		normalized = append(normalized, name)
	}

	return normalized, nil
}

// normalizePackages validates and clones package overrides. A nil packages map
// clones base so existing overrides are preserved.
func normalizePackages(packages, base map[string]*PackageConfig) (map[string]*PackageConfig, error) {
	if packages == nil {
		copied := make(map[string]*PackageConfig, len(base))
		for name, pkg := range base {
			if pkg == nil {
				continue
			}

			cloned := *pkg
			cloned.Handlers = slices.Clone(pkg.Handlers)
			copied[name] = &cloned
		}
		return copied, nil
	}

	normalized := make(map[string]*PackageConfig, len(packages))
	for name, pkg := range packages {
		if err := validatePackageName(name); err != nil {
			return nil, err
		}

		if pkg == nil {
			continue
		}

		if pkg.Level != 0 && !pkg.Level.IsValid() {
			return nil, fmt.Errorf("package %q: invalid level %d", name, int(pkg.Level))
		}

		handlers, err := validateHandlers(pkg.Handlers)
		if err != nil {
			return nil, fmt.Errorf("package %q: %w", name, err)
		}

		normalized[name] = &PackageConfig{
			Level:             pkg.Level,
			UseParentHandlers: pkg.UseParentHandlers,
			Handlers:          handlers,
		}
	}

	return normalized, nil
}

// validatePackageName reports an error if name is empty, reserved for the
// root logger, or contains empty path segments.
func validatePackageName(name string) error {
	if name == "" {
		return errors.New("empty package name")
	}

	if strings.TrimSpace(name) == RootLoggerName {
		return fmt.Errorf("package name %q is reserved", RootLoggerName)
	}

	for _, part := range strings.Split(name, "/") {
		if strings.TrimSpace(part) == "" {
			return fmt.Errorf("package name %q cannot contain empty path segments", name)
		}
	}

	return nil
}

// mergeConsoleOptions merges opts onto base without mutating either value.
func mergeConsoleOptions(opts, base *ConsoleOptions) *ConsoleOptions {
	if opts == nil {
		copied := *base
		copied.JSON = cloneJSONOptions(base.JSON)
		return &copied
	}

	merged := *opts
	merged.JSON = mergeJSONOptions(opts.JSON, base.JSON)

	if merged.Level == 0 {
		merged.Level = base.Level
	}

	if merged.Target == 0 {
		merged.Target = base.Target
	}

	if merged.Color == 0 {
		merged.Color = base.Color
	}

	if strings.TrimSpace(merged.Format) == "" {
		merged.Format = base.Format
	}

	return &merged
}

// mergeFileOptions merges opts onto base without mutating either value.
func mergeFileOptions(opts, base *FileOptions) *FileOptions {
	if opts == nil {
		copied := *base
		copied.JSON = cloneJSONOptions(base.JSON)
		return &copied
	}

	merged := *opts
	merged.JSON = mergeJSONOptions(opts.JSON, base.JSON)

	if merged.Level == 0 {
		merged.Level = base.Level
	}

	if strings.TrimSpace(merged.Format) == "" {
		merged.Format = base.Format
	}

	if merged.FileName == "" {
		merged.FileName = base.FileName
	}

	if merged.FilePath == "" {
		merged.FilePath = base.FilePath
	}

	if merged.Rotation.Enabled && strings.TrimSpace(merged.Rotation.MaxFileSize) == "" {
		merged.Rotation.MaxFileSize = base.Rotation.MaxFileSize
	}

	return &merged
}

// mergeJSONOptions copies opts and, when opts.Enabled is true, inherits nil
// slice and map fields from base.
func mergeJSONOptions(opts, base JSONOptions) JSONOptions {
	merged := cloneJSONOptions(opts)
	if !merged.Enabled {
		return merged
	}

	if merged.ExcludedKeys == nil {
		merged.ExcludedKeys = slices.Clone(base.ExcludedKeys)
	}

	if merged.ExcludedContextKeys == nil {
		merged.ExcludedContextKeys = slices.Clone(base.ExcludedContextKeys)
	}

	if merged.KeyOverrides == nil {
		merged.KeyOverrides = maps.Clone(base.KeyOverrides)
	}

	if merged.AdditionalFields == nil {
		merged.AdditionalFields = maps.Clone(base.AdditionalFields)
	}

	return merged
}

// cloneJSONOptions returns a copy of opts with independent slice and map fields.
func cloneJSONOptions(opts JSONOptions) JSONOptions {
	return JSONOptions{
		Enabled:             opts.Enabled,
		ExcludedKeys:        slices.Clone(opts.ExcludedKeys),
		ExcludedContextKeys: slices.Clone(opts.ExcludedContextKeys),
		KeyOverrides:        maps.Clone(opts.KeyOverrides),
		AdditionalFields:    maps.Clone(opts.AdditionalFields),
	}
}

// applyConfigToLoggers updates the root logger and every logger in its
// hierarchy. Callers must hold configMu.Lock.
func applyConfigToLoggers(cfg *Config) {
	loggerCacheMu.RLock()
	defer loggerCacheMu.RUnlock()

	rootLogger.applyConfig(cfg)
	resetMaxLevel(cfg)
}
