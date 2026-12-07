package giobackend

import (
	"strings"
	"testing"

	"gioui.org/op"
)

// TestDrawParallelBandsRace draws a long mixed-content page in one
// full-height Draw, which records its bands in parallel (Issue #482
// Q2). Run under -race it proves the shared builder caches and the
// per-recording clip stacks are safe; it also checks every band was
// recorded, and that a second Draw reuses the same recordings.
func TestDrawParallelBandsRace(t *testing.T) {
	// A 1x1 red PNG as a data URI.
	const png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	var body strings.Builder
	body.WriteString(`<html><head><style>
		.clip { overflow: hidden; height: 120px; }
		.grad { background: linear-gradient(to right, red, blue); height: 60px; }
	</style></head><body>`)
	// Distinct glyphs per block (Latin Extended, Greek and Cyrillic
	// ranges DejaVu covers) so the parallel bands contend on the
	// shared glyph cache with hundreds of distinct keys; identical
	// text per band would only ever write a handful of entries and a
	// missing lock could go unnoticed by the race detector.
	for i := 0; i < 40; i++ {
		body.WriteString(`<div class="clip"><p>`)
		for j := 0; j < 120; j++ {
			r := rune(0xC0 + (i*120+j)%0x380)
			body.WriteRune(r)
		}
		body.WriteString(`</p><img src="` + png + `" width="40" height="40"></div><div class="grad"></div>`)
	}
	body.WriteString(`</body></html>`)
	r := NewRenderer()
	p, err := ParseFile(writeHTML(t, body.String()))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	doc, err := r.Layout(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Pages) != 1 {
		t.Fatalf("pages = %d, want 1 continuous page", len(doc.Pages))
	}
	page := doc.Pages[0]
	nBands := int(page.Height/bandHeight) + 1
	if nBands < 8 {
		t.Fatalf("page has %d bands, want >= 8 for the parallel path", nBands)
	}
	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	for idx := 0; idx <= nBands; idx++ {
		if page.bands[idx] == nil && float64(idx)*bandHeight < page.Height {
			t.Fatalf("band %d was not recorded", idx)
		}
	}
	// A second full draw reuses the recordings: the band objects
	// must be the very same pointers.
	before := map[int]*pageBand{}
	for idx, band := range page.bands {
		before[idx] = band
	}
	var ops2 op.Ops
	page.Draw(&ops2, 0, page.Height)
	for idx, band := range before {
		if page.bands[idx] != band {
			t.Fatalf("band %d was re-recorded on the second Draw", idx)
		}
	}
}
