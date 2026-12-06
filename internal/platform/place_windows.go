//go:build windows

package platform

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	procEnumWindows        = user32.NewProc("EnumWindows")
	procGetWindowTextW     = user32.NewProc("GetWindowTextW")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procSetWindowPos       = user32.NewProc("SetWindowPos")
)

// HasWindowPlacement reports whether this OS can find and move windows.
func HasWindowPlacement() bool { return true }

// ourWindow returns the top-level window of this process with the exact
// title; 0 when there is none yet (Fyne creates the OS window on first Show).
func ourWindow(title string) uintptr {
	var found uintptr
	cb := syscall.NewCallback(func(hwnd, lparam uintptr) uintptr {
		var pid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if uintptr(pid) != lparam {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if syscall.UTF16ToString(buf[:n]) == title {
			found = hwnd
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, uintptr(uint32(os.Getpid())))
	return found
}

// WindowRect returns the outer rect (screen pixels) of our top-level window
// with the exact title; zeros when not found.
func WindowRect(title string) (x, y, w, h int) {
	hwnd := ourWindow(title)
	if hwnd == 0 {
		return 0, 0, 0, 0
	}
	var rect struct{ Left, Top, Right, Bottom int32 }
	r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	if r == 0 {
		return 0, 0, 0, 0
	}
	return int(rect.Left), int(rect.Top), int(rect.Right - rect.Left), int(rect.Bottom - rect.Top)
}

// PlaceWindow moves our top-level window with the exact title to x, y
// (screen pixels), keeping its size.
func PlaceWindow(title string, x, y int) bool {
	hwnd := ourWindow(title)
	if hwnd == 0 {
		return false
	}
	const swpNoSize, swpNoZOrder = 0x0001, 0x0004
	r, _, _ := procSetWindowPos.Call(hwnd, 0,
		uintptr(int32(x)), uintptr(int32(y)), 0, 0, swpNoSize|swpNoZOrder)
	return r != 0
}
