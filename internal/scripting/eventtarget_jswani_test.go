//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func runET(t *testing.T, html, src string) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, html), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: src}})
	return logs.String()
}

func checkET(t *testing.T, got string, want ...string) {
	t.Helper()
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

func TestDocumentFragmentConstructor(t *testing.T) {
	got := runET(t, `<div id="host"></div>`, `
		console.log(typeof DocumentFragment, DocumentFragment.prototype.constructor === DocumentFragment);
		var f = new DocumentFragment();
		console.log(f.nodeType, f.nodeName, f instanceof DocumentFragment, f instanceof Node, f instanceof EventTarget);
		var f2 = document.createDocumentFragment();
		console.log(f2 instanceof DocumentFragment, f2 instanceof Node);

		var a = document.createElement("span");
		a.textContent = "one";
		var b = document.createElement("span");
		b.textContent = "two";
		f.appendChild(a);
		f.appendChild(b);
		console.log("before", f.childNodes.length);
		var host = document.getElementById("host");
		host.appendChild(f);
		console.log("after", f.childNodes.length, host.childNodes.length, host.textContent);

		try { DocumentFragment(); } catch (e) { console.log("no-new", e.name); }
	`)
	checkET(t, got,
		"log: function true",
		"log: 11 #document-fragment true true true",
		"log: true true",
		"log: before 2",
		"log: after 0 2 onetwo",
		"log: no-new TypeError",
	)
}

func TestEventTargetBasic(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		console.log(typeof EventTarget, EventTarget.prototype.constructor === EventTarget);
		var et = new EventTarget();
		console.log(et instanceof EventTarget);

		var calls = [];
		function onPing(e) {
			calls.push("ping:" + (this === et) + ":" + (e.target === et) + ":" + (e.currentTarget === et) + ":" + e.eventPhase);
		}
		et.addEventListener("ping", onPing);
		et.addEventListener("ping", onPing); // duplicate ignored
		var r1 = et.dispatchEvent(new Event("ping"));
		console.log("r1", r1, calls.join(","));

		et.removeEventListener("ping", onPing);
		et.dispatchEvent(new Event("ping"));
		console.log("after-remove", calls.length);
	`)
	checkET(t, got,
		"log: function true",
		"log: true",
		"log: r1 true ping:true:true:true:2",
		"log: after-remove 1",
	)
}

func TestEventTargetOptionsAndFlags(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		var et = new EventTarget();
		var order = [];

		// once fires only once
		et.addEventListener("go", function() { order.push("once"); }, { once: true });
		// at the target, capture listeners run before bubble
		// listeners (the DOM dispatch algorithm), not in
		// registration order
		et.addEventListener("go", function() { order.push("cap"); }, true);
		et.addEventListener("go", function() { order.push("bub"); });
		et.dispatchEvent(new Event("go"));
		et.dispatchEvent(new Event("go"));
		console.log("order", order.join(","));

		// preventDefault on cancelable returns false; non-cancelable returns true
		var et2 = new EventTarget();
		et2.addEventListener("save", function(e) { e.preventDefault(); });
		console.log("cancelable", et2.dispatchEvent(new Event("save", { cancelable: true })));
		console.log("non-cancelable", et2.dispatchEvent(new Event("save", { cancelable: false })));

		// stopImmediatePropagation stops later listeners
		var et3 = new EventTarget();
		var seen = [];
		et3.addEventListener("stop", function(e) { seen.push(1); e.stopImmediatePropagation(); });
		et3.addEventListener("stop", function() { seen.push(2); });
		et3.dispatchEvent(new Event("stop"));
		console.log("stopImm", seen.join(","));

		// removing a later listener during dispatch skips it
		var et4 = new EventTarget();
		var s4 = [];
		function second() { s4.push("second"); }
		et4.addEventListener("rem", function() { s4.push("first"); et4.removeEventListener("rem", second); });
		et4.addEventListener("rem", second);
		et4.dispatchEvent(new Event("rem"));
		console.log("rem-during", s4.join(","));
	`)
	checkET(t, got,
		"log: order cap,once,bub,cap,bub",
		"log: cancelable false",
		"log: non-cancelable true",
		"log: stopImm 1",
		"log: rem-during first",
	)
}

func TestEventTargetSubclassAndDOMChain(t *testing.T) {
	got := runET(t, `<div id="d"></div>`, `
		class Bus extends EventTarget {
			constructor(name) {
				super();
				this.name = name;
			}
			emit(detail) {
				return this.dispatchEvent(new CustomEvent("msg", { detail: detail }));
			}
		}
		var b = new Bus("main");
		console.log(b instanceof Bus, b instanceof EventTarget, b.name);
		var got = "";
		b.addEventListener("msg", function(e) {
			got = this.name + ":" + e.detail + ":" + (e.target === b);
		});
		b.emit("hello");
		console.log(got);

		var d = document.getElementById("d");
		console.log("dom", d instanceof EventTarget, document instanceof EventTarget);
	`)
	checkET(t, got,
		"log: true true main",
		"log: main:hello:true",
		"log: dom true true",
	)
}

func TestEventTargetErrors(t *testing.T) {
	got := runET(t, `<p>x</p>`, `
		try { EventTarget(); } catch (e) { console.log("no-new", e.name); }
		var et = new EventTarget();
		try { et.dispatchEvent({}); } catch (e) { console.log("bad-ev-obj", e.name); }
		try { et.dispatchEvent("x"); } catch (e) { console.log("bad-ev-str", e.name); }

		// Re-entrant dispatch of the same event throws
		// InvalidStateError (the DOM dispatch flag rule; this
		// expectation was TypeError before Issue #881 phase 3
		// aligned it with the spec and WPT).
		var ev = new Event("re");
		et.addEventListener("re", function() {
			try { et.dispatchEvent(ev); } catch (e) { console.log("reentrant", e.name); }
		});
		et.dispatchEvent(ev);
	`)
	checkET(t, got,
		"log: no-new TypeError",
		"log: bad-ev-obj TypeError",
		"log: bad-ev-str TypeError",
		"log: reentrant InvalidStateError",
	)
}

func TestEventTargetBorrowedOnDOM(t *testing.T) {
	got := runET(t, `<div id="d"></div>`, `
		var d = document.getElementById("d");
		var seen = [];
		var fn = function(e) { seen.push(e.type + ":" + (e.target === d)); };
		EventTarget.prototype.addEventListener.call(d, "ping", fn);
		var ev = new Event("ping");
		console.log("ret", EventTarget.prototype.dispatchEvent.call(d, ev));
		EventTarget.prototype.removeEventListener.call(d, "ping", fn);
		EventTarget.prototype.dispatchEvent.call(d, new Event("ping"));
		console.log(seen.join(","));
		var dseen = 0;
		EventTarget.prototype.addEventListener.call(document, "dp", function() { dseen++; });
		EventTarget.prototype.dispatchEvent.call(document, new Event("dp"));
		console.log("doc", dseen);
		try { EventTarget.prototype.addEventListener.call({}, "x", fn); } catch (e) { console.log("plain", e.name); }
	`)
	checkET(t, got,
		"log: ret true",
		"log: ping:true",
		"log: doc 1",
		"log: plain TypeError",
	)
}

func TestPrototypeChainRegression494(t *testing.T) {
	got := runET(t, `<x-chain id="c"></x-chain><div id="d">t</div>`, `
		class C extends HTMLElement {}
		customElements.define("x-chain", C);
		var c = document.getElementById("c");
		console.log("ce", c instanceof C, c instanceof HTMLElement, c instanceof Element, c instanceof Node, c instanceof EventTarget);
		var d = document.getElementById("d");
		console.log("el", d instanceof HTMLElement, d instanceof Element, d instanceof Node, d instanceof EventTarget);
		console.log("doc", document instanceof Document, document instanceof Node, document instanceof EventTarget);
		var tn = document.createTextNode("x");
		console.log("text", tn instanceof Node, tn instanceof EventTarget);
		class F extends DocumentFragment {}
		var f = new F();
		console.log("frag-sub", f instanceof F, f instanceof DocumentFragment, f instanceof Node, f instanceof EventTarget, f.nodeType);
		var f2 = document.createDocumentFragment();
		console.log("frag-plain", f2 instanceof DocumentFragment, f2 instanceof F);
	`)
	checkET(t, got,
		"log: ce true true true true true",
		"log: el true true true true",
		"log: doc true true true",
		"log: text true true",
		"log: frag-sub true true true true 11",
		"log: frag-plain true false",
	)
}
