//go:build asagao_js

package giobackend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// TestParseFileUserAgent checks that the process-wide User-Agent set
// with SetUserAgent (Issue #393) reaches the script session of a
// parsed page, and that clearing it restores the default — a stale
// custom value must not survive into later parses of the same
// process.
func TestParseFileUserAgent(t *testing.T) {
	defer SetUserAgent("")
	path := filepath.Join(t.TempDir(), "ua.html")
	if err := os.WriteFile(path, []byte(`<!doctype html><p>x</p>`), 0o600); err != nil {
		t.Fatal(err)
	}
	navUA := func() string {
		p, err := ParseFile(path)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Session.Close()
		got, _, err := p.Session.Eval("navigator.userAgent", "ua test")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	const custom = "CustomBrowser/1.0"
	SetUserAgent(custom)
	if got := navUA(); got != custom {
		t.Errorf("navigator.userAgent = %q, want %q", got, custom)
	}
	SetUserAgent("")
	if got := navUA(); got != scripting.DefaultUserAgent {
		t.Errorf("navigator.userAgent after reset = %q, want %q", got, scripting.DefaultUserAgent)
	}
}
