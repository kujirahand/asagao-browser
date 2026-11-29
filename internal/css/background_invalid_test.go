package css

import "testing"

func TestBackgroundInvalidShorthandIgnored(t *testing.T) {
	doc, cs := compute(t, `<style>
.a { background-image: url(bg.png); background: bogus }
.b { background-color: green; background: red bogus }
</style><div class="a"></div><div class="b"></div>`)
	a := cs.Style(findClass(doc.Body, "a"))
	if a.BackgroundImage != "bg.png" {
		t.Errorf("invalid shorthand cleared the image: %q", a.BackgroundImage)
	}
	b := cs.Style(findClass(doc.Body, "b"))
	if b.BackgroundColor == nil || b.BackgroundColor.R != 0 {
		t.Errorf("invalid shorthand changed the color: %+v", b.BackgroundColor)
	}
}

func TestEscapedQuoteKeepsLaterDeclarations(t *testing.T) {
	got := splitSemicolons(`font-family: "A\";B"; background-color: green; content: "\\"; color: red`)
	if len(got) != 4 {
		t.Fatalf("splitSemicolons = %q, want 4 parts", got)
	}
	doc, cs := compute(t, `<style>p { font-family: "A\";B"; background-color: green; }</style><p></p>`)
	if cs.Style(find(doc.Body, "p")).BackgroundColor == nil {
		t.Error("background-color after an escaped quote was lost")
	}
}
