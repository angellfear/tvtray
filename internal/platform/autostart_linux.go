//go:build linux

package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// autostartFile is the XDG autostart entry shown by desktop environments.
const autostartFile = "tvtray.desktop"

// EnableAutostart writes a .desktop file into ~/.config/autostart.
func EnableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, "autostart")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=TvTray
Comment=Samsung TV control from the tray
Exec=%q
Terminal=false
X-GNOME-Autostart-enabled=true
`, exe)
	return os.WriteFile(filepath.Join(dir, autostartFile), []byte(body), 0o644)
}

// DisableAutostart removes the autostart .desktop entry, if any.
func DisableAutostart() error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(dir, "autostart", autostartFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // never enabled: nothing to remove
		return err
	}
	return nil
}
