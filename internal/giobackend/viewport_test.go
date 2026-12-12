package giobackend

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #347: the browser lays a page out at its window width; the
// zero viewport keeps the A4 width the conversions use.
func TestLayoutViewportWidth(t *testing.T) {
	cases := []struct {
		vp   Viewport
		want float64
	}{
		{Viewport{}, a4Width},
		{Viewport{Width: 1200, Height: 800}, 900},
		{Viewport{Width: 100, Height: 800}, MinViewportWidth * 0.75},
	}
	r := NewRenderer()
	for _, tc := range cases {
		doc, err := dom.Parse(strings.NewReader(
			`<html><head><style>p{color:red}@media (min-width:1000px){p{color:blue}}</style></head><body><p>hello</p></body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		p := &Parsed{Doc: doc}
		p.SetViewport(tc.vp)
		d, err := r.Layout(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Pages[0].Width; math.Abs(got-tc.want) > 0.01 {
			t.Errorf("%+v: page width = %v, want %v", tc.vp, got, tc.want)
		}
	}
}

// Below MinViewportWidth the effective viewport is clamped once, so
// the layout width and the size scripts see (innerWidth) agree.
func TestViewportClampIsEffective(t *testing.T) {
	p := &Parsed{}
	p.SetViewport(Viewport{Width: 200, Height: 600})
	if got := p.Viewport(); got.Width != MinViewportWidth {
		t.Errorf("SetViewport(200) stored %+v, want width %v", got, MinViewportWidth)
	}
	SetDefaultViewport(Viewport{Width: 100, Height: 600})
	defer SetDefaultViewport(Viewport{})
	if got := defaultViewport(); got.Width != MinViewportWidth {
		t.Errorf("SetDefaultViewport(100) stored %+v, want width %v", got, MinViewportWidth)
	}
}

func TestParsedSetViewportChanged(t *testing.T) {
	p := &Parsed{}
	if !p.SetViewport(Viewport{Width: 800, Height: 600}) {
		t.Error("first set should report a change")
	}
	if p.SetViewport(Viewport{Width: 800, Height: 600}) {
		t.Error("same size should not report a change")
	}
	if got := p.Viewport(); got.Width != 800 {
		t.Errorf("Viewport = %+v", got)
	}
}

// Issue #791: SetViewport applies the document's meta viewport width.
func TestParsedSetViewportMetaWidth(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><head><meta name="viewport" content="width=1010"></head><body>x</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	p := &Parsed{Doc: doc}
	if !p.SetViewport(Viewport{Width: 884, Height: 700}) {
		t.Error("first set should report a change")
	}
	got := p.Viewport()
	if got.Width != 1010 || math.Abs(got.Height-700*1010/884.0) > 1e-9 {
		t.Errorf("Viewport = %+v", got)
	}
	if p.SetViewport(Viewport{Width: 884, Height: 700}) {
		t.Error("same window size should not report a change")
	}
}

// Issue #507: a body with height:100% and a background is exactly as
// tall as the viewport, but its contents are drawn far past that.
// The continuous page must still cover the contents; otherwise the
// viewer computes a maximum scroll of zero and the page looks frozen
// (Wikipedia's article pages hit this once their wide layout switches
// the content container to a grid, which is why the grid case is here
// alongside the plain block one).
func TestLayoutViewportHeightCoversOverflow(t *testing.T) {
	const vp = 800 // CSS px; the page height this makes is 600pt.
	cases := map[string]string{
		"block": `<div style="height:3000px">tall</div>`,
		"grid":  `<div style="display:grid"><div style="height:3000px">tall</div></div>`,
	}
	r := NewRenderer()
	for name, inner := range cases {
		doc, err := dom.Parse(strings.NewReader(
			`<html><head><style>html,body{height:100%}body{background:#fff}</style></head><body>` +
				inner + `</body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		p := &Parsed{Doc: doc}
		p.SetViewport(Viewport{Width: 1200, Height: vp})
		d, err := r.Layout(p)
		if err != nil {
			t.Fatal(err)
		}
		// 3000 CSS px of content is 2250pt; the buggy height was the
		// viewport's own 600pt.
		if got := d.Pages[0].Height; got < 2000 {
			t.Errorf("%s: page height = %v, want the 2250pt of content to be covered", name, got)
		}
	}
}
