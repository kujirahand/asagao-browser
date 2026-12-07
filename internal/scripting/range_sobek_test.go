//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func TestRangeValueAccessors(t *testing.T) {
	got := runDisclosure(t, `<input id="r" type="range" min="0" max="10" step="2">`, `
		var r = document.getElementById("r");
		console.log("default", r.value, r.valueAsNumber);
		r.value = "7";
		console.log("snapped", r.value, r.getAttribute("value"));
		r.value = "99";
		console.log("clamped", r.value);
		r.value = "junk";
		console.log("invalid", r.value);
		r.valueAsNumber = 3.9;
		console.log("number", r.value, r.valueAsNumber, typeof r.valueAsNumber);
		console.log("attrs", r.min, r.max, r.step);
	`)
	for _, frag := range []string{
		"log: default 6 6",
		"log: snapped 8 8",
		"log: clamped 10",
		"log: invalid 6",
		"log: number 4 4 number",
		"log: attrs 0 10 2",
	} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
}

func TestRangeAttributeDefaults(t *testing.T) {
	got := runDisclosure(t, `<input id="r" type="RANGE">`, `
		var r = document.getElementById("r");
		console.log("v", r.value, JSON.stringify(r.min), JSON.stringify(r.max), JSON.stringify(r.step));
	`)
	if !strings.Contains(got, `log: v 50 "" "" ""`) {
		t.Errorf("logs: %s", got)
	}
}

func TestRangeMembersOnlyOnRange(t *testing.T) {
	got := runDisclosure(t, `<input id="t" type="text" value="x">`, `
		var t = document.getElementById("t");
		console.log("text", typeof t.stepUp, t.valueAsNumber);
	`)
	if !strings.Contains(got, "log: text undefined undefined") {
		t.Errorf("logs: %s", got)
	}
}

func TestRangeSetFiresNoEvents(t *testing.T) {
	got := runDisclosure(t, `<input id="r" type="range">`, `
		var r = document.getElementById("r");
		["input", "change"].forEach(function (n) {
			r.addEventListener(n, function () { console.log("event", n); });
		});
		r.value = "10";
		r.valueAsNumber = 20;
		console.log("done", r.value);
	`)
	if strings.Contains(got, "log: event") {
		t.Errorf("setting value fired an event: %s", got)
	}
	if !strings.Contains(got, "log: done 20") {
		t.Errorf("logs: %s", got)
	}
}

func TestRangeStepUpDown(t *testing.T) {
	got := runDisclosure(t, `<input id="r" type="range" min="0" max="10" step="2" value="4">`, `
		var r = document.getElementById("r");
		["input", "change"].forEach(function (n) {
			r.addEventListener(n, function (e) { console.log("event", e.type, r.value); });
		});
		r.stepUp();
		r.stepDown(2);
		r.stepUp(100);
		r.stepUp(); // already at max: no change, no events
		console.log("end", r.value);
	`)
	want := []string{
		"log: event input 6",
		"log: event change 6",
		"log: event input 2",
		"log: event change 2",
		"log: event input 10",
		"log: event change 10",
		"log: end 10",
	}
	last := -1
	for _, frag := range want {
		i := strings.Index(got, frag)
		if i < 0 || i < last {
			t.Fatalf("%q missing or out of order in logs: %s", frag, got)
		}
		last = i
	}
	if n := strings.Count(got, "log: event"); n != 6 {
		t.Errorf("%d events fired, want 6: %s", n, got)
	}
}

func TestRangeStepAnyUsesOne(t *testing.T) {
	got := runDisclosure(t, `<input id="r" type="range" step="any" value="10.5">`, `
		var r = document.getElementById("r");
		r.stepUp();
		console.log("up", r.value);
		r.stepDown(3);
		console.log("down", r.value);
	`)
	for _, frag := range []string{"log: up 11.5", "log: down 8.5"} {
		if !strings.Contains(got, frag) {
			t.Errorf("missing %q in logs: %s", frag, got)
		}
	}
}

func TestRangeEventBubblesToParent(t *testing.T) {
	got := runDisclosure(t, `<div id="d"><input id="r" type="range" value="1"></div>`, `
		document.getElementById("d").addEventListener("input", function (e) {
			console.log("bubbled", e.target.id, e.target.value);
		});
		document.getElementById("r").stepUp();
	`)
	if !strings.Contains(got, "log: bubbled r 2") {
		t.Errorf("logs: %s", got)
	}
}

// Session.DispatchEvent reaches listeners the way the viewer drives them.
func TestDispatchEvent(t *testing.T) {
	logs := &syncLog{}
	doc := parseDoc(t, `<input id="r" type="range" value="3">`)
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		document.getElementById("r").addEventListener("input", function (e) {
			console.log("input", e.target.value);
			e.preventDefault();
		});
	`}})
	r := doc.Body.Children[0]
	ran, prevented := s.dispatchEvent("input", r)
	if !ran || !prevented {
		t.Errorf("dispatchEvent = %v, %v; want true, true", ran, prevented)
	}
	if ran, _ := s.dispatchEvent("change", r); ran {
		t.Error("a change event ran a listener that was not registered")
	}
	if !strings.Contains(logs.String(), "log: input 3") {
		t.Errorf("logs: %s", logs.String())
	}
}

// The step count is a WebIDL long: fractions truncate toward zero, so
// stepUp(0.5) changes nothing and fires nothing, and stepUp(2.9) moves
// two steps.
func TestRangeStepFractionalCount(t *testing.T) {
	got := runDisclosure(t, `<input id="r" type="range" min="0" max="10" step="2" value="4">`, `
		var r = document.getElementById("r");
		["input", "change"].forEach(function (n) {
			r.addEventListener(n, function (e) { console.log("event", e.type, r.value); });
		});
		r.stepUp(0.5);
		console.log("after fraction", r.value);
		r.stepUp(2.9);
		console.log("end", r.value);
	`)
	want := []string{
		"log: after fraction 4",
		"log: event input 8",
		"log: event change 8",
		"log: end 8",
	}
	last := -1
	for _, frag := range want {
		i := strings.Index(got, frag)
		if i < 0 || i < last {
			t.Fatalf("%q missing or out of order in logs: %s", frag, got)
		}
		last = i
	}
	if n := strings.Count(got, "log: event"); n != 2 {
		t.Errorf("%d events fired, want 2: %s", n, got)
	}
}
