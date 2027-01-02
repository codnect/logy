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
	rootLogger = newLogger(RootLoggerName, LevelTrace, nil)

	// maxLevel is at least as verbose as the level of every logger, so an
	// external bridge (log/slog or log) can reject disabled levels with a
	// single atomic load before inspecting the call stack.
	maxLevel atomic.Int32

	// hasPackageLevelOverrides reports whether any logger or package config
	// uses a level different from the root level. When false, slogHandler.Enabled
	// can decide without walking the call stack.
	hasPackageLevelOverrides atomic.Bool

	// loggerCache is the registry of all named loggers, guarded by loggerCacheMu.
	loggerCache = map[string]*Logger{
		RootLoggerName: rootLogger,
	}

	loggerCacheMu sync.RWMutex
)

// handlerEntry pairs a registered handler with its name.
type handlerEntry struct {
	name    string
	handler Handler
}

// handlerList is an immutable snapshot of a logger's handlers. It is
// replaced as a whole on change (copy-on-write), so logging never locks.
type handlerList []handlerEntry

// contains reports whether the list already holds a handler with the given name.
func (list handlerList) contains(name string) bool {
	for _, entry := range list {
		if entry.name == name {
			return true
		}
	}

	return false
}

// Logger writes records to its handlers.
//
// Loggers form a hierarchy by name (for example "a/b" is a child of "a").
// A logger without an explicit level or handlers inherits them from the
// nearest ancestor that has them.
type Logger struct {
	name           string
	level          atomic.Int32
	includesCaller atomic.Bool
	handlers       atomic.Pointer[handlerList]

	parent   *Logger
	children map[string]*Logger

	mu sync.RWMutex
}

// New returns the logger named after the package of the calling function.
func New() *Logger {
	var pcs [1]uintptr
	runtime.Callers(2, pcs[:])
	frame, _ := runtime.CallersFrames(pcs[:]).Next()
	return createOrGetLogger(packageOf(frame.Function), "")
}

// For returns the logger named after type T, in the form "pkg/path.Type".
func For[T any]() *Logger {
	typ := reflect.TypeFor[T]()

	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	if typ.PkgPath() == "" || typ.Name() == "" {
		panic("logy: requires a named type")
	}

	return createOrGetLogger(typ.PkgPath(), typ.Name())
}

// Named returns the logger with the given name, creating it if needed.
// Empty names and empty or whitespace-only slash-separated segments panic.
func Named(name string) *Logger {
	if name == "" {
		panic("logy: empty logger name")
	}

	return createOrGetLogger(name, "")
}

// createOrGetLogger returns the logger for pkg and optional typeName,
// creating any missing ancestors in the hierarchy along the way.
func createOrGetLogger(pkg, typeName string) *Logger {
	if pkg == "" {
		return rootLogger
	}

	loggerName := pkg
	if typeName != "" {
		loggerName = pkg + "." + typeName
	}

	loggerCacheMu.RLock()
	logger, ok := loggerCache[loggerName]
	loggerCacheMu.RUnlock()
	if ok {
		return logger
	}

	parts := strings.Split(pkg, "/")
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			panic(fmt.Sprintf("logy: logger name %q cannot contain empty path segments", loggerName))
		}
	}

	configMu.RLock()
	defer configMu.RUnlock()

	loggerCacheMu.Lock()
	defer loggerCacheMu.Unlock()

	if logger, ok = loggerCache[loggerName]; ok {
		return logger
	}

	parent := rootLogger
	current := ""

	for i, part := range parts {
		if i == 0 {
			current = part
			if part == RootLoggerName {
				continue
			}
		} else {
			current += "/" + part
		}

		parent = parent.getOrCreateChild(current)
	}

	if typeName != "" {
		parent = parent.getOrCreateChild(loggerName)
	}

	return parent
}

// loggerForFunction returns the logger of the package that declares the
// given fully qualified function, or the root logger if it is unknown or
// cannot be mapped to a valid logger path.
func loggerForFunction(function string) *Logger {
	if function == "" {
		return rootLogger
	}

	pkg := packageOf(function)
	if pkg == "" {
		return rootLogger
	}

	for _, part := range strings.Split(pkg, "/") {
		if strings.TrimSpace(part) == "" {
			return rootLogger
		}
	}

	return createOrGetLogger(pkg, "")
}

// resetMaxLevel sets maxLevel to the most verbose level configured across cfg
// and existing loggers, and tracks whether any logger differs from cfg.Level.
// Callers must hold configMu.Lock and loggerCacheMu.RLock.
func resetMaxLevel(cfg *Config) {
	level := cfg.Level
	overrides := false

	for _, pkg := range cfg.Package {
		if pkg != nil && pkg.Level != 0 {
			if pkg.Level > level {
				level = pkg.Level
			}
			if pkg.Level != cfg.Level {
				overrides = true
			}
		}
	}

	for _, logger := range loggerCache {
		if own := Level(logger.level.Load()); own != 0 {
			if own > level {
				level = own
			}
			if own != cfg.Level {
				overrides = true
			}
		}
	}

	if level == 0 {
		level = LevelTrace
	}

	maxLevel.Store(int32(level))
	hasPackageLevelOverrides.Store(overrides)
}

// getOrCreateChild returns the cached logger for name or creates and attaches
// it under l. Callers must hold configMu.RLock and loggerCacheMu.Lock.
func (l *Logger) getOrCreateChild(name string) *Logger {
	if child, ok := loggerCache[name]; ok {
		return child
	}

	child := newLogger(name, 0, l)
	child.applyConfig(config)

	l.mu.Lock()
	l.children[name] = child
	l.mu.Unlock()

	loggerCache[name] = child
	return child
}

// newLogger creates a logger attached to parent. When level is zero, it
// inherits parent's level (or defaults to LevelInfo when parent is nil).
func newLogger(name string, level Level, parent *Logger) *Logger {
	logger := &Logger{
		name:     name,
		parent:   parent,
		children: map[string]*Logger{},
	}

	if level == 0 {
		if parent != nil {
			level = parent.Level()
		} else {
			level = LevelInfo
		}
	}

	logger.level.Store(int32(level))

	if parent != nil {
		logger.handlers.Store(parent.handlers.Load())
	}

	return logger
}

// applyConfig applies cfg to l and recursively to its descendants.
func (l *Logger) applyConfig(cfg *Config) {
	l.includesCaller.Store(cfg.IncludeCaller)

	if l.parent == nil {
		l.level.Store(int32(cfg.Level))
		l.prepareHandlers(cfg.Handlers, false)
	} else if pkgCfg, exists := cfg.Package[l.name]; exists {
		if pkgCfg.Level != 0 {
			l.level.Store(int32(pkgCfg.Level))
		} else {
			l.level.Store(int32(l.parent.Level()))
		}

		useParent := pkgCfg.UseParentHandlers || len(pkgCfg.Handlers) == 0
		l.prepareHandlers(pkgCfg.Handlers, useParent)
	} else {
		l.level.Store(int32(l.parent.Level()))
		l.prepareHandlers(nil, true)
	}

	l.mu.RLock()
	children := make([]*Logger, 0, len(l.children))
	for _, child := range l.children {
		children = append(children, child)
	}
	l.mu.RUnlock()

	for _, child := range children {
		child.applyConfig(cfg)
	}
}

// prepareHandlers builds and stores the logger's active handler snapshot.
// When inheriting strictly from parent, it shares the parent's immutable pointer.
func (l *Logger) prepareHandlers(handlerNames []string, useParentHandlers bool) {
	if len(handlerNames) == 0 && useParentHandlers && l.parent != nil {
		l.handlers.Store(l.parent.handlers.Load())
		return
	}

	var list handlerList

	if useParentHandlers && l.parent != nil {
		if parentHandlers := l.parent.handlers.Load(); parentHandlers != nil {
			list = append(list, (*parentHandlers)...)
		}
	}

	for _, raw := range handlerNames {
		name := strings.TrimSpace(raw)
		if list.contains(name) {
			continue
		}

		if handler, ok := lookupHandler(name); ok {
			list = append(list, handlerEntry{name: name, handler: handler})
		}
	}

	l.handlers.Store(&list)
}

// Name returns the logger's name.
func (l *Logger) Name() string {
	return l.name
}

// Level returns the logger's severity level.
func (l *Logger) Level() Level {
	if level := Level(l.level.Load()); level != 0 {
		return level
	}

	return LevelInfo
}

// Enabled reports whether records at the given level would be logged.
func (l *Logger) Enabled(level Level) bool {
	return level.IsValid() && level <= l.Level()
}

// Trace logs a message at trace level.
func (l *Logger) Trace(msg string, args ...any) {
	_ = l.logDepth(1, nil, LevelTrace, msg, args...)
}

// TraceContext logs a message at trace level with the given context.
func (l *Logger) TraceContext(ctx context.Context, msg string, args ...any) {
	_ = l.logDepth(1, ctx, LevelTrace, msg, args...)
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
		return fmt.Errorf("logy: invalid level %d", int(level))
	}

	if level > l.Level() {
		return nil
	}

	activeHandlers := l.activeHandlers()
	if len(activeHandlers) == 0 {
		return nil
	}

	used := 0
	if len(args) != 0 {
		msg, used = l.expandMessage(msg, args...)
	}

	// An error that is left over after the placeholders are filled is the
	// cause of the record. An error that fills a placeholder is only part
	// of the message.
	var cause error
	if used < len(args) {
		if err, ok := args[len(args)-1].(error); ok {
			cause = err
		}
	}

	record := Record{
		Time:    time.Now(),
		Level:   level,
		Message: msg,
		Logger:  l.name,
		Caller:  Caller{},
	}

	if cause != nil {
		l.includeStackTrace(depth+1, &record)
		record.Error = cause
	} else if l.shouldContainCaller() {
		l.includeCaller(depth+1, &record)
	}

	return dispatch(ctx, activeHandlers, record)
}

// activeHandlers returns the logger's active handlers.
func (l *Logger) activeHandlers() handlerList {
	if handlers := l.handlers.Load(); handlers != nil {
		return *handlers
	}

	return nil
}

// dispatch sends record to each handler that accepts it and returns their
// errors joined. A nil ctx is replaced by context.Background.
func dispatch(ctx context.Context, activeHandlers handlerList, record Record) error {
	if ctx == nil {
		ctx = context.Background()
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
	return l.includesCaller.Load()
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
}

// includeStackTrace captures the current stack trace and attaches it to record.
func (l *Logger) includeStackTrace(depth int, record *Record) {
	buf := newBuffer()
	defer buf.Free()

	stack := captureStacktrace(depth+1, stackTraceFull)
	defer stack.free()

	frame, more := stack.next()

	formatFrame((*[]byte)(buf), 0, frame)

	if l.shouldContainCaller() {
		record.Caller.defined = true
		record.Caller.function = frame.Function
		record.Caller.line = frame.Line
		record.Caller.file = frame.File
	}

	for i := 1; more; i++ {
		frame, more = stack.next()
		formatFrame((*[]byte)(buf), i, frame)
	}

	record.StackTrace = buf.String()
}

// expandMessage replaces "{}" placeholders in msg with positional args and
// returns the formatted message along with the number of arguments consumed.
func (l *Logger) expandMessage(msg string, args ...any) (string, int) {
	buf := newBuffer()
	defer buf.Free()

	start := 0
	argIndex := 0
	for i := 0; i+1 < len(msg); i++ {
		if msg[i] == '{' && msg[i+1] == '}' {
			if argIndex >= len(args) {
				break
			}

			buf.AppendString(msg[start:i])
			buf.AppendAny(args[argIndex])
			argIndex++
			i++
			start = i + 1
		}
	}

	if start == 0 {
		return msg, 0
	}

	buf.AppendString(msg[start:])
	return buf.String(), argIndex
}
