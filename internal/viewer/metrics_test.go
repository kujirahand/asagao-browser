//go:build browser

package viewer

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestApplyLazyNodesMetricsNoRelayout(t *testing.T) {
	dir := t.TempDir()

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, image.NewRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "asagao-lazy.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	var sb strings.Builder
	sb.WriteString(`<html><body style="margin:0">`)
	for i := 1; i <= 6; i++ {
		fmt.Fprintf(&sb, `<img id="pic%d" src="asagao-lazy.png" width="100" height="50">`, i)
	}
	sb.WriteString(`</body></html>`)

	htmlPath := filepath.Join(dir, "index.html")
	if err := os.WriteFile(htmlPath, []byte(sb.String()), 0o644); err != nil {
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

	nodes := make(map[string]*dom.Node, 6)
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n == nil {
			return
		}
		if n.Tag == "img" {
			if id := n.Attr["id"]; id != "" {
				nodes[id] = n
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(parsed.Doc.Body)
	for i := 1; i <= 6; i++ {
		id := fmt.Sprintf("pic%d", i)
		if nodes[id] == nil {
			t.Fatalf("img#%s not found", id)
		}
	}

	resetViewerMetrics()
	t.Cleanup(resetViewerMetrics)

	st := &browserState{page: loadedPage{parsed: parsed, doc: doc}}
	st.applyLazyNodes([]lazyNodeFile{
		{node: nodes["pic1"], name: "real1.png"},
		{node: nodes["pic2"], name: "real2.png"},
	})
	st.applyLazyNodes([]lazyNodeFile{
		{node: nodes["pic3"], name: "real3.png"},
		{node: nodes["pic4"], name: "real4.png"},
	})
	st.applyLazyNodes([]lazyNodeFile{
		{node: nodes["pic5"], name: "real5.png"},
		{node: nodes["pic6"], name: "real6.png"},
	})

	if st.page.doc != doc {
		t.Fatal("st.page.doc changed; applyLazyNodes triggered a relayout instead of taking the fast path")
	}
	for i := 1; i <= 6; i++ {
		id := fmt.Sprintf("pic%d", i)
		want := fmt.Sprintf("real%d.png", i)
		if got := nodes[id].Attr["src"]; got != want {
			t.Errorf("img#%s src = %q, want %q", id, got, want)
		}
	}

	got := snapshotViewerMetrics()
	if got.LazyFastPath != 3 {
		t.Errorf("LazyFastPath = %d, want 3", got.LazyFastPath)
	}
	if got.LazyRelayout != 0 {
		t.Errorf("LazyRelayout = %d, want 0", got.LazyRelayout)
	}
	if got.Relayouts != 0 {
		t.Errorf("Relayouts = %d, want 0", got.Relayouts)
	}
}
