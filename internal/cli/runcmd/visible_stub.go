//go:build !browser

package runcmd

import (
	"fmt"
	"io"

	"github.com/kujirahand/asagao-browser/internal/browser"
)

// runVisible reports that the window is not part of this build.
func runVisible(runScript func() int, tab *browser.Tab, stderr io.Writer, cleanup func()) int {
	fmt.Fprintln(stderr, "run: -visible needs the browser build (use the asagao command)")
	return 1
}
