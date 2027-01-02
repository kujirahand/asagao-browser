//go:build asagao_js

package scripting

import (
	"math"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// IntersectionObserver tests (Issue #374). The harness mirrors the
// MutationObserver tests: a first job registers the observer, and
// assertions read what the callback recorded into globals after
// the delivery microtask checkpoint.

const intersectionDoc = `<html><body><div id="box"><p id="kid">hello</p></div><div id="far"></div></body></html>`

func evalIntersection(t *testing.T, ts *testSession, src string) string {
	t.Helper()
	got, _, err := ts.eval(src, "intersection-test")
	if err != nil {
		t.Fatalf("eval %q: %v (logs %s)", src, err, ts.logs.String())
	}
	return got
}

// Headless (no geometry provider): a connected target is reported
// fully intersecting, asynchronously, exactly once.
func TestIntersectionObserverHeadless374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	ts.run([]Script{{Name: "s", Source: `
var calls = [];
var ob = new IntersectionObserver(function(entries, observer) {
  calls.push({ n: entries.length, self: observer === ob,
    hit: entries[0].isIntersecting, ratio: entries[0].intersectionRatio,
    target: entries[0].target.id, rootW: entries[0].rootBounds.width });
});
ob.observe(document.getElementById("kid"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `calls.length + "|" + calls[0].n + "|" + calls[0].self + "|" +
		calls[0].hit + "|" + calls[0].ratio + "|" + calls[0].target + "|" + calls[0].rootW`)
	if want := "1|1|true|true|1|kid|1024"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// unobserve and disconnect before the first checkpoint keep the
// entries from ever being delivered.
func TestIntersectionObserverStop374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push("a:" + e.target.id); });
});
ob.observe(document.getElementById("kid"));
ob.observe(document.getElementById("far"));
ob.unobserve(document.getElementById("far"));
var ob2 = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push("b:" + e.target.id); });
});
ob2.observe(document.getElementById("kid"));
ob2.disconnect();
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "a:kid"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Options: rootMargin is normalized to four values, thresholds are
// sorted and deduplicated, and invalid values throw.
func TestIntersectionObserverOptions374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	ts.run([]Script{{Name: "s", Source: `
var out = [];
var a = new IntersectionObserver(function(){}, { rootMargin: "10px", threshold: [0.5, 0.25, 0.5] });
out.push(a.rootMargin + "|" + a.thresholds.join(",") + "|" + a.root);
var b = new IntersectionObserver(function(){}, { rootMargin: "10px 20%" });
out.push(b.rootMargin);
try { new IntersectionObserver(function(){}, { threshold: 1.5 }); out.push("no-throw"); }
catch (e) { out.push(e.name); }
try { new IntersectionObserver(function(){}, { rootMargin: "10em" }); out.push("no-throw"); }
catch (e) { out.push(e.name); }
try { new IntersectionObserver(42); out.push("no-throw"); }
catch (e) { out.push(e.name); }
var result = out.join("|");
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `result`)
	want := "10px 10px 10px 10px|0.25,0.5|null|10px 20% 10px 20%|RangeError|TypeError|TypeError"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// With geometry installed, ratios come from the real rects: fully
// inside, fully outside, and half-clipped at the viewport edge.
// Re-evaluation after the geometry changes reports the crossing.
func TestIntersectionObserverGeometry374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	kid := findByID(ts.doc.Body, "kid")
	far := findByID(ts.doc.Body, "far")
	if kid == nil || far == nil {
		t.Fatal("test document nodes not found")
	}
	rects := map[*dom.Node]Geometry{
		kid: {X: 0, Y: 0, Width: 100, Height: 100},
		far: {X: 0, Y: 1000, Width: 100, Height: 100},
	}
	ts.setGeometry(func(n *dom.Node) Geometry { return rects[n] })
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push(e.target.id + ":" + e.isIntersecting + ":" + e.intersectionRatio); });
}, { threshold: [0, 0.5, 1] });
ob.observe(document.getElementById("kid"));
ob.observe(document.getElementById("far"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "kid:true:1|far:false:0"; got != want {
		t.Fatalf("first delivery: got %q, want %q", got, want)
	}
	// Move "far" half into the viewport: y=718 with height 100
	// shows 50 of 100 px at the default 768px viewport edge. The
	// re-evaluation queues an entry; takeRecords drains it before
	// the delivery checkpoint, so the callback must not fire.
	rects[far] = Geometry{X: 0, Y: 718, Width: 100, Height: 100}
	ts.evaluateIntersectionObservers()
	got = evalIntersection(t, ts, `var r = ob.takeRecords();
		r.length + "|" + r[0].target.id + ":" + r[0].isIntersecting + ":" + r[0].intersectionRatio +
		"|seen=" + seen.join("|")`)
	if want := "1|far:true:0.5|seen=kid:true:1|far:false:0"; got != want {
		t.Errorf("takeRecords phase: got %q, want %q", got, want)
	}
	// Moving it back out crosses the state again and is delivered
	// to the callback normally. The delivery lands at the next
	// job's microtask checkpoint, so flush with a throwaway eval
	// before reading (the MutationObserver tests do the same).
	rects[far] = Geometry{X: 0, Y: 1000, Width: 100, Height: 100}
	ts.evaluateIntersectionObservers()
	evalIntersection(t, ts, `0`)
	got = evalIntersection(t, ts, `seen.join("|")`)
	if want := "kid:true:1|far:false:0|far:false:0"; got != want {
		t.Errorf("after move out: got %q, want %q", got, want)
	}
}

// A root element bounds the intersection instead of the viewport.
func TestIntersectionObserverRootElement374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	box := findByID(ts.doc.Body, "box")
	kid := findByID(ts.doc.Body, "kid")
	far := findByID(ts.doc.Body, "far")
	rects := map[*dom.Node]Geometry{
		box: {X: 0, Y: 0, Width: 200, Height: 200},
		kid: {X: 10, Y: 10, Width: 50, Height: 50},
		far: {X: 0, Y: 500, Width: 50, Height: 50},
	}
	ts.setGeometry(func(n *dom.Node) Geometry { return rects[n] })
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push(e.target.id + ":" + e.isIntersecting); });
}, { root: document.getElementById("box") });
ob.observe(document.getElementById("kid"));
ob.observe(document.getElementById("far"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "kid:true|far:false"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// rootMargin expands the root bounds: a target just below the
// viewport is outside it, but inside with rootMargin. Percentages
// resolve against the root width on all four sides (CSS margin
// semantics), so 10% of the 1024px-wide viewport adds 102.4px at
// the bottom, not 76.8px (10% of the height).
func TestIntersectionObserverRootMargin374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	far := findByID(ts.doc.Body, "far")
	rects := map[*dom.Node]Geometry{
		far: {X: 0, Y: 850, Width: 50, Height: 10},
	}
	ts.setGeometry(func(n *dom.Node) Geometry { return rects[n] })
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var plain = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push("plain:" + e.isIntersecting); });
});
plain.observe(document.getElementById("far"));
var margined = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) {
    seen.push("pct:" + e.isIntersecting + ":" + (Math.abs(e.rootBounds.height - 972.8) < 0.01));
  });
}, { rootMargin: "10%" });
margined.observe(document.getElementById("far"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "plain:false|pct:true:true"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Edge contact counts as intersecting with ratio 0: a target whose
// top edge sits exactly on the viewport's bottom edge intersects;
// one 1px lower does not.
func TestIntersectionObserverEdgeTouch374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	kid := findByID(ts.doc.Body, "kid")
	far := findByID(ts.doc.Body, "far")
	rects := map[*dom.Node]Geometry{
		kid: {X: 0, Y: 768, Width: 100, Height: 100},
		far: {X: 0, Y: 769, Width: 100, Height: 100},
	}
	ts.setGeometry(func(n *dom.Node) Geometry { return rects[n] })
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push(e.target.id + ":" + e.isIntersecting + ":" + e.intersectionRatio); });
});
ob.observe(document.getElementById("kid"));
ob.observe(document.getElementById("far"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "kid:true:0|far:false:0"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// With an element root, a target outside the root's subtree never
// intersects it, even when the rects overlap.
func TestIntersectionObserverRootContainment374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	box := findByID(ts.doc.Body, "box")
	far := findByID(ts.doc.Body, "far")
	rects := map[*dom.Node]Geometry{
		box: {X: 0, Y: 0, Width: 200, Height: 200},
		far: {X: 10, Y: 10, Width: 50, Height: 50},
	}
	ts.setGeometry(func(n *dom.Node) Geometry { return rects[n] })
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push(e.target.id + ":" + e.isIntersecting); });
}, { root: document.getElementById("box") });
ob.observe(document.getElementById("far"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "far:false"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Entries are delivered in observe() order, not document order:
// observing "far" before "kid" reports far first. (Delivery used
// to iterate a Go map, which made the order — and this package's
// multi-target tests — nondeterministic.)
func TestIntersectionObserverObserveOrder374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new IntersectionObserver(function(entries) {
  entries.forEach(function(e) { seen.push(e.target.id); });
});
ob.observe(document.getElementById("far"));
ob.observe(document.getElementById("kid"));
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `seen.join("|")`)
	if want := "far|kid"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Unobserving the last target drops the session registration, so
// the observer is not retained for the rest of the page's life.
func TestIntersectionObserverUnobserveUnregisters374(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	ts.run([]Script{{Name: "s", Source: `
var ob = new IntersectionObserver(function() {});
ob.observe(document.getElementById("kid"));
ob.observe(document.getElementById("far"));
ob.unobserve(document.getElementById("kid"));
`}})
	ts.waitJob(t)
	if n := len(ts.ioObservers); n != 1 {
		t.Fatalf("after partial unobserve: %d observers registered, want 1", n)
	}
	evalIntersection(t, ts, `ob.unobserve(document.getElementById("far")); "done"`)
	if n := len(ts.ioObservers); n != 0 {
		t.Errorf("after last unobserve: %d observers registered, want 0", n)
	}
}

// IntersectionObserverEntry exists as a global constructor whose
// prototype carries the entry attributes, and delivered entries are
// instances of it (Issue #837). Pages that bundle the IO polyfill
// feature-detect exactly this surface ('IntersectionObserverEntry'
// in window, 'intersectionRatio' / 'isIntersecting' in its
// prototype); without it the polyfill replaces the native observer
// and, computing a 0x0 root rect here, never fires — which left
// Yahoo's stream module unloaded behind a min-height:25000px
// placeholder.
func TestIntersectionObserverEntryGlobal837(t *testing.T) {
	ts := newTestSession(t, intersectionDoc)
	ts.run([]Script{{Name: "s", Source: `
var out = [];
out.push(typeof IntersectionObserverEntry);
out.push("IntersectionObserverEntry" in window);
out.push("isIntersecting" in IntersectionObserverEntry.prototype);
out.push("intersectionRatio" in IntersectionObserverEntry.prototype);
out.push("boundingClientRect" in IntersectionObserverEntry.prototype);
out.push("rootBounds" in IntersectionObserverEntry.prototype);
out.push("intersectionRect" in IntersectionObserverEntry.prototype);
out.push("target" in IntersectionObserverEntry.prototype);
out.push("time" in IntersectionObserverEntry.prototype);
out.push(IntersectionObserverEntry.prototype.isIntersecting);
out.push(IntersectionObserverEntry.prototype.intersectionRatio);
out.push(IntersectionObserverEntry.prototype.target);
out.push(Object.getOwnPropertyDescriptor(IntersectionObserverEntry, "prototype").writable);
var made = new IntersectionObserverEntry({ isIntersecting: true, intersectionRatio: 0.5 });
out.push(Object.keys(made).length);
out.push(made instanceof IntersectionObserverEntry);
out.push(made.isIntersecting + "|" + made.intersectionRatio + "|" + made.time);
try { IntersectionObserverEntry({}); out.push("no-throw"); }
catch (e) { out.push(e.name); }
var delivered = null;
var ob = new IntersectionObserver(function(entries) { delivered = entries[0]; });
ob.observe(document.getElementById("kid"));
var result = out.join("|");
`}})
	ts.waitJob(t)
	got := evalIntersection(t, ts, `result + "|" + (delivered instanceof IntersectionObserverEntry) +
		"|" + delivered.target.id + "|" + delivered.isIntersecting + "|" + delivered.intersectionRatio +
		"|" + delivered.type`)
	want := "function|true|true|true|true|true|true|true|true|false|0||false|0|true|true|0.5|0|TypeError|true|kid|true|1|IntersectionObserverEntry"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A target inside the root has a ratio of exactly 1 whatever its
// fractional position and size, so that a threshold of 1 is reached (WPT
// intersection-ratio-with-fractional-bounds-2).
func TestIntersectionRatioFractionalBounds(t *testing.T) {
	for i := range 2000 {
		x, y := float64(i)*0.1+8, float64(i)*0.7+1.0/3
		target := intersectionRect{x: x, y: y, width: 32.2 + float64(i)/7, height: 50.3 + float64(i)/11}
		// Root edges that meet the target's, give or take one rounding.
		for _, root := range []intersectionRect{
			{width: 1e5, height: 1e5},
			target,
			{x: x, y: y, width: math.Nextafter(target.width, 0), height: math.Nextafter(target.height, 0)},
		} {
			if ok, ratio := intersectionResult(target, root); !ok || ratio != 1 {
				t.Fatalf("target %+v in %+v: %v, ratio %v, want 1", target, root, ok, ratio)
			}
		}
	}
	target := intersectionRect{x: 10, y: 10, width: 100, height: 100}
	for _, tc := range []struct {
		root intersectionRect
		want float64
	}{
		{intersectionRect{x: 0, y: 0, width: 60, height: 200}, 0.5},
		{intersectionRect{x: 20, y: 20, width: 50, height: 50}, 0.25},
		{intersectionRect{x: 110, y: 0, width: 50, height: 200}, 0},
	} {
		if ok, ratio := intersectionResult(target, tc.root); !ok || ratio != tc.want {
			t.Errorf("root %+v: %v, ratio %v, want %v", tc.root, ok, ratio, tc.want)
		}
	}
}
