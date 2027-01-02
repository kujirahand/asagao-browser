//go:build browser

package viewer

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// boxY returns the top of the element with the given id.
func boxY(t *testing.T, st *browserState, id string) float64 {
	t.Helper()
	for _, b := range st.elemBoxes {
		if b.Node != nil && b.Node.Attr["id"] == id {
			return b.Y
		}
	}
	t.Fatalf("no box for #%s", id)
	return 0
}

// An image without a size that arrives above the text being read must
// not move that text, also when a script inserts an element above it
// (Issue #989).
func TestPreviewKeepsReadingPosition(t *testing.T) {
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 50, 400))); err != nil {
		t.Fatal(err)
	}
	const body = `<!doctype html><body><p>intro</p><div><img src=/i.png></div>
<p style="height:600px">filler</p><p id=read style="height:60px">reading this</p><p style="height:3000px">rest</p>`
	for name, script := range map[string]string{
		"static": "",
		"script": `<script>var d=document.createElement("div");d.style.height="90px";d.textContent="banner";document.body.insertBefore(d,document.body.firstChild)</script>`,
	} {
		for _, top := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				gate := make(chan struct{})
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/i.png" {
						<-gate
						w.Write(img.Bytes())
						return
					}
					w.Header().Set("Content-Type", "text/html")
					w.Write([]byte(body + script))
				}))
				defer srv.Close()
				st := newTabState(newToolbar())
				defer st.closeNow()
				st.navigate(srv.URL+"/", "", -1)
				pollUntil(t, st, "the preview", func() bool { return st.page.preview })
				before := boxY(t, st, "read")
				if !top {
					st.scroll.Position.Offset = int(before) + 10
				}
				old := st.scroll.Position.Offset
				close(gate)
				pollUntil(t, st, "the finished page", func() bool { return !st.loading })
				moved := boxY(t, st, "read") - before
				if moved < 100 {
					t.Fatalf("text moved by %v; the image should have pushed it down", moved)
				}
				scrolled := float64(st.scroll.Position.Offset - old)
				if top {
					if scrolled != 0 {
						t.Errorf("page at its top scrolled by %v", scrolled)
					}
				} else if math.Abs(scrolled-moved) > 1 {
					t.Errorf("scrolled by %v, text moved by %v", scrolled, moved)
				}
			})
		}
	}
}

// The match must not read the live tree, which the page's scripts may be
// editing: it still works after every node has been emptied.
func TestPreviewAnchorUsesCopiedTree(t *testing.T) {
	load := func(html string) anchoredPage {
		d, err := dom.Parse(strings.NewReader(html))
		if err != nil {
			t.Fatal(err)
		}
		p := anchoredPage{index: newAnchorIndex(d)}
		y := 0.0
		for _, n := range slices.Clone(d.Body.Children) {
			if !n.IsText() {
				p.boxes = append(p.boxes, giobackend.ElementBox{Node: n, Y: y, H: 10})
				y += 10
			}
		}
		for n := range p.index {
			n.Children, n.Attr, n.Parent, n.Tag = nil, nil, nil, ""
		}
		return p
	}
	from := load("<body><p>one</p><p>two</p><p>two</p><p>three</p>")
	for _, tc := range []struct {
		name, html string
		top, want  float64
	}{
		{"same place", "<body><p>one</p><p>two</p><p>two</p><p>three</p>", 35, 0},
		{"unique text", "<body><div>x</div><p>one</p><p>two</p><p>two</p><p>three</p>", 35, 10},
		// The first "two" is ambiguous; the next unique element decides.
		{"repeated text", "<body><div>x</div><div>y</div><p>one</p><p>two</p><p>two</p><p>three</p>", 15, 20},
		{"no match", "<body><div>x</div>", 35, 0},
	} {
		if got := previewAnchorDelta(from, load(tc.html), 0, tc.top); got != tc.want {
			t.Errorf("%s: delta = %v, want %v", tc.name, got, tc.want)
		}
	}
}
