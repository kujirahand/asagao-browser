//go:build asagao_js

package giobackend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

func TestScriptGeometryEdgeCases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geometry.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
<body style="margin:0">
<noscript><link rel="stylesheet" href="/missing.css"><div style="height:200px">no js</div></noscript>
<div id="box" style="height:3000px"></div>
<input id="in" style="width:200px">
<script>
const box = document.getElementById("box");
const input = document.getElementById("in");
document.title = [box.getBoundingClientRect().y, box.offsetHeight,
  document.documentElement.offsetHeight >= 3000,
  document.documentElement.clientHeight < 3000,
  input.clientWidth > 0].join(",");
</script>`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	got, _, err := p.Session.Eval("document.title", "geometry test")
	if err != nil || got != "0,3000,true,true,true" {
		t.Fatalf("measurements = %q, %v", got, err)
	}
}

func TestScriptMeasuresCurrentLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geometry.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
<div id="outer" style="width:400px">
  <div id="box" style="width:50%;height:20px;padding:5px;border:2px solid;position:relative;left:10px"></div>
</div>
<script>
const box = document.getElementById("box");
const before = box.getBoundingClientRect();
const client = box.clientWidth;
box.style.width = "100px";
const after = box.getBoundingClientRect();
box.style.display = "none";
document.title = [before.width, before.height, client, after.width, box.clientWidth, box.getBoundingClientRect().width].join(",");
</script>`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	got, _, err := p.Session.Eval("document.title", "geometry test")
	if err != nil || got != "214,34,210,114,0,0" {
		t.Fatalf("measurements = %q, %v", got, err)
	}
}

func TestScriptMeasuresHiddenAbsoluteContent(t *testing.T) {
	// Issue #803: a pulldown menu measures the content of its
	// position:absolute + visibility:hidden wrapper through
	// offsetHeight to learn how tall to open. The wrapper must be
	// laid out (but not painted) while hidden, like in-flow hidden
	// boxes; display:none content must still measure zero.
	path := filepath.Join(t.TempDir(), "geometry-hidden.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
<body style="margin:0">
<div id="abs" style="position:absolute;top:50px;left:0;width:200px;height:0;overflow:hidden;visibility:hidden">
  <div id="abs-in"><div style="height:40px">x</div><div style="height:40px">y</div><div style="height:40px">z</div></div>
</div>
<div id="flow" style="visibility:hidden"><div id="flow-in"><div style="height:40px">x</div></div></div>
<div id="none" style="display:none"><div id="none-in" style="height:40px"></div></div>
<script>
const absIn = document.getElementById("abs-in");
const before = absIn.offsetHeight;
document.getElementById("abs").style.visibility = "visible";
const after = absIn.offsetHeight;
document.title = [before, after,
  document.getElementById("flow-in").offsetHeight,
  document.getElementById("none-in").offsetHeight].join(",");
</script>`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	got, _, err := p.Session.Eval("document.title", "geometry test")
	if err != nil || got != "120,120,40,0" {
		t.Fatalf("measurements = %q, %v", got, err)
	}
}

func TestGeometryCacheReusedAcrossUnchangedJobs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geometry-cache.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
<body><div id="box" style="width:120px;height:40px">hello</div></body>`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()

	rec := loadprofile.New()
	loadprofile.SetActive(rec)
	defer loadprofile.SetActive(nil)

	if _, _, err := p.Session.Eval(`document.getElementById("box").getBoundingClientRect().width`, "job1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Session.Eval(`document.getElementById("box").getBoundingClientRect().height`, "job2"); err != nil {
		t.Fatal(err)
	}
	if got := rec.Count("geometry.cacheMiss"); got != 1 {
		t.Errorf("geometry.cacheMiss = %d, want 1", got)
	}
	if got := rec.Count("geometry.cacheHit"); got < 1 {
		t.Errorf("geometry.cacheHit = %d, want >= 1", got)
	}
}

func TestScriptGetClientRects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rects.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
<body style="margin:0">
<div id="box" style="width:120px;height:40px"></div>
<div id="zero" style="width:0;height:0"></div>
<div id="hidden" style="display:none;width:50px;height:50px"></div>
<span id="inl">hello</span><span id="empty"></span>
<script>
const box = document.getElementById("box");
const rects = box.getClientRects();
const br = box.getBoundingClientRect();
const detached = document.createElement("div");
document.title = [
  rects.length,
  rects[0].width === br.width && rects[0].height === br.height && rects[0].top === br.top && rects[0].left === br.left,
  rects.item(0) === rects[0],
  rects.item(1) === null,
  document.getElementById("zero").getClientRects().length,
  document.getElementById("hidden").getClientRects().length,
  document.getElementById("hidden").getClientRects().item(0) === null,
  detached.getClientRects().length,
  document.getElementById("inl").getClientRects().length,
  document.getElementById("empty").getClientRects().length
].join(",");
</script>`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	got, _, err := p.Session.Eval("document.title", "client rects test")
	if err != nil || got != "1,true,true,true,1,0,true,0,1,0" {
		t.Fatalf("rects = %q, %v", got, err)
	}
}

// Equal boxes measure exactly equal wherever they sit on the page, for
// any line height (WPT css-grid/subgrid
// sibling-nested-subgrids-overflow-hidden-contribution).
func TestScriptGeometryEqualBoxes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "geometry-equal.html")
	if err := os.WriteFile(path, []byte(`<!doctype html>
<div id="root"></div>
<script>
const root = document.getElementById("root");
let html = "";
for (let i = 0; i < 20; i++) {
  html += '<h2>Top</h2><div class="b" style="padding:16.1px;width:200.3px">one<br>two<br>three</div>';
}
root.innerHTML = html;
let uneven = [];
for (const lh of [1.1, 1.11, 1.14, 1.23, 1.37, 1.49]) {
  root.style.lineHeight = String(lh);
  const sizes = new Set();
  for (const b of document.querySelectorAll(".b")) {
    const r = b.getBoundingClientRect();
    sizes.add(r.width + "x" + r.height);
  }
  if (sizes.size !== 1) uneven.push(lh + ": " + [...sizes].join(" "));
}
document.title = uneven.join("; ") || "equal";
</script>`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Session.Close()
	got, _, err := p.Session.Eval("document.title", "geometry test")
	if err != nil || got != "equal" {
		t.Fatalf("measurements = %q, %v", got, err)
	}
}
