//go:build asagao_js

package giobackend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/layout"
)

// With scripts on, <noscript> stays in the DOM (scripts and
// hydration see it, in document order) but its content is not laid
// out. Before Issue #496 the elements were pruned from the shared
// tree before scripts ran, which broke React hydration of pages
// whose SSR output contains a <noscript> sibling.
func TestNoscriptStaysInDOMButNotRendered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ns.html")
	html := `<!doctype html>
<body>
<div id="wrap"><noscript><p>fallback text</p></noscript><article id="art"><p>real text</p></article></div>
<script>
var wrap = document.getElementById("wrap");
document.title = [
  document.getElementsByTagName("noscript").length,
  wrap.childNodes[0].tagName,
  wrap.childNodes[1].tagName,
  wrap.childNodes[0].textContent
].join(",");
</script>
</body>`
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	got, _, err := p.Session.Eval("document.title", "noscript test")
	if err != nil {
		t.Fatal(err)
	}
	if want := "1,NOSCRIPT,ARTICLE,fallback text"; got != want {
		t.Errorf("script view of noscript = %q, want %q", got, want)
	}
	if !p.Doc.ScriptingEnabled {
		t.Error("ScriptingEnabled = false, want true for a script-run document")
	}

	// The same document laid out for display must not contain the
	// fallback text, while the real content is rendered.
	r := &Renderer{}
	var pages []*layout.Page
	p.Session.Sync(func() {
		var lerr error
		pages, lerr = r.LayoutPages(p)
		if lerr != nil {
			err = lerr
		}
	})
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LayoutPages unavailable (fonts?): %v", err)
		}
		t.Fatal(err)
	}
	var texts []string
	for _, pg := range pages {
		for _, it := range pg.Items {
			if ti, ok := it.(layout.TextItem); ok {
				texts = append(texts, ti.Text)
			}
		}
	}
	joined := strings.Join(texts, " ")
	if strings.Contains(joined, "fallback") {
		t.Errorf("rendered text contains noscript fallback: %q", joined)
	}
	if !strings.Contains(joined, "real") {
		t.Errorf("rendered text lacks the article content: %q", joined)
	}
}
