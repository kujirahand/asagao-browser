//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #881 phase 10 (classification K): a frame's scripts share
// objects with their parent through the cross-session bridge —
// what a frame script stores on top / parent must be visible to
// the parent, with values translated between the two runtimes —
// and dynamically inserted srcdoc frames run their scripts and
// fire load. The fully active checks then apply across the bridge:
// a callback or target whose home document left the tree stops
// running.

func TestBridgeSharesFrameAPI(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/api.html", `<html><body><div id="target">t</div><script>
top.frameAPI = {
  answer: 42,
  doc: document,
  createDiv: function() { return document.createElement("div"); }
};
</script></body></html>`)
	logs := &syncLog{}
	fullyActiveSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  var api = window.frameAPI;
  console.log("api", typeof api, api.answer);
  var el = api.createDiv();
  console.log("foreign", el instanceof HTMLDivElement, el instanceof Element);
  console.log("defaultView", api.doc.defaultView === f.contentWindow);
};
f.src = "/sub/api.html";
document.body.appendChild(f);
`)
	wantLogs(t, logs,
		"log: api object 42",
		"log: foreign false true",
		"log: defaultView true",
	)
}

func TestSrcdocFrameExecutesAndLoads(t *testing.T) {
	logs := &syncLog{}
	fullyActiveSession(t, logs, t.TempDir(), `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() { console.log("loaded", window.marker); };
f.srcdoc = "<script>parent.marker = 'ran';</scr" + "ipt>";
document.body.appendChild(f);
`)
	wantLogs(t, logs, "log: loaded ran")
}

// The callback check across the bridge: a listener the frame
// created stops running once the frame is removed, while a parent
// listener on the same target keeps running.
func TestBridgeCallbackSkippedAfterFrameRemoval(t *testing.T) {
	logs := &syncLog{}
	fullyActiveSession(t, logs, t.TempDir(), `<body></body>`, `
window.calls = [];
var f = document.createElement("iframe");
f.onload = function() {
  var t = new EventTarget();
  t.addEventListener("x", function() { window.calls.push("parent"); });
  t.addEventListener("x", window.frameCallback);
  t.dispatchEvent(new Event("x"));
  console.log("attached", window.calls.join(","));
  window.calls = [];
  f.remove();
  t.dispatchEvent(new Event("x"));
  console.log("removed", window.calls.join(","));
};
f.srcdoc = "<script>parent.frameCallback = function() { parent.calls.push('frame'); };</scr" + "ipt>";
document.body.appendChild(f);
`)
	wantLogs(t, logs,
		"log: attached parent,frame",
		"log: removed parent",
	)
}

// The target check across the bridge: an EventTarget created in a
// frame keeps dispatching to nobody once the frame is removed,
// even when the parent dispatches on it through the bridge.
func TestBridgeFrameTargetSkippedAfterRemoval(t *testing.T) {
	logs := &syncLog{}
	fullyActiveSession(t, logs, t.TempDir(), `<body></body>`, `
window.hits = 0;
var f = document.createElement("iframe");
f.onload = function() {
  window.saved.dispatchEvent(new Event("x"));
  console.log("attached", window.hits);
  f.remove();
  window.saved.dispatchEvent(new Event("x"));
  console.log("removed", window.hits);
};
f.srcdoc = "<script>parent.saved = new EventTarget(); parent.saved.addEventListener('x', function() { parent.hits++; });</scr" + "ipt>";
document.body.appendChild(f);
`)
	wantLogs(t, logs,
		"log: attached 1",
		"log: removed 1",
	)
}
