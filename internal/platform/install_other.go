//go:build !windows

package platform

import "fmt"

// BrowseFolder is unsupported outside Windows; the path field stays manual.
func BrowseFolder(title, startDir string) (string, error) {
	return "", fmt.Errorf("folder picker is not supported on this platform")
}
