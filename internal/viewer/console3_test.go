//go:build browser

package viewer

import "testing"

func TestWidestMenuWidth(t *testing.T) {
	// The widest label plus padding on both sides wins.
	if got := widestMenuWidth([]int{10, 50, 30}, 5, 40); got != 60 {
		t.Errorf("widestMenuWidth = %d, want 60", got)
	}
	// The floor applies when every label is narrow.
	if got := widestMenuWidth([]int{5, 8}, 5, 40); got != 40 {
		t.Errorf("widestMenuWidth floor = %d, want 40", got)
	}
	// No labels at all still yields the floor.
	if got := widestMenuWidth(nil, 5, 40); got != 40 {
		t.Errorf("widestMenuWidth empty = %d, want 40", got)
	}
}
