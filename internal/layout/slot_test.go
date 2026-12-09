package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// attachTestShadow attaches a shadow root holding the body of shadowSrc
// to host, as attachShadow plus innerHTML do in a script.
func attachTestShadow(t *testing.T, host *dom.Node, shadowSrc string) {
	t.Helper()
	sd, err := dom.Parse(strings.NewReader(shadowSrc))
	if err != nil {
		t.Fatal(err)
	}
	root := &dom.Node{Tag: "#document-fragment", Attr: map[string]string{}, ShadowHost: host}
	for _, c := range sd.Body.Children {
		c.Parent = root
		root.Children = append(root.Children, c)
	}
	host.ShadowRoot = root
}

func slotPageText(t *testing.T, light, shadow string) string {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(`<body><div id="h">` + light + `</div></body>`))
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
	attachTestShadow(t, host, shadow)
	pages, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t),
		Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true})
	if err != nil {
		t.Fatal(err)
	}
	return joinedText(pages)
}

func TestSlotProjectionRenderOrder(t *testing.T) {
	got := slotPageText(t,
		`<span slot="t">T</span>D1<i>x</i><em slot="zzz">HIDDEN</em>`,
		`<b>[</b><slot name="t">FT</slot>|<slot>FD</slot>|<slot name="none">FB</slot><b>]</b>`)
	if want := "[T|D1x|FB]"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestShadowRootReplacesLightChildren(t *testing.T) {
	got := slotPageText(t, `<span>LIGHT</span>`, `<p>SHADOW</p>`)
	if got != "SHADOW" {
		t.Errorf("text = %q, want only the shadow content", got)
	}
}
