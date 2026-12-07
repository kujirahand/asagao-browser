//go:build windows

package clog

import (
	"os"

	"golang.org/x/sys/windows"
)

// osTerminalSupportsANSI reports whether the console behind f interprets
// ANSI escape sequences: virtual terminal processing is already on, or
// enabling it succeeds. A legacy console that refuses gets no color.
func osTerminalSupportsANSI(f *os.File) bool {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return false
	}
	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return true
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
