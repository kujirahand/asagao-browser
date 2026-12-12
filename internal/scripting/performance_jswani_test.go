//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func TestPerformanceNowAndMarks(t *testing.T) {
	clk := newFakeClock()
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, clk, 5*time.Second, defaultMemLimit)
	defer s.close()

	s.run([]Script{{Name: "inline", Source: `
		console.log(typeof performance, window.performance === performance, performance.timeOrigin > 0);
		console.log("t0", performance.now());
		performance.mark("start");
		setTimeout(function() {
			console.log("t1", performance.now());
			performance.mark("end");
			var m = performance.measure("total", "start", "end");
			console.log("measure", m.name, m.entryType, m.startTime, m.duration);
			console.log("counts", performance.getEntries().length,
				performance.getEntriesByType("mark").length,
				performance.getEntriesByName("total", "measure").length);
			performance.clearMarks("start");
			performance.clearMeasures();
			console.log("after-clear", performance.getEntries().length);
		}, 25);
	`}})

	clk.Advance(25 * time.Millisecond)
	s.sync(func() {})
	if !strings.Contains(logs.String(), "log: after-clear ") {
		t.Fatalf("unexpected logs: %s", logs.String())
	}

	want := strings.Join([]string{
		"log: object true true",
		"log: t0 0",
		"log: t1 25",
		"log: measure total measure 0 25",
		// counts includes the seeded navigation entry (Issue #711):
		// 2 marks + 1 measure + 1 navigation = 4, and after clearing
		// one mark and all measures the "end" mark and the
		// navigation entry remain = 2.
		"log: counts 4 2 1",
		"log: after-clear 2",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Issue #566: performance.measure accepts the options form
// ({start, end, duration}) and PerformanceMark objects as points.
func TestPerformanceMeasureOptions566(t *testing.T) {
	clk := newFakeClock()
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, clk, 5*time.Second, defaultMemLimit)
	defer s.close()

	s.run([]Script{{Name: "inline", Source: `
		var bad = [];
		var a = performance.mark("a", {startTime: 10});
		performance.mark("b", {startTime: 40});
		var m1 = performance.measure("o1", {start: "a", end: "b"});
		if (m1.startTime !== 10 || m1.duration !== 30) bad.push("o1 " + m1.startTime + "/" + m1.duration);
		var m2 = performance.measure("o2", {start: a, end: 70});
		if (m2.startTime !== 10 || m2.duration !== 60) bad.push("o2 " + m2.startTime + "/" + m2.duration);
		var m3 = performance.measure("o3", {start: 5, duration: 15});
		if (m3.startTime !== 5 || m3.duration !== 15) bad.push("o3 " + m3.startTime + "/" + m3.duration);
		var m4 = performance.measure("o4", {start: "a"});
		if (m4.startTime !== 10) bad.push("o4 " + m4.startTime);
		var m6 = performance.measure("o6", "a", "b");
		if (m6.startTime !== 10 || m6.duration !== 30) bad.push("o6 legacy");
		var m7 = performance.measure("o7", {end: 70, duration: 20});
		if (m7.startTime !== 50 || m7.duration !== 20) bad.push("o7 " + m7.startTime + "/" + m7.duration);
		var m8 = performance.measure("o8", {start: 1, detail: {x: 9}});
		if (!m8.detail || m8.detail.x !== 9) bad.push("o8 detail");
		function throws(fn) { try { fn(); return false; } catch (e) { return e instanceof TypeError; } }
		if (!throws(function() { performance.measure("e1", {duration: 20}); })) bad.push("e1");
		if (!throws(function() { performance.measure("e2", {start: 10, end: 40, duration: 30}); })) bad.push("e2");
		if (!throws(function() { performance.measure("e3", {start: 1}, "b"); })) bad.push("e3");
		console.log(bad.length === 0 ? "measure-options ok" : "BAD " + bad.join(";"));
	`}})

	if got := logs.String(); !strings.Contains(got, "measure-options ok") {
		t.Fatalf("unexpected logs: %s", got)
	}
}

func TestPerformanceTimingAndNavigation(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()

	s.run([]Script{{Name: "inline", Source: `
		console.log(performance.timing.navigationStart > 0,
			performance.timing.loadEventEnd === performance.timing.navigationStart,
			performance.navigation.type, performance.navigation.TYPE_NAVIGATE);
	`}})
	if got, want := logs.String(), "log: true true 0 0"; got != want {
		t.Errorf("logs = %q, want %q", got, want)
	}
}

// Issue #787: the Performance interface object exists and shares its
// methods with the performance instance.
func TestPerformanceInterface(t *testing.T) {
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<iframe id="f"></iframe>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()

	s.run([]Script{{Name: "inline", Source: `
		console.log("ctor", typeof Performance);
		console.log("same", Performance.prototype.getEntriesByType === performance.getEntriesByType);
		console.log("unbound", Performance.prototype.getEntriesByType("navigation").length);
		console.log("instanceof", performance instanceof Performance);
		try { new Performance(); console.log("new", "no throw"); } catch (e) { console.log("new", e instanceof TypeError); }
		console.log("tag", Object.prototype.toString.call(performance));
		var w = document.getElementById("f").contentWindow;
		console.log("frame", w.Performance.prototype.getEntriesByType("navigation").length);
	`}})
	s.sync(func() {})

	want := strings.Join([]string{
		"log: ctor function",
		"log: same true",
		"log: unbound 1",
		"log: instanceof true",
		"log: new true",
		"log: tag [object Performance]",
		"log: frame 1",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
