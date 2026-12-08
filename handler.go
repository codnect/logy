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

import "context"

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
