//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

func runConsole(t *testing.T, src string) string {
	t.Helper()
	ts := newTestSessionURL(t, "https://example.com/", `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: src}})
	return ts.logs.String()
}

func TestConsoleStandardMethodsAreFunctions(t *testing.T) {
	got := runConsole(t, `
		var names = ["log","info","warn","error","debug","trace","dir","dirxml","table","assert","count","countReset","time","timeEnd","timeLog","group","groupCollapsed","groupEnd","clear","profile","profileEnd"];
		var bad = names.filter(function (n) { return typeof console[n] !== "function"; });
		console.log("bad=" + bad.join(","));
	`)
	if got != "log: bad=" {
		t.Errorf("logs = %q, want all methods to be functions", got)
	}
}

func TestConsoleDebugBind(t *testing.T) {
	got := runConsole(t, `
		var d = console.debug.bind(console);
		d("x");
		console.group("g"); console.groupEnd(); console.clear(); console.profile(); console.profileEnd();
	`)
	if !strings.Contains(got, "debug: x") {
		t.Errorf("logs = %q, want a debug entry", got)
	}
}

func TestConsoleAssert(t *testing.T) {
	got := runConsole(t, `console.assert(true, "ok"); console.assert(false, "boom");`)
	if got != "error: Assertion failed: boom" {
		t.Errorf("logs = %q", got)
	}
}

func TestConsoleCount(t *testing.T) {
	got := runConsole(t, `console.count("a"); console.count("a"); console.countReset("a"); console.count("a"); console.count();`)
	want := "log: a: 1|log: a: 2|log: a: 1|log: default: 1"
	if got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

func TestConsoleCountResetMissing(t *testing.T) {
	got := runConsole(t, `console.countReset("missing");`)
	if got != "warn: Count for 'missing' does not exist" {
		t.Errorf("logs = %q, want a warning for a missing counter", got)
	}
}

func TestConsoleAssertNoMessage(t *testing.T) {
	got := runConsole(t, `console.assert(false);`)
	if got != "error: Assertion failed" {
		t.Errorf("logs = %q", got)
	}
}

func TestConsoleTimeLogAndDuplicate(t *testing.T) {
	got := runConsole(t, `console.time("t"); console.time("t"); console.timeLog("t", "mark"); console.timeEnd("t");`)
	if !strings.Contains(got, "warn: Timer 't' already exists") {
		t.Errorf("logs = %q, want a warning for a duplicate timer", got)
	}
	if !strings.Contains(got, "log: t: ") || !strings.Contains(got, "ms mark") {
		t.Errorf("logs = %q, want a timeLog line with the extra message", got)
	}
}

// TestParsedCommentsVisibleToScripts checks that comments kept by the
// parser reach scripts as comment nodes (nodeType 8, data, sibling
// traversal), which React hydration relies on to claim Suspense
// boundary markers (Issue #569).
func TestParsedCommentsVisibleToScripts(t *testing.T) {
	ts := newTestSessionURL(t, "https://example.com/",
		`<html><body><div id="d"><!--$--><p>x</p><!--/$--></div></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var d = document.getElementById("d");
		var out = [];
		for (var i = 0; i < d.childNodes.length; i++) {
			var n = d.childNodes[i];
			out.push(n.nodeType + ":" + (n.nodeType === 8 ? n.data : n.nodeName));
		}
		var first = d.firstChild;
		console.log(out.join(",") + " next=" + first.nextSibling.nodeName + " prev=" + d.lastChild.previousSibling.nodeName);
	`}})
	got := ts.logs.String()
	want := "log: 8:$,1:P,8:/$ next=P prev=P"
	if got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

func TestConsoleTime(t *testing.T) {
	got := runConsole(t, `console.time("t"); console.timeEnd("t"); console.timeEnd("t"); console.timeEnd("nope");`)
	if !strings.HasPrefix(got, "log: t: ") || !strings.Contains(got, "ms") {
		t.Errorf("logs = %q, want a timing line", got)
	}
	if !strings.Contains(got, "warn: Timer 'nope' does not exist") {
		t.Errorf("logs = %q, want a warning for a missing timer", got)
	}
	if strings.Count(got, "Timer 't' does not exist") != 1 {
		t.Errorf("logs = %q, timeEnd must delete the timer", got)
	}
}
