package css

import "testing"

// Issue #637: the OOUI icon CSS as MediaWiki actually serves it. The
// mask-image sits inside @supports, and the data: SVG URL is a quoted
// CSS string whose inner double quotes are backslash-escaped, with a
// bare ";utf8" parameter. The simplified fixtures of Issue #352 used
// plain file URLs, so two drops went unnoticed: parseCSSURL kept the
// backslash escapes (the SVG then fails XML parsing downstream), and
// the data URI itself was rejected by the decoder (see internal/datauri).

const mwExpandSVG = `data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 20 20" fill="%23000"><path d="m16.7 8-6 6H9.3l-6-6 1.4-1.4 5.3 5.3 5.3-5.3z"/></svg>`

const mwExpandSheet = `@supports (-webkit-mask-image:none) or (mask-image:none){
span { -webkit-mask-image:url("data:image/svg+xml;utf8,<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\" viewBox=\"0 0 20 20\" fill=\"%23000\"><path d=\"m16.7 8-6 6H9.3l-6-6 1.4-1.4 5.3 5.3 5.3-5.3z\"/></svg>");
mask-image:url("data:image/svg+xml;utf8,<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\" viewBox=\"0 0 20 20\" fill=\"%23000\"><path d=\"m16.7 8-6 6H9.3l-6-6 1.4-1.4 5.3 5.3 5.3-5.3z\"/></svg>");
background-color:var(--color-base,#202122) }
}`

func TestMaskImageMediaWikiForm(t *testing.T) {
	doc, cs := compute(t, `<style>`+mwExpandSheet+`</style><span></span>`)
	st := cs.Style(find(doc.Body, "span"))
	if st.MaskImage != mwExpandSVG {
		t.Errorf("MaskImage = %q, want the unescaped data URI %q", st.MaskImage, mwExpandSVG)
	}
	if st.BackgroundColor == nil {
		t.Errorf("BackgroundColor = nil, want the @supports rule's color")
	}
}

func TestBackgroundImageEscapedDataURI(t *testing.T) {
	doc, cs := compute(t, `<style>
div { background-image:url("data:image/svg+xml;utf8,<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"20\" height=\"20\" viewBox=\"0 0 20 20\" fill=\"%23000\"><path d=\"m16.7 8-6 6H9.3l-6-6 1.4-1.4 5.3 5.3 5.3-5.3z\"/></svg>") }
</style><div></div>`)
	st := cs.Style(find(doc.Body, "div"))
	if st.BackgroundImage != mwExpandSVG {
		t.Errorf("BackgroundImage = %q, want the unescaped data URI %q", st.BackgroundImage, mwExpandSVG)
	}
}

// A quoted url() is a CSS string: an escaped quote inside it decodes.
func TestQuotedURLEscapeDecodes(t *testing.T) {
	doc, cs := compute(t, `<style>
div { mask-image:url("a\"b.png") }
p { mask-image:url('c\'d.png') }
</style><div></div><p></p>`)
	if got := cs.Style(find(doc.Body, "div")).MaskImage; got != `a"b.png` {
		t.Errorf("double-quoted escape = %q, want %q", got, `a"b.png`)
	}
	if got := cs.Style(find(doc.Body, "p")).MaskImage; got != `c'd.png` {
		t.Errorf("single-quoted escape = %q, want %q", got, `c'd.png`)
	}
}
