//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// The frame Window inherits the main global object (Issue #787 follow-up).
func TestFrameWindowInheritsGlobals(t *testing.T) {
	_, logs := frameSession(t, `<iframe id="f"></iframe>`, `
		var w = document.getElementById("f").contentWindow;
		var names = ["fetch", "MutationObserver", "MessageChannel", "TextEncoder", "performance", "XMLHttpRequest"];
		var missing = names.filter(function (n) { return typeof w[n] === "undefined"; });
		console.log("missing", missing.join(",") || "none");
		console.log("same-ctor", w.MutationObserver === MutationObserver);
		console.log("doc-own", w.document === document.getElementById("f").contentDocument, w.document !== document);
		console.log("own-parent", w.parent === window);
	`)
	wantLogs(t, logs, "log: missing none", "log: same-ctor true",
		"log: doc-own true true", "log: own-parent true")
}

func TestMessagePortGlobal(t *testing.T) {
	got := runMessageChannel(t, `
		console.log("ctor", typeof MessagePort, typeof MessagePort.prototype.postMessage);
		var ch = new MessageChannel();
		console.log("instanceof", ch.port1 instanceof MessagePort);
		ch.port2.onmessage = function (e) { console.log("got " + e.data); };
		MessagePort.prototype.postMessage.call(ch.port1, "x");
		try { MessagePort.prototype.postMessage.call({}, "y"); } catch (e) { console.log("illegal", e instanceof TypeError); }
	`)
	for _, want := range []string{"log: ctor function function", "log: instanceof true",
		"log: got x", "log: illegal true"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs: %s", want, got)
		}
	}
}
