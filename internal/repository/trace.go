package repository

// TEMPORARY DEBUG TRACE. Remove this file and every Trace/TraceStep call when
// the slowness it was added for is found. It writes one line per git command
// and per step to lazygitgo-trace.log in the system temp directory.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	traceMu   sync.Mutex
	traceFile *os.File
	traceOnce sync.Once
)

// TracePath is where the trace is written.
func TracePath() string { return filepath.Join(os.TempDir(), "lazygitgo-trace.log") }

// Trace appends one timestamped line to the trace.
func Trace(format string, args ...any) {
	traceOnce.Do(func() {
		traceFile, _ = os.OpenFile(TracePath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if traceFile != nil {
			fmt.Fprintf(traceFile, "%s ===== session start pid %d =====\n", time.Now().Format("15:04:05.000"), os.Getpid())
		}
	})
	if traceFile == nil {
		return
	}
	line := fmt.Sprintf(format, args...)
	traceMu.Lock()
	fmt.Fprintf(traceFile, "%s %s\n", time.Now().Format("15:04:05.000"), line)
	traceMu.Unlock()
}

// TraceStep logs the start of a step and returns the function that logs its
// end with how long it took.
func TraceStep(label string) func() {
	start := time.Now()
	Trace("BEGIN %s", label)
	return func() { Trace("END   %s  %s", label, time.Since(start).Round(time.Millisecond)) }
}

// traceCommand logs a git command when it finishes, with its duration.
func traceCommand(args []string) func() {
	start := time.Now()
	return func() {
		text := strings.Join(args, " ")
		if len(text) > 220 {
			text = fmt.Sprintf("%s … (%d args)", text[:220], len(args))
		}
		Trace("git   %s  %s", text, time.Since(start).Round(time.Millisecond))
	}
}
