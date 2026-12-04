package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// runBanded lays out src as a continuous page with the given band
// height (Issue #356).
func runBanded(t *testing.T, src string, band float64) []*Page {
	t.Helper()
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	pages, err := Layout(doc, styles, fonts, Options{
		PageWidth: 200, PageHeight: 100, BaseDir: "../../testdata",
		Continuous: true, MaxPageHeight: band,
	})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// A continuous page taller than MaxPageHeight is split into bands of
// that height, the last one shortened to the remainder, and every
// band holds its own slice of the content (Issue #356).
func TestContinuousBanding(t *testing.T) {
	// Three 160px (=120pt) blocks: a 360pt flow.
	src := `<div style="height:160px;background:#f00">A</div>` +
		`<div style="height:160px;background:#0f0">B</div>` +
		`<div style="height:160px;background:#00f">C</div>`
	pages := runBanded(t, src, 150)
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3 bands", len(pages))
	}
	if pages[0].Height != 150 || pages[1].Height != 150 {
		t.Errorf("band heights = %v, %v, want 150, 150", pages[0].Height, pages[1].Height)
	}
	if pages[2].Height <= 0 || pages[2].Height > 150 {
		t.Errorf("last band height = %v, want the remainder in (0, 150]", pages[2].Height)
	}
	total := pages[0].Height + pages[1].Height + pages[2].Height
	single := runBanded(t, src, 0)
	if len(single) != 1 || total != single[0].Height {
		t.Errorf("band heights sum = %v, want the unbanded page height %v", total, single[0].Height)
	}
	// Each band paints its own block's fill.
	for i, p := range pages {
		if len(fills([]*Page{p})) == 0 {
			t.Errorf("band %d has no fill items", i)
		}
	}
}

// Content shorter than the band height stays a single page.
func TestContinuousBandingShortPage(t *testing.T) {
	pages := runBanded(t, `<div style="height:50px">x</div>`, 120)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
}

// Without MaxPageHeight the same tall content stays one page.
func TestContinuousNoBandingByDefault(t *testing.T) {
	src := `<div style="height:160px">A</div><div style="height:160px">B</div><div style="height:160px">C</div>`
	pages := runBanded(t, src, 0)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	if pages[0].Height < 360 {
		t.Errorf("page height = %v, want >= 360", pages[0].Height)
	}
}
