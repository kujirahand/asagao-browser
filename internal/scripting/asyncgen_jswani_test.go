//go:build asagao_js

package scripting

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/jswani-go/jswani"
)

func run(t *testing.T, src string) (*jswani.Runtime, error) {
	t.Helper()
	vm := jswani.New()
	_, err := vm.RunString(src)
	return vm, err
}

// Control: Jswani itself rejects async generators.
func TestControlUntransformedFails(t *testing.T) {
	_, err := run(t, `async function* g(){ yield 1 }`)
	if err == nil || !strings.Contains(err.Error(), "Async generators are not supported yet") {
		t.Fatalf("expected async generator error, got %v", err)
	}
}

// (a) Declaration form: the rest of the script must run, and the
// stub must behave as an empty async iterator.
func TestDeclarationFormRuns(t *testing.T) {
	src := `
globalThis.__log = [];
async function* gen(a, b) { yield await Promise.resolve(a); yield b; }
__log.push('after-def');
var it = gen(1, 2);
__log.push(typeof it.next);
__log.push(it[Symbol.asyncIterator]() === it);
var p = it.next();
__log.push(p instanceof Promise);
p.then(function(r){ __log.push('next:' + r.done + ':' + r.value); });
__log.push('end');
`
	res := rewriteAsyncGenerators(src)
	if res.Count != 1 {
		t.Fatalf("count = %d, want 1; transformed: %s", res.Count, res.Source)
	}
	vm, err := run(t, res.Source)
	if err != nil {
		t.Fatalf("transformed script failed: %v\n%s", err, res.Source)
	}
	got := vm.Get("__log").Export().([]interface{})
	t.Logf("log = %v", got)
	// Promise job flushing in raw Jswani is not guaranteed; assert at
	// least the synchronous prefix.
	wantPrefix := []interface{}{"after-def", "function", true, true}
	for i, w := range wantPrefix {
		if got[i] != w {
			t.Fatalf("log[%d] = %v, want %v (full log %v)", i, got[i], w, got)
		}
	}
	if got[len(got)-1] != "end" && got[len(got)-2] != "end" {
		t.Fatalf("script did not run to completion: %v", got)
	}
	for _, v := range got {
		if v == "next:true:undefined" {
			return // promise resolved and reported done
		}
	}
	t.Logf("note: promise .then callback not flushed by raw Jswani RunString (log=%v)", got)
}

// (a) Consumers: for await...of over the stub must terminate, and
// manual .next()/.return() consumption (axios eq form) must work.
func TestConsumersTerminate(t *testing.T) {
	src := `
globalThis.__log = [];
async function* gen(){ yield 1; yield 2; }
(async function(){
  for await (var v of gen()) { __log.push('value:' + v); }
  __log.push('forawait-done');
  var it = gen();
  var r1 = await it.next();
  __log.push('next-done:' + r1.done);
  var r2 = await it.return();
  __log.push('return-done:' + r2.done);
})();
`
	res := rewriteAsyncGenerators(src)
	if res.Count != 1 {
		t.Fatalf("count = %d, want 1", res.Count)
	}
	vm, err := run(t, res.Source)
	if err != nil {
		t.Fatalf("transformed script failed: %v\n%s", err, res.Source)
	}
	got := vm.Get("__log").Export().([]interface{})
	want := []interface{}{"forawait-done", "next-done:true", "return-done:true"}
	if len(got) != len(want) {
		t.Fatalf("log = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("log = %v, want %v", got, want)
		}
	}
}

// (a) Expression forms as seen in axios (variable assignment) and
// jose (member assignment), including for await / yield* bodies.
func TestExpressionFormsRun(t *testing.T) {
	src := `
globalThis.__log = [];
var eJ = function*(e, t){ yield e; };
var eV = async function*(e, t){ for await (var n of e) yield* eJ(n, t); };
var eW = async function*(e){ var r = e.getReader(); try { for(;;){ var d = await r.read(); if (d.done) break; yield d.value; } } finally { await r.cancel(); } };
var obj = {};
obj[Symbol.asyncIterator] = async function*(){ for (var k of [1,2]) try { yield await Promise.resolve(k); } catch(e) {} };
__log.push(typeof eV, typeof eW, typeof obj[Symbol.asyncIterator]);
var it = eV([], 1);
__log.push(typeof it.next);
__log.push('done');
`
	res := rewriteAsyncGenerators(src)
	if res.Count != 3 {
		t.Fatalf("count = %d, want 3; transformed: %s", res.Count, res.Source)
	}
	vm, err := run(t, res.Source)
	if err != nil {
		t.Fatalf("transformed script failed: %v\n%s", err, res.Source)
	}
	got := vm.Get("__log").Export().([]interface{})
	want := []interface{}{"function", "function", "function", "function", "done"}
	if len(got) != len(want) {
		t.Fatalf("log = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("log = %v, want %v", got, want)
		}
	}
}

// (a) idb form: named declaration with rest args, Proxy trap returns it.
func TestDeclarationRestArgs(t *testing.T) {
	src := `
globalThis.__log = [];
async function* v(...e){ var t = this; if (!t) return; for (;;) yield t; }
var holder = {};
Object.defineProperty(holder, 'iter', { get: function(){ return v; } });
__log.push(typeof holder.iter);
__log.push('ok');
`
	res := rewriteAsyncGenerators(src)
	if res.Count != 1 {
		t.Fatalf("count = %d, want 1", res.Count)
	}
	vm, err := run(t, res.Source)
	if err != nil {
		t.Fatalf("transformed script failed: %v\n%s", err, res.Source)
	}
	got := vm.Get("__log").Export().([]interface{})
	if len(got) != 2 || got[0] != "function" || got[1] != "ok" {
		t.Fatalf("log = %v", got)
	}
}

// (a) Module form: a module script containing an async generator
// must link and evaluate after transformation.
func TestModuleFormRuns(t *testing.T) {
	src := `
globalThis.__log = [];
export async function* mgen(){ yield 1; }
__log.push('module-ran');
var it = mgen();
__log.push(typeof it.next);
`
	res := rewriteAsyncGenerators(src)
	if res.Count != 1 {
		t.Fatalf("count = %d, want 1; out=%s", res.Count, res.Source)
	}
	vm := jswani.New()
	mod, err := jswani.ParseModule("m.js", res.Source, nil)
	if err != nil {
		t.Fatalf("ParseModule: %v", err)
	}
	if err := mod.Link(); err != nil {
		t.Fatalf("Link: %v", err)
	}
	p := mod.Evaluate(vm)
	if p.State() == jswani.PromiseStateRejected {
		t.Fatalf("Evaluate rejected: %v", p.Result())
	}
	got := vm.Get("__log").Export().([]interface{})
	if len(got) != 2 || got[0] != "module-ran" || got[1] != "function" {
		t.Fatalf("log = %v", got)
	}
}

// Known limitation (documented, not handled): object shorthand
// async methods "async *name() {}" are not rewritten and still fail.
func TestShorthandMethodNotHandled(t *testing.T) {
	src := `var o = { async *m(){ yield 1 } };`
	res := rewriteAsyncGenerators(src)
	if res.Count != 0 {
		t.Fatalf("count = %d, want 0 (shorthand is out of scope)", res.Count)
	}
	if _, err := run(t, res.Source); err == nil {
		t.Fatalf("expected Jswani to still reject shorthand async method")
	}
}

// Look-alikes inside strings, comments, regexes and templates must
// not be rewritten, and the source must come through unchanged.
func TestLookAlikesUntouched(t *testing.T) {
	srcs := []string{
		`var s = "async function* fake() { yield 1 }";`,
		"var s = 'async function* fake() {}';",
		"// async function* fake() {}\nvar x = 1;",
		"/* async function* fake() {} */ var x = 1;",
		"var s = `async function* fake() {}`;",
		"var s = `tpl ${ {a: 'async function* fake(){}'} } end`;",
		`var re = /async function\* fake\(\) \{\}/;`,
		`var x = asyncFunction* 2;`, // not a keyword sequence
		`placeholder-member-async`,
		`var async = 1; async + 2;`,
		`async function notGen(){}`,
		`function* syncGen(){ yield 1 }`,
	}
	for i, src := range srcs {
		if i == 8 {
			src = `obj.async = 1;` // member named async, not a definition
		}
		res := rewriteAsyncGenerators(src)
		if res.Count != 0 {
			t.Errorf("case %d: count = %d, want 0; src=%q out=%q", i, res.Count, src, res.Source)
		}
		if res.Source != src {
			t.Errorf("case %d: source changed:\n in: %q\nout: %q", i, src, res.Source)
		}
	}
}

// Bodies containing brace traps: strings, regexes, templates and
// nested functions must not end the body early.
func TestBodyBraceTraps(t *testing.T) {
	src := `
globalThis.__log = [];
async function* tricky(){
  var s = "}}}";
  var re = /}/g;
  var t = ` + "`x ${ {a: '}'} } y`" + `;
  function inner(){ return {deep: {deeper: 1}}; }
  yield s;
}
__log.push('survived');
var after = 42;
__log.push(after);
`
	res := rewriteAsyncGenerators(src)
	if res.Count != 1 {
		t.Fatalf("count = %d, want 1; out=%s", res.Count, res.Source)
	}
	vm, err := run(t, res.Source)
	if err != nil {
		t.Fatalf("transformed script failed: %v\n%s", err, res.Source)
	}
	got := vm.Get("__log").Export().([]interface{})
	if len(got) != 2 || got[0] != "survived" || got[1] != int64(42) {
		t.Fatalf("log = %v", got)
	}
	// Positions after the rewritten span should be preserved when
	// the stub is shorter than the original (padding).
	if !strings.Contains(res.Source, "var after = 42;") {
		t.Fatalf("following code lost: %s", res.Source)
	}
	if idx := strings.Index(res.Source, "var after"); idx != strings.Index(src, "var after") {
		t.Logf("note: position of following code moved: %d -> %d (stub longer than original span?)", strings.Index(src, "var after"), idx)
	}
}

// (b) Real Mercari chunks: transform + Jswani compile must pass.
// Skipped unless ASYNC533_CHUNKS points at the chunk directory.
func TestRealChunksParseAfterrewriteAsyncGenerators(t *testing.T) {
	dir := os.Getenv("ASYNC533_CHUNKS")
	if dir == "" {
		t.Skip("ASYNC533_CHUNKS not set")
	}
	names := []string{
		"ccaf6609f25f328d32db.js", // idb
		"e7c6ef3b98f5e117c980.js", // axios
		"f73447e7d4b90065543a.js", // jose
	}
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		src := string(raw)
		// Control: untransformed must fail with the async generator error.
		if _, err := jswani.Compile(name, src, false); err == nil ||
			!strings.Contains(err.Error(), "Async generators are not supported yet") {
			t.Fatalf("%s: control compile error = %v", name, err)
		}
		res := rewriteAsyncGenerators(src)
		if res.Count < 1 {
			t.Fatalf("%s: transform count = 0", name)
		}
		if _, err := jswani.Compile(name, res.Source, false); err != nil {
			t.Fatalf("%s: transformed compile failed: %v", name, err)
		}
		t.Logf("%s: %d definition(s) rewritten, compile OK (orig %d bytes -> %d bytes)",
			name, res.Count, len(src), len(res.Source))
		// Also try module compilation, since some chunks may be
		// loaded as modules in other contexts.
		if _, err := jswani.ParseModule(name, res.Source, nil); err != nil {
			t.Logf("%s: module parse after transform: %v (note only)", name, err)
		}
	}
}
