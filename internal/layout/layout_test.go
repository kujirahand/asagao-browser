package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/font/gofont/goregular"
)

func run(t *testing.T, src string) []*Page {
	t.Helper()
	return runOpts(t, src, Options{})
}

// runOpts lays out src on A4; only opt.Scale is taken from opt.
func runOpts(t *testing.T, src string, opt Options) []*Page {
	t.Helper()
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	return layoutWithFonts(t, src, opt, fonts)
}

// invoiceFonts fixes font metrics for the fixture's pagination assertions.
// Go Regular lacks Japanese glyphs, so these tests exercise layout rather than
// verifying the appearance of Japanese text.
func invoiceFonts(t *testing.T) *text.FontSet {
	t.Helper()
	path := filepath.Join(t.TempDir(), "regular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	fonts, err := text.LoadFontSet([]string{filepath.Dir(path)}, path, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return fonts
}

func layoutWithFonts(t *testing.T, src string, opt Options, fonts *text.FontSet) []*Page {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	pages, err := Layout(doc, styles, fonts, Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Scale: opt.Scale})
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

func TestMinimalFixture(t *testing.T) {
	src, err := os.ReadFile("../../testdata/minimal.html")
	if err != nil {
		t.Fatal(err)
	}
	pages := run(t, string(src))
	if len(pages) < 1 {
		t.Fatalf("got %d pages, want >= 1", len(pages))
	}
	if len(pages[0].Items) == 0 {
		t.Error("first page has no items")
	}
}

func TestForcedBreak(t *testing.T) {
	pages := run(t, `<body><p>a</p><div style="page-break-after:always"></div><p>b</p></body>`)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	// No trailing blank page after a final forced break.
	pages = run(t, `<body><p>a</p><div style="page-break-after:always"></div></body>`)
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
}

func TestOverflowPaginates(t *testing.T) {
	pages := run(t, `<body>`+strings.Repeat("<p>line</p>", 200)+`</body>`)
	if len(pages) < 2 {
		t.Fatalf("got %d pages, want >= 2", len(pages))
	}
}

// Issue #507: a keep-together box (a background makes it one) with a
// definite height smaller than its contents. The box fits on one
// page but the overflow does not, so the inner units must survive:
// merging them into one unit — whether the box's own height or the
// full overflowed height — would swallow the page breaks inside and
// strand the trailing content on the first page.
func TestKeepTogetherOverflowStillPaginates(t *testing.T) {
	src := `<body><div style="height:100px;background:#f00">` +
		strings.Repeat("<p>line</p>", 200) +
		`</div><p>after</p></body>`
	pages := run(t, src)
	if len(pages) < 3 {
		t.Fatalf("got %d pages, want >= 3", len(pages))
	}
	found := false
	for _, pg := range pages {
		for _, it := range pg.Items {
			if tx, ok := it.(TextItem); ok && tx.Text == "after" {
				found = true
			}
		}
	}
	if !found {
		t.Error("trailing content after the overflowing box was lost")
	}
}

func TestInvoiceThreePages(t *testing.T) {
	src, err := os.ReadFile("../../testdata/invoice.html")
	if err != nil {
		t.Fatal(err)
	}
	// 実寸（Scale なし）で 3 ページに収まる。名前と印鑑を同じ行にしたことで
	// 差出人欄が低くなり、以前あった約 6pt の溢れは解消した。
	// Fits on 3 pages at real size; putting the name and the stamp on one
	// row made the sender box short enough to remove the old overflow.
	// #573 で line-height: normal がブラウザ準拠の行高になった際、サンプルの
	// CSS（.pad と h1 の余白）を詰め直して 3 ページを維持した。
	// When #573 made line-height: normal match browsers, the sample CSS
	// (.pad and h1 spacing) was retuned to keep the 3-page fit.
	pages := layoutWithFonts(t, string(src), Options{}, invoiceFonts(t))
	if len(pages) != 3 {
		t.Errorf("invoice laid out on %d pages, want 3", len(pages))
	}
}

func TestInvoiceScaledPagesKeepRealSize(t *testing.T) {
	src, err := os.ReadFile("../../testdata/invoice.html")
	if err != nil {
		t.Fatal(err)
	}
	pages := layoutWithFonts(t, string(src), Options{Scale: 0.95}, invoiceFonts(t))
	if len(pages) != 3 {
		t.Errorf("scaled invoice laid out on %d pages, want 3", len(pages))
	}
	for _, p := range pages {
		if p.Scale != 0.95 || p.Width < 595 || p.Width > 596 {
			t.Errorf("page = %vx%v scale %v, want real size with scale 0.95", p.Width, p.Height, p.Scale)
		}
	}
}

func TestInvoiceTableHeadersNotWrapped(t *testing.T) {
	src, err := os.ReadFile("../../testdata/invoice.html")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, p := range layoutWithFonts(t, string(src), Options{}, invoiceFonts(t)) {
		for _, it := range p.Items {
			switch ti := it.(type) {
			case TextItem:
				found[ti.Text] = true
			case *TextItem:
				found[ti.Text] = true
			}
		}
	}
	for _, h := range []string{"数量", "単価", "金額", "備考"} {
		if !found[h] {
			t.Errorf("table header %q is not laid out as a single text run", h)
		}
	}
}

func TestSiblingMarginsCollapse(t *testing.T) {
	pages := run(t, `<body><div style="margin-bottom:40px">AAA</div><div style="margin-top:40px">BBB</div></body>`)
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	var ya, yb float64
	for _, it := range pages[0].Items {
		if tx, ok := it.(TextItem); ok {
			switch tx.Text {
			case "AAA":
				ya = tx.Y
			case "BBB":
				yb = tx.Y
			}
		}
	}
	if ya == 0 || yb == 0 {
		t.Fatalf("texts not found: AAA=%v BBB=%v", ya, yb)
	}
	// Line height 12pt + collapsed margin max(30pt, 30pt) = 42pt between
	// baselines. Without collapsing the gap would be 12 + 30 + 30 = 72pt.
	if d := yb - ya; d < 36 || d > 48 {
		t.Errorf("baseline distance = %.1f, want about 42 (collapsed margins)", d)
	}
}
