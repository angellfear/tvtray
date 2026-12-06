//go:build !windows

package platform

import "os"

// SystemLanguage reads the environment locale ("ru_RU" etc.), or "" when
// unavailable.
func SystemLanguage() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if s := os.Getenv(v); s != "" {
			return s
		}
	}
	return ""
}
