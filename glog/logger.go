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
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// RootLoggerName is the name of the root of the logger hierarchy.
	RootLoggerName = "root"
)

var (
	rootLogger    = newLogger(RootLoggerName, LevelTrace, nil)
	defaultLogger atomic.Pointer[Logger]

	// loggerCache is the registry of all named loggerCache, guarded by loggerCacheMu.
	loggerCache = map[string]*Logger{
		RootLoggerName: rootLogger,
	}
	loggerCacheMu sync.RWMutex
)

func init() {
	defaultLogger.Store(rootLogger)
}

// namedHandler is a handler registered on a logger under a name.
type namedHandler struct {
	name    string
	handler Handler
}

// handlerList is an immutable snapshot of a logger's handlers. It is
// replaced as a whole on change (copy-on-write), so logging never locks.
type handlerList []namedHandler

// Logger writes records to its handlers.
//
// Loggers form a hierarchy by name (for example "a/b" is a child of "a").
// A logger without an explicit level or handlers inherits them from the
// nearest ancestor that has them.
type Logger struct {
	name           string
	level          atomic.Int32 // 0 means "inherit from parent"
	includesCaller atomic.Bool
	handlers       atomic.Pointer[handlerList]

	parent    *Logger
	children  map[string]*Logger
	isDefault bool

	mu sync.RWMutex
}

// New returns the logger named after the package of the calling function.
func New() *Logger {
	pcs := make([]uintptr, 1)
	runtime.Callers(2, pcs[:])
	frame, _ := runtime.CallersFrames(pcs).Next()
	return getOrCreateLogger(packageOf(frame.Function), "")
}

// packageOf extracts the import path from a fully qualified function name
// such as "codnect.io/logy/glog.(*Logger).Info".
func packageOf(function string) string {
	slash := strings.LastIndexByte(function, '/')
	dot := strings.IndexByte(function[slash+1:], '.')
	if dot < 0 {
		return function
	}

	return function[:slash+1+dot]
}

// For returns the logger named after type T, in the form "pkg/path.Type".
func For[T any]() *Logger {
	typ := reflect.TypeOf((*T)(nil)).Elem()

	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	if typ.PkgPath() == "" || typ.Name() == "" {
		panic("requires a named type")
	}

	return getOrCreateLogger(typ.PkgPath(), typ.Name())
}

// Named returns the logger with the given name, creating it if needed.
func Named(name string) *Logger {
	return getOrCreateLogger(name, "")
}

// getOrCreateLogger returns the logger for the given package and type,
// creating the logger hierarchy if needed.
func getOrCreateLogger(pkg string, typeName string) *Logger {
	configMu.Lock()
	cfg := config
	configMu.Unlock()

	defer loggerCacheMu.Unlock()
	loggerCacheMu.Lock()

	loggerName := pkg
	if typeName != "" {
		loggerName = fmt.Sprintf("%s.%s", pkg, typeName)
	}

	if logger, ok := loggerCache[loggerName]; ok {
		return logger
	}

	names := strings.Split(pkg, "/")
	if typeName != "" {
		names = append(names, typeName)
	}

	logger := rootLogger
	loggerName = ""

	for index, value := range names {
		if loggerName == "" {
			loggerName = value
		} else if len(names)-1 == index && typeName != "" {
			loggerName = fmt.Sprintf("%s.%s", pkg, typeName)
		} else {
			loggerName = fmt.Sprintf("%s/%s", loggerName, value)
		}

		childLogger, ok := logger.getChildLogger(loggerName)

		if !ok {
			logger = logger.createChildLogger(loggerName)
			logger.applyConfig(cfg)
		} else {
			logger = childLogger
		}

		if _, exists := loggerCache[loggerName]; !exists {
			loggerCache[loggerName] = logger
		}
	}

	return logger
}

// newLogger creates a logger. A level of 0 makes it inherit its parent's.
func newLogger(name string, level Level, parent *Logger) *Logger {
	logger := &Logger{
		name:     name,
		parent:   parent,
		children: map[string]*Logger{},
	}

	logger.includesCaller.Store(false)
	logger.level.Store(int32(level))
	return logger
}

func (l *Logger) createChildLogger(name string) *Logger {
	defer l.mu.Unlock()
	l.mu.Lock()

	logger := newLogger(name, LevelInfo, l)
	l.children[name] = logger
	return logger
}

func (l *Logger) getChildLogger(name string) (*Logger, bool) {
	defer l.mu.Unlock()
	l.mu.Lock()

	if logger, ok := l.children[name]; ok {
		return logger, true
	}

	return nil, false
}

func (l *Logger) applyConfig(config *Config) {
	l.includesCaller.Store(config.IncludeCaller)

	if conf, exists := config.Package[l.name]; exists {
		l.SetLevel(conf.Level)
		l.prepareHandlers(conf.Handlers, conf.UseParentHandlers)
	} else {
		l.SetLevel(l.parent.Level())
		l.prepareHandlers(nil, true)
	}

	for _, child := range l.children {
		child.onConfigure(config)
	}
}

func (l *Logger) onConfigure(conf *Config) {
	if l.name == RootLoggerName {
		l.SetLevel(conf.Level)
		l.includesCaller.Store(conf.IncludeCaller)
		l.prepareHandlers(nil, false)

		for _, child := range l.children {
			child.onConfigure(config)
		}
	} else {
		l.applyConfig(conf)
	}
}

// prepareHandlers prepares the logger's handler list by resolving the given
// handler names and optionally including inherited handlers.
// Duplicate handlers are ignored, and the resulting list is published atomically.
func (l *Logger) prepareHandlers(handlerNames []string, useParentHandlers bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	var parentHandlers handlerList

	if useParentHandlers && l.parent != nil {
		parentHandlers = l.parent.activeHandlers()
	}

	logHandlers := make(handlerList, 0, len(parentHandlers)+len(handlerNames))
	seen := make(map[string]struct{}, cap(logHandlers))

	for _, entry := range parentHandlers {
		logHandlers = append(logHandlers, entry)
		seen[entry.name] = struct{}{}
	}

	handlerMu.RLock()
	defer handlerMu.RUnlock()

	for _, handlerName := range handlerNames {
		name := strings.TrimSpace(handlerName)

		if _, exists := seen[name]; exists {
			continue
		}

		if registration, exists := handlers[name]; exists {
			logHandlers = append(logHandlers, namedHandler{
				name:    name,
				handler: registration.handler,
			})

			seen[name] = struct{}{}
		}
	}

	l.handlers.Store(&logHandlers)
}

// Name returns the logger's name.
func (l *Logger) Name() string {
	return l.name
}

// Level returns the effective level: the logger's own, or the nearest
// ancestor's if it has none.
func (l *Logger) Level() Level {
	for logger := l; logger != nil; logger = logger.parent {
		if level := Level(logger.level.Load()); level != 0 {
			return level
		}
	}

	return LevelInfo
}

// SetLevel sets the logger's level. It returns ErrInvalidLevel if level is
// not a defined level.
func (l *Logger) SetLevel(level Level) error {
	if !level.IsValid() {
		return fmt.Errorf("invalid level: %d", int(level))
	}

	l.level.Store(int32(level))
	return nil
}

// Enabled reports whether records at the given level would be logged.
func (l *Logger) Enabled(level Level) bool {
	return level.IsValid() && level <= l.Level()
}

// activeHandlers returns the handlers that receive this logger's records:
// its own, or the nearest ancestor's if it has none.
func (l *Logger) activeHandlers() handlerList {
	for logger := l; logger != nil; logger = logger.parent {
		if list := logger.handlers.Load(); list != nil && len(*list) > 0 {
			return *list
		}
	}

	return nil
}

// Debug logs a message at debug level.
func (l *Logger) Debug(msg string, args ...any) {
	_ = l.logDepth(1, nil, LevelDebug, msg, args...)
}

// DebugContext logs a message at debug level with the given context.
func (l *Logger) DebugContext(ctx context.Context, msg string, args ...any) {
	_ = l.logDepth(1, ctx, LevelDebug, msg, args...)
}

// Error logs a message at error level.
func (l *Logger) Error(msg string, args ...any) {
	_ = l.logDepth(1, nil, LevelError, msg, args...)
}

// ErrorContext logs a message at error level with the given context.
func (l *Logger) ErrorContext(ctx context.Context, msg string, args ...any) {
	_ = l.logDepth(1, ctx, LevelError, msg, args...)
}

// Info logs a message at info level.
func (l *Logger) Info(msg string, args ...any) {
	_ = l.logDepth(1, nil, LevelInfo, msg, args...)
}

// InfoContext logs a message at info level with the given context.
func (l *Logger) InfoContext(ctx context.Context, msg string, args ...any) {
	_ = l.logDepth(1, ctx, LevelInfo, msg, args...)
}

// Log logs a message at the given level.
func (l *Logger) Log(level Level, msg string, args ...any) error {
	return l.logDepth(1, nil, level, msg, args...)
}

// LogContext logs a message at the given level with the given context.
func (l *Logger) LogContext(ctx context.Context, level Level, msg string, args ...any) error {
	return l.logDepth(1, ctx, level, msg, args...)
}

// Warn logs a message at warn level.
func (l *Logger) Warn(msg string, args ...any) {
	_ = l.logDepth(1, nil, LevelWarn, msg, args...)
}

// WarnContext logs a message at warn level with the given context.
func (l *Logger) WarnContext(ctx context.Context, msg string, args ...any) {
	_ = l.logDepth(1, ctx, LevelWarn, msg, args...)
}

// logDepth logs a message at the given level using the specified caller depth.
func (l *Logger) logDepth(depth int, ctx context.Context, level Level, msg string, args ...any) error {
	if !level.IsValid() {
		return fmt.Errorf("invalid level: %d", int(level))
	}

	if level > l.Level() {
		return nil
	}

	var activeHandlers handlerList
	if !l.isDefault {
		activeHandlers = l.activeHandlers()

		if len(activeHandlers) == 0 {
			return nil
		}
	}

	used := 0
	if len(args) != 0 {
		msg, used = l.expandMessage(msg, args)
	}

	record := Record{
		Time:    time.Now(),
		Level:   level,
		Message: msg,
		Logger:  l.name,
		Caller:  Caller{},
	}

	if len(args) != 0 && used == len(args)-1 {
		if err, isError := args[used].(error); isError {
			l.includeStackTrace(depth+1, &record)
			record.Error = err
		} else if l.shouldContainCaller() {
			l.includeCaller(depth+1, &record)
		}
	} else if l.shouldContainCaller() {
		l.includeCaller(depth+1, &record)
	}

	if l.isDefault {
		if record.Logger == "" {
			return nil
		}

		activeHandlers = getOrCreateLogger(record.Logger, "").activeHandlers()
	}

	var errs []error

	for _, entry := range activeHandlers {
		if !entry.handler.IsLoggable(record) {
			continue
		}

		if err := entry.handler.Handle(ctx, record); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// shouldContainCaller reports whether caller information should be included.
func (l *Logger) shouldContainCaller() bool {
	return l.isDefault || l.includesCaller.Load()
}

// includeCaller captures the caller information and attaches it to record.
func (l *Logger) includeCaller(depth int, record *Record) {
	stack := captureStacktrace(depth+1, stackTraceFirst)
	defer stack.free()

	frame, _ := stack.next()

	record.Caller.defined = true
	record.Caller.function = frame.Function
	record.Caller.line = frame.Line
	record.Caller.file = frame.File

	if l.isDefault {
		record.Logger = record.Caller.Package()
	}
}

// includeStackTrace captures the current stack trace and attaches it to record.
func (l *Logger) includeStackTrace(depth int, record *Record) {
	var buf []byte

	stack := captureStacktrace(depth+1, stackTraceFull)
	defer stack.free()

	frame, more := stack.next()

	formatFrame(&buf, 0, frame)

	if l.shouldContainCaller() {
		record.Caller.defined = true
		record.Caller.function = frame.Function
		record.Caller.line = frame.Line
		record.Caller.file = frame.File
	}

	i := 1
	for frame, more = stack.next(); more; frame, more = stack.next() {
		formatFrame(&buf, i, frame)
	}

	record.StackTrace = string(buf)
}

// expandMessage expands placeholders in msg using the given arguments
// and returns the resulting message and the number of arguments consumed.
func (l *Logger) expandMessage(msg string, args ...any) (string, int) {
	buf := newBuffer()
	defer buf.Free()

	i := 0
	argIndex := 0

	for j := 0; j < len(msg); j++ {
		if msg[j] == '{' && j+1 < len(msg) {
			buf.AppendString(msg[i:j])

			if msg[j+1] == '}' {
				if argIndex >= len(args) {
					buf.AppendByte('{')
					buf.AppendByte('}')
				} else {
					buf.AppendAny(args[argIndex])
					argIndex++
				}
			} else {
				buf.AppendByte(msg[j+1])
			}

			j++
			i = j + 1
		}
	}

	if i == 0 {
		return msg, argIndex
	}

	buf.AppendString(msg[i:])
	return buf.String(), argIndex
}
