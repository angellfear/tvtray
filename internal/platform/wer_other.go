//go:build !windows

package platform

// EnableCrashDumps is a no-op outside Windows (WER does not exist there).
func EnableCrashDumps(string) error { return nil }

// DisableCrashDumps is a no-op outside Windows.
func DisableCrashDumps(string) error { return nil }
