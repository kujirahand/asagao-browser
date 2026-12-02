//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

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
	New().Run([]Script{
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
	New().Run([]Script{
		{Name: "bad.js", Source: `throw new Error("boom")`},
		{Name: "good", Source: `console.log("after")`},
	}, log)
	if len(*out) != 2 || !strings.HasPrefix((*out)[0], "error: bad.js: ") ||
		!strings.Contains((*out)[0], "boom") || (*out)[1] != "log: after" {
		t.Errorf("log = %v", *out)
	}
}

func TestRunTimeLimit(t *testing.T) {
	log, out := collectLog()
	e := &gojaEngine{timeLimit: 50 * time.Millisecond}
	start := time.Now()
	e.Run([]Script{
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
