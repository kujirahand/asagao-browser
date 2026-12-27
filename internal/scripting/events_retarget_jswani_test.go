//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #881 phase 8: Event.composedPath(), shadow retargeting of
// target / relatedTarget during dispatch, and focus changes that
// cross a shadow boundary (the shadow-relatedTarget WPT scenario).

func TestComposedPathWindowTarget(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "t", Source: `
var during = null;
var ev = new Event("foo");
window.addEventListener("foo", function(e) { during = e.composedPath(); });
window.dispatchEvent(ev);
console.log("win", during.length, during[0] === window, ev.composedPath().length);
`}})
	want := "log: win 1 true 0"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestComposedPathElementPath(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><button id="inner">x</button></div>`)
	ts.run([]Script{{Name: "t", Source: `
var inner = document.getElementById("inner"), outer = document.getElementById("outer");
var cp = null;
inner.addEventListener("ping", function(e) { cp = e.composedPath(); });
inner.dispatchEvent(new Event("ping", {bubbles: true}));
console.log("path", cp.length, cp[0] === inner, cp[1] === outer,
  cp[cp.length - 2] === document, cp[cp.length - 1] === window);
`}})
	want := "log: path 6 true true true true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestComposedPathAndTargetRetargetInShadowTree(t *testing.T) {
	ts := newTestSession(t, `<div id="host"></div>`)
	ts.run([]Script{{Name: "t", Source: `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "open"});
root.innerHTML = "<button id='in'>x</button>";
var inner = root.getElementById("in");
var seen = [];
inner.addEventListener("ping", function(e) {
  var cp = e.composedPath();
  seen.push("inner:" + (cp[0] === inner) + ":" + (cp[1] === root) + ":" + (e.target === inner));
});
window.addEventListener("ping", function(e) {
  var cp = e.composedPath();
  // The tree is open, so composedPath() at the window still
  // lists the full path from the real target (Issue #959; the
  // DOM composedPath steps only hide closed trees). The target
  // itself is retargeted to the host.
  seen.push("win:" + (e.target === host) + ":" + (cp[0] === inner) + ":" + (cp[cp.length - 1] === window));
});
inner.dispatchEvent(new Event("ping", {bubbles: true, composed: true}));
console.log("shadow", seen.join(" "));
`}})
	want := "log: shadow inner:true:true:true win:true:true:true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestFocusRelatedTargetRetargetedAtWindow(t *testing.T) {
	ts := newTestSession(t, `<div id="host"></div><input id="lightInput">`)
	ts.run([]Script{{Name: "t", Source: `
var host = document.getElementById("host");
var root = host.attachShadow({mode: "closed"});
root.innerHTML = "<input id='shadowInput'>";
var light = document.getElementById("lightInput");
var res = [];
window.addEventListener("focus", function(e) {
  if (e.target === light) {
    res.push("win:" + (e.relatedTarget === host));
  }
}, true);
light.addEventListener("focus", function(e) {
  res.push("at:" + (e.relatedTarget === host));
}, true);
root.getElementById("shadowInput").focus();
light.focus();
console.log("focus", res.join(" "));
`}})
	want := "log: focus win:true at:true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestFocusRelatedTargetSameTreeNotRetargeted(t *testing.T) {
	ts := newTestSession(t, `<input id="a"><input id="b">`)
	ts.run([]Script{{Name: "t", Source: `
var a = document.getElementById("a"), b = document.getElementById("b");
var res = [];
window.addEventListener("focus", function(e) {
  if (e.target === b) { res.push("rel:" + (e.relatedTarget === a)); }
}, true);
a.focus();
b.focus();
console.log("focus2", res.join(" "));
`}})
	want := "log: focus2 rel:true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
