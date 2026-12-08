package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// With scripting enabled, a browser does not render <noscript>:
// style computation forces display:none on it after the cascade, so
// neither an author rule nor an inline style can bring it back
// (Issue #496). Without scripting the element cascades normally and
// its content renders, as in a no-JS browser.
func TestNoscriptDisplayScripting(t *testing.T) {
	src := `<body><style>noscript { display: block }</style>` +
		`<noscript id="ns" style="display:block"><p>fallback</p></noscript></body>`
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	nodes := findAll(doc.Body, "noscript")
	if len(nodes) != 1 {
		t.Fatalf("noscript nodes = %d, want 1", len(nodes))
	}
	ns := nodes[0]

	on := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil,
		ComputeOptions{Media: DefaultMedia(), Scripting: true})
	if got := on.Style(ns).Display; got != "none" {
		t.Errorf("scripting on: noscript display = %q, want %q", got, "none")
	}

	off := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil,
		ComputeOptions{Media: DefaultMedia()})
	if got := off.Style(ns).Display; got != "block" {
		t.Errorf("scripting off: noscript display = %q, want %q (author rule applies)", got, "block")
	}
}
