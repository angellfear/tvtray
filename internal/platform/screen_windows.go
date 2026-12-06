//go:build windows

package platform

import "unsafe"

var (
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procMonitorFromPoint = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW  = user32.NewProc("GetMonitorInfoW")
)

// ScreenSize returns the primary screen size in pixels; 0,0 if unknown.
// The process is DPI-aware (GLFW sets that up), so these are real pixels.
func ScreenSize() (w, h int) {
	r1, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	r2, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	w, h = int(int32(r1)), int(int32(r2))
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	return w, h
}

// ScreenWorkArea returns the primary screen's work area in screen pixels —
// the screen without the taskbar, wherever it is docked. Zeros if unknown.
func ScreenWorkArea() (x, y, w, h int) {
	type rect struct{ Left, Top, Right, Bottom int32 }
	var mi struct {
		Size          uint32
		Monitor, Work rect
		Flags         uint32
	}
	mi.Size = uint32(unsafe.Sizeof(mi))
	const primaryPoint = 0 // POINT (0, 0), passed by value in one register
	const monitorDefaultToPrimary = 1
	mon, _, _ := procMonitorFromPoint.Call(primaryPoint, monitorDefaultToPrimary)
	if mon == 0 {
		return 0, 0, 0, 0
	}
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return 0, 0, 0, 0
	}
	return int(mi.Work.Left), int(mi.Work.Top),
		int(mi.Work.Right - mi.Work.Left), int(mi.Work.Bottom - mi.Work.Top)
}

// ScreenWorkHeight is the usable height above the taskbar; falls back to
// the full height when the metric is unavailable.
func ScreenWorkHeight() int {
	_, h := ScreenSize()
	if r, _, _ := procGetSystemMetrics.Call(17); r != 0 { // SM_CYFULLSCREEN
		if wh := int(int32(r)); wh > 0 {
			return wh
		}
	}
	return h
}
