//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// document.readyState follows loading -> interactive (just before
// DOMContentLoaded) -> complete (just before load). Wikipedia's Vector
// skin checks it from a script loaded after DOMContentLoaded
// (Issue #518).

func TestReadyStateLifecycle(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: time.Second}
	e.Run(emptyDoc(t), []Script{{Name: "main", Source: `
console.log("script=" + document.readyState);
document.addEventListener("DOMContentLoaded", function() { console.log("dcl=" + document.readyState); });
window.addEventListener("load", function() { console.log("load=" + document.readyState); });
`}}, log)
	got := strings.Join(*out, ",")
	want := "log: script=loading,log: dcl=interactive,log: load=complete"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestReadyStateChangeEvents(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: time.Second}
	e.Run(emptyDoc(t), []Script{{Name: "main", Source: `
document.addEventListener("readystatechange", function() { console.log("rsc=" + document.readyState); });
`}}, log)
	got := strings.Join(*out, ",")
	want := "log: rsc=interactive,log: rsc=complete"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestReadyStateAfterRun(t *testing.T) {
	log, _ := collectLog()
	s := NewSession(parseDoc(t, "<p>x</p>"), nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`document.readyState`, "test")
	if err != nil || got != "complete" {
		t.Errorf("readyState after run = %q, %v; want complete", got, err)
	}
}

func TestReadyStateDetachedIsComplete(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: time.Second}
	e.Run(emptyDoc(t), []Script{{Name: "main", Source: `
console.log("main=" + document.readyState);
console.log("detached=" + document.implementation.createHTMLDocument("").readyState);
`}}, log)
	if len(*out) != 2 || (*out)[0] != "log: main=loading" || (*out)[1] != "log: detached=complete" {
		t.Errorf("log = %v, want main loading and detached complete", *out)
	}
}

func TestReadyStateReadOnly(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: time.Second}
	e.Run(emptyDoc(t), []Script{{Name: "main", Source: `
document.readyState = "complete";
console.log("after=" + document.readyState);
`}}, log)
	if len(*out) != 1 || (*out)[0] != "log: after=loading" {
		t.Errorf("log = %v, want the assignment ignored", *out)
	}
}
