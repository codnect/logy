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

// Formatter turns a record into bytes. Implementations must be safe for
// concurrent use, and the returned slice belongs to the caller.
type Formatter interface {
	Format(ctx context.Context, record Record) ([]byte, error)
}

// bufferFormatter is an optional internal interface implemented by built-in
// formatters to append directly into a pooled buffer without copying.
type bufferFormatter interface {
	appendRecord(ctx context.Context, buf *buffer, record Record)
}
