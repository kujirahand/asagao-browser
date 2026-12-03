package layout

import (
	"math"
	"strings"
	"testing"
)

// topBorderSegs returns the horizontal line items at the smallest y
// (the top border), sorted by x.
func topBorderSegs(pages []*Page) []LineItem {
	var segs []LineItem
	var topY float64
	for _, l := range allLines(pages) {
		if l.Y1 != l.Y2 {
			continue // vertical
		}
		if segs == nil || l.Y1 < topY {
			topY, segs = l.Y1, []LineItem{l}
		} else if math.Abs(l.Y1-topY) < 0.01 {
			segs = append(segs, l)
		}
	}
	for i := 0; i < len(segs); i++ {
		for j := i + 1; j < len(segs); j++ {
			if segs[j].X1 < segs[i].X1 {
				segs[i], segs[j] = segs[j], segs[i]
			}
		}
	}
	return segs
}

// A fieldset's legend straddles the top border: the legend text sits
// above the fieldset's body, the top border is split into two segments
// leaving a gap behind the legend text, and the border line passes
// through the legend's vertical span.
func TestFieldsetLegendOnBorder(t *testing.T) {
	pages := run(t, `<fieldset><legend>Title</legend><p>Body</p></fieldset>`)
	pg := pages[0]
	var legendY, bodyY float64
	var legendFound, bodyFound bool
	for _, it := range pg.Items {
		ti, ok := it.(TextItem)
		if !ok {
			continue
		}
		switch {
		case strings.Contains(ti.Text, "Title"):
			legendY, legendFound = ti.Y, true
		case strings.Contains(ti.Text, "Body"):
			bodyY, bodyFound = ti.Y, true
		}
	}
	if !legendFound || !bodyFound {
		t.Fatalf("texts = %q", pageTexts(pg))
	}
	if !(legendY < bodyY) {
		t.Fatalf("legend y=%g body y=%g: legend must be above the body", legendY, bodyY)
	}
	segs := topBorderSegs(pages)
	if len(segs) != 2 {
		t.Fatalf("top border segments = %d (%v), want 2", len(segs), allLines(pages))
	}
	if !(segs[0].X2 <= segs[1].X1) {
		t.Errorf("top segments overlap or are unsorted: %+v %+v", segs[0], segs[1])
	}
	if gap := segs[1].X1 - segs[0].X2; gap < 10 {
		t.Errorf("legend gap = %g, want room for the legend text", gap)
	}
	// The border line passes through the legend text's span (the text
	// item's y is its baseline; the border crosses between the ascent
	// top and the baseline).
	if d := legendY - segs[0].Y1; d < 0 || d > 15 {
		t.Errorf("border y=%g, legend baseline y=%g: border must cross the legend span", segs[0].Y1, legendY)
	}
}

// Without a legend a fieldset is an ordinary bordered block: one
// full-width top border segment.
func TestFieldsetWithoutLegend(t *testing.T) {
	pages := run(t, `<fieldset><p>Body</p></fieldset>`)
	if segs := topBorderSegs(pages); len(segs) != 1 {
		t.Errorf("top border segments without legend = %d, want 1", len(segs))
	}
}

// A second legend does not take the border slot; both legends and the
// body still render.
func TestFieldsetSecondLegendInFlow(t *testing.T) {
	pages := run(t, `<fieldset><legend>One</legend><legend>Two</legend><p>Body</p></fieldset>`)
	got := pageTexts(pages[0])
	if !strings.Contains(got, "One") || !strings.Contains(got, "Two") || !strings.Contains(got, "Body") {
		t.Errorf("texts = %q", got)
	}
	if segs := topBorderSegs(pages); len(segs) != 2 {
		t.Errorf("top border segments = %d, want 2 (one legend on the border)", len(segs))
	}
}
