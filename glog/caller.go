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

import "strings"

// Caller describes the source location of a log call.
type Caller struct {
	defined  bool
	file     string
	line     int
	function string
}

// Defined reports whether caller information is available.
func (c Caller) Defined() bool {
	return c.defined
}

// Function returns the name of the calling function.
// It returns an empty string if caller information is not available.
func (c Caller) Function() string {
	if !c.defined {
		return ""
	}

	if i := strings.LastIndexByte(c.function, '.'); i >= 0 {
		return c.function[i+1:]
	}

	return c.function
}

// File returns the base name of the source file.
// It returns an empty string if caller information is not available.
func (c Caller) File() string {
	if !c.defined {
		return ""
	}

	if i := strings.LastIndexByte(c.file, '/'); i >= 0 {
		return c.file[i+1:]
	}

	return c.file
}

// Line returns the source line number.
// It returns -1 if caller information is not available.
func (c Caller) Line() int {
	if !c.defined {
		return -1
	}

	return c.line
}

// Package returns the fully qualified package path of the calling function.
// It returns an empty string if caller information is not available.
func (c Caller) Package() string {
	if !c.defined {
		return ""
	}

	lastSlash := strings.LastIndexByte(c.function, '/')
	start := lastSlash + 1
	if i := strings.IndexByte(c.function[start:], '.'); i >= 0 {
		return c.function[:start+i]
	}

	return c.function
}

// Dir returns the directory containing the source file.
// It returns an empty string if caller information is not available
// or the source file does not contain a directory path.
func (c Caller) Dir() string {
	if !c.defined {
		return ""
	}

	if i := strings.LastIndexByte(c.file, '/'); i >= 0 {
		return c.file[:i]
	}

	return ""
}
