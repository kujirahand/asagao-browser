//go:build !windows

package clog

import "os"

// osTerminalSupportsANSI: a character device on a Unix-like system takes
// ANSI escape sequences.
func osTerminalSupportsANSI(*os.File) bool { return true }
