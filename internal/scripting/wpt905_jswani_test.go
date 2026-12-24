//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #905: DOMTokenList objects must report "[object DOMTokenList]"
// (a Symbol.toStringTag), their iterable views must be the
// Array.prototype functions themselves (WebIDL iterable), and the
// value setter must store the literal string. The other
// DOMTokenList-backed attributes (relList, htmlFor, sandbox, sizes)
// must exist on exactly the elements the HTML Standard gives them to.
func TestWPT905TokenLists(t *testing.T) {
	ts := newTestSession(t, `<html><body>
		<a id="a" rel="next prev" href="#">x</a>
		<iframe id="f" sandbox="allow-scripts allow-same-origin"></iframe>
		<output id="o" for="a b"></output>
		<link id="l" sizes="16x16 32x32" rel="icon">
		<div id="d"></div>
	</body></html>`)
	ts.run([]Script{{Name: "s", Source: `
		var a = document.getElementById("a");
		console.log("class-tag", Object.prototype.toString.call(a.classList));
		console.log("rel-tag", Object.prototype.toString.call(a.relList));
		console.log("rel", a.relList.length, a.relList[0], a.relList[1]);
		a.relList.add("author");
		console.log("rel-attr", a.getAttribute("rel"));
		console.log("iter-id", a.classList[Symbol.iterator] === Array.prototype[Symbol.iterator],
			a.classList.keys === Array.prototype.keys,
			a.classList.values === Array.prototype.values,
			a.classList.entries === Array.prototype.entries,
			a.classList.forEach === Array.prototype.forEach);
		var f = document.getElementById("f");
		console.log("sandbox", Object.prototype.toString.call(f.sandbox), f.sandbox.length, f.sandbox.contains("allow-scripts"));
		var o = document.getElementById("o");
		console.log("htmlfor", Object.prototype.toString.call(o.htmlFor), o.htmlFor.length, o.htmlFor[1]);
		var l = document.getElementById("l");
		console.log("sizes", Object.prototype.toString.call(l.sizes), l.sizes.length, l.sizes[0]);
		var d = document.getElementById("d");
		console.log("absent", d.relList, d.sandbox, d.htmlFor, d.sizes, a.sandbox, a.sizes);
		var svga = document.createElementNS("http://www.w3.org/2000/svg", "a");
		console.log("svg-rel", Object.prototype.toString.call(svga.relList));
		var span = document.createElement("span");
		span.classList.value = " foo bar foo ";
		console.log("value-literal", JSON.stringify(span.getAttribute("class")), JSON.stringify(span.classList.value), span.classList.length);
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: class-tag [object DOMTokenList]",
		"log: rel-tag [object DOMTokenList]",
		"log: rel 2 next prev",
		"log: rel-attr next prev author",
		"log: iter-id true true true true true",
		"log: sandbox [object DOMTokenList] 2 true",
		"log: htmlfor [object DOMTokenList] 2 b",
		"log: sizes [object DOMTokenList] 2 16x16",
		"log: absent undefined undefined undefined undefined undefined undefined",
		"log: svg-rel [object DOMTokenList]",
		`log: value-literal " foo bar foo " " foo bar foo " 2`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
	if strings.Contains(got, "error") {
		t.Errorf("unexpected error in logs:\n%s", got)
	}
}

// Issue #905: HTMLCollection is a legacy platform object. Supported
// indices and names reject [[Set]] / [[DefineOwnProperty]] /
// [[Delete]], own expandos shadow named properties (even ones that
// appear later), item() converts its argument like a WebIDL unsigned
// long, the length getter brand-checks its receiver, and the
// prototype carries [Symbol.iterator] but no iterable views.
func TestWPT905HTMLCollection(t *testing.T) {
	ts := newTestSession(t, `<html><body>
		<foo id="-2"></foo><foo id="4294967295"></foo><p id="named"></p>
	</body></html>`)
	ts.run([]Script{{Name: "s", Source: `
		var coll = document.getElementsByTagName("foo");
		console.log("len", coll.length);
		console.log("neg", coll[-2] === document.getElementById("-2"), coll[4294967295] === document.getElementById("4294967295"));
		console.log("item-mod", coll.item(4294967296) === coll[0], coll.item(-1) === null, coll.item(4294967297) === coll[1]);
		console.log("views", "values" in coll, "entries" in coll, "forEach" in coll, "keys" in coll, Symbol.iterator in coll);
		var n = 0; for (const el of coll) n++;
		console.log("forof", n);
		var d0 = Object.getOwnPropertyDescriptor(coll, 0);
		console.log("desc-idx", d0.writable, d0.enumerable, d0.configurable);
		var ps = document.getElementsByTagName("p");
		var dn = Object.getOwnPropertyDescriptor(ps, "named");
		console.log("desc-name", dn.writable, dn.enumerable, dn.configurable);
		// Delete of a supported index: loose is refused silently,
		// strict throws.
		delete coll[0];
		console.log("del-loose", coll[0] !== undefined);
		var threw = false;
		try { (function(){ "use strict"; delete coll[0]; })(); } catch (e) { threw = e instanceof TypeError; }
		console.log("del-strict", threw);
		// defineProperty on a supported index and past the end both throw.
		var t1 = false, t2 = false;
		try { Object.defineProperty(coll, 0, { value: 5 }); } catch (e) { t1 = e instanceof TypeError; }
		try { Object.defineProperty(coll, coll.length, { value: 5 }); } catch (e) { t2 = e instanceof TypeError; }
		console.log("define-idx", t1, t2);
		// An expando set before the named element exists shadows it later.
		coll["new-id"] = 5;
		var span = document.createElement("foo");
		span.id = "new-id";
		document.body.appendChild(span);
		console.log("expando", coll["new-id"], coll.namedItem("new-id") === span);
		delete coll["new-id"];
		console.log("expando-del", coll["new-id"] === span);
		// A non-configurable expando cannot be deleted and keeps shadowing.
		Object.defineProperty(coll, "nc-id", { configurable: false, writable: false, value: 7 });
		var span2 = document.createElement("foo");
		span2.id = "nc-id";
		document.body.appendChild(span2);
		var t3 = false;
		try { (function(){ "use strict"; delete coll["nc-id"]; })(); } catch (e) { t3 = e instanceof TypeError; }
		console.log("expando-nc", coll["nc-id"], t3);
		// length brand check through Object.create.
		var child = Object.create(ps);
		var t4 = false;
		try { child.length; } catch (e) { t4 = e instanceof TypeError; }
		console.log("brand", t4);
		console.log("child-named", child.named === document.getElementById("named"));
		child.named = "foo";
		console.log("child-set", child.named, ps.named === document.getElementById("named"));
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: len 2",
		"log: neg true true",
		"log: item-mod true true true",
		"log: views false false false false true",
		"log: forof 2",
		"log: desc-idx false true true",
		"log: desc-name false false true",
		"log: del-loose true",
		"log: del-strict true",
		"log: define-idx true true",
		"log: expando 5 true",
		"log: expando-del true",
		"log: expando-nc 7 true",
		"log: brand true",
		"log: child-named true",
		"log: child-set foo true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
	if strings.Contains(got, "error") {
		t.Errorf("unexpected error in logs:\n%s", got)
	}
}

// Issue #905: Object.getOwnPropertyNames on a DOMStringMap lists the
// converted attribute names in attribute (insertion) order, live.
func TestWPT905DatasetOrder(t *testing.T) {
	ts := newTestSession(t, `<html><body><div id="u" data-id="1" data-user="x" data-date-of-birth="y"></div></body></html>`)
	ts.run([]Script{{Name: "s", Source: `
		var el = document.getElementById("u");
		console.log("names", Object.getOwnPropertyNames(el.dataset).join(","));
		el.dataset.middleName = "mark";
		console.log("names-set", Object.getOwnPropertyNames(el.dataset).join(","));
		el.setAttribute("data-age", "30");
		console.log("names-attr", Object.getOwnPropertyNames(el.dataset).join(","));
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: names id,user,dateOfBirth",
		"log: names-set id,user,dateOfBirth,middleName",
		"log: names-attr id,user,dateOfBirth,middleName,age",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
	if strings.Contains(got, "error") {
		t.Errorf("unexpected error in logs:\n%s", got)
	}
}
