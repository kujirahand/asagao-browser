//go:build wpt

package wpttest

import "testing"

// TestIsCrashTest pins the crashtest classification to WPT's own
// rule (tools/manifest/sourcefile.py, name_is_crashtest): the type
// flag after the last "-" must be exactly "crash". Names that
// merely contain "crash" — most importantly the testharness test
// remove-and-adopt-thcrash.html, whose type flag is "thcrash" —
// must not be classified as crashtests, or their real subtest
// results would be thrown away.
func TestIsCrashTest(t *testing.T) {
	crash := []string{
		"DOMImplementation-createDocument-with-null-browsing-context-crash.html",
		"DOMImplementation-createHTMLDocument-with-null-browsing-context-crash.html",
		"MutationObserver-nested-crash.html",
		"Node-cloneNode-on-inactive-document-crash.html",
		"node-appendchild-crash.html",
		"replaceWith-document-element-crash.html",
		"insertBefore-iframe-crash.html",
		"keypress-dispatch-crash.html",
		"replace-event-listener-null-browsing-context-crash.html",
		// A "."-separated meta flag after the type flag is dropped,
		// as in WPT's type_flag computation.
		"hypothetical-crash.sub.html",
	}
	for _, name := range crash {
		if !isCrashTest(name) {
			t.Errorf("isCrashTest(%q) = false, want true", name)
		}
	}
	notCrash := []string{
		"remove-and-adopt-thcrash.html",
		"MutationObserver-callback-arguments.html",
		"Node-cloneNode.html",
		"crash.html",
		"Document-URL.html",
	}
	for _, name := range notCrash {
		if isCrashTest(name) {
			t.Errorf("isCrashTest(%q) = true, want false", name)
		}
	}
}
