//go:build browser && asagao_js

package viewer

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

func TestPlaintextEditorUpdatesDOMThroughInput(t *testing.T) {
	st, lp := loadTestPage(t, `<div id="note" contenteditable="plaintext-only" style="min-height:30px"></div>
<output id="result"></output>
<script>
document.body.addEventListener("input", event => {
  if (event instanceof InputEvent && event.isTrusted && !event.cancelable)
    document.getElementById("result").textContent = event.target.textContent;
});
</script>`)
	editor := widgetByKind(t, st, "contenteditable")
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Source: router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(800, 600)),
	}
	textM, selectM := editorMaterials(&ops)
	st.layoutControls(gtx, text.NewShaper(), editor.page, textM, selectM)
	router.Frame(&ops)
	gtx.Execute(key.FocusCmd{Tag: editor.ed})
	st.pollEdits(gtx)
	router.Frame(&ops)
	const note = "検証メモ <plain text>"
	router.Queue(key.EditEvent{Text: note})
	st.updatePage(gtx)
	got, _, err := lp.parsed.Session.Eval(`document.getElementById("result").textContent`, "test")
	if err != nil || got != note {
		t.Fatalf("input listener received %q, %v; want %q", got, err, note)
	}
	if rebuilt := widgetByKind(t, st, "contenteditable"); rebuilt.ed != editor.ed || rebuilt.ed.Text() != note {
		t.Fatalf("relayout lost the live editor or its content: %q", rebuilt.ed.Text())
	}
}

func TestFormlessButtonInlineClick(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "click.html")
	src := `<button id="b" onclick="hoge()">Click</button><p id="result">before</p><script>function hoge() { document.getElementById('result').textContent = 'after'; }</script>`
	if err := os.WriteFile(page, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(page, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	if lp.cleanup != nil {
		defer lp.cleanup()
	}
	st := &browserState{page: lp}
	st.relayout()
	if len(st.submits) != 1 {
		t.Fatalf("submit buttons: %d", len(st.submits))
	}
	if _, ok := st.trySubmit(st.submits[0].ctrl.Node, image.Point{}); ok {
		t.Fatal("formless button submitted")
	}
	var result *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == "result" {
			result = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(lp.doc.DOM.Body)
	if result == nil || len(result.Children) == 0 || result.Children[0].Text != "after" {
		t.Fatalf("handler did not update result: %+v", result)
	}
}

// The bookmarks page's rename form is built by a click handler
// (Issue #238). After the click and a relayout, the viewer must
// still find its submit button and build the submission.
func TestClickBuiltFormSubmit(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "dyn2.html")
	src := `<!DOCTYPE html><html><head><meta charset="utf-8"><title>dyn2</title></head>
<body><div id="row"><button id="ren">Rename</button></div>
<script>
document.getElementById("ren").addEventListener("click", function () {
  var row = document.getElementById("row");
  var f = document.createElement("form");
  f.setAttribute("method", "get");
  f.setAttribute("action", "asagao:bookmarks");
  var t = document.createElement("input");
  t.setAttribute("type", "text");
  t.setAttribute("name", "title");
  t.setAttribute("value", "NewName");
  var save = document.createElement("input");
  save.setAttribute("type", "submit");
  save.setAttribute("value", "Save");
  f.appendChild(t);
  f.appendChild(save);
  row.appendChild(f);
});
</script></body></html>`
	if err := os.WriteFile(page, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(page, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	if lp.cleanup != nil {
		defer lp.cleanup()
	}

	// Find the Rename button and click it through the session.
	var ren *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == "ren" {
			ren = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	// The page is live: read its DOM only inside Sync (Issue #1003).
	sync := lp.parsed.Session.Sync
	sync(func() { walk(lp.doc.DOM.Body) })
	if ren == nil {
		t.Fatal("rename button not found")
	}
	lp.parsed.Session.DispatchClick(ren)

	st := &browserState{}
	st.page = lp
	sync(func() { st.checks = form.NewState(lp.doc.DOM) })
	st.relayout()
	if len(st.submits) != 2 {
		t.Fatalf("submits = %d, want 2 (the Rename button is one too)", len(st.submits))
	}
	var btn *dom.Node
	sync(func() {
		for _, s := range st.submits {
			t.Logf("submit candidate: tag=%q type=%q rect=%v", s.ctrl.Node.Tag, s.ctrl.Node.Attr["type"], s.ctrl)
			if s.ctrl.Node.Tag == "input" {
				btn = s.ctrl.Node
			}
		}
	})
	if btn == nil {
		t.Fatal("no input submit candidate")
	}
	sync(func() {
		owner := form.Owner(lp.doc.DOM, btn)
		t.Logf("owner = %v, parent chain:", owner != nil)
		for p := btn; p != nil; p = p.Parent {
			t.Logf("  %q", p.Tag)
		}
	})
	// Pretend we are the bookmarks page so the internal guard passes.
	st.page.loc = bookmarksPageLoc
	var req netload.Request
	var err error
	sync(func() { req, err = st.submitRequest(btn, image.Point{}) })
	if err != nil {
		t.Fatalf("submitRequest: %v", err)
	}
	t.Logf("req = %+v", req)
	if req.URL == "" {
		t.Fatalf("empty request URL")
	}
}

func TestInputValueSyncAndRelayout(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "input.html")
	src := `
		<form action="https://example.test/result" onsubmit="this.querySelector('#nums').value = 'submitted'; this.querySelector('[name=flag]').checked = false; this.querySelector('select').value = 'missing'">
		<input name="nums" id="nums" type="text" value="4649" oninput="update()">
		<button id="preset" type="button" onclick="setPreset('1122')">1122</button>
		<input type="checkbox" name="flag" checked>
		<select name="choice"><option value="initial">Initial</option></select>
		<input type="submit" value="Go">
		</form>
		<p id="out"></p>
		<script>
			function update() {
				document.getElementById("out").textContent = "val:" + document.getElementById("nums").value;
			}
			function setPreset(v) {
				document.getElementById("nums").value = v;
				update();
			}
			update();
		</script>
	`
	if err := os.WriteFile(page, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(page, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	if lp.cleanup != nil {
		defer lp.cleanup()
	}
	st := &browserState{page: lp}
	st.rebuild()

	if len(st.widgets) != 1 {
		t.Fatalf("widgets = %d, want 1", len(st.widgets))
	}
	origEd := st.widgets[0].ed
	if got := origEd.Text(); got != "4649" {
		t.Fatalf("initial editor text = %q, want 4649", got)
	}

	// Simulate user typing into the editor: syncControlValue writes to DOM and
	// fires oninput, and relayout preserves the Editor instance.
	st.widgets[0].ed.SetText("5963")
	st.widgets[0].logged = "5963"
	st.syncControlValue(st.widgets[0], "5963")
	st.relayout()

	if st.widgets[0].ed != origEd {
		t.Fatal("relayout replaced widget.Editor instance")
	}
	if got := st.widgets[0].ed.Text(); got != "5963" {
		t.Fatalf("after user edit + relayout, editor text = %q, want 5963", got)
	}
	findOut := func() string {
		var out *dom.Node
		var walk func(*dom.Node)
		walk = func(n *dom.Node) {
			if n.Attr["id"] == "out" {
				out = n
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(st.page.doc.DOM.Body)
		if out == nil {
			return ""
		}
		return nodeText(out)
	}
	if got := findOut(); got != "val:5963" {
		t.Fatalf("after oninput, out = %q, want val:5963", got)
	}

	// Clicking the preset button mutates input.value from JS; relayout must
	// update the editor text to match the new DOM value.
	if len(st.buttons) != 1 {
		t.Fatalf("buttons = %d, want 1", len(st.buttons))
	}
	st.page.parsed.Session.DispatchClick(st.buttons[0].ctrl.Node)
	st.relayout()

	if got := st.widgets[0].ed.Text(); got != "1122" {
		t.Fatalf("after JS setPreset + relayout, editor text = %q, want 1122", got)
	}
	if got := findOut(); got != "val:1122" {
		t.Fatalf("after JS setPreset, out = %q, want val:1122", got)
	}

	if got := st.widgets[0].ctrl.Node.Attr["value"]; got != "4649" {
		t.Fatalf("markup value = %q, want 4649", got)
	}
	req, ok := st.trySubmit(st.submits[0].ctrl.Node, image.Point{})
	if !ok || req.URL != "https://example.test/result?nums=submitted" {
		t.Fatalf("submit = %v, %v; want only the value set by the submit handler", req.URL, ok)
	}
}
func TestTextareaClickReadsNativeEditAndDisplaysScriptResult(t *testing.T) {
	page := filepath.Join(t.TempDir(), "textarea.html")
	src := `<textarea id="code">initial</textarea>
<button type="button" onclick="run()">Run</button>
<button type="button" onclick="document.getElementById('code').value = 'script'">Set</button>
<textarea id="result" readonly style="display:none">default</textarea>
<script>
function run() {
	const code = document.getElementById('code');
	const result = document.getElementById('result');
	result.value = code.value + '!';
	result.style.display = 'block';
}
</script>`
	if err := os.WriteFile(page, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	lp := loadLocation(page, "", -1)
	if lp.err != nil {
		t.Fatal(lp.err)
	}
	defer lp.parsed.Session.Close()
	if lp.cleanup != nil {
		defer lp.cleanup()
	}
	st := &browserState{page: lp}
	st.relayout()
	code := widgetByKind(t, st, "textarea")
	var router input.Router
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Source: router.Source(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(800, 600)),
	}
	textM, selectM := editorMaterials(&ops)
	st.layoutControls(gtx, text.NewShaper(), code.page, textM, selectM)
	router.Frame(&ops)
	gtx.Execute(key.FocusCmd{Tag: code.ed})
	st.pollEdits(gtx)
	router.Frame(&ops)

	// A script writes a new value before the frame picks up the user's edit.
	// Relayout must wait until the queued edit has reached the DOM.
	st.page.parsed.Session.DispatchClick(st.buttons[1].ctrl.Node)
	if st.page.parsed.Session.DirtyJobs() == st.jobsLaidOut {
		t.Fatal("expected a pending script relayout")
	}
	router.Queue(key.EditEvent{Text: "edited "})
	st.updatePage(gtx)
	st.page.parsed.Session.DispatchClick(st.buttons[0].ctrl.Node)
	st.relayout()

	if len(st.widgets) != 2 {
		t.Fatalf("got %d textarea widgets after click, want 2", len(st.widgets))
	}
	if got := st.widgets[0].ed.Text(); got != "edited initial" {
		t.Errorf("source editor = %q, want edited initial", got)
	}
	result := st.widgets[1]
	if got := result.ed.Text(); got != "edited initial!" || !result.ed.ReadOnly {
		t.Errorf("result editor = %q, readonly = %v, want edited initial!/true", got, result.ed.ReadOnly)
	}
	if got := nodeText(result.ctrl.Node); got != "default" {
		t.Errorf("result child text = %q, want default", got)
	}
}
