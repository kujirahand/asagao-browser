package dom

import (
	"strings"
	"testing"
)

func TestParseFragmentBasic(t *testing.T) {
	nodes, sheets, err := ParseFragment("div", `<p id="a">one</p>text<b>bold</b>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 3 {
		t.Fatalf("got %d nodes, want 3", len(nodes))
	}
	if nodes[0].Tag != "p" || nodes[0].Attr["id"] != "a" || !nodes[1].IsText() || nodes[2].Tag != "b" {
		t.Errorf("nodes = %+v", nodes)
	}
	if len(sheets) != 0 {
		t.Errorf("sheets = %v, want none", sheets)
	}
}

// The fragment algorithm wraps table rows in a tbody when the
// context is a table.
func TestParseFragmentTableContext(t *testing.T) {
	nodes, _, err := ParseFragment("table", `<tr><td>cell</td></tr>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Tag != "tbody" {
		t.Fatalf("nodes = %+v, want a single tbody", nodes)
	}
	tr := nodes[0].Children[0]
	if tr.Tag != "tr" || tr.Children[0].Tag != "td" || tr.Children[0].Children[0].Text != "cell" {
		t.Errorf("table structure = %+v", tr)
	}
}

// Script and style stay in the tree; the style text is also
// returned as a sheet.
func TestParseFragmentScriptAndStyle(t *testing.T) {
	nodes, sheets, err := ParseFragment("div",
		`<script>var x = 1 < 2;</script><style>.a { color: red; }</style>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 || nodes[0].Tag != "script" || nodes[1].Tag != "style" {
		t.Fatalf("nodes = %+v", nodes)
	}
	if got := nodes[0].Children[0].Text; !strings.Contains(got, "1 < 2") {
		t.Errorf("script text = %q", got)
	}
	if len(sheets) != 1 || !strings.Contains(sheets[0], ".a") {
		t.Errorf("sheets = %v", sheets)
	}
}

// A script context parses as raw text.
func TestParseFragmentScriptContext(t *testing.T) {
	nodes, _, err := ParseFragment("script", `a <b> c`)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || !nodes[0].IsText() || nodes[0].Text != "a <b> c" {
		t.Errorf("nodes = %+v", nodes)
	}
}
