//go:build !windows

package platform

// SetProcessDPIAware is a no-op outside Windows.
func SetProcessDPIAware() {}
