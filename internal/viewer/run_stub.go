//go:build !browser

// Package viewer is the Gio browser window. This file is the build without the
// browser tag: it keeps the package importable, so cmd/asagao builds without
// the GUI dependencies.
package viewer

import "errors"

// Run reports that the browser is not part of this build.
func Run(args []string, kiosk bool) error {
	return errors.New("browser mode is not included in this build (use the asagao browser build for the browser window)")
}
