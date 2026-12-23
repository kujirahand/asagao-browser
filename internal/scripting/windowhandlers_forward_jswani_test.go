//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #881 phase 8: HTMLFrameSetElement exists, and the
// WindowEventHandlers attributes of body / frameset elements
// forward to the window's handler slots (the WPT
// Body-FrameSet-Event-Handlers scenario).

func TestFrameSetElementInterface(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var f = document.createElement("frameset");
console.log("fs", typeof HTMLFrameSetElement, f instanceof HTMLFrameSetElement, f instanceof HTMLElement);
var b = document.createElement("body");
console.log("body", b instanceof HTMLBodyElement);
`}})
	want := "log: fs function true true" +
		"|log: body true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestBodyWindowHandlerSetAndEnumerate(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var b = document.createElement("body");
console.log("init", b.onblur);
function nop() {}
b.onblur = nop;
console.log("set", b.onblur === nop);
b.onblur = "";
console.log("str", b.onblur);
b.onblur = null;
var en = [];
for (var k in b) { if (k === "onload" || k === "onscroll") { en.push(k); } }
console.log("enum", en.sort().join(","));
console.log("win-init", window.onscroll);
`}})
	want := "log: init null" +
		"|log: set true" +
		"|log: str null" +
		"|log: enum onload,onscroll" +
		"|log: win-init null"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestBodyHandlerReflectAndForward(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var b = document.createElement("body");
console.log("has", b.hasAttribute("onscroll"));
b.setAttribute("onscroll", "return 1;");
console.log("refl", typeof b.onscroll, typeof window.onscroll, window.onscroll === b.onscroll);
function nop() {}
b.onscroll = nop;
console.log("fwd", window.onscroll === nop);
window.onscroll = null;
console.log("clear", b.onscroll, window.onscroll);
`}})
	want := "log: has false" +
		"|log: refl function function true" +
		"|log: fwd true" +
		"|log: clear null null"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestFrameSetHandlerForward(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var f = document.createElement("frameset");
console.log("init", f.onresize);
f.setAttribute("onresize", "return 2;");
console.log("refl", typeof window.onresize, window.onresize === f.onresize);
function nop() {}
f.onresize = nop;
console.log("fwd", window.onresize === nop);
window.onresize = null;
console.log("clear", f.onresize);
`}})
	want := "log: init null" +
		"|log: refl function true" +
		"|log: fwd true" +
		"|log: clear null"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
