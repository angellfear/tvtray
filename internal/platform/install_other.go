//go:build unix

package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"tvtray/internal/i18n"
)

// BrowseFolder is unsupported outside Windows; the path field stays manual.
func BrowseFolder(title, startDir string) (string, error) {
	return "", fmt.Errorf("folder picker is not supported on this platform")
}

// IsAccessDenied reports whether err means the folder is not ours to write
// to. There is no elevation to turn to here: the installer asks for another
// folder.
func IsAccessDenied(err error) bool {
	return errors.Is(err, fs.ErrPermission)
}

// RunElevated has no counterpart on this system.
func RunElevated(exe string, args ...string) (int, error) {
	return -1, i18n.Errorf("err.noElevation")
}

// GrantUsersWrite is not needed: the folder belongs to whoever installs.
func GrantUsersWrite(dir string) error { return nil }

// StartDetached launches exe without waiting and without a terminal: in a
// session of its own, so that it outlives its launcher.
func StartDetached(exe string, args ...string) error {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd.Start()
}

// RemoveDirAfterExit deletes dir at once: a running executable can be
// unlinked here, and the folder with it.
func RemoveDirAfterExit(dir string) error { return os.RemoveAll(dir) }
