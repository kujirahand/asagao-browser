//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #881 phase 11 (classification J and the remaining cases):
// per-realm globals for frame windows — named access to an iframe
// resolves to its contentWindow, a frame window carries its own
// event handler slots and current event, exceptions are reported to
// the realm of the listener that threw, and values crossing the
// bridge keep their identity (constructors, exceptions, prototypes).

// realmSession starts a session over markup, runs it, then
// evaluates src as a fresh job and pumps until a log line appears.
func realmSession(t *testing.T, logs *syncLog, dir, markup, src string) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(markup))
	if err != nil {
		t.Fatal(err)
	}
	session := NewSession(doc, nil, nil, logs.add)
	t.Cleanup(session.Close)
	if dir != "" {
		session.SetBaseDir(dir)
	}
	session.Run(nil)
	if _, _, err := session.Eval(src, "realm-test"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, err := session.Eval("0", "realm-pump"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
		if logs.String() != "" {
			return
		}
	}
}

func TestNamedAccessIframeByName(t *testing.T) {
	logs := &syncLog{}
	realmSession(t, logs, "", `<body><iframe name="myframe"></iframe></body>`, `
console.log("named", typeof window.myframe, window.myframe === window.frames[0]);
`)
	wantLogs(t, logs, "log: named object true")
}

// An iframe matched by id only (no name attribute) is a named
// object as an element, not as a browsing context: the named value
// is the element itself, whose contentWindow works (the HTML
// Standard's value steps for named access on the Window object).
func TestNamedAccessIframeByIdIsElement(t *testing.T) {
	logs := &syncLog{}
	realmSession(t, logs, "", `<body><iframe id="myframe"></iframe></body>`, `
var el = document.getElementById("myframe");
console.log("byid", window.myframe === el, typeof window.myframe.contentWindow);
`)
	wantLogs(t, logs, "log: byid true object")
}

func TestDynamicBlankFrameFiresLoad(t *testing.T) {
	logs := &syncLog{}
	realmSession(t, logs, "", `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() { console.log("blank", typeof f.contentWindow, typeof f.contentWindow.eval); };
document.body.appendChild(f);
`)
	wantLogs(t, logs, "log: blank object function")
}

// A frame window has its own onerror slot: assigning it must not
// touch the top window's handler, and an error event dispatched at
// the frame window calls it with the ErrorEvent argument form.
func TestFrameWindowOnerrorSlot(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html", `<html><body>hi</body></html>`)
	logs := &syncLog{}
	realmSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  var w = f.contentWindow;
  w.onerror = function(msg) { parent.__got = msg; };
  console.log("parent-handler", window.onerror === null);
  w.dispatchEvent(new ErrorEvent("error", { message: "boom" }));
  console.log("got", window.__got);
};
f.src = "/sub/frame.html";
document.body.appendChild(f);
`)
	wantLogs(t, logs,
		"log: parent-handler true",
		"log: got boom",
	)
}

// Constructors of another realm work across the bridge: new on the
// frame realm's Object / Error builds objects of that realm, and
// instanceof against that realm's Error holds through the bridge.
func TestBridgeConstructorForwarding(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html", `<html><body>hi</body></html>`)
	logs := &syncLog{}
	realmSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  var w = f.contentWindow;
  // Language built-ins are the frame realm's own, but error
  // constructors are shared with this realm: this session's binding
  // throws its own errors for frame-document operations, and error
  // values crossing the bridge are re-created in the receiving
  // realm, so w.Error === window.Error by design (see the
  // globalProxyValue Get trap).
  console.log("realm", w.Object !== window.Object, w.Error === window.Error);
  var o = new w.Object();
  o.mark = 7;
  console.log("obj", typeof o, o.mark, Object.getPrototypeOf(o) === w.Object.prototype);
  var e = new w.Error("x");
  console.log("err", e.message, e instanceof w.Error);
  console.log("rev", typeof w.Proxy.revocable);
};
f.src = "/sub/frame.html";
document.body.appendChild(f);
`)
	wantLogs(t, logs,
		"log: realm true true",
		"log: obj object 7 true",
		"log: err x true",
		"log: rev function",
	)
}

// An exception thrown by a frame-realm function keeps its value
// across the bridge: the parent catches the frame realm's own Error
// object, not a re-created error carrying only its text.
func TestBridgeExceptionIdentity(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html", `<html><body><script>
top.boom = function() { throw new Error("fromframe"); };
</script></body></html>`)
	logs := &syncLog{}
	realmSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  try {
    window.boom();
    console.log("caught", "nothing");
  } catch (e) {
    console.log("caught", e.message, e instanceof f.contentWindow.Error);
  }
};
f.src = "/sub/frame.html";
document.body.appendChild(f);
`)
	wantLogs(t, logs, "log: caught fromframe true")
}

// A cross-realm EventListener object without a callable handleEvent
// reports a TypeError of its own realm to its own window.
func TestCrossRealmHandleEventTypeError(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html", `<html><body>hi</body></html>`)
	logs := &syncLog{}
	realmSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  var w = f.contentWindow;
  var et = new EventTarget();
  var lo = new w.Object();
  var got = null;
  w.addEventListener("error", function(e) { got = e.error; });
  et.addEventListener("foo", lo);
  et.dispatchEvent(new Event("foo"));
  console.log("err", got !== null, got !== null && got.constructor === w.TypeError);
};
f.src = "/sub/frame.html";
document.body.appendChild(f);
`)
	wantLogs(t, logs, "log: err true true")
}

// Navigating a frame window through location.href fires
// beforeunload in the frame realm first: the handler's return value
// is coerced to a string while window.event is still the
// beforeunload event, and the frame element then fires load.
func TestFrameLocationBlankNavigation(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/frame.html", `<html><body><script>
window.onbeforeunload = function() {
  return { toString: function() { parent.currentEventInToString = window.event; } };
};
</script></body></html>`)
	logs := &syncLog{}
	realmSession(t, logs, dir, `<body></body>`, `
var f = document.createElement("iframe");
f.onload = function() {
  f.onload = function() {
    console.log("nav", window.currentEventInToString && window.currentEventInToString.type);
  };
  f.contentWindow.location.href = "about:blank";
};
f.src = "/sub/frame.html";
document.body.appendChild(f);
`)
	wantLogs(t, logs, "log: nav beforeunload")
}

// A dispatched MouseEvent's offsetX / offsetY are adjusted at
// dispatch time against the target's box, as the host reported it
// through SetGeometry.
func TestMouseEventOffsetAdjustedAtDispatch(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<body><div id="t">x</div></body>`))
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncLog{}
	session := NewSession(doc, nil, nil, logs.add)
	t.Cleanup(session.Close)
	target := doc.Body.Children[0]
	session.SetGeometry(func(n *dom.Node) Geometry {
		if n == target {
			return Geometry{X: 8, Y: 8, Width: 100, Height: 20, HasBox: true}
		}
		return Geometry{}
	})
	session.Run(nil)
	_, _, err = session.Eval(`
var d = document.getElementById("t");
var got = null;
d.addEventListener("click", function(e) { got = [e.offsetX, e.offsetY]; });
d.dispatchEvent(new MouseEvent("click", { clientX: 50, clientY: 28 }));
console.log("off", got[0], got[1]);
`, "mouseoffset-test")
	if err != nil {
		t.Fatal(err)
	}
	wantLogs(t, logs, "log: off 42 20")
}
