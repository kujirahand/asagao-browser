//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// Issue #711: PerformanceObserver. Wikipedia's experiment code
// references the bare identifier and died with a ReferenceError.
func runPerformanceObserver(t *testing.T, src string) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: src}})
	return logs.String()
}

func TestPerformanceObserverMarkDelivery711(t *testing.T) {
	got := runPerformanceObserver(t, `
		console.log("typeof", typeof PerformanceObserver, typeof PerformanceEntry, typeof PerformanceObserverEntryList);
		console.log("supported", PerformanceObserver.supportedEntryTypes.join(","));
		var po = new PerformanceObserver(function(list, observer, dropped) {
			var es = list.getEntries();
			for (var i = 0; i < es.length; i++) console.log("entry", es[i].name, es[i].entryType, es[i].startTime);
			console.log("bytype", list.getEntriesByType("mark").length, list.getEntriesByName("a").length,
				list.getEntriesByName("a", "measure").length, observer === po, dropped.droppedEntriesCount, po.droppedEntriesCount);
		});
		po.observe({entryTypes: ["mark", "measure"]});
		performance.mark("a", {startTime: 3});
		performance.measure("m", {start: 3, duration: 4});
		console.log("sync-after-mark");
	`)
	want := strings.Join([]string{
		"log: typeof function function function",
		"log: supported mark,measure,navigation",
		"log: sync-after-mark",
		"log: entry a mark 3",
		"log: entry m measure 3",
		"log: bytype 1 1 0 true 0 0",
	}, "|")
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestPerformanceObserverTypeFilterAndUnsupported711(t *testing.T) {
	got := runPerformanceObserver(t, `
		var calls = [];
		var po = new PerformanceObserver(function(list) { calls.push(list.getEntries().length); });
		po.observe({entryTypes: ["measure"]});
		performance.mark("x");
		var po2 = new PerformanceObserver(function(list) { calls.push("unsupported-fired"); });
		po2.observe({entryTypes: ["resource", "paint", "longtask"]});
		po2.observe({type: "navigation"});
		console.log("observed-unsupported ok");
		performance.measure("only");
		console.log("sync", calls.length);
	`)
	// The measure reaches po in a microtask after the script; the
	// unsupported-type observer never fires (its navigation observe
	// is not buffered, and the navigation entry predates it).
	want := strings.Join([]string{
		"log: observed-unsupported ok",
		"log: sync 0",
	}, "|")
	if !strings.HasPrefix(got, want) {
		t.Errorf("logs:\n got %s\nwant prefix %s", got, want)
	}
	if strings.Contains(got, "unsupported-fired") {
		t.Errorf("unsupported observer fired: %s", got)
	}
}

func TestPerformanceObserverBufferedNavigation711(t *testing.T) {
	got := runPerformanceObserver(t, `
		var po = new PerformanceObserver(function(list) {
			var es = list.getEntries();
			for (var i = 0; i < es.length; i++) console.log("nav", es[i].entryType, es[i].type, es[i].initiatorType);
		});
		po.observe({type: "navigation", buffered: true});
		console.log("sync");
	`)
	want := strings.Join([]string{
		"log: sync",
		"log: nav navigation navigate navigation",
	}, "|")
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestPerformanceObserverBufferedMarkAndTakeRecords711(t *testing.T) {
	got := runPerformanceObserver(t, `
		performance.mark("early", {startTime: 7});
		var fired = 0;
		var po = new PerformanceObserver(function(list) { fired += list.getEntries().length; });
		po.observe({type: "mark", buffered: true});
		var recs = po.takeRecords();
		console.log("records", recs.length, recs[0].name, recs[0].startTime);
		var po2 = new PerformanceObserver(function(list) { fired += 100; });
		po2.observe({entryTypes: ["mark"]});
		po2.disconnect();
		performance.mark("late");
		console.log("sync", fired);
	`)
	// takeRecords drains the buffered delivery, so the callback
	// never fires for it; the disconnected observer stays silent.
	want := strings.Join([]string{
		"log: records 1 early 7",
		"log: sync 0",
	}, "|")
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

func TestPerformanceObserverErrors711(t *testing.T) {
	got := runPerformanceObserver(t, `
		var bad = [];
		function throws(fn) { try { fn(); return false; } catch (e) { return e instanceof TypeError; } }
		if (!throws(function() { new PerformanceObserver(); })) bad.push("no-callback");
		if (!throws(function() { new PerformanceObserver(42); })) bad.push("bad-callback");
		var po = new PerformanceObserver(function() {});
		if (!throws(function() { po.observe(); })) bad.push("no-options");
		if (!throws(function() { po.observe({}); })) bad.push("empty-options");
		if (!throws(function() { po.observe({entryTypes: []}); })) bad.push("empty-types");
		if (!throws(function() { po.observe({entryTypes: ["mark"], type: "mark"}); })) bad.push("both");
		if (!throws(function() { po.observe(42); })) bad.push("non-object");
		console.log(bad.length === 0 ? "errors ok" : "BAD " + bad.join(","));
	`)
	if !strings.Contains(got, "errors ok") {
		t.Errorf("logs: %s", got)
	}
}

// The Wikipedia shape: feature-detect via supportedEntryTypes,
// then observe; the enrollment code must run without throwing.
func TestPerformanceObserverWikipediaShape711(t *testing.T) {
	got := runPerformanceObserver(t, `
		var enrolled = false;
		if (typeof PerformanceObserver !== "undefined" &&
			PerformanceObserver.supportedEntryTypes.indexOf("navigation") >= 0) {
			var po = new PerformanceObserver(function(list) {
				var nav = list.getEntriesByType("navigation")[0];
				if (nav) enrolled = true;
			});
			po.observe({type: "navigation", buffered: true});
		}
		console.log("detected ok");
	`)
	want := "log: detected ok"
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}

// Review follow-up (Issue #711): a buffered observe() seeds only
// the types named in that call, and repeating it does not deliver
// the same past entry twice.
func TestPerformanceObserverBufferedScope711(t *testing.T) {
	got := runPerformanceObserver(t, `
		performance.mark("mk", {startTime: 1});
		performance.measure("ms", {start: 1, duration: 2});
		var po = new PerformanceObserver(function(list) {
			var es = list.getEntries();
			for (var i = 0; i < es.length; i++) console.log("delivered", es[i].entryType, es[i].name);
		});
		po.observe({type: "mark", buffered: true});
		po.observe({type: "mark", buffered: true});
		console.log("sync done");
	`)
	// Only the mark is seeded (not the measure created before the
	// observe), and only once despite the repeated observe.
	want := strings.Join([]string{
		"log: sync done",
		"log: delivered mark mk",
	}, "|")
	if got != want {
		t.Errorf("logs:\n got %s\nwant %s", got, want)
	}
}
