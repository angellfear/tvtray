//go:build !windows

package platform

import (
	"os/exec"
	"runtime"
)

// OpenURL opens url in the default browser.
func OpenURL(url string) {
	launcher := map[string]string{"linux": "xdg-open", "darwin": "open"}[runtime.GOOS]
	if launcher == "" {
		return
	}
	exec.Command(launcher, url).Start() //nolint:errcheck // best effort
}
