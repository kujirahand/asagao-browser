//go:build asagao_js

package scripting

import "testing"

const ctorHTML = `<html><head></head><body></body></html>`

// Issue #570: the CSSStyleSheet constructor.
func TestCSSStyleSheetConstructor(t *testing.T) {
	got := eval490(t, ctorHTML, `
var out = [];
out.push(typeof CSSStyleSheet);
var s = new CSSStyleSheet();
out.push(s instanceof CSSStyleSheet, s.constructor.name, String(s), s.ownerRule === null);
out.push(s.cssRules.length);
out.push(s.insertRule(".a { color: red; }", 0), s.cssRules[0].cssText, s.cssRules[0].selectorText);
s.deleteRule(0);
out.push(s.cssRules.length);
out.join("|");
`)
	want := "function|true|CSSStyleSheet|[object CSSStyleSheet]|true|0|0|.a { color: red; }|.a|0"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCSSStyleSheetReplace(t *testing.T) {
	got := eval490(t, ctorHTML, `
var out = [];
var s = new CSSStyleSheet();
out.push(s.replaceSync("p { top: 0; } div { left: 0; }"), s.cssRules.length);
var p = s.replace("span { color: blue; }");
out.push(p instanceof Promise, s.cssRules.length, s.cssRules[0].selectorText);
out.join("|");
`)
	want := "|2|true|1|span"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCSSStyleSheetOptionsAndAdopted(t *testing.T) {
	got := eval490(t, ctorHTML, `
var out = [];
var s = new CSSStyleSheet({ media: "print", disabled: true });
out.push(s.media.mediaText, s.disabled);
out.push(Array.isArray(document.adoptedStyleSheets), document.adoptedStyleSheets.length);
document.adoptedStyleSheets = [s];
out.push(document.adoptedStyleSheets.length, document.adoptedStyleSheets[0] === s);
out.join("|");
`)
	want := "print|true|true|0|1|true"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// Sheets that come from the document share the same prototype:
// instanceof holds for them too, and the prototype carries
// replaceSync / replace (Terra review, Issue #570).
func TestCSSStyleSheetParsedSheetInstanceof(t *testing.T) {
	got := eval490(t, `<html><head><style>.a { color: red; }</style></head><body><p>hi</p></body></html>`, `
var out = [];
var s0 = document.styleSheets[0];
out.push(s0 instanceof CSSStyleSheet);
out.push(typeof CSSStyleSheet.prototype.replaceSync, typeof CSSStyleSheet.prototype.replace);
s0.replaceSync(".b { top: 0; }");
out.push(s0.cssRules.length, s0.cssRules[0].selectorText);
out.join("|")`)
	want := "true|function|function|1|.b"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
