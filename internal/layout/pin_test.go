package layout

import (
	"math"
	"testing"
)

func nearPt(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1.0 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

// A fixed element's items carry a PinFixed whose offset keeps the
// box at its viewport position at any scroll offset.
func TestPinFixedMetadata(t *testing.T) {
	pages := runContinuous(t, `<div style="position:fixed;left:0;top:0;width:40px;height:40px;background:#ff0000"></div><p>body text</p>`)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	pg := pages[0]
	if len(pg.Pins) != 1 {
		t.Fatalf("Pins = %d, want 1", len(pg.Pins))
	}
	pin := pg.Pins[0]
	if pin.Kind != PinFixed {
		t.Fatalf("Kind = %v, want PinFixed", pin.Kind)
	}
	nearPt(t, "pin VY", pin.VY, 0)
	// The background rect of the fixed box carries the pin; the
	// in-flow paragraph text does not.
	var sawPinned, sawPlain bool
	for _, it := range pg.Items {
		switch it := it.(type) {
		case RectItem:
			if it.Pin == pin {
				sawPinned = true
			}
		case TextItem:
			if it.Pin != nil {
				t.Errorf("in-flow text unexpectedly pinned")
			}
			sawPlain = true
		}
	}
	if !sawPinned || !sawPlain {
		t.Errorf("sawPinned=%v sawPlain=%v", sawPinned, sawPlain)
	}
	// At scrollY=500 the fixed box moves 500pt down in page
	// coordinates, i.e. it stays at the viewport top.
	_, dy := pin.Offset(500, 800)
	nearPt(t, "fixed dy at scroll 500", dy, 500)
	_, dy = pin.Offset(0, 800)
	nearPt(t, "fixed dy at scroll 0", dy, 0)
}

// A sticky element's pin records its inset and containing block,
// and Offset sticks, then clamps at the containing block's end.
func TestPinStickyMetadataAndOffset(t *testing.T) {
	pages := runContinuous(t, `<div style="height:300px"><div style="position:sticky;top:0;height:50px;background:#00ff00">S</div></div><p>after</p>`)
	pg := pages[0]
	if len(pg.Pins) != 1 {
		t.Fatalf("Pins = %d, want 1", len(pg.Pins))
	}
	pin := pg.Pins[0]
	if pin.Kind != PinSticky {
		t.Fatalf("Kind = %v, want PinSticky", pin.Kind)
	}
	nearPt(t, "sticky Top", pin.Top, 0)
	nearPt(t, "sticky CB height", pin.CBH, 225) // 300px
	nearPt(t, "sticky height", pin.H, 37.5)     // 50px
	// Not yet stuck.
	_, dy := pin.Offset(0, 800)
	nearPt(t, "dy at scroll 0", dy, 0)
	// Stuck to the viewport top: the box's page position becomes
	// scrollY + Top, so dy = scrollY - Y.
	_, dy = pin.Offset(100, 800)
	nearPt(t, "dy at scroll 100", dy, 100-pin.Y)
	// Clamped so the box bottom stays inside the containing block:
	// max dy = CBH - H (the box starts at the CB top here).
	_, dy = pin.Offset(10000, 800)
	nearPt(t, "dy clamped", dy, 225-37.5)
}

// Links and controls inside a fixed subtree carry the pin, so the
// viewer can move their hit areas with the drawing.
func TestPinLinkAndControl(t *testing.T) {
	pages := runContinuous(t, `<div style="position:fixed;top:0;left:0"><a href="https://example.com/">L</a><input type="text"></div>`)
	pg := pages[0]
	if len(pg.Pins) != 1 {
		t.Fatalf("Pins = %d, want 1", len(pg.Pins))
	}
	var linkOK, ctrlOK bool
	for _, l := range pg.Links {
		if l.Pin == pg.Pins[0] {
			linkOK = true
		}
	}
	for _, c := range pg.Controls {
		if c.Pin == pg.Pins[0] {
			ctrlOK = true
		}
	}
	if !linkOK {
		t.Errorf("no link carries the pin: %+v", pg.Links)
	}
	if !ctrlOK {
		t.Errorf("no control carries the pin: %+v", pg.Controls)
	}
}

// A pinned element inside another pinned subtree does not pin
// independently: its items carry the OUTERMOST pin, so the subtree
// moves rigidly with it (and an inner z-index cannot escape an
// outer stacking layer).
func TestPinNestedOutermostGoverns(t *testing.T) {
	pages := runContinuous(t, `<div style="position:fixed;top:0;left:0;width:200px;height:40px;background:#ff0000"><div style="position:sticky;top:0;background:#00ff00">INNER</div></div>`)
	pg := pages[0]
	if len(pg.Pins) != 2 {
		t.Fatalf("Pins = %d, want 2 (both elements are listed)", len(pg.Pins))
	}
	for _, it := range pg.Items {
		var pin *Pin
		switch it := it.(type) {
		case RectItem:
			pin = it.Pin
		case TextItem:
			pin = it.Pin
		default:
			continue
		}
		if pin == nil {
			t.Fatalf("item %T of the fixed subtree has no pin", it)
		}
		if pin.Kind != PinFixed {
			t.Errorf("item %T governed by kind %v, want PinFixed (outermost)", it, pin.Kind)
		}
	}
}

// Paginated output carries no pins: fixed content already repeats
// per page there.
func TestPinAbsentInPagedOutput(t *testing.T) {
	pages := run(t, `<div style="position:fixed;left:0;top:0;width:40px;height:40px;background:#ff0000"></div><p>x</p>`)
	for i, pg := range pages {
		if len(pg.Pins) != 0 {
			t.Errorf("page %d: Pins = %d, want 0", i, len(pg.Pins))
		}
		for _, it := range pg.Items {
			if ri, ok := it.(RectItem); ok && ri.Pin != nil {
				t.Errorf("page %d: rect item pinned in paged output", i)
			}
		}
	}
}
