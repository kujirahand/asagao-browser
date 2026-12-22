package dom

import (
	"strings"
	"testing"
)

func findPIs(roots []*Node) []*Node {
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		if n.Tag == piTagName {
			out = append(out, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

// Character references in "<?...>" bogus comments are comment data,
// not markup: the processing instruction built from one keeps the
// data verbatim (Issue #866). x/net/html's tokenizer expands the
// references; Parse restores the source text.
func TestBogusPIVerbatimData(t *testing.T) {
	doc, err := Parse(strings.NewReader(
		`<!doctype html><body><div><?t a="&#65;"?></div></body>`))
	if err != nil {
		t.Fatal(err)
	}
	pis := findPIs(doc.DocChildren)
	if len(pis) != 1 {
		t.Fatalf("got %d PIs, want 1", len(pis))
	}
	if pis[0].Attr["target"] != "t" || pis[0].Text != `a="&#65;"` {
		t.Errorf("target=%q data=%q, want t / a=\"&#65;\"", pis[0].Attr["target"], pis[0].Text)
	}
}

func TestBogusPIVerbatimFragment(t *testing.T) {
	roots, _, err := ParseFragment("div", `<?t a="&amp;"?>`)
	if err != nil {
		t.Fatal(err)
	}
	pis := findPIs(roots)
	if len(pis) != 1 {
		t.Fatalf("got %d PIs, want 1", len(pis))
	}
	if pis[0].Text != `a="&amp;"` {
		t.Errorf("data=%q, want a=\"&amp;\"", pis[0].Text)
	}
}

// A "<?" inside a script string, an attribute value, or an ordinary
// comment is not a bogus comment: the scan must not pair it, and the
// one real processing instruction is still restored.
func TestBogusPIDecoys(t *testing.T) {
	doc, err := Parse(strings.NewReader(`<!doctype html><body>
<script>var s = "<?decoy &#65;";</script>
<div title="<?decoy &#65;"><!-- <?decoy &#65; --><?t a="&#66;"?></div>
</body>`))
	if err != nil {
		t.Fatal(err)
	}
	pis := findPIs(doc.DocChildren)
	if len(pis) != 1 {
		t.Fatalf("got %d PIs, want 1", len(pis))
	}
	if pis[0].Text != `a="&#66;"` {
		t.Errorf("data=%q, want a=\"&#66;\"", pis[0].Text)
	}
}
