//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #881 (phase 4): window.event (the legacy current event),
// the ErrorEvent constructor, window.onerror as an error-event
// listener, and dispatchEvent on XMLHttpRequest.

func TestWindowEventBasics(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
console.log("own", Object.prototype.hasOwnProperty.call(window, "event"), window.event);
var d = document.getElementById("d");
var ev = new Event("click");
var during = "unset";
d.addEventListener("click", function(e) { during = window.event; });
d.dispatchEvent(ev);
console.log("during", during === ev, "after", window.event);
`}})
	want := "log: own true undefined" +
		"|log: during true after undefined"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowEventNestedRestore(t *testing.T) {
	ts := newTestSession(t, `<div id="a">x</div><div id="b">y</div>`)
	ts.run([]Script{{Name: "t", Source: `
var a = document.getElementById("a"), b = document.getElementById("b");
var seen = [];
b.addEventListener("dude", function() { seen.push("inner:" + window.event.type); });
a.addEventListener("cool", function() {
  seen.push("outer-before:" + window.event.type);
  b.dispatchEvent(new Event("dude"));
  seen.push("outer-after:" + window.event.type);
});
a.dispatchEvent(new Event("cool"));
console.log("seen", seen.join(","));
console.log("final", window.event);
`}})
	want := "log: seen outer-before:cool,inner:dude,outer-after:cool" +
		"|log: final undefined"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowEventStandaloneTarget(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var t0 = new EventTarget();
var ev = new Event("test");
var during = "unset";
t0.addEventListener("test", function() { during = window.event; });
t0.dispatchEvent(ev);
console.log("during", during === ev, "after", window.event);
`}})
	want := "log: during true after undefined"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowEventShadowTree(t *testing.T) {
	ts := newTestSession(t, `<div id="host">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "closed"});
var span = document.createElement("span");
root.appendChild(span);
var seen = [];
span.addEventListener("test", function() { seen.push("in:" + String(window.event)); });
host.addEventListener("test", function() { seen.push("out:" + (window.event && window.event.type)); });
span.dispatchEvent(new Event("test", {composed: true, bubbles: true}));
console.log("composed", seen.join(","));
// Without composed, the event must not cross the shadow boundary.
seen = [];
span.dispatchEvent(new Event("test", {bubbles: true}));
console.log("plain", seen.join(","));
console.log("after", window.event);
`}})
	want := "log: composed in:undefined,out:test" +
		"|log: plain in:undefined" +
		"|log: after undefined"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowEventReplaceable(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
window.event = "foo";
var d = document.getElementById("d");
var during = "unset";
d.addEventListener("click", function() { during = window.event; });
d.dispatchEvent(new Event("click"));
console.log("during", during, "after", window.event);
`}})
	want := "log: during foo after foo"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestWindowOnErrorAndRestore(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var calls = 0;
window.onerror = function() {
  calls++;
  if (calls === 1) { throw new Error("onerror throws"); }
};
var outerEv = null, before = "unset", after = "unset";
window.addEventListener("outer", function(e) {
  outerEv = e;
  before = window.event;
  window.dispatchEvent(new ErrorEvent("error", {error: new Error("boom")}));
  after = window.event;
});
window.dispatchEvent(new Event("outer"));
console.log("calls", calls, "before", before === outerEv, "after", after === outerEv);
console.log("final", window.event);
`}})
	want := "log: calls 1 before true after true" +
		"|log: final undefined"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestErrorEventConstructor(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var err = new Error("boom");
var e = new ErrorEvent("error", {message: "m", filename: "f.js", lineno: 3, colno: 7, error: err});
console.log("props", e.type, e.message, e.filename, e.lineno, e.colno, e.error === err, e instanceof ErrorEvent, e instanceof Event);
var d = new ErrorEvent("error");
console.log("defaults", JSON.stringify(d.message), JSON.stringify(d.filename), d.lineno, d.colno, d.error);
`}})
	want := "log: props error m f.js 3 7 true true true" +
		"|log: defaults \"\" \"\" 0 0 null"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestXHRDispatchEventSetsWindowEvent(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var xhr = new XMLHttpRequest();
var ev = new Event("load");
var during = "unset";
xhr.onload = function(e) { during = window.event; };
xhr.dispatchEvent(ev);
console.log("during", during === ev, "after", window.event);
`}})
	want := "log: during true after undefined"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
