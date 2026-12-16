//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #837: a classic script with the defer attribute must run after
// the document's classic scripts, not in document position. Yahoo! JAPAN
// loads its app bundle with defer in <head> while an inline script later
// in the body sets window.__store; the bundle reads that state at
// evaluation time and silently skips React hydration when it is missing,
// leaving the SSR placeholder (min-height:25000px) in place forever.
// Before the fix the deferred script observed typeof __store as
// "undefined" and DOMContentLoaded could fire before it ran.
func TestDeferredScriptRunsAfterParsing837(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, `<html><head><script src="app.js" defer></script></head><body><p>x</p><script>window.__store = {browser:{isCGrade:false}}; console.log("body"); document.addEventListener("DOMContentLoaded", function() { console.log("dcl-classic"); });</script></body></html>`)
	scripts := Collect(doc, func(src string) (string, bool) {
		if src == "app.js" {
			return `console.log("defer:" + typeof window.__store);
document.addEventListener("DOMContentLoaded", function() { console.log("dcl"); });`, true
		}
		return "", false
	})
	New().Run(doc, scripts, log)
	got := strings.Join(*out, "|")
	want := "log: body|log: defer:object|log: dcl-classic|log: dcl"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A defer attribute on an inline script is ignored by the HTML spec:
// the script still runs in document position.
func TestInlineDeferAttributeIsIgnored837(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, `<html><head><script defer>console.log("inline");</script></head><body><script>console.log("body");</script></body></html>`)
	scripts := Collect(doc, func(string) (string, bool) { return "", false })
	New().Run(doc, scripts, log)
	got := strings.Join(*out, "|")
	want := "log: inline|log: body"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
