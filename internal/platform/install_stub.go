//go:build !windows && !linux

package platform

import (
	"os"
	"path/filepath"
)

// DefaultInstallDir is where the installer proposes to put the app: a folder
// of the user's own.
func DefaultInstallDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, "TvTray")
}

// CreateShortcut adds nothing on this system.
func CreateShortcut(target string) error { return nil }

// RemoveShortcut removes nothing on this system.
func RemoveShortcut() {}

// KillOthers has no implementation here; the old copy goes on running from
// its unlinked file until it is restarted.
func KillOthers(path string) {}
