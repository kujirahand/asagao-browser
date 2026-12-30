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

func TestCustomElementsAdoptedCallbackCannotCycleParent(t *testing.T) {
	// The adoptedCallback makes the insertion target a child of the
	// element being inserted. The insertion validates again after
	// adopting and throws, instead of linking a Parent cycle.
	got := runCustomElements(t, `<p>x</p>`, `
		var doc2 = document.implementation.createHTMLDocument('');
		var dest = document.createElement('div');
		document.body.appendChild(dest);
		class XCyc extends HTMLElement {
			adoptedCallback() { this.appendChild(dest); }
		}
		customElements.define('x-cyc', XCyc);
		var el = document.createElement('x-cyc');
		doc2.adoptNode(el);
		try { dest.appendChild(el); console.log('no throw'); }
		catch (e) { console.log(e.name); }
		console.log(el.parentNode === null, el.isConnected, dest.parentNode === el);
	`)
	// The callback already ran during adoptNode and made el an
	// ancestor of dest, so the pre-insertion validity check rejects
	// the appendChild with the spec's HierarchyRequestError.
	checkCE(t, got,
		"log: HierarchyRequestError",
		"log: true false true")
}

func TestCustomElementsAdoptedCallbackCannotCycleParentDuringInsert(t *testing.T) {
	// Same cycle, but the adoptedCallback runs during the very
	// insertion it sabotages (the element is adopted by the
	// appendChild itself): the insertion validates again after
	// adopting and throws HierarchyRequestError (the spec's
	// pre-insertion hierarchy error) instead of linking a Parent
	// cycle.
	got := runCustomElements(t, `<p>x</p>`, `
		var doc2 = document.implementation.createHTMLDocument('');
		var dest = doc2.createElement('div');
		class XCyc2 extends HTMLElement {
			adoptedCallback() { this.appendChild(dest); }
		}
		customElements.define('x-cyc2', XCyc2);
		var el = document.createElement('x-cyc2');
		try { dest.appendChild(el); console.log('no throw'); }
		catch (e) { console.log(e.name); }
		console.log(el.parentNode === null, el.isConnected, dest.parentNode === el);
	`)
	checkCE(t, got,
		"log: HierarchyRequestError",
		"log: true false true")
}

func TestDocumentReplaceChildLifecycleOrder(t *testing.T) {
	// Document.replaceChild removes the old root before inserting the
	// new one: the old root is disconnected first, and the new root's
	// connectedCallback sees a document with a single element child.
	got := runCustomElements(t, `<p>x</p>`, `
		var calls = [];
		var doc2 = document.implementation.createHTMLDocument('');
		function elementKids() {
			return Array.prototype.filter.call(doc2.childNodes, function (n) { return n.nodeType === 1; }).length;
		}
		class XRoot extends HTMLElement {
			connectedCallback() { calls.push('connected:' + this.id + ':' + elementKids()); }
			disconnectedCallback() { calls.push('disconnected:' + this.id); }
		}
		customElements.define('x-root', XRoot);
		var a = document.createElement('x-root');
		a.id = 'a';
		var b = document.createElement('x-root');
		b.id = 'b';
		doc2.replaceChild(a, doc2.documentElement);
		calls = [];
		doc2.replaceChild(b, a);
		console.log(calls.join(','));
		console.log(doc2.documentElement === b, elementKids(), a.isConnected);
	`)
	checkCE(t, got,
		"log: disconnected:a,connected:b:1",
		"log: true 1 false")
}

func TestCustomElementsImportedTemplateContentKeepsDocument(t *testing.T) {
	// A deep-imported template's content follows the template into
	// doc2, so inserting a doc2 element there is no adoption.
	got := runCustomElements(t, `<p>x</p>`, `
		var calls = [];
		var doc2 = document.implementation.createHTMLDocument('');
		class XImp extends HTMLElement {
			adoptedCallback() { calls.push('adopted'); }
		}
		customElements.define('x-imp', XImp);
		var tpl = document.createElement('template');
		tpl.innerHTML = '<span></span>';
		var imported = doc2.importNode(tpl, true);
		var el = document.createElement('x-imp');
		doc2.adoptNode(el);
		calls = [];
		imported.content.appendChild(el);
		console.log('[' + calls.join(',') + ']');
		console.log(el.ownerDocument === doc2, imported.content.ownerDocument === doc2,
			imported.content.firstChild.ownerDocument === doc2, el.parentNode === imported.content);
	`)
	checkCE(t, got,
		"log: []",
		"log: true true true true")
}

func TestCustomElementsAdoptNodeSingleAdoptedWithReentrantInsert(t *testing.T) {
	// The disconnectedCallback of doc2.adoptNode's removal inserts the
	// element into doc2 itself. That inner insertion adopts and
	// reports the move; the outer adopt must not report it again.
	got := runCustomElements(t, `<p>x</p>`, `
		var calls = [];
		var doc2 = document.implementation.createHTMLDocument('');
		class XRi extends HTMLElement {
			connectedCallback() { calls.push('connected'); }
			disconnectedCallback() {
				calls.push('disconnected');
				if (!this.moved) { this.moved = true; doc2.documentElement.appendChild(this); }
			}
			adoptedCallback() { calls.push('adopted'); }
		}
		customElements.define('x-ri', XRi);
		var el = document.createElement('x-ri');
		document.body.appendChild(el);
		calls = [];
		doc2.adoptNode(el);
		console.log(calls.join(','));
		console.log(el.ownerDocument === doc2, el.parentNode === doc2.documentElement);
	`)
	checkCE(t, got,
		"log: disconnected,adopted,connected",
		"log: true true")
}

func TestCustomElementsSelfReattachStaysInOneList(t *testing.T) {
	// Every disconnectedCallback puts the element back into body, so a
	// plain detach before linking never finishes the job; the
	// insertion still leaves it in exactly one child list.
	got := runCustomElements(t, `<p>x</p>`, `
		var div = document.createElement('div');
		document.body.appendChild(div);
		var bounces = 0;
		class XBack extends HTMLElement {
			disconnectedCallback() {
				// The cap only keeps a regression from looping forever.
				if (++bounces < 50) document.body.appendChild(this);
			}
		}
		customElements.define('x-back', XBack);
		var el = document.createElement('x-back');
		document.body.appendChild(el);
		div.appendChild(el);
		function count(p) {
			return Array.prototype.filter.call(p.childNodes, function (n) { return n === el; }).length;
		}
		console.log(el.parentNode === div, count(document.body), count(div));
	`)
	checkCE(t, got, "log: true 0 1")
}

func TestCustomElementsBlockedElementConnectsAfterReinsert(t *testing.T) {
	// The element the depth cap stopped is not permanently blocked:
	// removed with its subtree and inserted on its own, at an unwound
	// depth, it gets its connectedCallback and continues the chain.
	max := ceMaxReactionDepth
	got := runCustomElements(t, `<p>x</p>`, `
		var connected = [];
		var pool = [];
		class XRetry extends HTMLElement {
			connectedCallback() {
				connected.push(this.idx);
				var next = pool[this.idx + 1];
				if (next) this.appendChild(next);
			}
		}
		customElements.define('x-retry', XRetry);
		for (var i = 0; i < `+strconv.Itoa(max+6)+`; i++) {
			var e = document.createElement('x-retry');
			e.idx = i;
			pool.push(e);
		}
		document.body.appendChild(pool[0]);
		var stopped = pool[`+strconv.Itoa(max)+`];
		console.log(connected.length, connected.indexOf(stopped.idx));
		stopped.parentNode.removeChild(stopped);
		document.body.appendChild(stopped);
		console.log(connected.length, connected.indexOf(stopped.idx) >= 0, stopped.parentNode === document.body);
	`)
	m := strconv.Itoa(max)
	checkCE(t, got,
		ceDepthCapError("x-retry"),
		"log: "+m+" -1",
		"log: "+strconv.Itoa(max+6)+" true true")
}

func TestCustomElementsSilentGuardKeepsConnectionState(t *testing.T) {
	// The insert steps' second re-entrancy pass removes the element
	// without a record, so the custom element engine must still forget
	// that it was connected; otherwise, once the unconnected subtree it
	// landed in is connected, its connectedCallback is suppressed.
	got := runCustomElements(t, `<p>x</p>`, `
		var log = [];
		class XPh extends HTMLElement {
			disconnectedCallback() { log.push('disconnected'); document.body.appendChild(this); }
			connectedCallback() { log.push('connected:' + this.isConnected); }
		}
		customElements.define('x-ph', XPh);
		var el = document.createElement('x-ph');
		document.body.appendChild(el);
		log = [];
		var div = document.createElement('div');
		div.appendChild(el);
		log.push('moved');
		document.body.appendChild(div);
		log.push('joined');
		document.body.removeChild(div);
		log.push('removed');
		console.log(log.join(','));
		console.log(el.parentNode === document.body);
	`)
	// div.appendChild(el): adopt's own removal (a record) fires the
	// first disconnected, whose callback puts el back into body
	// (connected:true). The first guard pass removes it again with a
	// record: the second disconnected / connected:true pair. The second
	// pass removes it silently and el is linked into the unconnected
	// div, so nothing more fires before 'moved'.
	// body.appendChild(div): el is connected for real now and
	// connected:true fires again. This is the point of the test: it
	// only happens because the silent removal cleared el's state.
	// body.removeChild(div): el leaves the document (disconnected)
	// and its callback moves it from the detached div into body
	// (connected:true), where it stays.
	checkCE(t, got,
		"log: disconnected,connected:true,disconnected,connected:true,moved,"+
			"connected:true,joined,disconnected,connected:true,removed",
		"log: true")
}

func TestDocumentInsertChildOrderRevalidatedAfterCallbacks(t *testing.T) {
	// The adoptedCallback appends a doctype to the target document
	// after insertBefore validated the insertion; linking the element
	// before the comment would then put it ahead of the doctype, so
	// the insertion revalidates the order and throws. The document is
	// made with createDocument(null, '') because createHTMLDocument
	// already has a doctype and a root element.
	got := runCustomElements(t, `<p>x</p>`, `
		var doc2 = document.implementation.createDocument(null, '');
		var comment = doc2.appendChild(doc2.createComment('c'));
		class XOrd extends HTMLElement {
			adoptedCallback() {
				doc2.appendChild(document.implementation.createDocumentType('html', '', ''));
			}
		}
		customElements.define('x-ord', XOrd);
		var el = document.createElement('x-ord');
		try { doc2.insertBefore(el, comment); console.log('no throw'); }
		catch (e) { console.log(e.name); }
		console.log(doc2.documentElement === null, el.parentNode === null, doc2.childNodes.length);
	`)
	checkCE(t, got,
		"log: HierarchyRequestError",
		"log: true true 2")
}

func TestDocumentAdoptNodeContentFragmentCycle(t *testing.T) {
	// Each template holds the other in its content. Adopting a content
	// fragment directly leaves detach nothing to cut (the fragment has
	// no parent), so the re-owning walk must stop at nodes it has
	// already visited instead of recursing until the stack overflows.
	got := runCustomElements(t, `<p>x</p>`, `
		var t1 = document.createElement('template');
		var t2 = document.createElement('template');
		t1.content.appendChild(t2);
		t2.content.appendChild(t1);
		var doc2 = document.implementation.createHTMLDocument('');
		try { doc2.adoptNode(t1.content); console.log('ok'); }
		catch (e) { console.log(e.name); }
		console.log(t1.content.ownerDocument === doc2);
	`)
	checkCE(t, got,
		"log: ok",
		"log: true")
}

func TestCustomElementsAdoptedCallbackThirdDocumentOwnerAligns(t *testing.T) {
	// The adoptedCallback moves the element on to doc3 while it is
	// being inserted into an unconnected div of doc2. The insertion
	// takes it back and links it under div, so its ownerDocument must
	// follow the tree it lands in (doc2), not the document the
	// callback last recorded (doc3).
	//
	// The final state alone would also hold if adoptedCallback never ran
	// (the element would simply be appended to div), so the callback
	// logs the state right after its move to doc3. That line proves the
	// re-entrant move actually happened before the insertion took the
	// element back.
	got := runCustomElements(t, `<p>x</p>`, `
		var doc2 = document.implementation.createHTMLDocument('');
		var doc3 = document.implementation.createHTMLDocument('');
		var div = doc2.createElement('div');
		var moved = false;
		class XThird extends HTMLElement {
			adoptedCallback(oldDoc, newDoc) {
				if (newDoc === doc2 && !moved) {
					moved = true;
					doc3.body.appendChild(this);
					console.log('moved', this.parentNode === doc3.body, this.ownerDocument === doc3);
				}
			}
		}
		customElements.define('x-third', XThird);
		var el = document.createElement('x-third');
		div.appendChild(el);
		console.log(moved, el.parentNode === div, el.ownerDocument === doc2);
	`)
	checkCE(t, got,
		"log: moved true true",
		"log: true true true")
}

func TestDocumentPrependReferenceChildAmongArguments(t *testing.T) {
	// The document's first child (the comment) is itself an argument.
	// The reference child must not be one of the arguments: the
	// argument moves as it is inserted, so a later leaf validated
	// against it would aim at a position that no longer exists (and
	// the first implementation of this fix used a doctype argument,
	// whose multi-argument conversion is a separate, pre-existing
	// deviation recorded on the PR, so this test avoids one).
	got := runCustomElements(t, `<p>x</p>`, `
		var doc2 = document.implementation.createDocument(null, '');
		var first = doc2.createComment('first');
		var keep = doc2.createComment('keep');
		doc2.appendChild(first);
		doc2.appendChild(keep);
		var root = doc2.createElement('root');
		try { doc2.prepend(first, root); console.log('ok'); }
		catch (e) { console.log(e.name); }
		console.log(doc2.childNodes[0] === first, doc2.childNodes[1] === root, doc2.childNodes[2] === keep);
		console.log(doc2.documentElement === root);
	`)
	checkCE(t, got,
		"log: ok",
		"log: true true true",
		"log: true")
}

func TestDocumentMultiNodeOrderValidatedUpfront(t *testing.T) {
	// An element followed by a doctype passes the per-kind counts, but
	// the doctype would end up after the document element. The whole
	// argument list is validated before anything changes, so the call
	// throws without removing the comment or inserting the element.
	got := runCustomElements(t, `<p>x</p>`, `
		var doc2 = document.implementation.createDocument(null, '');
		doc2.appendChild(doc2.createComment('c'));
		var el = doc2.createElement('root');
		var dt = document.implementation.createDocumentType('html', '', '');
		try { doc2.replaceChildren(el, dt); console.log('no throw'); }
		catch (e) { console.log(e.name); }
		console.log(doc2.childNodes.length, doc2.documentElement === null);
		try { doc2.append(el, dt); console.log('no throw'); }
		catch (e) { console.log(e.name); }
		console.log(doc2.childNodes.length, doc2.documentElement === null);
	`)
	checkCE(t, got,
		"log: HierarchyRequestError",
		"log: 1 true",
		"log: HierarchyRequestError",
		"log: 1 true")
}
