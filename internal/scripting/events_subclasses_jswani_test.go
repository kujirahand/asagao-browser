//go:build asagao_js

package scripting

import (
	"testing"
	"time"
)

// Issue #881 phase 5: the remaining event subclass constructors
// (WheelEvent, CompositionEvent), the WebIDL type check on the
// UIEvent view member, and the coarsened Event.timeStamp
// resolution WPT measures.

func TestWheelEventConstructor(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var w = new WheelEvent("wheel");
console.log("def", w.deltaX, w.deltaY, w.deltaZ, w.deltaMode, w.clientX, w.ctrlKey, w.view === null, w instanceof WheelEvent, w instanceof MouseEvent, w instanceof UIEvent, w instanceof Event);
var w2 = new WheelEvent("wheel", {deltaX: 3.1, deltaY: 3.1, deltaZ: 3.1, deltaMode: 40, clientX: 40, screenY: 40, button: 40, relatedTarget: document, ctrlKey: true, view: window, detail: 7});
console.log("full", w2.deltaX, w2.deltaY, w2.deltaZ, w2.deltaMode, w2.clientX, w2.screenY, w2.button, w2.relatedTarget === document, w2.ctrlKey, w2.view === window, w2.detail);
`}})
	want := "log: def 0 0 0 0 0 false true true true true true" +
		"|log: full 3.1 3.1 3.1 40 40 40 40 true true true 7"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestCompositionEventConstructor(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var c = new CompositionEvent("compositionstart");
console.log("def", JSON.stringify(c.data), c.view === null, c.detail, c instanceof CompositionEvent, c instanceof UIEvent, c instanceof Event);
var c2 = new CompositionEvent("compositionupdate", {data: "string", view: window, detail: 7});
console.log("full", c2.data, c2.view === window, c2.detail);
`}})
	want := `log: def "" true 0 true true true` +
		"|log: full string true 7"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestUIEventViewTypeCheck(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
function throwsTypeError(f) { try { f(); return false; } catch (e) { return e instanceof TypeError; } }
console.log("ui-num", throwsTypeError(function() { new UIEvent("x", {view: 7}); }));
console.log("mouse-num", throwsTypeError(function() { new MouseEvent("x", {view: 7}); }));
console.log("ui-str", throwsTypeError(function() { new UIEvent("x", {view: "win"}); }));
console.log("ui-bool", throwsTypeError(function() { new UIEvent("x", {view: true}); }));
console.log("ui-window", new UIEvent("x", {view: window}).view === window);
console.log("ui-null", new UIEvent("x", {view: null}).view === null);
console.log("ui-undef", new UIEvent("x", {}).view === null);
console.log("ui-doc", new UIEvent("x", {view: document}).view === document);
`}})
	want := "log: ui-num true" +
		"|log: mouse-num true" +
		"|log: ui-str true" +
		"|log: ui-bool true" +
		"|log: ui-window true" +
		"|log: ui-null true" +
		"|log: ui-undef true" +
		"|log: ui-doc true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// The spec lets Event.timeStamp be a coarsened clock value, and
// browsers do not expose better than 5 microsecond resolution
// through it (WPT Event-timestamp-safe-resolution). The value
// must also share performance.now()'s time origin and stay within
// the construction window (Event-timestamp-high-resolution).
// This needs a real clock: the fake clock of newTestSession never
// advances on its own, so no resolution could be observed.
func TestEventTimeStampResolution(t *testing.T) {
	log, _ := collectLog()
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, log, realClock{}, 5*time.Second, defaultMemLimit)
	defer s.close()

	got, _, err := s.eval(`(function() {
var before = performance.now();
var e = new MouseEvent("test");
var after = performance.now();
if (!(before <= e.timeStamp && e.timeStamp <= after)) { return "range"; }
for (var i = 0; i < 200; i++) {
  var a = new Event("a"), b = new Event("b");
  var d = Math.round((b.timeStamp - a.timeStamp) * 1000);
  if (d !== 0 && d % 5 !== 0) { return "diff"; }
  if (Math.round(a.timeStamp * 1000) % 5 !== 0) { return "abs"; }
}
return "ok";
})()`, "ts")
	if err != nil || got != "ok" {
		t.Fatalf("timeStamp resolution = %q, %v", got, err)
	}
}
