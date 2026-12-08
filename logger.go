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

	// maxLevel is at least as verbose as the effective level of every
	// logger, so a record above it cannot be logged anywhere. LoadConfig
	// and SetLevel both recompute it under configMu.
	maxLevel atomic.Int32

	// loggerCache is the registry of all named loggerCache, guarded by loggerCacheMu.
	loggerCache = map[string]*Logger{
		RootLoggerName: rootLogger,
	}
	loggerCacheMu sync.RWMutex
)

// handlerList is an immutable snapshot of a logger's handlers. It is
// replaced as a whole on change (copy-on-write), so logging never locks.
type handlerList []Handler

// contains reports whether the list already holds the given handler.
func (list handlerList) contains(handler Handler) bool {
	for _, existing := range list {
		if sameHandler(existing, handler) {
			return true
		}
	}

	return false
}

// sameHandler reports whether a and b are the same handler. Handlers whose
// dynamic type is not comparable are never considered equal, so comparing
// them cannot panic.
func sameHandler(a, b Handler) bool {
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta != tb || ta == nil || !ta.Comparable() {
		return false
	}

	return a == b
}

// Logger writes records to its handlers.
//
// Loggers form a hierarchy by name (for example "a/b" is a child of "a").
// A logger without an explicit level or handlers inherits them from the
// nearest ancestor that has them.
type Logger struct {
	name              string
	level             atomic.Int32 // 0 means "inherit from parent"
	effectiveLevel    atomic.Int32
	includesCaller    atomic.Bool
	handlers          atomic.Pointer[handlerList]
	effectiveHandlers atomic.Pointer[handlerList]

	parent   *Logger
	children map[string]*Logger

	mu sync.RWMutex
}

// New returns the logger named after the package of the calling function.
func New() *Logger {
	var pcs [1]uintptr
	runtime.Callers(2, pcs[:])
	frame, _ := runtime.CallersFrames(pcs[:]).Next()
	return getOrCreateLogger(packageOf(frame.Function), "")
}

// For returns the logger named after type T, in the form "pkg/path.Type".
func For[T any]() *Logger {
	typ := reflect.TypeOf((*T)(nil)).Elem()

	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}

	if typ.PkgPath() == "" || typ.Name() == "" {
		panic("logy: requires a named type")
	}

	return getOrCreateLogger(typ.PkgPath(), typ.Name())
}

// Named returns the logger with the given name, creating it if needed.
// Empty names and empty or whitespace-only slash-separated segments panic.
func Named(name string) *Logger {
	if name == "" {
		panic("logy: logger name cannot be empty")
	}
	// Only valid names are stored in loggerCache, so a cache hit skips
	// segment validation without changing panic behavior for invalid names.
	if logger, ok := cachedLogger(name, ""); ok {
		return logger
	}
	for _, part := range strings.Split(name, "/") {
		if strings.TrimSpace(part) == "" {
			panic("logy: logger name cannot contain empty path segments")
		}
	}
	return getOrCreateLogger(name, "")
}

// getOrCreateLogger returns the logger for the given package and type,
// creating the logger hierarchy if needed.
func getOrCreateLogger(pkg string, typeName string) *Logger {
	if logger, ok := cachedLogger(pkg, typeName); ok {
		return logger
	}

	// The configuration is read-locked for the whole call so that a
	// concurrent LoadConfig cannot miss a logger created here.
	configMu.RLock()
	defer configMu.RUnlock()

	cfg := config

	loggerCacheMu.Lock()
	defer loggerCacheMu.Unlock()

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
			if value == RootLoggerName {
				continue
			}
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

// cachedLogger returns the logger for the given package and type if it
// already exists. A cached logger has already been configured, so the
// lookup does not need the configuration lock.
func cachedLogger(pkg string, typeName string) (*Logger, bool) {
	loggerName := pkg
	if typeName != "" {
		loggerName = pkg + "." + typeName
	}

	loggerCacheMu.RLock()
	logger, ok := loggerCache[loggerName]
	loggerCacheMu.RUnlock()
	return logger, ok
}

// loggerForFunction returns the logger of the package that declares the
// given fully qualified function, or the root logger if it is unknown.
func loggerForFunction(function string) *Logger {
	if function == "" {
		return rootLogger
	}

	pkg := packageOf(function)
	if pkg == "" {
		return rootLogger
	}

	return getOrCreateLogger(pkg, "")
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

	effective := level
	if effective == 0 {
		if parent != nil {
			effective = parent.Level()
		} else {
			effective = LevelInfo
		}
	}
	logger.effectiveLevel.Store(int32(effective))

	if parent != nil {
		logger.effectiveHandlers.Store(parent.effectiveHandlers.Load())
	}

	return logger
}

// createChildLogger creates and attaches a child to l. Logger creation is
// serialized by loggerCacheMu, and l.mu protects the children map.
func (l *Logger) createChildLogger(name string) *Logger {
	defer l.mu.Unlock()
	l.mu.Lock()

	logger := newLogger(name, 0, l)
	l.children[name] = logger
	return logger
}

// getChildLogger looks up a child under a read lock and reports whether it exists.
func (l *Logger) getChildLogger(name string) (*Logger, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if logger, ok := l.children[name]; ok {
		return logger, true
	}

	return nil, false
}

// applyConfig applies cfg to the logger and then to its children, so that
// inherited handlers are resolved from the parent's new configuration.
//
// The root logger takes the top-level level and all configured handlers.
// A logger with a package configuration takes its level (zero inherits)
// and its handlers, plus the parent's when UseParentHandlers is set; with
// no handlers listed it inherits the parent's. Any other logger inherits
// both its level and its handlers.
func (l *Logger) applyConfig(cfg *Config) {
	l.includesCaller.Store(cfg.IncludeCaller)

	var own Level
	if l.parent == nil {
		own = cfg.Level
	} else if pkg, exists := cfg.Package[l.name]; exists {
		own = pkg.Level
	}
	l.level.Store(int32(own))

	effective := own
	if effective == 0 {
		if l.parent != nil {
			effective = Level(l.parent.effectiveLevel.Load())
		} else {
			effective = LevelInfo
		}
	}
	l.effectiveLevel.Store(int32(effective))

	l.applyHandlerConfig(cfg)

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

// applyHandlerConfig resolves local and inherited handler routing for l
// without changing its level. Parent routing must already be up to date.
func (l *Logger) applyHandlerConfig(cfg *Config) {
	if l.parent == nil {
		l.prepareHandlers(sortedKeys(cfg.Handlers), false)
	} else if pkg, exists := cfg.Package[l.name]; exists && len(pkg.Handlers) > 0 {
		l.prepareHandlers(pkg.Handlers, pkg.UseParentHandlers)
	} else {
		l.handlers.Store(nil)
		l.effectiveHandlers.Store(l.parent.effectiveHandlers.Load())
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
	logHandlers = append(logHandlers, parentHandlers...)

	handlerMu.RLock()
	defer handlerMu.RUnlock()

	for _, handlerName := range handlerNames {
		registration, exists := handlers[strings.TrimSpace(handlerName)]
		if !exists || logHandlers.contains(registration.handler) {
			continue
		}

		logHandlers = append(logHandlers, registration.handler)
	}

	l.handlers.Store(&logHandlers)
	l.effectiveHandlers.Store(&logHandlers)
}

// Name returns the logger's name.
func (l *Logger) Name() string {
	return l.name
}

// Level returns the effective level: the logger's own, or the nearest
// ancestor's if it has none.
func (l *Logger) Level() Level {
	if level := Level(l.effectiveLevel.Load()); level != 0 {
		return level
	}

	return LevelInfo
}

// SetLevel sets the logger's level. It returns an error if level is not a
// defined level.
func (l *Logger) SetLevel(level Level) error {
	if !level.IsValid() {
		return fmt.Errorf("invalid level: %d", int(level))
	}

	// The write lock serializes concurrent SetLevel calls and LoadConfig so
	// effectiveLevel propagation and maxLevel updates stay consistent.
	configMu.Lock()
	defer configMu.Unlock()

	l.level.Store(int32(level))
	l.propagateEffectiveLevel(level)

	loggerCacheMu.RLock()
	resetMaxLevel(config)
	loggerCacheMu.RUnlock()
	raiseMaxLevel(level)

	return nil
}

// propagateEffectiveLevel updates effectiveLevel on l and any descendants that
// inherit their level. The caller must hold configMu.
func (l *Logger) propagateEffectiveLevel(level Level) {
	l.effectiveLevel.Store(int32(level))

	l.mu.RLock()
	children := make([]*Logger, 0, len(l.children))
	for _, child := range l.children {
		children = append(children, child)
	}
	l.mu.RUnlock()

	for _, child := range children {
		if Level(child.level.Load()) == 0 {
			child.propagateEffectiveLevel(level)
		}
	}
}

// raiseMaxLevel makes maxLevel at least as verbose as level.
func raiseMaxLevel(level Level) {
	for {
		current := maxLevel.Load()
		if int32(level) <= current || maxLevel.CompareAndSwap(current, int32(level)) {
			return
		}
	}
}

// resetMaxLevel sets maxLevel to the most verbose level that cfg or any
// existing logger sets. The caller must hold configMu and loggerCacheMu.
func resetMaxLevel(cfg *Config) {
	level := cfg.Level

	for _, pkg := range cfg.Package {
		if pkg != nil && pkg.Level > level {
			level = pkg.Level
		}
	}

	for _, logger := range loggerCache {
		if own := Level(logger.level.Load()); own > level {
			level = own
		}
	}

	if level == 0 {
		level = LevelTrace
	}

	maxLevel.Store(int32(level))
}

// Enabled reports whether records at the given level would be logged.
func (l *Logger) Enabled(level Level) bool {
	return level.IsValid() && level <= l.Level()
}

// activeHandlers returns the handlers that receive this logger's records:
// its own, or the nearest ancestor's if it has none.
func (l *Logger) activeHandlers() handlerList {
	if list := l.handlers.Load(); list != nil && len(*list) > 0 {
		return *list
	}

	if list := l.effectiveHandlers.Load(); list != nil && len(*list) > 0 {
		return *list
	}

	return nil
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
		return fmt.Errorf("invalid level: %d", int(level))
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

// dispatch sends record to each handler that accepts it and returns their
// errors joined. A nil ctx is replaced by context.Background.
func dispatch(ctx context.Context, activeHandlers handlerList, record Record) error {
	if ctx == nil {
		ctx = context.Background()
	}

	var errs []error

	for _, handler := range activeHandlers {
		if !handler.IsLoggable(record) {
			continue
		}

		if err := handler.Handle(ctx, record); err != nil {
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

// expandMessage replaces each "{}" in msg with the next argument and
// returns the resulting message and the number of arguments consumed.
// Placeholders without a matching argument and any other braces are
// kept as they are.
func (l *Logger) expandMessage(msg string, args ...any) (string, int) {
	if len(args) == 0 || !strings.Contains(msg, "{}") {
		return msg, 0
	}

	buf := newBuffer()
	defer buf.Free()

	argIndex := 0

	for argIndex < len(args) {
		i := strings.Index(msg, "{}")
		if i < 0 {
			break
		}

		buf.AppendString(msg[:i])
		buf.AppendAny(args[argIndex])
		argIndex++

		msg = msg[i+2:]
	}

	buf.AppendString(msg)
	return buf.String(), argIndex
}
