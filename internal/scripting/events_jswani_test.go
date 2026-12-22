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
function rec(label) { return function(e) { order.push(label + ":" + e.eventPhase); }; }
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
window.addEventListener("ping", rec("win-cap"), true);
window.addEventListener("ping", rec("win-bub"));
outer.addEventListener("ping", rec("outer-cap"), true);
outer.addEventListener("ping", rec("outer-bub"));
inner.addEventListener("ping", rec("inner"));
document.addEventListener("ping", rec("doc-bub"));
var ev = new Event("ping", {bubbles: true, cancelable: true});
console.log("ret", inner.dispatchEvent(ev), order.join(","), ev.target.id, ev.currentTarget, ev.eventPhase);
`}})
	// The whole propagation path, window included, in order.
	want := "log: ret true win-cap:1,outer-cap:1,inner:2,outer-bub:3,doc-bub:3,win-bub:3 inner null 0"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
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

// --- Opus review follow-ups for Issue #286 ---

// click() on an element whose click is already being dispatched
// does nothing (the spec's click-in-progress flag): a listener
// that clicks its own checkbox must not recurse or toggle twice.
func TestClickReentrancyGuard(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c">`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c");
var n = 0;
c.addEventListener("click", function() { n++; if (n < 5) { c.click(); } });
c.click();
console.log("clicks", n, "checked", c.checked);
`}})
	if got := ts.logs.String(); got != "log: clicks 1 checked true" {
		t.Errorf("logs: %s", got)
	}
}

// label.click() dispatches a click at the label itself first; only
// a non-canceled label click forwards to the labeled control.
func TestLabelClickDispatchesAtLabelFirst(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c"><label id="l" for="c">L</label>`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c"), l = document.getElementById("l");
var log = [];
l.addEventListener("click", function(e) { log.push("label:" + (e.target === l)); });
l.click();
console.log("forwarded", c.checked, log.join(","));
var stop = true;
l.addEventListener("click", function(e) { if (stop) { e.preventDefault(); } });
l.click();
console.log("canceled", c.checked);
stop = false;
l.click();
console.log("again", c.checked);
`}})
	want := "log: forwarded true label:true|log: canceled true|log: again false"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// A listener removed by an earlier listener of the same dispatch
// does not run; removeEventListener with a mismatched capture flag
// removes nothing.
func TestListenerRemovedDuringDispatch(t *testing.T) {
	ts := newTestSession(t, `<button id="b">x</button>`)
	ts.run([]Script{{Name: "t", Source: `
var b = document.getElementById("b");
var seen = [];
function f2() { seen.push("f2"); }
function f1() { seen.push("f1"); b.removeEventListener("ping", f2); }
b.addEventListener("ping", f1);
b.addEventListener("ping", f2);
b.dispatchEvent(new Event("ping"));
console.log("removed", seen.join(","));
var seen2 = [];
function g() { seen2.push("g"); }
b.addEventListener("pong", g);
b.removeEventListener("pong", g, true);
b.dispatchEvent(new Event("pong"));
console.log("capture-mismatch", seen2.join(","));
`}})
	want := "log: removed f1|log: capture-mismatch g"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// stopPropagation called before dispatch keeps every listener
// from running; the flags are cleared when that dispatch ends, so
// a second dispatch of the same object behaves normally.
func TestStopPropagationBeforeDispatch(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
var seen = [];
inner.addEventListener("ping", function() { seen.push("inner"); });
outer.addEventListener("ping", function() { seen.push("outer"); });
var ev = new Event("ping", {bubbles: true});
ev.stopPropagation();
inner.dispatchEvent(ev);
console.log("prestopped", seen.join(","));
inner.dispatchEvent(ev);
console.log("redispatched", seen.join(","));
`}})
	want := "log: prestopped |log: redispatched inner,outer"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Punctuation keys report the US-layout legacy keyCodes, not ASCII
// ('.' must not collide with Delete's 46), and a KeyboardEvent
// init dictionary may carry an explicit keyCode.
func TestKeyCodePunctuationAndInitOverride(t *testing.T) {
	doc := parseDoc(t, `<button id="b">x</button>`)
	log, logs := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
var b = document.getElementById("b");
b.addEventListener("keydown", function(e) { console.log("key", e.key, e.keyCode, e.getModifierState("Control")); });
console.log("init", new KeyboardEvent("keydown", {keyCode: 27}).keyCode, new KeyboardEvent("keydown", {key: "'"}).keyCode);
`}})
	b := byID(doc, "b")
	for _, k := range []string{".", "'", "!"} {
		if ran, _ := s.DispatchKey("keydown", b, KeyData{Key: k, Ctrl: k == "!"}); !ran {
			t.Fatalf("DispatchKey %q ran = false", k)
		}
	}
	got := strings.Join(*logs, "|")
	want := "log: init 27 222|log: key . 190 false|log: key ' 222 false|log: key ! 49 true"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Host focus and host value edits fire trusted events, and the
// host mouse event carries the target-relative offsets it was
// given instead of copies of the client coordinates.
func TestHostEventsTrustedAndOffsets(t *testing.T) {
	doc := parseDoc(t, `<input id="a" value="x">`)
	log, logs := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
var a = document.getElementById("a");
a.addEventListener("focus", function(e) { console.log("focus", e.isTrusted); });
a.addEventListener("input", function(e) { console.log("input", e.isTrusted); });
a.addEventListener("mousedown", function(e) { console.log("mouse", e.offsetX, e.offsetY, e.clientX, e.getModifierState("Shift")); });
`}})
	a := byID(doc, "a")
	if !s.FocusElement(a) {
		t.Fatal("FocusElement = false")
	}
	s.SetControlValue(a, "y", true, false)
	if ran, _ := s.DispatchMouse("mousedown", a, MouseData{ClientX: 105, ClientY: 57, OffsetX: 5, OffsetY: 7, Shift: true}); !ran {
		t.Fatal("DispatchMouse ran = false")
	}
	got := strings.Join(*logs, "|")
	want := "log: focus true|log: input true|log: mouse 5 7 105 true"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// When the focused element leaves the document, host keys fall
// back to the host's target (body) instead of being delivered
// into the detached subtree, and focus() on a detached element
// does nothing.
func TestKeysAfterFocusedElementRemoved(t *testing.T) {
	doc := parseDoc(t, `<div id="m"><div id="d" tabindex="0">x</div></div>`)
	log, logs := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
document.addEventListener("keydown", function(e) { console.log("doc-key", e.target.tagName); });
`}})
	d := byID(doc, "d")
	if !s.FocusElement(d) {
		t.Fatal("FocusElement = false")
	}
	if _, _, err := s.Eval(`document.getElementById("m").remove(); "removed"`, "t"); err != nil {
		t.Fatal(err)
	}
	body := doc.Body
	if body == nil {
		t.Fatal("no body")
	}
	if ran, _ := s.DispatchKey("keydown", body, KeyData{Key: "Escape", Code: "Escape"}); !ran {
		t.Error("DispatchKey ran = false, want the document listener to run via body")
	}
	if got := s.FocusedElement(); got != nil {
		t.Errorf("FocusedElement = %v, want nil after removal", got)
	}
	got := strings.Join(*logs, "|")
	if !strings.Contains(got, "log: doc-key BODY") {
		t.Errorf("logs: %s", got)
	}
	if _, _, err := s.Eval(`document.createElement("button").focus(); document.activeElement.tagName`, "t"); err != nil {
		t.Fatal(err)
	}
}

// click() on a non-control element inside a disabled fieldset
// still fires; click() on a disabled control does not.
func TestClickDisabledOnlyForControls(t *testing.T) {
	ts := newTestSession(t, `<fieldset disabled><div id="d">x</div><button id="b">B</button></fieldset>`)
	ts.run([]Script{{Name: "t", Source: `
var seen = [];
document.getElementById("d").addEventListener("click", function() { seen.push("div"); });
document.getElementById("b").addEventListener("click", function() { seen.push("button"); });
document.getElementById("d").click();
document.getElementById("b").click();
console.log("seen", seen.join(","));
`}})
	if got := ts.logs.String(); got != "log: seen div" {
		t.Errorf("logs: %s", got)
	}
}

// A host dispatch no script listens to finishes as a job but does
// not count as dirty; one with a listener does.
func TestHostDispatchDirtyTracking(t *testing.T) {
	doc := parseDoc(t, `<button id="b">x</button><button id="c">y</button>`)
	log, _ := collectLog()
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "t", Source: `
document.getElementById("c").addEventListener("mousedown", function() {});
`}})
	b, c := byID(doc, "b"), byID(doc, "c")
	jobs0, dirty0 := s.JobsDone(), s.DirtyJobs()
	if ran, _ := s.DispatchMouse("mousedown", b, MouseData{}); ran {
		t.Fatal("unlistened DispatchMouse ran = true")
	}
	if s.JobsDone() != jobs0+1 {
		t.Errorf("JobsDone = %d, want %d (the job still finishes)", s.JobsDone(), jobs0+1)
	}
	if s.DirtyJobs() != dirty0 {
		t.Errorf("DirtyJobs = %d, want %d (nothing ran)", s.DirtyJobs(), dirty0)
	}
	if ran, _ := s.DispatchMouse("mousedown", c, MouseData{}); !ran {
		t.Fatal("listened DispatchMouse ran = false")
	}
	if s.DirtyJobs() != dirty0+1 {
		t.Errorf("DirtyJobs = %d, want %d", s.DirtyJobs(), dirty0+1)
	}
}

// Issue #881 phase 2: the legacy Event attributes. cancelBubble
// reflects the stop propagation flag (setting it to true sets the
// flag, setting it to false is a no-op); returnValue is the inverse
// of the canceled flag (setting it to false sets the flag, but only
// when the event is cancelable).
func TestEventLegacyCancelBubbleReturnValue(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var e = new Event("foo", {cancelable: true});
console.log("init", e.cancelBubble, e.returnValue);
e.stopPropagation();
console.log("stop", e.cancelBubble);
e.cancelBubble = false;
console.log("setfalse", e.cancelBubble);
var e2 = new Event("foo", {cancelable: true});
e2.cancelBubble = true;
console.log("settrue", e2.cancelBubble);
var e3 = new Event("foo");
e3.stopImmediatePropagation();
console.log("imm", e3.cancelBubble);
var e4 = new Event("foo", {cancelable: false});
e4.returnValue = false;
console.log("nocancelable", e4.returnValue, e4.defaultPrevented);
var e5 = new Event("foo", {cancelable: true});
e5.returnValue = false;
console.log("canceled", e5.returnValue, e5.defaultPrevented);
e5.returnValue = true;
console.log("noop", e5.returnValue, e5.defaultPrevented);
var e6 = new Event("foo", {cancelable: true});
e6.preventDefault();
console.log("pd", e6.returnValue);
`}})
	want := "log: init false true" +
		"|log: stop true" +
		"|log: setfalse true" +
		"|log: settrue true" +
		"|log: imm true" +
		"|log: nocancelable true false" +
		"|log: canceled false true" +
		"|log: noop false true" +
		"|log: pd false"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #881 phase 2: setting cancelBubble to true inside a listener
// stops the event from reaching the remaining path nodes, in the
// bubble phase and in the capture phase alike (WPT
// Event-cancelBubble).
func TestCancelBubbleDuringDispatch(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><div id="middle"><div id="inner">x</div></div></div>`)
	ts.run([]Script{{Name: "t", Source: `
var outer = document.getElementById("outer"), middle = document.getElementById("middle"), inner = document.getElementById("inner");
var seen = [];
middle.addEventListener("bar", function(e) { e.cancelBubble = true; e.cancelBubble = false; seen.push("middle"); });
outer.addEventListener("bar", function() { seen.push("outer"); });
inner.dispatchEvent(new Event("bar", {bubbles: true}));
console.log("bubble", seen.join(","));
var seen2 = [];
outer.addEventListener("qux", function(e) { e.cancelBubble = true; seen2.push("outer-cap"); }, true);
middle.addEventListener("qux", function() { seen2.push("middle-cap"); }, true);
inner.dispatchEvent(new Event("qux"));
console.log("capture", seen2.join(","));
`}})
	want := "log: bubble middle|log: capture outer-cap"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #881 phase 2: a stop propagation flag set before dispatch
// (via stopPropagation or cancelBubble) keeps every listener from
// running, capture listeners on ancestors included, and the flag is
// cleared when the dispatch ends (WPT
// Event-dispatch-propagation-stopped / Event-dispatch-bubble-canceled).
func TestPreDispatchStopFlagsBlockAllListeners(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
var seen = [];
window.addEventListener("foo", function() { seen.push("win-cap"); }, true);
document.addEventListener("foo", function() { seen.push("doc-cap"); }, true);
outer.addEventListener("foo", function() { seen.push("outer-cap"); }, true);
inner.addEventListener("foo", function() { seen.push("inner"); });
outer.addEventListener("foo", function() { seen.push("outer-bub"); });
var ev = new Event("foo", {bubbles: true, cancelable: true});
ev.cancelBubble = true;
inner.dispatchEvent(ev);
console.log("preset-cancel", seen.join(","), ev.cancelBubble);
var ev2 = new Event("foo", {bubbles: true, cancelable: true});
ev2.stopPropagation();
inner.dispatchEvent(ev2);
console.log("preset-stop", seen.join(","));
`}})
	want := "log: preset-cancel  false|log: preset-stop "
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #881 phase 2: returnValue set inside a listener cancels the
// event, so dispatchEvent returns false and defaultPrevented reads
// true; a dispatch that never reaches the listener returns true
// (WPT EventTarget-dispatchEvent-returnvalue).
func TestDispatchEventReturnValueLegacy(t *testing.T) {
	ts := newTestSession(t, `<div id="parent"><span id="target">x</span></div>`)
	ts.run([]Script{{Name: "t", Source: `
var parent = document.getElementById("parent"), target = document.getElementById("target");
var inside = [];
target.addEventListener("foo", function(e) { e.returnValue = false; inside.push(e.defaultPrevented, e.returnValue); }, true);
var evt = document.createEvent("Event");
evt.initEvent("foo", true, true);
console.log("parentret", parent.dispatchEvent(evt));
console.log("targetret", target.dispatchEvent(evt));
console.log("inside", inside.join(","));
`}})
	want := "log: parentret true|log: targetret false|log: inside true,false"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #881 phase 2: initEvent starts the event over (the canceled
// flag and both stop flags are cleared, so returnValue reads true
// and cancelBubble false again), requires its type argument, and a
// cancelBubble set during one dispatch does not leak into the next
// (WPT Event-initEvent / Event-dispatch-multiple-cancelBubble).
func TestInitEventResetsLegacyState(t *testing.T) {
	ts := newTestSession(t, `<div id="parent"><span id="target">x</span></div>`)
	ts.run([]Script{{Name: "t", Source: `
var e = document.createEvent("Event");
e.initEvent("foo", true, true);
e.returnValue = false;
e.stopPropagation();
console.log("before", e.returnValue, e.cancelBubble);
e.initEvent("bar", false, false);
console.log("after", e.type, e.bubbles, e.cancelable, e.returnValue, e.cancelBubble, e.defaultPrevented);
try { e.initEvent(); console.log("nothrow"); } catch (err) { console.log("threw", err instanceof TypeError); }
var parent = document.getElementById("parent"), target = document.getElementById("target");
var seen = [];
target.addEventListener("zap", function() { seen.push("target"); });
parent.addEventListener("zap", function(ev) { seen.push("parent"); ev.cancelBubble = true; });
document.addEventListener("zap", function() { seen.push("doc"); });
var z = document.createEvent("Event");
z.initEvent("zap", true, true);
target.dispatchEvent(z);
console.log("first", seen.join(","));
seen = [];
parent.dispatchEvent(z);
console.log("second", seen.join(","));
seen = [];
document.dispatchEvent(z);
console.log("third", seen.join(","));
`}})
	want := "log: before false true" +
		"|log: after bar false false true false false" +
		"|log: threw true" +
		"|log: first target,parent" +
		"|log: second parent" +
		"|log: third doc"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Event subclasses keep their prototype: an instance of a class
// extending CustomEvent has the subclass's methods and passes
// instanceof for both the subclass and CustomEvent.
func TestEventSubclassKeepsPrototype(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
class MyEv extends CustomEvent { foo() { return 7; } }
var e = new MyEv("ping", {detail: 3});
console.log("sub", e.foo(), e.detail, e instanceof MyEv, e instanceof CustomEvent, e instanceof Event);
`}})
	if got := ts.logs.String(); got != "log: sub 7 3 true true true" {
		t.Errorf("logs: %s", got)
	}
}
