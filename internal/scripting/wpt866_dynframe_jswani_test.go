//go:build asagao_js

package scripting

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #866, dynamic frame navigation: an iframe a script creates
// (or re-points) must load the document its src resolves to and
// fire its load event, like a parser-inserted frame the loader
// fetched. WPT dom/nodes Element-matches.html,
// Element-webkitMatchesSelector.html and
// ParentNode-querySelector-All.html all drive their suites out of
// such a frame's contentDocument from the load handler.

// dynFrameSession starts a session over markup with dir as the base
// directory, runs src, then pumps the loop until cond reports true
// or the deadline passes. It returns logs for convenience.
func dynFrameSession(t *testing.T, logs *syncLog, dir, markup, src string, cond func() bool) *syncLog {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	session := NewSession(doc, nil, nil, logs.add)
	t.Cleanup(session.Close)
	session.SetBaseDir(dir)
	session.Run([]Script{{Name: "inline", Source: src}})
	deadline := time.Now().Add(10 * time.Second)
	for !cond() && time.Now().Before(deadline) {
		if _, _, err := session.Eval("0", "dynframe-pump"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return logs
}

func writeDynFrame(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDynamicFrameInsertNavigates(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html",
		"<html><body><div id=\"root\">hello</div><span id=\"target\">t</span></body></html>")
	logs := &syncLog{}
	dynFrameSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  var d = f.contentDocument;
  console.log("load", d.getElementById("root").textContent,
    d.querySelector(":target") === d.getElementById("target"));
};
f.src = "/sub/frame.html#target";
console.log("before", f.contentDocument.getElementById("root") === null);
document.body.appendChild(f);
`, func() bool { return strings.Contains(logs.String(), "load hello true") })
	wantLogs(t, logs,
		"log: before true",
		"log: load hello true",
	)
}

func TestDynamicFrameSrcChangeNavigates(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/a.html", "<html><body><p id=\"x\">A</p></body></html>")
	writeDynFrame(t, dir, "sub/b.html", "<html><body><p id=\"x\">B</p></body></html>")
	logs := &syncLog{}
	dynFrameSession(t, logs, dir, `<body><iframe id="f"></iframe></body>`, `
var f = document.getElementById("f");
var loads = 0;
f.onload = function() {
  loads++;
  console.log("load" + loads, f.contentDocument.getElementById("x").textContent);
  if (loads === 1) {
    f.src = "/sub/b.html";
  }
};
f.src = "/sub/a.html";
`, func() bool { return strings.Contains(logs.String(), "load2 B") })
	wantLogs(t, logs,
		"log: load1 A",
		"log: load2 B",
	)
}

// A framed document with scripts of its own runs in a sub-session;
// its window.parent.postMessage must reach the parent window as a
// message event whose source is the frame's contentWindow
// (Issue #866: WPT dom/nodes query-target-in-load-event.html).
func TestFramePostMessageToParent866(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "part.html", `<html><body><div id="target"></div>
<script>
window.onload = function() {
  var t = document.querySelector(":target");
  window.parent.postMessage("target:" + (t === document.getElementById("target")), "*");
};
</script></body></html>`)
	logs := &syncLog{}
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><iframe id="f" src="part.html" data-asagao-src="http://example.test/part.html#target"></iframe></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL, _ := url.Parse("http://example.test/page")
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	session.SetBaseDir(dir)
	session.Run([]Script{{Name: "inline", Source: `
var f = document.getElementById("f");
window.addEventListener("message", function(e) {
  console.log("msg", e.data, "src-ok", e.source === f.contentWindow);
});
`}})
	session.Sync(func() {})
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(logs.String(), "msg") && time.Now().Before(deadline) {
		if _, _, err := session.Eval("0", "pump"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	wantLogs(t, logs, "log: msg target:true src-ok true")
}
