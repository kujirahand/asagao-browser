//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func parseDoc(t *testing.T, src string) *dom.Document {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func emptyDoc(t *testing.T) *dom.Document { return parseDoc(t, "<p>x</p>") }

func collectLog() (func(level, text string), *[]string) {
	var out []string
	return func(level, text string) { out = append(out, level+": "+text) }, &out
}

func TestEnabled(t *testing.T) {
	if !New().Enabled() {
		t.Error("Enabled() = false, want true")
	}
}

func TestRunOrderAndConsole(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "a", Source: `console.log("one", 1); var x = 2;`},
		{Name: "b", Source: `console.warn("two", x + 1); console.info("i"); console.error("e")`},
	}, log)
	want := []string{"log: one 1", "warn: two 3", "info: i", "error: e"}
	if strings.Join(*out, "|") != strings.Join(want, "|") {
		t.Errorf("log = %v, want %v", *out, want)
	}
}

func TestRunContinuesAfterException(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "bad.js", Source: `throw new Error("boom")`},
		{Name: "good", Source: `console.log("after")`},
	}, log)
	if len(*out) != 2 || !strings.HasPrefix((*out)[0], "error: bad.js: ") ||
		!strings.Contains((*out)[0], "boom") || (*out)[1] != "log: after" {
		t.Errorf("log = %v", *out)
	}
}

func TestExceptionIncludesStackTrace(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "app.js", Source: "function inner() { throw new Error('kaboom'); }\nfunction outer() { inner(); }\nouter();"},
	}, log)
	if len(*out) != 1 {
		t.Fatalf("log = %v, want 1 error", *out)
	}
	msg := (*out)[0]
	if !strings.Contains(msg, "kaboom") || !strings.Contains(msg, "inner") || !strings.Contains(msg, "outer") {
		t.Errorf("error log missing stack trace: %q", msg)
	}
}

func TestRunTimeLimit(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: 50 * time.Millisecond}
	start := time.Now()
	e.Run(emptyDoc(t), []Script{
		{Name: "loop", Source: `while (true) {}`},
		{Name: "next", Source: `console.log("ran")`},
	}, log)
	if time.Since(start) > 3*time.Second {
		t.Errorf("Run took %v", time.Since(start))
	}
	if len(*out) != 3 || !strings.Contains((*out)[0], "catchable interrupt") || !strings.HasPrefix((*out)[1], "error: loop: ") || (*out)[2] != "log: ran" {
		t.Errorf("log = %v, want the staged-delivery notice, a timeout error, then the next script's output", *out)
	}
}

func TestRunTimeLimitPerScript(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: 250 * time.Millisecond}
	busy := `{ const t = Date.now(); while (Date.now() - t < 150) {} }`
	e.Run(emptyDoc(t), []Script{
		{Name: "slow1", Source: busy},
		{Name: "slow2", Source: busy},
		{Name: "last", Source: `console.log("done")`},
	}, log)
	if len(*out) != 1 || (*out)[0] != "log: done" {
		t.Errorf("log = %v, want only the done log", *out)
	}
}

func TestRunTimeLimitStillFiresDOMContentLoaded(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: 50 * time.Millisecond}
	e.Run(emptyDoc(t), []Script{
		{Name: "loop", Source: `while (true) {}`},
		{Name: "listener", Source: `document.addEventListener("DOMContentLoaded", function() { console.log("dcl"); });`},
	}, log)
	if len(*out) != 3 || !strings.Contains((*out)[0], "catchable interrupt") || !strings.HasPrefix((*out)[1], "error: loop: ") || (*out)[2] != "log: dcl" {
		t.Errorf("log = %v, want the staged-delivery notice, a timeout error, then dcl", *out)
	}
}

func TestRunMicrotaskTimeLimitContinues(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: 50 * time.Millisecond}
	e.Run(emptyDoc(t), []Script{
		{Name: "mtloop", Source: `queueMicrotask(function() { while (true) {} });`},
		{Name: "listener", Source: `document.addEventListener("DOMContentLoaded", function() { console.log("dcl"); });`},
	}, log)
	joined := strings.Join(*out, "\n")
	if !strings.Contains(joined, "mtloop: script interrupted while draining microtasks") ||
		!strings.Contains(joined, "log: dcl") {
		t.Errorf("log = %v, want a microtask interrupt report then dcl", *out)
	}
}

func TestRunMicrotaskMemoryLimitStops(t *testing.T) {
	log, out := collectLog()
	e := &jswaniEngine{timeLimit: 30 * time.Second, memLimit: 8 << 20}
	e.Run(emptyDoc(t), []Script{
		{Name: "mtalloc", Source: `globalThis.keep = []; queueMicrotask(function() { for (;;) { globalThis.keep.push("x".repeat(100000)); } });`},
		{Name: "never", Source: `console.log("ran")`},
	}, log)
	joined := strings.Join(*out, "\n")
	if !strings.Contains(joined, "memory limit exceeded") ||
		!strings.Contains(joined, "(remaining scripts skipped)") {
		t.Errorf("log = %v, want a memory limit report that stops the load", *out)
	}
	if strings.Contains(joined, "log: ran") {
		t.Errorf("log = %v, the later script must not run", *out)
	}
}

func TestRunMemoryLimit(t *testing.T) {
	e := &jswaniEngine{timeLimit: 30 * time.Second, memLimit: 8 << 20}
	var logs []string
	e.Run(emptyDoc(t), []Script{{Name: "alloc", Source: `const a = []; for (;;) { a.push("x".repeat(100000)); }`}},
		func(level, text string) { logs = append(logs, level+": "+text) })
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "memory limit exceeded") {
		t.Errorf("logs = %q, want a memory limit report", joined)
	}
}
