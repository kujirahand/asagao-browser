package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestNodePathMatchesDOM(t *testing.T) {
	var flat strings.Builder
	for i := 0; i < 50; i++ {
		flat.WriteString("<p>a <b>b</b> c <i>d</i> <b>e</b></p><div></div>")
	}
	docs := map[string]string{
		"deep": `<div><div><section><div><span><em><b>x</b></em></span></section></div></div>`,
		"flat": flat.String(),
		"inline": `<p>Hello <b>world</b>, <i>x</i> <b>y</b> <a href="#">z</a> <b>w</b></p>
			<p>second <span>s</span> <span>t</span></p>`,
		"ids": `<div id="a"><p id="b">x</p><p id="c">y</p></div><div id="d"><p>z</p></div>`,
		"table": `<table><thead><tr><th>h</th><th>h2</th></tr></thead>
			<tbody><tr><td>1</td><td>2</td></tr><tr><td>3</td><td>4</td></tr></tbody></table>
			<table><tr><td>x</td></tr></table>`,
	}
	for name, src := range docs {
		t.Run(name, func(t *testing.T) {
			doc, err := dom.Parse(strings.NewReader(src))
			if err != nil {
				t.Fatal(err)
			}
			root := doc.Body
			for root.Parent != nil {
				root = root.Parent
			}
			l := &layouter{}
			n := 0
			var walk func(el *dom.Node)
			walk = func(el *dom.Node) {
				if el.IsText() {
					return
				}
				n++
				if got, want := l.nodePath(el), dom.NodePath(el); got != want {
					t.Errorf("nodePath(%s line %d) = %q, want %q", el.Tag, el.Line, got, want)
				}
				for _, c := range el.Children {
					walk(c)
				}
			}
			walk(root)
			if n < 3 {
				t.Fatalf("only %d elements visited", n)
			}
		})
	}
}
