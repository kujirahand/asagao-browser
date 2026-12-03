package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// longTable is a multi-page table whose first thead cell paints src.
func longTable(src string, rows int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<table><thead><tr><th style="background-image:url(%s)">H</th></tr></thead><tbody>`, src)
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, `<tr><td style="padding:6px">R%03d</td></tr>`, i)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}

func layoutSrc(t *testing.T, src string, opt Options) []*Page {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t), opt)
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

// A background repeated with thead, and the same URL on an <img>, is opened
// once. A second URL is a second read. The count does not follow the page count.
func TestTheadBackgroundImageReadOnce(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"bg.png", "other.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), solidPNG(t, 16, 16), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src := `<img src="bg.png"><div style="width:40pt;padding-top:16pt;background-image:url(other.png)"></div>` + longTable("bg.png", 80)
	opt := Options{
		PageWidth: 240, PageHeight: 220,
		MarginTop: 12, MarginBottom: 12,
		BaseDir: dir,
		Warn:    &warn.Collector{},
	}
	imageReadCount.Store(0)
	pages := layoutSrc(t, src, opt)
	if len(pages) < 3 {
		t.Fatalf("pages = %d, want at least 3", len(pages))
	}
	if n := len(bgItems(pages)); n < len(pages) {
		t.Fatalf("background items = %d, pages = %d", n, len(pages))
	}
	var sawImg bool
	for _, p := range pages {
		for _, it := range p.Items {
			if _, ok := it.(ImageItem); ok {
				sawImg = true
			}
		}
	}
	if !sawImg {
		t.Fatal("img was not laid out, so the shared cache was not exercised")
	}
	if imageReadCount.Load() != 2 {
		t.Fatalf("image reads = %d, want 2 (bg.png once for the img and the repeated thead, other.png once); pages = %d", imageReadCount.Load(), len(pages))
	}

	uri := solidDataURI(t, 8, 8, "png")
	imageReadCount.Store(0)
	pages = layoutSrc(t, longTable(uri, 80), opt)
	if len(pages) < 3 {
		t.Fatalf("data URI pages = %d, want at least 3", len(pages))
	}
	if n := len(bgItems(pages)); n < len(pages) {
		t.Fatalf("data URI background items = %d, pages = %d", n, len(pages))
	}
	if imageReadCount.Load() != 1 {
		t.Fatalf("data URI reads = %d, want 1; pages = %d", imageReadCount.Load(), len(pages))
	}
}
