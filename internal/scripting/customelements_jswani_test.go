//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"
)

func runCustomElements(t *testing.T, html, src string) string {
	t.Helper()
	logs := &syncLog{}
	s := startSession(parseDoc(t, html), nil, nil, logs.add, newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: src}})
	return logs.String()
}

func checkCE(t *testing.T, got string, want ...string) {
	t.Helper()
	if w := strings.Join(want, "|"); got != w {
		t.Errorf("logs:\n got %s\nwant %s", got, w)
	}
}

func TestCustomElementsDefineGet(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		console.log(typeof customElements, customElements instanceof CustomElementRegistry, window.customElements === customElements);
		class A extends HTMLElement {}
		console.log(customElements.get("x-a"), customElements.getName(A));
		customElements.define("x-a", A);
		console.log(customElements.get("x-a") === A, customElements.getName(A));
		console.log(customElements.get("x-none"));
	`)
	checkCE(t, got, "log: object true true", "log: undefined null", "log: true x-a", "log: undefined")
}

func TestCustomElementsNameValidation(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		class A extends HTMLElement {}
		class B extends HTMLElement {}
		function tryDefine(name, c) {
			try { customElements.define(name, c); console.log("ok", name); }
			catch (e) { console.log(e.name, name); }
		}
		tryDefine("nohyphen", A);
		tryDefine("font-face", A);
		tryDefine("X-Upper", A);
		tryDefine("1-a", A);
		tryDefine("x-ok", A);
		tryDefine("x-ok", B);
		tryDefine("x-other", A);
		try { customElements.define("x-bad", 5); } catch (e) { console.log(e.name); }
	`)
	checkCE(t, got,
		"log: SyntaxError nohyphen", "log: SyntaxError font-face", "log: SyntaxError X-Upper",
		"log: SyntaxError 1-a", "log: ok x-ok", "log: NotSupportedError x-ok",
		"log: NotSupportedError x-other", "log: TypeError")
}

func TestCustomElementsWhenDefined(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		class A extends HTMLElement {}
		customElements.whenDefined("x-a").then(function(c) { console.log("defined", c === A); });
		customElements.whenDefined("bad").catch(function(e) { console.log("rejected", e.name); });
		console.log("before");
		customElements.define("x-a", A);
		console.log("after");
		customElements.whenDefined("x-a").then(function(c) { console.log("again", c === A); });
	`)
	checkCE(t, got, "log: before", "log: after", "log: rejected SyntaxError", "log: defined true", "log: again true")
}

func TestCustomElementsCreateElement(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		class A extends HTMLElement {
			constructor() { super(); console.log("ctor", this.tagName); this.setAttribute("data-made", "1"); }
			hello() { return "hi"; }
		}
		customElements.define("x-a", A);
		var e = document.createElement("x-a");
		console.log(e instanceof A, e instanceof HTMLElement, e.hello(), e.getAttribute("data-made"));
		var n = new A();
		console.log(n.tagName, n instanceof A);
		var plain = document.createElement("x-plain");
		console.log(plain instanceof HTMLElement, plain instanceof A);
		try { HTMLElement(); } catch (err) { console.log(err.name); }
		try { new HTMLElement(); } catch (err) { console.log(err.name); }
	`)
	checkCE(t, got, "log: ctor X-A", "log: true true hi 1", "log: ctor X-A", "log: X-A true",
		"log: true false", "log: TypeError", "log: TypeError")
}

func TestCustomElementsUpgradeParsed(t *testing.T) {
	got := runCustomElements(t, `<x-a id="p" title="t"></x-a><div id="d"><x-a id="q"></x-a></div>`, `
		var seen = [];
		class A extends HTMLElement {
			static get observedAttributes() { return ["title"]; }
			constructor() { super(); seen.push("ctor:" + this.id); }
			connectedCallback() { seen.push("conn:" + this.id); }
			attributeChangedCallback(n, o, v) { seen.push("attr:" + this.id + ":" + n + ":" + o + ":" + v); }
		}
		var before = document.getElementById("p");
		console.log(before instanceof A);
		customElements.define("x-a", A);
		console.log(before instanceof A, document.getElementById("p") === before);
		console.log(seen.join(","));
	`)
	checkCE(t, got, "log: false", "log: true true",
		"log: ctor:p,attr:p:title:null:t,conn:p,ctor:q,conn:q")
}

func TestCustomElementsInnerHTML(t *testing.T) {
	got := runCustomElements(t, `<div id="host"></div>`, `
		class A extends HTMLElement {
			connectedCallback() { console.log("conn", this.id); }
		}
		customElements.define("x-a", A);
		var host = document.getElementById("host");
		host.innerHTML = '<x-a id="one"></x-a><span><x-a id="two"></x-a></span>';
		console.log(host.firstChild instanceof A);
		var det = document.createElement("div");
		det.innerHTML = '<x-a id="three"></x-a>';
		console.log("detached", det.firstChild instanceof A);
		host.appendChild(det);
		console.log("attached", det.firstChild instanceof A);
	`)
	checkCE(t, got, "log: conn one", "log: conn two", "log: true", "log: detached false",
		"log: conn three", "log: attached true")
}

func TestCustomElementsLifecycle(t *testing.T) {
	got := runCustomElements(t, `<div id="host"></div>`, `
		var log = function(s) { console.log(s); };
		class A extends HTMLElement {
			static get observedAttributes() { return ["color", "size"]; }
			connectedCallback() { log("connected"); }
			disconnectedCallback() { log("disconnected"); }
			attributeChangedCallback(n, o, v) { log("attr " + n + " " + o + " " + v); }
		}
		customElements.define("x-a", A);
		var e = document.createElement("x-a");
		e.setAttribute("color", "red");
		e.setAttribute("other", "ignored");
		log("append");
		document.getElementById("host").appendChild(e);
		e.setAttribute("color", "blue");
		e.setAttribute("size", "3");
		e.removeAttribute("color");
		e.removeAttribute("other");
		log("remove");
		e.remove();
		e.setAttribute("size", "4");
		log("reappend");
		document.getElementById("host").appendChild(e);
		document.getElementById("host").removeChild(e);
	`)
	checkCE(t, got,
		"log: attr color null red", "log: append", "log: connected",
		"log: attr color red blue", "log: attr size null 3", "log: attr color blue null",
		"log: remove", "log: disconnected", "log: attr size 3 4",
		"log: reappend", "log: connected", "log: disconnected")
}

func TestCustomElementsDisconnectNested(t *testing.T) {
	got := runCustomElements(t, `<div id="host"><section id="s"><x-a id="in"></x-a></section></div>`, `
		class A extends HTMLElement {
			connectedCallback() { console.log("conn", this.id); }
			disconnectedCallback() { console.log("disc", this.id); }
		}
		customElements.define("x-a", A);
		document.getElementById("s").remove();
	`)
	checkCE(t, got, "log: conn in", "log: disc in")
}

func TestCustomElementsUpgradeMethod(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		var made = [];
		class A extends HTMLElement { constructor() { super(); made.push(this.id); } }
		var det = document.createElement("div");
		det.innerHTML = '<x-a id="d1"></x-a>';
		customElements.define("x-a", A);
		console.log(made.length, det.firstChild instanceof A);
		customElements.upgrade(det);
		console.log(made.join(","), det.firstChild instanceof A);
	`)
	checkCE(t, got, "log: 0 false", "log: d1 true")
}

func TestCustomElementsExtendsIgnored(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		class B extends HTMLElement {}
		customElements.define("x-b", B, {extends: "button"});
		console.log(document.createElement("x-b") instanceof B, customElements.getName(B));
	`)
	checkCE(t, got, "log: true x-b")
}

// onlyLogs keeps the console.log lines of a log dump, dropping the error
// lines the session writes for a failed constructor.
func onlyLogs(got string) string {
	var out []string
	for _, l := range strings.Split(got, "|") {
		if strings.HasPrefix(l, "log:") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "|")
}

func TestCustomElementsCtorSetAttributeOnce(t *testing.T) {
	got := runCustomElements(t, `<x-a id="a" title="pre"></x-a>`, `
		class A extends HTMLElement {
			static get observedAttributes() { return ["title"]; }
			constructor() { super(); this.setAttribute("title", "from-ctor"); }
			attributeChangedCallback(n, o, v) { console.log("attr", n, o, v); }
		}
		customElements.define("x-a", A);
	`)
	checkCE(t, got, "log: attr title null from-ctor")
}

func TestCustomElementsCtorThrowsDefine(t *testing.T) {
	got := runCustomElements(t, `<x-a id="a"></x-a>`, `
		class A extends HTMLElement {
			static get observedAttributes() { return ["title"]; }
			constructor() { super(); throw new Error("boom"); }
			connectedCallback() { console.log("conn"); }
			disconnectedCallback() { console.log("disc"); }
			attributeChangedCallback(n, o, v) { console.log("attr", n, v); }
		}
		customElements.define("x-a", A);
		console.log("after define");
		var el = document.getElementById("a");
		el.setAttribute("title", "t");
		document.body.appendChild(el);
		el.remove();
		console.log("end", el instanceof A);
	`)
	if !strings.Contains(got, "boom") {
		t.Errorf("constructor error not logged: %s", got)
	}
	checkCE(t, onlyLogs(got), "log: after define", "log: end false")
}

func TestCustomElementsCtorThrowsCreateElement(t *testing.T) {
	got := runCustomElements(t, `<p>x</p>`, `
		class A extends HTMLElement {
			constructor() { super(); throw new Error("boom"); }
			connectedCallback() { console.log("conn"); }
		}
		customElements.define("x-a", A);
		var el = document.createElement("x-a");
		console.log("after create", el instanceof A);
		document.body.appendChild(el);
		console.log("end");
	`)
	if !strings.Contains(got, "boom") {
		t.Errorf("constructor error not logged: %s", got)
	}
	checkCE(t, onlyLogs(got), "log: after create false", "log: end")
}

func TestCustomElementsTemplateInert(t *testing.T) {
	got := runCustomElements(t, `<template><x-c id="tpl"></x-c></template><x-c id="live"></x-c>`, `
		class C extends HTMLElement {
			constructor() { super(); console.log("ctor", this.id); }
			connectedCallback() { console.log("conn", this.id); }
		}
		customElements.define("x-c", C);
	`)
	checkCE(t, got, "log: ctor live", "log: conn live")
}

func TestCustomElementsMoveWithinDocument(t *testing.T) {
	got := runCustomElements(t, `<div id="p1"><x-a id="a"></x-a></div><div id="p2"></div>`, `
		class A extends HTMLElement {
			connectedCallback() { console.log("conn"); }
			disconnectedCallback() { console.log("disc"); }
		}
		customElements.define("x-a", A);
		document.getElementById("p2").appendChild(document.getElementById("a"));
	`)
	checkCE(t, got, "log: conn", "log: disc", "log: conn")
}
