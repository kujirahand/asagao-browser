//go:build asagao_js

package scripting

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newMemTestSession is newTestSession with a small explicit memory
// limit and a generous time limit, so the memory policy is what ends
// a job.
func newMemTestSession(t *testing.T, memLimit uint64) *testSession {
	t.Helper()
	logs := &syncLog{}
	clk := newFakeClock()
	s := startSession(parseDoc(t, `<html><body></body></html>`), nil, nil, logs.add, clk, 10*time.Second, memLimit)
	ts := &testSession{jswaniSession: s, clk: clk, logs: logs, jobs: make(chan struct{}, 100)}
	s.setOnJobDone(func() { ts.jobs <- struct{}{} })
	t.Cleanup(s.close)
	return ts
}

// retainJS retains n MiB in a global array. The job then busy-waits so
// the 25ms watchdog ticks get a chance to sample it.
func retainJS(n int, name string) string {
	return fmt.Sprintf(`
		globalThis.keep = globalThis.keep || [];
		for (let i = 0; i < %d; i++) keep.push("x".repeat(1 << 20));
		{ const t = Date.now(); while (Date.now() - t < 150) {} }
		console.log(%q);`, n, name)
}

// TestInitialScriptMemoryHighBaseline reproduces Issue #779: a process
// whose heap already sits above memLimit (but below the ceiling) must
// not have its first script interrupted and the rest of the page
// skipped. The heap is reported as a constant 100MiB, above memLimit
// (32MiB) and below the 128MiB ceiling, so the job's threshold is the
// ceiling and the script's own growth is nil.
//
// The opposite case, a script that itself retains more than its budget,
// is covered by TestRunMicrotaskMemoryLimitStops: the real heap stays
// above the start heap plus memLimit after GC, so
// memoryLimitStopsLoad skips the remaining scripts.
func TestInitialScriptMemoryHighBaseline(t *testing.T) {
	ts := newMemTestSession(t, 32<<20)
	ts.heapAlloc = func() uint64 { return 100 << 20 }
	ts.run([]Script{
		{Name: "first", Source: `
			const t = Date.now(); while (Date.now() - t < 150) {}
			console.log("first");`},
		{Name: "second", Source: `console.log("second");`},
	})
	ts.waitJob(t)
	out := ts.logs.String()
	if strings.Contains(out, "memory limit exceeded") {
		t.Errorf("an initial script was interrupted by a high baseline heap: %s", out)
	}
	if !strings.Contains(out, "second") {
		t.Errorf("later script did not run: %s", out)
	}
}

// TestInitialScriptMemoryInterruptRecoversAndContinues checks the
// other half of Issue #779: a script whose heap reading spikes past
// its threshold during execution (so the watchdog interrupts it), but
// whose pressure is gone after a collection, must not take the rest
// of the page down with it. The heap is scripted by read count: the
// baseline reads report 100MiB, the watchdog's first sample and its
// post-GC re-read report 140MiB (past the 132MiB threshold), and
// every later read is back at the 100MiB baseline.
func TestInitialScriptMemoryInterruptRecoversAndContinues(t *testing.T) {
	ts := newMemTestSession(t, 32<<20)
	var reads atomic.Uint64
	ts.heapAlloc = func() uint64 {
		n := reads.Add(1)
		if n == 3 || n == 4 {
			return 140 << 20
		}
		return 100 << 20
	}
	ts.run([]Script{
		{Name: "spike", Source: `
			const t = Date.now(); while (Date.now() - t < 200) {}
			console.log("spike-done");`},
		{Name: "second", Source: `console.log("second");`},
	})
	ts.waitJob(t)
	out := ts.logs.String()
	if !strings.Contains(out, "memory limit exceeded") {
		t.Errorf("the spiking script was not interrupted: %s", out)
	}
	if !strings.Contains(out, "(script stopped; continuing page load)") {
		t.Errorf("load did not continue after the interrupt: %s", out)
	}
	if strings.Contains(out, "(remaining scripts skipped)") {
		t.Errorf("remaining scripts were skipped after a recovered spike: %s", out)
	}
	if !strings.Contains(out, "second") {
		t.Errorf("later script did not run: %s", out)
	}
}

func TestCallbackJobMemoryDeltaAllowsHighBaseline(t *testing.T) {
	ts := newMemTestSession(t, 40<<20)
	ts.run([]Script{{Name: "inline", Source: fmt.Sprintf(`
		setTimeout(function() { %s }, 1);
		setTimeout(function() { %s }, 2);
		setTimeout(function() {
			const t = Date.now(); while (Date.now() - t < 150) {}
			console.log("job3");
		}, 3);`, retainJS(24, "job1"), retainJS(24, "job2"))}})
	ts.waitJob(t)
	ts.clk.Advance(5 * time.Millisecond)
	for i := 0; i < 3; i++ {
		ts.waitJob(t)
	}
	out := ts.logs.String()
	for _, want := range []string{"job1", "job2", "job3"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q: %s", want, out)
		}
	}
	if strings.Contains(out, "memory limit exceeded") {
		t.Errorf("a callback job was interrupted despite a small own growth: %s", out)
	}
}

func TestCallbackJobMemoryDeltaInterruptsOwnGrowth(t *testing.T) {
	ts := newMemTestSession(t, 32<<20)
	// Script the heap the guard measures: every read reports 2MiB
	// more than the previous one, capped at 72MiB. The runaway job's
	// watchdog crosses its threshold (job-start heap + 32MiB) after
	// a fixed number of samples; this is guaranteed as long as the
	// start heap is below 40MiB (i.e. fewer than 20 reads so far),
	// since the cap is 72MiB. The later job starts below the 128MiB
	// ceiling and its threshold lands above the 72MiB cap (it begins
	// at a heap past the value the runaway job already crossed), so
	// it runs to completion whatever the test process's real heap
	// looks like (Issue #562).
	var reads atomic.Uint64
	ts.heapAlloc = func() uint64 {
		v := reads.Add(1) * (2 << 20)
		if v > 72<<20 {
			v = 72 << 20
		}
		return v
	}
	ts.run([]Script{{Name: "inline", Source: `
		setTimeout(function() {
			globalThis.keep = globalThis.keep || [];
			for (;;) {
				keep.push("x".repeat(1 << 20));
				const t = Date.now(); while (Date.now() - t < 20) {}
			}
		}, 1);
		setTimeout(function() {
			globalThis.keep = null;
			const t = Date.now(); while (Date.now() - t < 150) {}
			console.log("after");
		}, 2);`}})
	ts.waitJob(t)
	ts.clk.Advance(5 * time.Millisecond)
	ts.waitJob(t)
	ts.waitJob(t)
	out := ts.logs.String()
	if !strings.Contains(out, "memory limit exceeded") {
		t.Errorf("runaway job was not interrupted: %s", out)
	}
	if !strings.Contains(out, "after") {
		t.Errorf("later job did not run: %s", out)
	}
}

func TestCallbackJobMemoryCeilingInterruptsShortJob(t *testing.T) {
	// A job shorter than the watchdog's 25ms sampling interval must
	// still be stopped when the heap is already at the ceiling when
	// it starts; otherwise a chain of short jobs could leak past
	// the ceiling without ever being sampled. Grow jobs first push
	// the retained heap past the 128MiB ceiling (8 * 24MiB), then a
	// final job that only logs must not run.
	ts := newMemTestSession(t, 32<<20)
	var src strings.Builder
	for i := 1; i <= 8; i++ {
		fmt.Fprintf(&src, "setTimeout(function() { %s }, %d);\n",
			strings.Replace(retainJS(24, fmt.Sprintf("grow%d", i)), "< 150", "< 80", 1), i)
	}
	src.WriteString("setTimeout(function() { console.log(\"short\"); }, 9);\n")
	ts.run([]Script{{Name: "inline", Source: src.String()}})
	ts.waitJob(t)
	ts.clk.Advance(15 * time.Millisecond)
	for i := 0; i < 9; i++ {
		ts.waitJob(t)
	}
	out := ts.logs.String()
	if strings.Contains(out, "short") {
		t.Errorf("short job ran with the heap at the ceiling: %s", out)
	}
	if !strings.Contains(out, "memory limit exceeded") {
		t.Errorf("no memory limit interrupt: %s", out)
	}
}

func TestCallbackJobMemoryCeilingBackstop(t *testing.T) {
	// memLimit 32MiB gives a ceiling of 128MiB. Each job grows the
	// heap by 24MiB — less than the per-job delta budget — so the
	// delta policy alone would let all ten jobs through (240MiB
	// retained); only the absolute ceiling can stop the leak. The
	// exact job at which it stops depends on the test process's
	// starting heap, so assert the pattern, not the index: the
	// first job runs, the last one does not, and an interrupt is
	// reported.
	ts := newMemTestSession(t, 32<<20)
	var src strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&src, "setTimeout(function() { %s }, %d);\n",
			strings.Replace(retainJS(24, fmt.Sprintf("grow%d", i)), "< 150", "< 80", 1), i)
	}
	ts.run([]Script{{Name: "inline", Source: src.String()}})
	ts.waitJob(t)
	ts.clk.Advance(15 * time.Millisecond)
	for i := 0; i < 10; i++ {
		ts.waitJob(t)
	}
	out := ts.logs.String()
	if !strings.Contains(out, "grow1") {
		t.Errorf("first job did not run: %s", out)
	}
	if strings.Contains(out, "grow10") {
		t.Errorf("the leak ran to the tenth job; the ceiling did not stop it: %s", out)
	}
	if !strings.Contains(out, "memory limit exceeded") {
		t.Errorf("no memory limit interrupt: %s", out)
	}
}
