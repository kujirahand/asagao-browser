//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// A failed element stays "failed": re-inserting it must not retry the
// constructor (the error is logged once, not once per insertion).
func TestCustomElementsCtorThrowsNoRetry(t *testing.T) {
	got := runCustomElements(t, `<x-z id="z"></x-z>`, `
		class Z extends HTMLElement {
			constructor() { super(); throw new Error("boom"); }
			connectedCallback() { console.log("conn"); }
		}
		customElements.define("x-z", Z);
		var el = document.getElementById("z");
		el.remove();
		document.body.appendChild(el);
		el.remove();
		document.body.appendChild(el);
		console.log("end");
	`)
	if n := strings.Count(got, "boom"); n != 1 {
		t.Errorf("constructor error logged %d times, want 1:\n%s", n, got)
	}
	checkCE(t, onlyLogs(got), "log: end")
}
