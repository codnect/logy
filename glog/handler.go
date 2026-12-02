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
	"errors"
	"sync"
)

// Predefined handler names.
//
// These names are reserved and cannot be used by custom handlers.
const (
	// ConsoleHandlerName identifies the console handler.
	ConsoleHandlerName = "console"
	// FileHandlerName identifies the file handler.
	FileHandlerName = "file"
	// SyslogHandlerName identifies the syslog handler.
	SyslogHandlerName = "syslog"
)

var (
	// handlers contains the registered handlers by name.
	handlers = map[string]handlerRegistration{}

	// handlerMu protects access to handlers.
	handlerMu sync.RWMutex
)

// handlerRegistration contains a handler and its configuration function.
type handlerRegistration struct {
	// handler is the registered log handler.
	handler Handler

	// applyConfig applies configuration to the handler.
	applyConfig func(cfg any) error
}

// Handler processes log records.
type Handler interface {
	// IsLoggable reports whether the record should be handled.
	IsLoggable(record Record) bool

	// Handle processes a log record.
	Handle(ctx context.Context, record Record) error
}

func init() {
	register[ConsoleOptions](ConsoleHandlerName, NewConsoleHandler(DefaultConsoleOptions()))
}

// Register registers a configurable handler with the given name.
//
// Predefined handler names are reserved and cannot be registered.
func Register[C any, H interface {
	Handler
	Configure(opts C) error
}](name string, handler H) {
	handlerMu.Lock()
	defer handlerMu.Unlock()

	if name == ConsoleHandlerName || name == FileHandlerName || name == SyslogHandlerName {
		panic("logy: 'console', 'file' and 'syslog' handler names are reserved and cannot be registered")
	}

	handlers[name] = handlerRegistration{
		handler: handler,
		applyConfig: func(cfg any) error {
			opts, ok := cfg.(C)
			if !ok {
				return errors.New("invalid config type for handler " + name)
			}

			return handler.Configure(opts)
		},
	}
}

func register[C any, H interface {
	Handler
	Configure(opts C) error
}](name string, handler H) {
	handlerMu.Lock()
	defer handlerMu.Unlock()

	handlers[name] = handlerRegistration{
		handler: handler,
		applyConfig: func(cfg any) error {
			opts, ok := cfg.(C)
			if !ok {
				return errors.New("invalid config type for handler " + name)
			}

			return handler.Configure(opts)
		},
	}
}
