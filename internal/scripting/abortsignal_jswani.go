//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// abortSignalSym keys the Go-side state of an AbortSignal object. Like
// eventTargetStateSym it is never exposed to scripts, and keeping the
// state on the object lets both be collected together: an Observable
// subscription makes a signal of its own, so a session-wide table would
// only ever grow (Issue #1011).
var abortSignalSym = jswani.NewSymbol("asagao.abortSignal")

type abortSignalState struct {
	obj     *jswani.Object
	aborted bool
	reason  jswani.Value
	ts      *eventTargetState
	goHooks []*abortHook
	// dependents are the signals AbortSignal.any made from this one, in
	// creation order; sources are the signals a dependent signal
	// follows. As in the DOM standard a source is never itself a
	// dependent signal: any() of one takes over its sources.
	dependents []*abortSignalState
	sources    []*abortSignalState
	dependent  bool
}

// abortHook is a Go-side abort callback registered on a signal. The
// pointer identity lets a settled fetch unregister its own hook so
// long-lived signals do not accumulate dead callbacks.
type abortHook struct{ fn func() }

// addHook registers fn as an abort algorithm of st and returns the
// function that removes it again.
func (st *abortSignalState) addHook(fn func()) (remove func()) {
	hook := &abortHook{fn: fn}
	st.goHooks = append(st.goHooks, hook)
	return func() {
		for i, h := range st.goHooks {
			if h == hook {
				st.goHooks = append(st.goHooks[:i:i], st.goHooks[i+1:]...)
				return
			}
		}
	}
}

// release unlinks a dependent signal from its sources, so a long-lived
// source does not keep it.
func (st *abortSignalState) release() {
	for _, src := range st.sources {
		for i, d := range src.dependents {
			if d == st {
				src.dependents = append(src.dependents[:i:i], src.dependents[i+1:]...)
				break
			}
		}
	}
	st.sources = nil
}

// abortSignalOf returns the state of v when it is an AbortSignal of
// this session.
func abortSignalOf(v jswani.Value) *abortSignalState {
	o, ok := v.AsObject()
	if !ok || o == nil {
		return nil
	}
	if sv := o.GetSymbol(abortSignalSym); !sv.IsZero() {
		// The state is inherited by an object whose prototype is a
		// signal; only the signal itself counts.
		if st, ok := sv.Export().(*abortSignalState); ok && st.obj == o {
			return st
		}
	}
	return nil
}

// newAbortSignal creates an AbortSignal object.
func (s *jswaniSession) newAbortSignal() *abortSignalState {
	vm := s.vm
	o := vm.NewObject()
	_ = o.SetPrototype(s.sigProto)
	ts := s.newTargetState(o)
	st := &abortSignalState{obj: o, reason: jswani.Undefined(), ts: ts}
	_ = o.DefineDataPropertySymbol(abortSignalSym, vm.ToValue(st),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
	_ = o.DefineAccessorProperty("aborted", vm.ToValue(func() bool { return st.aborted }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.DefineAccessorProperty("reason", vm.ToValue(func() jswani.Value { return st.reason }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.Set("onabort", jswani.Null())
	_ = o.Set("throwIfAborted", func(jswani.FunctionCall) jswani.Value {
		if st.aborted {
			panic(st.reason)
		}
		return jswani.Undefined()
	})
	return st
}

// anyAbortSignal creates the signal that follows srcs (the DOM
// standard's "create a dependent abort signal").
func (s *jswaniSession) anyAbortSignal(srcs []*abortSignalState) *abortSignalState {
	st := s.newAbortSignal()
	for _, src := range srcs {
		if src.aborted {
			st.aborted, st.reason = true, src.reason
			return st
		}
	}
	st.dependent = true
	link := func(src *abortSignalState) {
		for _, have := range st.sources {
			if have == src {
				return
			}
		}
		st.sources = append(st.sources, src)
		src.dependents = append(src.dependents, st)
	}
	for _, src := range srcs {
		if !src.dependent {
			link(src)
			continue
		}
		for _, up := range src.sources {
			link(up)
		}
	}
	return st
}

// abortSignal is the DOM standard's "signal abort": the signal and its
// dependents take the reason first, then each runs its abort algorithms
// and fires its abort event, the signal itself before its dependents.
func (s *jswaniSession) abortSignal(st *abortSignalState, reason jswani.Value) {
	if st.aborted {
		return
	}
	if reason.IsZero() || jswani.IsUndefined(reason) {
		reason = s.domException("AbortError", "The operation was aborted.")
	}
	st.aborted, st.reason = true, reason
	var deps []*abortSignalState
	for _, d := range append([]*abortSignalState(nil), st.dependents...) {
		if !d.aborted {
			d.aborted, d.reason = true, reason
			deps = append(deps, d)
		}
		d.release()
	}
	s.runAbortSteps(st)
	for _, d := range deps {
		s.runAbortSteps(d)
	}
}

// runAbortSteps runs the abort algorithms of st and fires its event.
func (s *jswaniSession) runAbortSteps(st *abortSignalState) {
	hooks := st.goHooks
	st.goHooks = nil
	for _, h := range hooks {
		h.fn()
	}
	ev := s.vm.NewObject()
	_ = ev.Set("type", "abort")
	_ = ev.Set("target", st.obj)
	_ = ev.Set("currentTarget", st.obj)
	// The onabort handler, like the listeners fireTargetListeners
	// runs, is skipped while the signal's home document is not fully
	// active; the aborted state and Go hooks above still apply
	// (Issue #881).
	home := st.ts.home
	if home == nil {
		home = s
	}
	if home.docFullyActive() {
		if on := st.obj.Get("onabort"); !on.IsZero() && !jswani.IsUndefined(on) && !jswani.IsNull(on) {
			if fn, ok := jswani.AssertFunction(on); ok {
				s.call("AbortSignal onabort", fn, st.obj.Val(), ev.Val())
			}
		}
	}
	s.fireTargetListeners(st.ts, "AbortSignal abort", "abort", st.obj.Val(), ev.Val())
}
