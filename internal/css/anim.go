package css

import (
	"math"
	"strconv"
	"strings"
)

// Transition and animation values (Issue #896). Only the lists the event
// generator in scripting needs are kept: property / name, duration, delay
// and iteration count. Timing functions and the other animation
// keywords are recognized so they are not mistaken for names, then
// dropped.

// timingKeywords are the <easing-function> keywords.
var timingKeywords = map[string]bool{
	"ease": true, "linear": true, "ease-in": true, "ease-out": true,
	"ease-in-out": true, "step-start": true, "step-end": true,
}

// animationKeywords are the keywords of the animation shorthand that are
// not names: directions, fill modes and play states.
var animationKeywords = map[string]bool{
	"normal": true, "reverse": true, "alternate": true, "alternate-reverse": true,
	"forwards": true, "backwards": true, "both": true,
	"running": true, "paused": true,
}

// isTimingFunction reports whether the lowercase token is an easing
// keyword or function.
func isTimingFunction(tok string) bool {
	return timingKeywords[tok] || strings.HasPrefix(tok, "cubic-bezier(") ||
		strings.HasPrefix(tok, "steps(") || strings.HasPrefix(tok, "linear(")
}

// parseTimeValue parses a <time> ("30ms", "0.1s", ".1s") or a bare "0"
// into seconds.
func parseTimeValue(s string) (float64, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "0" {
		return 0, true
	}
	// Milliseconds are divided rather than multiplied by 0.001 so that
	// "30ms" is exactly the float64 0.03.
	var num string
	var div float64
	switch {
	case strings.HasSuffix(s, "ms"):
		num, div = s[:len(s)-2], 1000
	case strings.HasSuffix(s, "s"):
		num, div = s[:len(s)-1], 1
	default:
		return 0, false
	}
	if num == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v / div, true
}

// parseTimeList parses a comma-separated <time> list. An item that does
// not parse counts as 0; negative values become 0 unless allowNeg (delays
// may be negative, durations may not).
func parseTimeList(v string, allowNeg bool) []float64 {
	var out []float64
	for _, item := range splitTopLevel(v, ',') {
		t, _ := parseTimeValue(item)
		if t < 0 && !allowNeg {
			t = 0
		}
		out = append(out, t)
	}
	return out
}

// parseIterationList parses an animation-iteration-count list. infinite is
// math.Inf(1); an item that does not parse counts as 1 (the initial value).
func parseIterationList(v string) []float64 {
	var out []float64
	for _, item := range splitTopLevel(v, ',') {
		out = append(out, parseIteration(strings.TrimSpace(item)))
	}
	return out
}

func parseIteration(tok string) float64 {
	if tok == "infinite" {
		return math.Inf(1)
	}
	n, err := strconv.ParseFloat(tok, 64)
	if err != nil || n < 0 || math.IsNaN(n) {
		return 1
	}
	return n
}

// parseTransitionProps parses a lowercase transition-property list.
func parseTransitionProps(lv string) []string {
	var out []string
	for _, item := range splitTopLevel(lv, ',') {
		out = append(out, strings.TrimSpace(item))
	}
	return out
}

// parseAnimationNames parses an animation-name list, keeping the case of
// the names.
func parseAnimationNames(val string) []string {
	var out []string
	for _, item := range splitTopLevel(val, ',') {
		out = append(out, strings.TrimSpace(item))
	}
	return out
}

// applyTransitionShorthand sets the transition lists from the transition
// shorthand, replacing all three.
func (s *Style) applyTransitionShorthand(val string) {
	var props []string
	var durs, delays []float64
	for _, item := range splitTopLevel(val, ',') {
		prop := ""
		var dur, delay float64
		times := 0
		for _, tok := range splitTokens(strings.TrimSpace(item)) {
			lt := strings.ToLower(tok)
			if t, ok := parseTimeValue(lt); ok {
				switch times {
				case 0:
					dur = max(t, 0)
				case 1:
					delay = t
				}
				times++
				continue
			}
			if isTimingFunction(lt) {
				continue
			}
			if prop == "" {
				prop = lt
			}
		}
		if prop == "" {
			prop = "all"
		}
		props = append(props, prop)
		durs = append(durs, dur)
		delays = append(delays, delay)
	}
	s.TransitionProps, s.TransitionDurations, s.TransitionDelays = props, durs, delays
}

// applyAnimationShorthand sets the animation lists from the animation
// shorthand, replacing all four. Keywords are matched case-insensitively;
// the name keeps its case.
func (s *Style) applyAnimationShorthand(val string) {
	var names []string
	var durs, delays, iters []float64
	for _, item := range splitTopLevel(val, ',') {
		name := ""
		var dur, delay float64
		iter := 1.0
		times := 0
		for _, tok := range splitTokens(strings.TrimSpace(item)) {
			lt := strings.ToLower(tok)
			if t, ok := parseTimeValue(lt); ok {
				switch times {
				case 0:
					dur = max(t, 0)
				case 1:
					delay = t
				}
				times++
				continue
			}
			if lt == "infinite" {
				iter = math.Inf(1)
				continue
			}
			if n, err := strconv.ParseFloat(lt, 64); err == nil {
				if n >= 0 && !math.IsNaN(n) {
					iter = n
				}
				continue
			}
			if isTimingFunction(lt) || animationKeywords[lt] {
				continue
			}
			if name == "" {
				if lt == "none" {
					name = "none"
				} else {
					name = tok
				}
			}
		}
		names = append(names, name)
		durs = append(durs, dur)
		delays = append(delays, delay)
		iters = append(iters, iter)
	}
	s.AnimationNames, s.AnimationDurations = names, durs
	s.AnimationDelays, s.AnimationIterations = delays, iters
}
