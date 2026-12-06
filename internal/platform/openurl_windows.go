//go:build windows

package platform

import (
	"syscall"
	"unsafe"
)

var procShellExecute = shell32.NewProc("ShellExecuteW")

// OpenURL opens url in the default browser.
func OpenURL(url string) {
	u16, err := syscall.UTF16PtrFromString(url)
	if err != nil {
		return
	}
	procShellExecute.Call(0,
		uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("open"))),
		uintptr(unsafe.Pointer(u16)), 0, 0, 1 /* SW_SHOWNORMAL */)
}
