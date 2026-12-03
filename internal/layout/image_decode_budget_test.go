package layout

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/warn"
)

// The same file spelled three ways (a.png, ./a.png, sub/../a.png) is one
// cache entry: it is opened and validated once, and every reference still
// lays out an image. Regression test for Issue #75.
func TestImageAliasesReadOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.png"), solidPNG(t, 16, 16), 0o600); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(dir, "a.png")
	src := `<img src="a.png"><img src="./a.png"><img src="sub/../a.png"><img src="` + abs + `">`
	opt := Options{
		PageWidth: 595, PageHeight: 842,
		BaseDir: dir,
		Warn:    &warn.Collector{},
	}
	imageReadCount.Store(0)
	pages := layoutSrc(t, src, opt)
	if got := imageReadCount.Load(); got != 1 {
		t.Fatalf("image reads = %d, want 1 (all spellings are the same file)", got)
	}
	if n := len(imageItems(pages)); n != 4 {
		t.Fatalf("image items = %d, want 4 (every spelling still lays out)", n)
	}
}

// The layout stage fully decodes images only to validate them for
// warnings, and those decodes share a total pixel budget. A PNG whose
// header parses but whose pixel data is truncated is reported while the
// budget lasts; once an earlier image has spent the budget, the extra
// decode is skipped (silently: the dimensions are usable, so the image
// still lays out and no spurious warning appears).
func TestLayoutImageDecodeBudget(t *testing.T) {
	dir := t.TempDir()
	good := solidPNG(t, 10, 10)
	if err := os.WriteFile(filepath.Join(dir, "good.png"), good, 0o600); err != nil {
		t.Fatal(err)
	}
	// 40 bytes keep the signature and IHDR (DecodeConfig succeeds at
	// 10x10) but truncate the pixel data, so a full Decode fails.
	bad := solidPNG(t, 10, 10)[:40]
	if err := os.WriteFile(filepath.Join(dir, "bad.png"), bad, 0o600); err != nil {
		t.Fatal(err)
	}
	src := `<img src="good.png"><img src="bad.png">`
	newOpt := func(c *warn.Collector) Options {
		return Options{
			PageWidth: 595, PageHeight: 842,
			BaseDir: dir,
			Warn:    c,
		}
	}
	hasDecodeWarning := func(c *warn.Collector, key string) bool {
		for _, w := range c.Sorted() {
			if w.Kind == "image-decode" && w.Key == key {
				return true
			}
		}
		return false
	}
	budgetWarnings := func(c *warn.Collector) []warn.Warning {
		var out []warn.Warning
		for _, w := range c.Sorted() {
			if w.Kind == "image-decode-budget" {
				out = append(out, w)
			}
		}
		return out
	}

	// Control: with the default budget the truncated image is decoded
	// and reported.
	c := &warn.Collector{}
	pages := layoutSrc(t, src, newOpt(c))
	if !hasDecodeWarning(c, "bad.png") {
		t.Fatalf("with budget available, truncated image was not reported: %v", c.Sorted())
	}
	if n := len(budgetWarnings(c)); n != 0 {
		t.Fatalf("budget warnings = %v, want none while the budget lasts", budgetWarnings(c))
	}
	if n := len(imageItems(pages)); n != 2 {
		t.Fatalf("image items = %d, want 2", n)
	}

	// good.png (100 pixels) spends a 150-pixel budget, leaving too
	// little for bad.png (100 pixels): its validation decode is
	// skipped, so no warning, but it still lays out.
	saved := maxLayoutImageDecodePixels
	maxLayoutImageDecodePixels = 150
	defer func() { maxLayoutImageDecodePixels = saved }()

	c = &warn.Collector{}
	pages = layoutSrc(t, src, newOpt(c))
	if hasDecodeWarning(c, "bad.png") {
		t.Fatalf("over-budget decode was not skipped: %v", c.Sorted())
	}
	// The skip itself is reported, aggregated into a single entry.
	if bw := budgetWarnings(c); len(bw) != 1 || bw[0].Count != 1 {
		t.Fatalf("budget warnings = %v, want one entry with count 1", bw)
	}
	if n := len(imageItems(pages)); n != 2 {
		t.Fatalf("image items = %d, want 2 (a skipped validation is not a failure)", n)
	}
}

// The decode budget is shared with nested frame documents: an image in
// an iframe does not get a fresh budget. The main document's good.png
// spends the budget, so the frame's truncated bad.png is not decoded and
// not reported.
func TestLayoutImageDecodeBudgetSharedWithFrames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "good.png"), solidPNG(t, 10, 10), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.png"), solidPNG(t, 10, 10)[:40], 0o600); err != nil {
		t.Fatal(err)
	}
	src := `<img src="good.png"><iframe width="200" height="100" srcdoc="<img src='bad.png'>"></iframe>`

	saved := maxLayoutImageDecodePixels
	maxLayoutImageDecodePixels = 150
	defer func() { maxLayoutImageDecodePixels = saved }()

	c := &warn.Collector{}
	layoutSrc(t, src, Options{
		PageWidth: 595, PageHeight: 842,
		BaseDir: dir,
		Warn:    c,
	})
	sawBudget := false
	for _, w := range c.Sorted() {
		if w.Kind == "image-decode" {
			t.Fatalf("frame image was decoded on a fresh budget: %v", c.Sorted())
		}
		if w.Kind == "image-decode-budget" {
			sawBudget = true
		}
	}
	// The budget warning proves the frame's image really was loaded and
	// its validation skipped on the shared, already-spent budget.
	if !sawBudget {
		t.Fatalf("frame image validation was not skipped on the shared budget: %v", c.Sorted())
	}
}

// The decode budget applies to data URIs as well as files: two different
// data URIs are decoded independently, so the budget is what stops the
// second validation once the first has spent it.
func TestLayoutImageDecodeBudgetDataURI(t *testing.T) {
	good := solidDataURI(t, 10, 10, "png")
	bad := "data:image/png;base64," + base64.StdEncoding.EncodeToString(solidPNG(t, 10, 10)[:40])
	src := `<img src="` + good + `"><img src="` + bad + `">`
	newOpt := func(c *warn.Collector) Options {
		return Options{
			PageWidth: 595, PageHeight: 842,
			BaseDir: t.TempDir(),
			Warn:    c,
		}
	}
	anyKind := func(c *warn.Collector, kind string) bool {
		for _, w := range c.Sorted() {
			if w.Kind == kind {
				return true
			}
		}
		return false
	}

	c := &warn.Collector{}
	layoutSrc(t, src, newOpt(c))
	if !anyKind(c, "image-decode") {
		t.Fatalf("with budget available, truncated data URI was not reported: %v", c.Sorted())
	}
	if anyKind(c, "image-decode-budget") {
		t.Fatalf("budget warning while the budget lasts: %v", c.Sorted())
	}

	saved := maxLayoutImageDecodePixels
	maxLayoutImageDecodePixels = 150
	defer func() { maxLayoutImageDecodePixels = saved }()

	c = &warn.Collector{}
	pages := layoutSrc(t, src, newOpt(c))
	if anyKind(c, "image-decode") {
		t.Fatalf("over-budget data URI decode was not skipped: %v", c.Sorted())
	}
	if !anyKind(c, "image-decode-budget") {
		t.Fatalf("over-budget data URI skip was not reported: %v", c.Sorted())
	}
	if n := len(imageItems(pages)); n != 2 {
		t.Fatalf("image items = %d, want 2 (a skipped validation is not a failure)", n)
	}
}
