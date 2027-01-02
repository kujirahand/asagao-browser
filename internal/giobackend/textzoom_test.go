package giobackend

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

func TestTextZoomLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.html")
	src := `<style>@container (min-width:10px){span{color:red}}</style>
<p>normal</p><p style="line-height:30px">fixed</p><p style="line-height:2">factor</p>
<div style="container-type:inline-size"><span>query</span></div>
<iframe srcdoc="&lt;p&gt;frame&lt;/p&gt;" width="200" height="200"></iframe>`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	r := NewRenderer()
	fonts, err := r.Fonts()
	if err != nil {
		t.Skip(err)
	}
	type result struct {
		size  map[string]float64
		boxes map[*dom.Node]layout.BoxGeometry
	}
	measure := func(z css.TextZoom) result {
		vp := Viewport{Width: 800, Height: 600, Zoom: z}
		pages, _, err := layoutPageWithBoxes(p.Doc, p.BaseDir, fonts, true, vp, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		res := result{map[string]float64{}, map[*dom.Node]layout.BoxGeometry{}}
		for _, pg := range pages {
			for _, it := range pg.Items {
				if ti, ok := it.(layout.TextItem); ok {
					res.size[ti.Text] = ti.Size
				}
			}
		}
		if _, _, err := layoutPageWithBoxes(p.Doc, p.BaseDir, fonts, true, vp, res.boxes, nil); err != nil {
			t.Fatal(err)
		}
		return res
	}
	near := func(got, want float64) bool { return math.Abs(got-want) < 0.01 }
	base := measure(css.TextZoom{})
	big := measure(css.TextZoom{Text: 1.5, Line: 1})
	loose := measure(css.TextZoom{Text: 1, Line: 2})
	for _, s := range []string{"normal", "fixed", "factor", "query", "frame"} {
		if base.size[s] == 0 {
			t.Fatalf("no text item %q: %v", s, base.size)
		}
		if !near(big.size[s], base.size[s]*1.5) || !near(loose.size[s], base.size[s]) {
			t.Errorf("%s: size %v, text 150%% %v, line 200%% %v", s, base.size[s], big.size[s], loose.size[s])
		}
	}
	n := 0
	for node, b := range base.boxes {
		if node.Tag != "p" {
			continue
		}
		n++
		if h := big.boxes[node].Height; !near(h, b.Height*1.5) {
			t.Errorf("text 150%%: height %v, want %v", h, b.Height*1.5)
		}
		if h := loose.boxes[node].Height; !near(h, b.Height*2) {
			t.Errorf("line 200%%: height %v, want %v", h, b.Height*2)
		}
	}
	if n != 3 {
		t.Fatalf("measured %d paragraphs, want 3", n)
	}

	// Saving a page does not use the zoom.
	before, err := r.LayoutPages(p)
	if err != nil {
		t.Fatal(err)
	}
	if !p.SetViewport(Viewport{Width: 800, Height: 600, Zoom: css.TextZoom{Text: 2, Line: 2}}) {
		t.Error("SetViewport did not report the change")
	}
	after, err := r.LayoutPages(p)
	if err != nil {
		t.Fatal(err)
	}
	if before[0].Height != after[0].Height {
		t.Errorf("export height changed: %v -> %v", before[0].Height, after[0].Height)
	}
}
