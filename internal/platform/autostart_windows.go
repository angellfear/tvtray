//go:build windows

package platform

import (
	"os"

	"golang.org/x/sys/windows/registry"
)

// RunKey is the per-user autostart registry location; RunValue is the value
// name (lowercase, matching what previous versions wrote).
const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "tvtray"
)

// EnableAutostart adds the running exe to the per-user Run key.
func EnableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(runValue, `"`+exe+`"`)
}

// DisableAutostart removes the Run entry (both case variants older versions
// may have written).
func DisableAutostart() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	k.DeleteValue(runValue) //nolint:errcheck // missing value is fine
	_ = k.DeleteValue("TvTray")
	return nil
}
