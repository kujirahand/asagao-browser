//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #492: ResizeObserver. Yahoo! News' article bundle creates
// one in componentDidMount and the missing constructor killed the
// React tree.
func runResizeObserver(t *testing.T, src string) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<div id="a">x</div><div id="b">y</div>`), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: src}})
	return logs.String()
}

func TestResizeObserverInitialDelivery(t *testing.T) {
	got := runResizeObserver(t, `
		var ro = new ResizeObserver(function(entries, observer) {
			for (var i = 0; i < entries.length; i++) {
				var e = entries[i];
				console.log("entry", e.target.id, e.contentRect.width, e.contentRect.height,
					e.borderBoxSize[0].inlineSize, e.contentBoxSize[0].blockSize,
					e.devicePixelContentBoxSize.length, observer === ro);
			}
		});
		ro.observe(document.getElementById("a"));
		ro.observe(document.getElementById("b"), {box: "border-box"});
		console.log("sync", typeof ResizeObserver);
	`)
	want := []string{
		"log: sync function",
		"log: entry a 0 0 0 0 1 true",
		"log: entry b 0 0 0 0 1 true",
	}
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

func TestResizeObserverUnobserveDisconnectTakeRecords(t *testing.T) {
	got := runResizeObserver(t, `
		var calls = 0;
		var ro = new ResizeObserver(function(entries) { calls++; console.log("cb", entries.length, entries[0].target.id); });
		var a = document.getElementById("a");
		ro.observe(a);
		ro.unobserve(a);
		ro.observe(a);
		var recs = ro.takeRecords();
		console.log("records", recs.length);
		ro.disconnect();
		ro.observe(document.getElementById("b"));
		console.log("done", calls);
	`)
	// Microtasks run after the script, by which time #a has been
	// unobserved, re-observed and disconnected again: only the
	// post-disconnect observe of #b remains, and it delivers once.
	// takeRecords runs before any delivery, so it is empty.
	want := []string{
		"log: records 0",
		"log: done 0",
		"log: cb 1 b",
	}
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

// Re-evaluation must not re-deliver an unchanged size (the
// headless 0x0 case stored an unreported size and fired on every
// checkpoint — Sol review, Issue #492). The checkpoints used here
// (viewport changes, runJob ends) do not depend on a
// MutationObserver being registered.
func TestResizeObserverNoRedeliveryAcrossCheckpoints(t *testing.T) {
	ts := newTestSession(t, `<div id="a">x</div>`)
	a := findByID(ts.doc.Body, "a")
	if a == nil {
		t.Fatal("test document node not found")
	}
	width := 100.0
	ts.setGeometry(func(n *dom.Node) Geometry {
		if n == a {
			return Geometry{Width: width, Height: 10, ClientWidth: width, ClientHeight: 10}
		}
		return Geometry{}
	})
	ts.run([]Script{{Name: "s", Source: `
var calls = 0;
var ro = new ResizeObserver(function() { calls++; });
ro.observe(document.getElementById("a"));
`}})
	ts.waitJob(t)
	if got := evalIntersection(t, ts, `"" + calls`); got != "1" {
		t.Fatalf("after observe: calls = %q, want 1", got)
	}
	// Re-evaluations with no size change (here via viewport
	// changes, one of the evaluation checkpoints) deliver nothing.
	ts.setViewport(800, 600)
	ts.waitJob(t)
	ts.setViewport(900, 600)
	ts.waitJob(t)
	if got := evalIntersection(t, ts, `"" + calls`); got != "1" {
		t.Fatalf("after idle re-evaluations: calls = %q, want 1", got)
	}
	// A size change is picked up at the next re-evaluation.
	width = 300
	ts.setViewport(1000, 600)
	ts.waitJob(t)
	if got := evalIntersection(t, ts, `"" + calls`); got != "2" {
		t.Fatalf("after resize re-evaluation: calls = %q, want 2", got)
	}
}

func TestResizeObserverWithGeometry(t *testing.T) {
	ts := newTestSession(t, `<div id="a">x</div>`)
	a := findByID(ts.doc.Body, "a")
	if a == nil {
		t.Fatal("test document node not found")
	}
	size := Geometry{X: 5, Y: 7, Width: 120, Height: 40, ClientWidth: 110, ClientHeight: 30}
	ts.setGeometry(func(n *dom.Node) Geometry {
		if n == a {
			return size
		}
		return Geometry{}
	})
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ro = new ResizeObserver(function(entries) {
  entries.forEach(function(e) {
    seen.push(e.target.id + ":" + e.contentRect.width + "x" + e.contentRect.height +
      ":" + e.borderBoxSize[0].inlineSize + "x" + e.borderBoxSize[0].blockSize);
  });
});
ro.observe(document.getElementById("a"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "a:110x30:120x40"; got != want {
		t.Fatalf("first delivery: got %q, want %q", got, want)
	}
	// A size change is reported on re-evaluation (here queued by a
	// second observe() call); the same size again is not.
	size = Geometry{Width: 200, Height: 40, ClientWidth: 190, ClientHeight: 30}
	ts.run([]Script{{Name: "s2", Source: `
ro.observe(document.getElementById("a"));
`}})
	ts.waitJob(t)
	got = evalIntersection(t, ts, `seen.join("|")`)
	if want := "a:110x30:120x40|a:190x30:200x40"; got != want {
		t.Fatalf("after resize: got %q, want %q", got, want)
	}
}
