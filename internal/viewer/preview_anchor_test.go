//go:build browser

package viewer

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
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

// The counterpart of an element is the one at the same place.
func TestCounterpart(t *testing.T) {
	parse := func(s string) *dom.Document {
		d, err := dom.Parse(bytes.NewReader([]byte(s)))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	a := parse("<body>t<p>one</p> <p>two</p>")
	b := parse("<body><p>1</p><p>2</p>")
	c := parse("<body><p>1</p>")
	var two *dom.Node
	for _, n := range a.Body.Children {
		if !n.IsText() {
			two = n
		}
	}
	if got := counterpart(two, dom.RootOf(b.Body)); got == nil || nodeText(got) != "2" {
		t.Errorf("counterpart = %v", got)
	}
	if got := counterpart(two, dom.RootOf(c.Body)); got != nil {
		t.Errorf("counterpart in a shorter page = %q, want none", nodeText(got))
	}
}
