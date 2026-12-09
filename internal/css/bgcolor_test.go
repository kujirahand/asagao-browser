package css

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #635: the bgcolor attribute is a presentational hint for
// background-color (Hacker News paints its header with
// <td bgcolor="#ff6600">).

func bgcolorOf(t *testing.T, cs *Computed, n *dom.Node) *Color {
	t.Helper()
	if n == nil {
		t.Fatal("node not found")
	}
	return cs.Style(n).BackgroundColor
}

func wantBgcolor(t *testing.T, cs *Computed, n *dom.Node, want string) {
	t.Helper()
	got := bgcolorOf(t, cs, n)
	wc, ok := ParseColor(want)
	if !ok {
		t.Fatalf("ParseColor(%q) failed", want)
	}
	if got == nil || *got != wc {
		t.Errorf("background = %v, want %v (%s)", got, wc, want)
	}
}

func TestBgcolorHintOnTd(t *testing.T) {
	doc, cs := compute(t, `<table><tr><td bgcolor="#ff6600">x</td></tr></table>`)
	wantBgcolor(t, cs, find(doc.Body, "td"), "#ff6600")
}

func TestBgcolorHintOnTableElements(t *testing.T) {
	doc, cs := compute(t, `<body bgcolor="#010203"><table bgcolor="#040506">`+
		`<thead bgcolor="#070809"><tr bgcolor="#0a0b0c"><th bgcolor="#0d0e0f">h</th></tr></thead>`+
		`<tbody bgcolor="#101112"><tr><td bgcolor="#131415">x</td></tr></tbody>`+
		`<tfoot bgcolor="#161718"><tr><td>f</td></tr></tfoot></table></body>`)
	wantBgcolor(t, cs, find(doc.Body, "body"), "#010203")
	wantBgcolor(t, cs, find(doc.Body, "table"), "#040506")
	wantBgcolor(t, cs, find(doc.Body, "thead"), "#070809")
	wantBgcolor(t, cs, find(doc.Body, "tr"), "#0a0b0c")
	wantBgcolor(t, cs, find(doc.Body, "th"), "#0d0e0f")
	wantBgcolor(t, cs, find(doc.Body, "tbody"), "#101112")
	wantBgcolor(t, cs, find(doc.Body, "td"), "#131415")
	wantBgcolor(t, cs, find(doc.Body, "tfoot"), "#161718")
}

func TestBgcolorHintColorForms(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"orange", "orange"},
		{"ff6600", "#ff6600"}, // bare 6-digit hex (legacy)
		{"f60", "#ff6600"},    // bare 3-digit hex (legacy)
		{"#FF6600", "#ff6600"},
	} {
		doc, cs := compute(t, `<table><tr><td bgcolor="`+tt.in+`">x</td></tr></table>`)
		wantBgcolor(t, cs, find(doc.Body, "td"), tt.want)
	}
}

func TestBgcolorHintCSSOverrides(t *testing.T) {
	// An author background-color wins over the hint.
	doc, cs := compute(t, `<style>td { background-color: #0000ff }</style>`+
		`<table><tr><td bgcolor="#ff6600">x</td></tr></table>`)
	wantBgcolor(t, cs, find(doc.Body, "td"), "#0000ff")
	// An inline background-color wins over the hint.
	doc, cs = compute(t, `<table><tr><td bgcolor="#ff6600" style="background-color: #00ff00">x</td></tr></table>`)
	wantBgcolor(t, cs, find(doc.Body, "td"), "#00ff00")
	// The background shorthand in a stylesheet wins over the hint too.
	doc, cs = compute(t, `<style>td { background: #0000ff }</style>`+
		`<table><tr><td bgcolor="#ff6600">x</td></tr></table>`)
	wantBgcolor(t, cs, find(doc.Body, "td"), "#0000ff")
}

func TestBgcolorHintInvalidColor(t *testing.T) {
	for _, bad := range []string{"not-a-color!!!", "", "zzzzzz", "#12"} {
		doc, cs := compute(t, `<table><tr><td bgcolor="`+bad+`">x</td></tr></table>`)
		if got := bgcolorOf(t, cs, find(doc.Body, "td")); got != nil {
			t.Errorf("bgcolor=%q: background = %v, want nil", bad, *got)
		}
	}
}

func TestBgcolorHintIgnoredOnOtherElements(t *testing.T) {
	doc, cs := compute(t, `<div bgcolor="#ff6600">x</div><p bgcolor="#ff6600">y</p>`)
	for _, tag := range []string{"div", "p"} {
		if got := bgcolorOf(t, cs, find(doc.Body, tag)); got != nil {
			t.Errorf("<%s bgcolor>: background = %v, want nil", tag, *got)
		}
	}
	// col / colgroup are excluded on purpose: their background would
	// need the table column painting path (see bgcolorHintTag).
	doc, cs = compute(t, `<table><colgroup bgcolor="#ff6600"><col bgcolor="#ff6600"></colgroup><tr><td>x</td></tr></table>`)
	for _, tag := range []string{"colgroup", "col"} {
		if got := bgcolorOf(t, cs, find(doc.Body, tag)); got != nil {
			t.Errorf("<%s bgcolor>: background = %v, want nil", tag, *got)
		}
	}
}

func TestBgcolorHintCurrentColorAndWhitespace(t *testing.T) {
	// currentcolor is not a usable bgcolor value and is ignored.
	doc, cs := compute(t, `<table><tr><td bgcolor="currentcolor">x</td></tr></table>`)
	if got := bgcolorOf(t, cs, find(doc.Body, "td")); got != nil {
		t.Errorf("bgcolor=currentcolor: background = %v, want nil", *got)
	}
	// Surrounding whitespace is trimmed before parsing.
	doc, cs = compute(t, `<table><tr><td bgcolor="  #ff6600  ">x</td></tr></table>`)
	wantBgcolor(t, cs, find(doc.Body, "td"), "#ff6600")
}
