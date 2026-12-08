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
	"strconv"
	"sync"
)

// stackTracePool reuses stackTrace instances to reduce allocations
// when capturing stack traces.
var stackTracePool = sync.Pool{
	New: func() interface{} {
		return &stackTrace{
			storage: make([]uintptr, 64),
		}
	},
}

// stackTrace represents a captured stack trace.
type stackTrace struct {
	pcs    []uintptr
	frames *runtime.Frames

	storage []uintptr
}

// stacktraceDepth defines how much of the stack should be captured.
type stacktraceDepth int

const (
	// stackTraceFirst captures only the first stack frame.
	stackTraceFirst stacktraceDepth = iota

	// stackTraceFull captures the full stack trace.
	stackTraceFull
)

// captureStacktrace captures a stack trace starting after the specified
// number of skipped frames.
//
// The returned stackTrace is obtained from a pool and should be released
// using free when it is no longer needed.
func captureStacktrace(skip int, depth stacktraceDepth) *stackTrace {
	stack := stackTracePool.Get().(*stackTrace)

	switch depth {
	case stackTraceFirst:
		stack.pcs = stack.storage[:1]
	case stackTraceFull:
		stack.pcs = stack.storage
	default:
		stack.pcs = stack.storage[:1]
	}

	numFrames := runtime.Callers(
		skip+2,
		stack.pcs,
	)

	if depth == stackTraceFull {
		pcs := stack.pcs
		for numFrames == len(pcs) {
			pcs = make([]uintptr, len(pcs)*2)
			numFrames = runtime.Callers(skip+2, pcs)
		}

		stack.storage = pcs
		stack.pcs = pcs[:numFrames]
	} else {
		stack.pcs = stack.pcs[:numFrames]
	}

	stack.frames = runtime.CallersFrames(stack.pcs)
	return stack
}

// free releases the stack trace and returns it to the pool for reuse.
// Traces whose storage grew past maxStackTraceStorage are dropped so the
// pool does not retain large slices.
func (s *stackTrace) free() {
	const maxStackTraceStorage = 512

	s.frames = nil
	s.pcs = nil
	if len(s.storage) <= maxStackTraceStorage {
		stackTracePool.Put(s)
	}
}

// count returns the number of captured stack frames.
func (s *stackTrace) count() int {
	return len(s.pcs)
}

// next returns the next frame in the stack trace.
func (s *stackTrace) next() (_ runtime.Frame, more bool) {
	return s.frames.Next()
}

// formatFrame appends a formatted stack frame to buf.
func formatFrame(buf *[]byte, index int, frame runtime.Frame) {
	if index != 0 {
		*buf = append(*buf, '\n')
	}

	*buf = append(*buf, frame.Function...)
	*buf = append(*buf, '(')
	*buf = append(*buf, ')')
	*buf = append(*buf, '\n')
	*buf = append(*buf, "    "...)
	*buf = append(*buf, frame.File...)
	*buf = append(*buf, ':')
	*buf = strconv.AppendInt(*buf, int64(frame.Line), 10)
}
