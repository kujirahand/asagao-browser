package layout

import (
	"strings"
	"testing"
)

// Issue #637: the OOUI icon CSS in the form MediaWiki actually serves
// it — @supports-wrapped mask longhands and a mask-image whose data:
// SVG URL is a quoted CSS string with backslash-escaped inner quotes
// and a bare ";utf8" parameter. The Issue #352 fixtures used a plain
// base64 data URI, so this form silently painted nothing: the escaped
// quotes survived url() parsing (the SVG then failed XML parsing) and
// the bare parameter made the data URI decoder reject the URL.

const oouiExpandCSS = `
.vector-icon{display:inline-block;width:20px;height:20px}
@supports (-webkit-mask-image:none) or (mask-image:none){
.vector-icon{-webkit-mask-position:center;mask-position:center;-webkit-mask-repeat:no-repeat;mask-repeat:no-repeat;-webkit-mask-size:20px;mask-size:20px}
.mw-ui-icon-wikimedia-expand{-webkit-mask-image:url("data:image/svg+xml;utf8,<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\" viewBox=\"0 0 20 20\" fill=\"%23000\"><path d=\"m16.7 8-6 6H9.3l-6-6 1.4-1.4 5.3 5.3 5.3-5.3z\"/></svg>");mask-image:url("data:image/svg+xml;utf8,<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\" viewBox=\"0 0 20 20\" fill=\"%23000\"><path d=\"m16.7 8-6 6H9.3l-6-6 1.4-1.4 5.3 5.3 5.3-5.3z\"/></svg>");background-color:var(--color-base,#202122)}
}`

// tintedPixels counts the opaque pixels of a tinted mask PNG and
// reports whether they all carry the expected tint color.
func tintedPixels(t *testing.T, src string, r, g, b uint32) int {
	t.Helper()
	img := decodeItemPNG(t, src)
	bd := img.Bounds()
	n := 0
	for y := bd.Min.Y; y < bd.Max.Y; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			pr, pg, pb, pa := img.At(x, y).RGBA()
			if pa > 0xf000 {
				n++
				if pr>>8 != r || pg>>8 != g || pb>>8 != b {
					t.Errorf("tinted pixel at (%d,%d) = (%d,%d,%d), want (%d,%d,%d)", x, y, pr>>8, pg>>8, pb>>8, r, g, b)
				}
			}
		}
	}
	return n
}

func TestMaskOOUIRealFormPaintsChevron(t *testing.T) {
	// A block-level carrier: an empty inline-block element generates
	// no box at all in the current inline layout (a pre-existing
	// limitation unrelated to masks — even a plain background-color
	// paints nothing), so the pipeline check uses a block box. The
	// TOC toggle itself goes through the button path, tested below.
	html := `<style>` + oouiExpandCSS + `</style><body style="margin:0">` +
		`<div class="vector-icon mw-ui-icon-wikimedia-expand" style="display:block"></div></body>`
	pages := run(t, html)
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the tinted mask)", len(bgs))
	}
	bg := bgs[0]
	if !strings.HasPrefix(bg.Src, "data:image/png;base64,") {
		t.Fatalf("mask src = %.40s, want a tinted PNG data URI", bg.Src)
	}
	// The chevron is tinted with the rule's background color #202122,
	// and the mask's transparent area stays transparent.
	if n := tintedPixels(t, bg.Src, 0x20, 0x21, 0x22); n == 0 {
		t.Errorf("tinted mask has no opaque pixels; the chevron did not paint")
	}
	for _, f := range fills(pages) {
		if f.Fill != nil && f.W > 10 && ctrlNear(f.Fill.R, 0x20/255.0) && ctrlNear(f.Fill.G, 0x21/255.0) {
			t.Errorf("masked icon still paints a solid fill: %+v", f)
		}
	}
}

// The Wikipedia TOC toggle: an icon-only button whose span carries
// the OOUI mask icon, with the Codex quiet-button rules — the
// transparent background gated behind :enabled (Issue #637 item 1)
// and the mask icon in its real served form (item 2).
func TestTOCToggleRealForm(t *testing.T) {
	css := oouiExpandCSS + `
.vector-toc-toggle{min-width:32px;min-height:32px;padding:0}
.cdx-button:enabled.cdx-button--weight-quiet{background-color:transparent}
`
	html := `<style>` + css + `</style><body style="margin:0">` +
		`<button class="cdx-button cdx-button--weight-quiet vector-toc-toggle" aria-expanded="false">` +
		`<span class="vector-icon mw-ui-icon-wikimedia-expand"></span></button></body>`
	pages := run(t, html)
	c := controlByKind(t, pages, "button")
	if !ctrlNear(c.W, 24) || !ctrlNear(c.H, 24) {
		t.Errorf("toggle button = %v x %v pt, want 24 x 24 (32px)", c.W, c.H)
	}
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the adopted mask icon)", len(bgs))
	}
	if !strings.HasPrefix(bgs[0].Src, "data:image/png;base64,") {
		t.Fatalf("icon src = %.40s, want a tinted PNG data URI", bgs[0].Src)
	}
	if n := tintedPixels(t, bgs[0].Src, 0x20, 0x21, 0x22); n == 0 {
		t.Errorf("adopted icon has no opaque pixels; the chevron did not paint")
	}
	// The :enabled quiet rule leaves no gray UA fill on the button.
	for _, f := range fills(pages) {
		if f.Fill != nil && ctrlNear(f.Fill.R, 240.0/255) && ctrlNear(f.Fill.G, 240.0/255) && ctrlNear(f.Fill.B, 240.0/255) {
			t.Errorf("toggle button still paints the #f0f0f0 UA fill: %+v", f)
		}
	}
}
