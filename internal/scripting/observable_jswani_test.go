//go:build asagao_js

package scripting

import (
	"net/url"
	"testing"
)

// runObservable runs code and returns the log lines.
func runObservable(t *testing.T, code string) []string {
	t.Helper()
	log, out := collectLog()
	u, _ := url.Parse("https://example.com/page.html")
	s := NewSession(parseDoc(t, `<div id="a"></div>`), u, nil, log)
	defer s.Close()
	s.Run([]Script{{Name: "inline", Source: code}})
	return *out
}

// Issue #1011: the WPT dom/observable suites cover the API in detail
// (internal/wpttest); these tests cover the basics in the normal test
// run, and what WPT does not reach.
func TestObservableBasics(t *testing.T) {
	wantLines(t, runObservable(t, `
var o = new Observable(function(s) {
  s.addTeardown(function() { console.log("teardown"); });
  s.next(1); s.next(2); s.next(3); s.complete();
});
o.filter(v => v !== 2).map(v => v * 10).subscribe({
  next: v => console.log("next", v), complete: () => console.log("complete") });
o.toArray().then(a => console.log("array", a.join()));
o.reduce((a, b) => a + b).then(v => console.log("sum", v));
Observable.from([5, 6]).first().then(v => console.log("first", v));
var el = document.getElementById("a");
el.when("ping").take(1).subscribe(e => console.log("event", e.type, e.target.id));
el.dispatchEvent(new Event("ping"));
el.dispatchEvent(new Event("ping"));
console.log(String(o), typeof when, AbortSignal.abort() instanceof EventTarget);
`),
		"log: next 10", "log: next 30", "log: teardown", "log: complete",
		"log: teardown", "log: teardown",
		"log: event ping a",
		"log: [object Observable] function true",
		"log: array 1,2,3", "log: sum 6", "log: first 5")
}

func TestObservableArgumentErrors(t *testing.T) {
	wantLines(t, runObservable(t, `
function name(f) { try { f(); return "no error"; } catch (e) { return e.name; } }
var o = new Observable(function() {});
console.log(name(() => new Observable()), name(() => Observable(function() {})), name(() => new Subscriber()));
console.log(name(() => o.subscribe(1)), name(() => o.subscribe({next: 1})), name(() => o.subscribe({}, {signal: {}})));
console.log(name(() => o.map()), name(() => o.take()), name(() => Observable.prototype.map.call({}, x => x)));
console.log(name(() => EventTarget.prototype.when.call({}, "x")), name(() => document.when()));
Promise.allSettled([o.every(), o.toArray({signal: 1}), Observable.prototype.first.call({})])
  .then(r => console.log(r.map(x => x.status + ":" + x.reason.name).join(" ")));
`),
		"log: TypeError TypeError TypeError",
		"log: TypeError TypeError TypeError",
		"log: TypeError TypeError TypeError",
		"log: TypeError TypeError",
		"log: rejected:TypeError rejected:TypeError rejected:TypeError")
}

// Scripts that replace built-ins or the public Subscriber methods do
// not get between the operators and their source.
func TestObservableSurvivesPatchedBuiltins(t *testing.T) {
	wantLines(t, runObservable(t, `
var bad = function() { throw new Error("patched"); };
Subscriber.prototype.next = Subscriber.prototype.complete = bad;
Array.prototype.push = Array.prototype.slice = Function.prototype.call = bad;
Observable.from = Observable.prototype.subscribe = bad;
document.when("x").map(e => e.type).flatMap(t => [t, t]).forEach(v => console.log(v));
document.dispatchEvent(new Event("x"));
`), "log: x", "log: x")
}

// The reported error names the script position, and never the local
// copy a fetched script runs from.
func TestObservableReportedErrorPosition(t *testing.T) {
	log, out := collectLog()
	u, _ := url.Parse("https://example.com/page.html")
	s := NewSession(parseDoc(t, `<p>x</p>`), u, nil, log)
	defer s.Close()
	s.Run([]Script{
		{Name: "inline", Source: `addEventListener("error", e => {
  e.preventDefault(); console.log("[" + e.filename + "]", e.lineno, e.colno > 0, e.error); });
new Observable(s => s.error("a")).subscribe();`},
		{Name: "/tmp/cache/1.js", Source: `new Observable(s => s.error("b")).subscribe();`},
	})
	wantLines(t, *out,
		"log: [https://example.com/page.html] 3 true a",
		"log: [] 1 true b")
}

// A dependent signal is aborted after the event of its source, and an
// Observable's subscriptions leave nothing behind on a long-lived
// signal once they are over.
func TestAbortSignalDependents(t *testing.T) {
	log, out := collectLog()
	s := newSessionBookmarks(emptyDoc(t), nil, nil, log, nil).(*jswaniSession)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
var ac = new AbortController(), log = [];
var any = AbortSignal.any([ac.signal]), anyAny = AbortSignal.any([any]);
any.addEventListener("abort", () => console.log("any", any.reason));
anyAny.addEventListener("abort", () => console.log("anyAny", anyAny.reason));
ac.signal.addEventListener("abort", () => console.log("source", any.aborted, anyAny.aborted));
ac.abort("why");
var long = new AbortController();
var src = new Observable(s => { s.next(1); s.complete(); });
for (var i = 0; i < 5; i++) {
  src.subscribe({}, {signal: long.signal});
  src.first({signal: long.signal}); src.last({signal: long.signal}); src.forEach(() => {}, {signal: long.signal});
  Observable.from([1, 2]).switchMap(() => [1]).subscribe({}, {signal: long.signal});
}
new Observable(() => {}).subscribe({}, {signal: AbortSignal.abort()});
console.log(AbortSignal.abort().reason instanceof DOMException);
`}})
	wantLines(t, *out, "log: source true true", "log: any why", "log: anyAny why", "log: true")
	var hooks, deps int
	s.submit(func() {
		st := abortSignalOf(s.vm.Get("long").ToObject(s.vm).Get("signal"))
		hooks, deps = len(st.goHooks), len(st.dependents)
	})
	if hooks != 0 || deps != 0 {
		t.Errorf("signal keeps %d hooks and %d dependents, want none", hooks, deps)
	}
}

// An operator that is done leaves the caller's own dependent signal
// linked to its sources.
func TestObservableKeepsCallerSignal(t *testing.T) {
	wantLines(t, runObservable(t, `
var ac = new AbortController(), any = AbortSignal.any([ac.signal]);
var src = new Observable(s => s.complete());
src.toArray({signal: any}); src.forEach(() => {}, {signal: any});
ac.abort();
console.log(any.aborted);
`), "log: true")
}

// A frame with its own document has its own realm: when() on its window
// makes an Observable there, and a signal of the parent ends a
// subscription in the frame.
func TestObservableAcrossFrames(t *testing.T) {
	logs := &syncLog{}
	fullyActiveSession(t, logs, t.TempDir(), `<body></body>`, `
window.ac = new AbortController();
window.seen = [];
var f = document.createElement("iframe");
f.onload = function() {
  var w = f.contentWindow;
  var o = EventTarget.prototype.when.call(w, "x");
  console.log("realm", o instanceof Observable, Object.getPrototypeOf(o) === w.Observable.prototype);
  window.push(1); window.ac.abort("stop"); window.push(2);
  console.log("seen", window.seen.join());
  f.remove();
  window.late();
  console.log("detached", window.seen.join());
};
f.srcdoc = "<script>var sub; new Observable(s => { sub = s; s.addTeardown(() => parent.seen.push('teardown ' + s.signal.reason)); })" +
  ".subscribe(v => parent.seen.push(v), {signal: parent.ac.signal}); parent.push = v => sub.next(v);" +
  "parent.late = () => new Observable(() => parent.seen.push('late')).subscribe();</scr" + "ipt>";
document.body.appendChild(f);
`)
	wantLogs(t, logs,
		"log: realm false true",
		"log: seen 1,teardown stop",
		"log: detached 1,teardown stop",
	)
}
