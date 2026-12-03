// Package tests holds the tests for the root html2pdf package. They use the
// public API where possible and the internal packages for the pure helpers
// behind it (page setup, Markdown HTML generation).
package tests

import (
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/text"
)

// testdataDir is the shared fixture folder at the repository root.
var testdataDir = filepath.Join("..", "testdata")

func skipWithoutFonts(t *testing.T) {
	t.Helper()
	if _, err := text.LoadFonts(nil); err != nil {
		t.Skipf("no system font available: %v", err)
	}
}
