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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCaller_Defined(t *testing.T) {
	testCases := []struct {
		name       string
		caller     Caller
		wantResult bool
	}{
		{
			name:       "defined",
			caller:     Caller{defined: true},
			wantResult: true,
		},
		{
			name:       "undefined",
			caller:     Caller{defined: false},
			wantResult: false,
		},
		{
			name:       "zero value",
			caller:     Caller{},
			wantResult: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.caller.Defined()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestCaller_Function(t *testing.T) {
	testCases := []struct {
		name         string
		caller       Caller
		wantFunction string
	}{
		{
			name: "package function",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/glog.Debug",
			},
			wantFunction: "Debug",
		},
		{
			name: "pointer receiver",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/glog.(*Logger).Debug",
			},
			wantFunction: "(*Logger).Debug",
		},
		{
			name: "value receiver",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/glog.Logger.Debug",
			},
			wantFunction: "Logger.Debug",
		},
		{
			name: "without package",
			caller: Caller{
				defined:  true,
				function: "Debug",
			},
			wantFunction: "Debug",
		},
		{
			name: "empty function",
			caller: Caller{
				defined: true,
			},
			wantFunction: "",
		},
		{
			name: "undefined",
			caller: Caller{
				defined:  false,
				function: "glog.Debug",
			},
			wantFunction: "",
		},
		{
			name:         "zero value",
			caller:       Caller{},
			wantFunction: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.caller.Function()

			// then
			assert.Equal(t, tc.wantFunction, result)
		})
	}
}

func TestCaller_File(t *testing.T) {
	testCases := []struct {
		name     string
		caller   Caller
		wantFile string
	}{
		{
			name: "absolute path",
			caller: Caller{
				defined: true,
				file:    "/home/user/logy/glog/logger.go",
			},
			wantFile: "logger.go",
		},
		{
			name: "relative path",
			caller: Caller{
				defined: true,
				file:    "glog/logger.go",
			},
			wantFile: "logger.go",
		},
		{
			name: "without directory",
			caller: Caller{
				defined: true,
				file:    "logger.go",
			},
			wantFile: "logger.go",
		},
		{
			name: "empty file",
			caller: Caller{
				defined: true,
			},
			wantFile: "",
		},
		{
			name: "undefined",
			caller: Caller{
				defined: false,
				file:    "/home/user/logy/logger.go",
			},
			wantFile: "",
		},
		{
			name:     "zero value",
			caller:   Caller{},
			wantFile: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.caller.File()

			// then
			assert.Equal(t, tc.wantFile, result)
		})
	}
}

func TestCaller_Line(t *testing.T) {
	testCases := []struct {
		name     string
		caller   Caller
		wantLine int
	}{
		{
			name: "defined",
			caller: Caller{
				defined: true,
				line:    42,
			},
			wantLine: 42,
		},
		{
			name: "zero line",
			caller: Caller{
				defined: true,
				line:    0,
			},
			wantLine: 0,
		},
		{
			name: "undefined",
			caller: Caller{
				defined: false,
				line:    42,
			},
			wantLine: -1,
		},
		{
			name:     "zero value",
			caller:   Caller{},
			wantLine: -1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.caller.Line()

			// then
			assert.Equal(t, tc.wantLine, result)
		})
	}
}

func TestCaller_Package(t *testing.T) {
	testCases := []struct {
		name        string
		caller      Caller
		wantPackage string
	}{
		{
			name: "package function",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/glog.Debug",
			},
			wantPackage: "github.com/codnect/logy/glog",
		},
		{
			name: "pointer receiver",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/glog.(*Logger).Debug",
			},
			wantPackage: "github.com/codnect/logy/glog",
		},
		{
			name: "value receiver",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/glog.Logger.Debug",
			},
			wantPackage: "github.com/codnect/logy/glog",
		},
		{
			name: "standard library package",
			caller: Caller{
				defined:  true,
				function: "net/http.ListenAndServe",
			},
			wantPackage: "net/http",
		},
		{
			name: "versioned package",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/v2/glog.Debug",
			},
			wantPackage: "github.com/codnect/logy/v2/glog",
		},
		{
			name: "main package",
			caller: Caller{
				defined:  true,
				function: "main.main",
			},
			wantPackage: "main",
		},
		{
			name: "escaped dot in the last path element",
			caller: Caller{
				defined:  true,
				function: "gopkg.in/yaml%2ev3.(*Decoder).Decode",
			},
			wantPackage: "gopkg.in/yaml.v3",
		},
		{
			name: "invalid escape is kept",
			caller: Caller{
				defined:  true,
				function: "example.com/a%zz.Run",
			},
			wantPackage: "example.com/a%zz",
		},
		{
			name: "without function",
			caller: Caller{
				defined:  true,
				function: "github.com/codnect/logy/glog",
			},
			wantPackage: "github.com/codnect/logy/glog",
		},
		{
			name: "empty function",
			caller: Caller{
				defined: true,
			},
			wantPackage: "",
		},
		{
			name: "undefined",
			caller: Caller{
				defined:  false,
				function: "github.com/codnect/logy/glog.Debug",
			},
			wantPackage: "",
		},
		{
			name:        "zero value",
			caller:      Caller{},
			wantPackage: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.caller.Package()

			// then
			assert.Equal(t, tc.wantPackage, result)
		})
	}
}

func TestCaller_Dir(t *testing.T) {
	testCases := []struct {
		name    string
		caller  Caller
		wantDir string
	}{
		{
			name: "absolute path",
			caller: Caller{
				defined: true,
				file:    "/home/user/logy/glog/logger.go",
			},
			wantDir: "/home/user/logy/glog",
		},
		{
			name: "relative path",
			caller: Caller{
				defined: true,
				file:    "glog/logger.go",
			},
			wantDir: "glog",
		},
		{
			name: "nested relative path",
			caller: Caller{
				defined: true,
				file:    "internal/glog/logger.go",
			},
			wantDir: "internal/glog",
		},
		{
			name: "without directory",
			caller: Caller{
				defined: true,
				file:    "logger.go",
			},
			wantDir: "",
		},
		{
			name: "empty file",
			caller: Caller{
				defined: true,
			},
			wantDir: "",
		},
		{
			name: "undefined",
			caller: Caller{
				defined: false,
				file:    "/home/user/logy/logger.go",
			},
			wantDir: "",
		},
		{
			name:    "zero value",
			caller:  Caller{},
			wantDir: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.caller.Dir()

			// then
			assert.Equal(t, tc.wantDir, result)
		})
	}
}
