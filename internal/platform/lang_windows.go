//go:build windows

package platform

import "syscall"

var procGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")

// SystemLanguage returns the user UI language as a BCP-ish code ("ru", "en",
// "de-DE"), or "" when unavailable.
func SystemLanguage() string {
	r, _, _ := procGetUserDefaultUILanguage.Call()
	if r == 0 {
		return ""
	}
	lang := uint16(r) & 0x3ff // primary language id
	switch lang {
	case 0x19: // Russian
		return "ru"
	case 0x07: // German
		return "de"
	default:
		return "en"
	}
}

var kernel32 = syscall.NewLazyDLL("kernel32.dll")
