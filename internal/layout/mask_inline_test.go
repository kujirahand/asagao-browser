package layout

import (
	"strings"
	"testing"
)

// Issue #670: a mask-painted icon on a display: inline-block element
// painted nothing at all. The generic mask painting (maskApplies ->
// maskPrim) lived only in the block background path, and an
// inline-block with no block-level child stays an ordinary inline in
// the inline formatting pass, so it never generated a box to paint.
// The fixtures use the real served form of the OOUI icon CSS
// (oouiExpandCSS, see mask_realform_test.go).

func TestInlineBlockMaskIconPaints(t *testing.T) {
	// The investigation's fixture-i: an inline-block icon span in a
	// run of text (Codex icons also appear inside links and prose).
	html := `<style>.vector-icon{display:inline-block;width:20px;height:20px}</style>` +
		`<style>` + oouiExpandCSS + `</style>` +
		`<body style="margin:0"><div>前 <span class="vector-icon mw-ui-icon-wikimedia-expand"></span> 後</div></body>`
	pages := run(t, html)
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the tinted mask icon)", len(bgs))
	}
	bg := bgs[0]
	if !strings.HasPrefix(bg.Src, "data:image/png;base64,") {
		t.Fatalf("icon src = %.40s, want a tinted PNG data URI", bg.Src)
	}
	if bg.W <= 0 || bg.H <= 0 {
		t.Errorf("icon box = %v x %v, want a positive size", bg.W, bg.H)
	}
	if n := tintedPixels(t, bg.Src, 0x20, 0x21, 0x22); n == 0 {
		t.Errorf("tinted mask has no opaque pixels; the chevron did not paint")
	}
	// The icon sits in the text run, after the preceding text.
	texts := textItems(pages)
	if len(texts) == 0 {
		t.Fatalf("no text items; the surrounding text was lost")
	}
	if bg.X < texts[0].X {
		t.Errorf("icon x = %v, want it inside the text run (first text at %v)", bg.X, texts[0].X)
	}
}

// The real Wikipedia TOC structure (the investigation's fixture-h):
// a position:absolute toggle <button> whose only child is the
// inline-block icon span. The static .vector-icon rule carries a
// 1x1 transparent placeholder mask; the injected expand rule wins
// the cascade, so the painted mask must be the chevron, not the
// placeholder.
func TestAbsoluteTOCToggleMaskIconPaints(t *testing.T) {
	const placeholder = `url(data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=)`
	html := `<html class="client-js"><head><style>` +
		`.vector-icon{-webkit-mask-image:` + placeholder + `;mask-image:` + placeholder + `;min-width:10px;min-height:10px;width:20px;height:20px;display:inline-block;vertical-align:text-bottom;background-color:var(--color-base,#202122)}` +
		`.vector-toc .vector-toc-list-item{position:relative;list-style-type:none;padding-left:12px;margin:0}` +
		`.vector-toc .vector-toc-toggle{display:none;position:absolute;left:-11px;top:3px;min-width:22px;min-height:22px;padding:0;font-size:0.7rem}` +
		`.client-js .vector-toc .vector-toc-toggle{display:block}` +
		`ul{list-style:none}` +
		`</style><style>` + oouiExpandCSS + `</style></head>` +
		`<body style="margin:0"><div class="vector-toc"><ul>` +
		`<li class="vector-toc-list-item"><button class="vector-toc-toggle" aria-expanded="true"><span class="vector-icon mw-ui-icon-wikimedia-expand"></span></button>` +
		`<a href="#x" class="vector-toc-link">節のタイトル</a></li>` +
		`</ul></div></body></html>`
	pages := run(t, html)
	c := controlByKind(t, pages, "button")
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the toggle's chevron)", len(bgs))
	}
	bg := bgs[0]
	if !strings.HasPrefix(bg.Src, "data:image/png;base64,") {
		t.Fatalf("icon src = %.40s, want a tinted PNG data URI", bg.Src)
	}
	// The 1x1 placeholder mask is fully transparent: opaque tinted
	// pixels prove the chevron (expand) mask is the one that painted.
	if n := tintedPixels(t, bg.Src, 0x20, 0x21, 0x22); n == 0 {
		t.Errorf("tinted mask has no opaque pixels; the chevron did not paint (placeholder won?)")
	}
	// The icon must land on the toggle button itself.
	if bg.X+bg.W < c.X || bg.X > c.X+c.W || bg.Y+bg.H < c.Y || bg.Y > c.Y+c.H {
		t.Errorf("icon at (%v,%v,%v,%v) does not overlap the toggle button (%v,%v,%v,%v)",
			bg.X, bg.Y, bg.W, bg.H, c.X, c.Y, c.W, c.H)
	}
}

// The served form of the toggle button (page.html in the
// investigation data): the icon span is followed by a classless
// label span that Codex visually hides with position: absolute
// (.cdx-button--icon-only span + span). When the button's inline
// children are flowed, the absolutely positioned label flushes the
// pending run first — and the run holding the empty icon span must
// not be misjudged as whitespace-only and dropped.
func TestAbsoluteTOCToggleWithHiddenLabelPaints(t *testing.T) {
	const placeholder = `url(data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=)`
	html := `<html class="client-js"><head><style>` +
		`.vector-icon{-webkit-mask-image:` + placeholder + `;mask-image:` + placeholder + `;min-width:10px;min-height:10px;width:20px;height:20px;display:inline-block;vertical-align:text-bottom;background-color:var(--color-base,#202122)}` +
		`.vector-toc .vector-toc-list-item{position:relative;list-style-type:none;padding-left:12px;margin:0}` +
		`.vector-toc .vector-toc-toggle{display:none;position:absolute;left:-11px;top:3px;min-width:22px;min-height:22px;padding:0;font-size:0.7rem}` +
		`.client-js .vector-toc .vector-toc-toggle{display:block}` +
		`.cdx-button.cdx-button--icon-only span + span{display:block;position:absolute !important;clip:rect(1px,1px,1px,1px);width:1px;height:1px;margin:-1px;border:0;padding:0;overflow:hidden}` +
		`ul{list-style:none}` +
		`</style><style>` + oouiExpandCSS + `</style></head>` +
		`<body style="margin:0"><div class="vector-toc"><ul>` +
		"<li class=\"vector-toc-list-item\"><button class=\"cdx-button cdx-button--icon-only vector-toc-toggle\" aria-expanded=\"true\">\n" +
		"<span class=\"vector-icon mw-ui-icon-wikimedia-expand\"></span>\n" +
		"<span>セクションサブセクションを切り替えます</span>\n" +
		"</button>" +
		`<a href="#x" class="vector-toc-link">節のタイトル</a></li>` +
		`</ul></div></body></html>`
	pages := run(t, html)
	bgs := bgItems(pages)
	if len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the toggle's chevron)", len(bgs))
	}
	if n := tintedPixels(t, bgs[0].Src, 0x20, 0x21, 0x22); n == 0 {
		t.Errorf("tinted mask has no opaque pixels; the chevron did not paint (placeholder won?)")
	}
}

// A mask-painted inline-block that carries text must keep painting
// the text: taking the atomic box path must not drop inline children.
func TestInlineBlockMaskBoxKeepsText(t *testing.T) {
	html := `<style>.vector-icon{display:inline-block;width:20px;height:20px}</style>` +
		`<style>` + oouiExpandCSS + `</style>` +
		`<body style="margin:0"><div><span class="vector-icon mw-ui-icon-wikimedia-expand">注</span></div></body>`
	pages := run(t, html)
	if bgs := bgItems(pages); len(bgs) != 1 {
		t.Fatalf("%d background images, want 1 (the tinted mask icon)", len(bgs))
	}
	found := false
	for _, ti := range textItems(pages) {
		if strings.Contains(ti.Text, "注") {
			found = true
		}
	}
	if !found {
		t.Errorf("the inline-block's text child was not painted")
	}
}
