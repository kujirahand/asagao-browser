//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

// Issue #702: Wikipedia's search box is mounted by a Vue app
// (mediawiki.codex.typeaheadSearch). Vue's mount helper computes the
// namespace with `el instanceof SVGElement`, which throws a
// ReferenceError when SVGElement is not a global — after Vue has
// already cleared the mount target's contents. The server-rendered
// search form was wiped and never came back, so the 🔍 toggle opened
// an empty box. SVGElement / MathMLElement must exist as globals and
// SVG / MathML elements must carry them in their prototype chain.
func TestSVGAndMathMLInterfaces702(t *testing.T) {
	logs := &syncLog{}
	doc := parseDoc(t, `<div id="d">x</div>`+
		`<svg id="s" viewBox="0 0 10 10"><circle id="c" r="4"/><path id="p" d="M0 0"/><cursor id="cur"/></svg>`+
		`<math id="m"><mi id="mi">x</mi><annotation-xml id="ax" encoding="text/html"><span>note</span></annotation-xml></math>`)
	s := startSession(doc, nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var svg = document.getElementById("s"), div = document.getElementById("d"),
		    math = document.getElementById("m"), circle = document.getElementById("c");
		console.log("typeof", typeof SVGElement, typeof MathMLElement);
		console.log("svg", svg instanceof SVGElement, svg instanceof Element,
			svg instanceof HTMLElement, svg instanceof Node);
		console.log("circle", circle instanceof SVGElement,
			document.getElementById("cur") instanceof SVGElement,
			document.getElementById("ax") instanceof MathMLElement);
		console.log("div", div instanceof SVGElement, div instanceof MathMLElement,
			div instanceof HTMLElement);
		console.log("math", math instanceof MathMLElement, math instanceof SVGElement,
			math instanceof HTMLElement, document.getElementById("mi") instanceof MathMLElement);
		console.log("tags", Object.prototype.toString.call(svg),
			Object.prototype.toString.call(math), Object.prototype.toString.call(div));
		// The exact helper Vue runs before mounting (vue's getNamespace):
		function sh(e){ return e instanceof SVGElement ? "svg" :
			"function" == typeof MathMLElement && e instanceof MathMLElement ? "mathml" : "none"; }
		console.log("sh", sh(div), sh(svg), sh(math));
		try { new SVGElement(); console.log("ctor", "no-throw"); }
		catch (e) { console.log("ctor", e instanceof TypeError); }
	`}})
	s.sync(func() {})
	got := logs.String()
	for _, want := range []string{
		"log: typeof function function",
		"log: svg true true false true",
		"log: circle true true true",
		"log: div false false true",
		"log: math true false false true",
		"log: tags [object SVGElement] [object MathMLElement] [object HTMLDivElement]",
		"log: sh none svg mathml",
		"log: ctor true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs: %s", want, got)
		}
	}
}
