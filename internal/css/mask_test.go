package css

import "testing"

// Issue #352: the Codex icon pattern (mask-image + background-color).
func TestMaskLonghands(t *testing.T) {
	doc, cs := compute(t, `<style>
div { mask-image: url("icon.svg"); mask-repeat: no-repeat; mask-position: center; mask-size: 20px }
p { -webkit-mask-image: url(a.png); -webkit-mask-repeat: repeat-x; -webkit-mask-position: right bottom; -webkit-mask-size: contain }
span { mask-image: none }
i { mask-image: url(a.png), url(b.png) }
b { mask-image: linear-gradient(red, blue) }
</style><div></div><p></p><span></span><i></i><b></b>`)
	d := cs.Style(find(doc.Body, "div"))
	if d.MaskImage != "icon.svg" || d.MaskRepeatX || d.MaskRepeatY {
		t.Errorf("div mask = %q repeat %v %v", d.MaskImage, d.MaskRepeatX, d.MaskRepeatY)
	}
	if d.MaskPosX.Value != 50 || d.MaskPosY.Value != 50 {
		t.Errorf("div mask position = %+v %+v, want center", d.MaskPosX, d.MaskPosY)
	}
	if d.MaskSize != BgSizeLengths || d.MaskSizeW.Value != 20 || !d.MaskSizeHAuto {
		t.Errorf("div mask size = %d %+v hAuto %v", d.MaskSize, d.MaskSizeW, d.MaskSizeHAuto)
	}
	p := cs.Style(find(doc.Body, "p"))
	if p.MaskImage != "a.png" || !p.MaskRepeatX || p.MaskRepeatY || p.MaskSize != BgSizeContain {
		t.Errorf("p -webkit-mask = %q repeat %v %v size %d", p.MaskImage, p.MaskRepeatX, p.MaskRepeatY, p.MaskSize)
	}
	if got := cs.Style(find(doc.Body, "span")).MaskImage; got != "" {
		t.Errorf("mask-image: none = %q, want empty", got)
	}
	if got := cs.Style(find(doc.Body, "i")).MaskImage; got != "" {
		t.Errorf("multi-layer mask-image = %q, want unsupported (empty)", got)
	}
	if got := cs.Style(find(doc.Body, "b")).MaskImage; got != "" {
		t.Errorf("gradient mask-image = %q, want unsupported (empty)", got)
	}
}

func TestMaskShorthand(t *testing.T) {
	doc, cs := compute(t, `<style>
div { mask: url(icon.svg) no-repeat center / 20px }
p { mask: none }
</style><div></div><p></p>`)
	d := cs.Style(find(doc.Body, "div"))
	if d.MaskImage != "icon.svg" || d.MaskRepeatX || d.MaskPosX.Value != 50 || d.MaskSizeW.Value != 20 {
		t.Errorf("div mask shorthand = %q repeat %v pos %+v size %+v", d.MaskImage, d.MaskRepeatX, d.MaskPosX, d.MaskSizeW)
	}
	if got := cs.Style(find(doc.Body, "p")).MaskImage; got != "" {
		t.Errorf("mask: none = %q, want empty", got)
	}
}

// An invalid mask shorthand is dropped whole (CSS error recovery):
// earlier longhands survive it.
func TestMaskInvalidShorthandKeepsLonghands(t *testing.T) {
	doc, cs := compute(t, `<style>
div { mask-image: url(valid.svg); mask-repeat: no-repeat; mask: url(other.svg) invalid-token }
p { mask-image: url(valid.svg); mask: url(a.svg) url(b.svg) }
span { mask-image: url(valid.svg); mask: / }
</style><div></div><p></p><span></span>`)
	d := cs.Style(find(doc.Body, "div"))
	if d.MaskImage != "valid.svg" || d.MaskRepeatX || d.MaskRepeatY {
		t.Errorf("div = %q repeat %v %v, want valid.svg no-repeat kept", d.MaskImage, d.MaskRepeatX, d.MaskRepeatY)
	}
	if got := cs.Style(find(doc.Body, "p")).MaskImage; got != "valid.svg" {
		t.Errorf("p mask = %q, want valid.svg kept", got)
	}
	if got := cs.Style(find(doc.Body, "span")).MaskImage; got != "valid.svg" {
		t.Errorf("span mask = %q, want valid.svg kept", got)
	}
}

func TestMaskCascadeOrder(t *testing.T) {
	doc, cs := compute(t, `<style>
div { -webkit-mask-image: url(old.png); mask-image: url(new.png) }
p { mask-image: url(new.png); -webkit-mask-image: url(old.png) }
</style><div></div><p></p>`)
	if got := cs.Style(find(doc.Body, "div")).MaskImage; got != "new.png" {
		t.Errorf("div mask = %q, want new.png (later declaration wins)", got)
	}
	if got := cs.Style(find(doc.Body, "p")).MaskImage; got != "old.png" {
		t.Errorf("p mask = %q, want old.png (later declaration wins)", got)
	}
}
