//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #881: activation behavior runs inside the dispatch of an
// untrusted MouseEvent click, whichever way the click was generated
// (element.click() or dispatchEvent), and only the activation target
// nearest the event target is activated.

func TestActivationDispatchMouseEventTogglesCheckbox(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c">`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c");
var log = [];
c.addEventListener("click", function() { log.push("click:" + c.checked); });
c.addEventListener("input", function() { log.push("input:" + c.checked); });
c.addEventListener("change", function(e) { log.push("change:" + c.checked + ":" + e.bubbles); });
var ok = c.dispatchEvent(new MouseEvent("click", {bubbles: true, cancelable: true}));
console.log("mouse", ok, c.checked, log.join(","));
`}})
	want := "log: mouse true true click:true,input:true,change:true:true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestActivationPlainEventDoesNotToggle(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c">`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c");
var log = [];
c.addEventListener("click", function() { log.push("click:" + c.checked); });
c.addEventListener("change", function() { log.push("change"); });
c.dispatchEvent(new Event("click", {bubbles: true}));
console.log("plain", c.checked, log.join(","));
`}})
	want := "log: plain false click:false"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestActivationCanceledClickRestoresCheckbox(t *testing.T) {
	ts := newTestSession(t, `<input type="checkbox" id="c">`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.getElementById("c");
var log = [];
c.addEventListener("click", function(e) { log.push("click:" + c.checked); e.preventDefault(); });
c.addEventListener("change", function() { log.push("change"); });
c.dispatchEvent(new MouseEvent("click", {bubbles: true, cancelable: true}));
console.log("canceled", c.checked, log.join(","));
`}})
	want := "log: canceled false click:true"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestActivationDetachedCheckboxFiresNoChange(t *testing.T) {
	ts := newTestSession(t, `<div></div>`)
	ts.run([]Script{{Name: "t", Source: `
var c = document.createElement("input");
c.type = "checkbox";
var log = [];
c.addEventListener("input", function() { log.push("input"); });
c.addEventListener("change", function() { log.push("change"); });
c.click();
console.log("detached", c.checked, log.length);
`}})
	want := "log: detached true 0"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestActivationSubmitButtonClickSubmits(t *testing.T) {
	h := newSubmitHarness(t)
	got, err := h.eval(`var n = 0, f = document.getElementById("f");
		f.addEventListener("submit", function(e) { n++; });
		document.getElementById("go").click();
		String(n)`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1" {
		t.Errorf("submit events = %s, want 1", got)
	}
	calls := h.got()
	if len(calls) != 1 || calls[0].formID != "f" || calls[0].submitterID != "go" {
		t.Errorf("submissions = %+v, want one of form f by go", calls)
	}
}

func TestActivationSubmitCanceledDoesNotSubmit(t *testing.T) {
	h := newSubmitHarness(t)
	got, err := h.eval(`var n = 0, f = document.getElementById("f");
		f.onsubmit = function() { n++; return false; };
		document.getElementById("go").dispatchEvent(new MouseEvent("click", {bubbles: true, cancelable: true}));
		document.getElementById("plain").click();
		String(n)`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "1" {
		t.Errorf("submit events = %s, want 1", got)
	}
	if calls := h.got(); len(calls) != 0 {
		t.Errorf("submissions = %+v, want none", calls)
	}
}

func TestActivationResetButtonRestoresDefaults(t *testing.T) {
	ts := newTestSession(t, `<form id="f" onreset="console.log('onreset')">
<input id="t" value="orig">
<input id="c" type="checkbox" checked>
<textarea id="ta">text</textarea>
<select id="s"><option value="a">A</option><option value="b" selected>B</option></select>
<button id="r" type="reset">R</button>
</form>`)
	ts.run([]Script{{Name: "t", Source: `
var f = document.getElementById("f");
var t = document.getElementById("t"), c = document.getElementById("c");
var ta = document.getElementById("ta"), s = document.getElementById("s");
t.value = "edited"; c.checked = false; ta.value = "changed"; s.value = "a";
var n = 0;
f.addEventListener("reset", function(e) { n++; console.log("reset", e.bubbles, e.cancelable); });
document.getElementById("r").click();
console.log("after", n, t.value, c.checked, ta.value, s.value);
`}})
	want := "log: reset true true|log: onreset|log: after 1 orig true text b"
	if got := ts.logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestActivationResetCanceledKeepsValues(t *testing.T) {
	ts := newTestSession(t, `<form id="f"><input id="t" value="orig"><input id="r" type="reset"></form>`)
	ts.run([]Script{{Name: "t", Source: `
var t = document.getElementById("t");
t.value = "edited";
document.getElementById("f").addEventListener("reset", function(e) { e.preventDefault(); });
document.getElementById("r").click();
console.log("after", t.value);
`}})
	if got := ts.logs.String(); got != "log: after edited" {
		t.Errorf("logs: %s", got)
	}
}

func TestActivationSummaryTogglesDetails(t *testing.T) {
	got := runDisclosure(t, `<details id="d" ontoggle="console.log('ontoggle', this.open)"><summary id="s">S</summary>body</details>`, `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("toggle", e.oldState, "->", e.newState); });
		document.getElementById("s").click();
		console.log("after-click", d.open);
	`, `
		document.getElementById("s").dispatchEvent(new MouseEvent("click", {bubbles: true}));
		console.log("after-dispatch", document.getElementById("d").open);
	`)
	for _, frag := range []string{
		"log: after-click true",
		"log: toggle closed -> open",
		"log: ontoggle true",
		"log: after-dispatch false",
		"log: toggle open -> closed",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
}

func TestActivationNearestTargetOnly(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/start", `<html><body><a id="a" href="https://example.com/next">link</a></body></html>`)
	ch := hookNav(ts)
	ts.run([]Script{{Name: "inline", Source: `
var a = document.getElementById("a");
var c = a.appendChild(document.createElement("input"));
c.type = "checkbox";
var span = c.appendChild(document.createElement("span"));
span.dispatchEvent(new MouseEvent("click", {bubbles: true, cancelable: true}));
console.log("checked", c.checked);
`}})
	ts.waitJob(t)
	wantNoNav(t, ch)
	if got := ts.logs.String(); !strings.Contains(got, "log: checked true") {
		t.Errorf("logs: %s", got)
	}
}
