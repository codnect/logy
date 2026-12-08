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

// Package logy provides hierarchical logging with configurable console and file
// handlers, text and JSON formatters, and contextual fields.
//
// New selects the calling package's logger, Named selects a logger by name, and
// For selects a logger for a named type. Loggers inherit levels and handlers
// through their slash-separated name hierarchy.
//
// The default configuration writes info and more severe records to stdout,
// detects console color support, and leaves file logging and caller information
// disabled. LoadConfig applies configuration to current and future loggers.
//
// Register adds uniquely named custom handlers. Configuration selects which
// handlers receive records. WithValue and WithValues attach reusable fields to a
// context, while SetDefault routes standard log and slog output through Logy.
package logy
