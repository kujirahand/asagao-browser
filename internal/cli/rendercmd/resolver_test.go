package rendercmd

import (
	"net/url"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func parseDoc(t *testing.T, html string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestNewResolver(t *testing.T) {
	page, err := url.Parse("https://example.com/dir/page.html")
	if err != nil {
		t.Fatal(err)
	}
	plain := parseDoc(t, `<html><head><title>t</title></head><body>x</body></html>`)
	if got := newResolver(plain, page)("a.html"); got != "https://example.com/dir/a.html" {
		t.Errorf("relative = %q", got)
	}
	if got := newResolver(plain, page)("/root.html"); got != "https://example.com/root.html" {
		t.Errorf("root-relative = %q", got)
	}
	if got := newResolver(plain, page)(""); got != "" {
		t.Errorf("empty = %q, want empty", got)
	}
	based := parseDoc(t, `<html><head><base href="https://example.com/sub/"></head><body>x</body></html>`)
	if got := newResolver(based, page)("a.html"); got != "https://example.com/sub/a.html" {
		t.Errorf("base href = %q", got)
	}
	if got := newResolver(plain, nil)("a.html"); got != "a.html" {
		t.Errorf("file input = %q, want as written", got)
	}
}
