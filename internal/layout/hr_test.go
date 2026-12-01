package layout

import (
	"math"
	"testing"
)

// A plain <hr> is a block box with a 1px border on every side, so it
// produces four line items: the top and bottom edges are the visible
// horizontal rule, the side edges are 1.5pt tall.
func TestHRDefaultBorder(t *testing.T) {
	pages := run(t, `<hr>`)
	lines := lineItems(pages[0])
	if len(lines) != 4 {
		t.Fatalf("got %d line items, want 4", len(lines))
	}
	horizontal := 0
	for _, l := range lines {
		if math.Abs(l.LineWidth-0.75) > 1e-6 {
			t.Errorf("line width = %v, want 0.75 (1px)", l.LineWidth)
		}
		if l.X1 != l.X2 {
			horizontal++
		}
	}
	if horizontal != 2 {
		t.Errorf("got %d horizontal lines, want 2", horizontal)
	}
}

// Author CSS wins over the UA defaults: with the other sides switched
// off, only the styled top border remains.
func TestHRCSSBorderOverride(t *testing.T) {
	pages := run(t, `<hr style="border: none; border-top: 3px dashed #f00">`)
	lines := lineItems(pages[0])
	if len(lines) != 1 {
		t.Fatalf("got %d line items, want 1", len(lines))
	}
	l := lines[0]
	if math.Abs(l.LineWidth-2.25) > 1e-6 {
		t.Errorf("line width = %v, want 2.25 (3px)", l.LineWidth)
	}
	if l.Style != "dashed" {
		t.Errorf("line style = %q, want dashed", l.Style)
	}
	if l.Color.R != 1 || l.Color.G != 0 || l.Color.B != 0 {
		t.Errorf("line color = %v, want red", l.Color)
	}
}

// The hr box and its margins push the following block down, compared
// to the same blocks without an hr between them. Divs are used because
// they have no margins of their own, so the growth is exactly the hr
// margins (0.5em = 6pt each side) plus its 1.5pt border box.
func TestHRMarginsSeparateFollowingText(t *testing.T) {
	withHR := textItems(run(t, `<div>前</div><hr><div>後</div>`))
	withoutHR := textItems(run(t, `<div>前</div><div>後</div>`))
	if len(withHR) != 2 || len(withoutHR) != 2 {
		t.Fatalf("got %d and %d text items, want 2 and 2", len(withHR), len(withoutHR))
	}
	dWith := withHR[1].Y - withHR[0].Y
	dWithout := withoutHR[1].Y - withoutHR[0].Y
	if growth := dWith - dWithout; growth <= 12 {
		t.Errorf("block gap grows by %vpt with an hr, want more than 12 (6pt margin + 1.5pt box + 6pt margin)", growth)
	}
}
