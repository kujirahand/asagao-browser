//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func runDisclosure(t *testing.T, html, src string) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, html), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: src}})
	s.sync(func() {})
	return logs.String()
}

func TestDetailsOpenProperty(t *testing.T) {
	got := runDisclosure(t, `<details id="d"><summary>S</summary>body</details>`, `
		var d = document.getElementById("d");
		d.addEventListener("toggle", function (e) { console.log("toggle", e.type, e.bubbles, d.open); });
		console.log("initial", d.open, d.hasAttribute("open"));
		d.open = true;
		console.log("after-set", d.open, d.hasAttribute("open"));
		d.open = true; // no change, no event
		d.open = false;
		console.log("after-clear", d.open, d.hasAttribute("open"));
	`)
	for _, frag := range []string{
		"log: initial false false",
		"log: after-set true true",
		"log: after-clear false false",
		"log: toggle toggle false true",
		"log: toggle toggle false false",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
	if n := strings.Count(got, "log: toggle toggle"); n != 2 {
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
	for _, frag := range []string{"log: toggled 1 true", "log: toggled 2 false", "log: done 2"} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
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
