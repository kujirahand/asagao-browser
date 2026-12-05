package dom

import (
	"strings"
	"testing"
)

func parseBody(t *testing.T, html string) *Node {
	t.Helper()
	doc, err := Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return doc.Body
}

func TestPlaintextEditorOnlyPlainTextChildren(t *testing.T) {
	body := parseBody(t, `<html><body><div id="a" contenteditable="plaintext-only">memo</div><div id="b" contenteditable="plaintext-only">a<b>bold</b></div><div id="c" contenteditable="true">memo</div></body></html>`)
	byID := map[string]*Node{}
	var walk func(*Node)
	walk = func(n *Node) {
		if id := n.Attr["id"]; id != "" {
			byID[id] = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(body)
	if !PlaintextEditor(byID["a"]) {
		t.Error("plain text plaintext-only host should be a plaintext editor")
	}
	if PlaintextEditor(byID["b"]) {
		t.Error("host with element children must not be a plaintext editor")
	}
	if PlaintextEditor(byID["c"]) {
		t.Error("contenteditable=true host must not be a plaintext editor")
	}
	if !PlaintextEditingHost(byID["b"]) {
		t.Error("decorated plaintext-only host is still an editing host")
	}
}

func TestSetTextContentReplacesChildren(t *testing.T) {
	body := parseBody(t, `<html><body><div id="a" contenteditable="plaintext-only">old</div></body></html>`)
	var div *Node
	var walk func(*Node)
	walk = func(n *Node) {
		if n.Attr["id"] == "a" {
			div = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(body)
	SetTextContent(div, "new\ntext")
	if len(div.Children) != 1 || div.Children[0].Text != "new\ntext" || div.Children[0].Parent != div {
		t.Fatalf("children = %+v, want one text node with the new text", div.Children)
	}
	SetTextContent(div, "")
	if len(div.Children) != 0 {
		t.Fatalf("children = %+v, want none for empty text", div.Children)
	}
}
