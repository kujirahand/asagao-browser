//go:build browser

package viewer

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestScrollAnchorDelta(t *testing.T) {
	a, b, c := &dom.Node{Tag: "div"}, &dom.Node{Tag: "p"}, &dom.Node{Tag: "img"}
	old := []giobackend.ElementBox{
		// Deliberately not sorted by Y.
		{Node: c, Page: 0, Y: 900, H: 100},
		{Node: a, Page: 0, Y: 0, H: 300},
		{Node: b, Page: 0, Y: 400, H: 300},
	}
	at := func(boxes ...giobackend.ElementBox) []giobackend.ElementBox { return boxes }

	tests := []struct {
		name string
		old  []giobackend.ElementBox
		new  []giobackend.ElementBox
		page int
		top  float64
		want float64
	}{
		{"moved down", old, at(giobackend.ElementBox{Node: b, Y: 450, H: 300}), 0, 500, 50},
		{"moved up", old, at(giobackend.ElementBox{Node: b, Y: 370, H: 300}), 0, 500, -30},
		{"unchanged", old, at(giobackend.ElementBox{Node: b, Y: 400, H: 300}), 0, 500, 0},
		{"topmost below the top", old, at(giobackend.ElementBox{Node: c, Y: 910, H: 100}), 0, 750, 10},
		{"no anchor", old, at(giobackend.ElementBox{Node: c, Y: 1000, H: 100}), 0, 5000, 0},
		{"anchor gone after relayout", old, at(giobackend.ElementBox{Node: c, Y: 1000, H: 100}), 0, 500, 0},
		{"other page ignored", old, at(giobackend.ElementBox{Node: b, Y: 450, H: 300}), 1, 500, 0},
		{"no boxes", nil, nil, 0, 0, 0},
	}
	for _, tt := range tests {
		if got := scrollAnchorDelta(tt.old, tt.new, tt.page, tt.top); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
