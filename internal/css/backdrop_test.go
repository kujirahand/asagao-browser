package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// computeModal parses src, marks the dialogs whose id is in modal as open
// modal dialogs (what showModal() does) and computes the styles.
func computeModal(t *testing.T, src string, modal ...string) (*dom.Document, *Computed) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range findAll(doc.Body, "dialog") {
		for _, id := range modal {
			if d.Attr["id"] == id {
				d.DialogModal = true
			}
		}
	}
	return doc, ComputeStyles(doc, doc.StylesheetText)
}

func dialogByID(t *testing.T, doc *dom.Document, id string) *dom.Node {
	t.Helper()
	for _, d := range findAll(doc.Body, "dialog") {
		if d.Attr["id"] == id {
			return d
		}
	}
	t.Fatalf("no dialog %q", id)
	return nil
}

func TestModalDialogStyle(t *testing.T) {
	doc, cs := computeModal(t, `<body>
		<dialog id="m" open><p>modal</p></dialog>
		<dialog id="n" open><p>plain</p></dialog>
	</body>`, "m")
	m := cs.Style(dialogByID(t, doc, "m"))
	if m.Position != "fixed" {
		t.Errorf("modal position = %q, want fixed", m.Position)
	}
	for i := 0; i < 4; i++ {
		if m.Inset[i] == nil || m.Inset[i].Value != 0 {
			t.Errorf("modal inset[%d] = %v, want 0", i, m.Inset[i])
		}
		if !m.MarginAuto[i] {
			t.Errorf("modal margin[%d] is not auto", i)
		}
	}
	n := cs.Style(dialogByID(t, doc, "n"))
	if n.Position != "static" {
		t.Errorf("non-modal position = %q, want static", n.Position)
	}
	for i := 0; i < 4; i++ {
		if n.Inset[i] != nil || n.MarginAuto[i] {
			t.Errorf("non-modal side %d changed: inset=%v auto=%v", i, n.Inset[i], n.MarginAuto[i])
		}
	}
}

func TestModalDialogAuthorOverrides(t *testing.T) {
	doc, cs := computeModal(t, `<style>dialog { position: absolute; top: 10px; margin: 0 }</style>
		<body><dialog id="m" open>x</dialog></body>`, "m")
	m := cs.Style(dialogByID(t, doc, "m"))
	if m.Position != "absolute" {
		t.Errorf("position = %q, want the author's absolute", m.Position)
	}
	if m.Inset[Top] == nil || m.Inset[Top].Value == 0 {
		t.Errorf("top = %v, want the author's value", m.Inset[Top])
	}
	if m.MarginAuto[Top] {
		t.Error("author margin: 0 did not clear the auto margin")
	}
}

func TestBackdropColor(t *testing.T) {
	doc, cs := computeModal(t, `<body>
		<dialog id="m" open>x</dialog>
		<dialog id="n" open>y</dialog>
		<dialog id="c" >z</dialog>
		<p id="p">text</p>
	</body>`, "m")
	c := cs.BackdropColor(dialogByID(t, doc, "m"))
	if c == nil {
		t.Fatal("modal dialog has no backdrop color")
	}
	if c.R != 0 || c.G != 0 || c.B != 0 || !near(c.Alpha(), 0.1) {
		t.Errorf("default backdrop = %+v, want rgba(0,0,0,0.1)", *c)
	}
	if got := cs.BackdropColor(dialogByID(t, doc, "n")); got != nil {
		t.Errorf("non-modal dialog backdrop = %+v, want nil", *got)
	}
	if got := cs.BackdropColor(dialogByID(t, doc, "c")); got != nil {
		t.Errorf("closed dialog backdrop = %+v, want nil", *got)
	}
	if got := cs.BackdropColor(find(doc.Body, "p")); got != nil {
		t.Errorf("non-dialog backdrop = %+v, want nil", *got)
	}
}

func TestBackdropColorAuthor(t *testing.T) {
	doc, cs := computeModal(t, `<style>
			dialog::backdrop { background-color: rgba(255, 0, 0, 0.5) }
			#b::backdrop { background: rgb(0, 0, 255) }
		</style>
		<body>
			<dialog id="a" open>x</dialog>
			<dialog id="b" open>y</dialog>
		</body>`, "a", "b")
	a := cs.BackdropColor(dialogByID(t, doc, "a"))
	if a == nil || !near(a.R, 1) || a.G != 0 || a.B != 0 || !near(a.Alpha(), 0.5) {
		t.Errorf("author background-color backdrop = %+v", a)
	}
	b := cs.BackdropColor(dialogByID(t, doc, "b"))
	if b == nil || b.R != 0 || b.G != 0 || !near(b.B, 1) || !near(b.Alpha(), 1) {
		t.Errorf("author background shorthand backdrop = %+v", b)
	}
}

func TestBackdropTransparent(t *testing.T) {
	doc, cs := computeModal(t, `<style>dialog::backdrop { background: transparent }</style>
		<body><dialog id="m" open>x</dialog></body>`, "m")
	if got := cs.BackdropColor(dialogByID(t, doc, "m")); got != nil {
		t.Errorf("transparent backdrop = %+v, want nil", *got)
	}
}
