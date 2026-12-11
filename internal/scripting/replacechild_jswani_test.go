//go:build asagao_js

package scripting

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #727: Node.replaceChild, exercised the way jQuery's
// replaceWith reaches it on real pages.

const replaceDoc = `<html><body>
<div id="main"><p id="p1">one</p><p id="p2">two</p><p id="p3">three</p></div>
<div id="other"><span id="mv">move</span></div>
</body></html>`

func runReplace(t *testing.T, src string) (*dom.Document, string) {
	t.Helper()
	doc := parseDoc(t, replaceDoc)
	log, out := collectLog()
	New().Run(doc, []Script{{Name: "t", Source: src}}, log)
	return doc, strings.Join(*out, "|")
}

func childIDs(n *dom.Node) string {
	var ids []string
	for _, c := range n.Children {
		if c.IsText() {
			ids = append(ids, "#text:"+c.Text)
		} else {
			ids = append(ids, c.Tag+"#"+c.Attr["id"])
		}
	}
	return strings.Join(ids, ",")
}

func TestReplaceChildBasic(t *testing.T) {
	doc, got := runReplace(t, `var m = document.getElementById("main");
var p1 = document.getElementById("p1");
var nu = document.createElement("em");
nu.setAttribute("id", "nu");
nu.textContent = "new";
var ret = m.replaceChild(nu, p1);
console.log(ret === p1, p1.parentNode === null, nu.parentNode === m);`)
	if want := "log: true true true"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	main := find(doc.Body, "main")
	if got := childIDs(main); got != "em#nu,p#p2,p#p3" {
		t.Errorf("main children = %q, want the new node in p1's place", got)
	}
	if find(doc.Body, "p1") != nil {
		t.Error("replaced p1 still in the tree")
	}
}

func TestReplaceChildMovesExistingNode(t *testing.T) {
	doc, got := runReplace(t, `var m = document.getElementById("main");
var mv = document.getElementById("mv");
var p2 = document.getElementById("p2");
var ret = m.replaceChild(mv, p2);
console.log(ret === p2, document.getElementById("other").childNodes.length);`)
	if want := "log: true 0"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	main := find(doc.Body, "main")
	if got := childIDs(main); got != "p#p1,span#mv,p#p3" {
		t.Errorf("main children = %q, want mv in p2's place", got)
	}
}

func TestReplaceChildWithSibling(t *testing.T) {
	// The new node is a following sibling of the replaced one.
	doc, _ := runReplace(t, `var m = document.getElementById("main");
m.replaceChild(document.getElementById("p3"), document.getElementById("p1"));`)
	main := find(doc.Body, "main")
	if got := childIDs(main); got != "p#p3,p#p2" {
		t.Errorf("following-sibling case: main children = %q, want [p3 p2]", got)
	}
	// The new node is a preceding sibling of the replaced one.
	doc, _ = runReplace(t, `var m = document.getElementById("main");
m.replaceChild(document.getElementById("p1"), document.getElementById("p3"));`)
	main = find(doc.Body, "main")
	if got := childIDs(main); got != "p#p2,p#p1" {
		t.Errorf("preceding-sibling case: main children = %q, want [p2 p1]", got)
	}
}

func TestReplaceChildSelfIsNoOp(t *testing.T) {
	doc, got := runReplace(t, `var m = document.getElementById("main");
var p2 = document.getElementById("p2");
var ret = m.replaceChild(p2, p2);
console.log(ret === p2, p2.parentNode === m, m.childNodes.length);`)
	if want := "log: true true 3"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	main := find(doc.Body, "main")
	if got := childIDs(main); got != "p#p1,p#p2,p#p3" {
		t.Errorf("main children = %q, want unchanged", got)
	}
}

func TestReplaceChildNotAChildThrows(t *testing.T) {
	_, got := runReplace(t, `var m = document.getElementById("main");
var mv = document.getElementById("mv");
try {
  m.replaceChild(document.createElement("i"), mv);
  console.log("no-throw");
} catch (e) {
  console.log(e.name);
}
try {
  m.replaceChild(document.createElement("i"), document.createElement("p"));
  console.log("no-throw-2");
} catch (e) {
  console.log(e.name);
}`)
	if want := "log: NotFoundError|log: NotFoundError"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestReplaceChildFragment(t *testing.T) {
	doc, got := runReplace(t, `var m = document.getElementById("main");
var f = document.createDocumentFragment();
var a = document.createElement("i"); a.setAttribute("id", "fa");
var b = document.createElement("u"); b.setAttribute("id", "fb");
f.appendChild(a); f.appendChild(b);
var ret = m.replaceChild(f, document.getElementById("p2"));
console.log(ret.id, f.childNodes.length);`)
	if want := "log: p2 0"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	main := find(doc.Body, "main")
	if got := childIDs(main); got != "p#p1,i#fa,u#fb,p#p3" {
		t.Errorf("main children = %q, want the fragment's children in p2's place", got)
	}
}

func TestReplaceChildWithTextNode(t *testing.T) {
	doc, got := runReplace(t, `var m = document.getElementById("main");
var ret = m.replaceChild(document.createTextNode("plain"), document.getElementById("p2"));
console.log(ret.id, m.textContent);`)
	if want := "log: p2 oneplainthree"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
	main := find(doc.Body, "main")
	if got := childIDs(main); got != "p#p1,#text:plain,p#p3" {
		t.Errorf("main children = %q, want the text node in p2's place", got)
	}
}

// An ancestor as the new child must be rejected, not create a cycle:
// insertChild's checkChild walks the parent's ancestors (the same
// guard appendChild and insertBefore rely on).
func TestReplaceChildAncestorThrows(t *testing.T) {
	_, out := runReplace(t, `
		var main = document.getElementById("main");
		var html = document.documentElement;
		var threw = false;
		try { main.replaceChild(html, document.getElementById("p1")); }
		catch (e) { threw = true; }
		console.log("threw=" + threw);
		console.log("main children=" + main.children.length);
		console.log("docElem intact=" + (document.documentElement === html));
		console.log("main parent is body=" + (main.parentNode === document.body));
	`)
	if !strings.Contains(out, "threw=true") {
		t.Fatalf("ancestor replaceChild did not throw: %s", out)
	}
	if !strings.Contains(out, "main children=3") {
		t.Fatalf("tree changed after rejected replaceChild: %s", out)
	}
	if !strings.Contains(out, "docElem intact=true") || !strings.Contains(out, "main parent is body=true") {
		t.Fatalf("tree damaged by rejected replaceChild: %s", out)
	}
}
