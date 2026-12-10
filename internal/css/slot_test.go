package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// slotDoc parses src and attaches a shadow root holding the body of
// shadowSrc to the element with id "h".
func slotDoc(t *testing.T, src, shadowSrc string) (*dom.Document, *dom.Node) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := dom.Parse(strings.NewReader(shadowSrc))
	if err != nil {
		t.Fatal(err)
	}
	var host *dom.Node
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Attr["id"] == "h" {
			host = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(dom.RootOf(doc.Body))
	root := &dom.Node{Tag: "#document-fragment", Attr: map[string]string{}, ShadowHost: host}
	for _, c := range sd.Body.Children {
		c.Parent = root
		root.Children = append(root.Children, c)
	}
	host.ShadowRoot = root
	return doc, host
}

func TestSlotNamedDefaultAndFallback(t *testing.T) {
	doc, host := slotDoc(t,
		`<div id="h"><span slot="title">T</span>text<b>B</b><i slot="other">O</i></div>`,
		`<slot name="title">ft</slot><slot>fd</slot><slot name="none">fb</slot>`)
	cs := ComputeStyles(doc, doc.StylesheetText)
	kids := cs.LayoutChildren(host)
	if len(kids) != 3 {
		t.Fatalf("host layout children = %d, want the 3 shadow slots", len(kids))
	}
	title := cs.LayoutChildren(kids[0])
	if len(title) != 1 || title[0].Tag != "span" {
		t.Errorf("named slot children = %+v, want the span", title)
	}
	def := cs.LayoutChildren(kids[1])
	if len(def) != 2 || !def[0].IsText() || def[1].Tag != "b" {
		t.Errorf("default slot children = %+v, want text and b", def)
	}
	fb := cs.LayoutChildren(kids[2])
	if len(fb) != 1 || fb[0].Text != "fb" {
		t.Errorf("unassigned slot children = %+v, want fallback text", fb)
	}
}

func TestSlotDuplicateNamesFirstWins(t *testing.T) {
	doc, host := slotDoc(t,
		`<div id="h"><span slot="t">T</span>D</div>`,
		`<slot name="t">f1</slot><slot name="t">f2</slot><slot>d1</slot><slot>d2</slot>`)
	cs := ComputeStyles(doc, doc.StylesheetText)
	kids := cs.LayoutChildren(host)
	if len(kids) != 4 {
		t.Fatalf("host layout children = %d, want 4 slots", len(kids))
	}
	if got := cs.LayoutChildren(kids[0]); len(got) != 1 || got[0].Tag != "span" {
		t.Errorf("first named slot = %+v, want the span", got)
	}
	if got := cs.LayoutChildren(kids[1]); len(got) != 1 || got[0].Text != "f2" {
		t.Errorf("second named slot = %+v, want its fallback", got)
	}
	if got := cs.LayoutChildren(kids[2]); len(got) != 1 || !got[0].IsText() || got[0].Text != "D" {
		t.Errorf("first default slot = %+v, want the text D", got)
	}
	if got := cs.LayoutChildren(kids[3]); len(got) != 1 || got[0].Text != "d2" {
		t.Errorf("second default slot = %+v, want its fallback", got)
	}
}

func TestLayoutChildrenWithoutShadowUnchanged(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div id="h"><span>a</span></div>`))
	if err != nil {
		t.Fatal(err)
	}
	cs := ComputeStyles(doc, doc.StylesheetText)
	h := find(doc.Body, "div")
	if got := cs.LayoutChildren(h); len(got) != 1 || got[0] != h.Children[0] {
		t.Errorf("layout children = %+v", got)
	}
}

func TestSlotStyles(t *testing.T) {
	doc, host := slotDoc(t,
		`<style>span { color: rgb(255, 0, 0) } #h { color: rgb(0, 0, 255) }</style><div id="h"><span slot="s">x</span></div>`,
		`<p>inherit</p><slot name="s"></slot>`)
	cs := ComputeStyles(doc, doc.StylesheetText)
	kids := cs.LayoutChildren(host)
	if len(kids) != 2 {
		t.Fatalf("host layout children = %d, want 2", len(kids))
	}
	if c := cs.Style(kids[0]).Color; c.R != 0 || c.B != 1 {
		t.Errorf("shadow p color = %+v, want inherited blue", c)
	}
	span := cs.LayoutChildren(kids[1])[0]
	if c := cs.Style(span).Color; c.R != 1 || c.B != 0 {
		t.Errorf("slotted span color = %+v, want red from the document rule", c)
	}
}
