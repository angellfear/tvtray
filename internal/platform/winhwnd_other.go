//go:build !windows

package platform

// PlaceHWND is not implemented on this OS.
func PlaceHWND(hwnd uintptr, x, y int) bool { return false }

// RaiseHWND is not implemented on this OS.
func RaiseHWND(hwnd uintptr) {}

// ShowPopupHWND is not implemented on this OS.
func ShowPopupHWND(hwnd uintptr) {}

// HideHWND is not implemented on this OS.
func HideHWND(hwnd uintptr) {}

// HWNDSetPopup is not implemented on this OS.
func HWNDSetPopup(hwnd uintptr) {}

// HWNDRect is not implemented on this OS.
func HWNDRect(hwnd uintptr) (x, y, w, h int) { return 0, 0, 0, 0 }

// HWNDInvisibleBorder is not implemented on this OS.
func HWNDInvisibleBorder(hwnd uintptr) int { return 0 }

// ResizeHWND is not implemented on this OS.
func ResizeHWND(hwnd uintptr, w, h int) bool { return false }

// HWNDClientOrigin is not implemented on this OS.
func HWNDClientOrigin(hwnd uintptr) (x, y int) { return 0, 0 }

// ThreadWindow is not implemented on this OS.
func ThreadWindow(class string) uintptr { return 0 }
