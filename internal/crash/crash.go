// Package crash logs panics that would otherwise silently kill the process:
// a windowsgui build prints panic traces to nowhere, and Windows Error
// Reporting can be disabled system-wide, so a bare crash leaves nothing
// behind. Guard keeps the goroutine alive, Fatal logs and re-panics so the
// process still exits with a failure code.
package crash

import (
	"log/slog"
	"runtime/debug"
)

// Guard recovers a panic and logs it with the full stack. Call it deferred:
//
//	defer crash.Guard(log, "poll")
//
// The goroutine continues after the deferred call returns, so loops that
// guard their body survive transient panics.
func Guard(log *slog.Logger, where string) {
	if r := recover(); r != nil {
		log.Error("panic recovered", "where", where, "panic", r, "stack", string(debug.Stack()))
	}
}

// Fatal logs a panic with the full stack and re-panics, so the process exits
// but the cause is in TvTray.log. For the top of the app only: everything
// else should use Guard.
func Fatal(log *slog.Logger, where string) {
	if r := recover(); r != nil {
		log.Error("panic", "where", where, "panic", r, "stack", string(debug.Stack()))
		panic(r)
	}
}
