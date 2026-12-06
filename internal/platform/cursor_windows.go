//go:build windows

package platform

import (
	"unsafe"
)

var (
	procIsWindowVisible = user32.NewProc("IsWindowVisible")
	procGetCursorPos    = user32.NewProc("GetCursorPos")
)

// WindowVisible reports whether our top-level window with the exact title
// currently exists and is visible.
func WindowVisible(title string) bool {
	hwnd := ourWindow(title)
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

// CursorPos returns the current mouse position in screen pixels.
func CursorPos() (x, y int) {
	var pt struct{ X, Y int32 }
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if r == 0 {
		return 0, 0
	}
	return int(pt.X), int(pt.Y)
}
