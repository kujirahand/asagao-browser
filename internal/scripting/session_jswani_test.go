//go:build asagao_js

package scripting

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// fakeClock is a clock the test advances by hand.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	when    time.Time
	c       chan time.Time
	stopped bool
	clk     *fakeClock
}

func (f *fakeTimer) C() <-chan time.Time { return f.c }

func (f *fakeTimer) Stop() {
	f.clk.mu.Lock()
	f.stopped = true
	f.clk.mu.Unlock()
}

func newFakeClock() *fakeClock { return &fakeClock{now: time.Unix(1000, 0)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer(d time.Duration) clockTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{when: c.now.Add(d), c: make(chan time.Time, 1), clk: c}
	if d <= 0 {
		t.c <- c.now
	} else {
		c.timers = append(c.timers, t)
	}
	return t
}

// Advance moves the clock forward and fires the timers that became due.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	keep := c.timers[:0]
	for _, t := range c.timers {
		if !t.when.After(c.now) {
			if !t.stopped {
				t.c <- c.now
			}
			continue
		}
		keep = append(keep, t)
	}
	c.timers = keep
}

// testSession is a session on a fake clock whose finished jobs are counted.
type testSession struct {
	*jswaniSession
	clk  *fakeClock
	logs *syncLog
	jobs chan struct{}
}

type syncLog struct {
	mu  sync.Mutex
	out []string
}

func (l *syncLog) add(level, text string) {
	l.mu.Lock()
	l.out = append(l.out, level+": "+text)
	l.mu.Unlock()
}

func (l *syncLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.out, "|")
}

func newTestSession(t *testing.T, html string) *testSession {
	t.Helper()
	logs := &syncLog{}
	clk := newFakeClock()
	s := startSession(parseDoc(t, html), nil, nil, logs.add, clk, 5*time.Second, defaultMemLimit)
	ts := &testSession{jswaniSession: s, clk: clk, logs: logs, jobs: make(chan struct{}, 100)}
	s.setOnJobDone(func() { ts.jobs <- struct{}{} })
	t.Cleanup(s.close)
	return ts
}

// waitJob waits for one finished job (the run itself counts as one).
func (ts *testSession) waitJob(t *testing.T) {
	t.Helper()
	select {
	case <-ts.jobs:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for a job")
	}
}

// noJob asserts no job finishes shortly.
func (ts *testSession) noJob(t *testing.T) {
	t.Helper()
	select {
	case <-ts.jobs:
		t.Fatal("a job ran, want none")
	case <-time.After(100 * time.Millisecond):
	}
}

func byID(doc *dom.Document, id string) *dom.Node {
	var found *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == id && found == nil {
			found = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	return found
}

func TestClickEventHandlers(t *testing.T) {
	ts := newTestSession(t, `<div id="parent" onclick="console.log('parent')"><button id="b" onclick="hoge(); return false">Click</button></div>`)
	ts.run([]Script{{Name: "test", Source: `function hoge() { console.log('inline') }`}})
	if ran, prevented := ts.dispatchClick(byID(ts.doc, "b")); !ran || !prevented {
		t.Fatalf("inline click: ran=%v prevented=%v", ran, prevented)
	}
	if got := ts.logs.String(); got != "log: inline|log: parent" {
		t.Fatalf("inline log: %s", got)
	}
	_, _, err := ts.eval(`document.getElementById('b').onclick = function(e) { console.log(this.id, e.type); }`, "test")
	if err != nil {
		t.Fatal(err)
	}
	if ran, prevented := ts.dispatchClick(byID(ts.doc, "b")); !ran || prevented {
		t.Fatalf("property click: ran=%v prevented=%v", ran, prevented)
	}
	if got := ts.logs.String(); got != "log: inline|log: parent|log: b click|log: parent" {
		t.Fatalf("property log: %s", got)
	}
}

func TestSessionTimerFiresOnlyAfterDeadline(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "s", Source: `var id = setTimeout(function (a) { console.log("fired", a) }, 100, "arg"); console.log(typeof id)`}})
	ts.waitJob(t)
	ts.clk.Advance(99 * time.Millisecond)
	ts.noJob(t)
	if got := ts.logs.String(); got != "log: number" {
		t.Fatalf("log before deadline = %q", got)
	}
	ts.clk.Advance(1 * time.Millisecond)
	ts.waitJob(t)
	if got := ts.logs.String(); got != "log: number|log: fired arg" {
		t.Errorf("log = %q", got)
	}
	ts.clk.Advance(time.Hour)
	ts.noJob(t) // one-shot
}

func TestSessionTimerOrder(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "s", Source: `
setTimeout(function () { console.log("b") }, 20);
setTimeout(function () { console.log("a") }, 10);
setTimeout(function () { console.log("c") }, 20);`}})
	ts.waitJob(t)
	ts.clk.Advance(time.Second)
	for i := 0; i < 3; i++ {
		ts.waitJob(t)
	}
	if got := ts.logs.String(); got != "log: a|log: b|log: c" {
		t.Errorf("log = %q", got)
	}
}

func TestSessionClearTimeout(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "s", Source: `var id = setTimeout(function () { console.log("no") }, 10); clearTimeout(id); clearTimeout(12345); clearTimeout()`}})
	ts.waitJob(t)
	ts.clk.Advance(time.Second)
	ts.noJob(t)
	if got := ts.logs.String(); got != "" {
		t.Errorf("log = %q, want empty", got)
	}
}

func TestSessionCloseDiscardsTimers(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "s", Source: `setTimeout(function () { console.log("no") }, 10)`}})
	ts.waitJob(t)
	ts.close()
	ts.close() // idempotent
	ts.clk.Advance(time.Second)
	ts.noJob(t)
	if got := ts.logs.String(); got != "" {
		t.Errorf("log = %q, want empty", got)
	}
	if ran, _ := ts.dispatchClick(ts.doc.Body); ran || ts.dispatchSubmit(ts.doc.Body) {
		t.Error("dispatch after close returned true")
	}
	ts.run([]Script{{Name: "late", Source: `console.log("late")`}}) // no-op, must not hang
	if got := ts.logs.String(); got != "" {
		t.Errorf("log after close = %q", got)
	}
}

func TestSessionTimerRunsUnderTimeLimit(t *testing.T) {
	logs := &syncLog{}
	clk := newFakeClock()
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, clk, 50*time.Millisecond, defaultMemLimit)
	defer s.close()
	done := make(chan struct{}, 10)
	s.setOnJobDone(func() { done <- struct{}{} })
	s.run([]Script{{Name: "s", Source: `setTimeout(function () { while (true) {} }, 1); setTimeout(function () { console.log("next") }, 2)`}})
	<-done
	clk.Advance(time.Second)
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("timed-out timer was not interrupted")
		}
	}
	got := logs.String()
	if !strings.Contains(got, "time limit exceeded") || !strings.HasSuffix(got, "log: next") {
		t.Errorf("log = %q", got)
	}
}

const clickDoc = `<html><body>
<div id="outer"><button id="inner">go</button></div>
<p id="other">x</p>
</body></html>`

func TestSessionClickPropagation(t *testing.T) {
	ts := newTestSession(t, clickDoc)
	ts.run([]Script{{Name: "s", Source: `
var log = console.log;
function h(name) {
  return function (e) {
    log(name, e.type, e.target.id, e.currentTarget === this, e.currentTarget.id || "doc");
  };
}
document.getElementById("inner").addEventListener("click", h("inner"));
document.getElementById("outer").addEventListener("click", h("outer"));
document.body.addEventListener("click", h("body"));
document.addEventListener("click", h("document"));
document.getElementById("other").addEventListener("submit", h("never"));
`}})
	if ran, _ := ts.dispatchClick(byID(ts.doc, "inner")); !ran {
		t.Fatal("dispatchClick = false, want true")
	}
	want := "log: inner click inner true inner|log: outer click inner true outer|log: body click inner true doc|log: document click inner true doc"
	if got := ts.logs.String(); got != want {
		t.Errorf("log =\n %q\nwant\n %q", got, want)
	}
	// With no listeners on the path, nothing ran.
	ts2 := newTestSession(t, clickDoc)
	if ran, _ := ts2.dispatchClick(byID(ts2.doc, "inner")); ran {
		t.Error("dispatchClick without listeners = true")
	}
}

func TestSessionStopPropagation(t *testing.T) {
	ts := newTestSession(t, clickDoc)
	ts.run([]Script{{Name: "s", Source: `
var inner = document.getElementById("inner");
inner.addEventListener("click", function (e) { console.log("first"); e.stopPropagation() });
inner.addEventListener("click", function () { console.log("second") });
document.getElementById("outer").addEventListener("click", function () { console.log("outer") });
document.addEventListener("click", function () { console.log("doc") });
`}})
	if ran, _ := ts.dispatchClick(byID(ts.doc, "inner")); !ran {
		t.Fatal("dispatchClick = false")
	}
	if got := ts.logs.String(); got != "log: first|log: second" {
		t.Errorf("log = %q", got)
	}
}

func TestSessionRemoveEventListener(t *testing.T) {
	ts := newTestSession(t, clickDoc)
	ts.run([]Script{{Name: "s", Source: `
var b = document.getElementById("inner");
function f() { console.log("f") }
b.addEventListener("click", f);
b.addEventListener("click", f); // duplicate is ignored
b.addEventListener("click", function () { console.log("g") });
b.removeEventListener("click", f);
`}})
	ts.dispatchClick(byID(ts.doc, "inner"))
	if got := ts.logs.String(); got != "log: g" {
		t.Errorf("log = %q", got)
	}
}

func TestSessionListenerErrorDoesNotStopOthers(t *testing.T) {
	ts := newTestSession(t, clickDoc)
	ts.run([]Script{{Name: "s", Source: `
var b = document.getElementById("inner");
b.addEventListener("click", function () { throw new Error("boom") });
b.addEventListener("click", function () { console.log("ok") });
`}})
	ts.dispatchClick(byID(ts.doc, "inner"))
	got := ts.logs.String()
	// The exception is reported as an error event on the window
	// (Issue #881); uncancelled, it also reaches the session log
	// in the report's own format rather than the old "click
	// listener: " prefix of a plain call log.
	if !strings.Contains(got, "error: Error: boom") || !strings.HasSuffix(got, "log: ok") {
		t.Errorf("log = %q", got)
	}
}

func TestSessionSubmitPreventDefault(t *testing.T) {
	ts := newTestSession(t, `<html><body>
<form id="a"><input name="q"></form><form id="b"><input name="r"></form>
</body></html>`)
	ts.run([]Script{{Name: "s", Source: `
document.getElementById("a").addEventListener("submit", function (e) {
  console.log(e.type, e.defaultPrevented);
  e.preventDefault();
  console.log(e.defaultPrevented);
});
document.getElementById("b").addEventListener("submit", function () { console.log("b") });
`}})
	if !ts.dispatchSubmit(byID(ts.doc, "a")) {
		t.Error("dispatchSubmit(a) = false, want true (prevented)")
	}
	if ts.dispatchSubmit(byID(ts.doc, "b")) {
		t.Error("dispatchSubmit(b) = true, want false")
	}
	if got := ts.logs.String(); got != "log: submit false|log: true|log: b" {
		t.Errorf("log = %q", got)
	}
}

func TestSessionEventMutatesDocument(t *testing.T) {
	ts := newTestSession(t, clickDoc)
	ts.run([]Script{{Name: "s", Source: `
document.getElementById("inner").addEventListener("click", function () {
  document.getElementById("other").textContent = "changed";
});`}})
	ts.dispatchClick(byID(ts.doc, "inner"))
	if got := textContent(byID(ts.doc, "other")); got != "changed" {
		t.Errorf("textContent = %q", got)
	}
}

func TestSessionJobDoneNotified(t *testing.T) {
	ts := newTestSession(t, clickDoc)
	ts.run([]Script{{Name: "s", Source: `1`}})
	ts.waitJob(t) // initial scripts
	ts.dispatchClick(byID(ts.doc, "inner"))
	ts.waitJob(t) // the event
}

// withTimeout runs f and fails the test if it does not return in time;
// the reentrancy tests below would deadlock without the loop-goroutine
// inline path.
func withTimeout(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out (deadlock?)")
	}
}

func TestReentrantDispatchFromOnJobDone(t *testing.T) {
	ts := newTestSession(t, `<div id="outer"><p id="inner">x</p></div>`)
	ts.run([]Script{{Source: `
document.getElementById("inner").addEventListener("click", function () { console.log("inner-clicked"); });
`}})
	once := false
	ts.setOnJobDone(func() {
		if once {
			return
		}
		once = true
		// Called on the loop goroutine: must run inline, not deadlock.
		ts.dispatchClick(byID(ts.doc, "inner"))
	})
	withTimeout(t, func() {
		ts.dispatchClick(ts.doc.Body)
	})
	if !strings.Contains(ts.logs.String(), "inner-clicked") {
		t.Errorf("logs = %q, want the reentrant dispatch to have run", ts.logs.String())
	}
}

func TestCloseFromLogCallback(t *testing.T) {
	var s *jswaniSession
	var logs strings.Builder
	logFn := func(level, text string) {
		logs.WriteString(level + ": " + text + "|")
		if s != nil {
			s.close() // on the loop goroutine: must not deadlock
		}
	}
	s = startSession(parseDoc(t, `<p id="x">hi</p>`), nil, nil, logFn, newFakeClock(), 5*time.Second, defaultMemLimit)
	withTimeout(t, func() {
		s.run([]Script{{Source: `console.log("bye");`}})
	})
	if !strings.Contains(logs.String(), "bye") {
		t.Errorf("logs = %q", logs.String())
	}
	// After close, dispatches return immediately without running.
	if ran, _ := s.dispatchClick(s.doc.Body); ran {
		t.Error("dispatch after close ran a listener")
	}
}

func TestSyncAndJobsDone(t *testing.T) {
	ts := newTestSession(t, `<p id="x">hi</p>`)
	before := ts.jobsDone()
	ran := false
	ts.sync(func() { ran = true })
	if !ran {
		t.Fatal("Sync did not run fn")
	}
	ts.run([]Script{{Source: `console.log("x");`}})
	if ts.jobsDone() <= before {
		t.Errorf("JobsDone = %d, want > %d", ts.jobsDone(), before)
	}
}

// Issue #757: only jobs that change the document count as mutating.
func TestMutatingJobsCountsOnlyDocumentChanges(t *testing.T) {
	ts := newTestSession(t, `<p id="x">hi</p>`)
	ts.run([]Script{{Name: "s", Source: `setInterval(function () {}, 100);
setTimeout(function () { document.getElementById("x").textContent = "changed"; }, 500);`}})
	ts.waitJob(t)
	base := ts.mutatingJobs()

	for i := 0; i < 3; i++ {
		ts.clk.Advance(100 * time.Millisecond)
		ts.waitJob(t)
	}
	if got := ts.mutatingJobs(); got != base {
		t.Errorf("MutatingJobs = %d after empty interval ticks, want %d", got, base)
	}

	// The timeout (500ms) fires together with an interval tick; wait until
	// the mutating job has finished.
	ts.clk.Advance(200 * time.Millisecond)
	deadline := time.Now().Add(3 * time.Second)
	for ts.mutatingJobs() <= base && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := ts.mutatingJobs(); got <= base {
		t.Errorf("MutatingJobs = %d after textContent job, want > %d", got, base)
	}
}

// Issue #77: setInterval repeats until clearInterval.
func TestSessionSetInterval(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "s", Source: `var n = 0; var id = setInterval(function () {
  n++; console.log("tick", n); if (n == 2) clearInterval(id); }, 100)`}})
	ts.waitJob(t)
	ts.clk.Advance(100 * time.Millisecond)
	ts.waitJob(t)
	ts.clk.Advance(100 * time.Millisecond)
	ts.waitJob(t)
	ts.clk.Advance(time.Hour)
	ts.noJob(t)
	if got := ts.logs.String(); got != "log: tick 1|log: tick 2" {
		t.Errorf("log = %q", got)
	}
}

func TestGeometryHostAllocationDoesNotTripScriptMemoryLimit(t *testing.T) {
	runtime.GC()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	log, out := collectLog()
	s := startSession(parseDoc(t, "<div id='box'></div>"), nil, nil, log, newFakeClock(), 3*time.Second, mem.HeapAlloc+(16<<20))
	defer s.close()
	s.setGeometry(func(*dom.Node) Geometry {
		buf := make([]byte, 32<<20)
		time.Sleep(80 * time.Millisecond)
		runtime.KeepAlive(buf)
		buf = nil
		runtime.GC()
		return Geometry{ClientWidth: 32}
	})
	got, _, err := s.eval(`document.getElementById("box").clientWidth`, "geometry")
	if err != nil || got != "32" {
		t.Fatalf("geometry = %q, %v (logs %v)", got, err, *out)
	}
}

func TestSessionRunContextTimeout(t *testing.T) {
	log, out := collectLog()
	s := startSession(parseDoc(t, `<p id="x">init</p>`), nil, nil, log, realClock{}, 5*time.Second, defaultMemLimit)
	defer s.close()

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	s.runContext(ctx, []Script{
		{Name: "spin", Source: `while (true) {}`},
		{Name: "after", Source: `document.getElementById("x").textContent = "ran";`},
	})
	if d := time.Since(start); d > time.Second {
		t.Fatalf("runContext took %v, want prompt abort on ctx timeout", d)
	}
	var text string
	s.sync(func() { text = s.doc.Body.Children[0].Text })
	if text == "ran" {
		t.Fatalf("second script ran after ctx timeout; logs = %v", *out)
	}
}

func TestSessionInterruptAndBusy(t *testing.T) {
	log, _ := collectLog()
	s := startSession(parseDoc(t, `<p>hi</p>`), nil, nil, log, realClock{}, 5*time.Second, defaultMemLimit)
	defer s.close()

	s.run([]Script{{Name: "s", Source: `setTimeout(function() { while (true) {} }, 10);`}})
	deadline := time.Now().Add(time.Second)
	for !s.busy() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.busy() {
		t.Fatal("expected session to report busy while timer spins")
	}
	start := time.Now()
	s.interrupt()
	s.sync(func() {})
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Sync after Interrupt took %v, want prompt return", d)
	}
	if s.busy() {
		t.Fatal("expected session not to be busy after interrupted job finished")
	}
}

func TestSessionCloseInterruptsRunningJob(t *testing.T) {
	log, _ := collectLog()
	s := startSession(parseDoc(t, `<p>hi</p>`), nil, nil, log, realClock{}, 5*time.Second, defaultMemLimit)
	s.run([]Script{{Name: "s", Source: `setTimeout(function() { while (true) {} }, 10);`}})
	deadline := time.Now().Add(time.Second)
	for !s.busy() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	start := time.Now()
	s.close()
	if d := time.Since(start); d > time.Second {
		t.Fatalf("close took %v, want prompt interrupt of running job", d)
	}
}
