//go:build browser && asagao_js

package viewer

import (
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// Issue #727: a press on the submit button, then a relayout (as a
// JS mousedown handler or a timer on a script-heavy page causes),
// then the release. The click must still submit: the press and the
// release belong to the same button even though the click targets
// were rebuilt in between.
func TestSubmitClickAcrossRelayout(t *testing.T) {
	src := `<!DOCTYPE html><html><head><meta charset="utf-8"><title>probe2</title></head>
<body>
<form action="/w/index.php" id="searchform">
<input type="search" name="search" value="sakana">
<button class="cdx-button cdx-search-input__end-button">Search</button>
</form>
</body></html>`
	mux := http.NewServeMux()
	mux.HandleFunc("/wiki/Probe2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, src)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	lp := loadLocation(srv.URL+"/wiki/Probe2", "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	if lp.cleanup != nil {
		defer lp.cleanup()
	}
	st := &browserState{page: lp}
	st.checks = form.NewState(lp.doc.DOM)
	st.relayout()
	if len(st.submits) != 1 {
		t.Fatalf("submits = %d, want 1", len(st.submits))
	}
	sc := st.submits[0]

	var router input.Router
	var ops op.Ops
	var lastReq netload.Request
	var lastOK bool
	frame := func() {
		gtx := layout.Context{
			Ops: &ops, Source: router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(2000, 1200)),
		}
		if r, ok := st.pollSubmits(gtx); ok {
			lastReq, lastOK = r, true
		}
		cur := st.submits[0]
		st.layoutSubmits(gtx, cur.page)
		router.Frame(&ops)
	}
	frame() // register the pointer areas
	pos := f32.Pt(float32(sc.ctrl.X+sc.ctrl.W/2), float32(sc.ctrl.Y+sc.ctrl.H/2))
	router.Queue(pointer.Event{Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary, PointerID: 1, Source: pointer.Mouse})
	frame()       // press
	st.relayout() // a JS job dirtied the page between press and release
	router.Queue(pointer.Event{Kind: pointer.Release, Position: pos, PointerID: 1, Source: pointer.Mouse})
	frame() // release -> click
	frame() // drain
	t.Logf("across-relayout pollSubmits ok=%v req=%+v", lastOK, lastReq)
	if !lastOK {
		t.Fatalf("click straddling a relayout did not submit")
	}
	if want := srv.URL + "/w/index.php?search=sakana"; lastReq.URL != want {
		t.Fatalf("submitted URL = %q, want %q", lastReq.URL, want)
	}
}

// Issue #727: a Wikipedia-shaped search form whose server markup is
// replaced by JS (Vue-style: old form removed, fresh form built with
// createElement) with a typeless <button> submitter. After relayout
// the viewer must find the new button in st.submits, and both a
// direct trySubmit and a frame-simulated click must produce the
// search request.
func TestReplacedFormButtonSubmit(t *testing.T) {
	src := `<!DOCTYPE html><html><head><meta charset="utf-8"><title>probe</title></head>
<body>
<div class="vector-search-box"><div id="p-search" role="search" class="vector-search-box-vue">
<form action="/w/index.php" id="searchform" class="cdx-search-input">
<div class="cdx-search-input">
<input type="search" name="search" id="searchInput" value="">
<input type="hidden" name="title" value="Tok">
<button class="cdx-button cdx-search-input__end-button">Search</button>
</div>
</form>
</div></div>
<script>
(function () {
  var host = document.getElementById("p-search");
  var old = document.getElementById("searchform");
  var f = document.createElement("form");
  f.setAttribute("action", "/w/index.php");
  f.setAttribute("id", "searchform");
  f.setAttribute("class", "cdx-typeahead-search__form");
  var wrap = document.createElement("div");
  wrap.setAttribute("class", "cdx-search-input");
  var inp = document.createElement("input");
  inp.setAttribute("type", "search");
  inp.setAttribute("name", "search");
  inp.setAttribute("class", "cdx-text-input__input");
  inp.value = "sakana";
  var hid = document.createElement("input");
  hid.setAttribute("type", "hidden");
  hid.setAttribute("name", "title");
  hid.setAttribute("value", "Tok");
  var btn = document.createElement("button");
  btn.setAttribute("class", "cdx-button cdx-search-input__end-button");
  btn.textContent = "Search";
  wrap.appendChild(inp);
  wrap.appendChild(btn);
  f.appendChild(wrap);
  f.appendChild(hid);
  host.removeChild(old);
  host.appendChild(f);
  f.addEventListener("submit", function (e) { /* Vue: no preventDefault without selection */ });
})();
</script></body></html>`
	mux := http.NewServeMux()
	mux.HandleFunc("/wiki/Probe", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, src)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	lp := loadLocation(srv.URL+"/wiki/Probe", "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	if lp.cleanup != nil {
		defer lp.cleanup()
	}
	st := &browserState{page: lp}
	st.checks = form.NewState(lp.doc.DOM)
	st.relayout()
	t.Logf("submits = %d", len(st.submits))
	for _, s := range st.submits {
		t.Logf("submit candidate: tag=%q type=%q class=%q", s.ctrl.Node.Tag, s.ctrl.Node.Attr["type"], s.ctrl.Node.Attr["class"])
	}
	var btn *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "button" {
			btn = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(lp.doc.DOM.Body)
	if btn == nil {
		t.Fatal("button not found in DOM")
	}
	owner := form.Owner(lp.doc.DOM, btn)
	t.Logf("button owner form present: %v", owner != nil)
	req, ok := st.trySubmit(btn, image.Point{})
	t.Logf("trySubmit ok=%v req=%+v", ok, req)
	if !ok {
		t.Fatalf("trySubmit failed for JS-replaced form button")
	}

	// Frame simulation: register the submit areas with a real
	// input.Router and click the button center, as the frame loop
	// does, then poll.
	var sc *submitClick
	for _, s := range st.submits {
		if s.ctrl.Node == btn {
			sc = s
		}
	}
	if sc == nil {
		t.Fatal("button not in st.submits")
	}
	var router input.Router
	var ops op.Ops
	var lastReq netload.Request
	var lastOK bool
	frame := func() {
		gtx := layout.Context{
			Ops: &ops, Source: router.Source(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(2000, 1200)),
		}
		if r, ok := st.pollSubmits(gtx); ok {
			lastReq, lastOK = r, true
		}
		st.layoutSubmits(gtx, sc.page)
		router.Frame(&ops)
	}
	frame() // register the pointer areas
	pos := f32.Pt(float32(sc.ctrl.X+sc.ctrl.W/2), float32(sc.ctrl.Y+sc.ctrl.H/2))
	router.Queue(pointer.Event{Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary, PointerID: 1, Source: pointer.Mouse})
	frame() // press
	router.Queue(pointer.Event{Kind: pointer.Release, Position: pos, PointerID: 1, Source: pointer.Mouse})
	frame() // release -> click
	frame() // drain
	t.Logf("frame-sim pollSubmits ok=%v req=%+v", lastOK, lastReq)
	if !lastOK {
		t.Fatalf("frame-simulated click did not submit")
	}
	want := srv.URL + "/w/index.php?search=sakana&title=Tok"
	if req.URL != want {
		t.Fatalf("request URL = %q, want %q", req.URL, want)
	}
}
