package giobackend

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

func writeHTML(t *testing.T, html string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// layoutOrSkip lays p out, skipping the test when no font is available.
func layoutOrSkip(t *testing.T, r *Renderer, p *Parsed) *Document {
	t.Helper()
	doc, err := r.Layout(p)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			t.Skipf("Layout unavailable (fonts?): %v", err)
		}
		t.Fatalf("Layout: %v", err)
	}
	return doc
}

func allText(d *Document) string {
	var sb strings.Builder
	for _, p := range d.Pages {
		sb.WriteString(p.Text)
	}
	return sb.String()
}

func TestRendererReusesFontSet(t *testing.T) {
	p, err := ParseFile(writeHTML(t, `<html><body><p>x</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	layoutOrSkip(t, r, p)
	first := r.fonts
	if first == nil {
		t.Fatal("fonts not built after Layout")
	}
	layoutOrSkip(t, r, p)
	if r.fonts != first {
		t.Error("Renderer rebuilt the font set")
	}
}

func TestLayoutTwiceSameResult(t *testing.T) {
	p, err := ParseFile(writeHTML(t, `<html><body><p>hello</p><input type="checkbox"></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	a := layoutOrSkip(t, r, p)
	b := layoutOrSkip(t, r, p)
	if len(a.Pages) != len(b.Pages) || allText(a) != allText(b) || allText(a) == "" {
		t.Errorf("results differ: %q vs %q", allText(a), allText(b))
	}
	if len(a.Pages[0].Controls) != len(b.Pages[0].Controls) {
		t.Errorf("controls differ")
	}
}

// form.State is keyed by node, so it survives a re-layout of the same Parsed.
func TestFormStateSurvivesRelayout(t *testing.T) {
	p, err := ParseFile(writeHTML(t, `<html><body><form><input type="checkbox" name="a"><input type="checkbox" name="b" checked></form></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d1 := layoutOrSkip(t, r, p)
	st := form.NewState(d1.DOM)
	var boxes []*dom.Node
	for _, c := range d1.Pages[0].Controls {
		if c.Kind == "checkbox" {
			boxes = append(boxes, c.Node)
		}
	}
	if len(boxes) != 2 {
		t.Fatalf("checkboxes = %d, want 2", len(boxes))
	}
	st.Click(boxes[0])
	st.Click(boxes[1])
	before := st.Edits()
	if len(before.Checked) != 2 || !before.Checked[boxes[0]] || before.Checked[boxes[1]] {
		t.Fatalf("edits before = %v", before.Checked)
	}

	d2 := layoutOrSkip(t, r, p)
	if d2.DOM != d1.DOM {
		t.Fatal("re-layout changed the DOM")
	}
	// The re-layout's controls must reference the very nodes the state
	// is keyed by, or the preserved state would bind to nothing.
	c1, c2 := d1.Pages[0].Controls, d2.Pages[0].Controls
	if len(c1) != len(c2) {
		t.Fatalf("controls differ after re-layout: %d vs %d", len(c1), len(c2))
	}
	for i := range c1 {
		if c1[i].Node != c2[i].Node || c1[i].Kind != c2[i].Kind {
			t.Errorf("control %d changed across re-layout", i)
		}
	}
	after := st.Edits()
	if !reflect.DeepEqual(before.Checked, after.Checked) {
		t.Errorf("edits after = %v, want %v", after.Checked, before.Checked)
	}
	if !st.Checked(boxes[0]) || st.Checked(boxes[1]) {
		t.Errorf("checked state changed after re-layout: a=%v b=%v", st.Checked(boxes[0]), st.Checked(boxes[1]))
	}
}
