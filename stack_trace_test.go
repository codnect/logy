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
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCaptureStacktrace_First(t *testing.T) {
	// given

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
	assert.True(t, strings.HasSuffix(frame.Function, ".TestCaptureStacktrace_First"))
}

func TestCaptureStacktrace_Full(t *testing.T) {
	// given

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
	assert.True(t, strings.HasSuffix(frame.Function, ".TestCaptureStacktrace_Full"))
}

func TestCaptureStacktrace_UnknownDepth(t *testing.T) {
	// given

	// when
	stack := captureStacktrace(0, stacktraceDepth(100))
	defer stack.free()

	// then
	require.Equal(t, 1, stack.count())

	frame, more := stack.next()
	assert.False(t, more)
	assert.True(t, strings.HasSuffix(frame.Function, ".TestCaptureStacktrace_UnknownDepth"))
}

func TestCaptureStacktrace_Skip(t *testing.T) {
	testCases := []struct {
		name       string
		skip       int
		wantSuffix string
	}{
		{
			name:       "without skip",
			skip:       0,
			wantSuffix: ".captureStacktraceForTest",
		},
		{
			name:       "skip one frame",
			skip:       1,
			wantSuffix: ".TestCaptureStacktrace_Skip.func1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given

			// when
			stack := captureStacktraceForTest(tc.skip, stackTraceFirst)
			defer stack.free()

			// then
			require.Equal(t, 1, stack.count())

			frame, more := stack.next()
			assert.False(t, more)
			assert.True(t, strings.HasSuffix(frame.Function, tc.wantSuffix), frame.Function)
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

func TestStackTrace_Count(t *testing.T) {
	testCases := []struct {
		name      string
		pcs       []uintptr
		wantCount int
	}{
		{name: "nil", pcs: nil, wantCount: 0},
		{name: "empty", pcs: []uintptr{}, wantCount: 0},
		{name: "single frame", pcs: []uintptr{1}, wantCount: 1},
		{name: "multiple frames", pcs: []uintptr{1, 2, 3}, wantCount: 3},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			stack := &stackTrace{pcs: tc.pcs}

			// when
			count := stack.count()

			// then
			assert.Equal(t, tc.wantCount, count)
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
	assert.True(t, strings.HasSuffix(frames[0].Function, ".TestStackTrace_Next"))

	for _, frame := range frames {
		assert.NotEmpty(t, frame.Function)
		assert.NotEmpty(t, frame.File)
		assert.Positive(t, frame.Line)
	}
}

func TestStackTrace_Free(t *testing.T) {
	testCases := []struct {
		name        string
		storageSize int
	}{
		{name: "normal storage", storageSize: 64},
		{name: "oversized storage", storageSize: 1024},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			stack := &stackTrace{
				storage: make([]uintptr, tc.storageSize),
				pcs:     []uintptr{1},
			}

			// when
			stack.free()

			// then
			assert.Nil(t, stack.frames)
			assert.Nil(t, stack.pcs)
		})
	}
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
	assert.True(t, strings.HasSuffix(frame.Function, ".TestStackTrace_Reuse"))
}

func TestFormatFrame(t *testing.T) {
	testCases := []struct {
		name     string
		index    int
		frame    runtime.Frame
		wantText string
	}{
		{
			name:  "first frame",
			index: 0,
			frame: runtime.Frame{
				Function: "go.codnect.io/anyproject.Test",
				File:     "/home/user/anyproject/test.go",
				Line:     42,
			},
			wantText: "go.codnect.io/anyproject.Test()\n    /home/user/anyproject/test.go:42",
		},
		{
			name:  "subsequent frame",
			index: 1,
			frame: runtime.Frame{
				Function: "main.run",
				File:     "/home/user/main.go",
				Line:     10,
			},
			wantText: "\nmain.run()\n    /home/user/main.go:10",
		},
		{
			name:  "pointer receiver",
			index: 0,
			frame: runtime.Frame{
				Function: "go.codnect.io/anyproject.(*Logger).Test",
				File:     "test.go",
				Line:     100,
			},
			wantText: "go.codnect.io/anyproject.(*Logger).Test()\n    test.go:100",
		},
		{
			name:     "empty frame",
			index:    0,
			frame:    runtime.Frame{},
			wantText: "()\n    :0",
		},
		{
			name:  "negative line",
			index: 0,
			frame: runtime.Frame{
				Function: "main.run",
				File:     "main.go",
				Line:     -1,
			},
			wantText: "main.run()\n    main.go:-1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// given
			var buf []byte

			// when
			formatFrame(&buf, tc.index, tc.frame)

			// then
			assert.Equal(t, tc.wantText, string(buf))
		})
	}
}

func TestFormatFrame_MultipleFrames(t *testing.T) {
	// given
	var buf []byte
	frames := []runtime.Frame{
		{Function: "main.run", File: "main.go", Line: 10},
		{Function: "main.main", File: "main.go", Line: 20},
		{Function: "runtime.main", File: "runtime/proc.go", Line: 30},
	}

	// when
	for i, frame := range frames {
		formatFrame(&buf, i, frame)
	}

	// then
	want := "main.run()\n    main.go:10\n" +
		"main.main()\n    main.go:20\n" +
		"runtime.main()\n    runtime/proc.go:30"
	assert.Equal(t, want, string(buf))
}

func TestFormatFrame_AppendToExistingBuffer(t *testing.T) {
	// given
	buf := []byte("stack trace:\n")
	frame := runtime.Frame{Function: "main.run", File: "main.go", Line: 42}

	// when
	formatFrame(&buf, 0, frame)

	// then
	assert.Equal(t, "stack trace:\nmain.run()\n    main.go:42", string(buf))
}

//go:noinline
func captureStacktraceForTest(skip int, depth stacktraceDepth) *stackTrace {
	return captureStacktrace(skip, depth)
}

//go:noinline
func captureDeepStacktraceForTest(depth int) *stackTrace {
	if depth == 0 {
		return captureStacktrace(0, stackTraceFull)
	}

	return captureDeepStacktraceForTest(depth - 1)
}
