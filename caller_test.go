// Copyright 2027 Codnect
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
			name:       "zero value caller",
			caller:     Caller{},
			wantResult: false,
		},
		{
			name: "undefined caller",
			caller: Caller{
				defined: false,
			},
			wantResult: false,
		},
		{
			name: "defined caller",
			caller: Caller{
				defined: true,
			},
			wantResult: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.caller.Defined()

			// then
			assert.Equal(t, tc.wantResult, result)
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
			name:    "zero value caller",
			caller:  Caller{},
			wantDir: "",
		},
		{
			name: "undefined caller",
			caller: Caller{
				defined: false,
				file:    "/home/user/anyproject/test.go",
			},
			wantDir: "",
		},
		{
			name: "without directory",
			caller: Caller{
				defined: true,
				file:    "test.go",
			},
			wantDir: "",
		},
		{
			name: "relative path",
			caller: Caller{
				defined: true,
				file:    "anyproject/test.go",
			},
			wantDir: "anyproject",
		},
		{
			name: "nested relative path",
			caller: Caller{
				defined: true,
				file:    "internal/anyproject/test.go",
			},
			wantDir: "internal/anyproject",
		},
		{
			name: "absolute path",
			caller: Caller{
				defined: true,
				file:    "/home/user/anyproject/test.go",
			},
			wantDir: "/home/user/anyproject",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.caller.Dir()

			// then
			assert.Equal(t, tc.wantDir, result)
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
			name:     "zero value caller",
			caller:   Caller{},
			wantFile: "",
		},
		{
			name: "undefined caller",
			caller: Caller{
				defined: false,
				file:    "/home/user/anyproject/test.go",
			},
			wantFile: "",
		},
		{
			name: "without directory",
			caller: Caller{
				defined: true,
				file:    "test.go",
			},
			wantFile: "test.go",
		},
		{
			name: "relative path",
			caller: Caller{
				defined: true,
				file:    "anyproject/test.go",
			},
			wantFile: "test.go",
		},
		{
			name: "absolute path",
			caller: Caller{
				defined: true,
				file:    "/home/user/anyproject/test.go",
			},
			wantFile: "test.go",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.caller.File()

			// then
			assert.Equal(t, tc.wantFile, result)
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
			name:         "zero value caller",
			caller:       Caller{},
			wantFunction: "",
		},
		{
			name: "undefined caller",
			caller: Caller{
				defined:  false,
				function: "main.Test",
			},
			wantFunction: "",
		},
		{
			name: "without package",
			caller: Caller{
				defined:  true,
				function: "Test",
			},
			wantFunction: "Test",
		},
		{
			name: "package function",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject.Test",
			},
			wantFunction: "Test",
		},
		{
			name: "pointer receiver",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject.(*Logger).Test",
			},
			wantFunction: "(*Logger).Test",
		},
		{
			name: "value receiver",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject.Logger.Test",
			},
			wantFunction: "Logger.Test",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.caller.Function()

			// then
			assert.Equal(t, tc.wantFunction, result)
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
			name:     "zero value caller",
			caller:   Caller{},
			wantLine: -1,
		},
		{
			name: "undefined caller",
			caller: Caller{
				defined: false,
				line:    42,
			},
			wantLine: -1,
		},
		{
			name: "defined caller",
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
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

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
			name:        "zero value caller",
			caller:      Caller{},
			wantPackage: "",
		},
		{
			name: "undefined caller",
			caller: Caller{
				defined:  false,
				function: "go.codnect.io/anyproject.Test",
			},
			wantPackage: "",
		},
		{
			name: "without function",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject",
			},
			wantPackage: "go.codnect.io/anyproject",
		},
		{
			name: "package function",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject.Test",
			},
			wantPackage: "go.codnect.io/anyproject",
		},
		{
			name: "pointer receiver",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject.(*Logger).Test",
			},
			wantPackage: "go.codnect.io/anyproject",
		},
		{
			name: "value receiver",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject.Logger.Test",
			},
			wantPackage: "go.codnect.io/anyproject",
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
				function: "go.codnect.io/anyproject/v2.Test",
			},
			wantPackage: "go.codnect.io/anyproject/v2",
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
			name: "invalid escape",
			caller: Caller{
				defined:  true,
				function: "go.codnect.io/anyproject%zz.Test",
			},
			wantPackage: "go.codnect.io/anyproject%zz",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.caller.Package()

			// then
			assert.Equal(t, tc.wantPackage, result)
		})
	}
}
