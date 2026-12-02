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
	if !strings.Contains(got, "log: sync,promise1,micro1,promise2,micro2,timeout") {
		t.Fatalf("unexpected order in logs:\n%s", got)
	}
	if !strings.Contains(got, "error: queueMicrotask:") || !strings.Contains(got, "boom") {
		t.Fatalf("expected queueMicrotask error to be logged:\n%s", got)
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
