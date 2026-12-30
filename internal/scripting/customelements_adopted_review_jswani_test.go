//go:build asagao_js

package scripting

import (
	"strconv"
	"testing"
)

// Review follow-ups for adoptedCallback (PR #985, Issue #980): the
// insertion validity checks across shadow trees, re-entrant callbacks
// during adoption and connection, document-level children and the
// reaction depth cap.

// ceDepthCapError is the RangeError the session logs when a reaction
// for <tag> would nest past ceMaxReactionDepth.
func ceDepthCapError(tag string) string {
	return "error: custom element <" + tag + ">: RangeError: Maximum call stack size exceeded (custom element reactions nested more than " +
		strconv.Itoa(ceMaxReactionDepth) + " deep)"
}

func TestCustomElementsShadowCycleRejected(t *testing.T) {
	// A host is a host-including ancestor of its shadow root, so
	// inserting it there must be rejected instead of creating a cycle.
	got := runCustomElements(t, `<p>x</p>`, `
		var host = document.createElement('div');
		document.body.appendChild(host);
		var sr = host.attachShadow({mode: 'open'});
		try { sr.appendChild(host); console.log('no throw'); }
		catch (e) { console.log(e.name); }
		console.log(host.parentNode === document.body, host.isConnected);
	`)
	checkCE(t, got,
		"log: HierarchyRequestError",
		"log: true true")
}

func TestCustomElementsAdoptNodeShadowRootRejected(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		var host = document.createElement('div');
		var sr = host.attachShadow({mode: 'open'});
		var doc2 = document.implementation.createHTMLDocument('');
		try { doc2.adoptNode(sr); console.log('no throw'); }
		catch (e) { console.log(e.name); }
		console.log(host.shadowRoot === sr);
	`)
	checkCE(t, got,
		"log: HierarchyRequestError",
		"log: true")
}

func TestCustomElementsAdoptedReentryKeepsTreeConsistent(t *testing.T) {
	// The adoptedCallback moves the element into other while the
	// outer appendChild is still inserting it: the outer insertion
	// takes it out again, so it ends up in exactly one place.
	got := runCustomElements(t, `<p>x</p>`, `
		var calls = [];
		var doc2 = document.implementation.createHTMLDocument('');
		var other = doc2.createElement('div');
		doc2.documentElement.appendChild(other);
		class XRe extends HTMLElement {
			connectedCallback() { calls.push('connected'); }
			disconnectedCallback() { calls.push('disconnected'); }
			adoptedCallback() { calls.push('adopted'); other.appendChild(this); }
		}
		customElements.define('x-re', XRe);
		var el = document.createElement('x-re');
		document.body.appendChild(el);
		calls = [];
		doc2.documentElement.appendChild(el);
		console.log(calls.join(','));
		var times = Array.prototype.filter.call(doc2.documentElement.childNodes, function (n) { return n === el; }).length;
		console.log(times, el.parentNode === doc2.documentElement);
		console.log(other.contains(el), other.childNodes.length);
	`)
	checkCE(t, got,
		"log: disconnected,adopted,connected,disconnected,connected",
		"log: 1 true",
		"log: false 0")
}

func TestCustomElementsAdoptSnapshotCoversRemovedChild(t *testing.T) {
	// Every element of the subtree at adoption time gets its
	// adoptedCallback, even one its parent's callback removed first.
	got := runCustomElements(t, `<p>x</p>`, `
		var calls = [];
		var doc2 = document.implementation.createHTMLDocument('');
		class XPar extends HTMLElement {
			adoptedCallback() { calls.push('parent'); this.removeChild(this.firstChild); }
		}
		class XChi extends HTMLElement {
			adoptedCallback() { calls.push('child'); calls.push(this.ownerDocument === doc2); }
		}
		customElements.define('x-par', XPar);
		customElements.define('x-chi', XChi);
		var p = document.createElement('x-par');
		var c = document.createElement('x-chi');
		p.appendChild(c);
		doc2.adoptNode(p);
		console.log(calls.join(','));
		console.log(p.firstChild === null, c.parentNode === null, c.ownerDocument === doc2);
	`)
	checkCE(t, got,
		"log: parent,child,true",
		"log: true true true")
}

func TestCustomElementsDocLevelLifecycle(t *testing.T) {
	// A custom element appended to the document itself is connected,
	// and removing it from there disconnects it.
	got := runCustomElements(t, `<p>x</p>`, `
		var calls = [];
		var doc2 = document.implementation.createHTMLDocument('');
		doc2.removeChild(doc2.documentElement);
		class XDoc extends HTMLElement {
			connectedCallback() { calls.push('connected'); }
			disconnectedCallback() { calls.push('disconnected'); }
			adoptedCallback() { calls.push('adopted'); }
		}
		customElements.define('x-doc', XDoc);
		var el = document.createElement('x-doc');
		document.body.appendChild(el);
		calls = [];
		doc2.appendChild(el);
		console.log(calls.join(','));
		console.log(el.isConnected, el.ownerDocument === doc2, doc2.documentElement === el);
		calls = [];
		doc2.removeChild(el);
		console.log(calls.join(','));
		console.log(el.isConnected, el.ownerDocument === doc2);
	`)
	checkCE(t, got,
		"log: disconnected,adopted,connected",
		"log: true true true",
		"log: disconnected",
		"log: false true")
}

func TestCustomElementsUpgradeConnectsOnce(t *testing.T) {
	// The attributeChangedCallback of the upgrade connects the element
	// itself (by moving it); the end of the upgrade must not run
	// connectedCallback a second time.
	got := runCustomElements(t, `<p>x</p><x-up data-a="1"></x-up>`, `
		var calls = [];
		class XUp extends HTMLElement {
			static get observedAttributes() { return ['data-a']; }
			attributeChangedCallback() { calls.push('attr'); document.body.appendChild(this); }
			connectedCallback() { calls.push('connected'); }
		}
		customElements.define('x-up', XUp);
		var el = document.querySelector('x-up');
		console.log(calls.join(','));
		console.log(el instanceof XUp, el.parentNode === document.body, document.body.lastChild === el);
	`)
	checkCE(t, got,
		"log: attr,connected",
		"log: true true true")
}

func TestCustomElementsDepthCapFiniteChainAndRetry(t *testing.T) {
	t.Run("finite chain", func(t *testing.T) {
		// A chain well within the cap runs every connectedCallback.
		got := runCustomElements(t, `<p>x</p>`, `
			var n = 0, seen = [];
			class XChain extends HTMLElement {
				connectedCallback() {
					n++;
					seen.push(n);
					if (n < 10) this.appendChild(document.createElement('x-chain'));
				}
			}
			customElements.define('x-chain', XChain);
			document.body.appendChild(document.createElement('x-chain'));
			console.log(seen.join(','));
		`)
		checkCE(t, got, "log: 1,2,3,4,5,6,7,8,9,10")
	})
	t.Run("cap during upgrade", func(t *testing.T) {
		// The pool is created before define, so each element upgrades
		// when its predecessor's connectedCallback connects it, one
		// nesting level deeper each time. The element whose upgrade
		// hits the cap is failed, as if its constructor had thrown
		// the RangeError, and customElements.upgrade() does not
		// revive it. (Leaving it merely un-upgraded would let the
		// mutation walk retry it at an unwound depth and drive the
		// chain again; see the upgrade code.)
		max := ceMaxReactionDepth
		got := runCustomElements(t, `<p>x</p>`, `
			var count = 0;
			var pool = [];
			for (var i = 0; i < `+strconv.Itoa(max+6)+`; i++) {
				var e = document.createElement('x-deep');
				e.idx = i;
				pool.push(e);
			}
			class XDeep extends HTMLElement {
				connectedCallback() {
					count++;
					var next = pool[this.idx + 1];
					if (next) this.appendChild(next);
				}
			}
			customElements.define('x-deep', XDeep);
			document.body.appendChild(pool[0]);
			var last = pool[`+strconv.Itoa(max)+`];
			console.log(count, last instanceof XDeep, last.parentNode === pool[`+strconv.Itoa(max-1)+`]);
			customElements.upgrade(last);
			console.log(last instanceof XDeep, count);
		`)
		checkCE(t, got,
			ceDepthCapError("x-deep"),
			"log: "+strconv.Itoa(max)+" false true",
			"log: false "+strconv.Itoa(max))
	})
}

func TestCustomElementsTemplateContentKeepsDocument(t *testing.T) {
	// A template created by doc2 keeps its content in doc2 (the
	// documented simplification: no separate template contents owner
	// document), so inserting a doc2 element there is no adoption.
	got := runCustomElements(t, `<p>x</p>`, `
		var calls = [];
		var doc2 = document.implementation.createHTMLDocument('');
		class XTpl extends HTMLElement {
			adoptedCallback() { calls.push('adopted'); }
		}
		customElements.define('x-tpl', XTpl);
		var el = document.createElement('x-tpl');
		doc2.adoptNode(el);
		var tpl = doc2.createElement('template');
		calls = [];
		tpl.content.appendChild(el);
		console.log('[' + calls.join(',') + ']');
		console.log(el.ownerDocument === doc2, tpl.content.ownerDocument === doc2, el.parentNode === tpl.content);
	`)
	checkCE(t, got,
		"log: []",
		"log: true true true")
}

func TestCustomElementsDepthCapNoDisconnectedWithoutConnected(t *testing.T) {
	// The pool is upgraded up front (createElement after define), so
	// the chain only nests connectedCallbacks. The element the cap
	// stops is left unconnected: removing the chain must not send it
	// a disconnectedCallback it was never paired with.
	max := ceMaxReactionDepth
	got := runCustomElements(t, `<p>x</p>`, `
		var connected = [], disconnected = [];
		var pool = [];
		class XPool extends HTMLElement {
			connectedCallback() {
				connected.push(this.idx);
				var next = pool[this.idx + 1];
				if (next) this.appendChild(next);
			}
			disconnectedCallback() { disconnected.push(this.idx); }
		}
		customElements.define('x-pool', XPool);
		for (var i = 0; i < `+strconv.Itoa(max+6)+`; i++) {
			var e = document.createElement('x-pool');
			e.idx = i;
			pool.push(e);
		}
		document.body.appendChild(pool[0]);
		var stopped = pool[`+strconv.Itoa(max)+`];
		console.log(connected.length, stopped.isConnected, connected.indexOf(stopped.idx));
		document.body.removeChild(pool[0]);
		var unpaired = disconnected.filter(function (i) { return connected.indexOf(i) < 0; });
		console.log(disconnected.length, unpaired.length, disconnected.indexOf(stopped.idx));
	`)
	m := strconv.Itoa(max)
	checkCE(t, got,
		ceDepthCapError("x-pool"),
		"log: "+m+" true -1",
		"log: "+m+" 0 -1")
}
