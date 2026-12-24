//go:build asagao_js

package scripting

import "testing"

// Regression tests for the three Go panics found by the WPT
// measurement of custom-elements / shadow-dom (Issues #924, #925,
// PR #950). Each test drives one panic input; before the fix the
// test process died with a Go panic instead of completing.

// Issue #924: customElements.define must convert observedAttributes
// as a WebIDL sequence<DOMString>: a non-iterable value is a
// TypeError, an uncallable @@iterator is a TypeError, and an
// exception thrown while iterating is rethrown as-is. None of these
// may panic the Go process (the old code read "length" off the value
// and called ToInteger on undefined).
func TestWPT924DefineObservedAttributesConversion(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		function tryDefine(name, ctor) {
			try { customElements.define(name, ctor); console.log("ok", name); }
			catch (e) { console.log(e.name, name); }
		}
		class A extends HTMLElement { attributeChangedCallback() {} }
		A.observedAttributes = 1;
		tryDefine("x-num", A);
		class B extends HTMLElement { attributeChangedCallback() {} }
		B.observedAttributes = { [Symbol.iterator]: 1 };
		tryDefine("x-baditer", B);
		var err = { name: "SomeError" };
		class C extends HTMLElement { attributeChangedCallback() {} }
		C.observedAttributes = { [Symbol.iterator]: function*() { yield "foo"; throw err; } };
		tryDefine("x-throwiter", C);
	`)
	checkCE(t, got,
		"log: TypeError x-num", "log: TypeError x-baditer", "log: SomeError x-throwiter")
}

// Issue #924: a non-Array iterable observedAttributes must be
// honoured (attribute-changed-callback.html uses a generator
// object): only the yielded names trigger attributeChangedCallback.
func TestWPT924DefineObservedAttributesIterable(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		class It extends HTMLElement {
			attributeChangedCallback(n) { console.log("cb", n); }
		}
		It.observedAttributes = { [Symbol.iterator]: function*() { yield "lang"; yield "style"; } };
		customElements.define("x-it", It);
		var el = document.createElement("x-it");
		document.body.appendChild(el);
		el.setAttribute("lang", "en");
		el.setAttribute("title", "t");
		el.setAttribute("style", "color:red");
	`)
	checkCE(t, got, "log: cb lang", "log: cb style")
}

// Issue #925: HTMLSlotElement.assignedNodes / assignedElements take
// an optional dictionary; passing null, omitting it, or passing an
// object without a "flatten" member (the WPT interface test passes
// {flattened: ...}) all mean flatten=false. The old code called
// ToBoolean on the invalid Value that Get("flatten") returns for a
// plain object without that property and panicked at
// dom_jswani.go's assignedNodes (and the same pattern in
// assignedElements).
func TestWPT925AssignedNodesNullOptions(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		var shadowHost = document.createElement('div');
		var shadowRoot = shadowHost.attachShadow({mode: 'open'});
		var slotElement = document.createElement('slot');
		shadowRoot.appendChild(slotElement);
		console.log("null", slotElement.assignedNodes(null).length);
		console.log("none", slotElement.assignedNodes().length);
		console.log("undef", slotElement.assignedNodes(undefined).length);
		console.log("obj", slotElement.assignedNodes({flattened: false}).length);
		console.log("empty-obj", slotElement.assignedNodes({}).length);
		console.log("elems-obj", slotElement.assignedElements({flattened: true}).length);
		console.log("elems-null", slotElement.assignedElements(null).length);
	`)
	checkCE(t, got,
		"log: null 0", "log: none 0", "log: undef 0", "log: obj 0",
		"log: empty-obj 0", "log: elems-obj 0", "log: elems-null 0")
}
