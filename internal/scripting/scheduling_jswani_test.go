//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func TestQueueMicrotaskOrderAndErrors(t *testing.T) {
	ts := newTestSession(t, `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var order = [];
		setTimeout(function() { order.push("timeout"); console.log(order.join(",")); }, 0);
		Promise.resolve().then(function() { order.push("promise1"); });
		queueMicrotask(function() { order.push("micro1"); });
		Promise.resolve().then(function() { order.push("promise2"); });
		queueMicrotask(function() { throw new Error("boom"); });
		queueMicrotask(function() { order.push("micro2"); });
		order.push("sync");
	`}})
	ts.waitJob(t) // initial run
	ts.clk.Advance(time.Millisecond)
	ts.waitJob(t) // setTimeout

	got := ts.logs.String()
	// The order differs from a browser in one respect: native Promise
	// reactions drain inside jswani when the script returns, before the
	// session drains its own queueMicrotask queue, so promise1 and
	// promise2 both precede micro1. queueMicrotask is deliberately not
	// implemented on top of Promise (Issue #365); within each queue the
	// FIFO order is preserved.
	if !strings.Contains(got, "log: sync,promise1,promise2,micro1,micro2,timeout") {
		t.Fatalf("unexpected order in logs:\n%s", got)
	}
	if !strings.Contains(got, "error: queueMicrotask:") || !strings.Contains(got, "boom") {
		t.Fatalf("expected queueMicrotask error to be logged:\n%s", got)
	}
}

func TestQueueMicrotaskInTimerJob(t *testing.T) {
	ts := newTestSession(t, `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var order = [];
		setTimeout(function() {
			queueMicrotask(function() { order.push("micro-in-timer"); });
			order.push("timer");
			setTimeout(function() { console.log(order.join(",")); }, 0);
		}, 0);
	`}})
	ts.waitJob(t) // initial run
	ts.clk.Advance(time.Millisecond)
	ts.waitJob(t) // first timer: queues the microtask
	ts.clk.Advance(time.Millisecond)
	ts.waitJob(t) // second timer: logs

	got := ts.logs.String()
	if !strings.Contains(got, "log: timer,micro-in-timer") {
		t.Fatalf("expected microtask to drain at the end of the timer job:\n%s", got)
	}
}

func TestQueueMicrotaskIgnoresSpeciesConstructor(t *testing.T) {
	// The actual Issue #365 mechanism: a Promise polyfill (core-js)
	// points the native prototype's "constructor" at itself, so the
	// species constructor jswani uses for Promise.prototype.then is the
	// polyfill. With the old Promise-based queueMicrotask, the call
	// below would construct the throwing species constructor and the
	// microtask would never run.
	ts := newTestSession(t, `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var order = [];
		var proto = Object.getPrototypeOf(Promise.resolve(0));
		var fake = function() { throw new Error("species constructed"); };
		fake[Symbol.species] = fake;
		proto.constructor = fake;
		queueMicrotask(function() { order.push("ran"); });
		setTimeout(function() { console.log(order.join(",")); }, 0);
	`}})
	ts.waitJob(t) // initial run
	ts.clk.Advance(time.Millisecond)
	ts.waitJob(t) // setTimeout

	got := ts.logs.String()
	if !strings.Contains(got, "log: ran") {
		t.Fatalf("expected microtask to run despite the replaced species constructor:\n%s", got)
	}
	if strings.Contains(got, "species constructed") {
		t.Fatalf("queueMicrotask must not construct the species constructor:\n%s", got)
	}
}

func TestQueueMicrotaskIgnoresReplacedPromise(t *testing.T) {
	ts := newTestSession(t, `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var order = [];
		globalThis.Promise = function() { throw new Error("polyfill promise constructed"); };
		queueMicrotask(function() {
			order.push("a");
			queueMicrotask(function() { order.push("c"); });
		});
		queueMicrotask(function() { order.push("b"); });
		setTimeout(function() { console.log(order.join(",")); }, 0);
	`}})
	ts.waitJob(t)
	ts.clk.Advance(time.Millisecond)
	ts.waitJob(t)

	got := ts.logs.String()
	if strings.Contains(got, "polyfill promise constructed") {
		t.Fatalf("queueMicrotask touched the page's Promise:\n%s", got)
	}
	if !strings.Contains(got, "log: a,b,c") {
		t.Fatalf("unexpected microtask order:\n%s", got)
	}
}

func TestRequestAnimationFrameAndCancel(t *testing.T) {
	ts := newTestSession(t, `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var id1 = requestAnimationFrame(function(ts) {
			console.log("raf1", typeof ts, ts >= 16);
		});
		var id2 = requestAnimationFrame(function() {
			console.log("raf2-cancelled");
		});
		// clearTimeout must not cancel rAF
		clearTimeout(id1);
		cancelAnimationFrame(id2);
	`}})
	ts.waitJob(t)
	ts.clk.Advance(16 * time.Millisecond)
	ts.waitJob(t)

	got := ts.logs.String()
	if !strings.Contains(got, "log: raf1 number true") {
		t.Fatalf("expected raf1 to fire with timestamp >= 16:\n%s", got)
	}
	if strings.Contains(got, "raf2-cancelled") {
		t.Fatalf("cancelled rAF should not have fired:\n%s", got)
	}
}

func TestRequestIdleCallbackAndCancel(t *testing.T) {
	ts := newTestSession(t, `<html><body></body></html>`)
	ts.run([]Script{{Name: "inline", Source: `
		var id1 = requestIdleCallback(function(deadline) {
			console.log("idle1", typeof deadline.didTimeout, deadline.timeRemaining() > 0);
		});
		var id2 = requestIdleCallback(function() {
			console.log("idle2-cancelled");
		});
		cancelIdleCallback(id2);
	`}})
	ts.waitJob(t)
	ts.clk.Advance(2 * time.Millisecond)
	ts.waitJob(t)

	got := ts.logs.String()
	if !strings.Contains(got, "log: idle1 boolean true") {
		t.Fatalf("expected idle1 to fire with IdleDeadline:\n%s", got)
	}
	if strings.Contains(got, "idle2-cancelled") {
		t.Fatalf("cancelled idle callback should not have fired:\n%s", got)
	}
}
