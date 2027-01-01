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
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseLevel(t *testing.T) {
	testCases := []struct {
		name      string
		input     string
		wantLevel Level
		wantErr   error
	}{
		{name: "error", input: "error", wantLevel: LevelError},
		{name: "warn", input: "WARN", wantLevel: LevelWarn},
		{name: "info", input: "Info", wantLevel: LevelInfo},
		{name: "debug", input: "  debug  ", wantLevel: LevelDebug},
		{name: "trace", input: "\tTRACE\n", wantLevel: LevelTrace},
		{name: "empty", input: "", wantErr: errors.New(`logy: unknown level ""`)},
		{name: "unknown", input: "fatal", wantErr: errors.New(`logy: unknown level "fatal"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			level, err := ParseLevel(tc.input)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Zero(t, level)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantLevel, level)
		})
	}
}

func TestLevel_IsValid(t *testing.T) {
	testCases := []struct {
		name       string
		level      Level
		wantResult bool
	}{
		{name: "zero", level: Level(0), wantResult: false},
		{name: "negative", level: Level(-1), wantResult: false},
		{name: "error", level: LevelError, wantResult: true},
		{name: "warn", level: LevelWarn, wantResult: true},
		{name: "info", level: LevelInfo, wantResult: true},
		{name: "debug", level: LevelDebug, wantResult: true},
		{name: "trace", level: LevelTrace, wantResult: true},
		{name: "out of range", level: Level(99), wantResult: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.level.IsValid()

			// then
			assert.Equal(t, tc.wantResult, result)
		})
	}
}

func TestLevel_String(t *testing.T) {
	testCases := []struct {
		name     string
		level    Level
		wantText string
	}{
		{name: "error", level: LevelError, wantText: "ERROR"},
		{name: "warn", level: LevelWarn, wantText: "WARN"},
		{name: "info", level: LevelInfo, wantText: "INFO"},
		{name: "debug", level: LevelDebug, wantText: "DEBUG"},
		{name: "trace", level: LevelTrace, wantText: "TRACE"},
		{name: "zero", level: Level(0), wantText: "Level(0)"},
		{name: "unknown", level: Level(99), wantText: "Level(99)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			result := tc.level.String()

			// then
			assert.Equal(t, tc.wantText, result)
		})
	}
}

func TestLevel_MarshalText(t *testing.T) {
	testCases := []struct {
		name     string
		level    Level
		wantText string
		wantErr  error
	}{
		{name: "error", level: LevelError, wantText: "ERROR"},
		{name: "warn", level: LevelWarn, wantText: "WARN"},
		{name: "info", level: LevelInfo, wantText: "INFO"},
		{name: "debug", level: LevelDebug, wantText: "DEBUG"},
		{name: "trace", level: LevelTrace, wantText: "TRACE"},
		{name: "zero", level: Level(0), wantErr: errors.New("logy: invalid level 0")},
		{name: "invalid", level: Level(99), wantErr: errors.New("logy: invalid level 99")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			data, err := tc.level.MarshalText()

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Nil(t, data)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantText, string(data))
		})
	}
}

func TestLevel_UnmarshalText(t *testing.T) {
	testCases := []struct {
		name      string
		input     string
		wantLevel Level
		wantErr   error
	}{
		{name: "error", input: "ERROR", wantLevel: LevelError},
		{name: "warn", input: "warn", wantLevel: LevelWarn},
		{name: "info", input: " Info ", wantLevel: LevelInfo},
		{name: "debug", input: "debug", wantLevel: LevelDebug},
		{name: "trace", input: "trace", wantLevel: LevelTrace},
		{name: "empty", input: "", wantErr: errors.New(`logy: unknown level ""`)},
		{name: "unknown", input: "invalid", wantErr: errors.New(`logy: unknown level "invalid"`)},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			level := LevelInfo

			// when
			err := level.UnmarshalText([]byte(tc.input))

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				assert.Equal(t, LevelInfo, level)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantLevel, level)
		})
	}
}

func TestLevel_JSON(t *testing.T) {
	testCases := []struct {
		name      string
		input     string
		wantText  string
		wantLevel Level
		wantErr   error
	}{
		{
			name:      "valid",
			input:     `"debug"`,
			wantText:  `"DEBUG"`,
			wantLevel: LevelDebug,
		},
		{
			name:    "invalid",
			input:   `"invalid"`,
			wantErr: errors.New(`logy: unknown level "invalid"`),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			var level Level

			// when
			err := json.Unmarshal([]byte(tc.input), &level)

			// then
			if tc.wantErr != nil {
				assert.EqualError(t, err, tc.wantErr.Error())
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tc.wantLevel, level)

			encoded, err := json.Marshal(level)
			assert.NoError(t, err)
			assert.Equal(t, tc.wantText, string(encoded))
		})
	}
}
