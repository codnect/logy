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

package glog

import (
	"errors"
	"fmt"
	"sync"
)

var (
	// config holds the currently active logging configuration.
	config = DefaultConfig()

	// configMu protects access to the logging configuration.
	configMu sync.RWMutex
)

// Config defines the logging configuration, including the default log level,
// caller information and handler-specific options.
type Config struct {
	// Level is the default logging severity level.
	Level Level `json:"level" yaml:"level"`

	// IncludeCaller indicates whether caller information should be included.
	IncludeCaller bool `json:"include_caller" yaml:"include_caller"`

	// Handlers contains handler-specific configuration options by name.
	Handlers map[string]any `json:"handlers" yaml:"handlers"`

	Package map[string]*PackageConfig `json:"package" yaml:"package"`
}

type PackageConfig struct {
	Level             Level    `json:"level" xml:"level" yaml:"level"`
	UseParentHandlers bool     `json:"use-parent-handlers" xml:"use-parent-handlers" yaml:"use-parent-handlers"`
	Handlers          []string `json:"handlers" xml:"handlers" yaml:"handlers"`
}

// DefaultConfig returns a new configuration with default logging options.
func DefaultConfig() *Config {
	return &Config{
		Level:         LevelTrace,
		IncludeCaller: false,
		Handlers: map[string]any{
			ConsoleHandlerName: DefaultConsoleOptions(),
			FileHandlerName:    DefaultFileOptions(),
			SyslogHandlerName:  DefaultSyslogOptions(),
		},
	}
}

// LoadConfig validates and applies the given logging configuration.
//
// Unspecified levels and handler options are inherited from the current
// configuration.
func LoadConfig(cfg *Config) error {
	if cfg == nil {
		return errors.New("glog: config cannot be nil")
	}

	configMu.Lock()
	defer configMu.Unlock()

	updated := &Config{
		Level:         cfg.Level,
		IncludeCaller: cfg.IncludeCaller,
		Handlers:      cfg.Handlers,
	}

	if updated.Level == 0 {
		updated.Level = config.Level
	}

	if !updated.Level.IsValid() {
		return fmt.Errorf("glog: invalid level: %d", int(updated.Level))
	}

	if updated.Handlers == nil {
		updated.Handlers = config.Handlers
	}

	if err := configureHandlers(updated); err != nil {
		return err
	}

	if err := configureLoggers(updated); err != nil {
		return err
	}

	config = updated
	return nil
}

// configureHandlers applies handler-specific configuration options
// to the registered handlers.
func configureHandlers(cfg *Config) error {
	handlerMu.RLock()

	registrations := make(map[string]handlerRegistration, len(handlers))
	for name, registration := range handlers {
		registrations[name] = registration
	}

	handlerMu.RUnlock()

	// Validate handler names before applying configuration.
	for name := range cfg.Handlers {
		if _, exists := registrations[name]; !exists {
			return fmt.Errorf("glog: unknown handler %q", name)
		}
	}

	var errs []error

	for name, opts := range cfg.Handlers {
		registration := registrations[name]

		if err := registration.applyConfig(opts); err != nil {
			errs = append(errs, fmt.Errorf(
				"glog: failed to configure handler %q: %w",
				name,
				err,
			))
		}
	}

	return errors.Join(errs...)
}

// configureLoggers applies the logging configuration to the root logger
// and replaces its active handlers with the configured handlers.
func configureLoggers(cfg *Config) error {
	handlerMu.RLock()

	updated := make(handlerList, 0, len(cfg.Handlers))

	for name := range cfg.Handlers {
		registration, exists := handlers[name]
		if !exists {
			handlerMu.RUnlock()
			return fmt.Errorf("glog: unknown handler %q", name)
		}

		updated = append(updated, namedHandler{
			name:    name,
			handler: registration.handler,
		})
	}

	handlerMu.RUnlock()

	rootLogger.mu.Lock()
	defer rootLogger.mu.Unlock()

	rootLogger.level.Store(int32(cfg.Level))
	rootLogger.includesCaller.Store(cfg.IncludeCaller)
	rootLogger.handlers.Store(&updated)

	return nil
}
