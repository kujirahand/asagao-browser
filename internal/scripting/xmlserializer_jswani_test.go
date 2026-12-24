//go:build asagao_js

package scripting

import "testing"

// Issue #907: XMLSerializer per the DOM Parsing specification's XML
// serialization algorithm (namespace fixup included). Cases mirror
// testdata/wpt/domparsing/XMLSerializer-serializeToString.html.
func TestXMLSerializerBasics(t *testing.T) {
	got := runJS(t, `
function parse(s) { return (new DOMParser()).parseFromString(s, "text/xml"); }
function ser(n) { return (new XMLSerializer()).serializeToString(n); }
var doc = parse('<?xml version="1.0" encoding="UTF-8"?><root><child1>value1</child1></root>');
console.log(ser(doc.documentElement));
var doc2 = parse('<html><head></head><body><div></div><span></span></body></html>');
console.log(ser(doc2));
console.log(typeof XMLSerializer, ser(doc.createElement("x")) === "<x/>");
`)
	want := "log: <root><child1>value1</child1></root>|log: <html><head/><body><div/><span/></body></html>|log: function true"
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestXMLSerializerNamespaces(t *testing.T) {
	got := runJS(t, `
function parse(s) { return (new DOMParser()).parseFromString(s, "text/xml").documentElement; }
function ser(n) { return (new XMLSerializer()).serializeToString(n); }
var root = parse('<root xmlns="urn:bar"><outer xmlns=""><inner>value1</inner></outer></root>');
console.log(ser(root));
console.log(ser(parse('<root><child xmlns=""/></root>')));
console.log(ser(parse('<root xmlns="u1"><child xmlns="u1"/></root>')));
var r2 = parse('<root xmlns="urn:foo"/>');
var doc = r2.ownerDocument;
var el = doc.createElementNS('urn:foo', 'another');
console.log(ser(el));
`)
	want := `log: <root xmlns="urn:bar"><outer xmlns=""><inner>value1</inner></outer></root>|log: <root><child/></root>|log: <root xmlns="u1"><child/></root>|log: <another xmlns="urn:foo"/>`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestXMLSerializerTextAndAttrs(t *testing.T) {
	got := runJS(t, `
function parse(s) { return (new DOMParser()).parseFromString(s, "text/xml").documentElement; }
function ser(n) { return (new XMLSerializer()).serializeToString(n); }
var root = parse('<root a="1&quot;2">x &amp; y</root>');
console.log(ser(root));
var frag = root.ownerDocument.createDocumentFragment();
frag.appendChild(root.ownerDocument.createTextNode("t<u"));
console.log(ser(frag));
console.log(ser(root.ownerDocument.createTextNode("a<b")));
`)
	want := `log: <root a="1&quot;2">x &amp; y</root>|log: t&lt;u|log: a&lt;b`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
