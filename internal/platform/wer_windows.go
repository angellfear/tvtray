//go:build windows

package platform

import (
	"golang.org/x/sys/windows/registry"
)

const werLocalDumps = `SOFTWARE\Microsoft\Windows\Windows Error Reporting\LocalDumps`

// EnableCrashDumps registers WER LocalDumps for the executable so a native
// crash (GPU driver loss taking down OpenGL, C-level faults) leaves a full
// dump even when Go's recover never runs and WER UI is disabled. Needs
// admin, so it belongs to the elevated install path.
func EnableCrashDumps(exeName string) error {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, werLocalDumps+`\`+exeName, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetExpandStringValue("DumpFolder", `%LOCALAPPDATA%\TvTray\dumps`); err != nil {
		return err
	}
	// 2 = full dump; the process is small, and a full dump survives heap
	// analysis of native fault contexts that a mini dump loses.
	if err := k.SetDWordValue("DumpType", 2); err != nil {
		return err
	}
	return k.SetDWordValue("DumpCount", 10)
}

// DisableCrashDumps removes the WER registration (uninstall cleanup).
func DisableCrashDumps(exeName string) error {
	return registry.DeleteKey(registry.LOCAL_MACHINE, werLocalDumps+`\`+exeName)
}
