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

// Selector fixes of the Issue #866 continuation phase: the WebIDL
// arity of the selector methods, EOF closing an attribute-selector
// block, and :lang() matching.

func TestSelectorArity866(t *testing.T) {
	check866(t, `<!doctype html><body></body>`, `
function throwsTypeError(label, fn) {
  try { fn(); bad.push(label + ": no throw"); }
  catch (e) { if (!(e instanceof TypeError)) bad.push(label + ": wrong error " + e); }
}
var el = document.createElement("div");
throwsTypeError("matches", function() { el.matches(); });
throwsTypeError("webkitMatchesSelector", function() { el.webkitMatchesSelector(); });
throwsTypeError("el.querySelector", function() { el.querySelector(); });
throwsTypeError("el.querySelectorAll", function() { el.querySelectorAll(); });
throwsTypeError("doc.querySelector", function() { document.querySelector(); });
throwsTypeError("doc.querySelectorAll", function() { document.querySelectorAll(); });
`)
}

func TestUnclosedAttrSelector866(t *testing.T) {
	check866(t, `<!doctype html><body></body>`, `
var el = document.createElement("div");
el.setAttribute("align", "center");
document.body.appendChild(el);
eq("unclosed matches", el.matches('[align="center"'), true);
eq("closed matches", el.matches('[align="center"]'), true);
eq("unclosed qsa", document.querySelectorAll('[align="center"').length, 1);
eq("unclosed no-match", el.matches('[align="left"'), false);
`)
}

func TestLangPseudo866(t *testing.T) {
	check866(t, `<!doctype html><html lang="en"><body></body></html>`, `
function mk(lang) {
  var d = document.createElement("div");
  if (lang) d.setAttribute("lang", lang);
  document.body.appendChild(d);
  return d;
}
var d1 = mk(null), d2 = mk("fr"), d3 = mk("en-AU");
eq("inherited", d1.matches(":lang(en)"), true);
eq("inherited no", d1.matches(":lang(fr)"), false);
eq("exact", d2.matches(":lang(fr)"), true);
eq("exact no", d2.matches(":lang(en)"), false);
eq("prefix", d3.matches(":lang(en)"), true);
eq("full", d3.matches(":lang(en-AU)"), true);
eq("suffix no", d3.matches(":lang(AU)"), false);
eq("qsa fr", document.querySelectorAll(":lang(fr)").length, 1);
eq("qsa div en", document.querySelectorAll("div:lang(en)").length, 2);
`)
}

// A selector naming a known pseudo-element is valid for the
// query APIs and matches nothing; an unknown pseudo-element is a
// SyntaxError. ::slotted() is the functional form.
func TestPseudoElementQuery866(t *testing.T) {
	check866(t, `<!doctype html><body><div id="x"></div></body>`, `
var el = document.getElementById("x");
eq("before qsa", document.querySelectorAll("div::before").length, 0);
eq("first-line qs", document.querySelector("div:first-line"), null);
eq("slotted qsa", document.querySelectorAll("::slotted(foo)").length, 0);
eq("slotted unclosed", document.querySelectorAll("::slotted(foo").length, 0);
eq("matches before", el.matches("div::after"), false);
function throwsSyntax(label, fn) {
  try { fn(); bad.push(label + ": no throw"); }
  catch (e) { if (e.name !== "SyntaxError") bad.push(label + ": wrong error " + e.name); }
}
throwsSyntax("unknown pseudo-element", function() { document.querySelectorAll("div::example"); });
throwsSyntax("unknown pseudo-element fn", function() { document.querySelectorAll("::example(x)"); });
`)
}

// A relative frame src resolves against the document's own
// directory when the document has a file: URL (the WPT harness
// serves test files this way; ParentNode-querySelector-All.html
// uses a relative src).
func TestDynamicFrameRelativeSrc866(t *testing.T) {
	base := t.TempDir()
	pageDir := filepath.Join(base, "dom", "nodes")
	writeDynFrame(t, filepath.Join(pageDir, "sub"), "frame.html",
		"<html><body><div id=\"root\">relative</div></body></html>")
	doc, err := dom.Parse(strings.NewReader(`<body></body>`))
	if err != nil {
		t.Fatal(err)
	}
	pageURL := &url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(pageDir, "page.html"))}
	logs := &syncLog{}
	session := NewSession(doc, pageURL, nil, logs.add)
	t.Cleanup(session.Close)
	session.SetBaseDir(base)
	session.Run([]Script{{Name: "inline", Source: `
var f = document.createElement("iframe");
f.onload = function() {
  console.log("load", f.contentDocument.getElementById("root").textContent);
};
f.src = "sub/frame.html";
document.body.appendChild(f);
`}})
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(logs.String(), "load relative") && time.Now().Before(deadline) {
		if _, _, err := session.Eval("0", "relframe-pump"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	wantLogs(t, logs, "log: load relative")
}
