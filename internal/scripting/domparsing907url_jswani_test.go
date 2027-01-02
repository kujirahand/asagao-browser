//go:build asagao_js

package scripting

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #907: script.async is true while the force async flag is set
// (scripts a page creates, or a fragment parse makes) and reflects the
// attribute once the flag is cleared; the document parser clears it on
// its own scripts.
func TestScriptAsyncProperty(t *testing.T) {
	got := runJS(t, `
var sc = document.createElement("script");
console.log("created", sc.async, sc.hasAttribute("async"));
sc.async = false;
console.log("cleared", sc.async, sc.hasAttribute("async"));
sc.async = true;
console.log("set", sc.async, sc.hasAttribute("async"));
var at = document.createElement("script");
at.setAttribute("async", "");
at.removeAttribute("async");
console.log("attribute removed", at.async);
var div = document.createElement("div");
div.innerHTML = "<script src='x.js'></" + "script>";
console.log("fragment", div.firstChild.async);
var svg = document.createElementNS("http://www.w3.org/2000/svg", "script");
console.log("svg", svg.async);
var parsed = new DOMParser().parseFromString("<script></" + "script><script async></" + "script>", "text/html").querySelectorAll("script");
console.log("parsed", parsed[0].async, parsed[1].async);
console.log("current", document.currentScript === null);
`)
	want := "log: created true false|log: cleared false false|log: set true true|" +
		"log: attribute removed false|log: fragment true|log: svg undefined|" +
		"log: parsed false true|log: current true"
	if got != want {
		t.Errorf("log = %q\nwant  %q", got, want)
	}
}

// A streamed script without async blocks the streaming parse, so a
// data: one runs before the markup after it; with async it does not
// (Issue #907).
func TestStreamedDataScriptBlocking(t *testing.T) {
	got := runDisclosure(t, `<div id="t"></div>`, `
window.ev = [];
var w = document.getElementById("t").streamHTMLUnsafe({runScripts: true}).getWriter();
w.write("<script src=\"data:text/javascript,ev.push('blocking')\"></" + "script>" +
  "<script async src=\"data:text/javascript,ev.push('async')\"></" + "script>" +
  "<script>ev.push('inline')</" + "script>");
w.close();
`, `console.log(ev.join());`)
	if want := "log: blocking,inline,async"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Issue #907 (WPT DOMParser-parseFromString-url-moretests): a frame
// document reports its absolute URL, pushState in the frame included,
// and a DOMParser document takes the URL of the window its parser was
// constructed in, whichever window the method came from.
func TestFrameDocumentAndDOMParserURL(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/a.html", `<html><body><p id="x">A</p></body></html>`)
	writeDynFrame(t, dir, "sub/b.html", `<html><body><script>history.pushState(null, "", "/pushed");</script></body></html>`)
	doc, err := dom.Parse(strings.NewReader(`<body><iframe id="f"></iframe></body>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL := &url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "page.html"))}
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	session.SetBaseDir(dir)
	session.Run([]Script{{Name: "inline", Source: `
var f = document.getElementById("f");
var page = document.URL, old;
console.log("initial", f.contentDocument.URL);
f.onload = function() {
  var w = f.contentWindow;
  var call = DOMParser.prototype.parseFromString;
  if (!old) {
    console.log("frame", w.document.URL, w.document.documentURI, f.contentDocument.URL);
    console.log("own", new w.DOMParser().parseFromString("", "text/html").URL);
    console.log("page parser, frame method",
      w.DOMParser.prototype.parseFromString.call(new DOMParser(), "<a/>", "text/xml").URL === page);
    old = new w.DOMParser();
    console.log("frame parser, page method", call.call(old, "", "text/html").URL);
    f.src = "/sub/b.html";
    return;
  }
  console.log("old parser", old.parseFromString("", "text/html").URL);
  console.log("pushed", w.document.URL, new w.DOMParser().parseFromString("", "text/html").URL);
  console.log("done");
};
f.src = "/sub/a.html?1";
`}})
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(logs.String(), "log: done") && time.Now().Before(deadline) {
		if _, _, err := session.Eval("0", "pump"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	const a = "file:///sub/a.html?1"
	wantLogs(t, logs,
		"log: initial about:blank",
		"log: frame "+a+" "+a+" "+a,
		"log: own "+a,
		"log: page parser, frame method true",
		"log: frame parser, page method "+a,
		"log: old parser "+a,
		"log: pushed file:///pushed file:///pushed",
		"log: done",
	)
}

// A relative frame src inside a frame reached through a root-relative
// reference resolves against that frame document's directory, still
// under the base directory (Issue #907).
func TestNestedRelativeFrameUnderRootRelativeFrame(t *testing.T) {
	dir := t.TempDir()
	writeDynFrame(t, dir, "sub/outer.html", `<html><body><script>
var i = document.createElement("iframe");
i.onload = function() { console.log("inner", i.contentDocument.getElementById("x").textContent, i.contentDocument.URL); };
i.src = "inner.html";
document.body.appendChild(i);
</script></body></html>`)
	writeDynFrame(t, dir, "sub/inner.html", `<html><body><p id="x">I</p></body></html>`)
	doc, err := dom.Parse(strings.NewReader(`<body></body>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL := &url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "page.html"))}
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	defer session.Close()
	session.SetBaseDir(dir)
	session.Run([]Script{{Name: "inline", Source: `
var f = document.createElement("iframe"); f.src = "/sub/outer.html"; document.body.appendChild(f);`}})
	want := "log: inner I file:///sub/inner.html"
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(logs.String(), "inner") && time.Now().Before(deadline) {
		if _, _, err := session.Eval("0", "pump"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	wantLogs(t, logs, want)
}
