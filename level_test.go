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

func TestLevel_IsValid(t *testing.T) {
	testCases := []struct {
		name       string
		level      Level
		wantResult bool
	}{
		{
			name:       "Error",
			level:      LevelError,
			wantResult: true,
		},
		{
			name:       "Warn",
			level:      LevelWarn,
			wantResult: true,
		},
		{
			name:       "Info",
			level:      LevelInfo,
			wantResult: true,
		},
		{
			name:       "Debug",
			level:      LevelDebug,
			wantResult: true,
		},
		{
			name:       "Trace",
			level:      LevelTrace,
			wantResult: true,
		},
		{
			name:       "Zero",
			level:      0,
			wantResult: false,
		},
		{
			name:       "Negative",
			level:      -1,
			wantResult: false,
		},
		{
			name:       "OutOfRange",
			level:      LevelTrace + 1,
			wantResult: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.level.IsValid()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestLevel_String(t *testing.T) {
	testCases := []struct {
		name      string
		level     Level
		wantValue string
	}{
		{
			name:      "error level",
			level:     LevelError,
			wantValue: "ERROR",
		},
		{
			name:      "warning level",
			level:     LevelWarn,
			wantValue: "WARN",
		},
		{
			name:      "info level",
			level:     LevelInfo,
			wantValue: "INFO",
		},
		{
			name:      "debug level",
			level:     LevelDebug,
			wantValue: "DEBUG",
		},
		{
			name:      "trace level",
			level:     LevelTrace,
			wantValue: "TRACE",
		},
		{
			name:      "zero value",
			level:     0,
			wantValue: "Level(0)",
		},
		{
			name:      "negative value",
			level:     -1,
			wantValue: "Level(-1)",
		},
		{
			name:      "out of range",
			level:     6,
			wantValue: "Level(6)",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			result := tc.level.String()

			// then
			assert.Equal(t, tc.wantValue, result)
		})
	}
}

func TestParseLevel(t *testing.T) {
	testCases := []struct {
		name          string
		levelName     string
		wantLevel     Level
		expectedError string
	}{
		{
			name:      "error level",
			levelName: "ERROR",
			wantLevel: LevelError,
		},
		{
			name:      "warning level",
			levelName: "WARN",
			wantLevel: LevelWarn,
		},
		{
			name:      "info level",
			levelName: "INFO",
			wantLevel: LevelInfo,
		},
		{
			name:      "debug level",
			levelName: "DEBUG",
			wantLevel: LevelDebug,
		},
		{
			name:      "trace level",
			levelName: "TRACE",
			wantLevel: LevelTrace,
		},
		{
			name:      "lowercase",
			levelName: "info",
			wantLevel: LevelInfo,
		},
		{
			name:      "mixed case",
			levelName: "DeBuG",
			wantLevel: LevelDebug,
		},
		{
			name:      "whitespace",
			levelName: "  WARN  ",
			wantLevel: LevelWarn,
		},
		{
			name:      "tabs and newlines",
			levelName: "\tTRACE\n",
			wantLevel: LevelTrace,
		},
		{
			name:          "unknown level",
			levelName:     "FATAL",
			expectedError: `unknown level "FATAL"`,
		},
		{
			name:          "empty string",
			levelName:     "",
			expectedError: `unknown level ""`,
		},
		{
			name:          "whitespace only",
			levelName:     "   ",
			expectedError: `unknown level "   "`,
		},
		{
			name:          "numeric",
			levelName:     "3",
			expectedError: `unknown level "3"`,
		},
		{
			name:          "invalid with whitespace",
			levelName:     " fatal ",
			expectedError: `unknown level " fatal "`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			level, err := ParseLevel(tc.levelName)

			// then
			assert.Equal(t, tc.wantLevel, level)

			if tc.expectedError != "" {
				assert.EqualError(t, err, tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestLevel_MarshalText(t *testing.T) {
	testCases := []struct {
		name          string
		level         Level
		expected      []byte
		expectedError string
	}{
		{
			name:     "error level",
			level:    LevelError,
			expected: []byte("ERROR"),
		},
		{
			name:     "warning level",
			level:    LevelWarn,
			expected: []byte("WARN"),
		},
		{
			name:     "info level",
			level:    LevelInfo,
			expected: []byte("INFO"),
		},
		{
			name:     "debug level",
			level:    LevelDebug,
			expected: []byte("DEBUG"),
		},
		{
			name:     "trace level",
			level:    LevelTrace,
			expected: []byte("TRACE"),
		},
		{
			name:          "zero value",
			level:         0,
			expectedError: "invalid level 0",
		},
		{
			name:          "negative value",
			level:         -1,
			expectedError: "invalid level -1",
		},
		{
			name:          "out of range",
			level:         6,
			expectedError: "invalid level 6",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			text, err := tc.level.MarshalText()

			// then
			assert.Equal(t, tc.expected, text)

			if tc.expectedError != "" {
				assert.EqualError(t, err, tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestLevel_UnmarshalText(t *testing.T) {
	testCases := []struct {
		name          string
		initial       Level
		text          []byte
		expected      Level
		expectedError string
	}{
		{
			name:     "error level",
			text:     []byte("ERROR"),
			expected: LevelError,
		},
		{
			name:     "warning level",
			text:     []byte("WARN"),
			expected: LevelWarn,
		},
		{
			name:     "info level",
			text:     []byte("INFO"),
			expected: LevelInfo,
		},
		{
			name:     "debug level",
			text:     []byte("DEBUG"),
			expected: LevelDebug,
		},
		{
			name:     "trace level",
			text:     []byte("TRACE"),
			expected: LevelTrace,
		},
		{
			name:     "lowercase",
			text:     []byte("info"),
			expected: LevelInfo,
		},
		{
			name:     "mixed case",
			text:     []byte("DeBuG"),
			expected: LevelDebug,
		},
		{
			name:     "whitespace",
			text:     []byte("  WARN  "),
			expected: LevelWarn,
		},
		{
			name:     "replace existing level",
			initial:  LevelError,
			text:     []byte("DEBUG"),
			expected: LevelDebug,
		},
		{
			name:          "unknown level",
			text:          []byte("FATAL"),
			expectedError: `unknown level "FATAL"`,
		},
		{
			name: "empty",

			text:          []byte{},
			expectedError: `unknown level ""`,
		},
		{
			name:          "nil text",
			text:          nil,
			expectedError: `unknown level ""`,
		},
		{
			name:          "whitespace only",
			text:          []byte("   "),
			expectedError: `unknown level "   "`,
		},
		{
			name:          "preserve existing level on error",
			initial:       LevelInfo,
			text:          []byte("INVALID"),
			expected:      LevelInfo,
			expectedError: `unknown level "INVALID"`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			level := tc.initial

			// when
			err := level.UnmarshalText(tc.text)

			// then
			assert.Equal(t, tc.expected, level)

			if tc.expectedError != "" {
				assert.EqualError(t, err, tc.expectedError)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
