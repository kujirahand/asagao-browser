//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// runStaged runs scripts in a real-clock session and returns the log and
// the elapsed time of the whole run.
func runStaged(t *testing.T, timeLimit time.Duration, memLimit uint64, h DialogHandler, scripts ...Script) (string, time.Duration) {
	t.Helper()
	logs := &syncLog{}
	s := startSession(emptyDoc(t), nil, nil, logs.add, realClock{}, timeLimit, memLimit)
	defer s.close()
	if h != nil {
		s.setDialogHandler(h)
	}
	start := time.Now()
	s.run(scripts)
	s.sync(func() {})
	return logs.String(), time.Since(start)
}

func TestTimeLimitSoftInterruptIsCatchable(t *testing.T) {
	logs, elapsed := runStaged(t, 100*time.Millisecond, 0, nil,
		Script{Name: "busy", Source: `
			globalThis.seen = [];
			try { for (;;) {} } catch (e) { seen.push(e.name); }
			seen.push("after");
			console.log(seen.join(","));
		`},
		Script{Name: "next", Source: `console.log("next ran")`},
	)
	if !strings.Contains(logs, "log: InterruptError,after") {
		t.Errorf("the catch did not see InterruptError and finish:\n%s", logs)
	}
	if !strings.Contains(logs, "delivered as a catchable interrupt") {
		t.Errorf("stage-1 message missing:\n%s", logs)
	}
	if strings.Contains(logs, "grace expired") {
		t.Errorf("a job that recovered must not be escalated:\n%s", logs)
	}
	if !strings.Contains(logs, "log: next ran") {
		t.Errorf("later script did not run:\n%s", logs)
	}
	if elapsed > 3*time.Second {
		t.Errorf("run took %v", elapsed)
	}
}

func TestTimeLimitCatchAndKeepLoopingIsStopped(t *testing.T) {
	logs, elapsed := runStaged(t, 100*time.Millisecond, 0, nil,
		Script{Name: "stubborn", Source: `for (;;) { try { for (;;) {} } catch (e) {} }`},
		Script{Name: "next", Source: `console.log("next ran")`},
	)
	// limit + grace (limit) + hard grace, with generous slack.
	if elapsed > 3*time.Second {
		t.Errorf("run took %v, want it bounded by the staged limits", elapsed)
	}
	if !strings.Contains(logs, "grace expired") {
		t.Errorf("stage-2 message missing:\n%s", logs)
	}
	if !strings.Contains(logs, "stubborn: ") || !strings.Contains(logs, "time limit exceeded") {
		t.Errorf("interrupt of the job not reported:\n%s", logs)
	}
	if !strings.Contains(logs, "log: next ran") {
		t.Errorf("later script did not run:\n%s", logs)
	}
}

func TestTimeLimitUncaughtBehavesAsBefore(t *testing.T) {
	logs, elapsed := runStaged(t, 100*time.Millisecond, 0, nil,
		Script{Name: "loop", Source: `while (true) {}`},
		Script{Name: "next", Source: `console.log("next ran")`},
	)
	if elapsed > 3*time.Second {
		t.Errorf("run took %v", elapsed)
	}
	if !strings.Contains(logs, "error: loop: ") || !strings.Contains(logs, "time limit exceeded") {
		t.Errorf("interrupt not reported:\n%s", logs)
	}
	if !strings.Contains(logs, "log: next ran") {
		t.Errorf("later script did not run:\n%s", logs)
	}
}

func TestMemoryLimitStaysHardForCatch(t *testing.T) {
	logs, _ := runStaged(t, 30*time.Second, 8<<20, nil,
		Script{Name: "alloc", Source: `
			globalThis.keep = [];
			try { for (;;) { keep.push("x".repeat(100000)); } }
			catch (e) { console.log("catch ran"); }
		`},
	)
	if !strings.Contains(logs, "memory limit exceeded") {
		t.Errorf("memory limit not reported:\n%s", logs)
	}
	if strings.Contains(logs, "catch ran") {
		t.Errorf("catch must not run for the memory interrupt:\n%s", logs)
	}
}

// A dialog that waits during the soft grace period pauses the guard, so
// the wait does not consume the grace and escalate to the hard interrupt.
func TestDialogPauseDuringGraceDoesNotEscalate(t *testing.T) {
	h := DialogHandlerFunc(func(DialogRequest) (string, bool) {
		time.Sleep(600 * time.Millisecond)
		return "", true
	})
	logs, _ := runStaged(t, 150*time.Millisecond, 0, h,
		Script{Name: "dlg", Source: `
			try { for (;;) {} }
			catch (e) { confirm("wait"); console.log("after dialog " + e.name); }
		`},
	)
	if !strings.Contains(logs, "log: after dialog InterruptError") {
		t.Errorf("script did not continue after the dialog:\n%s", logs)
	}
	if strings.Contains(logs, "grace expired") {
		t.Errorf("dialog wait consumed the grace period:\n%s", logs)
	}
}

// A job whose finally block itself loops forever after the hard
// interrupt started unwinding through it is stopped by the third
// (final) stage, and all three stage messages are logged once each.
func TestTimeLimitFinalStageAbandonsLoopingFinally(t *testing.T) {
	logs, elapsed := runStaged(t, 100*time.Millisecond, 0, nil,
		Script{Name: "stubborn", Source: `
			try { for (;;) {} } catch (e) {}
			try { for (;;) {} } finally { for (;;) {} }
			console.log("never");
		`},
		Script{Name: "next", Source: `console.log("next ran")`},
	)
	if elapsed > 3*time.Second {
		t.Errorf("run took %v, want it bounded by the staged limits", elapsed)
	}
	if strings.Contains(logs, "never") {
		t.Errorf("job was not stopped by the final stage:\n%s", logs)
	}
	for _, want := range []string{
		"delivered as a catchable interrupt",
		"grace expired",
		"abandoning the job's cleanup",
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("stage message %q missing:\n%s", want, logs)
		}
	}
	if n := strings.Count(logs, "time limit exceeded:"); n != 3 {
		t.Errorf("expected exactly 3 stage log lines, got %d:\n%s", n, logs)
	}
	if !strings.Contains(logs, "log: next ran") {
		t.Errorf("later script did not run:\n%s", logs)
	}
}
