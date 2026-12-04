//go:build !windows

package locale

// DisplayLanguage returns an empty string on platforms without native detection.
func DisplayLanguage() string { return "" }
