//go:build browser

package viewer

import (
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestToggleDetailsOpenSynthesizedSummary(t *testing.T) {
	details := &dom.Node{Tag: "details"}
	synth := &dom.Node{Tag: "summary", Parent: details} // not in details.Children
	got, open := toggleDetailsOpen(synth)
	if got != details || !open {
		t.Fatalf("first toggle = (%v, %v), want (details, true)", got, open)
	}
	if _, ok := details.Attr["open"]; !ok {
		t.Error("open attribute not set after first toggle")
	}
	got, open = toggleDetailsOpen(synth)
	if got != details || open {
		t.Fatalf("second toggle = (%v, %v), want (details, false)", got, open)
	}
	if _, ok := details.Attr["open"]; ok {
		t.Error("open attribute still set after second toggle")
	}
}

func TestSummaryControlToggles(t *testing.T) {
	details := &dom.Node{Tag: "details"}
	first := &dom.Node{Tag: "summary", Parent: details}
	second := &dom.Node{Tag: "summary", Parent: details}
	details.Children = []*dom.Node{first, second}
	bare := &dom.Node{Tag: "details"}
	synth := &dom.Node{Tag: "summary", Parent: bare} // not in bare.Children
	div := &dom.Node{Tag: "div", Parent: details}
	orphan := &dom.Node{Tag: "summary"}
	for _, tc := range []struct {
		name string
		node *dom.Node
		want bool
	}{
		{"first real summary", first, true},
		{"second real summary", second, false},
		{"synthesized summary", synth, true},
		{"non-summary", div, false},
		{"summary outside details", orphan, false},
		{"nil", nil, false},
	} {
		if got := summaryControlToggles(tc.node); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
