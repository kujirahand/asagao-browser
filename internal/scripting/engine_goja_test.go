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
	e := &gojaEngine{timeLimit: 50 * time.Millisecond}
	start := time.Now()
	e.Run(emptyDoc(t), []Script{
		{Name: "loop", Source: `while (true) {}`},
		{Name: "never", Source: `console.log("ran")`},
	}, log)
	if time.Since(start) > 3*time.Second {
		t.Errorf("Run took %v", time.Since(start))
	}
	if len(*out) != 1 || !strings.HasPrefix((*out)[0], "error: loop: ") {
		t.Errorf("log = %v, want a single timeout error", *out)
	}
}

func TestRunMemoryLimit(t *testing.T) {
	e := &gojaEngine{timeLimit: 30 * time.Second, memLimit: 8 << 20}
	var logs []string
	e.Run(emptyDoc(t), []Script{{Name: "alloc", Source: `const a = []; for (;;) { a.push("x".repeat(100000)); }`}},
		func(level, text string) { logs = append(logs, level+": "+text) })
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "memory limit exceeded") {
		t.Errorf("logs = %q, want a memory limit report", joined)
	}
}
