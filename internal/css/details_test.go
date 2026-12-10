package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestDetailsDisplay(t *testing.T) {
	doc, cs := compute(t, `<body>
		<details id="closed"><summary id="sum">Title <b id="inb">bold</b></summary><div id="body1">hidden</div></details>
		<details id="opened" open><summary>S</summary><div id="body2">shown</div></details>
		<details open><summary>Outer</summary>
			<details id="inner"><summary id="isum">I</summary><div id="body3">nested hidden</div></details>
		</details>
	</body>`)
	byID := map[string]string{}
	for _, tag := range []string{"div", "summary", "b", "details"} {
		for _, n := range findAll(doc.Body, tag) {
			byID[n.Attr["id"]] = cs.Style(n).Display
		}
	}
	want := map[string]string{
		"body1": "none",  // inside a closed details
		"sum":   "block", // the first summary stays visible
		"inb":   "inline",
		"body2": "block", // open details shows its content
		"body3": "none",  // closed details nested in an open one
		"isum":  "block",
		"inner": "block",
	}
	for id, w := range want {
		if got := byID[id]; got != w {
			t.Errorf("#%s display = %q, want %q", id, got, w)
		}
	}
}

// A details without a summary child gets a synthesized default summary
// (first in LayoutChildren, not in the DOM) that carries the label.
func TestDetailsWithoutSummarySynthesizesDefault(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	doc, cs := compute(t, `<body><details id="bare"><div id="barebody">body</div></details>
		<details id="op" open><div id="openbody">body</div></details></body>`)
	if got := findAll(doc.Body, "summary"); len(got) != 0 {
		t.Errorf("synthesized summary appears in the DOM: %d summary nodes", len(got))
	}
	for _, n := range findAll(doc.Body, "div") {
		want := "none"
		if n.Attr["id"] == "openbody" {
			want = "block"
		}
		if got := cs.Style(n).Display; got != want {
			t.Errorf("#%s display = %q, want %q", n.Attr["id"], got, want)
		}
	}
	for _, d := range findAll(doc.Body, "details") {
		kids := cs.LayoutChildren(d)
		if len(kids) == 0 || !cs.IsDefaultSummary(kids[0]) {
			t.Fatalf("#%s: first layout child is not the default summary", d.Attr["id"])
		}
		sum := kids[0]
		if got := cs.Style(sum).Display; got != "block" {
			t.Errorf("#%s default summary display = %q, want block", d.Attr["id"], got)
		}
		if len(sum.Children) != 1 || sum.Children[0].Text != "Details" {
			t.Errorf("#%s default summary label = %+v, want Details", d.Attr["id"], sum.Children)
		}
		if sum.Parent != d {
			t.Errorf("#%s default summary parent is not the details", d.Attr["id"])
		}
	}
}

// The synthesized default summary lives only in LayoutChildren: selectors
// and serialization of the DOM must not see it.
func TestDetailsDefaultSummaryInvisibleToDOM(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	doc, _ := compute(t, `<body><details><div>body</div></details></body>`)
	m, ok := CompileSelector("summary")
	if !ok {
		t.Fatal("CompileSelector(summary) failed")
	}
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if !n.IsText() && m.Matches(n) {
			t.Errorf("summary selector matched a DOM node: <%s>", n.Tag)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	out := dom.Serialize(doc.Body)
	for _, bad := range []string{"<summary", "Details"} {
		if strings.Contains(out, bad) {
			t.Errorf("Serialize output contains %q: %s", bad, out)
		}
	}
}

func TestDetailsDefaultSummaryLabelLocale(t *testing.T) {
	for _, tc := range []struct{ locale, want string }{
		{"ja_JP.UTF-8", "詳細"},
		{"en_US.UTF-8", "Details"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			t.Setenv("LC_ALL", tc.locale)
			doc, cs := compute(t, `<body><details id="d"><p>x</p></details></body>`)
			d := findAll(doc.Body, "details")[0]
			sum := cs.LayoutChildren(d)[0]
			if got := sum.Children[0].Text; got != tc.want {
				t.Errorf("label = %q, want %q", got, tc.want)
			}
		})
	}
}
