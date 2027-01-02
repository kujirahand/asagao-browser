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
	// globalProxy is the parent-side proxy for the sub-session's global
	// object that the frame's window takes as its prototype (made on
	// first use, Issue #881).
	globalProxy jswani.Value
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
	n, st, kind := classifyBridgeValue(parent.vm, sub.b, v, o)
	switch kind {
	case bridgeNode:
		parent.foreignNodes[n] = true
		return parent.b.wrap(n)
	case bridgeEvent:
		ev, pst := parent.newEvent(nil, st.typ, st.bubbles, st.cancelable, nil, nil)
		pst.composed = st.composed
		// The copy is cached both ways, so the event crossing back
		// unwraps to the original (Issue #881).
		b.toParent[o] = ev.Val()
		b.fromParent[ev] = v
		return ev.Val()
	}
	if ev, ok := errorCopy(sub, parent, o); ok {
		// Cached both ways like an event (see errorCopy).
		b.toParent[o] = ev
		b.fromParent[mustObject(ev)] = v
		return ev
	}
	switch kind {
	case bridgeConstructor:
		ctor, _ := jswani.AssertConstructor(v)
		fn, _ := jswani.AssertFunction(v)
		return b.parentConstructor(v, o, fn, ctor)
	case bridgeFunction:
		fn, _ := jswani.AssertFunction(v)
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
	n, st, kind := classifyBridgeValue(sub.vm, parent.b, v, o)
	switch kind {
	case bridgeNode:
		return sub.b.wrap(n)
	case bridgeEvent:
		ev, sst := sub.newEvent(nil, st.typ, st.bubbles, st.cancelable, nil, nil)
		sst.composed = st.composed
		// Cached both ways like in toParentValue (Issue #881).
		b.toSub[o] = ev.Val()
		b.fromSub[ev] = v
		return ev.Val()
	}
	if ev, ok := errorCopy(parent, sub, o); ok {
		// Cached both ways like in toParentValue.
		b.toSub[o] = ev
		b.fromSub[mustObject(ev)] = v
		return ev
	}
	switch kind {
	case bridgeConstructor:
		ctor, _ := jswani.AssertConstructor(v)
		fn, _ := jswani.AssertFunction(v)
		return b.subConstructor(v, o, fn, ctor)
	case bridgeFunction:
		fn, _ := jswani.AssertFunction(v)
		return b.subCallable(v, fn)
	}
	// Plain objects are live proxies as well (see toParentValue).
	return b.subLiveProxy(v, o)
}

// bridgeKind classifies a value crossing the bridge.
type bridgeKind int

const (
	bridgeOther bridgeKind = iota
	bridgeNode
	bridgeEvent
	bridgeConstructor
	bridgeFunction
)

// classifyBridgeValue runs the classification probes for v (o) of the
// sending side (from) inside vm's Try. A probe that throws, as on a
// revoked Proxy, makes the value bridgeOther: passing it across is
// harmless and only using it throws, as in browsers (Issue #881).
func classifyBridgeValue(vm *jswani.Runtime, from *docBinding, v jswani.Value, o *jswani.Object) (*dom.Node, *eventState, bridgeKind) {
	var n *dom.Node
	var st *eventState
	kind := bridgeOther
	ex := vm.Try(func() {
		if n = from.nodeOf(v); n != nil {
			kind = bridgeNode
			return
		}
		if st = eventStateOf(o); st != nil {
			kind = bridgeEvent
			return
		}
		if _, ok := jswani.AssertConstructor(v); ok {
			kind = bridgeConstructor
			return
		}
		if _, ok := jswani.AssertFunction(v); ok {
			kind = bridgeFunction
		}
	})
	if ex != nil {
		return nil, nil, bridgeOther
	}
	return n, st, kind
}

// errorCtorNames are the ECMAScript error constructors' global names.
var errorCtorNames = map[string]bool{
	"Error": true, "EvalError": true, "RangeError": true,
	"ReferenceError": true, "SyntaxError": true, "TypeError": true,
	"URIError": true, "AggregateError": true,
}

// isErrorOfRealm reports whether o's prototype chain passes through
// home's DOMException.prototype or home's Error.prototype (looked up on
// home's global object on each call).
func isErrorOfRealm(home *jswaniSession, o *jswani.Object) (isDOMException bool, isError bool) {
	g := home.vm.GlobalObject()
	protoOf := func(name string) *jswani.Object {
		c, ok := g.Get(name).AsObject()
		if !ok || c == nil {
			return nil
		}
		p, ok := c.Get("prototype").AsObject()
		if !ok {
			return nil
		}
		return p
	}
	errProto, domProto := protoOf("Error"), protoOf("DOMException")
	if errProto == nil && domProto == nil {
		return false, false
	}
	for p := o.Prototype(); p != nil; p = p.Prototype() {
		if domProto != nil && p == domProto {
			return true, false
		}
		if errProto != nil && p == errProto {
			isError = true
		}
	}
	return false, isError
}

// errorCopy builds, in the receiving realm to, a copy of the sending
// realm from's error object o (Issue #881). Errors are copied, not
// proxied: the receiving realm's tests and handlers compare an error's
// constructor against the receiving realm's error constructors (which
// the frame window presents, see globalProxyValue), and the callers
// cache the copy both ways so crossing back returns the original. ok is
// false when o is not an error of from's realm.
func errorCopy(from, to *jswaniSession, o *jswani.Object) (v jswani.Value, ok bool) {
	var isDOM, isErr bool
	var name, msg string
	if ex := to.vm.Try(func() {
		isDOM, isErr = isErrorOfRealm(from, o)
		if !isDOM && !isErr {
			return
		}
		if nv := o.Get("name"); !nv.IsZero() && !jswani.IsUndefined(nv) {
			name = nv.String()
		}
		if mv := o.Get("message"); !mv.IsZero() && !jswani.IsUndefined(mv) {
			msg = mv.String()
		}
	}); ex != nil || (!isDOM && !isErr) {
		return jswani.Value{}, false
	}
	if isDOM {
		return to.domException(name, msg), true
	}
	ctorName := name
	if !errorCtorNames[ctorName] {
		ctorName = "Error"
	}
	var copyObj *jswani.Object
	_ = to.vm.Try(func() {
		ctor, ok := jswani.AssertConstructor(to.vm.GlobalObject().Get(ctorName))
		if !ok {
			return
		}
		args := []jswani.Value{to.vm.ToValue(msg)}
		if ctorName == "AggregateError" {
			// AggregateError takes (errors, message).
			args = []jswani.Value{to.vm.NewArray().Val(), to.vm.ToValue(msg)}
		}
		if out, err := ctor(nil, args...); err == nil {
			copyObj = out
		}
	})
	if copyObj == nil {
		copyObj = to.vm.NewGoError(errors.New(msg))
	}
	_ = to.vm.Try(func() {
		if cur := copyObj.Get("name"); cur.IsZero() || cur.String() != name {
			if name != "" {
				_ = copyObj.Set("name", name)
			}
		}
	})
	return copyObj.Val(), true
}

// parentCallable makes a parent-side function that calls the
// sub-session's function fnVal (fn) in the sub-session's runtime.
func (b *frameBridge) parentCallable(fnVal jswani.Value, fn jswani.Callable) jswani.Value {
	parent, sub := b.parent, b.sub
	callable := parent.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		return b.callInSub(fn, call.This, call.Arguments)
	})
	co := mustObject(callable)
	fo := mustObject(fnVal)
	b.toParent[fo] = callable
	b.fromParent[co] = fnVal
	parent.remoteHome[co] = homeVia(sub, fo, sub)
	return callable
}

// subCallable makes a sub-side function that calls the parent
// session's function fnVal (fn) in the parent's runtime.
func (b *frameBridge) subCallable(fnVal jswani.Value, fn jswani.Callable) jswani.Value {
	parent, sub := b.parent, b.sub
	callable := sub.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		return b.callInParent(fn, call.This, call.Arguments)
	})
	co := mustObject(callable)
	fo := mustObject(fnVal)
	b.toSub[fo] = callable
	b.fromSub[co] = fnVal
	sub.remoteHome[co] = homeVia(parent, fo, parent)
	return callable
}

// homeVia is the home recorded for a value the bridge makes from
// source object o of session src (Issue #881): o's own home in src when
// it has one (a value src itself got from a third session), else the
// direct other session, so the home chain survives multi-hop
// crossings.
func homeVia(src *jswaniSession, o *jswani.Object, direct *jswaniSession) *jswaniSession {
	if h := src.remoteHome[o]; h != nil {
		return h
	}
	return direct
}

// callInSub calls the sub-session's function fn in the sub-session's
// runtime for parent-side code, translating this, the arguments, the
// result and a thrown value (Issue #881).
func (b *frameBridge) callInSub(fn jswani.Callable, this jswani.Value, args []jswani.Value) jswani.Value {
	if fn == nil {
		panic(b.parent.vm.NewTypeError("bridged value is not a function"))
	}
	var res jswani.Value
	var f crossFault
	sArgs := make([]jswani.Value, len(args))
	b.intoSub(func() {
		f.guard(func() {
			sThis := b.toSubValue(this)
			for i, a := range args {
				sArgs[i] = b.toSubValue(a)
			}
			out, err := fn(sThis, sArgs...)
			if err != nil {
				f.setErr(err)
				return
			}
			res = out
		})
	})
	b.syncEventArgs(args, sArgs, b.toParentValue)
	f.raise(b.parent.vm, b.toParentValue)
	if res.IsZero() {
		return jswani.Undefined()
	}
	return b.toParentValue(res)
}

// callInParent calls the parent session's function fn in the parent's
// runtime for sub-side code (the counterpart of callInSub).
func (b *frameBridge) callInParent(fn jswani.Callable, this jswani.Value, args []jswani.Value) jswani.Value {
	if fn == nil {
		panic(b.sub.vm.NewTypeError("bridged value is not a function"))
	}
	var res jswani.Value
	var f crossFault
	pArgs := make([]jswani.Value, len(args))
	b.into(b.parent, func() {
		f.guard(func() {
			pThis := b.toParentValue(this)
			for i, a := range args {
				pArgs[i] = b.toParentValue(a)
			}
			out, err := fn(pThis, pArgs...)
			if err != nil {
				f.setErr(err)
				return
			}
			res = out
		})
	})
	b.syncEventArgs(args, pArgs, b.toSubValue)
	f.raise(b.sub.vm, b.toSubValue)
	if res.IsZero() {
		return jswani.Undefined()
	}
	return b.toSubValue(res)
}

// crossFault records a failure on the source side of a bridged call or
// trap (Issue #881): a thrown JS value (re-thrown in the caller's
// runtime after translation, so exception identity survives the
// crossing), an interrupt (passed through untranslated) or a plain Go
// error (re-thrown as a GoError with its text).
type crossFault struct {
	thrown    jswani.Value
	interrupt *jswani.InterruptedError
	text      string
}

// setErr records an error returned by a source-side call.
func (f *crossFault) setErr(err error) {
	var ie *jswani.InterruptedError
	if errors.As(err, &ie) {
		f.interrupt = ie
		return
	}
	var ex *jswani.Exception
	if errors.As(err, &ex) && !ex.Value().IsZero() {
		f.thrown = ex.Value()
		return
	}
	f.text = err.Error()
}

// guard runs fn and records a panic raised in it.
func (f *crossFault) guard(fn func()) {
	defer func() {
		if r := recover(); r != nil {
			switch x := r.(type) {
			case error:
				f.setErr(x)
			case jswani.Value:
				f.thrown = x
			case *jswani.Object:
				f.thrown = x.Val()
			default:
				f.text = fmt.Sprint(r)
			}
		}
	}()
	fn()
}

// raise re-raises a recorded failure in the caller's runtime vm; back
// translates a thrown value into that runtime. It does nothing when no
// failure was recorded.
func (f *crossFault) raise(vm *jswani.Runtime, back func(jswani.Value) jswani.Value) {
	switch {
	case f.interrupt != nil:
		panic(f.interrupt)
	case !f.thrown.IsZero():
		panic(back(f.thrown))
	case f.text != "":
		panic(vm.NewGoError(errors.New(f.text)))
	}
}

// parentConstructor makes a parent-side forwarding constructor for the
// sub-session's constructor fnVal (fnObj), so it can be both called and
// used with new (Issue #881). It is a native constructor rather than a
// Proxy: a jswani proxy is only constructable when its target is a
// constructor, and jswani's proxy does not override hasInstance, so
// instanceof against a proxy panics. The native value is callable and
// constructable, and instanceof works through its own "prototype",
// which is the translation of the source's. The source's other own
// properties (except length and name) are forwarded as accessors that
// read and write the source function.
//
// jswani passes a nil newTarget to native constructors both for new and
// for a plain call, so the two cannot be told apart and the forwarding
// value always constructs. That matches calling the object-returning
// built-in constructors (Error, Array, Object, RegExp, Function, ...) as
// functions; String, Number, Boolean and Date called as functions across
// the bridge yield wrapper objects instead of primitives (a recorded
// limitation).
func (b *frameBridge) parentConstructor(fnVal jswani.Value, fnObj *jswani.Object, fn jswani.Callable, ctor jswani.Constructor) jswani.Value {
	parent, sub := b.parent, b.sub
	pv := parent.vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		var res *jswani.Object
		var f crossFault
		b.intoSub(func() {
			f.guard(func() {
				sArgs := make([]jswani.Value, len(call.Arguments))
				for i, a := range call.Arguments {
					sArgs[i] = b.toSubValue(a)
				}
				out, err := ctor(nil, sArgs...)
				if err != nil {
					f.setErr(err)
					return
				}
				res = out
			})
		})
		f.raise(parent.vm, b.toParentValue)
		if res != nil {
			if o, ok := b.toParentValue(res.Val()).AsObject(); ok && o != nil {
				return o
			}
		}
		panic(parent.vm.NewTypeError("bridged constructor did not return an object"))
	})
	po := mustObject(pv)
	var proto jswani.Value
	var names []string
	var pf crossFault
	b.intoSub(func() {
		pf.guard(func() {
			proto = fnObj.Get("prototype")
			names = fnObj.GetOwnPropertyNames()
		})
	})
	pf.raise(parent.vm, b.toParentValue)
	_ = po.Set("prototype", b.toParentValue(proto))
	for _, name := range names {
		if name == "prototype" || name == "length" || name == "name" {
			continue
		}
		getter := parent.vm.ToValue(func() jswani.Value {
			var v jswani.Value
			var f crossFault
			b.intoSub(func() { f.guard(func() { v = fnObj.Get(name) }) })
			f.raise(parent.vm, b.toParentValue)
			if v.IsZero() {
				return jswani.Undefined()
			}
			return b.toParentValue(v)
		})
		setter := parent.vm.ToValue(func(v jswani.Value) {
			var f crossFault
			b.intoSub(func() {
				f.guard(func() {
					if err := fnObj.Set(name, b.toSubValue(v)); err != nil {
						f.setErr(err)
					}
				})
			})
			f.raise(parent.vm, b.toParentValue)
		})
		po.DefineAccessorProperty(name, getter, setter, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
	b.toParent[fnObj] = pv
	b.fromParent[po] = fnVal
	parent.remoteHome[po] = homeVia(sub, fnObj, sub)
	return pv
}

// subConstructor makes a sub-side forwarding constructor for the parent
// session's constructor fnVal (fnObj), the counterpart of
// parentConstructor (a native constructor for the same reasons: a
// jswani proxy over a non-constructor target is not constructable, and
// instanceof against a proxy panics). Like parentConstructor it always
// constructs, because jswani passes a nil newTarget to native
// constructors on both the new and the plain-call path.
func (b *frameBridge) subConstructor(fnVal jswani.Value, fnObj *jswani.Object, fn jswani.Callable, ctor jswani.Constructor) jswani.Value {
	parent, sub := b.parent, b.sub
	sv := sub.vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		var res *jswani.Object
		var f crossFault
		b.into(parent, func() {
			f.guard(func() {
				pArgs := make([]jswani.Value, len(call.Arguments))
				for i, a := range call.Arguments {
					pArgs[i] = b.toParentValue(a)
				}
				out, err := ctor(nil, pArgs...)
				if err != nil {
					f.setErr(err)
					return
				}
				res = out
			})
		})
		f.raise(sub.vm, b.toSubValue)
		if res != nil {
			if o, ok := b.toSubValue(res.Val()).AsObject(); ok && o != nil {
				return o
			}
		}
		panic(sub.vm.NewTypeError("bridged constructor did not return an object"))
	})
	so := mustObject(sv)
	var proto jswani.Value
	var names []string
	var pf crossFault
	b.into(parent, func() {
		pf.guard(func() {
			proto = fnObj.Get("prototype")
			names = fnObj.GetOwnPropertyNames()
		})
	})
	pf.raise(sub.vm, b.toSubValue)
	_ = so.Set("prototype", b.toSubValue(proto))
	for _, name := range names {
		if name == "prototype" || name == "length" || name == "name" {
			continue
		}
		getter := sub.vm.ToValue(func() jswani.Value {
			var v jswani.Value
			var f crossFault
			b.into(parent, func() { f.guard(func() { v = fnObj.Get(name) }) })
			f.raise(sub.vm, b.toSubValue)
			if v.IsZero() {
				return jswani.Undefined()
			}
			return b.toSubValue(v)
		})
		setter := sub.vm.ToValue(func(v jswani.Value) {
			var f crossFault
			b.into(parent, func() {
				f.guard(func() {
					if err := fnObj.Set(name, b.toParentValue(v)); err != nil {
						f.setErr(err)
					}
				})
			})
			f.raise(sub.vm, b.toSubValue)
		})
		so.DefineAccessorProperty(name, getter, setter, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
	b.toSub[fnObj] = sv
	b.fromSub[so] = fnVal
	sub.remoteHome[so] = homeVia(parent, fnObj, parent)
	return sv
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
	traps := b.parentObjectTraps(origObj)
	pv := parent.vm.ToValue(parent.vm.NewProxy(parent.vm.NewObject(), traps))
	po := mustObject(pv)
	b.toParent[origObj] = pv
	b.fromParent[po] = orig
	parent.remoteHome[po] = homeVia(sub, origObj, sub)
	return pv
}

// subLiveProxy makes a sub-side live proxy for the parent session's
// object orig (origObj), the counterpart of parentLiveProxy.
func (b *frameBridge) subLiveProxy(orig jswani.Value, origObj *jswani.Object) jswani.Value {
	parent, sub := b.parent, b.sub
	traps := b.subObjectTraps(origObj)
	sv := sub.vm.ToValue(sub.vm.NewProxy(sub.vm.NewObject(), traps))
	so := mustObject(sv)
	b.toSub[origObj] = sv
	b.fromSub[so] = orig
	sub.remoteHome[so] = homeVia(parent, origObj, parent)
	return sv
}

// parentObjectTraps returns the parent-side proxy traps forwarding to
// the sub-session's object origObj. A value thrown on the sub side is
// translated and re-thrown in the parent's runtime, and the prototype
// is the translation of origObj's (Issue #881).
func (b *frameBridge) parentObjectTraps(origObj *jswani.Object) *jswani.ProxyTrapConfig {
	vm := b.parent.vm
	return &jswani.ProxyTrapConfig{
		Get: func(_ *jswani.Object, prop string, _ jswani.Value) jswani.Value {
			var res jswani.Value
			var f crossFault
			b.intoSub(func() { f.guard(func() { res = origObj.Get(prop) }) })
			f.raise(vm, b.toParentValue)
			return b.toParentValue(res)
		},
		Set: func(_ *jswani.Object, prop string, value jswani.Value, _ jswani.Value) bool {
			var f crossFault
			b.intoSub(func() { f.guard(func() { _ = origObj.Set(prop, b.toSubValue(value)) }) })
			f.raise(vm, b.toParentValue)
			return true
		},
		Has: func(_ *jswani.Object, prop string) bool {
			has := false
			var f crossFault
			b.intoSub(func() {
				f.guard(func() {
					res := origObj.Get(prop)
					has = !res.IsZero() && !jswani.IsUndefined(res)
				})
			})
			f.raise(vm, b.toParentValue)
			return has
		},
		DeleteProperty: func(_ *jswani.Object, prop string) bool {
			var f crossFault
			b.intoSub(func() { f.guard(func() { _ = origObj.Delete(prop) }) })
			f.raise(vm, b.toParentValue)
			return true
		},
		GetPrototypeOf: func(target *jswani.Object) *jswani.Object {
			var proto *jswani.Object
			var f crossFault
			b.intoSub(func() { f.guard(func() { proto = origObj.Prototype() }) })
			f.raise(vm, b.toParentValue)
			if proto != nil {
				if po, ok := b.toParentValue(proto.Val()).AsObject(); ok && po != nil {
					return po
				}
			}
			return target.Prototype()
		},
	}
}

// subObjectTraps returns the sub-side proxy traps forwarding to the
// parent session's object origObj, the counterpart of
// parentObjectTraps.
func (b *frameBridge) subObjectTraps(origObj *jswani.Object) *jswani.ProxyTrapConfig {
	parent, vm := b.parent, b.sub.vm
	return &jswani.ProxyTrapConfig{
		Get: func(_ *jswani.Object, prop string, _ jswani.Value) jswani.Value {
			var res jswani.Value
			var f crossFault
			b.into(parent, func() { f.guard(func() { res = origObj.Get(prop) }) })
			f.raise(vm, b.toSubValue)
			return b.toSubValue(res)
		},
		Set: func(_ *jswani.Object, prop string, value jswani.Value, _ jswani.Value) bool {
			var f crossFault
			b.into(parent, func() { f.guard(func() { _ = origObj.Set(prop, b.toParentValue(value)) }) })
			f.raise(vm, b.toSubValue)
			return true
		},
		Has: func(_ *jswani.Object, prop string) bool {
			has := false
			var f crossFault
			b.into(parent, func() {
				f.guard(func() {
					res := origObj.Get(prop)
					has = !res.IsZero() && !jswani.IsUndefined(res)
				})
			})
			f.raise(vm, b.toSubValue)
			return has
		},
		DeleteProperty: func(_ *jswani.Object, prop string) bool {
			var f crossFault
			b.into(parent, func() { f.guard(func() { _ = origObj.Delete(prop) }) })
			f.raise(vm, b.toSubValue)
			return true
		},
		GetPrototypeOf: func(target *jswani.Object) *jswani.Object {
			var proto *jswani.Object
			var f crossFault
			b.into(parent, func() { f.guard(func() { proto = origObj.Prototype() }) })
			f.raise(vm, b.toSubValue)
			if proto != nil {
				if so, ok := b.toSubValue(proto.Val()).AsObject(); ok && so != nil {
					return so
				}
			}
			return target.Prototype()
		},
	}
}

// globalProxyValue returns a parent-side proxy for the sub-session's
// global object, making it on first use. The frame's window takes it
// as its prototype, so names the frame document defines show through
// on the parent's view of that window (Issue #881). It is not cached as
// a translation (the global itself translates to the frame's window).
func (b *frameBridge) globalProxyValue() jswani.Value {
	if !b.globalProxy.IsZero() {
		return b.globalProxy
	}
	parent, sub := b.parent, b.sub
	vm := parent.vm
	traps := &jswani.ProxyTrapConfig{
		Get: func(_ *jswani.Object, prop string, _ jswani.Value) jswani.Value {
			var res jswani.Value
			var f crossFault
			b.intoSub(func() { f.guard(func() { res = sub.vm.GlobalObject().Get(prop) }) })
			f.raise(vm, b.toParentValue)
			// Platform (DOM/WebIDL) interface constructors resolve to
			// this session's own: node wrappers this session makes for
			// the frame's nodes carry this session's prototypes
			// (foreignProtoFor), so `el instanceof w.Element` must see
			// the same constructor. Language built-ins (Error, Object,
			// Proxy, ...) and globals the frame's scripts define stay
			// the frame realm's own, translated values.
			if pv := vm.GlobalObject().Get(prop); !pv.IsZero() {
				// Error constructors (the ECMAScript ones and
				// DOMException) resolve to this session's own too: this
				// session's binding throws its own realm's errors for
				// operations on frame documents (the standin model), so
				// the frame window must present this realm's error
				// constructors for thrown-error identity checks to agree.
				// Error values arriving from the frame realm are
				// re-created in this realm by the bridge (errorCopy), so
				// constructor identity stays consistent on both sides.
				if errorCtorNames[prop] || prop == "DOMException" {
					if _, ok := jswani.AssertFunction(pv); ok {
						return pv
					}
				}
				if pobj, ok := pv.AsObject(); ok {
					if proto, ok := pobj.Get("prototype").AsObject(); ok && parent.platformProtos()[proto] {
						return pv
					}
				}
			}
			return b.toParentValue(res)
		},
		Set: func(_ *jswani.Object, prop string, value jswani.Value, _ jswani.Value) bool {
			var f crossFault
			b.intoSub(func() { f.guard(func() { _ = sub.vm.GlobalObject().Set(prop, b.toSubValue(value)) }) })
			f.raise(vm, b.toParentValue)
			return true
		},
		Has: func(_ *jswani.Object, prop string) bool {
			has := false
			var f crossFault
			b.intoSub(func() {
				f.guard(func() {
					res := sub.vm.GlobalObject().Get(prop)
					has = !res.IsZero() && !jswani.IsUndefined(res)
				})
			})
			f.raise(vm, b.toParentValue)
			return has
		},
		DeleteProperty: func(_ *jswani.Object, prop string) bool {
			var f crossFault
			b.intoSub(func() { f.guard(func() { _ = sub.vm.GlobalObject().Delete(prop) }) })
			f.raise(vm, b.toParentValue)
			return true
		},
	}
	gv := vm.ToValue(vm.NewProxy(vm.NewObject(), traps))
	parent.remoteHome[mustObject(gv)] = sub
	b.globalProxy = gv
	return gv
}

// platformProtos returns this session's platform interface prototypes
// (the DOM interfaces and the event interfaces), built on first use.
// globalProxyValue uses it to tell platform constructors apart from
// language built-ins.
func (s *jswaniSession) platformProtos() map[*jswani.Object]bool {
	if s.platformProtoSet != nil {
		return s.platformProtoSet
	}
	set := map[*jswani.Object]bool{}
	add := func(protos ...*jswani.Object) {
		for _, p := range protos {
			if p != nil {
				set[p] = true
			}
		}
	}
	if s.b != nil && s.b.ifaces != nil {
		ifc := s.b.ifaces
		add(ifc.eventTarget, ifc.node, ifc.documentFragment, ifc.shadowRoot, ifc.text,
			ifc.cdataSection, ifc.processingInstr, ifc.comment, ifc.documentType,
			ifc.element, ifc.htmlElem, ifc.htmlUnknown, ifc.svgElem, ifc.mathElem,
			ifc.document, ifc.documentBase, ifc.xmlDocument, ifc.nodeList,
			ifc.htmlCollection, ifc.htmlFormControls, ifc.attr, ifc.namedNodeMap)
		for _, p := range ifc.byTag {
			add(p)
		}
	}
	if ep := s.evProtos; ep != nil {
		add(ep.event, ep.custom, ep.ui, ep.mouse, ep.keyboard, ep.focus,
			ep.input, ep.wheel, ep.composition, ep.animation, ep.transition,
			ep.error)
	}
	s.platformProtoSet = set
	return set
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
	parent.defineFrameDocURL(standin, b.fr)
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
