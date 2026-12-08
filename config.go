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
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var (
	// config holds the currently active logging configuration.
	config = DefaultConfig()

	// configMu protects access to the logging configuration.
	configMu sync.RWMutex

	// loadMu serializes LoadConfig calls. Handlers are configured while only
	// loadMu is held, so that Configure can create loggers, which needs
	// configMu.
	loadMu sync.Mutex
)

// Config defines the logging configuration, including the default log level,
// caller information and handler-specific options.
type Config struct {
	// Level is the default logging severity level.
	Level Level `json:"level" yaml:"level"`

	// IncludeCaller indicates whether caller information should be included.
	IncludeCaller bool `json:"include-caller" yaml:"include-caller"`

	// Handlers contains handler-specific configuration options by name.
	Handlers map[string]any `json:"handlers" yaml:"handlers"`

	// Package overrides levels and handler routing by fully qualified logger name.
	Package map[string]*PackageConfig `json:"package" yaml:"package"`
}

// PackageConfig overrides logging options for a logger and its descendants.
type PackageConfig struct {
	// Level sets this logger's severity threshold. Zero inherits from its parent.
	Level Level `json:"level" yaml:"level"`
	// UseParentHandlers adds the parent's handlers to a non-empty Handlers list.
	UseParentHandlers bool `json:"use-parent-handlers" yaml:"use-parent-handlers"`
	// Handlers selects registered handlers by name. An empty list inherits the parent's.
	Handlers []string `json:"handlers" yaml:"handlers"`
}

// DefaultConfig returns a new configuration with default logging options.
func DefaultConfig() *Config {
	return &Config{
		Level:         LevelInfo,
		IncludeCaller: false,
		Handlers: map[string]any{
			ConsoleHandlerName: DefaultConsoleOptions(),
			FileHandlerName:    DefaultFileOptions(),
		},
	}
}

// LoadConfig validates and applies the given logging configuration.
//
// A zero level is inherited from the current configuration.
//
// Handlers lists the handlers of the root logger with their options and
// replaces the current list. A nil Handlers keeps the current list, and an
// empty one leaves the root logger without handlers. Handler options can be
// given as the handler's option type, a pointer to it, or a value decoded
// from JSON or YAML such as map[string]any. The latter is merged onto the
// handler's current options, and unknown fields are reported as errors.
//
// If a handler fails to apply its options, the handlers configured before
// it are restored and the current configuration stays in effect. Package
// configurations replace the current ones. The configuration is applied to
// every existing logger, and loggers created later pick it up as well.
//
// Handlers are configured without holding the lock that guards loggers, so
// a handler's Configure may create loggers, but it must not call LoadConfig.
func LoadConfig(cfg *Config) error {
	if cfg == nil {
		return errors.New("logy: config cannot be nil")
	}

	loadMu.Lock()
	defer loadMu.Unlock()

	configMu.RLock()
	current := config
	configMu.RUnlock()

	updated := &Config{
		Level:         cfg.Level,
		IncludeCaller: cfg.IncludeCaller,
		Handlers:      make(map[string]any, len(cfg.Handlers)),
		Package:       make(map[string]*PackageConfig, len(cfg.Package)),
	}

	if updated.Level == 0 {
		updated.Level = current.Level
	}

	if !updated.Level.IsValid() {
		return fmt.Errorf("logy: invalid level: %d", int(updated.Level))
	}

	for name, pkg := range cfg.Package {
		if err := validatePackageName(name); err != nil {
			return err
		}

		if pkg == nil {
			continue
		}

		if pkg.Level != 0 && !pkg.Level.IsValid() {
			return fmt.Errorf("logy: invalid level %d for package %q", int(pkg.Level), name)
		}

		copied := *pkg
		copied.Handlers = append([]string(nil), pkg.Handlers...)
		updated.Package[name] = &copied
	}

	if err := validatePackages(updated); err != nil {
		return err
	}

	if cfg.Handlers == nil {
		for name, opts := range current.Handlers {
			updated.Handlers[name] = opts
		}
	} else {
		decoded, err := configureHandlers(cfg.Handlers, current.Handlers)
		if err != nil {
			return err
		}

		for name, opts := range decoded {
			updated.Handlers[name] = opts
		}
	}

	configMu.Lock()
	defer configMu.Unlock()

	config = updated
	configureLoggers(updated)
	return nil
}

// validatePackageName reports an error if name is empty, reserved for the
// root logger, or contains empty path segments.
func validatePackageName(name string) error {
	if name == "" {
		return errors.New("logy: package name cannot be empty")
	}

	if strings.TrimSpace(name) == RootLoggerName {
		return fmt.Errorf("logy: package name %q is reserved", RootLoggerName)
	}

	for _, part := range strings.Split(name, "/") {
		if strings.TrimSpace(part) == "" {
			return fmt.Errorf("logy: package name %q cannot contain empty path segments", name)
		}
	}

	return nil
}

// validatePackages reports an error if a package configuration refers to a
// handler that is neither registered nor configured.
func validatePackages(cfg *Config) error {
	handlerMu.RLock()
	defer handlerMu.RUnlock()

	for pkgName, pkg := range cfg.Package {
		for _, handlerName := range pkg.Handlers {
			name := strings.TrimSpace(handlerName)

			if _, exists := handlers[name]; !exists {
				return fmt.Errorf("logy: unknown handler %q in package %q", name, pkgName)
			}
		}
	}

	return nil
}

// configureHandlers decodes the given handler options and applies them to
// the registered handlers. All options are decoded and validated before any
// handler is configured. Options decoded from JSON or YAML are merged onto
// the handler's current options. It returns the decoded options.
func configureHandlers(options map[string]any, current map[string]any) (map[string]any, error) {
	handlerMu.RLock()

	registrations := make(map[string]handlerRegistration, len(handlers))
	for name, registration := range handlers {
		registrations[name] = registration
	}

	handlerMu.RUnlock()

	normalized := make(map[string]any, len(options))
	for rawName, opts := range options {
		name := strings.TrimSpace(rawName)
		if _, duplicate := normalized[name]; duplicate {
			return nil, fmt.Errorf("logy: duplicate handler %q", name)
		}
		normalized[name] = opts
	}

	names := sortedKeys(normalized)
	decoded := make(map[string]any, len(normalized))

	for _, name := range names {
		registration, exists := registrations[name]
		if !exists {
			return nil, fmt.Errorf("logy: unknown handler %q", name)
		}

		base, exists := current[name]
		if !exists {
			base, _ = registration.current()
		}

		opts, err := registration.decode(normalized[name], base)
		if err != nil {
			return nil, err
		}

		decoded[name] = opts
	}

	applied := []string{}
	for _, name := range names {
		if err := registrations[name].applyConfig(decoded[name]); err != nil {
			errs := []error{fmt.Errorf("logy: failed to configure handler %q: %w", name, err)}
			for i := len(applied) - 1; i >= 0; i-- {
				n := applied[i]

				// A handler that LoadConfig has never configured keeps the
				// options it was created with, which cannot be restored.
				previous, configured := registrations[n].current()
				if !configured {
					continue
				}

				if rollbackErr := registrations[n].applyConfig(previous); rollbackErr != nil {
					errs = append(errs, fmt.Errorf("logy: rollback handler %q: %w", n, rollbackErr))
				}
			}
			return nil, errors.Join(errs...)
		}
		applied = append(applied, name)
	}
	for _, name := range names {
		registrations[name].commit(decoded[name])
	}

	return decoded, nil
}

// configureLoggers applies the configuration to the root logger and to
// every logger in its hierarchy.
func configureLoggers(cfg *Config) {
	loggerCacheMu.RLock()
	defer loggerCacheMu.RUnlock()

	rootLogger.applyConfig(cfg)
	resetMaxLevel(cfg)
}

// sortedKeys returns the keys of m in sorted order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}

	sort.Strings(keys)
	return keys
}
