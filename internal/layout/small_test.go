package layout

import (
	"math"
	"testing"
)

func TestSmallFontSize(t *testing.T) {
	items := textItems(layoutTable(t, `<p style="font-size: 20pt">Normal<small>Smaller<small>Nested</small></small><small style="font-size: 15pt">Override</small></p>`, Options{}))
	normal := findItemText(t, items, "Normal")
	smaller := findItemText(t, items, "Smaller")
	nested := findItemText(t, items, "Nested")
	override := findItemText(t, items, "Override")
	for _, tc := range []struct {
		name      string
		got, want float64
	}{
		{"normal", normal.Size, 20},
		{"small", smaller.Size, 20 * 0.83},
		{"nested", nested.Size, 20 * 0.83 * 0.83},
		{"author override", override.Size, 15},
	} {
		if math.Abs(tc.got-tc.want) > 0.01 {
			t.Errorf("%s text size = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}
