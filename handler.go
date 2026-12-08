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
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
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
	// handlers contains the registered handlers by name.
	handlers = map[string]handlerRegistration{}

	// handlerMu protects access to handlers.
	handlerMu sync.RWMutex
)

// handlerRegistration contains a handler and its configuration functions.
type handlerRegistration struct {
	// handler is the registered log handler.
	handler Handler

	// decode converts cfg to the handler's option type. Options decoded
	// from JSON or YAML are merged onto base, the handler's current options.
	decode func(cfg any, base any) (any, error)

	// applyConfig applies options returned by decode to the handler.
	applyConfig func(opts any) error

	// current returns the options last applied by LoadConfig, and false if
	// LoadConfig has not configured the handler yet. It is guarded by loadMu.
	current func() (any, bool)

	// commit records opts as the options last applied by LoadConfig. It is
	// guarded by loadMu.
	commit func(opts any)
}

// Handler processes log records.
type Handler interface {
	// IsLoggable reports whether the record should be handled.
	IsLoggable(record Record) bool

	// Handle processes a log record.
	Handle(ctx context.Context, record Record) error
}

// ConfigurableHandler is a Handler that can be configured with options of
// type C.
type ConfigurableHandler[C any] interface {
	Handler

	// Configure applies the given options to the handler. On error it must leave
	// the previous state unchanged. Previously accepted options must remain valid
	// for rollback. A handler that LoadConfig has not configured before is not
	// rolled back if another handler fails.
	Configure(opts C) error
}

func init() {
	register[ConsoleOptions](ConsoleHandlerName, NewConsoleHandler(DefaultConsoleOptions()))
	register[FileOptions](FileHandlerName, NewFileHandler(DefaultFileOptions()))

	if err := LoadConfig(DefaultConfig()); err != nil {
		panic("logy: failed to load default config: " + err.Error())
	}
}

// Register registers a configurable handler with a unique name.
// Registering an existing name panics and preserves the original registration.
//
// Names are trimmed; empty names and predefined handler names cannot be
// registered. A registered handler receives records only once it is listed
// in Config.Handlers or in a package's handlers. Until LoadConfig configures
// it, it uses the options it was created with.
func Register[C any, H ConfigurableHandler[C]](name string, handler H) {
	name = strings.TrimSpace(name)
	if name == "" {
		panic("logy: handler name cannot be empty")
	}

	if name == ConsoleHandlerName || name == FileHandlerName {
		panic("logy: 'console', 'file' handler names are reserved and cannot be registered")
	}

	handlerMu.Lock()
	defer handlerMu.Unlock()

	if _, exists := handlers[name]; exists {
		panic(fmt.Sprintf("logy: handler %q is already registered", name))
	}

	handlers[name] = newHandlerRegistration[C](name, handler)
}

// Close closes all registered handlers that implement io.Closer, such as the
// built-in FileHandler. Errors from closing handlers are joined and returned.
func Close() error {
	loadMu.Lock()
	defer loadMu.Unlock()

	handlerMu.RLock()
	closers := make([]io.Closer, 0, len(handlers))
	for _, name := range sortedKeys(handlers) {
		if closer, ok := handlers[name].handler.(io.Closer); ok {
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

// register registers a configurable handler without checking reserved names.
func register[C any, H ConfigurableHandler[C]](name string, handler H) {
	handlerMu.Lock()
	defer handlerMu.Unlock()

	handlers[name] = newHandlerRegistration[C](name, handler)
}

// newHandlerRegistration creates the registration of a handler.
func newHandlerRegistration[C any, H ConfigurableHandler[C]](name string, handler H) handlerRegistration {
	var (
		current    C
		configured bool
	)

	return handlerRegistration{
		handler: handler,
		decode: func(cfg any, base any) (any, error) {
			return decodeOptions[C](name, cfg, base)
		},
		applyConfig: func(opts any) error {
			return handler.Configure(copyOptions(optionValue[C](opts)))
		},
		current: func() (any, bool) {
			if !configured {
				return nil, false
			}

			return copyOptions(current), true
		},
		commit: func(opts any) {
			current = copyOptions(optionValue[C](opts))
			configured = true
		},
	}
}

// decodeOptions converts cfg to options of type C. cfg can be a C, a
// non-nil *C, or a value decoded from JSON or YAML such as map[string]any.
// The latter is encoded as JSON and decoded onto base if base is a C, so
// that the fields it does not contain keep their current values. Unknown
// fields are reported as errors. base is never changed.
func decodeOptions[C any](name string, cfg any, base any) (C, error) {
	var opts C
	if cfg == nil {
		return opts, fmt.Errorf("logy: nil config for handler %q", name)
	}

	switch value := cfg.(type) {
	case C:
		return copyOptions(value), nil
	case *C:
		if value == nil {
			return opts, fmt.Errorf("logy: nil config for handler %q", name)
		}

		return copyOptions(*value), nil
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		return opts, fmt.Errorf("logy: invalid config type %T for handler %q: %w", cfg, name, err)
	}

	if current, ok := base.(C); ok {
		opts = copyOptions(current)
		// Decoding writes into the pointers it finds in opts. Copy those
		// that the input reaches, so that base keeps its values.
		detachForDecode(reflect.ValueOf(&opts).Elem(), data)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&opts); err != nil {
		var zero C
		return zero, fmt.Errorf("logy: invalid config for handler %q: %w", name, err)
	}

	return opts, nil
}

// optionValue preserves a nil interface option's zero value without asserting it.
func optionValue[C any](opts any) C {
	if opts == nil {
		var zero C
		return zero
	}

	return opts.(C)
}

// copyOptions returns opts with the maps and slices reachable through its
// struct fields, arrays, maps, slices, and non-pointer interfaces copied
// recursively, so that the copy can be stored and changed without affecting
// the caller. Pointers are kept as they are, so that values such as writers
// keep their identity.
func copyOptions[C any](opts C) C {
	copyContainers(reflect.ValueOf(&opts).Elem(), nil)
	return opts
}

// copyContainers replaces maps and slices reachable from v recursively with
// fresh copies while preserving pointer identities.
func copyContainers(v reflect.Value, visited map[uintptr]bool) {
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if field := v.Field(i); field.CanSet() {
				copyContainers(field, visited)
			}
		}

	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			copyContainers(v.Index(i), visited)
		}

	case reflect.Interface:
		if v.IsNil() {
			return
		}

		elem := v.Elem()
		switch elem.Kind() {
		case reflect.Map, reflect.Slice, reflect.Struct, reflect.Array:
			copied := reflect.New(elem.Type()).Elem()
			copied.Set(elem)
			copyContainers(copied, visited)
			v.Set(copied)
		}

	case reflect.Map:
		if v.IsNil() {
			return
		}

		ptr := v.Pointer()
		if visited[ptr] {
			return
		}
		if visited == nil {
			visited = make(map[uintptr]bool)
		}
		visited[ptr] = true
		defer delete(visited, ptr)

		copied := reflect.MakeMapWithSize(v.Type(), v.Len())
		elemType := v.Type().Elem()
		for iter := v.MapRange(); iter.Next(); {
			val := reflect.New(elemType).Elem()
			val.Set(iter.Value())
			copyContainers(val, visited)
			copied.SetMapIndex(iter.Key(), val)
		}

		v.Set(copied)

	case reflect.Slice:
		if v.IsNil() {
			return
		}

		ptr := v.Pointer()
		if v.Len() > 0 && visited[ptr] {
			return
		}
		if v.Len() > 0 {
			if visited == nil {
				visited = make(map[uintptr]bool)
			}
			visited[ptr] = true
			defer delete(visited, ptr)
		}

		copied := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			elem := copied.Index(i)
			elem.Set(v.Index(i))
			copyContainers(elem, visited)
		}

		v.Set(copied)
	}
}

// detachForDecode prepares v so that decoding data into it does not change
// values that v shares with the options it was copied from. Only the parts
// that data reaches are touched: a pointer that data decodes into is
// replaced with a pointer to a copy, and a slice or array that data
// replaces is cleared, because decoding would reuse its elements. Values
// that data does not reach, such as writers, keep their identity.
func detachForDecode(v reflect.Value, data []byte) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) || !v.CanSet() {
		return
	}

	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}

		// Decoding writes into the pointed value, also through a custom
		// UnmarshalJSON or UnmarshalText, so the pointer is always copied.
		copied := reflect.New(v.Type().Elem())
		copied.Elem().Set(v.Elem())
		v.Set(copied)

		if !hasCustomDecoding(v.Type()) {
			detachForDecode(copied.Elem(), data)
		}

	case reflect.Interface:
		if v.IsNil() || v.Elem().Kind() != reflect.Pointer || v.Elem().IsNil() {
			return
		}

		elem := v.Elem()
		copied := reflect.New(elem.Type().Elem())
		copied.Elem().Set(elem.Elem())
		detachForDecode(copied.Elem(), data)
		v.Set(copied)

	case reflect.Slice, reflect.Array:
		v.Set(reflect.Zero(v.Type()))

	case reflect.Map:
		copyContainers(v, nil)

	case reflect.Struct:
		if hasCustomDecoding(reflect.PointerTo(v.Type())) {
			return
		}

		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return
		}

		detachStructFields(v, fields)
	}
}

// detachStructFields calls detachForDecode for the fields of v that fields
// contains, matching names the way encoding/json does.
func detachStructFields(v reflect.Value, fields map[string]json.RawMessage) {
	typ := v.Type()

	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		tag := field.Tag.Get("json")

		if tag == "-" {
			continue
		}

		name, _, _ := strings.Cut(tag, ",")

		if field.Anonymous && name == "" {
			embedded := v.Field(i)
			if embedded.Kind() == reflect.Pointer {
				if embedded.IsNil() {
					continue
				}

				detachForDecode(embedded, mustMarshal(fields))
				continue
			}

			if embedded.Kind() == reflect.Struct {
				detachStructFields(embedded, fields)
			}

			continue
		}

		if !field.IsExported() {
			continue
		}

		if name == "" {
			name = field.Name
		}

		for key, raw := range fields {
			if strings.EqualFold(key, name) {
				detachForDecode(v.Field(i), raw)
			}
		}
	}
}

// hasCustomDecoding reports whether values of type typ decode themselves.
func hasCustomDecoding(typ reflect.Type) bool {
	return typ.Implements(jsonUnmarshalerType) || typ.Implements(textUnmarshalerType)
}

// mustMarshal encodes fields, which always succeeds for raw JSON values.
func mustMarshal(fields map[string]json.RawMessage) []byte {
	data, _ := json.Marshal(fields)
	return data
}

var (
	jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
)
