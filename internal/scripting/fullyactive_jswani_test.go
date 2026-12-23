//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #881 phase 10 (classification K): event listeners must be
// skipped when the event target's document is not fully active —
// the state a frame's document enters when its iframe element is
// removed or navigated away — while the callback's own document
// stays active. These tests drive the model through a real frame
// document reachable as contentDocument.

// fullyActiveSession starts a session over markup with dir as base
// directory, lets the initial run (including parser-inserted frames)
// finish, then evaluates src as a fresh job and pumps until a log
// line appears.
func fullyActiveSession(t *testing.T, logs *syncLog, dir, markup, src string) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	session := NewSession(doc, nil, nil, logs.add)
	t.Cleanup(session.Close)
	session.SetBaseDir(dir)
	session.Run(nil)
	if _, _, err := session.Eval(src, "fullyactive-test"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, err := session.Eval("0", "fullyactive-pump"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
		if logs.String() != "" {
			return
		}
	}
}

func TestFullyActiveFrameDocumentListeners(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html",
		`<html><body><div id="x">hi</div></body></html>`)
	logs := &syncLog{}
	fullyActiveSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  var doc = f.contentDocument;
  var el = doc.getElementById("x");
  var count = 0;
  el.addEventListener("ping", function() { count++; });
  el.dispatchEvent(new Event("ping"));
  console.log("attached", count);
  f.remove();
  el.dispatchEvent(new Event("ping"));
  console.log("removed", count);
  var docCount = 0;
  doc.addEventListener("ping", function() { docCount++; });
  doc.dispatchEvent(new Event("ping"));
  console.log("doc-removed", docCount);
};
f.src = "/sub/frame.html";
document.body.appendChild(f);
`)
	wantLogs(t, logs,
		"log: attached 1",
		"log: removed 1",
		"log: doc-removed 0",
	)
}

func TestFullyActiveFrameWindowListeners(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html",
		`<html><body><div id="x">hi</div></body></html>`)
	logs := &syncLog{}
	fullyActiveSession(t, logs, dir,
		`<body><iframe id="f" src="/sub/frame.html"></iframe></body>`, `
var f = document.getElementById("f");
var w = f.contentWindow;
var count = 0;
w.addEventListener("ping", function() { count++; });
w.dispatchEvent(new Event("ping"));
console.log("attached", count);
f.remove();
w.dispatchEvent(new Event("ping"));
console.log("removed", count);
`)
	wantLogs(t, logs,
		"log: attached 1",
		"log: removed 1",
	)
}

// A document with no browsing context of its own (created through
// DOMImplementation) belongs to the main session: its listeners keep
// running. This pins the docActive default for standin documents.
func TestFullyActiveDetachedDocumentListeners(t *testing.T) {
	logs := &syncLog{}
	fullyActiveSession(t, logs, t.TempDir(), `<body></body>`, `
var doc = document.implementation.createHTMLDocument("t");
var el = doc.createElement("div");
var count = 0;
el.addEventListener("ping", function() { count++; });
el.dispatchEvent(new Event("ping"));
console.log("detached", count);
`)
	wantLogs(t, logs, "log: detached 1")
}
