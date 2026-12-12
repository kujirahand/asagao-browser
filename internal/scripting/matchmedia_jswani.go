//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/css"
)

// window.matchMedia and MediaQueryList (Issue #364). A query is
// evaluated with the css media engine against the session viewport;
// "change" listeners fire when a viewport change flips the result.

// mqlStateSym keys the mediaQueryList state of a MediaQueryList
// object. The symbol is never exposed to scripts.
var mqlStateSym = jswani.NewSymbol("asagao.mediaQueryList")

type mqlListener struct {
	fn      jswani.Callable
	val     jswani.Value
	once    bool
	capture bool
	// handler marks the onchange entry: it sits in the same
	// ordered list as addEventListener entries, so the firing
	// order is the registration order, as in browsers.
	handler bool
	removed bool
}

type mediaQueryList struct {
	query string
	obj   *jswani.Object
	// listeners holds the change listeners and the onchange
	// entry (handler=true) in registration order.
	listeners  []*mqlListener
	handler    *mqlListener
	registered bool // present in s.mqls (only while it has listeners)
	last       bool
}

// evalMediaQuery reports whether q matches the current viewport. The
// engine always renders the light color scheme and never reduces
// motion, so the Media color fields stay at their zero values.
func (s *jswaniSession) evalMediaQuery(q string) bool {
	return css.Media{Type: "screen", Width: s.viewW, Height: s.viewH}.MatchesAttr(q)
}

func (s *jswaniSession) installMatchMedia() {
	vm := s.vm
	proto := vm.NewObject()
	s.mqlProto = proto
	proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("MediaQueryList"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	stateOf := func(this jswani.Value) *mediaQueryList {
		if o, ok := this.AsObject(); ok && o != nil {
			if v := o.GetSymbol(mqlStateSym); !v.IsZero() {
				if st, ok := v.Export().(*mediaQueryList); ok {
					return st
				}
			}
		}
		panic(vm.NewTypeError("Illegal invocation"))
	}
	callable := func(v jswani.Value) (jswani.Callable, bool) {
		if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
			return nil, false
		}
		fn, ok := jswani.AssertFunction(v)
		return fn, ok
	}
	// optionsOf reads the third add/removeEventListener argument:
	// a boolean is the capture flag, an object carries capture
	// and once properties.
	optionsOf := func(v jswani.Value) (capture, once bool) {
		if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
			return false, false
		}
		if o, ok := v.AsObject(); ok {
			if cv := o.Get("capture"); !cv.IsZero() {
				capture = cv.ToBoolean()
			}
			if ov := o.Get("once"); !ov.IsZero() {
				once = ov.ToBoolean()
			}
			return capture, once
		}
		return v.ToBoolean(), false
	}
	drop := func(st *mediaQueryList, target *mqlListener) {
		target.removed = true
		for i, l := range st.listeners {
			if l == target {
				st.listeners = append(st.listeners[:i:i], st.listeners[i+1:]...)
				return
			}
		}
	}
	register := func(st *mediaQueryList) { s.registerMQL(st) }
	unregister := func(st *mediaQueryList) { s.unregisterMQL(st) }
	add := func(st *mediaQueryList, fnVal jswani.Value, once, capture bool) {
		fn, ok := callable(fnVal)
		if !ok {
			return
		}
		for _, l := range st.listeners {
			if !l.handler && l.capture == capture && l.val.StrictEquals(fnVal) {
				return
			}
		}
		st.listeners = append(st.listeners, &mqlListener{fn: fn, val: fnVal, once: once, capture: capture})
		register(st)
	}
	remove := func(st *mediaQueryList, fnVal jswani.Value, capture bool) {
		for _, l := range st.listeners {
			if !l.handler && l.capture == capture && l.val.StrictEquals(fnVal) {
				drop(st, l)
				break
			}
		}
		unregister(st)
	}
	// setOnchange replaces the onchange entry: the new handler
	// takes the tail position, as a fresh registration would.
	setOnchange := func(st *mediaQueryList, v jswani.Value) {
		if st.handler != nil {
			drop(st, st.handler)
			st.handler = nil
		}
		if fn, ok := callable(v); ok {
			st.handler = &mqlListener{fn: fn, val: v, handler: true}
			st.listeners = append(st.listeners, st.handler)
			register(st)
			return
		}
		unregister(st)
	}
	method := func(name string, f func(call jswani.FunctionCall, st *mediaQueryList) jswani.Value) {
		_ = proto.Set(name, func(call jswani.FunctionCall) jswani.Value {
			return f(call, stateOf(call.This))
		})
	}
	method("addEventListener", func(call jswani.FunctionCall, st *mediaQueryList) jswani.Value {
		if call.Argument(0).String() != "change" {
			return jswani.Undefined()
		}
		capture, once := optionsOf(call.Argument(2))
		add(st, call.Argument(1), once, capture)
		return jswani.Undefined()
	})
	method("removeEventListener", func(call jswani.FunctionCall, st *mediaQueryList) jswani.Value {
		if call.Argument(0).String() == "change" {
			capture, _ := optionsOf(call.Argument(2))
			remove(st, call.Argument(1), capture)
		}
		return jswani.Undefined()
	})
	method("addListener", func(call jswani.FunctionCall, st *mediaQueryList) jswani.Value {
		add(st, call.Argument(0), false, false)
		return jswani.Undefined()
	})
	method("removeListener", func(call jswani.FunctionCall, st *mediaQueryList) jswani.Value {
		remove(st, call.Argument(0), false)
		return jswani.Undefined()
	})
	method("dispatchEvent", func(call jswani.FunctionCall, st *mediaQueryList) jswani.Value {
		ev, _ := call.Argument(0).AsObject()
		if ev == nil {
			panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
		}
		typ := ""
		var es *eventState
		if es = eventStateOf(ev); es != nil {
			typ = es.typ
		} else if v := ev.Get("type"); !v.IsZero() {
			typ = v.String()
		}
		if typ == "change" {
			s.deliverMediaChange(st, ev)
		}
		if es != nil && es.cancelable && es.prevented {
			return vm.ToValue(false)
		}
		return vm.ToValue(true)
	})

	ctor := vm.ToValue(func(jswani.ConstructorCall) *jswani.Object {
		panic(vm.NewTypeError("MediaQueryList: Illegal constructor"))
	}).ToObject(vm)
	_ = ctor.Set("prototype", proto)
	_ = proto.Set("constructor", ctor)
	_ = vm.Set("MediaQueryList", ctor)

	_ = vm.Set("matchMedia", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) == 0 {
			panic(vm.NewTypeError("matchMedia: 1 argument required"))
		}
		query := call.Argument(0).String()
		obj := vm.NewObject()
		_ = obj.SetPrototype(proto)
		st := &mediaQueryList{query: query, obj: obj, last: s.evalMediaQuery(query)}
		_ = obj.DefineDataPropertySymbol(mqlStateSym, vm.ToValue(st),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
		_ = obj.DefineAccessorProperty("media", vm.ToValue(func() jswani.Value { return vm.ToValue(st.query) }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = obj.DefineAccessorProperty("matches", vm.ToValue(func() jswani.Value {
			return vm.ToValue(s.evalMediaQuery(st.query))
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = obj.DefineAccessorProperty("onchange",
			vm.ToValue(func() jswani.Value {
				if st.handler != nil {
					return st.handler.val
				}
				return jswani.Null()
			}),
			vm.ToValue(func(v jswani.Value) { setOnchange(st, v) }),
			jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		return obj.Val()
	})
}

// registerMQL puts st on the session's watch list. A list joins
// only while it has something to notify; a list that is only
// polled through its live matches getter is never registered, so
// creating lists in a loop cannot grow the watch list without
// bound.
func (s *jswaniSession) registerMQL(st *mediaQueryList) {
	if st.registered || len(st.listeners) == 0 {
		return
	}
	st.registered = true
	st.last = s.evalMediaQuery(st.query)
	s.mqls = append(s.mqls, st)
}

// unregisterMQL drops st from the watch list once it has no
// listeners left.
func (s *jswaniSession) unregisterMQL(st *mediaQueryList) {
	if !st.registered || len(st.listeners) > 0 {
		return
	}
	st.registered = false
	for i, x := range s.mqls {
		if x == st {
			s.mqls = append(s.mqls[:i:i], s.mqls[i+1:]...)
			return
		}
	}
}

// deliverMediaChange calls st's change listeners (including the
// onchange entry, in registration order) with ev. While they run,
// the event's currentTarget is the list itself. It reports true if
// a call was interrupted.
func (s *jswaniSession) deliverMediaChange(st *mediaQueryList, ev *jswani.Object) (interrupted bool) {
	es := eventStateOf(ev)
	if es != nil {
		es.current = st.obj.Val()
		defer func() { es.current = jswani.Null() }()
	}
	snap := append([]*mqlListener(nil), st.listeners...)
	for _, l := range snap {
		if l.removed {
			continue
		}
		if l.once {
			l.removed = true
			for i, x := range st.listeners {
				if x == l {
					st.listeners = append(st.listeners[:i:i], st.listeners[i+1:]...)
					break
				}
			}
			if l.handler {
				st.handler = nil
			}
		}
		if s.call("change listener", l.fn, st.obj.Val(), ev.Val()) {
			return true
		}
	}
	s.unregisterMQL(st)
	return false
}

// fireMediaChanges re-evaluates every MediaQueryList and fires
// "change" on those whose result flipped.
func (s *jswaniSession) fireMediaChanges() {
	for _, st := range append([]*mediaQueryList(nil), s.mqls...) {
		now := s.evalMediaQuery(st.query)
		if now == st.last {
			continue
		}
		st.last = now
		ev, es := s.newEvent(nil, "change", false, false, nil, map[string]jswani.Value{
			"media":   s.vm.ToValue(st.query),
			"matches": s.vm.ToValue(now),
		})
		es.target = st.obj.Val()
		if s.deliverMediaChange(st, ev) {
			return
		}
	}
}

// syncMediaMatches records the current result of every list without
// firing, for a viewport change before the page scripts have run.
func (s *jswaniSession) syncMediaMatches() {
	for _, st := range s.mqls {
		st.last = s.evalMediaQuery(st.query)
	}
}
