//go:build asagao_js

package scripting

import "testing"

// adoptedCallback (Issue #980): adoption into a new document must
// invoke adoptedCallback(oldDocument, newDocument) for every custom
// element in the adopted subtree, in shadow-including tree order,
// between disconnectedCallback and connectedCallback.

const ceAdoptPrelude = `
	var calls = [];
	class XAdopt extends HTMLElement {
		connectedCallback() { calls.push('connected'); }
		disconnectedCallback() { calls.push('disconnected'); }
		adoptedCallback(oldDoc, newDoc) {
			calls.push('adopted');
			calls.push(oldDoc === document);
			calls.push(newDoc === doc2);
		}
	}
	customElements.define('x-adopt', XAdopt);
	var doc2 = document.implementation.createHTMLDocument('');
`

func TestCustomElementsAdoptNodeCallback(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var el = document.createElement('x-adopt');
		document.body.appendChild(el);
		calls = [];
		var ret = doc2.adoptNode(el);
		console.log(calls.join(','));
		console.log(ret === el, el.parentNode === null, el.ownerDocument === doc2);
		console.log(document.body.contains(el));
	`)
	// adoptNode first removes the node from its parent (which fires
	// disconnectedCallback for a connected node), then adopts.
	checkCE(t, got,
		"log: disconnected,adopted,true,true",
		"log: true true true",
		"log: false")
}

func TestCustomElementsAdoptNodeDetached(t *testing.T) {
	// Adopting a node that was never connected fires adoptedCallback
	// only: no disconnected, no connected.
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var el = document.createElement('x-adopt');
		calls = [];
		doc2.adoptNode(el);
		console.log(calls.join(','));
		console.log(el.ownerDocument === doc2);
	`)
	checkCE(t, got,
		"log: adopted,true,true",
		"log: true")
}

func TestCustomElementsAdoptViaAppendChildOrder(t *testing.T) {
	// Moving a connected element into another document by appendChild
	// implicitly adopts it: disconnected, adopted, connected.
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var el = document.createElement('x-adopt');
		document.body.appendChild(el);
		calls = [];
		doc2.documentElement.appendChild(el);
		console.log(calls.join(','));
		console.log(el.ownerDocument === doc2, el.isConnected);
	`)
	checkCE(t, got,
		"log: disconnected,adopted,true,true,connected",
		"log: true true")
}

func TestCustomElementsAdoptDetachedIntoOtherDocument(t *testing.T) {
	// A detached element inserted into another document is adopted
	// first, then connected (no disconnected).
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var el = document.createElement('x-adopt');
		calls = [];
		doc2.documentElement.appendChild(el);
		console.log(calls.join(','));
	`)
	checkCE(t, got, "log: adopted,true,true,connected")
}

func TestCustomElementsAdoptSubtree(t *testing.T) {
	// Adopting an ancestor adopts every custom element in its
	// subtree, in tree order (ancestor before descendant).
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		class XAdopt2 extends HTMLElement {
			adoptedCallback(oldDoc, newDoc) { calls.push('adopted2'); }
		}
		customElements.define('x-adopt2', XAdopt2);
		var parent = document.createElement('x-adopt2');
		var child = document.createElement('x-adopt');
		parent.appendChild(child);
		var wrap = document.createElement('div');
		wrap.appendChild(parent);
		document.body.appendChild(wrap);
		calls = [];
		doc2.adoptNode(wrap);
		console.log(calls.join(','));
	`)
	// Removal disconnects the connected child first; then the
	// adopted callbacks run in tree order (x-adopt2 before x-adopt).
	checkCE(t, got, "log: disconnected,adopted2,adopted,true,true")
}

func TestCustomElementsNoAdoptWithinSameDocument(t *testing.T) {
	// Moving an element inside its own document must not fire
	// adoptedCallback.
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var el = document.createElement('x-adopt');
		document.body.appendChild(el);
		var div = document.createElement('div');
		document.body.appendChild(div);
		calls = [];
		div.appendChild(el);
		console.log(calls.join(','));
	`)
	checkCE(t, got, "log: disconnected,connected")
}

func TestCustomElementsAdoptIntoShadowTree(t *testing.T) {
	// Inserting a custom element into a shadow tree whose host lives
	// in another document adopts it into that document.
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var host = doc2.createElement('div');
		var shadow = host.attachShadow({mode: 'closed'});
		doc2.documentElement.appendChild(host);
		var el = document.createElement('x-adopt');
		calls = [];
		shadow.appendChild(el);
		console.log(calls.join(','));
		console.log(el.ownerDocument === doc2);
	`)
	checkCE(t, got,
		"log: adopted,true,true,connected",
		"log: true")
}

func TestCustomElementsAdoptIntoDetachedShadowTree(t *testing.T) {
	// A shadow tree in another document that is not connected yet:
	// adoptedCallback fires, connectedCallback does not.
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var host = doc2.createElement('div');
		var shadow = host.attachShadow({mode: 'closed'});
		var el = document.createElement('x-adopt');
		calls = [];
		shadow.appendChild(el);
		console.log(calls.join(','));
	`)
	checkCE(t, got, "log: adopted,true,true")
}

func TestCustomElementsAdoptShadowHostMove(t *testing.T) {
	// Moving a shadow host into another document adopts the custom
	// elements inside its shadow tree too (shadow-including order).
	got := runCustomElements(t, `<p>x</p>`, ceAdoptPrelude+`
		var host = document.createElement('div');
		var shadow = host.attachShadow({mode: 'closed'});
		var el = document.createElement('x-adopt');
		shadow.appendChild(el);
		document.body.appendChild(host);
		calls = [];
		doc2.documentElement.appendChild(host);
		console.log(calls.join(','));
		console.log(el.ownerDocument === doc2);
	`)
	checkCE(t, got,
		"log: disconnected,adopted,true,true,connected",
		"log: true")
}
