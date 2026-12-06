//go:build linux

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"tvtray/internal/icon"
)

// DefaultInstallDir is where the installer proposes to put the app: a folder
// of the user's own, so that the install needs no rights.
func DefaultInstallDir() string { return filepath.Join(dataHome(), "tvtray") }

// dataHome is XDG_DATA_HOME, ~/.local/share by default.
func dataHome() string {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "share")
}

// desktopEntry is the application menu entry of the current user.
func desktopEntry() string { return filepath.Join(dataHome(), "applications", "tvtray.desktop") }

// menuIcon is the entry's icon, in the hicolor theme every menu looks in.
func menuIcon() string {
	return filepath.Join(dataHome(), "icons", "hicolor", "256x256", "apps", "tvtray.png")
}

// CreateShortcut adds an application menu entry for the current user.
func CreateShortcut(target string) error {
	entry := desktopEntry()
	if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		return err
	}
	// The icon is a nicety: a menu shows the entry without it all the same.
	if err := os.MkdirAll(filepath.Dir(menuIcon()), 0o755); err == nil {
		_ = os.WriteFile(menuIcon(), icon.PNG(256, true), 0o644)
	}
	body := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=TvTray\nComment=Samsung TV control from the tray\n"+
		"Exec=%s\nPath=%s\nIcon=tvtray\nTerminal=false\nCategories=Utility;\n",
		desktopArg(target), desktopArg(filepath.Dir(target)))
	return os.WriteFile(entry, []byte(body), 0o644)
}

// desktopArg quotes a path the way a Desktop Entry's Exec line wants: only
// whitespace and the quoting characters make it necessary, and inside the
// quotes a backslash alone is escaped.
func desktopArg(path string) string {
	if !strings.ContainsAny(path, " \t\n\"'\\") {
		return path
	}
	return `"` + strings.ReplaceAll(path, `\`, `\\`) + `"`
}

// RemoveShortcut removes the application menu entry and its icon.
func RemoveShortcut() {
	os.Remove(desktopEntry())
	os.Remove(menuIcon())
}

// KillOthers terminates other processes running the executable at path (an
// older running copy would keep the new one from starting: one instance at a
// time is the rule).
func KillOthers(path string) {
	want := path
	if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		want = filepath.Join(dir, filepath.Base(path))
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	self := os.Getpid()
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		exe, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		if err != nil || strings.TrimSuffix(exe, " (deleted)") != want {
			continue
		}
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
}
