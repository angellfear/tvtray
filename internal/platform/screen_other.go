//go:build !windows

package platform

// ScreenSize is not implemented on this OS; the UI falls back to centering.
func ScreenSize() (w, h int) { return 0, 0 }

// ScreenWorkArea is not implemented on this OS.
func ScreenWorkArea() (x, y, w, h int) { return 0, 0, 0, 0 }

// ScreenWorkHeight is the usable height above the taskbar; same as the
// screen height on this OS.
func ScreenWorkHeight() int {
	_, h := ScreenSize()
	return h
}
