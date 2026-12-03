//go:build browser

package viewer

import (
	"errors"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/nav"
)

// loadSubmitPage は html を読み込み、loc を現在ページの URL にした browserState を返す。
func loadSubmitPage(t *testing.T, html, loc string) *browserState {
	t.Helper()
	path := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(path, []byte("<html><body>"+html+"</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := giobackend.LoadHTML(path)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("LoadHTML unavailable (fonts?): %v", err)
		}
		t.Fatalf("LoadHTML: %v", err)
	}
	st := &browserState{hist: nav.NewHistory()}
	st.apply(loadedPage{doc: doc, loc: loc, goIndex: -1})
	return st
}

func findNode(n *dom.Node, pred func(*dom.Node) bool) *dom.Node {
	if pred(n) {
		return n
	}
	for _, c := range n.Children {
		if r := findNode(c, pred); r != nil {
			return r
		}
	}
	return nil
}

func TestSubmitLoginForm(t *testing.T) {
	st := loadSubmitPage(t, `<form method="post" action="/login">
<input type="hidden" name="token" value="t0k">
<input type="text" name="user" value="">
<input type="password" name="pw" value="">
<input type="submit" name="go" value="Log in"></form>`, "https://example.com/app/")
	for _, w := range st.widgets {
		switch w.ctrl.Node.Attr["name"] {
		case "user":
			w.ed.SetText("alice")
		case "pw":
			w.ed.SetText("s3 cret")
		}
	}
	if len(st.submits) != 1 {
		t.Fatalf("got %d submit targets, want 1", len(st.submits))
	}
	req, err := st.submitRequest(st.submits[0].ctrl.Node, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != "POST" || req.URL != "https://example.com/login" ||
		req.ContentType != "application/x-www-form-urlencoded" {
		t.Errorf("request = %+v", req)
	}
	vals, err := url.ParseQuery(string(req.Body))
	if err != nil {
		t.Fatal(err)
	}
	want := url.Values{"token": {"t0k"}, "user": {"alice"}, "pw": {"s3 cret"}, "go": {"Log in"}}
	if vals.Encode() != want.Encode() {
		t.Errorf("body = %q, want %v", req.Body, want)
	}
}

func TestSubmitGet(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/search"><input type="text" name="q" value="go lang">
<button>Search</button></form>`, "https://example.com/")
	if len(st.submits) != 1 {
		t.Fatalf("got %d submit targets, want 1 (button without type)", len(st.submits))
	}
	req, err := st.submitRequest(st.submits[0].ctrl.Node, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if req.URL != "https://example.com/search?q=go+lang" || req.Body != nil || req.Method != "" {
		t.Errorf("request = %+v", req)
	}
}

func TestSubmitImageClick(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/map"><input type="image" name="m" src="x.png" width="10" height="10"></form>`,
		"https://example.com/")
	if len(st.submits) != 1 {
		t.Fatalf("got %d submit targets, want 1", len(st.submits))
	}
	req, err := st.submitRequest(st.submits[0].ctrl.Node, image.Pt(7, 3))
	if err != nil {
		t.Fatal(err)
	}
	if req.URL != "https://example.com/map?m.x=7&m.y=3" {
		t.Errorf("URL = %q", req.URL)
	}
}

func TestSubmitNotTriggered(t *testing.T) {
	st := loadSubmitPage(t, `<form action="/x"><button type="button">b</button>
<button type="reset">r</button><input type="submit" disabled><button disabled>d</button></form>`,
		"https://example.com/")
	if len(st.submits) != 0 {
		t.Errorf("got %d submit targets, want 0", len(st.submits))
	}
	btn := findNode(st.page.doc.DOM.Body, func(n *dom.Node) bool { return n.Tag == "button" && n.Attr["type"] == "button" })
	if btn == nil {
		t.Fatal("no button")
	}
	if _, err := st.submitRequest(btn, image.Point{}); !errors.Is(err, errUnsupportedSubmit) {
		t.Errorf("err = %v, want errUnsupportedSubmit", err)
	}
}

func TestSubmitMultipart(t *testing.T) {
	st := loadSubmitPage(t, `<form method="post" enctype="multipart/form-data" action="/u"><input name="note" value="hi"><input type="submit"></form>`, "https://example.com/")
	if len(st.submits) != 1 {
		t.Fatalf("got %d submit targets", len(st.submits))
	}
	req, err := st.submitRequest(st.submits[0].ctrl.Node, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != "POST" || !strings.HasPrefix(req.ContentType, "multipart/form-data; boundary=") {
		t.Errorf("req = %+v, want a multipart POST", req)
	}
	if !strings.Contains(string(req.Body), "hi") {
		t.Errorf("body does not contain the field value: %q", req.Body)
	}
}

func TestSubmitUnsupported(t *testing.T) {
	cases := map[string]struct{ html, loc string }{
		"file page": {`<form action="next.html"><input type="submit"></form>`, "/tmp/page.html"},
	}
	for name, c := range cases {
		st := loadSubmitPage(t, c.html, c.loc)
		if len(st.submits) != 1 {
			t.Fatalf("%s: got %d submit targets", name, len(st.submits))
		}
		if _, err := st.submitRequest(st.submits[0].ctrl.Node, image.Point{}); !errors.Is(err, errUnsupportedSubmit) {
			t.Errorf("%s: err = %v, want errUnsupportedSubmit", name, err)
		}
	}
}
