//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #396: a classic script containing an async generator must
// run to completion via the fallback (the generator becomes an empty
// async iterator), and the following script must run too. Without
// the fallback Jswani rejects the whole script at compile time.
func TestAsyncGenClassicFallbackRunsWholeScriptAndNextScript(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "gen.js", Source: `
			async function* gen(){ yield 1; yield 2; }
			console.log("after-def", typeof gen().next);
			(async function(){
				for await (var v of gen()) { console.log("value", v); }
				console.log("forawait-done");
			})();
		`},
		{Name: "next.js", Source: `console.log("second-ran")`},
	}, log)
	joined := strings.Join(*out, "\n")
	for _, want := range []string{"after-def function", "forawait-done", "second-ran"} {
		if !strings.Contains(joined, want) {
			t.Errorf("log missing %q: %v", want, *out)
		}
	}
	if strings.Contains(joined, "Async generators are not supported") {
		t.Errorf("async generator error leaked to the log: %v", *out)
	}
	if strings.Contains(joined, "value") {
		t.Errorf("stub yielded a value, want an empty iteration: %v", *out)
	}
}

// Issue #396: an entry module that itself contains an async
// generator must link and evaluate via the fallback, and a later
// classic script must still run.
func TestAsyncGenModuleEntryFallbackRuns(t *testing.T) {
	srv := newModuleServer(map[string]string{})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `
			export async function* mgen(){ yield 1; }
			console.log("module-ran", typeof mgen().next);
		`},
		{Name: "inline", Source: `console.log("after-module")`},
	})
	got := logs.String()
	if !strings.Contains(got, "module-ran function") {
		t.Errorf("entry module did not run: %s", got)
	}
	if !strings.Contains(got, "after-module") {
		t.Errorf("later classic script did not run: %s", got)
	}
	if strings.Contains(got, "Async generators are not supported") {
		t.Errorf("async generator error leaked to the log: %s", got)
	}
}

// Issue #396: an async generator in a statically imported module
// must not kill the entry module either (the link retry rewrites
// the stored sources of the whole graph).
func TestAsyncGenModuleDependencyFallbackRuns(t *testing.T) {
	srv := newModuleServer(map[string]string{
		"/agen.js": `export async function* agen(){ yield 1; } export const marker = "M"; console.log("agen-module-ran");`,
	})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `
			import {agen, marker} from "/agen.js";
			console.log("entry", marker, typeof agen().next);
		`},
		{Name: "inline", Source: `console.log("after-module")`},
	})
	got := logs.String()
	if !strings.Contains(got, "agen-module-ran") {
		t.Errorf("dependency module did not run: %s", got)
	}
	if !strings.Contains(got, "entry M function") {
		t.Errorf("entry module did not run: %s", got)
	}
	if !strings.Contains(got, "after-module") {
		t.Errorf("later classic script did not run: %s", got)
	}
	if strings.Contains(got, "Async generators are not supported") {
		t.Errorf("async generator error leaked to the log: %s", got)
	}
	if n := srv.count("/agen.js"); n != 1 {
		t.Errorf("agen.js fetched %d times, want 1 (link retry must reuse the stored source)", n)
	}
}

// The fallback must not touch ordinary scripts: a script without
// async generators runs as before, and a different syntax error is
// reported as-is (not rewritten away).
func TestAsyncGenFallbackLeavesOrdinaryScriptsAlone(t *testing.T) {
	if rw := rewriteAsyncGenerators(`async function f(){ return 1; } function* g(){ yield 1; }`); rw.Count != 0 {
		t.Errorf("ordinary script rewritten, count = %d", rw.Count)
	}
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "plain.js", Source: `async function f(){ return 7; } f().then(function(v){ console.log("plain", v); });`},
		{Name: "bad.js", Source: `var x = ;`},
		{Name: "last.js", Source: `console.log("last-ran")`},
	}, log)
	joined := strings.Join(*out, "\n")
	if !strings.Contains(joined, "plain 7") {
		t.Errorf("ordinary async function did not run: %v", *out)
	}
	if !strings.Contains(joined, "bad.js") || !strings.Contains(joined, "SyntaxError") {
		t.Errorf("unrelated syntax error not reported as-is: %v", *out)
	}
	if !strings.Contains(joined, "last-ran") {
		t.Errorf("later script did not run: %v", *out)
	}
}

// Known limitation: object shorthand async generator methods are
// not rewritten, so they keep failing — with the original error,
// and only that script is affected.
func TestAsyncGenShorthandStillErrorsAndIsIsolated(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "short.js", Source: `var o = { async *m(){ yield 1; } }; console.log("must-not-run");`},
		{Name: "next.js", Source: `console.log("next-ran")`},
	}, log)
	joined := strings.Join(*out, "\n")
	if !strings.Contains(joined, "Async generators are not supported") {
		t.Errorf("shorthand error not reported: %v", *out)
	}
	if strings.Contains(joined, "must-not-run") {
		t.Errorf("shorthand script ran despite the error: %v", *out)
	}
	if !strings.Contains(joined, "next-ran") {
		t.Errorf("later script did not run: %v", *out)
	}
}
