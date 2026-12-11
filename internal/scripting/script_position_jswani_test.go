//go:build asagao_js

package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #496: the parser keeps <script> elements out of the DOM tree and
// the session used to synthesize every script node under <head>. A script
// in the body therefore had the wrong parentNode and was missing from its
// real parent's childNodes, which breaks React hydration of any root
// whose SSR markup contains a script (Yahoo's <div id="logger"> root is
// a lone inline <script>). The session now places each parser script's
// node at the position ScriptRef recorded during the parse.
const scriptPosDoc = `<html><head><script>var h = 1;</script><title>T</title></head><body><div id="logger"><script>window.__cs = document.currentScript;</script><span>after</span></div><script src="ext.js"></script></body></html>`

func runScriptPos(t *testing.T, probe string) string {
	t.Helper()
	log, out := collectLog()
	doc := parseDoc(t, scriptPosDoc)
	scripts := Collect(doc, func(src string) (string, bool) {
		if src == "ext.js" {
			return "void 0;", true
		}
		return "", false
	})
	scripts = append(scripts, Script{Name: "probe", Source: probe})
	New().Run(doc, scripts, log)
	return strings.Join(*out, "|")
}

func TestParserScriptKeepsBodyPosition(t *testing.T) {
	got := runScriptPos(t, `
var lg = document.getElementById("logger");
console.log(Array.prototype.map.call(lg.childNodes, function(n) { return n.nodeName; }).join(","));
var sc = lg.childNodes[0];
console.log(sc.parentNode === lg, window.__cs === sc, sc.textContent);`)
	want := "log: SCRIPT,SPAN|log: true true window.__cs = document.currentScript;"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestParserScriptKeepsHeadPosition(t *testing.T) {
	got := runScriptPos(t, `
var head = document.head;
console.log(head.childNodes[0].nodeName, head.childNodes[0].parentNode === head,
  head.childNodes[1].nodeName);`)
	want := "log: SCRIPT true TITLE"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Two scripts in one parent can share an anchor: neither is kept in the
// tree, and a dropped <style> between them is not kept either, so both
// record Prev == nil. Their relative order must still survive.
func TestParserScriptsSharingAnAnchorKeepOrder(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, `<html><head></head><body><div id="x"><script>var a = 1;</script><style>p { color: red; }</style><script>var b = 2;</script><span>s</span></div></body></html>`)
	scripts := Collect(doc, func(string) (string, bool) { return "", false })
	scripts = append(scripts, Script{Name: "probe", Source: `
var x = document.getElementById("x");
console.log(Array.prototype.map.call(x.childNodes, function(n) { return n.nodeName; }).join(","));
var scripts = document.getElementsByTagName("script");
console.log(scripts[0].textContent, scripts[1].textContent);`})
	New().Run(doc, scripts, log)
	got := strings.Join(*out, "|")
	want := "log: SCRIPT,SCRIPT,SPAN|log: var a = 1; var b = 2;"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A ref without a recorded position (built by hand) falls back to <head>,
// and the fallback must not disturb the recorded position of a parsed
// script that sits at the head's start, even when the hand-built ref
// comes first in Scripts order (Codex Terra review).
func TestPositionlessRefFallsBackToHead(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, scriptPosDoc)
	doc.Scripts = append([]dom.ScriptRef{{Text: "void 0;", Attr: map[string]string{}}}, doc.Scripts...)
	scripts := Collect(doc, func(src string) (string, bool) {
		if src == "ext.js" {
			return "void 0;", true
		}
		return "", false
	})
	scripts = append(scripts, Script{Name: "probe", Source: `
var scripts = document.getElementsByTagName("script");
console.log(scripts.length, document.head.childNodes[0].nodeName,
  scripts[0].parentNode === document.head, scripts[1].parentNode === document.head);`})
	New().Run(doc, scripts, log)
	got := strings.Join(*out, "|")
	want := "log: 4 SCRIPT true true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// When the recorded sibling is no longer in the parent (here removed by
// hand before the session starts), the script node still lands in its
// recorded parent, appended.
func TestParserScriptWithMissingAnchorStaysInParent(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, `<html><head></head><body><p id="a">x</p><script src="ext.js"></script></body></html>`)
	ext := doc.Scripts[0]
	if ext.Prev == nil {
		t.Fatal("ext script has no recorded anchor")
	}
	body := ext.Parent
	for i, c := range body.Children {
		if c == ext.Prev {
			body.Children = append(body.Children[:i], body.Children[i+1:]...)
		}
	}
	scripts := Collect(doc, func(src string) (string, bool) {
		if src == "ext.js" {
			return "void 0;", true
		}
		return "", false
	})
	scripts = append(scripts, Script{Name: "probe", Source: `
var scripts = document.getElementsByTagName("script");
console.log(scripts[0].parentNode === document.body,
  document.body.childNodes.length === 1 &&
  document.body.childNodes[document.body.childNodes.length - 1] === scripts[0]);`})
	New().Run(doc, scripts, log)
	got := strings.Join(*out, "|")
	want := "log: true true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// Moving a parser script's node within the document must not run it a
// second time: parser scripts are pre-marked as started at install,
// wherever their nodes sit.
func TestMovedParserScriptDoesNotRunAgain(t *testing.T) {
	log, out := collectLog()
	doc := parseDoc(t, `<html><head></head><body><script>window.__n = (window.__n || 0) + 1;</script><script>document.body.appendChild(document.getElementsByTagName("script")[0]);</script></body></html>`)
	scripts := Collect(doc, func(string) (string, bool) { return "", false })
	scripts = append(scripts, Script{Name: "probe", Source: `console.log(window.__n);`})
	New().Run(doc, scripts, log)
	got := strings.Join(*out, "|")
	want := "log: 1"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestParserScriptDocumentOrderAndSiblings(t *testing.T) {
	got := runScriptPos(t, `
var scripts = document.getElementsByTagName("script");
console.log(scripts.length, scripts[0].parentNode === document.head,
  scripts[1].parentNode.id, scripts[2].parentNode === document.body,
  scripts[2].previousSibling.id, scripts[2].getAttribute("src"));`)
	want := "log: 3 true logger true logger ext.js"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
