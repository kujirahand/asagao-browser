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
		"log: counts 3 2 1",
		"log: after-clear 1",
	}, "|")
	if got := logs.String(); got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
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
