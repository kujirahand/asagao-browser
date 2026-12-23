//go:build asagao_js

package scripting

import (
	"fmt"
	"math"
	"time"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// CSS transition and animation events (Issue #896). Nothing is
// interpolated or painted: the engine only tracks when a transition or
// an animation would run and fires its events (transitionrun /
// transitionstart / transitionend / transitioncancel and
// animationstart / animationiteration / animationend /
// animationcancel) at the right times on the session clock, so scripts
// waiting for them (and the legacy webkit-prefixed listeners, see
// legacyEventTypes) proceed.
//
// Style changes are found through the mutation funnel: every attribute
// or childList mutation marks the element(s) involved as pending, and a
// style-change task compares each pending element's computed values
// with the snapshot taken when it was last processed (the
// before-change style). getComputedStyle flushes a pending element
// first, as a browser's style flush would.
//
// Simplifications:
//   - Only the element named by the mutation is re-examined, not its
//     descendants (a class change on an ancestor does not start the
//     descendants' transitions).
//   - Values are compared as the getComputedStyle serializations
//     (computedProps), without the laid-out geometry, so only the
//     properties listed there can transition.
//   - An element seen for the first time has no before-change style
//     and starts no transition, as in the CSS Transitions spec.
//   - Animations start when an element with a defined animation name
//     is processed; elements that already had one at load time and are
//     never mutated fire nothing.

// animTrack is the transition / animation state of one element.
type animTrack struct {
	values    map[string]string // computed values at the last processing / flush (computedProps name -> serialization)
	hasValues bool
	// valuesAt is docMutations when values was taken: a flush skips
	// re-serializing when nothing changed since.
	valuesAt  int64
	transRuns map[string]*animRun // property name -> running transition
	animRuns  map[string]*animRun // animation name -> running animation
	animSpecs map[string]string   // animation name -> spec fingerprint (duration/delay/iterations)
}

// animRun is one running transition or animation.
type animRun struct {
	cancelled bool
	startedAt time.Time
}

// noteAnimMutation marks n as possibly restyled and queues the
// style-change task once.
func (s *jswaniSession) noteAnimMutation(n *dom.Node) {
	if n == nil || n.Tag == "" {
		return
	}
	s.animPending[n] = true
	if !s.animQueued {
		s.animQueued = true
		s.scheduleInternalTask("asagao-style-change", func() { s.processAnimStyles() })
	}
}

// noteAnimMutations is the recordMutation hook: the target of an
// attribute change, and each element a childList change inserted.
func (s *jswaniSession) noteAnimMutations(ev *mutationEvent) {
	if ev == nil || ev.Target == nil || ev.Target.Tag == "" {
		return
	}
	switch ev.Type {
	case "attributes":
		s.noteAnimMutation(ev.Target)
	case "childList":
		for _, added := range ev.Added {
			s.noteAnimMutation(added)
		}
	}
}

// scheduleAnimTask is scheduleInternalTask run after delay.
func (s *jswaniSession) scheduleAnimTask(name string, delay time.Duration, fn func()) {
	if delay < 0 {
		delay = 0
	}
	s.nextID++
	s.nextSeq++
	wrapped := func(jswani.FunctionCall) jswani.Value {
		fn()
		return jswani.Undefined()
	}
	callable, _ := jswani.AssertFunction(s.vm.ToValue(wrapped))
	t := &jsTimer{
		id:   s.nextID,
		seq:  s.nextSeq,
		kind: timerInternal,
		name: name,
		when: s.clk.Now().Add(delay),
		fn:   callable,
	}
	s.timers[t.id] = t
}

// secs converts seconds to a time.Duration.
func secs(v float64) time.Duration {
	return time.Duration(v * float64(time.Second))
}

// animValues serializes every computedProps value of n with style st.
// The geometry callback is left out: transitions compare computed
// values, not laid-out sizes, and asking for geometry would force a
// layout on every style change.
func (s *jswaniSession) animValues(n *dom.Node, st *css.Style) map[string]string {
	c := &computedCtx{n: n, st: st, vp: css.ViewportFromMedia(css.Media{Type: "screen", Width: s.viewW, Height: s.viewH})}
	out := make(map[string]string, len(computedProps))
	for _, p := range computedProps {
		out[p.name] = p.get(c)
	}
	return out
}

// processAnimStyles is the style-change task: it processes every
// pending element.
func (s *jswaniSession) processAnimStyles() {
	s.animQueued = false
	if len(s.animPending) == 0 {
		return
	}
	pending := s.animPending
	s.animPending = map[*dom.Node]bool{}
	computed := s.computedStyles()
	// Map order is random; process in document order so the events
	// of one change come out in a stable order.
	for _, el := range orderedNodes(pending) {
		s.processAnimElement(computed, el)
	}
}

// orderedNodes returns the keys of set in tree order where they share a
// tree (preorder position), the others after them.
func orderedNodes(set map[*dom.Node]bool) []*dom.Node {
	out := make([]*dom.Node, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	if len(out) < 2 {
		return out
	}
	pos := map[*dom.Node]int{}
	seenRoot := map[*dom.Node]bool{}
	i := 0
	for _, n := range out {
		root := n
		for root.Parent != nil {
			root = root.Parent
		}
		if seenRoot[root] {
			continue
		}
		seenRoot[root] = true
		var walk func(*dom.Node)
		walk = func(m *dom.Node) {
			if set[m] {
				pos[m] = i
				i++
			}
			for _, c := range m.Children {
				walk(c)
			}
		}
		walk(root)
	}
	for j := 1; j < len(out); j++ {
		for k := j; k > 0 && pos[out[k]] < pos[out[k-1]]; k-- {
			out[k], out[k-1] = out[k-1], out[k]
		}
	}
	return out
}

// animConnected reports whether el is in the session's document.
func (s *jswaniSession) animConnected(el *dom.Node) bool {
	return s.b != nil && connectedTo(el, s.b.root)
}

// cycleAt is list[i], repeating a short list; 0 for an empty one.
func cycleAt(list []float64, i int) float64 {
	if len(list) == 0 {
		return 0
	}
	return list[i%len(list)]
}

// processAnimElement compares el's computed values with its
// before-change snapshot and starts, keeps or cancels its transitions
// and animations.
func (s *jswaniSession) processAnimElement(computed *css.Computed, el *dom.Node) {
	if el == nil || el.Tag == "" || !s.animConnected(el) {
		// A detached element is picked up again by the childList
		// mutation that inserts it.
		return
	}
	st := computed.Style(el)
	after := s.animValues(el, st)
	tr := s.animTracks[el]
	if tr == nil {
		tr = &animTrack{transRuns: map[string]*animRun{}, animRuns: map[string]*animRun{}, animSpecs: map[string]string{}}
		s.animTracks[el] = tr
	}
	defer func() {
		tr.values, tr.hasValues, tr.valuesAt = after, true, s.docMutations
	}()
	if st.Display == "none" {
		for p, run := range tr.transRuns {
			s.cancelTransition(el, tr, p, run, 0)
		}
		for name, run := range tr.animRuns {
			s.cancelAnimation(el, tr, name, run, 0)
		}
		return
	}
	s.processTransitions(el, st, tr, after)
	s.processAnimations(computed, el, st, tr)
}

// transitionTiming is the duration and delay of one transitioning
// property, in seconds.
type transitionTiming struct{ dur, delay float64 }

func (s *jswaniSession) processTransitions(el *dom.Node, st *css.Style, tr *animTrack, after map[string]string) {
	// The spec map: the last transition-property entry naming a
	// property (or all) gives its timing.
	none := false
	specs := map[string]transitionTiming{}
	var all *transitionTiming
	for i, p := range st.TransitionProps {
		t := transitionTiming{dur: cycleAt(st.TransitionDurations, i), delay: cycleAt(st.TransitionDelays, i)}
		switch p {
		case "none":
			none = true
		case "all":
			all = &t
			// all overrides the earlier specific entries.
			specs = map[string]transitionTiming{}
		default:
			specs[p] = t
		}
	}
	if none {
		specs, all = nil, nil
	}
	timing := func(p string) (transitionTiming, bool) {
		if t, ok := specs[p]; ok {
			return t, true
		}
		if all != nil {
			return *all, true
		}
		return transitionTiming{}, false
	}
	// Runs of properties no longer transitioned are cancelled.
	for p, run := range tr.transRuns {
		if t, ok := timing(p); !ok || t.dur <= 0 {
			s.cancelTransition(el, tr, p, run, 0)
		}
	}
	if !tr.hasValues {
		// No before-change style: nothing transitions.
		return
	}
	before := tr.values
	var cands []string
	if all != nil {
		for _, p := range computedProps {
			cands = append(cands, p.name)
		}
	} else {
		for _, p := range computedProps {
			if _, ok := specs[p.name]; ok {
				cands = append(cands, p.name)
			}
		}
	}
	for _, p := range cands {
		t, _ := timing(p)
		if t.dur <= 0 || before[p] == after[p] {
			continue
		}
		if run := tr.transRuns[p]; run != nil {
			s.cancelTransition(el, tr, p, run, t.dur)
		}
		s.startTransition(el, tr, p, t)
	}
}

func (s *jswaniSession) startTransition(el *dom.Node, tr *animTrack, p string, t transitionTiming) {
	run := &animRun{startedAt: s.clk.Now()}
	tr.transRuns[p] = run
	s.queueTransitionEvent(el, "transitionrun", p, 0)
	s.scheduleAnimTask("transitionstart", secs(t.delay), func() {
		if run.cancelled || !s.animAlive(el, tr) {
			return
		}
		s.fireTransitionEvent(el, "transitionstart", p, math.Max(0, -t.delay))
	})
	s.scheduleAnimTask("transitionend", secs(t.delay+t.dur), func() {
		if run.cancelled || !s.animAlive(el, tr) {
			return
		}
		if tr.transRuns[p] == run {
			delete(tr.transRuns, p)
		}
		s.fireTransitionEvent(el, "transitionend", p, t.dur)
	})
}

// cancelTransition stops run and fires transitioncancel. dur bounds the
// reported elapsed time when positive.
func (s *jswaniSession) cancelTransition(el *dom.Node, tr *animTrack, p string, run *animRun, dur float64) {
	run.cancelled = true
	delete(tr.transRuns, p)
	elapsed := math.Max(0, s.clk.Now().Sub(run.startedAt).Seconds())
	if dur > 0 {
		elapsed = math.Min(elapsed, dur)
	}
	s.queueTransitionEvent(el, "transitioncancel", p, elapsed)
}

func (s *jswaniSession) processAnimations(computed *css.Computed, el *dom.Node, st *css.Style, tr *animTrack) {
	type animSpec struct{ dur, delay, iter float64 }
	specs := map[string]animSpec{}
	for i, name := range st.AnimationNames {
		if name == "" || name == "none" {
			continue
		}
		iter := 1.0
		if len(st.AnimationIterations) > 0 {
			iter = st.AnimationIterations[i%len(st.AnimationIterations)]
		}
		specs[name] = animSpec{dur: cycleAt(st.AnimationDurations, i), delay: cycleAt(st.AnimationDelays, i), iter: iter}
	}
	// Animations no longer named are cancelled.
	for name, run := range tr.animRuns {
		if _, ok := specs[name]; !ok {
			s.cancelAnimation(el, tr, name, run, 0)
		}
	}
	for _, name := range st.AnimationNames {
		spec, ok := specs[name]
		if !ok {
			continue
		}
		run := tr.animRuns[name]
		if !computed.HasKeyframes(name) {
			if run != nil {
				s.cancelAnimation(el, tr, name, run, 0)
			}
			continue
		}
		fp := fmt.Sprintf("%v/%v/%v", spec.dur, spec.delay, spec.iter)
		if run != nil {
			if tr.animSpecs[name] == fp {
				continue
			}
			s.cancelAnimation(el, tr, name, run, spec.dur*spec.iter)
		}
		tr.animSpecs[name] = fp
		s.startAnimation(el, tr, name, spec.dur, spec.delay, spec.iter)
	}
}

func (s *jswaniSession) startAnimation(el *dom.Node, tr *animTrack, name string, dur, delay, iter float64) {
	run := &animRun{startedAt: s.clk.Now()}
	tr.animRuns[name] = run
	alive := func() bool { return !run.cancelled && s.animAlive(el, tr) }
	s.scheduleAnimTask("animationstart", secs(delay), func() {
		if alive() {
			s.fireAnimationEvent(el, "animationstart", name, math.Max(0, -delay))
		}
	})
	end := func(at time.Duration, elapsed float64) {
		s.scheduleAnimTask("animationend", at, func() {
			if !alive() {
				return
			}
			if tr.animRuns[name] == run {
				delete(tr.animRuns, name)
				delete(tr.animSpecs, name)
			}
			s.fireAnimationEvent(el, "animationend", name, elapsed)
		})
	}
	switch {
	case dur <= 0:
		// A zero-duration animation is over as soon as it starts,
		// whatever its iteration count (its active duration is 0).
		end(secs(delay), 0)
	case math.IsInf(iter, 1):
		// One iteration event is queued at a time, each queuing the
		// next, until the run is cancelled.
		period := max(secs(dur), time.Millisecond)
		var next func(k int)
		next = func(k int) {
			s.scheduleAnimTask("animationiteration", secs(delay)+time.Duration(k)*period-s.clk.Now().Sub(run.startedAt), func() {
				if !alive() {
					return
				}
				s.fireAnimationEvent(el, "animationiteration", name, dur*float64(k))
				next(k + 1)
			})
		}
		// With a negative delay the iterations already behind the
		// start are skipped.
		k0 := 1
		if delay < 0 {
			k0 = int(min(-delay/dur, 1e9)) + 1
		}
		next(k0)
	default:
		for k := 1; float64(k) < iter && k <= 1000; k++ {
			if delay+dur*float64(k) < 0 {
				continue
			}
			s.scheduleAnimTask("animationiteration", secs(delay+dur*float64(k)), func() {
				if alive() {
					s.fireAnimationEvent(el, "animationiteration", name, dur*float64(k))
				}
			})
		}
		end(secs(delay+dur*iter), dur*iter)
	}
}

// cancelAnimation stops run and fires animationcancel. total bounds the
// reported elapsed time when positive and finite.
func (s *jswaniSession) cancelAnimation(el *dom.Node, tr *animTrack, name string, run *animRun, total float64) {
	run.cancelled = true
	delete(tr.animRuns, name)
	delete(tr.animSpecs, name)
	elapsed := math.Max(0, s.clk.Now().Sub(run.startedAt).Seconds())
	if total > 0 && !math.IsInf(total, 1) {
		elapsed = math.Min(elapsed, total)
	}
	s.queueAnimationEvent(el, "animationcancel", name, elapsed)
}

// animAlive reports whether el's runs may still fire. An element that
// left the document stops: its runs are dropped without events and its
// track forgotten, so a removed element with an infinite animation does
// not keep queuing iterations.
func (s *jswaniSession) animAlive(el *dom.Node, tr *animTrack) bool {
	if s.animConnected(el) {
		return true
	}
	for _, run := range tr.transRuns {
		run.cancelled = true
	}
	for _, run := range tr.animRuns {
		run.cancelled = true
	}
	if s.animTracks[el] == tr {
		delete(s.animTracks, el)
	}
	return false
}

// queueTransitionEvent fires a transition event from its own task, so
// listeners never run inside the style processing (which
// getComputedStyle may have triggered).
func (s *jswaniSession) queueTransitionEvent(el *dom.Node, typ, prop string, elapsed float64) {
	s.scheduleAnimTask(typ, 0, func() { s.fireTransitionEvent(el, typ, prop, elapsed) })
}

func (s *jswaniSession) queueAnimationEvent(el *dom.Node, typ, name string, elapsed float64) {
	s.scheduleAnimTask(typ, 0, func() { s.fireAnimationEvent(el, typ, name, elapsed) })
}

func (s *jswaniSession) fireTransitionEvent(el *dom.Node, typ, prop string, elapsed float64) {
	if s.evProtos == nil {
		return
	}
	vm := s.vm
	s.fireAnimEvent(el, typ, s.evProtos.transition, map[string]jswani.Value{
		"propertyName":  vm.ToValue(prop),
		"elapsedTime":   vm.ToValue(elapsed),
		"pseudoElement": vm.ToValue(""),
	})
}

func (s *jswaniSession) fireAnimationEvent(el *dom.Node, typ, name string, elapsed float64) {
	if s.evProtos == nil {
		return
	}
	vm := s.vm
	s.fireAnimEvent(el, typ, s.evProtos.animation, map[string]jswani.Value{
		"animationName": vm.ToValue(name),
		"elapsedTime":   vm.ToValue(elapsed),
		"pseudoElement": vm.ToValue(""),
	})
}

// fireAnimEvent dispatches one trusted transition / animation event at
// el: it bubbles and is not cancelable.
func (s *jswaniSession) fireAnimEvent(el *dom.Node, typ string, proto *jswani.Object, props map[string]jswani.Value) {
	if proto == nil {
		return
	}
	ev, st := s.newEvent(nil, typ, true, false, proto, props)
	st.trusted = true
	var ran, prevented bool
	s.dispatchEventInternal(ev, st, el, &ran, &prevented)
}

// flushAnimStyle is the getComputedStyle hook: a pending element is
// processed now (a style flush starts its transitions), and an
// element already tracked takes the current values as its
// before-change style.
func (s *jswaniSession) flushAnimStyle(n *dom.Node) {
	if n == nil {
		return
	}
	if s.animPending[n] {
		delete(s.animPending, n)
		s.processAnimElement(s.computedStyles(), n)
		return
	}
	tr := s.animTracks[n]
	if tr == nil || !tr.hasValues || tr.valuesAt == s.docMutations || !s.animConnected(n) {
		return
	}
	tr.values = s.animValues(n, s.computedStyles().Style(n))
	tr.valuesAt = s.docMutations
}
