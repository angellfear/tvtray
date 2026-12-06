//go:build windows

package platform

import "syscall"

var (
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDpiAwareness        = shcore.NewProc("SetProcessDpiAwareness")
	procSetProcessDPIAwareOld         = user32.NewProc("SetProcessDPIAware")
)

var shcore = syscall.NewLazyDLL("shcore.dll")

// SetProcessDPIAware declares per-monitor-v2 DPI awareness for the whole
// process, so GetCursorPos / GetWindowRect / SetWindowPos from any goroutine
// use physical pixels — the same space gio renders in (its window threads
// enable awareness per-thread otherwise). Call once at startup.
func SetProcessDPIAware() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (HANDLE)-4
	ctx := ^uintptr(3)
	if r, _, _ := procSetProcessDpiAwarenessContext.Call(ctx); r != 0 {
		return
	}
	// Win 8.1: PROCESS_PER_MONITOR_DPI_AWARE = 2
	if r, _, _ := procSetProcessDpiAwareness.Call(2); r == 0 {
		procSetProcessDPIAwareOld.Call()
	}
}
