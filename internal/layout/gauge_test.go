package layout

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
)

// widestFill returns the widest filled RectItem that is not the track frame.
func widestFill(pages []*Page) (RectItem, bool) {
	var best RectItem
	var found bool
	for _, r := range allRects(pages) {
		if r.Fill == nil || *r.Fill == gaugeTrackColor || r.H != 10 {
			continue
		}
		if !found || r.W > best.W {
			best, found = r, true
		}
	}
	return best, found
}

func TestProgressFill(t *testing.T) {
	pages := run(t, `<p><progress value="30" max="100"></progress></p>`)
	fill, ok := widestFill(pages)
	if !ok {
		t.Fatal("no progress fill")
	}
	if want := 118 * 0.3; math.Abs(fill.W-want) > 0.01 {
		t.Errorf("fill width = %g, want %g", fill.W, want)
	}
	if *fill.Fill != progressColor {
		t.Errorf("fill color = %+v", *fill.Fill)
	}
	cs := allControls(pages)
	if len(cs) != 1 || cs[0].Kind != "progress" || cs[0].W != 120 || cs[0].H != 12 {
		t.Errorf("controls = %+v", cs)
	}
}

func TestProgressIndeterminate(t *testing.T) {
	pages := run(t, `<p><progress></progress></p>`)
	fill, ok := widestFill(pages)
	if !ok || fill.W <= 0 {
		t.Fatalf("indeterminate progress has no fill: %+v", fill)
	}
}

func TestMeterLevels(t *testing.T) {
	tests := []struct {
		attrs string
		want  css.Color
		frac  float64
	}{
		{`value="0.5"`, meterColors[0], 0.5},
		{`min="0" max="10" low="3" high="7" optimum="9" value="1"`, meterColors[2], 0.1},
		{`min="0" max="10" low="3" high="7" optimum="9" value="5"`, meterColors[1], 0.5},
		{`min="0" max="10" low="3" high="7" optimum="9" value="8"`, meterColors[0], 0.8},
		{`min="0" max="10" low="3" high="7" optimum="1" value="9"`, meterColors[2], 0.9},
		{`max="10" value="50"`, meterColors[0], 1},
	}
	for _, tc := range tests {
		pages := run(t, `<p><meter `+tc.attrs+`></meter></p>`)
		fill, ok := widestFill(pages)
		if !ok {
			t.Errorf("%s: no fill", tc.attrs)
			continue
		}
		if *fill.Fill != tc.want {
			t.Errorf("%s: fill color = %+v, want %+v", tc.attrs, *fill.Fill, tc.want)
		}
		if want := 118 * tc.frac; math.Abs(fill.W-want) > 0.01 {
			t.Errorf("%s: fill width = %g, want %g", tc.attrs, fill.W, want)
		}
	}
}

func TestDetailsRendering(t *testing.T) {
	closed := run(t, `<details><summary>Heading</summary><p>Body text</p></details>`)
	got := pageTexts(closed[0])
	if !strings.Contains(got, "Heading") || strings.Contains(got, "Body") {
		t.Errorf("closed details text = %q", got)
	}
	open := run(t, `<details open><summary>Heading</summary><p>Body text</p></details>`)
	got = pageTexts(open[0])
	if !strings.Contains(got, "Heading") || !strings.Contains(got, "Body") {
		t.Errorf("open details text = %q", got)
	}
}

func TestSummaryControl(t *testing.T) {
	pages := run(t, `<details><summary>Heading</summary><p>Body</p></details>`)
	var n int
	for _, c := range allControls(pages) {
		if c.Kind == "summary" {
			n++
			if c.W <= 0 || c.H <= 0 || c.Node.Tag != "summary" {
				t.Errorf("summary control = %+v", c)
			}
		}
	}
	if n != 1 {
		t.Errorf("summary controls = %d, want 1", n)
	}
}

func TestSlotFallbackRenders(t *testing.T) {
	pages := run(t, `<p><slot name="x">fallback text</slot></p>`)
	if got := pageTexts(pages[0]); !strings.Contains(got, "fallbacktext") && !strings.Contains(got, "fallback text") {
		t.Errorf("slot text = %q", got)
	}
}
