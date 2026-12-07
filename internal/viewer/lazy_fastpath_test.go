//go:build browser

package viewer

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestApplyLazyNodesFastPathNoRelayout(t *testing.T) {
	dir := t.TempDir()

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "asagao-lazy.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	htmlPath := filepath.Join(dir, "index.html")
	html := `<html><body style="margin:0"><img id="pic" src="asagao-lazy.png" width="100" height="50"></body></html>`
	if err := os.WriteFile(htmlPath, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}

	parsed, err := giobackend.ParseFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { parsed.Session.Close() })

	doc, err := giobackend.NewRenderer().LayoutRecordingBoxes(parsed)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LayoutRecordingBoxes unavailable (fonts?): %v", err)
		}
		t.Fatal(err)
	}

	var imgNode *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n == nil {
			return
		}
		if n.Tag == "img" && n.Attr["id"] == "pic" {
			imgNode = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(parsed.Doc.Body)
	if imgNode == nil {
		t.Fatal("img#pic not found")
	}

	st := &browserState{page: loadedPage{parsed: parsed, doc: doc}}
	st.applyLazyNodes([]lazyNodeFile{{node: imgNode, name: "real.png"}})

	if st.page.doc != doc {
		t.Fatal("st.page.doc changed; applyLazyNodes triggered a relayout instead of taking the fast path")
	}
	if got := imgNode.Attr["src"]; got != "real.png" {
		t.Fatalf("img src = %q, want %q", got, "real.png")
	}
}
