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
