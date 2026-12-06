//go:build !windows

package ui

import "gioui.org/app"

// winHWND is unsupported on this OS; windows keep OS-default placement.
func winHWND(e app.ViewEvent) (uintptr, bool) { return 0, false }
