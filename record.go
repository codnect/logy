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

import "time"

// Record represents a single log event.
//
// A record contains the log message and its associated metadata, including
// the log level, logger name, source location, error, and stack trace.
type Record struct {
	// Time is the time at which the log event was created.
	Time time.Time

	// Level is the severity level of the log event.
	Level Level

	// Message is the log message.
	Message string

	// Logger is the name of the logger that created the record.
	Logger string

	// Caller identifies the source location that created the log event.
	Caller Caller

	// Error is the error associated with the log event, if any.
	Error error

	// StackTrace contains the formatted stack trace associated with the
	// log event, if stack trace capturing was enabled.
	StackTrace string
}
