//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

const readDoc = `<html><head><title>Hello</title></head><body class="page">
<div id="main" class="box wide" data-x="1"><p class="lead">Hi <b>there</b></p><p>second</p></div>
<span class="box">s</span>
</body></html>`

func runJS(t *testing.T, src string) string {
	t.Helper()
	log, out := collectLog()
	New().Run(parseDoc(t, readDoc), []Script{{Name: "t", Source: src}}, log)
	return strings.Join(*out, "|")
}

func TestDocumentGetElementById(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
console.log(e.tagName, e.id, e.textContent);
console.log(document.getElementById("nope") === null);`)
	want := "log: DIV main Hi theresecond|log: true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDocumentAttributes(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
console.log(e.getAttribute("data-x"), e.getAttribute("missing") === null,
  e.hasAttribute("class"), e.hasAttribute("missing"));`)
	want := "log: 1 true true false"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDocumentQuerySelector(t *testing.T) {
	got := runJS(t, `console.log(document.querySelector(".lead").textContent);
console.log(document.querySelector("span").tagName);
console.log(document.querySelector("div p").tagName);
console.log(document.querySelector("#nope") === null);
var all = document.querySelectorAll(".box");
console.log(all.length, all[0].tagName, all[1].tagName);
console.log(document.querySelectorAll("p").length, document.querySelectorAll("p, span").length);`)
	want := "log: Hi there|log: SPAN|log: P|log: true|log: 2 DIV SPAN|log: 2 3"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDocumentRootsAndWindow(t *testing.T) {
	got := runJS(t, `console.log(document.title, document.body.tagName, document.documentElement.tagName);
console.log(window.document === document, typeof window.console.log, window === this);
console.log(document.getElementById("main") === document.querySelector("#main"));`)
	want := "log: Hello BODY HTML|log: true function true|log: true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestDocumentBadSelectorThrows(t *testing.T) {
	got := runJS(t, `document.querySelector("a[href]")`)
	if !strings.Contains(got, "error: t: ") || !strings.Contains(got, "unsupported selector") {
		t.Errorf("log = %q", got)
	}
}
