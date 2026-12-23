//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #881 (phase 6): listener invocation semantics — the
// at-target capture/bubble grouping of the DOM dispatch algorithm,
// EventListener objects (handleEvent resolved at dispatch time),
// and reporting listener exceptions as error events on the window.

func TestAtTargetCaptureBeforeBubble(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var d = document.getElementById("d");
var order = [];
d.addEventListener("test", function(e) { order.push("bubble:" + e.eventPhase); }, false);
d.addEventListener("test", function(e) { order.push("capture:" + e.eventPhase); }, true);
d.dispatchEvent(new Event("test", { bubbles: true }));
d.dispatchEvent(new Event("test", { bubbles: false }));
console.log("order", order.join(","));
`}})
	want := "log: order capture:2,bubble:2,capture:2,bubble:2"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestAtTargetCaptureOrderStandalone(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var results = [];
var b = new EventTarget();
b.addEventListener("x", function() { results.push(1); }, true);
b.addEventListener("x", function() { results.push(2); }, false);
b.addEventListener("x", function() { results.push(3); }, true);
b.dispatchEvent(new Event("x"));
console.log("results", results.join(","));
`}})
	want := "log: results 1,3,2"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestStopPropagationAtTargetEachTargetKind(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var seen = [];
function wire(target, name, type) {
  target.addEventListener(type, function(e) { seen.push(name + "-capture"); e.stopPropagation(); }, true);
  target.addEventListener(type, function() { seen.push(name + "-bubble"); }, false);
  target.dispatchEvent(new Event(type, { bubbles: true, cancelable: true }));
}
wire(document.getElementById("d"), "element", "t1");
wire(new EventTarget(), "standalone", "t2");
wire(window, "window", "t3");
wire(document, "document", "t4");
console.log("seen", seen.join(","));
`}})
	want := "log: seen element-capture,standalone-capture,window-capture,document-capture"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestHandleEventObjectBasics(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var d = document.getElementById("d");
var seen = [];
var listener = {
  handleEvent: function(evt) { seen.push("obj:" + (this === listener) + ":" + evt.type); }
};
d.addEventListener("foo", listener);
d.dispatchEvent(new Event("foo"));
// A function listener keeps this = currentTarget, and a
// handleEvent property on the function itself is not consulted.
function fn(evt) { seen.push("fn:" + (this === d)); }
fn.handleEvent = function() { seen.push("fn-handleEvent"); };
d.addEventListener("foo", fn);
d.dispatchEvent(new Event("foo"));
console.log("seen", seen.join(","));
`}})
	want := "log: seen obj:true:foo,obj:true:foo,fn:true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestHandleEventGetEveryDispatch(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var d = document.getElementById("d");
var calls = 0;
d.addEventListener("foo", {
  get handleEvent() { calls++; return function() {}; }
});
var before = calls;
d.dispatchEvent(new Event("foo"));
d.dispatchEvent(new Event("foo"));
console.log("calls", before, calls);
`}})
	want := "log: calls 0 2"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestHandleEventCurrentMethodAndLateDefinition(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var d = document.getElementById("d");
var calls = 0;
var handler = { handleEvent: function() { calls += 100; } };
d.addEventListener("foo", handler);
handler.handleEvent = function() { calls += 1; };
var late = {};
d.addEventListener("foo", late);
late.handleEvent = function() { calls += 10; };
d.dispatchEvent(new Event("foo"));
console.log("calls", calls);
`}})
	want := "log: calls 11"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestHandleEventNotCallableReportsTypeError(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var errors = [];
window.addEventListener("error", function(e) { errors.push(e.error); });
var target = new EventTarget();
var secondRan = false;
target.addEventListener("foo", { handleEvent: "not callable" });
target.addEventListener("foo", function() { secondRan = true; });
target.dispatchEvent(new Event("foo"));
console.log("count", errors.length, "isTypeError", errors.length === 1 && errors[0] instanceof TypeError, "secondRan", secondRan);
`}})
	// The error event is not canceled, so the report also reaches
	// the session log, standing in for the console.
	want := "error: TypeError: EventListener handleEvent is not callable" +
		"|log: count 1 isTypeError true secondRan true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestHandleEventGetterThrowsReportsValue(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var errors = [];
window.addEventListener("error", function(e) { errors.push(e.error); });
var thrown = { name: "test" };
var target = new EventTarget();
target.addEventListener("foo", {
  get handleEvent() { throw thrown; }
});
target.dispatchEvent(new Event("foo"));
console.log("count", errors.length, "same", errors.length === 1 && errors[0] === thrown);
`}})
	want := "error: [object Object]|log: count 1 same true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestListenerExceptionReportedToOnerror(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var errorEvents = 0;
var firstArgTypes = [];
window.onerror = function(e) { firstArgTypes.push(typeof e); ++errorEvents; };
var element = document.getElementById("d");
var secondCalled = false;
element.addEventListener("click", function() { throw new Error("Error from first listener"); });
element.addEventListener("click", function() { secondCalled = true; }, false);
element.dispatchEvent(new Event("click"));
console.log("errorEvents", errorEvents, "types", firstArgTypes.join(","), "secondCalled", secondCalled);
`}})
	want := "error: Error: Error from first listener" +
		"|log: errorEvents 1 types string secondCalled true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestOptionsGetterReadForNullCallback(t *testing.T) {
	ts := newTestSession(t, `<div>x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var supportsCapture = false;
var queryOptions = {
  get capture() { supportsCapture = true; return false; },
  get dummy() { throw new Error("dummy getter must not be read"); }
};
document.addEventListener("test_event", null, queryOptions);
var afterAdd = supportsCapture;
supportsCapture = false;
document.removeEventListener("test_event", null, queryOptions);
console.log("add", afterAdd, "remove", supportsCapture);
`}})
	want := "log: add true remove true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestHandlersChangedDuringDispatch(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><div id="inner">x</div></div>`)
	ts.run([]Script{{Name: "t", Source: `
var outer = document.getElementById("outer");
var inner = document.getElementById("inner");
var results = [];
outer.addEventListener("x", function() {
  inner.addEventListener("x", function() { results.push("inner-added"); }, true);
  results.push("outer");
}, true);
inner.dispatchEvent(new Event("x"));
console.log("results", results.join(","));
`}})
	want := "log: results outer,inner-added"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
