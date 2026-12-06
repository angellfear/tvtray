//go:build !windows

package platform

// WindowVisible is not implemented on this OS.
func WindowVisible(title string) bool { return false }

// CursorPos is not implemented on this OS.
func CursorPos() (x, y int) { return 0, 0 }
