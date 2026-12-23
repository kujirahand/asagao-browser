//go:build asagao_js

package scripting

import (
	"fmt"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// eventTargetStateSym keys the per-instance listener table of a
// standalone EventTarget object. The symbol is never exposed to
// scripts, so the state stays private and is collected with the object.
var eventTargetStateSym = jswani.NewSymbol("asagao.eventTargetState")

type eventTargetState struct {
	listeners []*listener
	// home is the session that created the target; its document
	// being fully active is the target check of the DOM inner
	// invoke step (Issue #881). nil means the dispatching session.
	home *jswaniSession
}

func eventTargetStateOf(o *jswani.Object) *eventTargetState {
	if o == nil {
		return nil
	}
	if v := o.GetSymbol(eventTargetStateSym); !v.IsZero() {
		if ts, ok := v.Export().(*eventTargetState); ok {
			return ts
		}
	}
	return nil
}

func removeTargetListener(ts *eventTargetState, target *listener) {
	target.removed = true
	for i, l := range ts.listeners {
		if l == target {
			ts.listeners = append(ts.listeners[:i:i], ts.listeners[i+1:]...)
			return
		}
	}
}

// domTargetOf resolves a `this` that is a DOM object (an element
// wrapper, the document, or the window) to the node the session
// listener table is keyed by, so the EventTarget.prototype methods
// also work when borrowed onto a DOM object
// (EventTarget.prototype.addEventListener.call(el, ...) and friends),
// where they behave exactly like the object's own methods.
func (s *jswaniSession) domTargetOf(o *jswani.Object) *dom.Node {
	if o == nil {
		return nil
	}
	if o == s.b.doc {
		return s.docNode
	}
	if o == s.vm.GlobalObject() {
		return s.winNode
	}
	if _, isDoc := s.b.docRoots[o]; isDoc {
		return s.docStandinFor(o)
	}
	return s.b.nodeOf(o.Val())
}

// newTargetState attaches a fresh, private listener table to o, making
// o a standalone event target for the EventTarget.prototype methods.
func (s *jswaniSession) newTargetState(o *jswani.Object) *eventTargetState {
	st := &eventTargetState{home: s}
	_ = o.DefineDataPropertySymbol(eventTargetStateSym, s.vm.ToValue(st),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
	return st
}

// addTargetListener is addEventListener on a standalone event target.
func (s *jswaniSession) addTargetListener(ts *eventTargetState, call jswani.FunctionCall) {
	typ := call.Argument(0).String()
	capture, once, passive, passiveSet := listenerOptionsP(call.Argument(2))
	fn, ok := s.listenerCallback(call.Argument(1))
	if !ok {
		return
	}
	for _, l := range ts.listeners {
		if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
			return
		}
	}
	ts.listeners = append(ts.listeners, &listener{
		typ:     typ,
		val:     call.Argument(1),
		fn:      fn,
		capture: capture,
		once:    once,
		passive: s.defaultPassive(nil, typ, passiveSet, passive),
		home:    s.valueHome(call.Argument(1)),
	})
}

// removeTargetListenerCall is removeEventListener on a standalone
// event target.
func (s *jswaniSession) removeTargetListenerCall(ts *eventTargetState, call jswani.FunctionCall) {
	typ := call.Argument(0).String()
	capture, _ := listenerOptions(call.Argument(2))
	for _, l := range ts.listeners {
		if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
			removeTargetListener(ts, l)
			break
		}
	}
}

// dispatchTargetEvent is dispatchEvent on the standalone event target
// thisObj: the event is only ever at its target, so the capture
// listeners run, then the non-capture ones.
func (s *jswaniSession) dispatchTargetEvent(ts *eventTargetState, thisObj *jswani.Object, call jswani.FunctionCall) jswani.Value {
	vm := s.vm
	evObj, ok := call.Argument(0).AsObject()
	if !ok || evObj == nil {
		panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
	}
	st := eventStateOf(evObj)
	if st == nil {
		panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
	}
	s.checkEventDispatchable(st)
	ran := false
	st.target = thisObj.Val()
	st.current = thisObj.Val()
	st.phase = 2 // AT_TARGET
	// The path of a standalone target is the target alone, which
	// composedPath() reports while the dispatch runs (Issue #881).
	st.pathOverride = []jswani.Value{thisObj.Val()}
	st.dispatching = true
	defer func() {
		st.dispatching = false
		st.pathOverride = nil
		st.stop, st.stopImm = false, false
		st.current = jswani.Null()
		st.phase = 0
		if ran {
			s.jobDirty = true
		}
	}()
	// window.event is this event while its listeners run, on the
	// global of each listener's realm (pushEventForRealm, Issue #881).
	typ := st.typ
	// found is the DOM invoke flag; without a listener of the event's
	// own type, a trusted event with a legacy name runs the listeners
	// of that name instead (Issue #896).
	found := false
	for _, l := range ts.listeners {
		if l.typ == typ {
			found = true
			break
		}
	}
	interrupted := false
	runFor := func(matchTyp string) {
		var ls []*listener
		for _, l := range ts.listeners {
			if l.typ == matchTyp {
				ls = append(ls, l)
			}
		}
		for _, capturing := range []bool{true, false} {
			if st.stop || interrupted {
				break
			}
			for _, l := range ls {
				if l.capture != capturing || l.removed {
					continue
				}
				// The DOM inner invoke step skips a listener while the
				// target's document or the callback's home document is
				// not fully active (Issue #881).
				home := ts.home
				if home == nil {
					home = s
				}
				if !home.docFullyActive() {
					continue
				}
				if l.home != nil && !l.home.docFullyActive() {
					continue
				}
				ran = true
				if l.once {
					removeTargetListener(ts, l)
				}
				prevPassive := st.inPassive
				st.inPassive = l.passive
				restore := s.pushEventForRealm(l, evObj, false)
				interrupted = s.callListener(matchTyp+" listener", l, thisObj.Val(), evObj.Val())
				restore()
				st.inPassive = prevPassive
				if interrupted || st.stopImm {
					break
				}
			}
		}
	}
	runFor(typ)
	if legacy, ok := legacyEventTypes[typ]; ok && !found && st.trusted && !interrupted && !st.stopImm {
		st.typ = legacy
		runFor(legacy)
		st.typ = typ
	}
	return vm.ToValue(!st.prevented)
}

// installTargetMethods gives o own addEventListener /
// removeEventListener / dispatchEvent methods over ts, for host
// objects that are event targets without inheriting from
// EventTarget.prototype (OffscreenCanvas, Performance, ...).
func (s *jswaniSession) installTargetMethods(o *jswani.Object, ts *eventTargetState) {
	ts.home = s
	_ = o.Set("addEventListener", func(c jswani.FunctionCall) jswani.Value {
		s.addTargetListener(ts, c)
		return jswani.Undefined()
	})
	_ = o.Set("removeEventListener", func(c jswani.FunctionCall) jswani.Value {
		s.removeTargetListenerCall(ts, c)
		return jswani.Undefined()
	})
	_ = o.Set("dispatchEvent", func(c jswani.FunctionCall) jswani.Value {
		return s.dispatchTargetEvent(ts, o, c)
	})
}

// fireTargetListeners runs ts's typ listeners for an internally fired
// event evVal (a plain object, not an Event): each listener of a
// snapshot of the table that is still registered runs in order, a
// once listener being removed first. An EventListener object's
// handleEvent is looked up at call time. Exceptions are logged and do
// not stop the remaining listeners.
func (s *jswaniSession) fireTargetListeners(ts *eventTargetState, name, typ string, thisVal, evVal jswani.Value) {
	ls := append([]*listener(nil), ts.listeners...)
	for _, l := range ls {
		if l.typ != typ || l.removed {
			continue
		}
		// Skip the listener while the target's or the callback's
		// document is not fully active, before any handleEvent
		// lookup (Issue #881).
		home := ts.home
		if home == nil {
			home = s
		}
		if !home.docFullyActive() {
			continue
		}
		if l.home != nil && !l.home.docFullyActive() {
			continue
		}
		if l.once {
			removeTargetListener(ts, l)
		}
		if l.fn != nil {
			s.call(name, l.fn, thisVal, evVal)
			continue
		}
		obj, _ := l.val.AsObject()
		if obj == nil {
			continue
		}
		var he jswani.Value
		if ex := s.vm.Try(func() { he = obj.Get("handleEvent") }); ex != nil {
			s.log("error", fmt.Sprintf("%s: %s", name, formatJSError(ex)))
			continue
		}
		if fn, ok := jswani.AssertFunction(he); ok {
			s.call(name, fn, l.val, evVal)
		}
	}
}

// installEventTarget hooks the global EventTarget constructor (created
// in installInterfaces so Node.prototype can inherit from it) and adds
// addEventListener / removeEventListener / dispatchEvent to
// EventTarget.prototype (Issue #494).
func (s *jswaniSession) installEventTarget() {
	vm := s.vm
	proto := s.b.eventTargetProto

	s.b.setEventTargetHook(func(newTarget jswani.Value) jswani.Value {
		o := vm.NewObject()
		p := proto
		if nt, ok := newTarget.AsObject(); ok {
			if sub, ok := nt.Get("prototype").AsObject(); ok {
				p = sub
			}
		}
		_ = o.SetPrototype(p)
		s.newTargetState(o)
		return o.Val()
	})

	proto.Set("addEventListener", func(call jswani.FunctionCall) jswani.Value {
		thisObj, _ := call.This.AsObject()
		ts := eventTargetStateOf(thisObj)
		if ts == nil {
			if n := s.domTargetOf(thisObj); n != nil {
				typ := call.Argument(0).String()
				capture, once, passive, passiveSet := listenerOptionsP(call.Argument(2))
				fn, ok := s.listenerCallback(call.Argument(1))
				if !ok {
					return jswani.Undefined()
				}
				for _, l := range s.listeners[n] {
					if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
						return jswani.Undefined()
					}
				}
				s.listeners[n] = append(s.listeners[n], &listener{typ: typ, val: call.Argument(1), fn: fn, capture: capture, once: once,
					passive: s.defaultPassive(n, typ, passiveSet, passive), home: s.valueHome(call.Argument(1))})
				return jswani.Undefined()
			}
			panic(vm.NewTypeError("Illegal invocation"))
		}
		s.addTargetListener(ts, call)
		return jswani.Undefined()
	})

	proto.Set("removeEventListener", func(call jswani.FunctionCall) jswani.Value {
		thisObj, _ := call.This.AsObject()
		ts := eventTargetStateOf(thisObj)
		if ts == nil {
			if n := s.domTargetOf(thisObj); n != nil {
				typ := call.Argument(0).String()
				capture, _ := listenerOptions(call.Argument(2))
				for _, l := range s.listeners[n] {
					if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
						s.removeListener(n, l)
						break
					}
				}
				return jswani.Undefined()
			}
			panic(vm.NewTypeError("Illegal invocation"))
		}
		s.removeTargetListenerCall(ts, call)
		return jswani.Undefined()
	})

	proto.Set("dispatchEvent", func(call jswani.FunctionCall) jswani.Value {
		thisObj, _ := call.This.AsObject()
		ts := eventTargetStateOf(thisObj)
		if ts == nil {
			if n := s.domTargetOf(thisObj); n != nil {
				evObj, ok := call.Argument(0).AsObject()
				if !ok || evObj == nil {
					panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
				}
				st := eventStateOf(evObj)
				if st == nil {
					panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
				}
				s.checkEventDispatchable(st)
				ran, prevented := false, false
				s.dispatchEventInternal(evObj, st, n, &ran, &prevented)
				return vm.ToValue(!st.prevented)
			}
			panic(vm.NewTypeError("Illegal invocation"))
		}
		return s.dispatchTargetEvent(ts, thisObj, call)
	})
}
