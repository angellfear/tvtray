//go:build !windows

package platform

// SystemDark reports the OS apps color scheme (true = dark); defaults to
// dark on this OS.
func SystemDark() bool { return true }
