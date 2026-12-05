package giobackend

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// The native editor covers the editable element's content box: its origin
// skips both the border and the padding of the border box layout recorded.
func TestPlaintextEditorControlSkipsBorderAndPadding(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(
		`<html><body style="margin:0"><div id="note" contenteditable="plaintext-only" style="width:200px; height:40px; padding:8px; border:4px solid #000">memo</div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewRenderer()
	d, err := r.LayoutRecordingBoxes(&Parsed{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	var ctrlX, ctrlY, ctrlW, ctrlH float64
	found := false
	for _, p := range d.Pages {
		for _, c := range p.Controls {
			if c.Kind == "contenteditable" {
				ctrlX, ctrlY, ctrlW, ctrlH, found = c.X, c.Y, c.W, c.H, true
			}
		}
	}
	if !found {
		t.Fatal("no contenteditable control")
	}
	var boxX, boxY float64
	for _, b := range d.ElementBoxes() {
		if b.Node.Attr["id"] == "note" {
			boxX, boxY = b.X, b.Y
		}
	}
	// (4px border + 8px padding) * 0.75 = 9pt inset from the border box.
	if math.Abs(ctrlX-boxX-9) > 0.6 || math.Abs(ctrlY-boxY-9) > 0.6 {
		t.Errorf("control origin = (%v, %v), border box = (%v, %v); want a 9pt inset", ctrlX, ctrlY, boxX, boxY)
	}
	// Content box: 200x40px * 0.75.
	if math.Abs(ctrlW-150) > 0.6 || math.Abs(ctrlH-30) > 0.6 {
		t.Errorf("control size = %vx%v, want about 150x30", ctrlW, ctrlH)
	}
}

// An editable host with no explicit height grows with the literal line
// breaks in its text, so the editor (and its caret) can show every line.
func TestPlaintextEditorControlHeightCountsLineBreaks(t *testing.T) {
	height := func(text string) float64 {
		doc, err := dom.Parse(strings.NewReader(
			`<html><body style="margin:0"><div contenteditable="plaintext-only" style="font-size:16px">` + text + `</div></body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		d, err := NewRenderer().LayoutRecordingBoxes(&Parsed{Doc: doc})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range d.Pages {
			for _, c := range p.Controls {
				if c.Kind == "contenteditable" {
					return c.H
				}
			}
		}
		t.Fatal("no contenteditable control")
		return 0
	}
	one, three := height("a"), height("a\nb\nc")
	if three < one*2.5 {
		t.Errorf("control heights: one line = %v, three lines = %v; want the three-line host about three times as tall", one, three)
	}
}
