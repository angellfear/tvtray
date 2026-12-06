//go:build windows

package ui

import "gioui.org/app"

// winHWND extracts the native handle from a gio view event (Windows).
func winHWND(e app.ViewEvent) (uintptr, bool) {
	if we, ok := e.(app.Win32ViewEvent); ok && we.Valid() {
		return we.HWND, true
	}
	return 0, false
}
