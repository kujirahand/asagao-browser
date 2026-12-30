//go:build asagao_js

package scripting

import (
	"strconv"
	"testing"
)

// TestCustomElementsUnboundedReactionNesting reproduces WPT
// custom-elements/many-slots-crash.html, which hung the WPT run once
// the lifecycle became shadow-including (Issue #980): every
// connectedCallback attaches a shadow root and inserts a fresh clone
// holding another instance of the element, which is connected through
// the shadow root and so upgrades and connects in turn. The recursion
// has no natural end (browsers stop it at the JS stack limit with a
// RangeError); the session must stop it at ceMaxReactionDepth, report
// the RangeError once, and carry on with the script.
func TestCustomElementsUnboundedReactionNesting(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		var depth = 0;
		var tpl = document.createElement('template');
		tpl.innerHTML = '<x-nest></x-nest>';
		class XNest extends HTMLElement {
			connectedCallback() {
				depth++;
				this.attachShadow({mode: 'open'}).appendChild(document.importNode(tpl.content, true));
			}
		}
		customElements.define('x-nest', XNest);
		document.body.appendChild(document.createElement('x-nest'));
		console.log(depth);
		var inner = document.body.lastChild, levels = 0;
		while (inner && inner.shadowRoot) {
			levels++;
			inner = inner.shadowRoot.firstChild;
		}
		console.log(levels, inner && inner.localName);
		console.log('after');
	`)
	max := strconv.Itoa(ceMaxReactionDepth)
	checkCE(t, got,
		"error: custom element <x-nest>: RangeError: Maximum call stack size exceeded (custom element reactions nested more than "+max+" deep)",
		"log: "+max,
		"log: "+max+" x-nest",
		"log: after")
}
