package dom

import (
	"strings"
	"testing"
)

func parseXML(t *testing.T, s string) *Document {
	t.Helper()
	doc, err := ParseXML(strings.NewReader(s))
	if err != nil {
		t.Fatalf("ParseXML(%q): %v", s, err)
	}
	return doc
}

func TestParseXMLBasic(t *testing.T) {
	doc := parseXML(t, `<?xml version="1.0"?><root a="1"><child/>text</root>`)
	root := doc.DocumentElement()
	if root == nil || root.Tag != "root" {
		t.Fatalf("root = %v", root)
	}
	if root.Attr["a"] != "1" {
		t.Errorf("attr a = %q", root.Attr["a"])
	}
	if len(root.Children) != 2 || root.Children[0].Tag != "child" || root.Children[1].Text != "text" {
		t.Errorf("children = %+v", root.Children)
	}
	if doc.Body != nil {
		t.Errorf("XML document must have no body")
	}
}

func TestParseXMLNamespaces(t *testing.T) {
	doc := parseXML(t, `<soap:Envelope xmlns:soap="urn:soap" xmlns="urn:default"><soap:Body><item xlink:href="u" xmlns:xlink="urn:xlink" plain="p"/></soap:Body></soap:Envelope>`)
	root := doc.DocumentElement()
	if root.NS != "urn:soap" || root.Prefix != "soap" || root.Tag != "soap:Envelope" {
		t.Errorf("root ns = %q prefix %q tag %q", root.NS, root.Prefix, root.Tag)
	}
	body := root.Children[0]
	if body.NS != "urn:soap" {
		t.Errorf("body ns = %q", body.NS)
	}
	item := body.Children[0]
	if item.NS != "urn:default" || item.Prefix != "" {
		t.Errorf("item ns = %q prefix %q", item.NS, item.Prefix)
	}
	nsOf := func(qname string) string {
		for _, e := range item.AttrEntries() {
			if e.Name == qname {
				return e.NS
			}
		}
		return "<missing>"
	}
	if got := nsOf("xlink:href"); got != "urn:xlink" {
		t.Errorf("xlink:href ns = %q", got)
	}
	if got := nsOf("plain"); got != "" {
		t.Errorf("plain attr ns = %q, want null namespace", got)
	}
	if got := nsOf("xmlns:xlink"); got != "http://www.w3.org/2000/xmlns/" {
		t.Errorf("xmlns:xlink ns = %q", got)
	}
}

func TestParseXMLPrologAndEpilog(t *testing.T) {
	doc := parseXML(t, `<?xml-stylesheet type="text/css" href="s.css"?><!-- c --><root/><?tail data?>`)
	if len(doc.DocChildren) != 4 {
		t.Fatalf("DocChildren = %d, want 4", len(doc.DocChildren))
	}
	pi := doc.DocChildren[0]
	if pi.Tag != piTagName || pi.Attr["target"] != "xml-stylesheet" || pi.Text != `type="text/css" href="s.css"` {
		t.Errorf("prolog PI = %+v", pi)
	}
	if doc.DocChildren[1].Tag != "#comment" {
		t.Errorf("child 1 = %q", doc.DocChildren[1].Tag)
	}
	tail := doc.DocChildren[3]
	if tail.Tag != piTagName || tail.Attr["target"] != "tail" || tail.Text != "data" {
		t.Errorf("epilog PI = %+v", tail)
	}
}

func TestParseXMLDoctype(t *testing.T) {
	doc := parseXML(t, `<!DOCTYPE greeting SYSTEM "hello.dtd"><greeting/>`)
	if doc.Doctype == nil || doc.Doctype.Text != "greeting" || doc.Doctype.Attr["systemId"] != "hello.dtd" {
		t.Errorf("doctype = %+v", doc.Doctype)
	}
	doc = parseXML(t, `<!DOCTYPE greeting PUBLIC "-//X//DTD//EN" "hello.dtd"><greeting/>`)
	if doc.Doctype.Attr["publicId"] != "-//X//DTD//EN" || doc.Doctype.Attr["systemId"] != "hello.dtd" {
		t.Errorf("doctype ids = %v", doc.Doctype.Attr)
	}
}

func TestParseXMLEntitiesAndRefs(t *testing.T) {
	doc := parseXML(t, `<!DOCTYPE r [<!ENTITY greet "Hello &#38; welcome">]><r a="&greet;">x &greet; &lt;tag&gt; &#65;&#x42;</r>`)
	root := doc.DocumentElement()
	if root.Attr["a"] != "Hello & welcome" {
		t.Errorf("attr a = %q", root.Attr["a"])
	}
	if len(root.Children) != 1 || root.Children[0].Text != "x Hello & welcome <tag> AB" {
		t.Errorf("text = %+v", root.Children)
	}
}

func TestParseXMLCDATAAndAttrNormalization(t *testing.T) {
	doc := parseXML(t, "<r a=\"x\ty&#9;z\"><![CDATA[a <b> &amp;]]>plain</r>")
	root := doc.DocumentElement()
	if root.Attr["a"] != "x y\tz" {
		t.Errorf("attr a = %q, want literal tab as space but referenced tab kept", root.Attr["a"])
	}
	if len(root.Children) != 2 || !root.Children[0].CDATA || root.Children[0].Text != "a <b> &amp;" {
		t.Errorf("children = %+v", root.Children)
	}
}

func TestParseXMLErrors(t *testing.T) {
	for _, s := range []string{
		``,                       // no root
		`<root>`,                 // unterminated
		`<root></roo>`,           // mismatched end tag
		`<root a="1" a="2"/>`,    // duplicate attribute
		`<p:root/>`,              // unbound prefix
		`<root>&undef;</root>`,   // undefined entity
		`<root>&#0;</root>`,      // invalid char ref
		`<root>a]]>b</root>`,     // ]]> in content
		`<a/><b/>`,               // two roots
		`<root><?xml v?></root>`, // reserved PI target
		`text<root/>`,            // content before the root
		`<root a="<"/>`,          // '<' in attribute value
		`<root>&#x110000;</root>`,
		`<root xmlns:p="urn:x" xmlns:q="urn:x" p:a="1" q:a="2"/>`, // duplicate after NS resolution
	} {
		if _, err := ParseXML(strings.NewReader(s)); err == nil {
			t.Errorf("ParseXML(%q): expected an error, got none", s)
		}
	}
}
