//go:build browser

package viewer

import (
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
)

func TestEditorSample(t *testing.T) {
	cases := map[string]string{
		"":                      "Ag",
		"hello":                 "hello",
		"hello\nworld":          "hello",
		"\nworld":               "Ag",
		strings.Repeat("あ", 20): strings.Repeat("あ", 16),
	}
	for in, want := range cases {
		if got := editorSample(in); got != want {
			t.Errorf("editorSample(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestGioLineMetrics checks that the shaper probe returns a plausible
// first-line baseline and line height that scale with the font size, so
// the offset computed from them can track the control's font size
// (Issue #256).
func TestGioLineMetrics(t *testing.T) {
	sh := text.NewShaper()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	base20, lh20 := gioLineMetrics(sh, gtx, unit.Sp(20), "Ag")
	if base20 < 8 || base20 > 30 {
		t.Errorf("baseline(20sp) = %v, want within (8, 30)", base20)
	}
	if lh20 < base20 || lh20 > 40 {
		t.Errorf("lineHeight(20sp) = %v, want >= baseline and <= 40", lh20)
	}
	base40, _ := gioLineMetrics(sh, gtx, unit.Sp(40), "Ag")
	if d := base40 - 2*base20; d < -2 || d > 2 {
		t.Errorf("baseline(40sp) = %v, want about twice baseline(20sp) = %v", base40, base20)
	}
}
