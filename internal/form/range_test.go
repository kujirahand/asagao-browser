package form

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func rangeNode(attrs map[string]string) *dom.Node {
	return &dom.Node{Tag: "input", Attr: attrs}
}

func TestRangeSpecOf(t *testing.T) {
	tests := []struct {
		name  string
		attrs map[string]string
		want  RangeSpec
	}{
		{"defaults", nil, RangeSpec{Min: 0, Max: 100, Step: 1}},
		{"explicit", map[string]string{"min": "-5", "max": "5", "step": "0.5"}, RangeSpec{Min: -5, Max: 5, Step: 0.5}},
		{"max below min", map[string]string{"min": "10", "max": "3"}, RangeSpec{Min: 10, Max: 10, Step: 1}},
		{"default max below min", map[string]string{"min": "200"}, RangeSpec{Min: 200, Max: 200, Step: 1}},
		{"step any", map[string]string{"step": "any"}, RangeSpec{Max: 100, Step: 1, StepAny: true}},
		{"step any mixed case", map[string]string{"step": " Any "}, RangeSpec{Max: 100, Step: 1, StepAny: true}},
		{"step invalid", map[string]string{"step": "abc"}, RangeSpec{Max: 100, Step: 1}},
		{"step zero", map[string]string{"step": "0"}, RangeSpec{Max: 100, Step: 1}},
		{"step negative", map[string]string{"step": "-2"}, RangeSpec{Max: 100, Step: 1}},
		{"invalid min and max", map[string]string{"min": "x", "max": "NaN"}, RangeSpec{Max: 100, Step: 1}},
	}
	for _, tc := range tests {
		if got := RangeSpecOf(rangeNode(tc.attrs)); got != tc.want {
			t.Errorf("%s: RangeSpecOf = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestRangeSanitize(t *testing.T) {
	tests := []struct {
		name string
		spec RangeSpec
		in   float64
		want float64
	}{
		{"below min", RangeSpec{Min: 0, Max: 10, Step: 3}, -4, 0},
		{"at min", RangeSpec{Min: 0, Max: 10, Step: 3}, 0, 0},
		{"snaps down", RangeSpec{Min: 0, Max: 10, Step: 3}, 1.4, 0},
		{"snaps up", RangeSpec{Min: 0, Max: 10, Step: 3}, 1.6, 3},
		{"near max snaps to last step", RangeSpec{Min: 0, Max: 10, Step: 3}, 10, 9},
		{"above max", RangeSpec{Min: 0, Max: 10, Step: 3}, 99, 9},
		{"snap is relative to min", RangeSpec{Min: 1, Max: 10, Step: 2}, 2.2, 3},
		{"snap overshoot is clamped", RangeSpec{Min: 0, Max: 5, Step: 3}, 5, 5},
		{"step any keeps fractions", RangeSpec{Min: 0, Max: 1, Step: 1, StepAny: true}, 0.37, 0.37},
		{"step any clamps", RangeSpec{Min: 0, Max: 1, Step: 1, StepAny: true}, 2, 1},
	}
	for _, tc := range tests {
		if got := tc.spec.Sanitize(tc.in); got != tc.want {
			t.Errorf("%s: Sanitize(%g) = %g, want %g", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestRangeValue(t *testing.T) {
	tests := []struct {
		name  string
		attrs map[string]string
		want  float64
	}{
		{"default midpoint", nil, 50},
		{"midpoint of min and max", map[string]string{"min": "10", "max": "20"}, 15},
		{"midpoint is snapped (2.5 rounds up)", map[string]string{"min": "0", "max": "5"}, 3},
		{"attribute", map[string]string{"value": "30"}, 30},
		{"attribute clamped", map[string]string{"value": "300"}, 100},
		{"attribute snapped", map[string]string{"value": "30.4", "step": "5"}, 30},
		{"invalid falls back to midpoint", map[string]string{"value": "abc", "min": "0", "max": "10"}, 5},
		{"fractional step", map[string]string{"value": "0.26", "max": "1", "step": "0.25"}, 0.25},
	}
	for _, tc := range tests {
		if got := RangeValue(rangeNode(tc.attrs)); got != tc.want {
			t.Errorf("%s: RangeValue = %g, want %g", tc.name, got, tc.want)
		}
	}
}

func TestFormatRangeValue(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{50, "50"},
		{-3, "-3"},
		{0.5, "0.5"},
		{0.1, "0.1"},
		{1e21, "1000000000000000000000"},
	}
	for _, tc := range tests {
		if got := FormatRangeValue(tc.in); got != tc.want {
			t.Errorf("FormatRangeValue(%g) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
