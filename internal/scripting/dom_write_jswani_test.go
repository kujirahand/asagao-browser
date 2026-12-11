//go:build asagao_js

package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

const writeDoc = `<html><body>
<div id="main" class="a"><p id="p1">one <b>bold</b></p><p id="p2">two</p></div>
<ul id="list"><li>x</li></ul>
</body></html>`

// runWrite runs src against writeDoc and returns the document and the log.
func runWrite(t *testing.T, src string) (*dom.Document, string) {
	t.Helper()
	doc := parseDoc(t, writeDoc)
	log, out := collectLog()
	New().Run(doc, []Script{{Name: "t", Source: src}}, log)
	return doc, strings.Join(*out, "|")
}

func find(n *dom.Node, id string) *dom.Node {
	if n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if r := find(c, id); r != nil {
			return r
		}
	}
	return nil
}

func TestTextContentSetter(t *testing.T) {
	doc, got := runWrite(t, `var m = document.getElementById("main");
console.log(m.textContent);
m.textContent = "replaced";
console.log(m.textContent);
document.getElementById("list").textContent = "";`)
	if want := "log: one boldtwo|log: replaced"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	m := find(doc.Body, "main")
	if len(m.Children) != 1 || !m.Children[0].IsText() || m.Children[0].Text != "replaced" || m.Children[0].Parent != m {
		t.Errorf("main children = %+v", m.Children)
	}
	if l := find(doc.Body, "list"); len(l.Children) != 0 {
		t.Errorf("list children = %d, want 0", len(l.Children))
	}
	if find(doc.Body, "p1") != nil {
		t.Error("old child p1 still in the tree")
	}
}

func TestSetRemoveAttribute(t *testing.T) {
	doc, got := runWrite(t, `var m = document.getElementById("main");
m.setAttribute("Data-X", "7");
m.setAttribute("class", "b");
console.log(m.getAttribute("data-x"), m.hasAttribute("class"));
m.removeAttribute("CLASS");
console.log(m.hasAttribute("class"));
m.setAttribute("id", "renamed");
console.log(m.id, document.getElementById("renamed") === m);`)
	if want := "log: 7 true|log: false|log: renamed true"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	m := find(doc.Body, "renamed")
	if m == nil || m.Attr["data-x"] != "7" {
		t.Errorf("attrs = %v", m)
	}
	if _, ok := m.Attr["class"]; ok {
		t.Error("class not removed")
	}
}

func TestCreateAndAppend(t *testing.T) {
	doc, got := runWrite(t, `var li = document.createElement("LI");
li.setAttribute("id", "new");
li.appendChild(document.createTextNode("hello"));
var list = document.getElementById("list");
list.appendChild(li);
console.log(list.textContent, document.querySelectorAll("li").length);
// moving an existing node detaches it from its old parent
list.appendChild(document.getElementById("p2"));`)
	if want := "log: xhello 2"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	list := find(doc.Body, "list")
	li := find(doc.Body, "new")
	if li == nil || li.Tag != "li" || li.Parent != list || len(li.Children) != 1 || li.Children[0].Text != "hello" || li.Children[0].Parent != li {
		t.Fatalf("new li = %+v", li)
	}
	p2 := find(doc.Body, "p2")
	main := find(doc.Body, "main")
	if p2.Parent != list || list.Children[len(list.Children)-1] != p2 {
		t.Error("p2 not appended to list")
	}
	for _, c := range main.Children {
		if c == p2 {
			t.Error("p2 still a child of main")
		}
	}
}

func TestRemoveChildAndRemove(t *testing.T) {
	doc, got := runWrite(t, `var m = document.getElementById("main");
var p1 = document.getElementById("p1");
m.removeChild(p1);
console.log(m.textContent);
document.getElementById("p2").remove();
console.log(m.textContent === "");
try { m.removeChild(p1); } catch (e) { console.log("threw"); }
try { m.appendChild(m); } catch (e) { console.log("cycle"); }`)
	if want := "log: two|log: true|log: threw|log: cycle"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	if find(doc.Body, "p1") != nil || find(doc.Body, "p2") != nil {
		t.Error("removed nodes still in the tree")
	}
}

func TestBodyRemovalResyncsDocument(t *testing.T) {
	doc, _ := runWrite(t, `document.body.remove();`)
	if doc.Body == nil {
		t.Fatal("doc.Body is nil after body removal")
	}
	if doc.Body.Tag != "body" || len(doc.Body.Children) != 0 {
		t.Errorf("doc.Body = %+v, want a fresh empty body", doc.Body)
	}
	if doc.Body.Parent == nil || doc.Body.Parent.Tag != "html" {
		t.Errorf("resynced body is not attached under html: %+v", doc.Body.Parent)
	}
}

func TestDocumentElementTextWipeResyncs(t *testing.T) {
	doc, _ := runWrite(t, `document.documentElement.textContent = "wiped";`)
	if doc.Body == nil || len(doc.Body.Children) != 0 {
		t.Errorf("doc.Body = %+v, want a fresh empty body", doc.Body)
	}
}
