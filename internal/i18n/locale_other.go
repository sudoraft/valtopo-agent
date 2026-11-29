//go:build !windows

package i18n

// systemLocale has nothing beyond the environment variables on Unix-like systems.
func systemLocale() string { return "" }
