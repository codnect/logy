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
	"net/url"
	"strings"
)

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

// Function returns the calling function name, including its receiver,
// without the package path.
// It returns an empty string if caller information is not available.
func (c Caller) Function() string {
	if !c.defined {
		return ""
	}

	slash := strings.LastIndexByte(c.function, '/')
	if dot := strings.IndexByte(c.function[slash+1:], '.'); dot >= 0 {
		return c.function[slash+1+dot+1:]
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

	return packageOf(c.function)
}

// packageOf extracts the import path from a fully qualified function name
// such as "go.codnect.io/logy.(*Logger).Info".
func packageOf(function string) string {
	slash := strings.LastIndexByte(function, '/')
	pkg := function

	if dot := strings.IndexByte(function[slash+1:], '.'); dot >= 0 {
		pkg = function[:slash+1+dot]
	}

	return unescapePackagePath(pkg)
}

// unescapePackagePath reverses the escaping that the linker applies to
// import paths in function names. Dots in the last path element, and a
// few other characters, appear as %xx: the function name of
// gopkg.in/yaml.v3's Marshal is "gopkg.in/yaml%2ev3.Marshal".
func unescapePackagePath(path string) string {
	if !strings.Contains(path, "%") {
		return path
	}

	if unescaped, err := url.PathUnescape(path); err == nil {
		return unescaped
	}

	return path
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
