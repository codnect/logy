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

const (
	// ansiEscape starts an ANSI escape sequence.
	ansiEscape = "\x1b["

	// ansiReset resets ANSI formatting.
	ansiReset = "\x1b[0m"

	// ansiCyan is the precomputed ANSI escape sequence for cyan text.
	ansiCyan = ansiEscape + "36m"
)

var (
	// levelColorEscapes maps log levels to their precomputed ANSI escape prefixes.
	levelColorEscapes = []string{
		ansiEscape + "39m",
		ansiEscape + "31m",
		ansiEscape + "33m",
		ansiEscape + "32m",
		ansiEscape + "34m",
		ansiEscape + "35m",
	}
)
