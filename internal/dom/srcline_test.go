package dom

import (
	"strings"
	"testing"
)

// find returns the first element with the given tag in document order.
func find(n *Node, tag string) *Node {
	if n.Tag == tag {
		return n
	}
	for _, c := range n.Children {
		if r := find(c, tag); r != nil {
			return r
		}
	}
	return nil
}

func byID(n *Node, id string) *Node {
	if n.Attr["id"] == id && id != "" {
		return n
	}
	for _, c := range n.Children {
		if r := byID(c, id); r != nil {
			return r
		}
	}
	return nil
}

const srcFixture = `<!DOCTYPE html>
<html>
<head>
<style>
p { color: red; }
</style>
<script>
var a = "<p id='fake'>";
</script>
</head>
<body>
<div id="d1">
<p id="p1">one</p>
<p id="p2">two
two</p>
</div>
<script>
var b = 1;
</script>
<style>
div { margin: 0 }
</style>
<p id="p3">three</p>
<table>
<tr id="r1"><td id="c1">x</td></tr>
<tr id="r2"><td id="c2">y</td></tr>
</table>
<p id="p4">four</p>
</body>
</html>
`

func TestElementLines(t *testing.T) {
	doc, err := Parse(strings.NewReader(srcFixture))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		"d1": 12, "p1": 13, "p2": 14, "p3": 23,
		"r1": 25, "c1": 25, "r2": 26, "c2": 26, "p4": 28,
	}
	for id, line := range want {
		n := byID(doc.Body, id)
		if n == nil {
			t.Fatalf("no element %q", id)
		}
		if n.Line != line {
			t.Errorf("#%s Line = %d, want %d", id, n.Line, line)
		}
	}
	if doc.Body.Line != 11 {
		t.Errorf("body Line = %d, want 11", doc.Body.Line)
	}
}

func TestTextLineInheritsParent(t *testing.T) {
	doc, _ := Parse(strings.NewReader(srcFixture))
	p := byID(doc.Body, "p2")
	if len(p.Children) != 1 || !p.Children[0].IsText() {
		t.Fatalf("p2 children = %+v", p.Children)
	}
	if got := p.Children[0].Line; got != p.Line || got != 14 {
		t.Errorf("text Line = %d, want 14", got)
	}
}

func TestLinesInsertedTbody(t *testing.T) {
	// The parser adds tbody; the rows must still get their own lines.
	doc, _ := Parse(strings.NewReader("<table>\n<tr id=a><td>1</td></tr>\n<tr id=b><td>2</td></tr>\n</table>\n<p id=z>after</p>"))
	for id, line := range map[string]int{"a": 2, "b": 3, "z": 5} {
		if n := byID(doc.Body, id); n == nil || n.Line != line {
			t.Errorf("#%s = %+v, want line %d", id, n, line)
		}
	}
	if tb := find(doc.Body, "tbody"); tb == nil || tb.Line != 0 {
		t.Errorf("implied tbody = %+v, want Line 0", tb)
	}
}

func TestLinesNeverPanicOnMismatch(t *testing.T) {
	for _, src := range []string{
		"", "<", "<p", "<tr><td>x", "</p></p><b><p>x</b>y</p>",
		"<noscript><p id=n>x</p></noscript><p id=m>y</p>",
		"<body><body><html><p>x",
	} {
		if _, err := Parse(strings.NewReader(src)); err != nil {
			t.Errorf("Parse(%q): %v", src, err)
		}
	}
	doc, _ := Parse(strings.NewReader("<noscript>\n<p id=n>x</p></noscript>\n<p id=m>y</p>"))
	if n := byID(doc.Body, "n"); n == nil || n.Line != 2 {
		t.Errorf("element in noscript = %+v, want line 2", n)
	}
	if m := byID(doc.Body, "m"); m == nil || m.Line != 3 {
		t.Errorf("element after noscript = %+v, want line 3", m)
	}
}

func TestNodePath(t *testing.T) {
	doc, _ := Parse(strings.NewReader(`<div id=a><p>1</p></div><div id=b><span>x</span><p>2</p><p id=t>3</p></div>`))
	cases := map[string]string{
		"a": "/html/body/div[1]",
		"b": "/html/body/div[2]",
		"t": "/html/body/div[2]/p[2]",
	}
	for id, want := range cases {
		if got := NodePath(byID(doc.Body, id)); got != want {
			t.Errorf("NodePath(#%s) = %q, want %q", id, got, want)
		}
	}
	tn := byID(doc.Body, "t").Children[0]
	if got := NodePath(tn); got != "/html/body/div[2]/p[2]" {
		t.Errorf("NodePath(text) = %q", got)
	}
	if got := NodePath(&Node{Tag: "em"}); got != "/em[1]" {
		t.Errorf("NodePath(orphan) = %q, want /em[1]", got)
	}
	if got := NodePath(nil); got != "" {
		t.Errorf("NodePath(nil) = %q", got)
	}
}
