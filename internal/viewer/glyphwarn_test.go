//go:build browser

package viewer

import (
	"bytes"
	"strings"
	"testing"
)

// Issue #434: when a page showed characters the font could not draw,
// the browser says so on the console after the window closes.
func TestReportMissingGlyphs(t *testing.T) {
	var buf bytes.Buffer
	reportMissingGlyphs(&buf, true)
	out := buf.String()
	if !strings.Contains(out, "tofu") {
		t.Errorf("missing=true printed %q, want a notice mentioning tofu", out)
	}
	if n := strings.Count(out, "\n"); n != 1 {
		t.Errorf("notice spans %d lines, want exactly 1", n)
	}

	buf.Reset()
	reportMissingGlyphs(&buf, false)
	if buf.Len() != 0 {
		t.Errorf("missing=false printed %q, want no output", buf.String())
	}
}
