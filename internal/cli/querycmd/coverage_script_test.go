//go:build asagao_js

package querycmd

// Coverage for the query command against pages whose DOM is changed by
// JavaScript: the query must see the page as displayed, not as written.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// qjs runs Run with JavaScript enabled (no -nojs) and a short settle.
func qjs(t *testing.T, page, selector string, extra ...string) (report, int) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(p, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append([]string{selector, "-settle", "150ms", "-timeout", "5s"}, extra...)
	args = append(args, p)
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	var rep report
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("query %q: not JSON: %v\n%s\n%s", selector, err, out.String(), errb.String())
		}
	}
	return rep, code
}

func TestJSClassAdded(t *testing.T) {
	page := `<html><body><p id="t">x</p>
<script>document.getElementById('t').setAttribute('class', 'ready');</script></body></html>`
	rep, code := qjs(t, page, ".ready")
	if code != exitOK || rep.Count != 1 || rep.Matches[0].ID != "t" {
		t.Errorf("exit = %d, rep = %+v", code, rep)
	}
	// And with -nojs the class is not there.
	rep, code = qjs(t, page, ".ready", "-nojs")
	if code != exitNoMatch || rep.Count != 0 {
		t.Errorf("-nojs: exit = %d, count = %d", code, rep.Count)
	}
}

func TestJSElementCreatedAndRemoved(t *testing.T) {
	page := `<html><body><div id="host"></div><p id="victim">gone</p>
<script>
var p = document.createElement('p');
p.setAttribute('id', 'born');
p.textContent = 'created';
document.getElementById('host').appendChild(p);
var v = document.getElementById('victim');
v.parentNode.removeChild(v);
</script></body></html>`
	rep, code := qjs(t, page, "#born")
	if code != exitOK || rep.Count != 1 {
		t.Fatalf("created: exit = %d, count = %d", code, rep.Count)
	}
	m := rep.Matches[0]
	if m.Text != "created" || m.Line != 0 {
		t.Errorf("created element = %+v", m)
	}
	if m.Path != "/html/body/div[1]/p[1]" {
		t.Errorf("created path = %q", m.Path)
	}
	if m.Box == nil {
		t.Errorf("created element has no box")
	}
	rep, code = qjs(t, page, "#victim")
	if code != exitNoMatch || rep.Count != 0 {
		t.Errorf("removed: exit = %d, count = %d", code, rep.Count)
	}
}

func TestJSStyleChangeMovesBox(t *testing.T) {
	page := `<html><body><div id="t" style="width:100px;background:#f00">x</div>
<script>document.getElementById('t').style.width = '200px';</script></body></html>`
	rep, _ := qjs(t, page, "#t")
	if rep.Count != 1 || rep.Matches[0].Box == nil {
		t.Fatalf("rep = %+v", rep)
	}
	if w := rep.Matches[0].Box.Width; w < 145 || w > 155 { // 200px * 0.75 = 150
		t.Errorf("width after script = %v, want about 150", w)
	}
	rep, _ = qjs(t, page, "#t", "-nojs")
	if w := rep.Matches[0].Box.Width; w < 70 || w > 80 { // 100px * 0.75 = 75
		t.Errorf("width without script = %v, want about 75", w)
	}
}

func TestJSTimerElement(t *testing.T) {
	page := `<html><body><div id="host"></div>
<script>
setTimeout(function () {
  var s = document.createElement('span');
  s.setAttribute('id', 'late');
  s.textContent = 'late';
  document.getElementById('host').appendChild(s);
}, 50);
</script></body></html>`
	rep, code := qjs(t, page, "#late")
	if code != exitOK || rep.Count != 1 || rep.Matches[0].Text != "late" {
		t.Errorf("exit = %d, rep = %+v", code, rep)
	}
}

func TestJSExternalScript(t *testing.T) {
	dir := t.TempDir()
	page := `<html><body><p id="t">before</p><script src="app.js"></script></body></html>`
	if err := os.WriteFile(filepath.Join(dir, "page.html"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	js := `document.getElementById('t').textContent = 'after';`
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte(js), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := Run([]string{"#t", "-settle", "150ms", "-timeout", "5s", filepath.Join(dir, "page.html")}, &out, &errb)
	if code != exitOK {
		t.Fatalf("exit = %d (%s)", code, errb.String())
	}
	var rep report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Count != 1 || rep.Matches[0].Text != "after" {
		t.Errorf("rep = %+v", rep)
	}
}
