//go:build asagao_js

package scripting

import (
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// nestedFormHarness runs scripts on a page whose outer form can host a
// DOM-built nested form (the shape WPT's
// Event-dispatch-single-activation-behavior.html builds by appending a
// cloned form subtree into a form control of another form), and records
// the submissions the host hook receives.
type nestedFormHarness struct {
	t     *testing.T
	s     *jswaniSession
	calls []string
}

const nestedFormPage = `<div id="wrap"><form id="outer" onsubmit="__hit('outer-attr'); return false" onreset="__hit('outer-reset-attr')">
<input id="oc" type="submit"><input id="orc" type="reset">
</form></div>`

func newNestedFormHarness(t *testing.T) *nestedFormHarness {
	t.Helper()
	h := &nestedFormHarness{t: t}
	h.s = startSession(parseDoc(t, nestedFormPage), nil, nil, nil, newFakeClock(), 5*time.Second, defaultMemLimit)
	t.Cleanup(h.s.close)
	h.s.setOnSubmitForm(func(f, sub *dom.Node) {
		h.calls = append(h.calls, f.Attr["id"])
	})
	if _, _, err := h.s.eval(`window.__hits = [];
		window.__hit = function (x) { window.__hits.push(x); };`, "setup"); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *nestedFormHarness) eval(src string) string {
	h.t.Helper()
	out, _, err := h.s.eval(src, "test")
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}

// buildNested appends a fresh inner form (with one control of the given
// type) into the outer form's control with id containerID, mirroring
// the WPT single-activation test's nesting.
func (h *nestedFormHarness) buildNested(containerID, controlType string) {
	h.t.Helper()
	h.eval(`var inner = document.createElement("form");
		inner.id = "inner";
		inner.setAttribute("onsubmit", "__hit('inner-attr')");
		inner.setAttribute("onreset", "__hit('inner-reset-attr')");
		var ctl = document.createElement("input");
		ctl.type = "` + controlType + `";
		ctl.id = "ictl";
		inner.appendChild(ctl);
		document.getElementById("` + containerID + `").appendChild(inner);`)
}

// Clicking the inner form's submit control submits the inner form
// only: the submit event fired at the inner form must not invoke the
// outer form's onsubmit handler, even though the inner form is a
// descendant of the outer form (through its submit control).
func TestNestedFormSubmitDoesNotReachOuterForm(t *testing.T) {
	h := newNestedFormHarness(t)
	h.buildNested("oc", "submit")
	got := h.eval(`document.getElementById("ictl").click();
		window.__hits.join(",")`)
	if got != "inner-attr" {
		t.Errorf("hits = %q, want %q", got, "inner-attr")
	}
	if len(h.calls) != 1 || h.calls[0] != "inner" {
		t.Errorf("submit hook calls = %v, want [inner]", h.calls)
	}
}

// The skip is about form elements, not about propagation itself: the
// submit event still reaches non-form ancestors (a wrapping div, the
// document) after passing the outer form.
func TestNestedFormSubmitStillReachesNonFormAncestors(t *testing.T) {
	h := newNestedFormHarness(t)
	h.buildNested("oc", "submit")
	got := h.eval(`var outer = document.getElementById("outer");
		outer.addEventListener("submit", function () { __hit("outer-listener"); });
		document.getElementById("wrap").addEventListener("submit", function () { __hit("wrap"); });
		document.addEventListener("submit", function () { __hit("document"); });
		document.getElementById("ictl").click();
		window.__hits.join(",")`)
	want := "inner-attr,wrap,document"
	if got != want {
		t.Errorf("hits = %q, want %q", got, want)
	}
}

// requestSubmit() on the inner form fires the same user-agent submit
// event, so the outer form's handler must not run either.
func TestNestedFormRequestSubmitDoesNotReachOuterForm(t *testing.T) {
	h := newNestedFormHarness(t)
	h.buildNested("oc", "submit")
	got := h.eval(`document.getElementById("inner").requestSubmit();
		window.__hits.join(",")`)
	if got != "inner-attr" {
		t.Errorf("hits = %q, want %q", got, "inner-attr")
	}
	if len(h.calls) != 1 || h.calls[0] != "inner" {
		t.Errorf("submit hook calls = %v, want [inner]", h.calls)
	}
}

// The reset event fired at the inner form while resetting it must not
// invoke the outer form's onreset handler.
func TestNestedFormResetDoesNotReachOuterForm(t *testing.T) {
	h := newNestedFormHarness(t)
	h.buildNested("orc", "reset")
	got := h.eval(`document.getElementById("ictl").click();
		window.__hits.join(",")`)
	if got != "inner-reset-attr" {
		t.Errorf("hits = %q, want %q", got, "inner-reset-attr")
	}
}

// A submit event a script dispatches itself is an ordinary event: it
// keeps bubbling through the outer form as before. Only the events
// the user agent fires as part of form submission or resetting skip
// other form elements.
func TestScriptDispatchedSubmitStillBubblesToOuterForm(t *testing.T) {
	h := newNestedFormHarness(t)
	h.buildNested("oc", "submit")
	got := h.eval(`document.getElementById("inner").dispatchEvent(new Event("submit", { bubbles: true }));
		window.__hits.join(",")`)
	want := "inner-attr,outer-attr"
	if got != want {
		t.Errorf("hits = %q, want %q", got, want)
	}
}
