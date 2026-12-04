//go:build !windows && !darwin

package syslocale

// osLocale reports the OS-level language. There is no OS API on this platform
// beyond the environment variables, so it is always unknown.
var osLocale = func() string { return "" }
