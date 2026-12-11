//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Issue #490: document.styleSheets / element.sheet / CSSStyleSheet.
// styled-components on Yahoo! News reads document.styleSheets and
// crashed on its undefined .length, which broke React hydration and
// left the article body unrendered.
func eval490(t *testing.T, html, src string) string {
	t.Helper()
	log, _ := collectLog()
	doc := parseDoc(t, html)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, has, err := s.Eval(src, "stylesheet490")
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		t.Fatal("no value")
	}
	return got
}

func TestStyleSheetsParsedDocument(t *testing.T) {
	got := eval490(t, `<html><head><style media="print">.a { color: red; } @media screen { .b { top: 0; } }</style><link rel="stylesheet" href="x.css"></head><body><p>hi</p></body></html>`, `
var out = [];
var ss = document.styleSheets;
out.push(ss.length, typeof ss.item);
var s0 = ss[0];
out.push(s0.cssRules.length);
out.push(s0.cssRules[0].cssText, s0.cssRules[0].selectorText, s0.cssRules[0].style.getPropertyValue("color"));
out.push(s0.cssRules[1].type, s0.cssRules.item(9) === null);
out.push(s0.href === null, s0.type, s0.disabled, s0.ownerNode === null, s0.media.mediaText, s0.media.length);
var s1 = ss.item(1);
out.push(s1.href, s1.cssRules.length);
var link = document.getElementsByTagName("link")[0];
out.push(s1.ownerNode === link, link.sheet === s1);
out.push(ss.item(5) === null);
out.join("|");
`)
	want := "2|function|2|.a { color: red; }|.a|red|4|true|true|text/css|false|true|print|1|x.css|0|true|true|true"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestStyleSheetInsertDeleteOnParsedSheet(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<html><head><style>.a { color: red; }</style></head><body></body></html>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var out = [];
var sh = document.styleSheets[0];
out.push(sh.insertRule(".b { color: blue; }", 1));
out.push(sh.cssRules.length, sh.cssRules[1].cssText);
sh.deleteRule(0);
out.push(sh.cssRules.length, sh.cssRules[0].cssText);
var threw = 0;
try { sh.insertRule(".c { }", 5); } catch (e) { threw++; }
try { sh.insertRule("not a rule", 0); } catch (e) { threw++; }
try { sh.deleteRule(3); } catch (e) { threw++; }
out.push(threw);
out.join("|");
`, "stylesheet490insert")
	if err != nil {
		t.Fatal(err)
	}
	want := "1|2|.b { color: blue; }|1|.b { color: blue; }|3"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	// The write must land in the document sheet text layout reads.
	if len(doc.Sheets) != 1 || !strings.Contains(doc.Sheets[0].Text, ".b") || strings.Contains(doc.Sheets[0].Text, ".a") {
		t.Errorf("doc.Sheets not updated: %+v", doc.Sheets)
	}
}

// The styled-components pattern: create a <style>, append it, then
// find its sheet (element.sheet, or the styleSheets scan by
// ownerNode) and insertRule into it.
func TestStyleSheetCreatedElementPattern(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<html><head></head><body><p>x</p></body></html>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var out = [];
var el = document.createElement("style");
document.head.appendChild(el);
var sheet = el.sheet;
if (!sheet) { // the fallback scan styled-components uses
  for (var i = 0; i < document.styleSheets.length; i++) {
    if (document.styleSheets[i].ownerNode === el) { sheet = document.styleSheets[i]; break; }
  }
}
out.push(!!sheet);
out.push(sheet === el.sheet);
var scanned = null;
for (var i = 0; i < document.styleSheets.length; i++) {
  if (document.styleSheets[i].ownerNode === el) scanned = document.styleSheets[i];
}
out.push(scanned === sheet);
sheet.insertRule(".c1 { color: green; }", 0);
sheet.insertRule(".c2 { color: lime; }", 1);
out.push(sheet.cssRules.length, sheet.cssRules[0].cssText);
out.push(el.textContent.indexOf(".c2") >= 0);
sheet.deleteRule(0);
out.push(sheet.cssRules.length, sheet.cssRules[0].selectorText);
out.join("|");
`, "stylesheet490created")
	if err != nil {
		t.Fatal(err)
	}
	want := "true|true|true|2|.c1 { color: green; }|true|1|.c2"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	found := false
	for _, ref := range doc.Sheets {
		if strings.Contains(ref.Text, ".c2") {
			found = true
		}
	}
	if !found {
		t.Errorf("inserted rule not visible in doc.Sheets: %+v", doc.Sheets)
	}
}

// A detached <style> edited through its sheet must not enter
// document.styleSheets or doc.Sheets until it is inserted, and
// re-inserting it must not duplicate the sheet (Sol review,
// Issue #490).
func TestStyleSheetDetachedAndReinserted(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<html><head></head><body></body></html>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var out = [];
var el = document.createElement("style");
el.sheet.insertRule(".d { color: red; }", 0);
out.push(document.styleSheets.length);
document.head.appendChild(el);
out.push(document.styleSheets.length, document.styleSheets[0].cssRules.length);
document.head.removeChild(el);
document.head.appendChild(el);
out.push(document.styleSheets.length);
out.push(el.sheet === document.styleSheets[0]);
out.join("|");
`, "stylesheet490detached")
	if err != nil {
		t.Fatal(err)
	}
	if want := "0|1|1|1|true"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	count := 0
	for _, ref := range doc.Sheets {
		if strings.Contains(ref.Text, ".d") {
			count++
		}
	}
	if count != 1 {
		t.Errorf("doc.Sheets entries containing .d = %d, want 1 (%+v)", count, doc.Sheets)
	}
}

func TestCompareDocumentPosition490(t *testing.T) {
	got := eval490(t, `<div id="a"><p id="b">x</p></div><div id="c">y</div>`, `
var a = document.getElementById("a"), b = document.getElementById("b"), c = document.getElementById("c");
var d = document.createElement("i");
[a.compareDocumentPosition(a), a.compareDocumentPosition(b), b.compareDocumentPosition(a),
 a.compareDocumentPosition(c), c.compareDocumentPosition(a), a.compareDocumentPosition(d)].join("|");
`)
	// same 0; descendant CONTAINED_BY|FOLLOWING=20; ancestor
	// CONTAINS|PRECEDING=10; following sibling subtree 4; preceding
	// 2; disconnected 1|32|(2 or 4) — the direction bit depends on
	// pointer order, so only its class is checked here.
	parts := strings.Split(got, "|")
	if len(parts) != 6 || strings.Join(parts[:5], "|") != "0|20|10|4|2" {
		t.Errorf("got %q, want prefix 0|20|10|4|2", got)
	}
	if v := parts[5]; v != "35" && v != "37" {
		t.Errorf("disconnected = %q, want 35 or 37", v)
	}
	// The reverse call must report the opposite direction and
	// repeated calls must be stable.
	got2 := eval490(t, `<div id="a">x</div>`, `
var a = document.getElementById("a");
var d = document.createElement("i");
var p1 = a.compareDocumentPosition(d), p2 = d.compareDocumentPosition(a);
[(p1 & 2) !== 0, (p2 & 2) !== 0, p1 === a.compareDocumentPosition(d)].join("|");
`)
	if want := "true|false|true"; got2 != want && got2 != "false|true|true" {
		t.Errorf("disconnected antisymmetry: got %q", got2)
	}
}

func TestSplitCSSRules490(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`.a { color: red; }`, []string{`.a { color: red; }`}},
		{".a { content: \"}\"; } .b { top: 0; }", []string{`.a { content: "}"; }`, `.b { top: 0; }`}},
		{"@import \"x.css\"; .a { }", []string{`@import "x.css";`, `.a { }`}},
		{"@media screen { .a { } .b { } } .c { }", []string{`@media screen { .a { } .b { } }`, `.c { }`}},
		{"/* } */ .a { }", []string{`/* } */ .a { }`}},
		{"  \n ", nil},
		{".a { color: red;", []string{".a { color: red;"}},
	}
	for _, c := range cases {
		got := splitCSSRules(c.in)
		if strings.Join(got, "\x00") != strings.Join(c.want, "\x00") {
			t.Errorf("splitCSSRules(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
