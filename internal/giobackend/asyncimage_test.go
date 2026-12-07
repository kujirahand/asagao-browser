package giobackend

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"gioui.org/op"
)

func TestAsyncImageDecodeInvalidatesBand(t *testing.T) {
	pngURI := lazyTestPNG(t)
	html := `<html><body style="margin:0"><img src="` + pngURI + `" style="width:100pt;height:50pt">` +
		`<div style="height:1000pt"></div></body></html>`
	p, err := ParseFile(writeHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })

	r := NewRenderer()
	r.SetAsyncImages(true)
	doc := layoutOrSkip(t, r, p)
	page := doc.Pages[0]
	if page.Height < 3*bandHeight {
		t.Fatalf("page height %v too short for the test", page.Height)
	}

	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	if page.bands[0] == nil || page.bands[2] == nil {
		t.Fatalf("bands not recorded: %v", page.bands)
	}
	if !page.pendingImages[pngURI][0] {
		t.Fatalf("pendingImages = %v, want band 0 registered for png key", page.pendingImages)
	}
	before := len(page.bands)

	deadline := time.Now().Add(5 * time.Second)
	invalidated := 0
	for time.Now().Before(deadline) {
		if n := doc.RefreshDecodedImages(); n > 0 {
			invalidated = n
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if invalidated != 1 {
		t.Fatalf("RefreshDecodedImages = %d, want 1", invalidated)
	}
	if page.bands[0] != nil {
		t.Error("band 0 (holds the image) was not invalidated")
	}
	if page.bands[2] == nil {
		t.Error("band 2 (no image) was dropped")
	}
	if len(page.bands) != before-1 {
		t.Errorf("%d bands left, want %d", len(page.bands), before-1)
	}
	if len(page.pendingImages) != 0 {
		t.Errorf("pendingImages after refresh = %v, want empty", page.pendingImages)
	}

	page.Draw(&ops, 0, page.Height)
	if page.bands[0] == nil {
		t.Error("band 0 was not re-recorded on redraw")
	}
	if len(page.pendingImages) != 0 {
		t.Errorf("pendingImages after redraw = %v, want empty", page.pendingImages)
	}
	if _, w, h, ok := page.builder.imgCache().lookup(pngURI); !ok || w != 4 || h != 2 {
		t.Errorf("cache lookup = (%d, %d, %v), want (4, 2, true)", w, h, ok)
	}
}

// TestAsyncImagesParallelBands draws a page whose async images sit
// in many different bands in one full-height Draw, so the bands are
// recorded in parallel (Issue #482 Q2). Each recording must collect
// its pending keys into its own sink: under -race this proves the
// collection does not share builder state, and the merged
// pendingImages must name exactly the bands that hold an image.
func TestAsyncImagesParallelBands(t *testing.T) {
	pngURI := lazyTestPNG(t)
	var body strings.Builder
	body.WriteString(`<html><body style="margin:0">`)
	for i := 0; i < 6; i++ {
		body.WriteString(`<img src="` + pngURI + `" style="width:100pt;height:50pt">` +
			`<div style="height:300pt"></div>`)
	}
	body.WriteString(`</body></html>`)
	p, err := ParseFile(writeHTML(t, body.String()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })

	r := NewRenderer()
	r.SetAsyncImages(true)
	doc := layoutOrSkip(t, r, p)
	page := doc.Pages[0]
	nBands := int(page.Height/bandHeight) + 1
	if nBands < 8 {
		t.Fatalf("page has %d bands, want >= 8 for the parallel path", nBands)
	}

	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	pending := page.pendingImages[pngURI]
	if len(pending) < 4 {
		t.Fatalf("pending bands for the image = %v, want at least 4 distinct bands", pending)
	}
	recorded := len(page.bands)

	deadline := time.Now().Add(5 * time.Second)
	invalidated := 0
	for time.Now().Before(deadline) {
		if n := doc.RefreshDecodedImages(); n > 0 {
			invalidated = n
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if invalidated != 1 {
		t.Fatalf("RefreshDecodedImages = %d, want 1", invalidated)
	}
	for idx := range pending {
		if page.bands[idx] != nil {
			t.Errorf("band %d holds the image but was not invalidated", idx)
		}
	}
	if got := len(page.bands); got != recorded-len(pending) {
		t.Errorf("%d bands left, want %d (only pending bands dropped)", got, recorded-len(pending))
	}
	if len(page.pendingImages) != 0 {
		t.Errorf("pendingImages after refresh = %v, want empty", page.pendingImages)
	}
}

func TestSyncImageDecodeDefault(t *testing.T) {
	pngURI := lazyTestPNG(t)
	html := `<html><body style="margin:0"><img src="` + pngURI + `" style="width:100pt;height:50pt">` +
		`<div style="height:1000pt"></div></body></html>`
	p, err := ParseFile(writeHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })

	r := NewRenderer()
	doc := layoutOrSkip(t, r, p)
	page := doc.Pages[0]

	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	if len(page.pendingImages) != 0 {
		t.Fatalf("pendingImages in sync mode = %v, want empty", page.pendingImages)
	}
	if st, ok := page.builder.imgCache().jobState(pngURI); !ok || st != imageReady {
		t.Fatalf("jobState = (%v, %v), want (ready, true)", st, ok)
	}
	if _, w, h, ok := page.builder.imgCache().lookup(pngURI); !ok || w != 4 || h != 2 {
		t.Fatalf("cache lookup = (%d, %d, %v), want (4, 2, true)", w, h, ok)
	}
	if n := doc.PrefetchImages(0, page.Height); n != 0 {
		t.Errorf("PrefetchImages in sync mode = %d, want 0", n)
	}
}

func TestPrefetchImagesWarmsCacheWithoutPending(t *testing.T) {
	pngURI := lazyTestPNG(t)
	html := `<html><body style="margin:0"><img src="` + pngURI + `" style="width:100pt;height:50pt">` +
		`<div style="height:1000pt"></div></body></html>`
	p, err := ParseFile(writeHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })

	r := NewRenderer()
	r.SetAsyncImages(true)
	doc := layoutOrSkip(t, r, p)
	page := doc.Pages[0]

	if n := doc.PrefetchImages(0, page.Height); n != 1 {
		t.Fatalf("PrefetchImages = %d, want 1", n)
	}
	if n := doc.PrefetchImages(0, page.Height); n != 0 {
		t.Errorf("repeat PrefetchImages on covered range = %d, want 0", n)
	}
	if len(page.pendingImages) != 0 {
		t.Fatalf("pendingImages after prefetch = %v, want empty", page.pendingImages)
	}

	deadline := time.Now().Add(5 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		if st, ok := page.builder.imgCache().jobState(pngURI); ok && st == imageReady {
			ready = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !ready {
		t.Fatal("timed out waiting for prefetched image to become ready")
	}
	if len(page.pendingImages) != 0 {
		t.Fatalf("pendingImages before Draw = %v, want empty", page.pendingImages)
	}

	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	if len(page.pendingImages) != 0 {
		t.Errorf("pendingImages after Draw of prefetched image = %v, want empty", page.pendingImages)
	}
}

func TestAsyncSVGImageDecode(t *testing.T) {
	svgRaw := `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20" viewBox="0 0 40 20"><rect width="40" height="20" fill="#ff0000"/></svg>`
	svgURI := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svgRaw))
	html := `<html><body style="margin:0"><img src="` + svgURI + `" style="width:30pt;height:15pt">` +
		`<div style="height:1000pt"></div></body></html>`
	p, err := ParseFile(writeHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })

	r := NewRenderer()
	r.SetAsyncImages(true)
	doc := layoutOrSkip(t, r, p)
	page := doc.Pages[0]
	if page.Height < 3*bandHeight {
		t.Fatalf("page height %v too short for the test", page.Height)
	}

	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	if !page.pendingImages[svgURI][0] {
		t.Fatalf("pendingImages = %v, want band 0 registered for svg key", page.pendingImages)
	}

	deadline := time.Now().Add(5 * time.Second)
	invalidated := 0
	for time.Now().Before(deadline) {
		if n := doc.RefreshDecodedImages(); n > 0 {
			invalidated = n
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if invalidated != 1 {
		t.Fatalf("RefreshDecodedImages = %d, want 1", invalidated)
	}
	if page.bands[0] != nil {
		t.Error("band 0 was not invalidated")
	}
	if page.bands[2] == nil {
		t.Error("band 2 was dropped")
	}
	if sv, ok := page.builder.imgCache().svgSource(svgURI); !ok || sv.w != 40 || sv.h != 20 {
		t.Fatalf("svgSource = (%+v, %v), want 40x20", sv, ok)
	}

	page.Draw(&ops, 0, page.Height)
	if page.bands[0] == nil {
		t.Error("band 0 was not re-recorded on redraw")
	}
	if len(page.pendingImages) != 0 {
		t.Errorf("pendingImages after svg redraw = %v, want empty", page.pendingImages)
	}
}
