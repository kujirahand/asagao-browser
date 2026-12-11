//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #776: async generators run natively. A classic script that
// defines and consumes one must yield its real values, and the
// following script must run too.
func TestAsyncGenClassicRunsRealValues(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "gen.js", Source: `
			async function* gen(){ yield 1; yield await Promise.resolve(2); }
			(async function(){
				for await (var v of gen()) { console.log("value", v); }
				console.log("forawait-done");
			})();
		`},
		{Name: "next.js", Source: `console.log("second-ran")`},
	}, log)
	joined := strings.Join(*out, "\n")
	for _, want := range []string{"value 1", "value 2", "forawait-done", "second-ran"} {
		if !strings.Contains(joined, want) {
			t.Errorf("log missing %q: %v", want, *out)
		}
	}
	if strings.Contains(joined, "not supported") {
		t.Errorf("async generator error in the log: %v", *out)
	}
}

// Early termination: calling .return() on the iterator must run the
// generator's finally block and report done (the native runtime's
// AsyncGenerator.prototype return path, not just for await draining).
func TestAsyncGenReturnRunsFinally(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "ret.js", Source: `
			async function* gen(){ try { yield 1; yield 2; } finally { console.log("finally-ran"); } }
			(async function(){
				var it = gen();
				var first = await it.next();
				console.log("first", first.value, first.done);
				var ret = await it.return("bye");
				console.log("ret", ret.value, ret.done);
				var after = await it.next();
				console.log("after", after.done);
			})();
		`},
	}, log)
	joined := strings.Join(*out, "\n")
	for _, want := range []string{"first 1 false", "finally-ran", "ret bye true", "after true"} {
		if !strings.Contains(joined, want) {
			t.Errorf("log missing %q: %v", want, *out)
		}
	}
}

// yield* delegation to another async generator keeps the order.
func TestAsyncGenYieldStarAndAwait(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "ystar.js", Source: `
			async function* inner(){ yield "a"; yield await Promise.resolve("b"); }
			async function* outer(){ yield "start"; yield* inner(); yield "end"; }
			(async function(){
				var seen = [];
				for await (var v of outer()) { seen.push(v); }
				console.log("seq", seen.join(","));
			})();
		`},
	}, log)
	joined := strings.Join(*out, "\n")
	if !strings.Contains(joined, "seq start,a,b,end") {
		t.Errorf("yield* order wrong: %v", *out)
	}
}

// Object shorthand async generator methods work too.
func TestAsyncGenShorthandMethodRuns(t *testing.T) {
	log, out := collectLog()
	New().Run(emptyDoc(t), []Script{
		{Name: "short.js", Source: `
			var o = { async *m(){ yield 1; yield 2; } };
			(async function(){
				for await (var v of o.m()) { console.log("short", v); }
				console.log("short-done");
			})();
		`},
		{Name: "next.js", Source: `console.log("next-ran")`},
	}, log)
	joined := strings.Join(*out, "\n")
	for _, want := range []string{"short 1", "short 2", "short-done", "next-ran"} {
		if !strings.Contains(joined, want) {
			t.Errorf("log missing %q: %v", want, *out)
		}
	}
	if strings.Contains(joined, "not supported") {
		t.Errorf("async generator error in the log: %v", *out)
	}
}

// An entry module that defines and consumes an async generator.
func TestAsyncGenModuleEntryRunsRealValues(t *testing.T) {
	srv := newModuleServer(map[string]string{})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `
			export async function* mgen(){ yield 1; }
			(async function(){
				for await (var v of mgen()) { console.log("mv", v); }
				console.log("module-done");
			})();
		`},
		{Name: "inline", Source: `console.log("after-module")`},
	})
	got := logs.String()
	for _, want := range []string{"mv 1", "module-done", "after-module"} {
		if !strings.Contains(got, want) {
			t.Errorf("log missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "not supported") {
		t.Errorf("async generator error in the log: %s", got)
	}
}

// An async generator in a statically imported module runs for real.
func TestAsyncGenModuleDependencyRunsRealValues(t *testing.T) {
	srv := newModuleServer(map[string]string{
		"/agen.js": `export async function* agen(){ yield 7; } export const marker = "M";`,
	})
	s, logs := fetchSession(t, srv.client(), `<p>x</p>`)
	s.run([]Script{
		{Name: "inline", module: true, Source: `
			import {agen, marker} from "/agen.js";
			console.log("entry", marker);
			(async function(){
				for await (var v of agen()) { console.log("dv", v); }
			})();
		`},
		{Name: "inline", Source: `console.log("after-module")`},
	})
	got := logs.String()
	for _, want := range []string{"entry M", "dv 7", "after-module"} {
		if !strings.Contains(got, want) {
			t.Errorf("log missing %q: %s", want, got)
		}
	}
	if strings.Contains(got, "not supported") {
		t.Errorf("async generator error in the log: %s", got)
	}
	if n := srv.count("/agen.js"); n != 1 {
		t.Errorf("agen.js fetched %d times, want 1", n)
	}
}

// Ordinary async functions run, and a genuine syntax error is
// reported as-is without affecting the following script.
func TestAsyncGenOrdinaryScriptsAndErrorsUnaffected(t *testing.T) {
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
		t.Errorf("syntax error not reported as-is: %v", *out)
	}
	if !strings.Contains(joined, "last-ran") {
		t.Errorf("later script did not run: %v", *out)
	}
}
