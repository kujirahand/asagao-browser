//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #266: Headers, FormData, classList (DOMTokenList) and el.style
// (CSSStyleDeclaration) had no [Symbol.iterator], so for...of and spread
// on them threw "object is not iterable" in page scripts, even though
// browsers make all of them iterable.
func TestIterableCollections266(t *testing.T) {
	ts := newTestSession(t, `<html><body><div id="a" class="x y" style="color: red; display: block">1</div></body></html>`)
	ts.run([]Script{{Name: "s", Source: `
		var el = document.getElementById("a");

		// classList (DOMTokenList)
		console.log("classList-iter", typeof el.classList[Symbol.iterator], [...el.classList].join(","));
		var cl = [];
		for (const c of el.classList) cl.push(c);
		console.log("classList-forof", cl.join(","));
		console.log("classList-views", [...el.classList.keys()].join(","), [...el.classList.values()].join(","), JSON.stringify([...el.classList.entries()]));
		var fe = [];
		el.classList.forEach(function (v, i, list) { fe.push(v + i + (list === el.classList)); });
		console.log("classList-forEach", fe.join(","));
		// The iterator is live: a token added mid-iteration is seen.
		var it = el.classList.values();
		it.next(); el.classList.add("z");
		console.log("classList-live", it.next().value, it.next().value, it.next().done);

		// Headers
		var h = new Headers({ "X-One": "1", "A-Two": "2" });
		console.log("headers-iter", typeof h[Symbol.iterator], JSON.stringify([...h]));
		console.log("headers-views", [...h.keys()].join(","), [...h.values()].join(","), JSON.stringify(Array.from(h.entries())));
		var hit = h.entries(); h.append("x-three", "3");
		var seen = [];
		for (const e of hit) seen.push(e[0]);
		console.log("headers-live", seen.join(","));

		// FormData
		var fd = new FormData();
		fd.append("k", "v1"); fd.append("k", "v2"); fd.append("a", "b");
		console.log("formdata-iter", typeof fd[Symbol.iterator], JSON.stringify([...fd]));
		console.log("formdata-views", [...fd.keys()].join(","), [...fd.values()].join(","), JSON.stringify([...fd.entries()]));

		console.log("classList-identity", el.classList[Symbol.iterator] === el.classList.values);

		// el.style (CSSStyleDeclaration)
		console.log("style-iter", typeof el.style[Symbol.iterator], [...el.style].join(","));
		var sp = [];
		for (const p of el.style) sp.push(p);
		console.log("style-forof", sp.join(","));
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: classList-iter function x,y",
		"log: classList-forof x,y",
		"log: classList-views 0,1 x,y [[0,\"x\"],[1,\"y\"]]",
		"log: classList-forEach x0true,y1true",
		"log: classList-live y z true",
		"log: headers-iter function [[\"a-two\",\"2\"],[\"x-one\",\"1\"]]",
		"log: headers-views a-two,x-one 2,1 [[\"a-two\",\"2\"],[\"x-one\",\"1\"]]",
		"log: headers-live a-two,x-one,x-three",
		"log: formdata-iter function [[\"k\",\"v1\"],[\"k\",\"v2\"],[\"a\",\"b\"]]",
		"log: formdata-views k,k,a v1,v2,b [[\"k\",\"v1\"],[\"k\",\"v2\"],[\"a\",\"b\"]]",
		"log: classList-identity true",
		"log: style-iter function color,display",
		"log: style-forof color,display",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
	if strings.Contains(got, "error") {
		t.Errorf("unexpected error in logs:\n%s", got)
	}
}

// The iterator object itself must be iterable (its [Symbol.iterator]
// returns itself), as with URLSearchParams.
func TestLiveIteratorIsItselfIterable(t *testing.T) {
	ts := newTestSession(t, `<p>x</p>`)
	ts.run([]Script{{Name: "s", Source: `
		var fd = new FormData();
		fd.append("a", "1");
		var it = fd.entries();
		console.log("self-iter", it[Symbol.iterator]() === it, [...it].length);
		var h = new Headers({ "X-A": "1" });
		console.log("exhausted", JSON.stringify([...h]), h.entries().next().done === false);
		var it2 = h.keys();
		it2.next(); console.log("done-sticky", it2.next().done, it2.next().done);
		// Web IDL: [Symbol.iterator] is the same function object as
		// entries (pair iterables) / values (value iterables).
		var usp = new URLSearchParams("a=1");
		console.log("identity", h[Symbol.iterator] === h.entries, fd[Symbol.iterator] === fd.entries,
			usp[Symbol.iterator] === usp.entries);
	`}})
	ts.waitJob(t)
	got := ts.logs.String()
	for _, want := range []string{
		"log: self-iter true 1",
		"log: exhausted [[\"x-a\",\"1\"]] true",
		"log: done-sticky true true",
		"log: identity true true true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}

func TestIterableAttributesAndChildNodes266(t *testing.T) {
	ts := newTestSession(t, `<div id="parent">text<ins id="ad" data-slot="123"></ins></div>`)
	ts.run([]Script{{Name: "s", Source: `
		const ad = document.getElementById("ad");
		const attrs = [];
		for (const attr of ad.attributes) {
			if (attr.name.startsWith("data-")) attrs.push(attr.value);
		}
		const children = ad.parentElement.childNodes;
		console.log("ad", attrs.join(","), children.length, children[0].nodeType, children[1] === ad);
		ad.setAttribute("data-slot", "456");
		ad.parentElement.appendChild(document.createElement("span"));
		console.log("updated", [...ad.attributes][0].value, [...ad.parentElement.childNodes].length);
	`}})
	got := ts.logs.String()
	for _, want := range []string{"ad 123 2 3 true", "updated 456 3"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in logs:\n%s", want, got)
		}
	}
}
