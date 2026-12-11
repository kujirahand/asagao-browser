//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// runDisclosure runs each script as its own job and waits for the queued
// tasks (toggle events are delivered as tasks, Issue #198) after each.
func runDisclosure(t *testing.T, html string, srcs ...string) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, html), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	for _, src := range srcs {
		s.run([]Script{{Name: "inline", Source: src}})
		s.sync(func() {})
		waitQuiescent(s)
	}
	return logs.String()
}

func TestDetailsOpenProperty(t *testing.T) {
	got := runDisclosure(t, `<details id="d"><summary>S</summary>body</details>`, `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("toggle", e.type, e.bubbles, d.open, e.oldState, "->", e.newState); });
		console.log("initial", d.open, d.hasAttribute("open"));
		d.open = true;
		console.log("after-set", d.open, d.hasAttribute("open"));
		d.open = true; // no change, no event
		d.open = false;
		console.log("after-clear", d.open, d.hasAttribute("open"));
	`)
	// The two changes happen in one job, so the toggle events coalesce
	// into one delivered afterwards; the listener reads the state at
	// delivery, which is closed. The coalesced event goes closed -> open ->
	// closed, so oldState and newState are both closed.
	for _, frag := range []string{
		"log: initial false false",
		"log: after-set true true",
		"log: after-clear false false",
		"log: toggle toggle false false closed -> closed",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if n := strings.Count(got, "log: toggle toggle"); n != 1 {
		t.Errorf("toggle fired %d times, want 1: %s", n, got)
	}
}

// Changes made before the queued toggle task runs coalesce into one
// event: oldState is the state before the first change, newState the
// state after the last (closed -> open -> closed -> open).
func TestToggleCoalescesChanges(t *testing.T) {
	got := runDisclosure(t, `<details id="d"><summary>S</summary>body</details>`, `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("toggle", e.oldState, "->", e.newState); });
		d.open = true;
		d.open = false;
		d.open = true;
	`)
	if !strings.Contains(got, "log: toggle closed -> open") {
		t.Errorf("missing coalesced event: %s", got)
	}
	if n := strings.Count(got, "log: toggle"); n != 1 {
		t.Errorf("toggle fired %d times, want 1: %s", n, got)
	}
}

// Delivery clears the pending state, so a later change queues a new event.
func TestToggleAfterDeliveryQueuesNew(t *testing.T) {
	got := runDisclosure(t, `<details id="d"><summary>S</summary>body</details>`, `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("toggle", e.oldState, "->", e.newState); });
		d.open = true;
		d.open = false;
		d.open = true;
	`, `
		document.getElementById("d").open = false;
	`)
	for _, frag := range []string{"log: toggle closed -> open", "log: toggle open -> closed"} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if n := strings.Count(got, "log: toggle"); n != 2 {
		t.Errorf("toggle fired %d times, want 2: %s", n, got)
	}
}

// The toggle event also fires when the open state changes through
// setAttribute / removeAttribute, not only through the IDL setter.
func TestDetailsToggleViaAttribute(t *testing.T) {
	got := runDisclosure(t, `<details id="d"><summary>S</summary>body</details>`, `
		var d = document.getElementById("d");
		var n = 0;
		d.addEventListener("toggle", function () { n++; console.log("toggled", n, d.open); });
		d.setAttribute("open", "");
		d.setAttribute("open", ""); // no change, no event
		d.removeAttribute("open");
		console.log("done", n);
	`)
	// The changes coalesce into one event delivered after the script,
	// seeing the final (closed) state.
	for _, frag := range []string{"log: done 0", "log: toggled 1 false"} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if c := strings.Count(got, "log: toggled"); c != 1 {
		t.Errorf("toggle fired %d times, want 1: %s", c, got)
	}
}

func TestDialogAPI(t *testing.T) {
	got := runDisclosure(t, `<dialog id="m"><p>hi</p></dialog>`, `
		var m = document.getElementById("m");
		m.addEventListener("close", function () { console.log("closed", m.returnValue, m.open); });
		console.log("initial", m.open, JSON.stringify(m.returnValue));
		m.show();
		console.log("show", m.open, m.hasAttribute("open"));
		m.close();
		console.log("close-noarg", m.open, JSON.stringify(m.returnValue));
		m.showModal();
		console.log("modal", m.open);
		m.close("x");
		console.log("close-arg", m.open, m.returnValue);
		m.close("ignored"); // already closed: no event, value kept
		console.log("final", m.returnValue);
	`)
	for _, frag := range []string{
		`log: initial false ""`,
		"log: show true true",
		`log: close-noarg false ""`,
		"log: modal true",
		"log: close-arg false x",
		"log: final x",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if n := strings.Count(got, "log: closed"); n != 2 {
		t.Errorf("close fired %d times, want 2: %s", n, got)
	}
	if !strings.Contains(got, "log: closed x false") {
		t.Errorf("missing close event with returnValue: %s", got)
	}
}

// The toggle event carries oldState / newState, for changes through
// the property and through setAttribute alike.
func TestToggleEventStates(t *testing.T) {
	got := runDisclosure(t, `<details id="d"><summary>S</summary>body</details>`, `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("toggle", e.oldState, "->", e.newState); });
		d.open = true;
		d.setAttribute("open", ""); // no change, no event
	`, `
		var d = document.getElementById("d");
		d.removeAttribute("open");
		d.open = false; // no change, no event
	`)
	// The two real changes are in separate jobs with a delivery between
	// them, so they are not coalesced.
	for _, frag := range []string{"log: toggle closed -> open", "log: toggle open -> closed"} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if n := strings.Count(got, "log: toggle"); n != 2 {
		t.Errorf("toggle fired %d times, want 2: %s", n, got)
	}
}

// The dialog state machine follows the spec: showModal on an open
// dialog and show on a modal dialog throw InvalidStateError, while
// show on an open non-modal dialog is a no-op.
func TestDialogModalStateErrors(t *testing.T) {
	got := runDisclosure(t, `<dialog id="m"><p>hi</p></dialog>`, `
		var m = document.getElementById("m");
		function attempt(label, fn) {
			try { fn(); console.log(label, "ok", m.open); }
			catch (e) { console.log(label, "threw", e.name); }
		}
		m.show();
		attempt("show-open", function () { m.show(); });
		attempt("modal-open", function () { m.showModal(); });
		m.close();
		m.showModal();
		attempt("modal-again", function () { m.showModal(); });
		attempt("show-modal", function () { m.show(); });
		m.close();
		attempt("modal-after-close", function () { m.showModal(); });
		m.close();
	`)
	for _, frag := range []string{
		"log: show-open ok true",
		"log: modal-open threw InvalidStateError",
		"log: modal-again threw InvalidStateError",
		"log: show-modal threw InvalidStateError",
		"log: modal-after-close ok true",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
}

// DispatchToggle (the host path used for viewer summary clicks) fires
// a toggle event with the states derived from the pre-change state.
func TestDispatchToggleFromHost(t *testing.T) {
	logs := &syncLog{}
	doc := parseDoc(t, `<details id="d"><summary>S</summary>body</details>`)
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("host-toggle", e.oldState, "->", e.newState); });
	`}})
	s.sync(func() {})
	// Find the details node in the document the session wraps.
	var target *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n == nil || target != nil {
			return
		}
		if !n.IsText() && n.Tag == "details" {
			target = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	if target == nil {
		t.Fatal("details node not found")
	}
	target.Attr["open"] = ""
	s.dispatchToggle(target, false)
	s.sync(func() {})
	waitQuiescent(s)
	if got := logs.String(); !strings.Contains(got, "log: host-toggle closed -> open") {
		t.Errorf("logs = %s", got)
	}
}

// Two host toggles in quick succession coalesce: oldState comes from the
// first call, newState from the actual state at delivery.
func TestDispatchToggleFromHostCoalesces(t *testing.T) {
	logs := &syncLog{}
	doc := parseDoc(t, `<details id="d"><summary>S</summary>body</details>`)
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("host-toggle", e.oldState, "->", e.newState); });
	`}})
	s.sync(func() {})
	var target *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n == nil || target != nil {
			return
		}
		if !n.IsText() && n.Tag == "details" {
			target = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	if target == nil {
		t.Fatal("details node not found")
	}
	// Call dispatchToggle twice from one loop job: submit runs inline on the
	// loop goroutine, so both reach queueToggle with no delivery between.
	s.sync(func() {
		target.Attr["open"] = ""
		s.dispatchToggle(target, false)
		s.dispatchToggle(target, true)
	})
	waitQuiescent(s)
	got := logs.String()
	if !strings.Contains(got, "log: host-toggle closed -> open") {
		t.Errorf("logs = %s", got)
	}
	if n := strings.Count(got, "log: host-toggle"); n != 1 {
		t.Errorf("toggle fired %d times, want 1: %s", n, got)
	}
}
