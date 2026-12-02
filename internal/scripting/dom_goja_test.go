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

func TestInsertBeforeSelfPreservesOrder(t *testing.T) {
	got := runJS(t, `var parent = document.getElementById("main");
var first = document.querySelectorAll("#main p")[0];
console.log(parent.insertBefore(first, first) === first,
  document.querySelectorAll("#main p")[0] === first);`)
	want := "log: true true"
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

// Issue #77: Yahoo! JAPAN's UAL script reaches window via ownerDocument.defaultView.
func TestOwnerDocumentDefaultView(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
var w = e.ownerDocument.defaultView;
console.log(w === window, window.self === window, window.window === window,
  e.getBoundingClientRect().top, typeof window.pageYOffset);`)
	want := "log: true true true 0 number"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #77: loader snippets use the first script's parentNode, currentScript,
// screen, setInterval and Object.prototype.toString on window/document.
func TestLoaderPatternGlobals(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, `<html><head></head><body><script>
var f = document.getElementsByTagName("script")[0];
var i = document.createElement("script");
f.parentNode.insertBefore(i, f);
console.log(f.parentNode === document.head, document.currentScript === f,
  screen.colorDepth, Object.prototype.toString.call(window),
  Object.prototype.toString.call(document));
var n = 0, id = setInterval(function(){ if (++n == 3) { clearInterval(id); console.log("ticks", n); } }, 1);
</script></body></html>`)
	New().Run(doc, Collect(doc, func(string) (string, bool) { return "", false }), log)
	got := strings.Join(*out, "|")
	want := "log: true true 24 [object Window] [object HTMLDocument]"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestURLConstructor(t *testing.T) {
	got := runJS(t, `var u = new URL("https://e.com:8080/a/b.js?tk=1&service=top#h");
console.log(u.hostname, u.port, u.pathname, u.searchParams.get("tk"), u.searchParams.get("x"),
  new URL("../c", u.href).href, document.characterSet);
try { new URL("nope") } catch (e) { console.log(e.name) }`)
	want := "log: e.com 8080 /a/b.js 1 null https://e.com:8080/c UTF-8|log: TypeError"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestURLSearchParamsAndNodeName(t *testing.T) {
	got := runJS(t, `var p = new URLSearchParams("?a=1&b=2");
var e = document.getElementById("main");
console.log(p.get("a"), p.get("z"), p.has("b"), e.nodeName, e.nodeType, document.nodeType);`)
	want := "log: 1 null true DIV 1 9"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
