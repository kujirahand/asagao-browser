package layout

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #832 follow-on: on mainichi.jp the .toprelatedservice items are
// <dl style="overflow:hidden"> wrapping a floated 64x64 <dt> that holds
// an absolutely positioned, translate-centred logo <img>. A block with
// overflow other than visible establishes a block formatting context,
// so it must grow to contain the float (CSS 2.2 §10.6.7); otherwise its
// clip cuts the logo even though the <dt> itself is tall enough.

func layoutBoxes832(t *testing.T, src string) map[string]BoxGeometry {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	boxes := map[*dom.Node]BoxGeometry{}
	opt := Options{PageWidth: 595.28, PageHeight: 841.89, Continuous: true, Boxes: boxes}
	if _, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t), opt); err != nil {
		t.Fatal(err)
	}
	byID := map[string]BoxGeometry{}
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			if g, ok := boxes[n]; ok {
				byID[id] = g
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	return byID
}

func bfcHTML832(t *testing.T, itemStyle string) string {
	t.Helper()
	uri := testPNGDataURI(t, 128, 128)
	return fmt.Sprintf(`<!DOCTYPE html><html><head><style>
.item{%s}
.imgbox{float:left;width:64px;height:64px;position:relative;overflow:hidden}
.imgbox img{position:absolute;left:0;top:50%%;transform:translate(0,-50%%);width:100%%}
</style></head><body style="margin:0">
<dl class="item" id="dl"><dt class="imgbox"><img src="%s"></dt><dd>short</dd></dl>
</body></html>`, itemStyle, uri)
}

func TestBFCContainsFloat832(t *testing.T) {
	boxes := layoutBoxes832(t, bfcHTML832(t, "overflow:hidden"))
	dl, ok := boxes["dl"]
	if !ok {
		t.Fatal("no box for dl")
	}
	// 64px = 48pt: the dl must be at least as tall as the floated dt.
	if dl.Height < 47 {
		t.Errorf("BFC dl height = %.2f, want >= ~48 (float contained)", dl.Height)
	}
}

func TestNonBFCDoesNotContainFloat832(t *testing.T) {
	boxes := layoutBoxes832(t, bfcHTML832(t, ""))
	dl, ok := boxes["dl"]
	if !ok {
		t.Fatal("no box for dl")
	}
	// Without a BFC the float adds no height (long-standing behaviour):
	// the dl is only as tall as the one-line dd.
	if dl.Height >= 47 {
		t.Errorf("non-BFC dl height = %.2f, want < 48 (float not contained)", dl.Height)
	}
}
