package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// modalLayout lays out src in continuous mode with the dialog #d marked
// open as a modal dialog when modal is true, and returns the border boxes
// by id and the first page. Two passes, as in buttonLayout: Options.Boxes
// selects the geometry-only path, which returns no pages, so the page
// comes from a second, plain layout of a freshly parsed copy.
func modalLayout(t *testing.T, src string, modal bool) (map[string]BoxGeometry, *Page) {
	t.Helper()
	parse := func() *dom.Document {
		doc, err := dom.Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		var walk func(*dom.Node)
		walk = func(n *dom.Node) {
			if n.Tag == "dialog" {
				n.DialogModal = modal
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(dom.RootOf(doc.Body))
		return doc
	}
	doc := parse()
	boxes := map[*dom.Node]BoxGeometry{}
	opt := Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true, Boxes: boxes}
	if _, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t), opt); err != nil {
		t.Fatal(err)
	}
	out := map[string]BoxGeometry{}
	var collect func(*dom.Node)
	collect = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			if g, ok := boxes[n]; ok {
				out[id] = g
			}
		}
		for _, c := range n.Children {
			collect(c)
		}
	}
	collect(dom.RootOf(doc.Body))
	doc2 := parse()
	pages, err := Layout(doc2, css.ComputeStyles(doc2, doc2.StylesheetText), invoiceFonts(t),
		Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata", Continuous: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("layout returned no pages")
	}
	return out, pages[0]
}

const modalDialogPage = `<body style="margin:0"><p id="a" style="margin:0">before</p>` +
	`<dialog id="d" open style="width:100pt;height:50pt"><span>hi</span></dialog>` +
	`<p id="b" style="margin:0">after</p></body>`

// backdropFill returns the index of the first fill that spans the viewport
// in the page items, or -1.
func backdropFill(p *Page, vp css.Viewport) int {
	for i, it := range p.Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil && near(r.W, vp.W) && near(r.H, vp.H) {
			return i
		}
	}
	return -1
}

func TestModalDialogCenteredWithBackdrop(t *testing.T) {
	vp := css.DefaultViewport()
	boxes, page := modalLayout(t, modalDialogPage, true)
	d, ok := boxes["d"]
	if !ok {
		t.Fatal("no box recorded for the dialog")
	}
	boxNear(t, "dialog x", d.X, (vp.W-d.Width)/2)
	boxNear(t, "dialog y", d.Y, (vp.H-d.Height)/2)

	bi := backdropFill(page, vp)
	if bi < 0 {
		t.Fatalf("no viewport-sized backdrop fill in %v", page.Items)
	}
	r := page.Items[bi].(RectItem)
	boxNear(t, "backdrop x", r.X, 0)
	boxNear(t, "backdrop y", r.Y, 0)
	boxNear(t, "backdrop alpha", r.Fill.Alpha(), 0.1)
	// The dialog's own background paints after (over) the backdrop.
	found := false
	for _, it := range page.Items[bi+1:] {
		if dr, ok := it.(RectItem); ok && dr.Fill != nil && near(dr.W, d.Width) && near(dr.H, d.Height) {
			found = true
		}
	}
	if !found {
		t.Error("dialog background does not paint after the backdrop")
	}
}

// A modal dialog is out of flow: the following sibling sits where it
// would if the dialog were closed.
func TestModalDialogTakesNoFlowSpace(t *testing.T) {
	modal, _ := modalLayout(t, modalDialogPage, true)
	closed, _ := modalLayout(t, strings.Replace(modalDialogPage, " open", "", 1), false)
	boxNear(t, "sibling y", modal["b"].Y, closed["b"].Y)
}

// A modal dialog whose author CSS positions it explicitly keeps the
// fit-content size the UA style gives it: with all four insets set by
// the UA defaults it must not stretch to the viewport.
func TestModalDialogAuthorPositionKeepsFitContent(t *testing.T) {
	vp := css.DefaultViewport()
	src := `<html><head><style>dialog { position: absolute; top: 10pt; left: 20pt; margin: 0 }</style></head>` +
		`<body style="margin:0"><p id="a" style="margin:0">before</p>` +
		`<dialog id="d" open><span>hi</span></dialog>` +
		`<p id="b" style="margin:0">after</p></body></html>`
	boxes, page := modalLayout(t, src, true)
	d, ok := boxes["d"]
	if !ok {
		t.Fatal("no box recorded for the dialog")
	}
	boxNear(t, "dialog x", d.X, 20)
	boxNear(t, "dialog y", d.Y, 10)
	if d.Width > vp.W/2 {
		t.Errorf("dialog width = %v, want fit-content well under the viewport width %v", d.Width, vp.W)
	}
	if d.Height > 200 {
		t.Errorf("dialog height = %v, want the content height, not a stretch to the viewport", d.Height)
	}
	if backdropFill(page, vp) < 0 {
		t.Error("author-positioned modal dialog drew no backdrop")
	}
}

// In paged output a modal dialog behaves like the engine's other fixed
// elements: the backdrop is emitted once, on the page the dialog lands
// on, with the dialog itself.
func TestModalDialogPaged(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0">`)
	for i := 0; i < 200; i++ {
		sb.WriteString(`<p style="margin:0">line</p>`)
	}
	sb.WriteString(`<dialog id="d" open style="width:100pt;height:50pt"><span>hi</span></dialog></body>`)
	doc, err := dom.Parse(strings.NewReader(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "dialog" {
			n.DialogModal = true
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(dom.RootOf(doc.Body))
	pages, err := Layout(doc, css.ComputeStyles(doc, doc.StylesheetText), invoiceFonts(t),
		Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 2 {
		t.Fatalf("pages = %d, want several", len(pages))
	}
	vp := css.DefaultViewport()
	backdropPages := 0
	for i, p := range pages {
		if backdropFill(p, vp) >= 0 {
			backdropPages++
			if i != len(pages)-1 {
				t.Errorf("backdrop is on page %d, want the last page (%d), where deferred fixed content lands", i, len(pages)-1)
			}
		}
	}
	if backdropPages != 1 {
		t.Errorf("pages with a backdrop = %d, want 1", backdropPages)
	}
}

// An open dialog that is not modal stays in flow with no backdrop.
func TestNonModalDialogInFlow(t *testing.T) {
	vp := css.DefaultViewport()
	boxes, page := modalLayout(t, modalDialogPage, false)
	if backdropFill(page, vp) >= 0 {
		t.Error("non-modal dialog drew a backdrop")
	}
	d, a := boxes["d"], boxes["a"]
	boxNear(t, "dialog x", d.X, 0)
	if d.Y < a.Y+a.Height-0.01 {
		t.Errorf("dialog y = %v, want it below the paragraph (%v)", d.Y, a.Y+a.Height)
	}
	if boxes["b"].Y < d.Y+d.Height-0.01 {
		t.Errorf("sibling y = %v, want it below the dialog (%v)", boxes["b"].Y, d.Y+d.Height)
	}
}
