package form

import (
	"math"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// RangeSpec is the min / max / step of an <input type=range>.
type RangeSpec struct {
	Min, Max, Step float64
	// StepAny is set when step="any": values are not snapped to a step.
	StepAny bool
}

// rangeFloat parses the float attribute name of n.
func rangeFloat(n *dom.Node, name string) (float64, bool) {
	s, ok := n.Attr[name]
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// RangeSpecOf reads the min (default 0), max (default 100, raised to min when
// smaller) and step (default 1; "any" or a positive number) of n.
func RangeSpecOf(n *dom.Node) RangeSpec {
	s := RangeSpec{Min: 0, Max: 100, Step: 1}
	if v, ok := rangeFloat(n, "min"); ok {
		s.Min = v
	}
	if v, ok := rangeFloat(n, "max"); ok {
		s.Max = v
	}
	if s.Max < s.Min {
		s.Max = s.Min
	}
	if st, ok := n.Attr["step"]; ok {
		if strings.EqualFold(strings.TrimSpace(st), "any") {
			s.StepAny = true
		} else if v, ok := rangeFloat(n, "step"); ok && v > 0 {
			s.Step = v
		}
	}
	return s
}

// Sanitize clamps v to [Min, Max] and snaps it to the nearest step from Min
// (unless StepAny), clamping again so the result stays in range.
func (s RangeSpec) Sanitize(v float64) float64 {
	clamp := func(v float64) float64 { return math.Min(s.Max, math.Max(s.Min, v)) }
	v = clamp(v)
	if !s.StepAny && s.Step > 0 {
		v = clamp(s.Min + math.Round((v-s.Min)/s.Step)*s.Step)
	}
	return v
}

// RangeValue is the sanitized value of n: its value attribute, or the
// midpoint of min and max when the attribute is absent or not a number.
func RangeValue(n *dom.Node) float64 {
	s := RangeSpecOf(n)
	v, ok := rangeFloat(n, "value")
	if !ok {
		v = s.Min + (s.Max-s.Min)/2
	}
	return s.Sanitize(v)
}

// FormatRangeValue renders v as the shortest decimal string.
func FormatRangeValue(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
