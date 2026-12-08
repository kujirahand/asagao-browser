package dom

import (
	"strings"
	"testing"
)

func TestSheetsDocumentOrder(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><head>
<style>a{}</style>
<link rel="stylesheet" href="one.css">
<link rel="alternate stylesheet" href="alt.css">
<link rel="icon" href="icon.png">
<link rel="stylesheet">
<style>b{}</style>
<LINK REL="Stylesheet" HREF="two.css">
</head><body></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	want := []SheetRef{{Text: "a{}"}, {Href: "one.css"}, {Text: "b{}"}, {Href: "two.css"}}
	if len(doc.Sheets) != len(want) {
		t.Fatalf("Sheets = %+v, want %+v", doc.Sheets, want)
	}
	for i, w := range want {
		if doc.Sheets[i] != w {
			t.Errorf("Sheets[%d] = %+v, want %+v", i, doc.Sheets[i], w)
		}
	}
	if len(doc.StylesheetText) != 2 {
		t.Errorf("StylesheetText = %v, want the two <style> texts", doc.StylesheetText)
	}
}

// Issue #496: ScriptRef records where each <script> sat (parent and
// preceding kept sibling), so the scripting layer can place a node for
// it at the original position even though scripts stay out of the tree.
func TestScriptRefRecordsPosition(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<html><head><script>var h = 1;</script><title>T</title></head><body><div id="logger"><script>var b = 2;</script><span>after</span></div><script src="ext.js"></script></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Scripts) != 3 {
		t.Fatalf("Scripts = %d, want 3", len(doc.Scripts))
	}
	head, body := doc.Scripts[0], doc.Scripts[1]
	if head.Parent == nil || head.Parent.Tag != "head" || head.Prev != nil {
		t.Errorf("head script: Parent=%v Prev=%v, want head / nil", head.Parent, head.Prev)
	}
	if body.Parent == nil || body.Parent.Tag != "div" || body.Parent.Attr["id"] != "logger" || body.Prev != nil {
		t.Errorf("body script: Parent=%v Prev=%v, want div#logger / nil", body.Parent, body.Prev)
	}
	ext := doc.Scripts[2]
	if ext.Parent != doc.Body {
		t.Errorf("ext script: Parent = %v, want the body node", ext.Parent)
	}
	if ext.Prev == nil || ext.Prev.Tag != "div" || ext.Prev.Attr["id"] != "logger" {
		t.Errorf("ext script: Prev = %v, want div#logger", ext.Prev)
	}
}

func TestFrameset(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<frameset cols="50%,50%"><frame src="a.html"><frame src="b.html"></frameset>`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Frameset == nil {
		t.Fatal("Frameset is nil")
	}
	if got := doc.Frameset.Attr["cols"]; got != "50%,50%" {
		t.Errorf("cols = %q", got)
	}
	doc, _ = Parse(strings.NewReader(`<p>hi</p>`))
	if doc.Frameset != nil {
		t.Error("Frameset set for a normal document")
	}
}
