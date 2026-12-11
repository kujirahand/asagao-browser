//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// Issue #569: DOM interface prototypes carry Symbol.toStringTag, so
// Object.prototype.toString.call(el) names the element's interface
// ("[object HTMLDivElement]") instead of "[object Object]". Libraries
// such as Tippy.js classify values exactly this way; without it an
// element falls through to querySelectorAll and throws.
func TestInterfacesToStringTag(t *testing.T) {
	logs := &syncLog{}
	doc := parseDoc(t, `<div id="d">x</div><main id="m">y</main><span id="s">z</span>`)
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var ts = Object.prototype.toString;
		console.log("div", ts.call(document.querySelector("div")));
		console.log("main", ts.call(document.querySelector("main")));
		console.log("span", ts.call(document.querySelector("span")));
		console.log("body", ts.call(document.body));
		console.log("a", ts.call(document.createElement("a")));
		console.log("input", ts.call(document.createElement("input")));
		console.log("script", ts.call(document.createElement("script")));
		console.log("section", ts.call(document.createElement("section")));
		console.log("col", ts.call(document.createElement("col")));
		console.log("time", ts.call(document.createElement("time")));
		console.log("fragment", ts.call(new DocumentFragment()));
		console.log("div-tag", document.querySelector("div")[Symbol.toStringTag]);
		console.log("instanceof", document.querySelector("div") instanceof HTMLDivElement,
			document.querySelector("main") instanceof HTMLMainElement,
			document.querySelector("main") instanceof HTMLElement);
	`}})
	s.sync(func() {})
	got := logs.String()
	for _, want := range []string{
		"log: div [object HTMLDivElement]",
		"log: main [object HTMLMainElement]",
		"log: span [object HTMLSpanElement]",
		"log: body [object HTMLBodyElement]",
		"log: a [object HTMLAnchorElement]",
		"log: input [object HTMLInputElement]",
		"log: script [object HTMLScriptElement]",
		"log: section [object HTMLElement]",
		"log: col [object HTMLTableColElement]",
		"log: time [object HTMLTimeElement]",
		"log: fragment [object DocumentFragment]",
		"log: div-tag HTMLDivElement",
		"log: instanceof true true true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs: %s", want, got)
		}
	}
}
