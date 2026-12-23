// Issue #896: the transition and animation lists kept on Style and the
// @keyframes names kept on Computed, used by scripting to fire the
// transition and animation events.

package css

import (
	"math"
	"slices"
	"testing"
)

func TestTransitionShorthand(t *testing.T) {
	doc, c := cqCompute(t, `<div style="transition: color 30ms"></div>`)
	st := c.Style(find(doc.Body, "div"))
	if !slices.Equal(st.TransitionProps, []string{"color"}) {
		t.Errorf("TransitionProps = %q, want [color]", st.TransitionProps)
	}
	if !slices.Equal(st.TransitionDurations, []float64{0.03}) {
		t.Errorf("TransitionDurations = %v, want [0.03]", st.TransitionDurations)
	}
	if !slices.Equal(st.TransitionDelays, []float64{0}) {
		t.Errorf("TransitionDelays = %v, want [0]", st.TransitionDelays)
	}
}

func TestTransitionShorthandList(t *testing.T) {
	doc, c := cqCompute(t, `<div style="transition: opacity 1s ease-in -0.5s, cubic-bezier(0, 0, 1, 1) .1s"></div>`)
	st := c.Style(find(doc.Body, "div"))
	if !slices.Equal(st.TransitionProps, []string{"opacity", "all"}) {
		t.Errorf("TransitionProps = %q, want [opacity all]", st.TransitionProps)
	}
	if !slices.Equal(st.TransitionDurations, []float64{1, 0.1}) {
		t.Errorf("TransitionDurations = %v, want [1 0.1]", st.TransitionDurations)
	}
	if !slices.Equal(st.TransitionDelays, []float64{-0.5, 0}) {
		t.Errorf("TransitionDelays = %v, want [-0.5 0]", st.TransitionDelays)
	}
}

func TestTransitionLonghands(t *testing.T) {
	doc, c := cqCompute(t, `<style>div { transition-property: Color, width; transition-duration: 30ms, -2s; transition-delay: 1s }</style><div></div>`)
	st := c.Style(find(doc.Body, "div"))
	if !slices.Equal(st.TransitionProps, []string{"color", "width"}) {
		t.Errorf("TransitionProps = %q, want [color width]", st.TransitionProps)
	}
	if !slices.Equal(st.TransitionDurations, []float64{0.03, 0}) {
		t.Errorf("TransitionDurations = %v, want [0.03 0]", st.TransitionDurations)
	}
	if !slices.Equal(st.TransitionDelays, []float64{1}) {
		t.Errorf("TransitionDelays = %v, want [1]", st.TransitionDelays)
	}
}

func TestAnimationShorthand(t *testing.T) {
	doc, c := cqCompute(t, `<div style="animation: test 30ms"></div>`)
	st := c.Style(find(doc.Body, "div"))
	if !st.Animated {
		t.Error("Animated = false, want true")
	}
	if !slices.Equal(st.AnimationNames, []string{"test"}) {
		t.Errorf("AnimationNames = %q, want [test]", st.AnimationNames)
	}
	if !slices.Equal(st.AnimationDurations, []float64{0.03}) {
		t.Errorf("AnimationDurations = %v, want [0.03]", st.AnimationDurations)
	}
	if !slices.Equal(st.AnimationIterations, []float64{1}) {
		t.Errorf("AnimationIterations = %v, want [1]", st.AnimationIterations)
	}
}

func TestAnimationShorthandKeywords(t *testing.T) {
	doc, c := cqCompute(t, `<div style="animation: Ease-In infinite alternate Spin 2s 100ms both"></div>`)
	st := c.Style(find(doc.Body, "div"))
	if !slices.Equal(st.AnimationNames, []string{"Spin"}) {
		t.Errorf("AnimationNames = %q, want [Spin]", st.AnimationNames)
	}
	if !slices.Equal(st.AnimationDurations, []float64{2}) {
		t.Errorf("AnimationDurations = %v, want [2]", st.AnimationDurations)
	}
	if !slices.Equal(st.AnimationDelays, []float64{0.1}) {
		t.Errorf("AnimationDelays = %v, want [0.1]", st.AnimationDelays)
	}
	if len(st.AnimationIterations) != 1 || !math.IsInf(st.AnimationIterations[0], 1) {
		t.Errorf("AnimationIterations = %v, want [+Inf]", st.AnimationIterations)
	}
}

func TestAnimationLonghands(t *testing.T) {
	doc, c := cqCompute(t, `<style>div { animation-name: Foo, bar; animation-duration: 30ms; animation-iteration-count: 3, infinite }</style><div></div>`)
	st := c.Style(find(doc.Body, "div"))
	if !st.Animated {
		t.Error("Animated = false, want true")
	}
	if !slices.Equal(st.AnimationNames, []string{"Foo", "bar"}) {
		t.Errorf("AnimationNames = %q, want [Foo bar]", st.AnimationNames)
	}
	if !slices.Equal(st.AnimationDurations, []float64{0.03}) {
		t.Errorf("AnimationDurations = %v, want [0.03]", st.AnimationDurations)
	}
	if len(st.AnimationIterations) != 2 || st.AnimationIterations[0] != 3 || !math.IsInf(st.AnimationIterations[1], 1) {
		t.Errorf("AnimationIterations = %v, want [3 +Inf]", st.AnimationIterations)
	}
}

func TestParseTimeValue(t *testing.T) {
	tests := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"30ms", 0.03, true},
		{"0.1s", 0.1, true},
		{".1s", 0.1, true},
		{"0", 0, true},
		{"-1s", -1, true},
		{"1", 0, false},
		{"s", 0, false},
		{"ease", 0, false},
	}
	for _, tc := range tests {
		got, ok := parseTimeValue(tc.in)
		if ok != tc.ok || (ok && math.Abs(got-tc.want) > 1e-12) {
			t.Errorf("parseTimeValue(%q) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestHasKeyframes(t *testing.T) {
	_, c := cqCompute(t, `<style>@keyframes test { from {} to {} } @-webkit-keyframes Other { from {} }</style><div></div>`)
	if !c.HasKeyframes("test") {
		t.Error(`HasKeyframes("test") = false, want true`)
	}
	if !c.HasKeyframes("Other") {
		t.Error(`HasKeyframes("Other") = false, want true`)
	}
	if c.HasKeyframes("missing") {
		t.Error(`HasKeyframes("missing") = true, want false`)
	}
	var nilC *Computed
	if nilC.HasKeyframes("test") {
		t.Error("nil Computed HasKeyframes = true, want false")
	}
}
