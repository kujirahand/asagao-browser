package css

import "testing"

// Issue #370 stage 3: background-clip / background-origin parsing,
// the background shorthand's box keywords, and the CSS-wide keyword
// plumbing.

func TestBgClipOriginLonghands(t *testing.T) {
	doc, cs := compute(t, `<div style="background-clip: content-box; background-origin: border-box">x</div>`)
	st := cs.Style(find(doc.Body, "div"))
	if st.BackgroundClip != BgBoxContent || st.BackgroundOrigin != BgBoxBorder {
		t.Errorf("clip/origin = %v/%v, want content/border", st.BackgroundClip, st.BackgroundOrigin)
	}
	// Defaults: clip border-box, origin padding-box.
	doc2, cs2 := compute(t, `<p>x</p>`)
	st2 := cs2.Style(find(doc2.Body, "p"))
	if st2.BackgroundClip != BgBoxBorder || st2.BackgroundOrigin != BgBoxPadding {
		t.Errorf("defaults = %v/%v, want border/padding", st2.BackgroundClip, st2.BackgroundOrigin)
	}
	// background-clip: text is rejected and leaves the initial value.
	doc3, cs3 := compute(t, `<div style="background-clip: text">x</div>`)
	if got := cs3.Style(find(doc3.Body, "div")).BackgroundClip; got != BgBoxBorder {
		t.Errorf("clip text = %v, want border (rejected)", got)
	}
	if supported["background-clip"]("text") {
		t.Error("background-clip: text should not validate as supported")
	}
	if !supported["background-clip"]("padding-box") || !supported["background-origin"]("content-box") {
		t.Error("box keywords should validate")
	}
}

func TestBgShorthandBoxKeywords(t *testing.T) {
	style := func(decl string) *Style {
		doc, cs := compute(t, `<div style="`+decl+`">x</div>`)
		return cs.Style(find(doc.Body, "div"))
	}
	// One box keyword sets both origin and clip.
	s := style("background: padding-box #ff0000")
	if s.BackgroundOrigin != BgBoxPadding || s.BackgroundClip != BgBoxPadding {
		t.Errorf("one box: origin/clip = %v/%v, want padding/padding", s.BackgroundOrigin, s.BackgroundClip)
	}
	// Two box keywords set origin then clip.
	s = style("background: content-box border-box #ff0000")
	if s.BackgroundOrigin != BgBoxContent || s.BackgroundClip != BgBoxBorder {
		t.Errorf("two boxes: origin/clip = %v/%v, want content/border", s.BackgroundOrigin, s.BackgroundClip)
	}
	// Three box keywords invalidate the whole shorthand.
	s = style("background-color: #00ff00; background: border-box padding-box content-box #ff0000")
	if s.BackgroundColor == nil || s.BackgroundColor.G == 0 {
		t.Errorf("three boxes should drop the shorthand, color = %+v", s.BackgroundColor)
	}
	// A longhand after the shorthand wins.
	s = style("background: content-box #ff0000; background-clip: border-box")
	if s.BackgroundClip != BgBoxBorder || s.BackgroundOrigin != BgBoxContent {
		t.Errorf("longhand after shorthand: origin/clip = %v/%v, want content/border", s.BackgroundOrigin, s.BackgroundClip)
	}
}

func TestBgClipOriginKeywords(t *testing.T) {
	// inherit takes the parent's computed clip/origin.
	doc, cs := compute(t, `<div style="background-clip: content-box; background-origin: content-box"><p style="background-clip: inherit; background-origin: inherit">x</p></div>`)
	st := cs.Style(find(doc.Body, "p"))
	if st.BackgroundClip != BgBoxContent || st.BackgroundOrigin != BgBoxContent {
		t.Errorf("inherit = %v/%v, want content/content", st.BackgroundClip, st.BackgroundOrigin)
	}
	// all: initial resets both to their initials.
	doc2, cs2 := compute(t, `<div style="background-clip: content-box; all: initial">x</div>`)
	st2 := cs2.Style(find(doc2.Body, "div"))
	if st2.BackgroundClip != BgBoxBorder || st2.BackgroundOrigin != BgBoxPadding {
		t.Errorf("all: initial = %v/%v, want border/padding", st2.BackgroundClip, st2.BackgroundOrigin)
	}
}
