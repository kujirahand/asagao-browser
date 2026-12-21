//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// eventTargetStateSym keys the per-instance listener table of a
// standalone EventTarget object. The symbol is never exposed to
// scripts, so the state stays private and is collected with the object.
var eventTargetStateSym = jswani.NewSymbol("asagao.eventTargetState")

type eventTargetState struct {
	listeners []*listener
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
	return s.b.nodeOf(o.Val())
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
		st := &eventTargetState{}
		_ = o.DefineDataPropertySymbol(eventTargetStateSym, vm.ToValue(st),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
		return o.Val()
	})

	proto.Set("addEventListener", func(call jswani.FunctionCall) jswani.Value {
		thisObj, _ := call.This.AsObject()
		ts := eventTargetStateOf(thisObj)
		if ts == nil {
			if n := s.domTargetOf(thisObj); n != nil {
				typ := call.Argument(0).String()
				fn, ok := jswani.AssertFunction(call.Argument(1))
				if !ok {
					return jswani.Undefined()
				}
				capture, once, passive, passiveSet := listenerOptionsP(call.Argument(2))
				for _, l := range s.listeners[n] {
					if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
						return jswani.Undefined()
					}
				}
				s.listeners[n] = append(s.listeners[n], &listener{typ: typ, val: call.Argument(1), fn: fn, capture: capture, once: once,
					passive: s.defaultPassive(n, typ, passiveSet, passive)})
				return jswani.Undefined()
			}
			panic(vm.NewTypeError("Illegal invocation"))
		}
		typ := call.Argument(0).String()
		fn, ok := jswani.AssertFunction(call.Argument(1))
		if !ok {
			return jswani.Undefined()
		}
		capture, once, passive, passiveSet := listenerOptionsP(call.Argument(2))
		for _, l := range ts.listeners {
			if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
				return jswani.Undefined()
			}
		}
		ts.listeners = append(ts.listeners, &listener{
			typ:     typ,
			val:     call.Argument(1),
			fn:      fn,
			capture: capture,
			once:    once,
			passive: s.defaultPassive(nil, typ, passiveSet, passive),
		})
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
		typ := call.Argument(0).String()
		capture, _ := listenerOptions(call.Argument(2))
		for _, l := range ts.listeners {
			if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
				removeTargetListener(ts, l)
				break
			}
		}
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
				if st.dispatching {
					panic(vm.NewTypeError("dispatchEvent: event is already being dispatched"))
				}
				ran, prevented := false, false
				s.dispatchEventInternal(evObj, st, n, &ran, &prevented)
				if st.typ == "click" && !st.prevented {
					s.activateLink(n)
				}
				return vm.ToValue(!st.prevented)
			}
			panic(vm.NewTypeError("Illegal invocation"))
		}
		evObj, ok := call.Argument(0).AsObject()
		if !ok || evObj == nil {
			panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
		}
		st := eventStateOf(evObj)
		if st == nil {
			panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
		}
		if st.dispatching {
			panic(vm.NewTypeError("dispatchEvent: event is already being dispatched"))
		}
		ran := false
		st.target = thisObj.Val()
		st.current = thisObj.Val()
		st.phase = 2 // AT_TARGET
		st.dispatching = true
		defer func() {
			st.dispatching = false
			st.stop, st.stopImm = false, false
			st.current = jswani.Null()
			st.phase = 0
			if ran {
				s.jobDirty = true
			}
		}()
		if !st.stop {
			var ls []*listener
			for _, l := range ts.listeners {
				if l.typ == st.typ {
					ls = append(ls, l)
				}
			}
			for _, l := range ls {
				if l.removed {
					continue
				}
				ran = true
				if l.once {
					removeTargetListener(ts, l)
				}
				prevPassive := st.inPassive
				st.inPassive = l.passive
				interrupted := s.call(st.typ+" listener", l.fn, thisObj.Val(), evObj.Val())
				st.inPassive = prevPassive
				if interrupted {
					break
				}
				if st.stopImm {
					break
				}
			}
		}
		return vm.ToValue(!st.prevented)
	})
}
