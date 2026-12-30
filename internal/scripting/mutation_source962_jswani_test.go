//go:build asagao_js

package scripting

import (
	"testing"
)

// Issue #962: transient registered observers must be told apart by
// their source (the normal registration they were created from).
// These tests were written before the fix and failed on the old
// code, whose addTransientRegs deduplicated only on
// (transient, target).

const mutation962Doc = `<html><body><div id="root"><div id="mid"><p id="kid">hello</p></div></div></body></html>`

func setupMutation962(t *testing.T) *testSession {
	t.Helper()
	ts := newTestSession(t, mutation962Doc)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { seen.push(r.type + ":" + (r.attributeName || "") + "@" + r.target.id); });
});
var root = document.getElementById("root");
var mid = document.getElementById("mid");
ob.observe(root, { subtree: true, attributes: true });
ob.observe(mid, { subtree: true, childList: true });
`}})
	ts.waitJob(t)
	return ts
}

// Harm 1: two registrations with different options cover the same
// removal. The removed node must keep one transient registration
// per source, so an attribute change (covered only by the root
// registration) and a child addition (covered only by the mid
// registration) are both reported on the removed node. The old
// code kept only the first transient registration, so the
// childList change on the removed node was lost.
func TestMutationTransientSourceDistinctOptions(t *testing.T) {
	ts := setupMutation962(t)
	evalMutation(t, ts, `
var kid = document.getElementById("kid");
mid.removeChild(kid);
kid.setAttribute("title", "gone");
kid.appendChild(document.createElement("em"));
"done"`)
	got := evalMutation(t, ts, `seen.join(",")`)
	want := "childList:@mid,attributes:title@kid,childList:@kid"
	if got != want {
		t.Errorf("transient records with distinct sources = %q, want %q", got, want)
	}
}

// Source propagation: a transient registration created from
// another transient registration carries the original source over.
// Here kid is removed from the observed subtree (transient on kid,
// source = the root registration), then grand is removed from kid
// before delivery (transient on grand, created from kid's
// transient). Re-observing root must remove grand's transient too:
// the attribute change made before the re-observe is reported,
// the ones made after it are not. If the second transient kept a
// wrong source (e.g. the transient's own nonexistent id), its
// attribute record after the re-observe would leak through.
func TestMutationTransientSourcePropagatesThroughTransient(t *testing.T) {
	ts := newTestSession(t, `<html><body><div id="root"><div id="mid"><p id="kid"><span id="grand">x</span></p></div></div></body></html>`)
	ts.run([]Script{{Name: "s", Source: `
var seen = [];
var ob = new MutationObserver(function(records) {
  records.forEach(function(r) { seen.push(r.type + ":" + (r.attributeName || "") + "@" + r.target.id); });
});
var root = document.getElementById("root");
ob.observe(root, { subtree: true, childList: true, attributes: true });
`}})
	ts.waitJob(t)
	evalMutation(t, ts, `
var mid = document.getElementById("mid");
var kid = document.getElementById("kid");
var grand = document.getElementById("grand");
mid.removeChild(kid);
kid.removeChild(grand);
grand.setAttribute("title", "before");
ob.observe(root, { subtree: true, childList: true, attributes: true });
grand.setAttribute("title", "after");
kid.setAttribute("title", "after");
"done"`)
	got := evalMutation(t, ts, `seen.join(",")`)
	want := "childList:@mid,childList:@kid,attributes:title@grand"
	if got != want {
		t.Errorf("transient source propagation records = %q, want %q", got, want)
	}
}

// Harm 2: re-observing a target replaces its registration and, per
// the DOM spec's observe() steps, removes only the transient
// registered observers whose source is that registration. The old
// code removed none, so the stale attributes transient survived
// until delivery; a source-blind removal would also have dropped
// the mid registration's transient, losing the childList record.
func TestMutationTransientSourceReobserveRemovesOnlySourced(t *testing.T) {
	ts := setupMutation962(t)
	evalMutation(t, ts, `
var kid = document.getElementById("kid");
mid.removeChild(kid);
ob.observe(root, { subtree: true, childList: true });
kid.setAttribute("title", "gone");
kid.appendChild(document.createElement("em"));
"done"`)
	got := evalMutation(t, ts, `seen.join(",")`)
	want := "childList:@mid,childList:@kid"
	if got != want {
		t.Errorf("transient records after re-observe = %q, want %q", got, want)
	}
}
