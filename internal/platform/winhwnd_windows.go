//go:build windows

package platform

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procSetForegroundWnd  = user32.NewProc("SetForegroundWindow")
	procShowWindow        = user32.NewProc("ShowWindow")
	procGetWindowRectHWND = user32.NewProc("GetWindowRect")
	procGetClientRectHWND = user32.NewProc("GetClientRect")
	procClientToScreen    = user32.NewProc("ClientToScreen")
	procGetClassNameW     = user32.NewProc("GetClassNameW")
	procEnumThreadWindows = user32.NewProc("EnumThreadWindows")
	procGetWindowLongW    = user32.NewProc("GetWindowLongW")
	procSetWindowLongW    = user32.NewProc("SetWindowLongW")
)

// ResizeHWND sets the window's client area — the part gio draws in — to w×h
// screen pixels, keeping its place and z-order and leaving the foreground
// window alone. The frame of a decorated window is added to the outer size.
func ResizeHWND(hwnd uintptr, w, h int) bool {
	var client struct{ Left, Top, Right, Bottom int32 }
	if r, _, _ := procGetClientRectHWND.Call(hwnd, uintptr(unsafe.Pointer(&client))); r != 0 {
		if _, _, ow, oh := HWNDRect(hwnd); ow > int(client.Right) && oh > int(client.Bottom) {
			w += ow - int(client.Right)
			h += oh - int(client.Bottom)
		}
	}
	const swpNoMove, swpNoZOrder, swpNoActivate = 0x0002, 0x0004, 0x0010
	r, _, _ := procSetWindowPos.Call(hwnd, 0, 0, 0,
		uintptr(int32(w)), uintptr(int32(h)), swpNoMove|swpNoZOrder|swpNoActivate)
	return r != 0
}

// ThreadWindow returns the top-level window of the calling thread with this
// class name; 0 while there is none. That is how a window is told from any
// other: gio gives each of its windows a thread of its own and runs w.Run's
// functions on it, where a title can be another window's too. Call it on the
// window's own thread.
func ThreadWindow(class string) uintptr {
	var found uintptr
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		buf := make([]uint16, 256)
		n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if syscall.UTF16ToString(buf[:n]) != class {
			return 1
		}
		found = hwnd
		return 0
	})
	procEnumThreadWindows.Call(uintptr(windows.GetCurrentThreadId()), cb, 0)
	return found
}

// PlaceHWND moves the window with this handle to x, y (screen pixels),
// keeping its size.
func PlaceHWND(hwnd uintptr, x, y int) bool {
	const swpNoSize, swpNoZOrder = 0x0001, 0x0004
	r, _, _ := procSetWindowPos.Call(hwnd, 0,
		uintptr(int32(x)), uintptr(int32(y)), 0, 0, swpNoSize|swpNoZOrder)
	return r != 0
}

// RaiseHWND shows the window and brings it to the foreground.
func RaiseHWND(hwnd uintptr) {
	procShowWindow.Call(hwnd, 5) // SW_SHOW
	procSetForegroundWnd.Call(hwnd)
}

// ShowPopupHWND shows a hidden popup window in front of all the other
// windows and gives it the focus.
func ShowPopupHWND(hwnd uintptr) {
	const swpNoMove, swpNoSize, swpShowWindow = 0x0002, 0x0001, 0x0040
	procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, // HWND_TOPMOST
		swpNoMove|swpNoSize|swpShowWindow)
	procSetForegroundWnd.Call(hwnd)
}

// HideHWND hides the window, keeping it whole for the next show.
func HideHWND(hwnd uintptr) {
	procShowWindow.Call(hwnd, 0) // SW_HIDE
}

// HWNDSetPopup makes the window a tray popup. Do it while the window is
// still hidden, before it is first shown: a tool window, in Windows terms,
// gets no taskbar button and no Alt+Tab entry, and topmost keeps it above
// the other windows even where Windows refuses to bring it to the front.
func HWNDSetPopup(hwnd uintptr) {
	const (
		wsExToolwindow, wsExAppwindow  = 0x00000080, 0x00040000
		swpNoMove, swpNoSize           = 0x0002, 0x0001
		swpNoActivate, swpFrameChanged = 0x0010, 0x0020
		hwndTopmost                    = ^uintptr(0)
		gwlExStyle                     = ^uintptr(19) // GWL_EXSTYLE, -20
	)
	st, _, _ := procGetWindowLongW.Call(hwnd, gwlExStyle)
	st = st&^wsExAppwindow | wsExToolwindow
	procSetWindowLongW.Call(hwnd, gwlExStyle, st)
	procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate|swpFrameChanged)
}

// HWNDRect returns the outer window rect in screen pixels; zeros on failure.
func HWNDRect(hwnd uintptr) (x, y, w, h int) {
	var rect struct{ Left, Top, Right, Bottom int32 }
	r, _, _ := procGetWindowRectHWND.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	if r == 0 {
		return 0, 0, 0, 0
	}
	return int(rect.Left), int(rect.Top), int(rect.Right - rect.Left), int(rect.Bottom - rect.Top)
}

// HWNDInvisibleBorder returns the width of the invisible resize border at
// the sides and bottom of a decorated window, in pixels: its frame around the
// client area minus the 1px line drawn on it. A maximized window hangs these
// borders off the screen; 0 for a window without a frame.
func HWNDInvisibleBorder(hwnd uintptr) int {
	var client struct{ Left, Top, Right, Bottom int32 }
	if r, _, _ := procGetClientRectHWND.Call(hwnd, uintptr(unsafe.Pointer(&client))); r == 0 {
		return 0
	}
	_, _, ow, _ := HWNDRect(hwnd)
	return max(0, (ow-int(client.Right))/2-1)
}

// HWNDClientOrigin returns the screen position of the window's client-area
// top-left (0,0 for the gio frame): the outer rect carries the title bar and
// borders that gio's coordinate space does not include.
func HWNDClientOrigin(hwnd uintptr) (x, y int) {
	var rect struct{ Left, Top, Right, Bottom int32 }
	if r, _, _ := procGetClientRectHWND.Call(hwnd, uintptr(unsafe.Pointer(&rect))); r == 0 {
		return 0, 0
	}
	var pt struct{ X, Y int32 }
	if r, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt))); r == 0 {
		return 0, 0
	}
	return int(pt.X), int(pt.Y)
}
