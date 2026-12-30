//go:build asagao_js

package scripting

// Tests for the HTML streaming insertion methods (Issue #972, WPT
// domparsing stream-*): streamHTML / streamAppendHTML /
// streamPrependHTML on elements and shadow roots, streamBeforeHTML /
// streamAfterHTML / streamReplaceWithHTML on child nodes, and the
// Unsafe variant of each. The methods return a WritableStream whose
// chunks are converted to DOMString and fed to a fragment parser in
// the target's context; the safe variants sanitize, the Unsafe ones
// run scripts only with runScripts: true. Expectations follow the
// vendored WPT files in testdata/wpt/domparsing (stream-html.html,
// stream-append-html.html, stream-positional.html,
// stream-fragment-context.html, stream-tokenizer-context.html,
// stream-html-element.html and the trusted-types stream files).

import "testing"

const streamSC = `var SC = "</" + "script>";`

// streamAsync wraps src in an async function so the streaming tests
// can await writer operations; a rejection is logged as UNCAUGHT so a
// broken promise fails the comparison instead of hanging.
func streamAsync(src string) string {
	return "(async () => {\n" + src + "\n})().catch(e => console.log('UNCAUGHT', e && e.name, e && e.message));"
}

func TestStreamMethodsExist(t *testing.T) {
	got := runJS(t, streamAsync(`
var d = document.createElement("div");
var names = ["streamHTML", "streamAppendHTML", "streamPrependHTML",
  "streamBeforeHTML", "streamAfterHTML", "streamReplaceWithHTML",
  "streamHTMLUnsafe", "streamAppendHTMLUnsafe", "streamPrependHTMLUnsafe",
  "streamBeforeHTMLUnsafe", "streamAfterHTMLUnsafe", "streamReplaceWithHTMLUnsafe"];
console.log(names.map(n => typeof d[n]).join(","));
var w = d.streamHTML();
console.log(w instanceof WritableStream, typeof w.getWriter);
var txt = document.createTextNode("x");
console.log(typeof txt.streamBeforeHTML, typeof txt.streamAfterHTMLUnsafe);
var host = document.createElement("div");
var shadow = host.attachShadow({mode: "open"});
console.log(typeof shadow.streamHTML, typeof shadow.streamAppendHTMLUnsafe);
`))
	want := "log: function,function,function,function,function,function,function,function,function,function,function,function" +
		"|log: true function" +
		"|log: function function" +
		"|log: function function"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamHTMLBasics(t *testing.T) {
	got := runJS(t, streamAsync(`
var d = document.createElement("div");
d.innerHTML = "<span>A</span>";
var writer = d.streamHTML().getWriter();
console.log(JSON.stringify(d.textContent), "cleared immediately");
await writer.write("<span>B</span>");
console.log(JSON.stringify(d.textContent), "visible before close");
await writer.write("C");
await writer.close();
console.log(JSON.stringify(d.innerHTML));
`))
	want := `log: "" cleared immediately|log: "B" visible before close|log: "<span>B</span>C"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamChunkConversion(t *testing.T) {
	got := runJS(t, streamAsync(`
var d = document.createElement("div");
var writer = d.streamHTML().getWriter();
await writer.write(345);
await writer.write(null);
await writer.write(" ");
await writer.write(undefined);
await writer.close();
console.log(JSON.stringify(d.textContent), d.childNodes.length, d.firstChild.nodeType);
var d2 = document.createElement("div");
var w2 = d2.streamHTML().getWriter();
await w2.write(new Uint8Array([60, 112, 62]));
await w2.close();
console.log(JSON.stringify(d2.textContent), d2.querySelector("p") === null);
var d3 = document.createElement("div");
d3.innerHTML = "keep";
var w3 = d3.streamAppendHTML().getWriter();
var err = "none";
try { await w3.write(Symbol("sym")); } catch (e) { err = e.name; }
console.log(err, JSON.stringify(d3.textContent));
`))
	want := `log: "345null undefined" 1 3|log: "60,112,62" true|log: TypeError "keep"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamAppendPrepend(t *testing.T) {
	got := runJS(t, streamAsync(`
var d = document.createElement("div");
d.innerHTML = "<span>A</span>";
var w = d.streamAppendHTML().getWriter();
await w.write("B");
await w.close();
console.log(d.innerHTML);
var w2 = d.streamPrependHTML().getWriter();
await w2.write("<p>C</p>");
await w2.close();
console.log(d.innerHTML);
`))
	want := `log: <span>A</span>B|log: <p>C</p><span>A</span>B`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamPositional(t *testing.T) {
	got := runJS(t, streamAsync(`
var parent = document.createElement("div");
parent.innerHTML = "<p>a</p><p>c</p>";
var mid = parent.children[1];
var w = mid.streamBeforeHTML().getWriter();
await w.write("<p>b</p>");
await w.close();
console.log(parent.innerHTML);
var w2 = mid.streamAfterHTML().getWriter();
await w2.write("<p>d</p>");
await w2.close();
console.log(parent.innerHTML);
var w3 = mid.streamReplaceWithHTML().getWriter();
await w3.write("<p>C</p>");
await w3.close();
console.log(parent.innerHTML, mid.parentNode === null);
`))
	want := `log: <p>a</p><p>b</p><p>c</p>|log: <p>a</p><p>b</p><p>c</p><p>d</p>|log: <p>a</p><p>b</p><p>C</p><p>d</p> true`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamSanitizer(t *testing.T) {
	got := runJS(t, streamSC + streamAsync(`
var d = document.createElement("div");
var w = d.streamHTML().getWriter();
await w.write("<script>window.__ss = 1;" + SC + "<p onclick='x()'>ok</p>");
await w.close();
console.log(d.querySelector("script") === null, window.__ss === undefined, d.innerHTML);
var d2 = document.createElement("div");
var w2 = d2.streamHTML({sanitizer: {removeElements: ["span"]}}).getWriter();
await w2.write("<div>A</div><span>B</span>");
await w2.close();
console.log(JSON.stringify(d2.textContent));
var d3 = document.createElement("div");
var w3 = d3.streamHTMLUnsafe().getWriter();
await w3.write("<script>window.__su = 1;" + SC + "<b>bold</b>");
await w3.close();
console.log(d3.querySelector("script") !== null, window.__su === undefined, d3.querySelector("b").textContent);
`))
	want := `log: true true <p>ok</p>|log: "A"|log: true true bold`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamUnsafeRunScripts(t *testing.T) {
	got := runJS(t, streamSC + streamAsync(`
var d = document.createElement("div");
document.body.appendChild(d);
var w = d.streamHTMLUnsafe({runScripts: true}).getWriter();
await w.write("<script>window.__rs = (window.__rs || 0) + 1;" + SC);
await w.close();
console.log(window.__rs);
var d2 = document.createElement("div");
document.body.appendChild(d2);
var w2 = d2.streamHTMLUnsafe().getWriter();
await w2.write("<script>window.__rs = (window.__rs || 0) + 1;" + SC);
await w2.close();
console.log(window.__rs);
d.remove(); d2.remove();
`))
	want := `log: 1|log: 1`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamSplitWritesAndContexts(t *testing.T) {
	got := runJS(t, streamAsync(`
var d = document.createElement("div");
var w = d.streamHTML().getWriter();
await w.write("<sp");
console.log(JSON.stringify(d.innerHTML), "nothing for a partial tag");
await w.write("an>B</span>");
await w.close();
console.log(JSON.stringify(d.textContent));
var ta = document.createElement("textarea");
var w2 = ta.streamHTML().getWriter();
await w2.write("<b>Hello &l");
await w2.write("t;world&gt; &amp; test</b>");
await w2.close();
console.log(ta.childNodes.length, ta.firstChild.nodeType, JSON.stringify(ta.value));
var table = document.createElement("table");
var w3 = table.streamHTML().getWriter();
await w3.write("<tr><td>Row 1</td></tr>");
await w3.close();
console.log(table.querySelector("tbody") !== null, table.querySelectorAll("tr").length);
`))
	want := `log: "" nothing for a partial tag|log: "B"|log: 1 3 "<b>Hello <world> & test</b>"|log: true 1`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// TestStreamTemplateContentAcrossWrites: a kept <template> or shadow
// host must keep receiving streamed content in later writes (its
// content lives outside Children).
func TestStreamTemplateContentAcrossWrites(t *testing.T) {
	got := runJS(t, streamAsync(`
var el = document.createElement("div");
document.body.appendChild(el);
var w = el.streamHTMLUnsafe().getWriter();
await w.write("<template><b>A");
await w.write("B</b></template>");
await w.close();
var tpl = el.querySelector("template");
console.log(JSON.stringify(tpl.content.textContent));
var el2 = document.createElement("div");
document.body.appendChild(el2);
var w2 = el2.streamHTMLUnsafe().getWriter();
await w2.write('<div><template shadowrootmode="open"><b>A');
await w2.write("B</b></template></div>");
await w2.close();
var host = el2.firstElementChild;
console.log(JSON.stringify(host.shadowRoot.textContent));
`))
	want := `log: "AB"|log: "AB"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// TestStreamScriptAnchor: a streamed script that mutates an earlier
// sibling must not run again when a later write re-parses the input.
func TestStreamScriptAnchor(t *testing.T) {
	got := runJS(t, streamSC+streamAsync(`
var el = document.createElement("div");
document.body.appendChild(el);
var w = el.streamHTMLUnsafe({ runScripts: true }).getWriter();
await w.write('<div id="a"></div><script>window.__c = (window.__c || 0) + 1;' +
  'document.getElementById("a").setAttribute("data-x", "1");' + SC);
await w.write("<p>next</p>");
await w.close();
console.log(window.__c, el.querySelector("p") !== null);
`))
	want := `log: 1 true`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// TestStreamHoldback: a tokenizer would not yet emit an unterminated
// comment, and an unclosed script must not run with partial text.
func TestStreamHoldback(t *testing.T) {
	got := runJS(t, streamSC+streamAsync(`
var el = document.createElement("div");
document.body.appendChild(el);
var w = el.streamHTMLUnsafe({ runScripts: true }).getWriter();
await w.write("<!-- com");
console.log(el.childNodes.length + " after partial comment");
await w.write("ment -->");
console.log(el.childNodes.length + " " + JSON.stringify(el.firstChild.data));
await w.write("<script>window.__hs = 'par");
console.log(String(window.__hs) + " after partial script");
await w.write("tial';" + SC);
console.log(String(window.__hs) + " after completed script");
await w.close();
`))
	want := `log: 0 after partial comment|log: 1 " comment "|log: undefined after partial script|log: partial after completed script`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamHierarchyErrors(t *testing.T) {
	got := runJS(t, streamAsync(`
function name(f) { try { f(); return "no-throw"; } catch (e) { return e.name; } }
var html = document.createElement("html");
console.log(name(() => html.streamAppendHTML()), name(() => html.streamPrependHTMLUnsafe()));
var doc = document.implementation.createHTMLDocument();
console.log(name(() => doc.head.streamBeforeHTML()), name(() => doc.body.streamAfterHTMLUnsafe()));
var host = document.createElement("html");
var comment = host.appendChild(document.createComment("c"));
console.log(name(() => comment.streamReplaceWithHTML()), comment.parentNode === host);
var invalid = {sanitizer: {elements: ["div"], removeElements: ["div"]}};
console.log(name(() => html.streamAppendHTML(invalid)), "hierarchy beats sanitizer validation");
`))
	want := `log: HierarchyRequestError HierarchyRequestError|log: HierarchyRequestError HierarchyRequestError|log: HierarchyRequestError true|log: HierarchyRequestError hierarchy beats sanitizer validation`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamAbortAndInterleave(t *testing.T) {
	got := runJS(t, streamAsync(`
var d = document.createElement("div");
d.innerHTML = "start ";
var writer = d.streamHTML().getWriter();
await writer.write("ABC");
await writer.abort("reason");
try { await writer.write("DEF"); } catch (e) {}
console.log(JSON.stringify(d.textContent));
var p = document.createElement("div");
p.innerHTML = "before";
var w1 = p.streamAppendHTML().getWriter();
var w2 = p.streamAppendHTML().getWriter();
await w1.write("<span>A</span>");
await w2.write("<span>B</span>");
await w1.write("C");
await w1.close();
await w2.close();
console.log(JSON.stringify(p.textContent));
`))
	want := `log: "ABC"|log: "beforeABC"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamHTMLOnHTMLElement(t *testing.T) {
	got := runJS(t, streamAsync(`
var doc = document.implementation.createHTMLDocument();
var html = doc.documentElement;
var writer = html.streamHTML().getWriter();
console.log(html.childNodes.length, "children removed immediately");
await writer.write("<head><meta name='x'></head><bo");
await writer.write("dy><p>new</p></body>");
await writer.close();
console.log(html.childNodes.length, html.firstChild.localName, html.lastChild.localName, doc.body.innerHTML);
var doc2 = document.implementation.createHTMLDocument();
var w2 = doc2.documentElement.streamHTMLUnsafe().getWriter();
await w2.write("<p>implied</p>");
await w2.close();
console.log(doc2.documentElement.childNodes.length, doc2.body.innerHTML);
`))
	want := `log: 0 children removed immediately|log: 2 head body <p>new</p>|log: 2 <p>implied</p>`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamTemplateAndShadow(t *testing.T) {
	got := runJS(t, streamSC + streamAsync(`
var tpl = document.createElement("template");
tpl.innerHTML = "<p>before</p>";
var w = tpl.streamHTML().getWriter();
await w.write("<span>A</span><script>" + SC);
await w.close();
console.log(tpl.content.childNodes.length, tpl.content.firstChild.outerHTML, tpl.childNodes.length);
var host = document.createElement("div");
var shadow = host.attachShadow({mode: "open"});
shadow.innerHTML = "<p>before;</p>";
document.body.appendChild(host);
var w2 = shadow.streamHTML({sanitizer: {removeElements: ["p"]}}).getWriter();
await w2.write("<p>forbidden</p><span>allowed</span>");
await w2.close();
console.log(JSON.stringify(shadow.textContent));
host.remove();
`))
	want := `log: 1 <span>A</span> 0|log: "allowed"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestStreamTrustedTypes(t *testing.T) {
	got := runTTJS(t, ttCSPDoc, streamAsync(`
var d = document.getElementById("x");
var child = document.createElement("span");
d.appendChild(child);
function name(f) { try { f(); return "no-throw"; } catch (e) { return e.name; } }
console.log(name(() => d.streamHTMLUnsafe()), d.firstChild === child, "unsafe without policy throws, children intact");
console.log(d.streamHTML() instanceof WritableStream, "safe returns a stream");
trustedTypes.createPolicy("default", {
  createHTML: s => s,
  createParserOptions: o => o,
});
var w = d.streamHTMLUnsafe().getWriter();
await w.write("<b>via default policy</b>");
await w.close();
console.log(d.innerHTML);
var opts = trustedTypes.defaultPolicy.createParserOptions({runScripts: false});
console.log(opts instanceof TrustedHTMLParserOptions);
`))
	checkTTLog(t, got,
		"log: TypeError true unsafe without policy throws, children intact",
		"log: true safe returns a stream",
		"log: <b>via default policy</b>",
		"log: true")
}
