//go:build wpt

package wpttest

import (
	"reflect"
	"testing"
)

// The range form of a baseline reads back as the lines it was made of
// (Issue #913).
func TestCompactBaselineRoundTrip(t *testing.T) {
	lines := []string{
		"wpt:a-1.html#9 fail", "wpt:a-1.html#10 fail", "wpt:a-1.html#11 fail",
		"wpt:a-1.html#12 timeout", "wpt:a-1.html#14 timeout",
		"wpt:b.html#0 fail", "wpt:c.html#- no-results",
	}
	got := compactBaseline(lines)
	want := []string{
		"wpt:c.html#- no-results", "wpt:a-1.html#9-11 fail",
		"wpt:a-1.html#12 timeout", "wpt:a-1.html#14 timeout", "wpt:b.html#0 fail",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("compactBaseline = %q, want %q", got, want)
	}
	var back []string
	for _, l := range got {
		back = append(back, expandRange(l)...)
	}
	newFails, fixed := compareBaseline(back, lines, nil)
	if len(back) != len(lines) || len(newFails) > 0 || len(fixed) > 0 {
		t.Errorf("expanded = %q, want %q", back, lines)
	}
}
