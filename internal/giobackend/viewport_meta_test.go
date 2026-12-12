package giobackend

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #791: a meta viewport wider than the window widens the layout
// viewport (and its height by the same factor); everything else is kept.
func TestEffectiveViewport(t *testing.T) {
	cases := []struct {
		name  string
		head  string
		in    Viewport
		wantW float64
		wantH float64
	}{
		{"wider meta", `<meta name="viewport" content="width=1010">`, Viewport{Width: 884, Height: 700}, 1010, 700 * 1010 / 884.0},
		{"narrower meta", `<meta name="viewport" content="width=800">`, Viewport{Width: 1280, Height: 700}, 1280, 700},
		{"device-width", `<meta name="viewport" content="width=device-width">`, Viewport{Width: 884, Height: 700}, 884, 700},
		{"no meta", ``, Viewport{Width: 884, Height: 700}, 884, 700},
		{"zero viewport", `<meta name="viewport" content="width=1010">`, Viewport{}, 0, 0},
	}
	for _, c := range cases {
		doc, err := dom.Parse(strings.NewReader(`<html><head>` + c.head + `</head><body>x</body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		p := &Parsed{Doc: doc}
		got := p.EffectiveViewport(c.in)
		if math.Abs(got.Width-c.wantW) > 1e-9 || math.Abs(got.Height-c.wantH) > 1e-9 {
			t.Errorf("%s: EffectiveViewport = %+v, want %vx%v", c.name, got, c.wantW, c.wantH)
		}
	}
	var np *Parsed
	if got := np.EffectiveViewport(Viewport{Width: 5, Height: 6}); got != (Viewport{Width: 5, Height: 6}) {
		t.Errorf("nil Parsed changed viewport: %+v", got)
	}
}

func TestMetaViewportWidth(t *testing.T) {
	cases := []struct {
		name string
		head string
		want float64
	}{
		{"fixed width", `<meta name="viewport" content="width=1010">`, 1010},
		{"device-width", `<meta name="viewport" content="width=device-width, initial-scale=1">`, 0},
		{"no width", `<meta name="viewport" content="initial-scale=1">`, 0},
		{"no meta", ``, 0},
		{"upper-case name", `<meta name="VIEWPORT" content="width=800">`, 800},
		{"unit suffix", `<meta name="viewport" content="width=800px">`, 0},
		{"invalid then valid", `<meta name="viewport" content="width=device-width, width=800">`, 800},
		{"last width wins", `<meta name="viewport" content="width=800, width=900">`, 900},
		{"infinite width", `<meta name="viewport" content="width=Inf">`, 0},
		{"second meta wins", `<meta name="viewport" content="width=800"><meta name="viewport" content="width=1024">`, 1024},
	}
	for _, c := range cases {
		doc, err := dom.Parse(strings.NewReader(`<html><head>` + c.head + `</head><body>x</body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		if got := metaViewportWidth(doc); got != c.want {
			t.Errorf("%s: metaViewportWidth = %v, want %v", c.name, got, c.want)
		}
	}
}
