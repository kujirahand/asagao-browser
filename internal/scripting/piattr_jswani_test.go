//go:build asagao_js

package scripting

import "testing"

func TestPIAttributesFromData(t *testing.T) {
	got := runJS(t, `
var pi = document.createProcessingInstruction("t", 'a="b" x="yy"');
console.log(pi.nodeType, pi.target, pi.hasAttributes(), pi.getAttributeNames().join(","));
console.log(pi.getAttribute("a"), pi.getAttribute("x"), pi.getAttribute("X"), pi.hasAttribute("nope"));
var bad = document.createProcessingInstruction("t", 'name="p" name="q"');
console.log(bad.hasAttributes(), bad.getAttributeNames().length, bad.data);
var single = document.createProcessingInstruction("t", "a='b'   c = \"d\"");
console.log(single.getAttributeNames().join(","), single.data);`)
	want := `log: 7 t true a,x|log: b yy null false|log: false 0 name="p" name="q"|log: a,c a='b'   c = "d"`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestPIAttributeMutation(t *testing.T) {
	got := runJS(t, `
var pi = document.createProcessingInstruction("t", 'a="b" x="yy"');
pi.setAttribute("x", "yy2");
console.log(pi.data, pi.getAttribute("x"));
pi.removeAttribute("x");
pi.setAttribute("z", "1");
console.log(pi.data, pi.getAttributeNames().join(","));
pi.setAttribute("esc", 'a&b"c<d>e');
console.log(pi.data);
console.log(pi.getAttribute("esc"));
pi.data = "";
console.log(pi.hasAttributes());
console.log(pi.toggleAttribute("n"), pi.data, pi.toggleAttribute("n"), pi.data);`)
	want := `log: a="b" x="yy2" yy2|log: a="b" z="1" a,z|log: a="b" z="1" esc="a&amp;b&quot;c&lt;d&gt;e"|log: a&b"c<d>e|log: false|log: true n="" false `
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestPIAttributeValidation(t *testing.T) {
	got := runJS(t, `
var pi = document.createProcessingInstruction("t", "");
function throwsName(f) { try { f(); return "no"; } catch (e) { return e.name; } }
console.log(throwsName(function () { pi.setAttribute("$foo", "v"); }));
console.log(throwsName(function () { pi.setAttribute("ok", "a\0b"); }));
console.log(throwsName(function () { pi.setAttribute("ok", "\uD800"); }));
console.log(throwsName(function () { pi.setAttribute("\uD800", "v"); }));
console.log(throwsName(function () { pi.toggleAttribute("a b"); }));
console.log(throwsName(function () { pi.setAttribute("\u{10000}", "v"); }), pi.getAttribute("\u{10000}"));
console.log(throwsName(function () { pi.setAttribute("ok", "\u{10FFFF}"); }));`)
	want := "log: InvalidCharacterError|log: InvalidCharacterError|log: InvalidCharacterError|log: InvalidCharacterError|log: InvalidCharacterError|log: no v|log: no"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestPIAttributeMutationRecord(t *testing.T) {
	got := runJS(t, `
var pi = document.createProcessingInstruction("t", 'a="b"');
var mo = new MutationObserver(function () {});
mo.observe(pi, { characterData: true, attributes: true });
pi.setAttribute("a", "c");
var recs = mo.takeRecords();
console.log(recs.length, recs[0].type, recs[0].target === pi);
pi.removeAttribute("absent");
console.log(mo.takeRecords().length);`)
	want := "log: 1 characterData true|log: 0"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestPIFromHTMLParser(t *testing.T) {
	got := runJS(t, `
var div = document.createElement("div");
div.innerHTML = '<?t a="b" x="yy"?>';
var pi = div.firstChild;
console.log(pi.nodeType, pi.target, pi.data, pi.getAttribute("a"), pi.getAttribute("x"));`)
	want := "log: 7 t a=\"b\" x=\"yy\" b yy"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
