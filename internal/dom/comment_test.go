package dom

import (
	"strings"
	"testing"
)

func commentTexts(n *Node) []string {
	var out []string
	for _, c := range n.Children {
		if c.IsComment() {
			out = append(out, c.Text)
		}
	}
	return out
}

func TestParseKeepsComments(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<!DOCTYPE html><html><body><div id="r"><!--$--><p>a</p><!--/$--><!--$!--></div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	var r *Node
	for _, c := range doc.Body.Children {
		if c.Attr["id"] == "r" {
			r = c
		}
	}
	if r == nil {
		t.Fatal("div#r not found")
	}
	want := []string{"#comment", "p", "#comment", "#comment"}
	if len(r.Children) != len(want) {
		t.Fatalf("children = %d, want %d", len(r.Children), len(want))
	}
	for i, c := range r.Children {
		if c.Tag != want[i] || c.Parent != r {
			t.Errorf("child %d = %q (parent ok=%v), want %q", i, c.Tag, c.Parent == r, want[i])
		}
	}
	got := commentTexts(r)
	if strings.Join(got, "|") != "$|/$|$!" {
		t.Errorf("comment texts = %v", got)
	}
	if c := r.Children[0]; !c.IsComment() || c.IsText() {
		t.Errorf("comment node classified wrongly: %+v", c)
	}
}

func TestParseFragmentKeepsComments(t *testing.T) {
	nodes, _, err := ParseFragment("div", `<!--$--><span>x</span><!--/$-->`)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 3 || !nodes[0].IsComment() || nodes[0].Text != "$" || nodes[1].Tag != "span" || !nodes[2].IsComment() || nodes[2].Text != "/$" {
		t.Fatalf("nodes = %+v", nodes)
	}
}

func TestCommentSerializeRoundTrip(t *testing.T) {
	nodes, _, err := ParseFragment("div", `<!--$--><b>x</b><!--/$-->`)
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, n := range nodes {
		sb.WriteString(Serialize(n))
	}
	if sb.String() != `<!--$--><b>x</b><!--/$-->` {
		t.Errorf("serialized = %q", sb.String())
	}
}

func TestParseDropsDoctype(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<!DOCTYPE html><html><body>x</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range doc.Body.Children {
		if c.IsComment() {
			t.Errorf("unexpected comment node %q", c.Text)
		}
	}
	if len(doc.Body.Children) != 1 || !doc.Body.Children[0].IsText() {
		t.Errorf("body children = %+v, want one text node", doc.Body.Children)
	}
}
