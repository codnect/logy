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
	"fmt"
	"io"
	"strings"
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
)

var (
	consoleHandler = &ConsoleHandler{}
	fileHandler    = &FileHandler{}

	// handlers holds all registered handlers by name, guarded by handlerMu.
	handlers = map[string]Handler{
		ConsoleHandlerName: consoleHandler,
		FileHandlerName:    fileHandler,
	}

	handlerMu sync.RWMutex
)

// Handler processes log records.
type Handler interface {
	// IsLoggable reports whether the record should be handled.
	IsLoggable(record Record) bool

	// Handle processes a log record.
	Handle(ctx context.Context, record Record) error
}

// Register registers a custom handler with a unique name.
//
// Names are trimmed; empty names, predefined handler names ("console" and
// "file"), duplicate names, and nil handlers panic. A registered handler
// receives records once it is included in Config.Handlers or a package's
// Handlers via LoadConfig.
func Register(name string, handler Handler) {
	name = strings.TrimSpace(name)
	if name == "" {
		panic("logy: empty handler name")
	}

	if name == ConsoleHandlerName || name == FileHandlerName {
		panic(fmt.Sprintf("logy: handler name %q is reserved", name))
	}

	if handler == nil || isNilPointer(handler) {
		panic("logy: nil handler")
	}

	handlerMu.Lock()
	defer handlerMu.Unlock()

	if _, exists := handlers[name]; exists {
		panic(fmt.Sprintf("logy: handler %q already registered", name))
	}

	handlers[name] = handler
}

// Close closes every registered handler that implements io.Closer and returns
// any errors joined. Handlers that support reconfiguration, such as the
// built-in file handler, can be reopened by a subsequent LoadConfig call.
func Close() error {
	handlerMu.RLock()
	closers := make([]io.Closer, 0, len(handlers))
	for _, handler := range handlers {
		if closer, ok := handler.(io.Closer); ok {
			closers = append(closers, closer)
		}
	}
	handlerMu.RUnlock()

	var errs []error
	for _, closer := range closers {
		if err := closer.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// lookupHandler returns the handler registered under name.
func lookupHandler(name string) (Handler, bool) {
	handlerMu.RLock()
	handler, ok := handlers[name]
	handlerMu.RUnlock()
	return handler, ok
}
