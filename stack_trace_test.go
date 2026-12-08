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
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCaptureStacktrace_First(t *testing.T) {
	// when
	stack := captureStacktrace(0, stackTraceFirst)
	defer stack.free()

	// then
	require.Equal(t, 1, stack.count())

	frame, more := stack.next()

	assert.False(t, more)
	assert.NotZero(t, frame.PC)
	assert.NotEmpty(t, frame.File)
	assert.Positive(t, frame.Line)
	assert.True(t, strings.HasSuffix(
		frame.Function,
		".TestCaptureStacktrace_First",
	))
}

func TestCaptureStacktrace_Full(t *testing.T) {
	// when
	stack := captureStacktrace(0, stackTraceFull)
	defer stack.free()

	// then
	require.Greater(t, stack.count(), 1)

	frame, more := stack.next()

	assert.True(t, more)
	assert.NotZero(t, frame.PC)
	assert.NotEmpty(t, frame.File)
	assert.Positive(t, frame.Line)
	assert.True(t, strings.HasSuffix(
		frame.Function,
		".TestCaptureStacktrace_Full",
	))
}

func TestCaptureStacktrace_UnknownDepth(t *testing.T) {
	// when
	stack := captureStacktrace(0, stacktraceDepth(100))
	defer stack.free()

	// then
	require.Equal(t, 1, stack.count())

	frame, more := stack.next()

	assert.False(t, more)
	assert.True(t, strings.HasSuffix(
		frame.Function,
		".TestCaptureStacktrace_UnknownDepth",
	))
}

func TestCaptureStacktrace_Skip(t *testing.T) {
	// given
	testCases := []struct {
		name     string
		skip     int
		expected string
	}{
		{
			name:     "WithoutSkip",
			skip:     0,
			expected: ".captureStacktraceForTest",
		},
		{
			name:     "SkipOneFrame",
			skip:     1,
			expected: ".TestCaptureStacktrace_Skip.func1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// when
			stack := captureStacktraceForTest(
				tc.skip,
				stackTraceFirst,
			)
			defer stack.free()

			// then
			require.Equal(t, 1, stack.count())

			frame, more := stack.next()

			assert.False(t, more)
			assert.True(t, strings.HasSuffix(
				frame.Function,
				tc.expected,
			), frame.Function)
		})
	}
}

func TestCaptureStacktrace_SkipAllFrames(t *testing.T) {
	// given
	skip := 10000

	// when
	stack := captureStacktrace(skip, stackTraceFull)
	defer stack.free()

	// then
	assert.Zero(t, stack.count())
	assert.Empty(t, stack.pcs)
	assert.NotNil(t, stack.frames)
}

func TestCaptureStacktrace_GrowStorage(t *testing.T) {
	// given
	depth := 256

	// when
	stack := captureDeepStacktraceForTest(depth)
	defer stack.free()

	// then
	assert.Greater(t, stack.count(), depth)
	assert.GreaterOrEqual(t, len(stack.storage), stack.count())
	assert.Greater(t, len(stack.storage), 64)
}

func TestStackTrace_FreeDropsOversizedStorage(t *testing.T) {
	stack := &stackTrace{
		storage: make([]uintptr, 1024),
	}

	assert.NotPanics(t, func() {
		stack.free()
	})
	assert.Nil(t, stack.frames)
	assert.Nil(t, stack.pcs)
}

func TestStackTrace_Count(t *testing.T) {
	testCases := []struct {
		name     string
		pcs      []uintptr
		expected int
	}{
		{
			name:     "Nil",
			pcs:      nil,
			expected: 0,
		},
		{
			name:     "Empty",
			pcs:      []uintptr{},
			expected: 0,
		},
		{
			name:     "SingleFrame",
			pcs:      []uintptr{1},
			expected: 1,
		},
		{
			name:     "MultipleFrames",
			pcs:      []uintptr{1, 2, 3},
			expected: 3,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			stack := &stackTrace{
				pcs: tc.pcs,
			}

			// when
			count := stack.count()

			// then
			assert.Equal(t, tc.expected, count)
		})
	}
}

func TestStackTrace_Next(t *testing.T) {
	// given
	stack := captureStacktrace(0, stackTraceFull)
	defer stack.free()

	require.Greater(t, stack.count(), 1)

	// when
	var frames []runtime.Frame

	for {
		frame, more := stack.next()
		frames = append(frames, frame)

		if !more {
			break
		}
	}

	// then
	require.Greater(t, len(frames), 1)

	assert.True(t, strings.HasSuffix(
		frames[0].Function,
		".TestStackTrace_Next",
	))

	for _, frame := range frames {
		assert.NotEmpty(t, frame.Function)
		assert.NotEmpty(t, frame.File)
		assert.Positive(t, frame.Line)
	}
}

func TestStackTrace_Free(t *testing.T) {
	// given
	stack := captureStacktrace(0, stackTraceFull)

	// when & then
	assert.NotPanics(t, func() {
		stack.free()
	})
}

func TestStackTrace_Reuse(t *testing.T) {
	// given
	stack := captureStacktrace(0, stackTraceFull)
	stack.free()

	// when
	reused := captureStacktrace(0, stackTraceFirst)
	defer reused.free()

	// then
	require.Equal(t, 1, reused.count())

	frame, more := reused.next()

	assert.False(t, more)
	assert.True(t, strings.HasSuffix(
		frame.Function,
		".TestStackTrace_Reuse",
	))
}

func TestFormatFrame(t *testing.T) {
	testCases := []struct {
		name     string
		index    int
		frame    runtime.Frame
		expected string
	}{
		{
			name:  "FirstFrame",
			index: 0,
			frame: runtime.Frame{
				Function: "github.com/codnect/logy/glog.Debug",
				File:     "/home/user/logy/logger.go",
				Line:     42,
			},
			expected: "github.com/codnect/logy/glog.Debug()\n" +
				"    /home/user/logy/logger.go:42",
		},
		{
			name:  "SubsequentFrame",
			index: 1,
			frame: runtime.Frame{
				Function: "main.run",
				File:     "/home/user/main.go",
				Line:     10,
			},
			expected: "\nmain.run()\n" +
				"    /home/user/main.go:10",
		},
		{
			name:  "PointerReceiver",
			index: 0,
			frame: runtime.Frame{
				Function: "glog.(*Logger).Debug",
				File:     "logger.go",
				Line:     100,
			},
			expected: "glog.(*Logger).Debug()\n" +
				"    logger.go:100",
		},
		{
			name:     "EmptyFrame",
			index:    0,
			frame:    runtime.Frame{},
			expected: "()\n    :0",
		},
		{
			name:  "NegativeLine",
			index: 0,
			frame: runtime.Frame{
				Function: "main.run",
				File:     "main.go",
				Line:     -1,
			},
			expected: "main.run()\n    main.go:-1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			var buf []byte

			// when
			formatFrame(&buf, tc.index, tc.frame)

			// then
			assert.Equal(t, tc.expected, string(buf))
		})
	}
}

func TestFormatFrame_MultipleFrames(t *testing.T) {
	// given
	var buf []byte

	frames := []runtime.Frame{
		{
			Function: "main.run",
			File:     "main.go",
			Line:     10,
		},
		{
			Function: "main.main",
			File:     "main.go",
			Line:     20,
		},
		{
			Function: "runtime.main",
			File:     "runtime/proc.go",
			Line:     30,
		},
	}

	// when
	for i, frame := range frames {
		formatFrame(&buf, i, frame)
	}

	// then
	expected := "main.run()\n" +
		"    main.go:10\n" +
		"main.main()\n" +
		"    main.go:20\n" +
		"runtime.main()\n" +
		"    runtime/proc.go:30"

	assert.Equal(t, expected, string(buf))
}

func TestFormatFrame_AppendToExistingBuffer(t *testing.T) {
	// given
	buf := []byte("stack trace:\n")

	frame := runtime.Frame{
		Function: "main.run",
		File:     "main.go",
		Line:     42,
	}

	// when
	formatFrame(&buf, 0, frame)

	// then
	assert.Equal(
		t,
		"stack trace:\nmain.run()\n    main.go:42",
		string(buf),
	)
}

//go:noinline
func captureStacktraceForTest(
	skip int,
	depth stacktraceDepth,
) *stackTrace {
	return captureStacktrace(skip, depth)
}

//go:noinline
func captureDeepStacktraceForTest(depth int) *stackTrace {
	if depth == 0 {
		return captureStacktrace(0, stackTraceFull)
	}

	return captureDeepStacktraceForTest(depth - 1)
}
