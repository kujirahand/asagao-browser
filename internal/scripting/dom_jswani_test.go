//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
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
	// An invalid selector throws a SyntaxError DOMException
	// (Issue #866), not a bare engine error.
	got := runJS(t, `try { document.querySelector("a:no-such-state"); console.log("no throw"); } catch (e) { console.log(e.name, e instanceof DOMException); }`)
	if got != "log: SyntaxError true" {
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
// The script sits in <body>, so its parentNode is the body: parser scripts
// keep their markup position since Issue #496 (they were once all placed
// under <head>, and this test asserted that).
func TestLoaderPatternGlobals(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, `<html><head></head><body><script>
var f = document.getElementsByTagName("script")[0];
var i = document.createElement("script");
f.parentNode.insertBefore(i, f);
console.log(f.parentNode === document.body, document.currentScript === f,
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

func TestDocumentQuerySelectorRoot(t *testing.T) {
	got := runJS(t, `console.log(document.querySelector("html").tagName,
  document.querySelectorAll("html").length);
document.querySelector("html").classList.add("js");
console.log(document.documentElement.className);`)
	want := "log: HTML 1|log: js"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestElementDataset(t *testing.T) {
	got := runJS(t, `var e = document.getElementById("main");
console.log(e.dataset.x, e.dataset.nope === undefined, "x" in e.dataset);
e.dataset.fooBar = "v";
console.log(e.getAttribute("data-foo-bar"), JSON.stringify(e.dataset));
delete e.dataset.x;
console.log(e.hasAttribute("data-x"), Object.keys(e.dataset).join());`)
	// Dataset keys follow the element's attribute list order, not sorted
	// order: the HTML Standard builds the DOMStringMap name-value pairs
	// "in the order that those attributes are listed in the element's
	// attribute list", and the supported property names keep that order.
	// Here data-x comes from the document and data-foo-bar is appended by
	// the dataset setter, so x precedes fooBar. See WPT
	// dom/collections/domstringmap-supported-property-names.html (Issue #905).
	want := `log: 1 true true|log: v {"x":"1","fooBar":"v"}|log: false fooBar`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestWindowNameDefault(t *testing.T) {
	got := runJS(t, `console.log(JSON.stringify(window.name), typeof name);`)
	want := `log: "" string`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestImageConstructor(t *testing.T) {
	got := runJS(t, `var i = new Image(3, 4);
i.src = "http://example.invalid/p.gif";
console.log(i.tagName, i.getAttribute("width"), i.getAttribute("height"), i.parentNode === null);`)
	want := "log: IMG 3 4 true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestGetClientRects(t *testing.T) {
	// Without a geometry provider, elements have no layout boxes.
	got := runJS(t, `var e = document.getElementById("main");
var r = e.getClientRects();
console.log(r.length, r.item(0) === null, Array.from(r).length);`)
	if got != "log: 0 true 0" {
		t.Errorf("without geometry: log = %q", got)
	}

	// With a geometry provider, connected elements with a box return a 1-element list.
	log, out := collectLog()
	doc := parseDoc(t, `<html><body><div id="a"></div><div id="b"></div></body></html>`)
	s := startSession(doc, nil, nil, log, newFakeClock(), time.Second, 0)
	defer s.close()
	s.setGeometry(func(n *dom.Node) Geometry {
		if n.Attr["id"] == "a" {
			return Geometry{X: 10, Y: 20, Width: 30, Height: 40, HasBox: true}
		}
		return Geometry{}
	})
	if _, _, err := s.eval(`
var a = document.getElementById("a").getClientRects();
var b = document.getElementById("b").getClientRects();
var c = document.createElement("div").getClientRects();
console.log(a.length, a[0].x, a[0].y, a[0].right, a[0].bottom, a.item(0) === a[0], a.item(1) === null, b.length, c.length);
`, "test"); err != nil {
		t.Fatal(err)
	}
	want := "log: 1 10 20 40 60 true true 0 0"
	if got := strings.Join(*out, "|"); got != want {
		t.Errorf("with geometry: log = %q, want %q", got, want)
	}
}
