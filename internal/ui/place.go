package ui

import (
	"gioui.org/app"

	"tvtray/internal/platform"
)

// Windows gio creates are drawn several times while they are still being set
// up and not shown: Windows sizes one, and every sizing draws a frame. Its
// ViewEvent, with the native handle, comes only after that, with the window
// already on screen. So a window that must appear in a particular place is
// fitted in its first frame, while it can't be seen; fitting it at the
// ViewEvent showed it first wherever Windows had created it, then made it
// jump. (So does resizing through w.Option: it shows the window at once.)

// earlyWindow is a window's native handle as far as it is known: looked up
// on the window's own thread in the first frames, brought by the ViewEvent
// after them.
type earlyWindow struct {
	hwnd uintptr // once the ViewEvent brought it
	done uintptr // the handle fit last, if any
}

// run calls fit with the window's handle on the window's own thread: Win32
// calls send messages to the window, and they belong to its thread. It
// reports whether fit ran: not while there is no handle.
func (e *earlyWindow) run(w *app.Window, fit func(hwnd uintptr)) (ran bool) {
	w.Run(func() {
		hwnd := e.hwnd
		if hwnd == 0 { // the ViewEvent hasn't come yet: this thread's window
			hwnd = platform.ThreadWindow(app.ID)
		}
		if hwnd != 0 {
			fit(hwnd)
			e.done = hwnd
			ran = true
		}
	})
	return ran
}

// viewEvent takes the handle the ViewEvent brought — the window is on screen
// by now — and, when the frames didn't fit this very window, fits it now.
// Runs on the window's own thread, where fit is called directly: a Run from
// inside a Run would wait for this very thread.
func (e *earlyWindow) viewEvent(hwnd uintptr, fit func(hwnd uintptr)) {
	e.hwnd = hwnd
	if e.done != hwnd {
		fit(hwnd)
		e.done = hwnd
	}
}

// sizeAndPlace gives a window's client area — the part gio draws in — a size
// in pixels (a zero keeps that dimension) and puts its corner at the point
// where pos wants a window of the resulting outer size. Must run on the
// window's own thread.
func sizeAndPlace(hwnd uintptr, wd, h int, pos func(hwnd uintptr, ow, oh int) (x, y int)) {
	if wd > 0 && h > 0 {
		platform.ResizeHWND(hwnd, wd, h)
	}
	if _, _, ow, oh := platform.HWNDRect(hwnd); ow > 0 && oh > 0 {
		x, y := pos(hwnd, ow, oh)
		platform.PlaceHWND(hwnd, x, y)
	}
}

// screenCenter is where a window of this size goes to sit in the middle of
// the screen's work area.
func screenCenter(_ uintptr, ow, oh int) (x, y int) {
	wx, wy, ww, wh := workArea()
	return wx + max(0, (ww-ow)/2), wy + max(0, (wh-oh)/2)
}

// screenRight is where it goes to stand flush at the right edge of the work
// area, centered vertically: the remote's place. What touches the edge and
// gets centered is the frame seen — the invisible resize border of a
// decorated window hangs off the screen, as a maximized window's does —, so
// no strip of desktop shows between the window and the edge.
func screenRight(hwnd uintptr, ow, oh int) (x, y int) {
	wx, wy, ww, wh := workArea()
	border := platform.HWNDInvisibleBorder(hwnd)
	return wx + ww - ow + border, wy + max(0, (wh-oh+border)/2)
}

// workArea is the screen without the taskbar; the whole screen where the OS
// doesn't say.
func workArea() (x, y, w, h int) {
	if x, y, w, h = platform.ScreenWorkArea(); w > 0 && h > 0 {
		return x, y, w, h
	}
	w, h = platform.ScreenSize()
	return 0, 0, w, h
}
