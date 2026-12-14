//go:build asagao_js

package giobackend

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// A remote iframe's document is laid out from its live tree: the
// outer document lists the frame's own form controls (with the
// frame tree's nodes), and driving them through the top session
// runs the frame's scripts (Issue #819).
func TestLayoutLiveFrameControls(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/host.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><p>hosttext</p><iframe src="/child.html" width="300" height="200"></iframe></body></html>`)
	})
	mux.HandleFunc("/child.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body>
<textarea id="in" rows="2" cols="20"></textarea>
<button id="go">gobutton</button>
<p id="out">empty</p>
<script>
document.getElementById('go').addEventListener('click', function () {
  document.getElementById('out').textContent = 'got:' + document.getElementById('in').value;
});
</script>
</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ld := &netload.Loader{Client: srv.Client()}
	nd, err := ld.Load(context.Background(), netload.Request{URL: srv.URL + "/host.html"})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	defer nd.Cleanup()
	parsed, err := ParseFileAt(nd.Path, nd.Base)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	defer parsed.Session.Close()

	r := NewRenderer()
	var doc *Document
	parsed.Session.Sync(func() {
		doc, err = r.LayoutRecordingBoxes(parsed)
	})
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	var textarea, button *dom.Node
	kinds := map[string]bool{}
	for _, page := range doc.Pages {
		for _, c := range page.Controls {
			kinds[c.Kind] = true
			switch c.Kind {
			case "textarea":
				textarea = c.Node
			case "button":
				button = c.Node
			}
		}
	}
	if textarea == nil || button == nil {
		t.Fatalf("frame controls missing from outer document: kinds=%v", kinds)
	}
	if !parsed.Session.InFrame(textarea) {
		t.Error("textarea control node is not recognized as a frame node")
	}

	// Drive the widget the way the viewer does: edit, then click,
	// both through the top session, then re-layout and read the
	// frame's output text.
	parsed.Session.SetControlValue(textarea, "hello-live", true, false)
	if ran, _ := parsed.Session.DispatchClick(button); !ran {
		t.Error("click on frame button ran no listener")
	}
	parsed.Session.Sync(func() {
		doc, err = r.LayoutRecordingBoxes(parsed)
	})
	if err != nil {
		t.Fatalf("re-layout: %v", err)
	}
	// Read the frame's output node directly through its session.
	iframe := findTag(parsed.Doc.Body, "iframe")
	sub := parsed.Session.FrameSession(iframe)
	if sub == nil {
		t.Fatal("frame session gone")
	}
	out := findID(sub.Document().Body, "out")
	got := ""
	sub.Sync(func() { got = textOfNode(out) })
	if got != "got:hello-live" {
		t.Errorf("frame output = %q, want %q", got, "got:hello-live")
	}
	if !strings.Contains(got, "hello-live") {
		t.Error("edited value did not reach the frame script")
	}
}

func findTag(n *dom.Node, tag string) *dom.Node {
	if n == nil {
		return nil
	}
	if !n.IsText() && n.Tag == tag {
		return n
	}
	for _, c := range n.Children {
		if f := findTag(c, tag); f != nil {
			return f
		}
	}
	return nil
}

func findID(n *dom.Node, id string) *dom.Node {
	if n == nil {
		return nil
	}
	if !n.IsText() && n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if f := findID(c, id); f != nil {
			return f
		}
	}
	return nil
}

func textOfNode(n *dom.Node) string {
	var sb strings.Builder
	var walk func(*dom.Node)
	walk = func(x *dom.Node) {
		if x.IsText() {
			sb.WriteString(x.Text)
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	if n != nil {
		walk(n)
	}
	return sb.String()
}

// A frame inside a frame resolves live too: the innermost
// document's controls join the outer page (Issue #819).
func TestLayoutNestedLiveFrameControls(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/host.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><iframe src="/mid.html" width="300" height="200"></iframe></body></html>`)
	})
	mux.HandleFunc("/mid.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><p>midtext</p><iframe src="/leaf.html" width="200" height="120"></iframe></body></html>`)
	})
	mux.HandleFunc("/leaf.html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<html><body><textarea id="deep" rows="2" cols="10"></textarea></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ld := &netload.Loader{Client: srv.Client()}
	nd, err := ld.Load(context.Background(), netload.Request{URL: srv.URL + "/host.html"})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	defer nd.Cleanup()
	parsed, err := ParseFileAt(nd.Path, nd.Base)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	defer parsed.Session.Close()

	r := NewRenderer()
	var doc *Document
	parsed.Session.Sync(func() {
		doc, err = r.LayoutRecordingBoxes(parsed)
	})
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	found := false
	for _, page := range doc.Pages {
		for _, c := range page.Controls {
			if c.Kind == "textarea" {
				found = true
				if !parsed.Session.InFrame(c.Node) {
					t.Error("nested textarea node is not recognized as a frame node")
				}
			}
		}
	}
	if !found {
		t.Fatal("nested frame's textarea did not join the outer page's controls")
	}
}
