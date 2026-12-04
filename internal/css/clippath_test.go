package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func oneStyle(t *testing.T, html, tag string) *Style {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	c := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil, ComputeOptions{Media: DefaultMedia()})
	n := findTag(doc.Body, tag)
	if n == nil {
		t.Fatalf("no <%s>", tag)
	}
	return c.Style(n)
}

// Issue: GitHub hides screen-reader text with clip-path, which used to
// leave the text visible.
func TestClipPathEmptyHides(t *testing.T) {
	for _, v := range []string{"inset(50%)", "rect(0 0 0 0)", "rect(0,0,0,0)", "circle(0)"} {
		st := oneStyle(t, `<html><body><span style="clip-path:`+v+`">x</span></body></html>`, "span")
		if !st.EmptyClipPath {
			t.Errorf("clip-path: %s should be an empty clip", v)
		}
	}
	st := oneStyle(t, `<html><body><span style="clip-path:inset(10px)">x</span></body></html>`, "span")
	if st.EmptyClipPath {
		t.Error("inset(10px) must not hide the element")
	}
}
