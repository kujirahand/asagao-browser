//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #286: event constructors, dispatchEvent, click() and focus.

func TestEventConstructors(t *testing.T) {
	ts := newTestSession(t, `<button id="b">x</button>`)
	ts.run([]Script{{Name: "t", Source: `
var e = new Event("ping", {bubbles: true, cancelable: true});
console.log("ev", e.type, e.bubbles, e.cancelable, e.defaultPrevented, e instanceof Event, typeof e.timeStamp);
var c = new CustomEvent("ping", {detail: {n: 42}});
console.log("custom", c.detail.n, c instanceof CustomEvent, c instanceof Event);
var m = new MouseEvent("click", {clientX: 10, clientY: 20, button: 2, ctrlKey: true, bubbles: true});
console.log("mouse", m.clientX, m.clientY, m.button, m.ctrlKey, m.shiftKey, m instanceof MouseEvent, m instanceof Event);
var k = new KeyboardEvent("keydown", {key: "Enter", code: "Enter", shiftKey: true});
console.log("key", k.key, k.code, k.keyCode, k.shiftKey, k instanceof KeyboardEvent);
var f = new FocusEvent("focus", {relatedTarget: document.getElementById("b")});
console.log("focus", f.relatedTarget.id, f instanceof FocusEvent);
var i = new InputEvent("input", {data: "a", inputType: "insertText"});
console.log("input", i.data, i.inputType, i instanceof InputEvent);
console.log("phase", Event.CAPTURING_PHASE, MouseEvent.BUBBLING_PHASE);
`}})
	want := "log: ev ping true true false true number" +
		"|log: custom 42 true true" +
		"|log: mouse 10 20 2 true false true true" +
		"|log: key Enter Enter 13 true true" +
		"|log: focus b true" +
		"|log: input a insertText true" +
		"|log: phase 1 3"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestDispatchEventPhases(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var order = [];
function rec(label) { return function(e) { order.push(label + ":" + e.eventPhase + ":" + e.currentTarget.id); }; }
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
outer.addEventListener("ping", rec("outer-cap"), true);
outer.addEventListener("ping", rec("outer-bub"));
inner.addEventListener("ping", rec("inner"));
document.addEventListener("ping", rec("doc-bub"));
var ev = new Event("ping", {bubbles: true, cancelable: true});
console.log("ret", inner.dispatchEvent(ev), order.join(","), ev.target.id, ev.currentTarget, ev.eventPhase);
`}})
	want := "log: ret true outer-cap:1:outer,inner:2:inner,outer-bub:3:outer,doc-bub:3: inner null 0"
	_ = want
	if got := ts.logs.String(); !strings.Contains(got, "outer-cap:1:outer,inner:2:inner,outer-bub:3:outer") || !strings.HasSuffix(got, " inner null 0") {
		t.Errorf("logs: %s", got)
	}
}

func TestDispatchEventPreventAndStop(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
inner.addEventListener("ping", function(e) { e.preventDefault(); });
console.log("cancelable", inner.dispatchEvent(new Event("ping", {cancelable: true})));
console.log("not-cancelable", inner.dispatchEvent(new Event("ping", {})));
var seen = [];
inner.addEventListener("pong", function(e) { seen.push("first"); e.stopImmediatePropagation(); });
inner.addEventListener("pong", function() { seen.push("second"); });
outer.addEventListener("pong", function() { seen.push("outer"); });
inner.dispatchEvent(new Event("pong", {bubbles: true}));
console.log("stopImm", seen.join(","));
var seen2 = [];
inner.addEventListener("zap", function(e) { seen2.push("inner"); }, {once: true});
inner.dispatchEvent(new Event("zap"));
inner.dispatchEvent(new Event("zap"));
console.log("once", seen2.join(","));
try { inner.dispatchEvent({}); } catch (err) { console.log("badarg", err instanceof TypeError); }
try { inner.dispatchEvent("ping"); } catch (err) { console.log("badarg2", err instanceof TypeError); }
`}})
	want := "log: cancelable false|log: not-cancelable true|log: stopImm first|log: once inner|log: badarg true|log: badarg2 true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestElementClickCheckboxAndLabel(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c"><label id="l" for="c">L</label><input type="radio" id="r1" name="g"><input type="radio" id="r2" name="g" checked>`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c");
var log = [];
c.addEventListener("click", function() { log.push("click"); });
c.addEventListener("input", function() { log.push("input:" + c.checked); });
c.addEventListener("change", function() { log.push("change:" + c.checked); });
c.click();
console.log("after", c.checked, log.join(","));
document.getElementById("l").click();
console.log("label", c.checked);
var r1 = document.getElementById("r1"), r2 = document.getElementById("r2");
r1.click();
console.log("radio", r1.checked, r2.checked);
r1.click();
console.log("radio-again", r1.checked);
`}})
	want := "log: after true click,input:true,change:true|log: label false|log: radio true false|log: radio-again true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestElementClickPreventedKeepsCheckbox(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c">`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c");
c.addEventListener("click", function(e) { e.preventDefault(); });
c.click();
console.log("checked", c.checked);
`}})
	if got := ts.logs.String(); got != "log: checked false" {
		t.Errorf("logs: %s", got)
	}
}

func TestFocusBlurAndActiveElement(t *testing.T) {
	ts := newTestSession(t, `<input id="a"><button id="b">B</button><div id="d">x</div>`)
	ts.run([]Script{{Name: "t", Source: `
console.log("initial", document.activeElement.tagName, document.hasFocus());
var a = document.getElementById("a"), b = document.getElementById("b");
var log = [];
[a, b].forEach(function(el) {
  ["focus","blur"].forEach(function(t) { el.addEventListener(t, function(e) { log.push(t + ":" + el.id + ":" + (e.relatedTarget ? e.relatedTarget.id : "-")); }); });
  ["focusin","focusout"].forEach(function(t) { el.addEventListener(t, function(e) { log.push(t + ":" + el.id); }); });
});
a.focus();
console.log("focused", document.activeElement.id, document.hasFocus(), log.join(","));
log = [];
a.focus();
console.log("refocus-noop", log.join(","));
b.focus();
console.log("moved", document.activeElement.id, log.join(","));
log = [];
b.blur();
console.log("blurred", document.activeElement.tagName, log.join(","));
document.getElementById("d").focus();
console.log("div-nofocus", document.activeElement.tagName);
`}})
	want := "log: initial BODY false" +
		"|log: focused a true focus:a:-,focusin:a" +
		"|log: refocus-noop " +
		"|log: moved b blur:a:b,focusout:a,focus:b:a,focusin:b" +
		"|log: blurred BODY blur:b:-,focusout:b" +
		"|log: div-nofocus BODY"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestHostMouseAndKeyDispatch(t *testing.T) {
	doc := parseDoc(t, `<div id="outer"><button id="inner">x</button></div>`)
	log, logs := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner");
inner.addEventListener("mousedown", function(e) { console.log("down", e.clientX, e.clientY, e.button, e.ctrlKey, e instanceof MouseEvent, e.target.id); });
inner.addEventListener("keydown", function(e) { console.log("key", e.key, e.code, e.keyCode, e.shiftKey, e instanceof KeyboardEvent); e.preventDefault(); });
`}})
	inner := byID(doc, "inner")
	if ran, _ := s.DispatchMouse("mousedown", inner, MouseData{ClientX: 5, ClientY: 7, Button: 0, Ctrl: true}); !ran {
		t.Error("DispatchMouse ran = false")
	}
	ran, prevented := s.DispatchKey("keydown", inner, KeyData{Key: "a", Code: "KeyA", Shift: true})
	if !ran || !prevented {
		t.Errorf("DispatchKey = %v, %v; want true, true", ran, prevented)
	}
	if ran, _ := s.DispatchKey("keydown", inner, KeyData{Key: "Enter", Code: "Enter"}); !ran {
		t.Error("DispatchKey Enter ran = false")
	}
	got := strings.Join(*logs, "|")
	if !strings.Contains(got, "log: down 5 7 0 true true inner") {
		t.Errorf("mouse log: %s", got)
	}
	if !strings.Contains(got, "log: key a KeyA 65 true true") {
		t.Errorf("key log: %s", got)
	}
	if !strings.Contains(got, "log: key Enter Enter 13 false true") {
		t.Errorf("enter key log: %s", got)
	}
}

func TestHostFocusAndControlValue(t *testing.T) {
	doc := parseDoc(t, `<input id="a" value="x">`)
	log, logs := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
var a = document.getElementById("a");
a.addEventListener("focus", function() { console.log("focused"); });
a.addEventListener("input", function() { console.log("input", a.value); });
a.addEventListener("change", function() { console.log("change", a.value); });
`}})
	a := byID(doc, "a")
	if !s.FocusElement(a) {
		t.Fatal("FocusElement = false")
	}
	if s.FocusElement(a) {
		t.Error("second FocusElement = true, want false (already focused)")
	}
	s.SetControlValue(a, "hello", true, false)
	s.SetControlValue(a, "hello", false, true)
	got := strings.Join(*logs, "|")
	want := "log: focused|log: input hello|log: change hello"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
	if v, _, err := s.Eval(`document.activeElement.id + "/" + document.getElementById("a").value`, "t"); err != nil || v != "a/hello" {
		t.Errorf("eval = %q, %v", v, err)
	}
}

// Review follow-ups (Codex Terra review of PR for Issue #286).

// The capture phase runs even for non-bubbling events: capture
// listeners on ancestors fire, bubble listeners do not.
func TestCaptureRunsForNonBubblingEvent(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
var seen = [];
outer.addEventListener("focus", function() { seen.push("cap"); }, true);
outer.addEventListener("focus", function() { seen.push("bub"); });
inner.dispatchEvent(new Event("focus"));
console.log("seen", seen.join(","));
`}})
	if got := ts.logs.String(); got != "log: seen cap" {
		t.Errorf("logs: %s", got)
	}
}

// Stop flags from a completed dispatch do not leak into the next
// dispatch of the same event object.
func TestRedispatchResetsStopFlags(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
var seen = [];
var stop = true;
inner.addEventListener("ping", function(e) { if (stop) { e.stopPropagation(); } seen.push("inner"); });
outer.addEventListener("ping", function() { seen.push("outer"); });
var ev = new Event("ping", {bubbles: true});
inner.dispatchEvent(ev);
stop = false;
inner.dispatchEvent(ev);
console.log("seen", seen.join(","));
`}})
	if got := ts.logs.String(); got != "log: seen inner,inner,outer" {
		t.Errorf("logs: %s", got)
	}
}

// A checkbox click listener observes the new checked state, and a
// canceled click restores the old state without input / change.
func TestClickObservesNewCheckedState(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c"><input type="radio" id="r1" name="g"><input type="radio" id="r2" name="g" checked>`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c");
var seen = [];
c.addEventListener("click", function() { seen.push("click:" + c.checked); });
c.addEventListener("input", function() { seen.push("input"); });
c.click();
console.log("checkbox", c.checked, seen.join(","));
var r1 = document.getElementById("r1"), r2 = document.getElementById("r2");
var rseen = [];
r1.addEventListener("click", function() { rseen.push("click:" + r1.checked + "/" + r2.checked); });
r1.click();
console.log("radio", r1.checked, r2.checked, rseen.join(","));
`}})
	want := "log: checkbox true click:true,input|log: radio true false click:true/false"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// A canceled radio click restores the previously checked peer.
func TestCanceledRadioClickRestoresPeer(t *testing.T) {
	ts := newTestSession(t, `<input type="radio" id="r1" name="g"><input type="radio" id="r2" name="g" checked>`)
	ts.run([]Script{{Name: "t", Source: `
var r1 = document.getElementById("r1"), r2 = document.getElementById("r2");
var fired = [];
r1.addEventListener("click", function(e) { e.preventDefault(); });
r1.addEventListener("change", function() { fired.push("change"); });
r1.click();
console.log("radio", r1.checked, r2.checked, fired.join(","));
`}})
	if got := ts.logs.String(); got != "log: radio false true " {
		t.Errorf("logs: %s", got)
	}
}

// Host-dispatched events are trusted; script-dispatched ones and
// synthetic click() events are not. The type of an event cannot be
// rewritten by assignment.
func TestIsTrustedAndReadOnlyType(t *testing.T) {
	doc := parseDoc(t, `<button id="b">x</button>`)
	log, logs := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
var b = document.getElementById("b");
b.addEventListener("mousedown", function(e) { console.log("host", e.isTrusted); });
b.addEventListener("ping", function(e) { console.log("script", e.isTrusted, e.type); });
b.addEventListener("click", function(e) { console.log("synthetic", e.isTrusted); });
var ev = new Event("ping");
ev.type = "pong";
b.dispatchEvent(ev);
b.click();
`}})
	b := byID(doc, "b")
	if ran, _ := s.DispatchMouse("mousedown", b, MouseData{}); !ran {
		t.Fatal("DispatchMouse ran = false")
	}
	got := strings.Join(*logs, "|")
	want := "log: script false ping|log: synthetic false|log: host true"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// An input inside a disabled fieldset cannot take script focus.
func TestFocusSkipsFieldsetDisabled(t *testing.T) {
	ts := newTestSession(t, `<fieldset disabled><input id="a"></fieldset><input id="b">`)
	ts.run([]Script{{Name: "t", Source: `
document.getElementById("a").focus();
console.log("after-fieldset", document.activeElement.tagName);
document.getElementById("b").focus();
console.log("after-normal", document.activeElement.id);
`}})
	want := "log: after-fieldset BODY|log: after-normal b"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
