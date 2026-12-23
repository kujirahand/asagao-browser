//go:build asagao_js

package scripting

import (
	"errors"
	"fmt"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Cross-session bridge (Issue #881). A frame document runs in its own
// session (runFrame), with its own runtime and loop. The bridge lets
// values cross between the frame's sub-session and its parent session:
// the frame's window.parent / window.top become a proxy for the
// parent's global object, and values read or passed across are
// translated. Primitives pass as they are, DOM nodes are re-wrapped by
// the receiving runtime, events are copied, functions become forwarding
// callables, and every other object (plain or host) becomes a live
// proxy. Every value the bridge makes is registered in the remoteHome
// of the session that holds it, so the fully active checks can find the
// session a callback came from.
//
// Only one of the two VMs runs JS at a time: a call into the other side
// either submits a job to its loop and waits (raising the caller's
// syncWait), or, when the other loop is itself stopped in such a wait,
// runs directly against its VM.

// frameBridge is the bridge between one frame sub-session and its
// parent session.
type frameBridge struct {
	parent *jswaniSession // the parent session
	sub    *jswaniSession // the frame's sub-session
	fr     *frameState    // the frame's state in the parent session
	// toParent / toSub cache the translation of an object of one side
	// (identity is kept across crossings); fromParent / fromSub map a
	// value the bridge made on one side back to the original it stands
	// for, so a value crossing back unwraps.
	toParent   map[*jswani.Object]jswani.Value // sub object -> parent value
	toSub      map[*jswani.Object]jswani.Value // parent object -> sub value
	fromParent map[*jswani.Object]jswani.Value // parent-side proxy and the like -> original sub value
	fromSub    map[*jswani.Object]jswani.Value // sub-side proxy and the like -> original parent value
	// docStandin is the parent-side stand-in for the sub-session's
	// document (made on first use); parentProxy is the parent / top
	// proxy on the sub-session's global object (made on first use).
	docStandin  *jswani.Object
	parentProxy jswani.Value
}

func newFrameBridge(parent, sub *jswaniSession, fr *frameState) *frameBridge {
	return &frameBridge{
		parent:     parent,
		sub:        sub,
		fr:         fr,
		toParent:   map[*jswani.Object]jswani.Value{},
		toSub:      map[*jswani.Object]jswani.Value{},
		fromParent: map[*jswani.Object]jswani.Value{},
		fromSub:    map[*jswani.Object]jswani.Value{},
	}
}

// into runs fn in target's runtime. While target's loop is stopped in
// a synchronous wait (syncWait > 0) its VM is free, so fn runs
// directly; otherwise fn is submitted to target and waited for, with
// the caller (the sub-session) marked as waiting meanwhile.
func (b *frameBridge) into(target *jswaniSession, fn func()) {
	if target.syncWait.Load() > 0 {
		fn()
		return
	}
	b.sub.syncWait.Add(1)
	defer b.sub.syncWait.Add(-1)
	target.submit(fn)
}

// intoSub runs fn in the sub-session's runtime for parent-side code
// (the parent-to-sub counterpart of into; the parent is marked as
// waiting meanwhile).
func (b *frameBridge) intoSub(fn func()) {
	if b.sub.syncWait.Load() > 0 {
		fn()
		return
	}
	b.parent.syncWait.Add(1)
	defer b.parent.syncWait.Add(-1)
	b.sub.submit(fn)
}

// toParentValue translates value v of the sub-session into a value of
// the parent session. It is called only in the parent's context
// (inside into, or on the parent's loop).
func (b *frameBridge) toParentValue(v jswani.Value) jswani.Value {
	if v.IsZero() || jswani.IsBigInt(v) {
		return jswani.Undefined()
	}
	o, ok := v.AsObject()
	if !ok || o == nil {
		// Primitives have a runtime-independent representation.
		return v
	}
	// A sub-side proxy (or the like) made by the bridge unwraps back to
	// the parent-side original it stands for.
	if orig, ok := b.fromSub[o]; ok {
		return orig
	}
	if pv, ok := b.toParent[o]; ok {
		return pv
	}
	parent, sub := b.parent, b.sub
	if o == sub.vm.GlobalObject() {
		pv := b.fr.win.Val()
		b.toParent[o] = pv
		return pv
	}
	if o == sub.b.doc {
		return b.docStandinValue()
	}
	if n := sub.b.nodeOf(v); n != nil {
		parent.foreignNodes[n] = true
		return parent.b.wrap(n)
	}
	if st := eventStateOf(o); st != nil {
		ev, pst := parent.newEvent(nil, st.typ, st.bubbles, st.cancelable, nil, nil)
		pst.composed = st.composed
		return ev.Val()
	}
	if fn, ok := jswani.AssertFunction(v); ok {
		return b.parentCallable(v, fn)
	}
	// Plain objects take the live proxy too, not a snapshot: copying
	// would run their getters at crossing time, and a listener object
	// whose handleEvent is a getter must have it read only when the
	// listener is invoked (the DOM rule, Issue #881).
	return b.parentLiveProxy(v, o)
}

// toSubValue translates value v of the parent session into a value of
// the sub-session (the counterpart of toParentValue). It is called only
// in the sub-session's context (inside intoSub, or on the sub's loop).
func (b *frameBridge) toSubValue(v jswani.Value) jswani.Value {
	if v.IsZero() || jswani.IsBigInt(v) {
		return jswani.Undefined()
	}
	o, ok := v.AsObject()
	if !ok || o == nil {
		return v
	}
	// A parent-side proxy (or the like) made by the bridge unwraps back
	// to the sub-side original it stands for.
	if orig, ok := b.fromParent[o]; ok {
		return orig
	}
	if sv, ok := b.toSub[o]; ok {
		return sv
	}
	parent, sub := b.parent, b.sub
	if o == parent.vm.GlobalObject() {
		return b.ensureParentProxy(b.fr.win.Val())
	}
	if o == b.fr.win {
		return sub.vm.GlobalObject().Val()
	}
	if n := parent.b.nodeOf(v); n != nil {
		return sub.b.wrap(n)
	}
	if st := eventStateOf(o); st != nil {
		ev, sst := sub.newEvent(nil, st.typ, st.bubbles, st.cancelable, nil, nil)
		sst.composed = st.composed
		return ev.Val()
	}
	if fn, ok := jswani.AssertFunction(v); ok {
		return b.subCallable(v, fn)
	}
	// Plain objects are live proxies as well (see toParentValue).
	return b.subLiveProxy(v, o)
}

// parentCallable makes a parent-side function that calls the
// sub-session's function fnVal (fn) in the sub-session's runtime.
func (b *frameBridge) parentCallable(fnVal jswani.Value, fn jswani.Callable) jswani.Value {
	parent, sub := b.parent, b.sub
	callable := parent.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		var res jswani.Value
		var errText string
		sArgs := make([]jswani.Value, len(call.Arguments))
		b.intoSub(func() {
			defer func() {
				if r := recover(); r != nil {
					errText = fmt.Sprint(r)
				}
			}()
			sThis := b.toSubValue(call.This)
			for i, a := range call.Arguments {
				sArgs[i] = b.toSubValue(a)
			}
			out, err := fn(sThis, sArgs...)
			if err != nil {
				errText = err.Error()
				return
			}
			res = out
		})
		b.syncEventArgs(call.Arguments, sArgs, b.toParentValue)
		if errText != "" {
			panic(parent.vm.NewGoError(errors.New(errText)))
		}
		if res.IsZero() {
			return jswani.Undefined()
		}
		return b.toParentValue(res)
	})
	co := mustObject(callable)
	fo := mustObject(fnVal)
	b.toParent[fo] = callable
	b.fromParent[co] = fnVal
	parent.remoteHome[co] = sub
	return callable
}

// subCallable makes a sub-side function that calls the parent
// session's function fnVal (fn) in the parent's runtime.
func (b *frameBridge) subCallable(fnVal jswani.Value, fn jswani.Callable) jswani.Value {
	parent, sub := b.parent, b.sub
	callable := sub.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		var res jswani.Value
		var errText string
		pArgs := make([]jswani.Value, len(call.Arguments))
		b.into(parent, func() {
			defer func() {
				if r := recover(); r != nil {
					errText = fmt.Sprint(r)
				}
			}()
			pThis := b.toParentValue(call.This)
			for i, a := range call.Arguments {
				pArgs[i] = b.toParentValue(a)
			}
			out, err := fn(pThis, pArgs...)
			if err != nil {
				errText = err.Error()
				return
			}
			res = out
		})
		b.syncEventArgs(call.Arguments, pArgs, b.toSubValue)
		if errText != "" {
			panic(sub.vm.NewGoError(errors.New(errText)))
		}
		if res.IsZero() {
			return jswani.Undefined()
		}
		return b.toSubValue(res)
	})
	co := mustObject(callable)
	fo := mustObject(fnVal)
	b.toSub[fo] = callable
	b.fromSub[co] = fnVal
	sub.remoteHome[co] = parent
	return callable
}

// syncEventArgs writes the public state of each translated Event
// argument (translated[i], a copy made in the callee's runtime) back to
// the caller's Event it was copied from (orig[i]). The callee may
// dispatch that copy, and what the dispatch did must still show on the
// caller's Event: defaultPrevented, eventPhase, target and
// currentTarget (Issue #881). back translates a callee-side target into
// a caller-side value. An argument left untranslated (the call failed
// before reaching it) is skipped.
func (b *frameBridge) syncEventArgs(orig, translated []jswani.Value, back func(jswani.Value) jswani.Value) {
	for i, a := range orig {
		if i >= len(translated) || translated[i].IsZero() {
			continue
		}
		oo, ok := a.AsObject()
		if !ok || oo == nil {
			continue
		}
		ost := eventStateOf(oo)
		if ost == nil {
			continue
		}
		to, ok := translated[i].AsObject()
		if !ok || to == nil {
			continue
		}
		tst := eventStateOf(to)
		if tst == nil {
			continue
		}
		ost.prevented = tst.prevented
		ost.phase = tst.phase
		ost.target = eventRefBack(tst.target, back)
		ost.current = eventRefBack(tst.current, back)
	}
}

// eventRefBack translates an Event's target / currentTarget for
// syncEventArgs: an unset, undefined or null reference becomes null,
// anything else goes through back.
func eventRefBack(v jswani.Value, back func(jswani.Value) jswani.Value) jswani.Value {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return jswani.Null()
	}
	return back(v)
}

// parentLiveProxy makes a parent-side live proxy for the sub-session's
// object orig (origObj, a host or plain object): property reads, writes and deletes go to
// the original in the sub-session's runtime.
func (b *frameBridge) parentLiveProxy(orig jswani.Value, origObj *jswani.Object) jswani.Value {
	parent, sub := b.parent, b.sub
	traps := &jswani.ProxyTrapConfig{
		Get: func(_ *jswani.Object, prop string, _ jswani.Value) jswani.Value {
			var res jswani.Value
			b.intoSub(func() { res = origObj.Get(prop) })
			return b.toParentValue(res)
		},
		Set: func(_ *jswani.Object, prop string, value jswani.Value, _ jswani.Value) bool {
			b.intoSub(func() { _ = origObj.Set(prop, b.toSubValue(value)) })
			return true
		},
		Has: func(_ *jswani.Object, prop string) bool {
			has := false
			b.intoSub(func() {
				res := origObj.Get(prop)
				has = !res.IsZero() && !jswani.IsUndefined(res)
			})
			return has
		},
		DeleteProperty: func(_ *jswani.Object, prop string) bool {
			b.intoSub(func() { _ = origObj.Delete(prop) })
			return true
		},
	}
	pv := parent.vm.ToValue(parent.vm.NewProxy(parent.vm.NewObject(), traps))
	po := mustObject(pv)
	b.toParent[origObj] = pv
	b.fromParent[po] = orig
	parent.remoteHome[po] = sub
	return pv
}

// subLiveProxy makes a sub-side live proxy for the parent session's
// object orig (origObj), the counterpart of parentLiveProxy.
func (b *frameBridge) subLiveProxy(orig jswani.Value, origObj *jswani.Object) jswani.Value {
	parent, sub := b.parent, b.sub
	traps := &jswani.ProxyTrapConfig{
		Get: func(_ *jswani.Object, prop string, _ jswani.Value) jswani.Value {
			var res jswani.Value
			b.into(parent, func() { res = origObj.Get(prop) })
			return b.toSubValue(res)
		},
		Set: func(_ *jswani.Object, prop string, value jswani.Value, _ jswani.Value) bool {
			b.into(parent, func() { _ = origObj.Set(prop, b.toParentValue(value)) })
			return true
		},
		Has: func(_ *jswani.Object, prop string) bool {
			has := false
			b.into(parent, func() {
				res := origObj.Get(prop)
				has = !res.IsZero() && !jswani.IsUndefined(res)
			})
			return has
		},
		DeleteProperty: func(_ *jswani.Object, prop string) bool {
			b.into(parent, func() { _ = origObj.Delete(prop) })
			return true
		},
	}
	sv := sub.vm.ToValue(sub.vm.NewProxy(sub.vm.NewObject(), traps))
	so := mustObject(sv)
	b.toSub[origObj] = sv
	b.fromSub[so] = orig
	sub.remoteHome[so] = parent
	return sv
}

// docStandinValue returns the parent-side stand-in for the
// sub-session's document, making it on first use: a document object of
// the parent's binding over the sub-session's tree, whose activity
// follows the sub-session (translatedDocs) and whose defaultView is the
// frame's window.
func (b *frameBridge) docStandinValue() jswani.Value {
	if b.docStandin != nil {
		return b.docStandin.Val()
	}
	parent, sub := b.parent, b.sub
	root := sub.b.root
	if root == nil {
		root = b.fr.subRoot
	}
	standin := parent.b.newDocument(root, sub.doc)
	parent.translatedDocs[standin] = sub
	_ = standin.Set("defaultView", b.fr.win.Val())
	b.docStandin = standin
	b.toParent[sub.b.doc] = standin.Val()
	return standin.Val()
}

// ensureParentProxy returns the proxy for the parent's global object
// that the sub-session's window.parent / window.top hold, making it on
// first use. postMessage keeps its message-delivery behavior
// (parentPostMessage); window / self / globalThis name the proxy
// itself; every other property is read from, written to or deleted on
// the parent's global object.
func (b *frameBridge) ensureParentProxy(sourceWin jswani.Value) jswani.Value {
	if !b.parentProxy.IsZero() {
		return b.parentProxy
	}
	parent, sub := b.parent, b.sub
	postMessage := sub.parentPostMessage(parent, sourceWin)
	var self jswani.Value
	traps := &jswani.ProxyTrapConfig{
		Get: func(_ *jswani.Object, prop string, _ jswani.Value) jswani.Value {
			switch prop {
			case "postMessage":
				return postMessage
			case "window", "self", "globalThis":
				return self
			}
			var res jswani.Value
			b.into(parent, func() { res = parent.vm.GlobalObject().Get(prop) })
			if res.IsZero() {
				return jswani.Undefined()
			}
			return b.toSubValue(res)
		},
		Set: func(_ *jswani.Object, prop string, value jswani.Value, _ jswani.Value) bool {
			b.into(parent, func() { _ = parent.vm.GlobalObject().Set(prop, b.toParentValue(value)) })
			return true
		},
		Has: func(_ *jswani.Object, prop string) bool {
			has := false
			b.into(parent, func() {
				res := parent.vm.GlobalObject().Get(prop)
				has = !res.IsZero() && !jswani.IsUndefined(res)
			})
			return has
		},
		DeleteProperty: func(_ *jswani.Object, prop string) bool {
			b.into(parent, func() { _ = parent.vm.GlobalObject().Delete(prop) })
			return true
		},
	}
	self = sub.vm.ToValue(sub.vm.NewProxy(sub.vm.NewObject(), traps))
	so := mustObject(self)
	b.fromSub[so] = parent.vm.GlobalObject().Val()
	sub.remoteHome[so] = parent
	b.parentProxy = self
	return self
}

// foreignProtoFor is the docBinding.foreignProto hook: a node of
// another session's tree (one the bridge handed over, one under a
// translated document, or one under a sub-session's root) gets the
// generic Element prototype instead of this runtime's tag-specific
// one, as a node from another realm would not match this realm's
// interfaces.
func (s *jswaniSession) foreignProtoFor(n *dom.Node) (*jswani.Object, bool) {
	elementProto := s.b.ifaces.element
	if s.foreignNodes[n] {
		return elementProto, true
	}
	if d := s.b.createdDoc[n]; d != nil && s.translatedDocs[d] != nil {
		return elementProto, true
	}
	if sub := s.foreignRoots[dom.RootOf(n)]; sub != nil && sub != s {
		return elementProto, true
	}
	return nil, false
}
