//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func runMessageChannel(t *testing.T, src string) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: src}})
	waitQuiescent(s)
	return logs.String()
}

// waitQuiescent waits until the session's job count is unchanged and both
// the task and microtask queues are empty for 5 consecutive 20ms polls
// (message delivery is task-based, Issue #569), giving up after 10
// seconds; the caller's assertions show any diff.
func waitQuiescent(s *jswaniSession) {
	deadline := time.Now().Add(10 * time.Second)
	last := s.jobsDone()
	stable := 0
	for stable < 5 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		// tasks and microtasks are loop-owned: read their lengths from a
		// job on the loop, not directly.
		pending := -1
		s.sync(func() { pending = len(s.tasks) + len(s.microtasks) })
		if n := s.jobsDone(); n != last || pending != 0 {
			last, stable = n, 0
		} else {
			stable++
		}
	}
}

// TestMessageChannelDeliveryIsTask is the Issue #569 regression test: a
// self-sustaining handler must not run ahead of a later script job.
func TestMessageChannelDeliveryIsTask(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{
		{Name: "one", Source: `
			var ch = new MessageChannel();
			ch.port2.onmessage = function(e) {
				console.log("msg " + e.data);
				if (e.data < 5) ch.port1.postMessage(e.data + 1);
			};
			ch.port1.postMessage(0);
		`},
		{Name: "two", Source: `console.log("script2");`},
	})
	waitQuiescent(s)
	want := []string{"log: script2", "log: msg 0", "log: msg 1", "log: msg 2", "log: msg 3", "log: msg 4", "log: msg 5"}
	if w := strings.Join(want, "|"); logs.String() != w {
		t.Errorf("logs:\n got %s\nwant %s", logs.String(), w)
	}
}

// TestMessageChannelDeliveryAfterMicrotasks checks that microtasks drain
// at the end of the script job, before the delivery task runs.
func TestMessageChannelDeliveryAfterMicrotasks(t *testing.T) {
	got := runMessageChannel(t, `
		var ch = new MessageChannel();
		ch.port2.onmessage = function(e) { console.log("msg"); };
		ch.port1.postMessage("x");
		queueMicrotask(function() { console.log("micro"); });
	`)
	if want := "log: micro|log: msg"; got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// TestMessageChannelMicrotaskBetweenDeliveries checks that each delivery
// is its own job: its microtasks drain before the next delivery task.
func TestMessageChannelMicrotaskBetweenDeliveries(t *testing.T) {
	got := runMessageChannel(t, `
		var ch = new MessageChannel();
		ch.port2.onmessage = function(e) {
			var d = e.data;
			console.log("msg " + d);
			queueMicrotask(function() { console.log("micro " + d); });
		};
		ch.port1.postMessage(0);
		ch.port1.postMessage(1);
	`)
	if want := "log: msg 0|log: micro 0|log: msg 1|log: micro 1"; got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestMessageChannelDelivery(t *testing.T) {
	got := runMessageChannel(t, `
		var ch = new MessageChannel();
		ch.port2.onmessage = function(e) {
			console.log("p2", e.type, e.data, e.target === ch.port2);
			ch.port2.postMessage("pong");
		};
		ch.port1.onmessage = function(e) { console.log("p1", e.type, e.data); };
		ch.port1.postMessage("ping");
		console.log("sync");
		console.log(Object.prototype.toString.call(ch), Object.prototype.toString.call(ch.port1));
	`)
	want := []string{
		"log: sync",
		"log: [object MessageChannel] [object MessagePort]",
		"log: p2 message ping true",
		"log: p1 message pong",
	}
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

func TestMessageChannelListenersAndQueueing(t *testing.T) {
	got := runMessageChannel(t, `
		var ch = new MessageChannel();
		ch.port1.postMessage("a");
		ch.port1.postMessage("b");
		ch.port2.onmessage = function(e) { console.log("on", e.data); };
		ch.port1.postMessage("c");
		var ch2 = new MessageChannel();
		var l = function(e) { console.log("listener", e.data); };
		ch2.port2.addEventListener("message", l);
		ch2.port2.addEventListener("message", l);
		ch2.port1.postMessage("x");
	`)
	want := []string{
		"log: on a",
		"log: on b",
		"log: on c",
		"log: listener x",
	}
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

// TestMessageChannelOnmessageNullDoesNotStart checks the Sol review
// finding on Issue #397: assigning null to onmessage must not enable
// the port message queue, or the queued message would be delivered
// (and dropped) at the first checkpoint before a real handler exists.
func TestMessageChannelOnmessageNullDoesNotStart(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{
		{Name: "one", Source: `
			var ch = new MessageChannel();
			ch.port1.postMessage("queued");
			ch.port2.onmessage = null;
		`},
		{Name: "two", Source: `
			ch.port2.onmessage = function(e) { console.log("got", e.data); };
		`},
	})
	waitQuiescent(s)
	if want := "log: got queued"; logs.String() != want {
		t.Errorf("logs:\n got %s\nwant %s", logs.String(), want)
	}
}

func TestMessageChannelClose(t *testing.T) {
	got := runMessageChannel(t, `
		var ch = new MessageChannel();
		ch.port2.onmessage = function(e) { console.log("p2 got", e.data); };
		ch.port1.onmessage = function(e) { console.log("p1 got", e.data); };
		ch.port1.postMessage("lost");
		ch.port2.close();
		ch.port2.postMessage("from closed");
		var ch2 = new MessageChannel();
		ch2.port2.onmessage = function(e) { console.log("ch2 got", e.data); };
		ch2.port1.close();
		ch2.port1.postMessage("from closed 2");
		console.log("end");
	`)
	if want := "log: end"; got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
