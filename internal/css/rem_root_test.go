package css

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// remStyle computes src and returns the style of the first element with tag.
func remStyle(t *testing.T, src, tag string) *Style {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var n *dom.Node
	if tag == "body" {
		n = doc.Body
	} else {
		els := findAll(doc.Body, tag)
		if len(els) == 0 {
			t.Fatalf("no <%s>", tag)
		}
		n = els[0]
	}
	return ComputeStyles(doc, doc.StylesheetText).Style(n)
}

func nearPt(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestRemUsesRootFontSizePercent(t *testing.T) {
	st := remStyle(t, `<style>html{font-size:62.5%}body{font-size:1.4rem}</style><body>x</body>`, "body")
	if !nearPt(st.FontSize.Value, 10.5) {
		t.Errorf("body FontSize = %v, want 10.5", st.FontSize.Value)
	}
}

func TestRemBaseFromRootPx(t *testing.T) {
	st := remStyle(t, `<style>html{font-size:20px}p{font-size:0.5rem}</style><p>x</p>`, "p")
	if !nearPt(st.FontSize.Value, 7.5) {
		t.Errorf("p FontSize = %v, want 7.5", st.FontSize.Value)
	}
	if !nearPt(st.RemBase(), 15) {
		t.Errorf("RemBase = %v, want 15", st.RemBase())
	}
}

func TestRemBaseDefault(t *testing.T) {
	st := remStyle(t, `<p>x</p>`, "p")
	if !nearPt(st.RemBase(), 12) {
		t.Errorf("RemBase = %v, want 12", st.RemBase())
	}
}

func TestRemOnRootUsesInitialValue(t *testing.T) {
	st := remStyle(t, `<style>html{font-size:2rem}p{font-size:1rem}</style><p>x</p>`, "p")
	if !nearPt(st.RemBase(), 24) {
		t.Errorf("RemBase = %v, want 24", st.RemBase())
	}
	if !nearPt(st.FontSize.Value, 24) {
		t.Errorf("p FontSize = %v, want 24", st.FontSize.Value)
	}
}
