//go:build !windows

package platform

// HasWindowPlacement reports whether this OS can find and move windows.
func HasWindowPlacement() bool { return false }

// WindowRect is not implemented on this OS.
func WindowRect(title string) (x, y, w, h int) { return 0, 0, 0, 0 }

// PlaceWindow is not implemented on this OS.
func PlaceWindow(title string, x, y int) bool { return false }
