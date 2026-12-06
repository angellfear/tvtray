//go:build !windows && !linux

package platform

// EnableAutostart is not implemented on this OS.
func EnableAutostart() error { return nil }

// DisableAutostart is not implemented on this OS.
func DisableAutostart() error { return nil }
