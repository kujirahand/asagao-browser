//go:build asagao_js

package scripting

import "testing"

// Issue #556: document.createEvent and the legacy init*Event methods.

func TestCreateEventPlain(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var e = document.createEvent("Event");
console.log("init", JSON.stringify(e.type), e.bubbles, e.cancelable, e.isTrusted, e instanceof Event);
e.initEvent("ping", true, false);
console.log("after", e.type, e.bubbles, e.cancelable);
var got = [];
document.getElementById("outer").addEventListener("ping", function(ev) { got.push("outer:" + ev.target.id); });
document.getElementById("inner").dispatchEvent(e);
console.log("bubbled", got.join(","));
`}})
	want := `log: init "" false false false true` +
		"|log: after ping true false" +
		"|log: bubbled outer:inner"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventNameForms(t *testing.T) {
	ts := newTestSession(t, `<p></p>`)
	ts.run([]Script{{Name: "t", Source: `
var a = document.createEvent("HTMLEvents");
var b = document.createEvent("mouseevents");
var c = document.createEvent("SVGEvents");
var d = document.createEvent("MouseEvent");
var e = document.createEvent("UIEvent");
var f = document.createEvent("KeyboardEvent");
console.log("forms", a instanceof Event, a instanceof MouseEvent, b instanceof MouseEvent, c instanceof Event,
	d instanceof MouseEvent, e instanceof UIEvent, e instanceof MouseEvent, f instanceof KeyboardEvent);
`}})
	want := "log: forms true false true true true true false true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventMouse(t *testing.T) {
	ts := newTestSession(t, `<button id="b">x</button>`)
	ts.run([]Script{{Name: "t", Source: `
var e = document.createEvent("MouseEvents");
console.log("zero", e.clientX, e.button, e.ctrlKey, e.detail, e.view, e.relatedTarget, e.getModifierState("Control"));
e.initMouseEvent("click", true, true, window, 2, 5, 6, 10, 20, true, false, false, false, 1, null);
console.log("mouse", e.type, e.clientX, e.clientY, e.pageX, e.offsetY, e.screenX, e.button, e.ctrlKey, e.detail, e.view === window,
  e.getModifierState("Control"), e.getModifierState("Shift"));
console.log("kinds", e instanceof MouseEvent, e instanceof UIEvent, e instanceof Event);
var b = document.getElementById("b");
b.addEventListener("click", function(ev) { ev.preventDefault(); });
console.log("ret", b.dispatchEvent(e), e.defaultPrevented);
`}})
	want := "log: zero 0 0 false 0 null null false" +
		"|log: mouse click 10 20 10 20 5 1 true 2 true true false" +
		"|log: kinds true true true" +
		"|log: ret false true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventUI(t *testing.T) {
	ts := newTestSession(t, `<p></p>`)
	ts.run([]Script{{Name: "t", Source: `
var e = document.createEvent("UIEvents");
e.initUIEvent("resize", false, false, window, 3);
console.log("ui", e.type, e.detail, e.view === window, e instanceof UIEvent, e instanceof MouseEvent);
`}})
	want := "log: ui resize 3 true true false"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventKeyboard(t *testing.T) {
	ts := newTestSession(t, `<p></p>`)
	ts.run([]Script{{Name: "t", Source: `
var e = document.createEvent("KeyboardEvents");
e.initKeyboardEvent("keydown", true, true, window, "Enter", 0, false, false, true, false);
console.log("key", e.type, e.key, e.keyCode, e.which, e.charCode, e.shiftKey, e.getModifierState("Shift"), e instanceof KeyboardEvent);
`}})
	want := "log: key keydown Enter 13 13 0 true true true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventCustom(t *testing.T) {
	ts := newTestSession(t, `<p></p>`)
	ts.run([]Script{{Name: "t", Source: `
var e = document.createEvent("CustomEvent");
console.log("zero", e.detail);
e.initCustomEvent("hello", true, false, {n: 7});
console.log("custom", e.type, e.bubbles, e.detail.n, e instanceof CustomEvent);
`}})
	want := "log: zero null|log: custom hello true 7 true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventErrors(t *testing.T) {
	ts := newTestSession(t, `<p></p>`)
	ts.run([]Script{{Name: "t", Source: `
function probe(f) {
  try { f(); console.log("no error"); }
  catch (e) { console.log(e.name, e instanceof TypeError); }
}
probe(function() { document.createEvent("MutationEvents"); });
probe(function() { document.createEvent("FooEvents"); });
probe(function() { document.createEvent(); });
`}})
	want := "log: NotSupportedError false" +
		"|log: NotSupportedError false" +
		"|log: TypeError true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventReinitResetsFlags(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
var reached = [];
var cancel = true;
outer.addEventListener("ping", function() { reached.push("outer"); });
inner.addEventListener("ping", function(e) { if (cancel) { e.preventDefault(); e.stopPropagation(); } });
var ev = document.createEvent("Event");
ev.initEvent("ping", true, true);
console.log("first", inner.dispatchEvent(ev), ev.defaultPrevented, reached.length);
ev.initEvent("ping", true, true);
console.log("reinit", ev.defaultPrevented, ev.cancelable);
cancel = false;
console.log("second", inner.dispatchEvent(ev), reached.join(","));
`}})
	want := "log: first false true 0|log: reinit false true|log: second true outer"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventInitDuringDispatchIsNoop(t *testing.T) {
	ts := newTestSession(t, `<button id="b">x</button>`)
	ts.run([]Script{{Name: "t", Source: `
var b = document.getElementById("b");
var ev = document.createEvent("MouseEvents");
ev.initMouseEvent("click", true, true, window, 0, 0, 0, 30, 40, false, false, false, false, 0, null);
b.addEventListener("click", function() {
  ev.initEvent("other", false, false);
  ev.initMouseEvent("other", false, false, null, 0, 0, 0, 1, 1, true, true, true, true, 2, null);
});
b.dispatchEvent(ev);
console.log("after", ev.type, ev.bubbles, ev.cancelable, ev.clientX, ev.clientY, ev.button, ev.ctrlKey);
`}})
	want := "log: after click true true 30 40 0 false"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventInitNoArgsAndMixedCase(t *testing.T) {
	ts := newTestSession(t, `<p></p>`)
	ts.run([]Script{{Name: "t", Source: `
var m = document.createEvent("cUsToMeVeNt");
var u = document.createEvent("UiEvEnT");
var k = document.createEvent("KEYBOARDEVENT");
console.log("kinds", m instanceof CustomEvent, u instanceof UIEvent, k instanceof KeyboardEvent);
var mm = document.createEvent("MouseEvents");
var kk = document.createEvent("KeyboardEvents");
var threw = [];
for (const init of [() => mm.initMouseEvent(), () => kk.initKeyboardEvent()]) {
  try { init(); threw.push("no"); } catch (err) { threw.push(err instanceof TypeError ? "TypeError" : "other"); }
}
console.log("noargs", threw.join(","));
mm.initMouseEvent("click");
kk.initKeyboardEvent("keydown");
console.log("defaults", mm.type, mm.clientX, kk.type, kk.key, kk.keyCode);
`}})
	want := "log: kinds true true true|log: noargs TypeError,TypeError|log: defaults click 0 keydown  0"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #881 phase 3: every interface name in the DOM spec's
// createEvent table must be accepted, the returned event starts
// uninitialized (type ""), and dispatching it before an init*Event
// call throws InvalidStateError (WPT EventTarget-dispatchEvent).
func TestCreateEventAliasesUninitialized(t *testing.T) {
	ts := newTestSession(t, `<p></p>`)
	ts.run([]Script{{Name: "t", Source: `
var aliases = ["BeforeUnloadEvent", "CompositionEvent", "CustomEvent",
  "DeviceMotionEvent", "DeviceOrientationEvent", "DragEvent", "Event",
  "Events", "FocusEvent", "HashChangeEvent", "HTMLEvents", "KeyboardEvent",
  "MessageEvent", "MouseEvent", "MouseEvents", "StorageEvent", "SVGEvents",
  "TextEvent", "UIEvent", "UIEvents"];
var out = [];
for (var i = 0; i < aliases.length; i++) {
  var name = aliases[i], e, res;
  try {
    e = document.createEvent(name);
    res = JSON.stringify(e.type);
    try { document.dispatchEvent(e); res += ":nodispatch"; }
    catch (err) { res += ":" + err.name; }
  } catch (err) { res = "create:" + err.name; }
  out.push(name + "=" + res);
}
console.log(out.join(" "));
`}})
	want := `log: BeforeUnloadEvent="":InvalidStateError CompositionEvent="":InvalidStateError CustomEvent="":InvalidStateError DeviceMotionEvent="":InvalidStateError DeviceOrientationEvent="":InvalidStateError DragEvent="":InvalidStateError Event="":InvalidStateError Events="":InvalidStateError FocusEvent="":InvalidStateError HashChangeEvent="":InvalidStateError HTMLEvents="":InvalidStateError KeyboardEvent="":InvalidStateError MessageEvent="":InvalidStateError MouseEvent="":InvalidStateError MouseEvents="":InvalidStateError StorageEvent="":InvalidStateError SVGEvents="":InvalidStateError TextEvent="":InvalidStateError UIEvent="":InvalidStateError UIEvents="":InvalidStateError`
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #881 phase 3: once init*Event runs, the same event dispatches
// normally; dispatching an event whose dispatch flag is set (from
// inside one of its own listeners) also throws InvalidStateError,
// on elements and on a standalone EventTarget alike.
func TestDispatchInitializedAndInFlight(t *testing.T) {
	ts := newTestSession(t, `<div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
var d = document.getElementById("d");
var e = document.createEvent("Event");
var names = [];
try { d.dispatchEvent(e); names.push("nodispatch"); } catch (err) { names.push(err.name + ":" + err.code + ":" + (err instanceof DOMException)); }
e.initEvent("ping", false, false);
var inflight = "notrun";
d.addEventListener("ping", function() {
  try { d.dispatchEvent(e); inflight = "nodispatch"; } catch (err) { inflight = err.name; }
});
console.log("ret", d.dispatchEvent(e), names.join(","), inflight);
var t = new EventTarget();
var u = document.createEvent("Event");
var uname = "notrun";
try { t.dispatchEvent(u); uname = "nodispatch"; } catch (err) { uname = err.name; }
console.log("target", uname);
u.initEvent("zap", false, false);
var heard = 0;
t.addEventListener("zap", function() { heard++; });
console.log("targetret", t.dispatchEvent(u), heard);
`}})
	want := "log: ret true InvalidStateError:11:true InvalidStateError" +
		"|log: target InvalidStateError" +
		"|log: targetret true 1"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCreateEventMatchesConstructor(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var seen = [];
document.getElementById("outer").addEventListener("ping", function(ev) { seen.push(ev.type + ":" + ev.eventPhase); });
var legacy = document.createEvent("Event");
legacy.initEvent("ping", true, true);
var modern = new Event("ping", {bubbles: true, cancelable: true});
var inner = document.getElementById("inner");
var r1 = inner.dispatchEvent(legacy), r2 = inner.dispatchEvent(modern);
console.log("same", r1, r2, seen.join(","), legacy.bubbles === modern.bubbles, legacy.cancelable === modern.cancelable);
`}})
	want := "log: same true true ping:3,ping:3 true true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
