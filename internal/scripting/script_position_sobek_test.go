//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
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
