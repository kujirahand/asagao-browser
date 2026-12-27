//go:build asagao_js

package scripting

import (
	"math"
	"net/url"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

// Script-visible events (Issue #286): the Event / CustomEvent /
// UIEvent / MouseEvent / KeyboardEvent / FocusEvent / InputEvent
// constructors, dispatchEvent on elements, document and window,
// element.click(), and focus tracking (element.focus() / blur() and
// document.activeElement). Before this change scripts could only
// receive the events the host chose to fire (click, submit, ...)
// as plain objects with no detail properties.
//
// Event objects are plain jswani objects whose mutable dispatch state
// (defaultPrevented, the stop flags, whether a dispatch is running)
// lives in eventState, stored on the object itself under a private
// symbol so the state is collected with the object (a session map
// would retain every event ever created). Host events are created
// with newEvent; script events with the constructors installed by
// installEvents. Both go through dispatchEventInternal, which runs
// the capture, target and bubble phases over the listener table.

// eventStateSym keys the eventState of an event object. The symbol
// is never exposed to scripts, so the state stays private.
var eventStateSym = jswani.NewSymbol("asagao.eventState")

// eventStateOf returns the dispatch state stored on an event
// object, or nil when o is not an event created here. The symbol
// lookup also finds a state inherited through the prototype chain,
// so the state counts only when o is the event it was created for:
// an Object.create(event) is not an event, and using it as a
// receiver or a dispatchEvent argument must not reach (and rewrite)
// the real event's state (Issue #959).
func eventStateOf(o *jswani.Object) *eventState {
	if o == nil {
		return nil
	}
	if v := o.GetSymbol(eventStateSym); !v.IsZero() {
		if st, ok := v.Export().(*eventState); ok && st.owner == o {
			return st
		}
	}
	return nil
}

type eventState struct {
	// owner is the event object the state was created for (newEvent);
	// eventStateOf matches it against the object asked about (Issue
	// #959).
	owner       *jswani.Object
	typ         string
	bubbles     bool
	cancelable  bool
	trusted     bool
	prevented   bool
	stop        bool
	stopImm     bool
	dispatching bool
	// inPassive is true while a passive listener runs, which makes
	// preventDefault a no-op.
	inPassive bool
	// mouse is true for an event created as a MouseEvent (its
	// constructor, createEvent("MouseEvents"), element.click()):
	// only such click events have activation behavior (Issue #881).
	mouse bool
	// mouseBrand is true for an event created as a MouseEvent or one
	// of its subinterfaces (WheelEvent, DragEvent via createEvent,
	// script subclasses): the Web IDL brand that initMouseEvent
	// checks. Unlike mouse it covers the subinterfaces, and it is
	// fixed at creation from the interface prototype newEvent is
	// given, because a brand is internal state of the platform object,
	// not its live prototype: Object.setPrototypeOf neither grants nor
	// removes it (Issue #959).
	mouseBrand bool
	// initialized is the DOM initialized flag: events from the
	// constructors and the host start out initialized, while a
	// createEvent event stays uninitialized until an init*Event
	// call, and dispatchEvent rejects it until then (Issue #881).
	initialized bool
	// composed is the EventInit composed member: a composed event
	// propagates out of a shadow tree to its host (Issue #881).
	composed bool
	// formFired is true for a submit or reset event the user agent
	// fires at a form element as part of form submission or
	// resetting: such an event does not invoke listeners on any
	// other form element in its propagation path (Issue #881).
	formFired bool
	// mouseCoords is true for an event built with the MouseEvent
	// coordinate members (offsetX among them): its offsetX / offsetY
	// are recomputed against the target's box at dispatch time
	// (adjustMouseOffsets, Issue #881).
	mouseCoords bool
	// target, current and phase back the read-only accessors of
	// the same names on the event object; dispatchEventInternal
	// updates them as dispatch proceeds.
	target  jswani.Value
	current jswani.Value
	phase   int
	// related backs the read-only relatedTarget accessor of the
	// event interfaces that have the member (MouseEvent, FocusEvent
	// and their kin; null by default). It is internal state like
	// target, so a script cannot rewrite it and a frozen event still
	// sees the per-item retargeted value during dispatch (Issue #959).
	related jswani.Value
	// targetNode, currentNode and pathItems are the node side of a
	// dispatch in progress (nil otherwise): the dispatch target, the
	// node whose listeners run, and the event path of the DOM
	// dispatch algorithm. They back the per-item shadow-adjusted
	// target / relatedTarget and composedPath() (Issue #959).
	targetNode  *dom.Node
	currentNode *dom.Node
	pathItems   []eventPathItem
	// pathOverride is composedPath() of a dispatch at a standalone
	// EventTarget, which has no node path; nil when unused.
	pathOverride []jswani.Value
	// timeStamp backs the Event.prototype.timeStamp getter (Issue #881).
	timeStamp float64
}

// eventProtos holds the prototypes of the event interfaces, chained
// Event <- UIEvent <- {MouseEvent, KeyboardEvent, FocusEvent,
// InputEvent} and Event <- CustomEvent, so instanceof works across
// the family.
type eventProtos struct {
	event, custom, ui, mouse, keyboard, focus, input *jswani.Object
	wheel, composition                               *jswani.Object
	animation, transition, error                     *jswani.Object
}

// newEvent builds one event object of type typ with the given
// prototype (nil for a plain Event) and extra own properties. When
// base is non-nil (a constructor call's this), the event is built
// on it and its prototype is left alone, so a subclass instance
// keeps the subclass prototype.
func (s *jswaniSession) newEvent(base *jswani.Object, typ string, bubbles, cancelable bool, proto *jswani.Object, props map[string]jswani.Value) (*jswani.Object, *eventState) {
	vm := s.vm
	ev := base
	if ev == nil {
		ev = vm.NewObject()
		if proto != nil {
			_ = ev.SetPrototype(proto)
		} else if s.evProtos != nil {
			_ = ev.SetPrototype(s.evProtos.event)
		}
	}
	st := &eventState{owner: ev, typ: typ, bubbles: bubbles, cancelable: cancelable,
		initialized: true, target: jswani.Null(), current: jswani.Null(),
		related: jswani.Null()}
	st.mouse = proto != nil && s.evProtos != nil && proto == s.evProtos.mouse
	// The brand comes from the identity of the interface prototype
	// the caller passes, never from walking a prototype chain (Issue
	// #959): the chain is script-controlled, so walking it would run
	// Proxy getPrototypeOf traps during every event creation (and
	// could loop forever), and re-pointing a subclass prototype at
	// MouseEvent.prototype before construction would forge the brand.
	// Every MouseEvent-family creation passes the MouseEvent or
	// WheelEvent prototype itself: the constructors do so even for a
	// subclass or a Reflect.construct with an unrelated newTarget
	// (base carries the instance's own prototype), as do
	// createEvent("MouseEvents") / ("DragEvent"), element.click() and
	// the host mouse events.
	if s.evProtos != nil && proto != nil {
		st.mouseBrand = proto == s.evProtos.mouse || proto == s.evProtos.wheel
	}
	_, st.mouseCoords = props["offsetX"]
	// HR-Time allows a coarsened time, and browsers do not expose a
	// finer resolution than 5 microseconds through Event.timeStamp
	// (a privacy measure; WPT Event-timestamp-safe-resolution checks
	// exactly that), so the value is floored to a multiple of 5us.
	// perfNowMs is the clock performance.now() uses, so timeStamp
	// still shares its time origin.
	st.timeStamp = math.Floor(s.perfNowMs()/0.005) * 0.005
	_ = ev.DefineDataPropertySymbol(eventStateSym, vm.ToValue(st),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
	// The Event interface members are read-only accessors backed
	// by the event state, as in browsers: a script cannot rewrite
	// an event's type or pretend a dispatch is at another target.
	accessor := func(name string, get func() jswani.Value) {
		_ = ev.DefineAccessorProperty(name, vm.ToValue(get),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	accessor("type", func() jswani.Value { return vm.ToValue(st.typ) })
	accessor("bubbles", func() jswani.Value { return vm.ToValue(st.bubbles) })
	accessor("cancelable", func() jswani.Value { return vm.ToValue(st.cancelable) })
	accessor("isTrusted", func() jswani.Value { return vm.ToValue(st.trusted) })
	accessor("target", func() jswani.Value { return st.target })
	accessor("srcElement", func() jswani.Value { return st.target })
	accessor("currentTarget", func() jswani.Value { return st.current })
	accessor("eventPhase", func() jswani.Value { return vm.ToValue(st.phase) })
	accessor("composed", func() jswani.Value { return vm.ToValue(st.composed) })
	_ = ev.DefineAccessorProperty("defaultPrevented", vm.ToValue(func() bool { return st.prevented }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// The legacy aliases of the DOM spec: cancelBubble reflects the
	// stop propagation flag (which stopImmediatePropagation also
	// sets), and returnValue is the inverse of the canceled flag.
	// Both setters can only raise their flag: assigning false to
	// cancelBubble or true to returnValue does not undo a stop or a
	// cancel, and returnValue cannot cancel a non-cancelable event.
	_ = ev.DefineAccessorProperty("cancelBubble", vm.ToValue(func() bool { return st.stop }),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			if call.Argument(0).ToBoolean() {
				st.stop = true
			}
			return jswani.Undefined()
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = ev.DefineAccessorProperty("returnValue", vm.ToValue(func() bool { return !st.prevented }),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			if !call.Argument(0).ToBoolean() && st.cancelable {
				st.prevented = true
			}
			return jswani.Undefined()
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = ev.Set("preventDefault", func() {
		if st.cancelable && !st.inPassive {
			st.prevented = true
		}
	})
	_ = ev.Set("stopPropagation", func() { st.stop = true })
	_ = ev.Set("stopImmediatePropagation", func() { st.stop = true; st.stopImm = true })
	// composedPath() is the DOM method steps over the stored event
	// path: the invocation targets visible from the current target,
	// where the items inside a closed shadow tree the current target
	// is outside of are hidden by the hidden-subtree-level counting
	// (Issue #959). Outside a dispatch the path is empty.
	_ = ev.Set("composedPath", func() jswani.Value {
		if st.pathOverride != nil {
			vals := make([]interface{}, len(st.pathOverride))
			for i, v := range st.pathOverride {
				vals[i] = v
			}
			return vm.NewArray(vals...).Val()
		}
		if !st.dispatching || len(st.pathItems) == 0 || st.currentNode == nil {
			return vm.NewArray().Val()
		}
		nodes := composedPathNodes(st.pathItems, st.currentNode)
		vals := make([]interface{}, len(nodes))
		for i, n := range nodes {
			vals[i] = s.targetOf(n)
		}
		return vm.NewArray(vals...).Val()
	})
	// relatedTarget, for the interfaces that carry it, moves into the
	// event state behind a read-only accessor like target: dispatch
	// rewrites it per path item and nulls it afterwards, which a
	// plain data property would let a script override or Object.freeze
	// block (Issue #959). Events without the member keep it undefined.
	if rt, ok := props["relatedTarget"]; ok {
		if rt.IsZero() || jswani.IsUndefined(rt) {
			rt = jswani.Null()
		}
		st.related = rt
		accessor("relatedTarget", func() jswani.Value { return st.related })
	}
	for k, v := range props {
		if k == "relatedTarget" {
			continue
		}
		_ = ev.Set(k, v)
	}
	return ev, st
}

// dictBool / dictValue read one key of an event init dictionary.
func dictBool(o *jswani.Object, key string) bool {
	if o == nil {
		return false
	}
	if v := o.Get(key); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		return v.ToBoolean()
	}
	return false
}

func dictFloat(o *jswani.Object, key string) float64 {
	if o == nil {
		return 0
	}
	if v := o.Get(key); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		return v.ToFloat()
	}
	return 0
}

func dictInt(o *jswani.Object, key string) int64 {
	if o == nil {
		return 0
	}
	if v := o.Get(key); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		return v.ToInteger()
	}
	return 0
}

func dictStr(o *jswani.Object, key string) string {
	if o == nil {
		return ""
	}
	if v := o.Get(key); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		return v.String()
	}
	return ""
}

func dictValue(o *jswani.Object, key string) jswani.Value {
	if o == nil {
		return jswani.Value{}
	}
	if v := o.Get(key); !v.IsZero() && !jswani.IsUndefined(v) {
		return v
	}
	return jswani.Value{}
}

// installEvents installs the event constructors as globals.
func (s *jswaniSession) installEvents() {
	vm := s.vm
	p := &eventProtos{}
	s.evProtos = p

	mkProto := func(name string, parent *jswani.Object) *jswani.Object {
		proto := vm.NewObject()
		if parent != nil {
			_ = proto.SetPrototype(parent)
		}
		proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue(name),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Phase constants live on every event prototype, as in browsers.
		for k, v := range map[string]int{"NONE": 0, "CAPTURING_PHASE": 1, "AT_TARGET": 2, "BUBBLING_PHASE": 3} {
			_ = proto.Set(k, v)
		}
		return proto
	}
	mkCtor := func(name string, proto *jswani.Object, build func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState)) {
		ctor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
			if len(call.Arguments) < 1 || jswani.IsUndefined(call.Argument(0)) {
				panic(vm.NewTypeError(name + ": 1 argument required"))
			}
			var dict *jswani.Object
			if len(call.Arguments) > 1 {
				if o, ok := call.Argument(1).AsObject(); ok {
					dict = o
				}
			}
			ev, st := build(call, call.Argument(0).String(), dict)
			if st != nil {
				st.composed = dictBool(dict, "composed")
			}
			return ev
		}).ToObject(vm)
		_ = ctor.Set("prototype", proto)
		_ = proto.Set("constructor", ctor)
		for k, v := range map[string]int{"NONE": 0, "CAPTURING_PHASE": 1, "AT_TARGET": 2, "BUBBLING_PHASE": 3} {
			_ = ctor.Set(k, v)
		}
		_ = vm.Set(name, ctor)
	}
	base := func(dict *jswani.Object) (bubbles, cancelable bool) {
		return dictBool(dict, "bubbles"), dictBool(dict, "cancelable")
	}

	p.event = mkProto("Event", nil)
	// timeStamp is a WebIDL accessor on Event.prototype, so subclass
	// prototypes inherit it and cross-realm reads work (Issue #881).
	_ = p.event.DefineAccessorProperty("timeStamp", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		o, _ := call.This.AsObject()
		st := eventStateOf(o)
		if st == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		return vm.ToValue(st.timeStamp)
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	mkCtor("Event", p.event, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		return s.newEvent(call.This, typ, b, c, p.event, nil)
	})

	p.custom = mkProto("CustomEvent", p.event)
	mkCtor("CustomEvent", p.custom, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		detail := dictValue(dict, "detail")
		if detail.IsZero() {
			detail = jswani.Null()
		}
		return s.newEvent(call.This, typ, b, c, p.custom, map[string]jswani.Value{"detail": detail})
	})

	uiProps := func(dict *jswani.Object) map[string]jswani.Value {
		view := dictValue(dict, "view")
		if view.IsZero() || jswani.IsUndefined(view) {
			view = jswani.Null()
		}
		// WebIDL converts the view member to a Window? object, so a
		// non-null primitive is a TypeError (browsers throw for e.g.
		// {view: 7}). Any object is accepted as-is.
		if !jswani.IsNull(view) {
			if _, ok := view.AsObject(); !ok {
				panic(vm.NewTypeError("view is not a Window object"))
			}
		}
		return map[string]jswani.Value{
			"view":   view,
			"detail": vm.ToValue(dictInt(dict, "detail")),
		}
	}
	p.ui = mkProto("UIEvent", p.event)
	mkCtor("UIEvent", p.ui, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		return s.newEvent(call.This, typ, b, c, p.ui, uiProps(dict))
	})

	mods := func(props map[string]jswani.Value, dict *jswani.Object) {
		ctrl, alt := dictBool(dict, "ctrlKey"), dictBool(dict, "altKey")
		shift, meta := dictBool(dict, "shiftKey"), dictBool(dict, "metaKey")
		props["ctrlKey"], props["altKey"] = vm.ToValue(ctrl), vm.ToValue(alt)
		props["shiftKey"], props["metaKey"] = vm.ToValue(shift), vm.ToValue(meta)
		props["getModifierState"] = modifierStateValue(vm, ctrl, alt, shift, meta)
	}

	// mouseProps builds the MouseEvent members (UIEvent members,
	// coordinates, buttons, relatedTarget and modifier keys) shared
	// by MouseEvent and its subclasses.
	mouseProps := func(dict *jswani.Object) map[string]jswani.Value {
		props := uiProps(dict)
		cx, cy := dictFloat(dict, "clientX"), dictFloat(dict, "clientY")
		props["clientX"], props["clientY"] = vm.ToValue(cx), vm.ToValue(cy)
		props["pageX"], props["pageY"] = vm.ToValue(cx), vm.ToValue(cy)
		props["offsetX"], props["offsetY"] = vm.ToValue(cx), vm.ToValue(cy)
		props["screenX"], props["screenY"] = vm.ToValue(dictFloat(dict, "screenX")), vm.ToValue(dictFloat(dict, "screenY"))
		props["movementX"], props["movementY"] = vm.ToValue(0), vm.ToValue(0)
		props["button"] = vm.ToValue(dictInt(dict, "button"))
		props["buttons"] = vm.ToValue(dictInt(dict, "buttons"))
		rt := dictValue(dict, "relatedTarget")
		if rt.IsZero() {
			rt = jswani.Null()
		}
		props["relatedTarget"] = rt
		mods(props, dict)
		return props
	}
	p.mouse = mkProto("MouseEvent", p.ui)
	mkCtor("MouseEvent", p.mouse, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		return s.newEvent(call.This, typ, b, c, p.mouse, mouseProps(dict))
	})

	p.keyboard = mkProto("KeyboardEvent", p.ui)
	mkCtor("KeyboardEvent", p.keyboard, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		props := uiProps(dict)
		key := dictStr(dict, "key")
		props["key"] = vm.ToValue(key)
		props["code"] = vm.ToValue(dictStr(dict, "code"))
		props["location"] = vm.ToValue(dictInt(dict, "location"))
		props["repeat"] = vm.ToValue(dictBool(dict, "repeat"))
		props["isComposing"] = vm.ToValue(dictBool(dict, "isComposing"))
		// An explicit keyCode / which / charCode in the init
		// dictionary wins over the value derived from the key.
		code := keyCodeOf(key)
		if !dictValue(dict, "keyCode").IsZero() {
			code = int(dictInt(dict, "keyCode"))
		}
		which := code
		if !dictValue(dict, "which").IsZero() {
			which = int(dictInt(dict, "which"))
		}
		props["keyCode"] = vm.ToValue(code)
		props["which"] = vm.ToValue(which)
		props["charCode"] = vm.ToValue(dictInt(dict, "charCode"))
		mods(props, dict)
		return s.newEvent(call.This, typ, b, c, p.keyboard, props)
	})

	p.focus = mkProto("FocusEvent", p.ui)
	mkCtor("FocusEvent", p.focus, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		props := uiProps(dict)
		rt := dictValue(dict, "relatedTarget")
		if rt.IsZero() {
			rt = jswani.Null()
		}
		props["relatedTarget"] = rt
		return s.newEvent(call.This, typ, b, c, p.focus, props)
	})

	// WheelEvent is a MouseEvent subclass (UI Events) whose init
	// dictionary adds the delta members.
	p.wheel = mkProto("WheelEvent", p.mouse)
	mkCtor("WheelEvent", p.wheel, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		props := mouseProps(dict)
		props["deltaX"] = vm.ToValue(dictFloat(dict, "deltaX"))
		props["deltaY"] = vm.ToValue(dictFloat(dict, "deltaY"))
		props["deltaZ"] = vm.ToValue(dictFloat(dict, "deltaZ"))
		props["deltaMode"] = vm.ToValue(dictInt(dict, "deltaMode"))
		return s.newEvent(call.This, typ, b, c, p.wheel, props)
	})

	// CompositionEvent is a UIEvent subclass carrying the composition
	// data string.
	p.composition = mkProto("CompositionEvent", p.ui)
	mkCtor("CompositionEvent", p.composition, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		props := uiProps(dict)
		props["data"] = vm.ToValue(dictStr(dict, "data"))
		return s.newEvent(call.This, typ, b, c, p.composition, props)
	})

	// AnimationEvent / TransitionEvent (Issue #864): UIEvent
	// subclasses carrying the CSS animation / transition init
	// members. Scripts feature-test the constructors and build
	// synthetic animation events with them.
	p.animation = mkProto("AnimationEvent", p.ui)
	mkCtor("AnimationEvent", p.animation, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		props := uiProps(dict)
		props["animationName"] = vm.ToValue(dictStr(dict, "animationName"))
		props["elapsedTime"] = vm.ToValue(dictFloat(dict, "elapsedTime"))
		props["pseudoElement"] = vm.ToValue(dictStr(dict, "pseudoElement"))
		return s.newEvent(call.This, typ, b, c, p.animation, props)
	})

	p.transition = mkProto("TransitionEvent", p.ui)
	mkCtor("TransitionEvent", p.transition, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		props := uiProps(dict)
		props["propertyName"] = vm.ToValue(dictStr(dict, "propertyName"))
		props["elapsedTime"] = vm.ToValue(dictFloat(dict, "elapsedTime"))
		props["pseudoElement"] = vm.ToValue(dictStr(dict, "pseudoElement"))
		return s.newEvent(call.This, typ, b, c, p.transition, props)
	})

	p.input = mkProto("InputEvent", p.ui)
	mkCtor("InputEvent", p.input, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		props := uiProps(dict)
		data := dictValue(dict, "data")
		if data.IsZero() {
			data = jswani.Null()
		}
		props["data"] = data
		props["inputType"] = vm.ToValue(dictStr(dict, "inputType"))
		props["isComposing"] = vm.ToValue(dictBool(dict, "isComposing"))
		props["dataTransfer"] = jswani.Null()
		return s.newEvent(call.This, typ, b, c, p.input, props)
	})

	// ErrorEvent (Issue #881) inherits from Event directly; it is
	// what window.onerror receives in its five-argument form.
	p.error = mkProto("ErrorEvent", p.event)
	mkCtor("ErrorEvent", p.error, func(call jswani.ConstructorCall, typ string, dict *jswani.Object) (*jswani.Object, *eventState) {
		b, c := base(dict)
		errVal := dictValue(dict, "error")
		if errVal.IsZero() {
			errVal = jswani.Null()
		}
		return s.newEvent(call.This, typ, b, c, p.error, map[string]jswani.Value{
			"message":  vm.ToValue(dictStr(dict, "message")),
			"filename": vm.ToValue(dictStr(dict, "filename")),
			"lineno":   vm.ToValue(dictInt(dict, "lineno")),
			"colno":    vm.ToValue(dictInt(dict, "colno")),
			"error":    errVal,
		})
	})

	s.installCreateEvent()
	s.installInitEventMethods()
}

// modifierStateValue builds the getModifierState method of one
// mouse or keyboard event from the modifier flags the event
// itself carries.
func modifierStateValue(vm *jswani.Runtime, ctrl, alt, shift, meta bool) jswani.Value {
	return vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		switch call.Argument(0).String() {
		case "Control":
			return vm.ToValue(ctrl)
		case "Alt":
			return vm.ToValue(alt)
		case "Shift":
			return vm.ToValue(shift)
		case "Meta":
			return vm.ToValue(meta)
		}
		return vm.ToValue(false)
	})
}

// keyCodeOf maps a key value to the legacy keyCode / which numbers
// scripts still read: Enter 13, Escape 27, space 32, arrows 37-40,
// the ASCII code for letters and digits (upper-cased for letters,
// as keyCode reports the character code of the key), and the US
// layout codes 186-222 for punctuation. A raw ASCII fallback for
// punctuation would collide with real keys ('.' is 46, which is
// Delete), so unmapped characters report 0.
func keyCodeOf(key string) int {
	switch key {
	case "Enter":
		return 13
	case "Escape", "Esc":
		return 27
	case " ":
		return 32
	case "Tab":
		return 9
	case "Backspace":
		return 8
	case "Delete":
		return 46
	case "ArrowLeft":
		return 37
	case "ArrowUp":
		return 38
	case "ArrowRight":
		return 39
	case "ArrowDown":
		return 40
	case "Home":
		return 36
	case "End":
		return 35
	case "PageUp":
		return 33
	case "PageDown":
		return 34
	case "Shift":
		return 16
	case "Control":
		return 17
	case "Alt":
		return 18
	case "Meta":
		return 91
	}
	if len(key) == 1 {
		if code, ok := punctKeyCodes[key]; ok {
			return code
		}
		c := strings.ToUpper(key)[0]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return int(c)
		}
		return 0
	}
	return 0
}

// punctKeyCodes holds the legacy keyCode of the punctuation keys
// of a US layout, including the shifted characters of the digit
// and punctuation keys (Shift+1 reports the digit's code, 49).
var punctKeyCodes = map[string]int{
	";": 186, "=": 187, ",": 188, "-": 189, ".": 190, "/": 191,
	"`": 192, "[": 219, "\\": 220, "]": 221, "'": 222,
	"!": 49, "@": 50, "#": 51, "$": 52, "%": 53, "^": 54, "&": 55,
	"*": 56, "(": 57, ")": 48, "_": 189, "+": 187, "{": 219,
	"}": 221, "|": 220, ":": 186, "\"": 222, "<": 188, ">": 190,
	"?": 191, "~": 192,
}

// targetOf maps a node on a dispatch path to its JS object.
func (s *jswaniSession) targetOf(t *dom.Node) jswani.Value {
	if d, ok := s.standinDocs[t]; ok {
		return d.Val()
	}
	// A frame window's listener-table key (Issue #881).
	if v, ok := s.standinWins[t]; ok {
		return v
	}
	switch t {
	case s.winNode:
		return s.vm.GlobalObject().Val()
	case s.docNode:
		return s.b.doc.Val()
	default:
		return s.b.wrap(t)
	}
}

// eventPathItem is one struct of the DOM event path (Issue #959):
// the invocation target, its shadow-adjusted target (meaningful only
// while hasAdjusted is set; the DOM null otherwise), the
// relatedTarget as retargeted against the item, and the closed-tree
// flags composedPath() counts.
type eventPathItem struct {
	node             *dom.Node
	adjusted         *dom.Node
	hasAdjusted      bool
	related          *dom.Node
	inShadowTree     bool
	rootOfClosedTree bool
	slotInClosedTree bool
}

// docOfTop returns the document pseudo node above a tree top n:
// docNode for the main tree's root and for the main document's other
// document-level children (a doctype, or a comment inserted before
// the document element), the standin of a detached document for one
// of its document-level children, nil otherwise.
func (s *jswaniSession) docOfTop(n *dom.Node) *dom.Node {
	if n == s.b.root {
		return s.docNode
	}
	if child, _ := s.b.topOf(n); child == n {
		owner := s.b.docOwner[child]
		// A document-level child of the main document has the document
		// as its parent, so an event from it propagates to the
		// document and the window like one from the root element
		// (Issue #959; the path used to stop at the child).
		if owner != nil && owner == s.b.doc {
			return s.docNode
		}
		// A node of a detached document propagates to that document,
		// which is the path's last entry (no window: the document has
		// no browsing context).
		if owner != nil {
			return s.docStandinFor(owner)
		}
	}
	// The "#document" placeholder root of a detached document that
	// started empty (new Document()): its document-level children
	// hang under it, so the walk tops out here instead.
	if isDocPlaceholder(n) {
		for d, r := range s.b.docRoots {
			if r == n && d != s.b.doc {
				return s.docStandinFor(d)
			}
		}
	}
	return nil
}

// isDocPlaceholder reports whether n is the "#document" placeholder
// root of an empty document, which is no DOM node of its own.
func isDocPlaceholder(n *dom.Node) bool {
	return n != nil && n.Parent == nil && n.Tag == "#document"
}

// eventRootOf is the DOM root of n for the dispatch algorithm: the
// tree root over Parent links, except that a tree topping out in a
// document has that document (docNode or a detached document's
// standin) as its root, as the DOM tree does.
func (s *jswaniSession) eventRootOf(n *dom.Node) *dom.Node {
	r := treeRootOf(n)
	if d := s.docOfTop(r); d != nil {
		return d
	}
	return r
}

// isShadowRootNode reports whether n is a shadow root.
func isShadowRootNode(n *dom.Node) bool {
	return n != nil && n.ShadowHost != nil
}

// shadowIncludingInclusiveAncestor reports whether r is a
// shadow-including inclusive ancestor of n: walking up from n over
// the parent, a shadow root's host, and a tree top's document
// reaches r.
func (s *jswaniSession) shadowIncludingInclusiveAncestor(r, n *dom.Node) bool {
	for a := n; a != nil; {
		if a == r {
			return true
		}
		switch {
		case a.Parent != nil:
			a = a.Parent
		case a.ShadowHost != nil:
			a = a.ShadowHost
		default:
			a = s.docOfTop(a)
		}
	}
	return false
}

// eventParent is the DOM "get the parent" of n for an event (Issue
// #959): an assigned slottable's assigned slot, else its parent; a
// shadow root's host, unless the event is not composed and the
// shadow root is the root of the dispatch target (targetRoot); the
// window for the document, except for an event of type "load"
// (typ). window, frame stand-ins and detached documents' standins
// have no parent.
func (s *jswaniSession) eventParent(n *dom.Node, typ string, composed bool, targetRoot *dom.Node) *dom.Node {
	if n == s.winNode {
		return nil
	}
	if n == s.docNode {
		// Document's get the parent returns null when the event's
		// type is "load" or the document has no browsing context (an
		// OR condition, DOM Standard): a load event dispatched at the
		// document, or at an element in it (img, script, link), stops
		// at the document and never reaches window listeners nor
		// window's place in composedPath() (Issue #959). The page's
		// own load event is fired at the window itself, so it is not
		// affected.
		if typ == "load" {
			return nil
		}
		return s.winNode
	}
	if s.standinDocs[n] != nil || !s.standinWins[n].IsZero() {
		return nil
	}
	if n.ShadowHost != nil {
		if !composed && n == targetRoot {
			return nil
		}
		return n.ShadowHost
	}
	if slot := s.b.findAssignedSlot(n); slot != nil {
		return slot
	}
	if n.Parent != nil {
		// A placeholder root is skipped: the document-level child
		// propagates straight to its detached document's standin.
		if n.Parent != s.b.root && isDocPlaceholder(n.Parent) {
			if d := s.docOfTop(n.Parent); d != nil {
				return d
			}
		}
		return n.Parent
	}
	return s.docOfTop(n)
}

// appendEventPath is the DOM "append to an event path".
func (s *jswaniSession) appendEventPath(path []eventPathItem, node, adjusted *dom.Node, hasAdjusted bool, related *dom.Node, slotInClosedTree bool) []eventPathItem {
	it := eventPathItem{node: node, adjusted: adjusted, hasAdjusted: hasAdjusted,
		related: related, slotInClosedTree: slotInClosedTree}
	it.inShadowTree = isShadowRootNode(s.eventRootOf(node))
	if isShadowRootNode(node) && s.b.shadow != nil && s.b.shadow.modes[node.ShadowHost] == "closed" {
		it.rootOfClosedTree = true
	}
	return append(path, it)
}

// buildEventPath is step 6 of the DOM dispatch algorithm (Issue
// #959): the flattened-tree event path of target with each item's
// shadow-adjusted target and retargeted relatedTarget (relatedNode,
// nil without one), and whether the targets are cleared after the
// dispatch (clearTargets). typ is the event's type, which the
// document's get the parent depends on.
func (s *jswaniSession) buildEventPath(target, relatedNode *dom.Node, typ string, composed bool) (path []eventPathItem, clearTargets bool) {
	var related *dom.Node
	if relatedNode != nil {
		related = s.retarget(relatedNode, target)
	}
	path = s.appendEventPath(path, target, target, true, related, false)
	targetRoot := treeRootOf(target)
	var slottable *dom.Node
	if s.isEventSlottable(target) {
		slottable = target
	}
	slotInClosedTree := false
	curTarget := target
	parent := s.eventParent(target, typ, composed, targetRoot)
	for parent != nil {
		if slottable != nil {
			slottable = nil
			if r := s.eventRootOf(parent); isShadowRootNode(r) && s.b.shadow != nil && s.b.shadow.modes[r.ShadowHost] == "closed" {
				slotInClosedTree = true
			}
		}
		if s.isEventSlottable(parent) {
			slottable = parent
		}
		if relatedNode != nil {
			related = s.retarget(relatedNode, parent)
		}
		switch {
		case parent == s.winNode || s.shadowIncludingInclusiveAncestor(s.eventRootOf(curTarget), parent):
			path = s.appendEventPath(path, parent, nil, false, related, slotInClosedTree)
		case relatedNode != nil && parent == related:
			parent = nil
		default:
			curTarget = parent
			path = s.appendEventPath(path, parent, parent, true, related, slotInClosedTree)
		}
		if parent != nil {
			parent = s.eventParent(parent, typ, composed, targetRoot)
		}
		slotInClosedTree = false
	}
	// clearTargets: the last item with a shadow-adjusted target
	// decides whether the event's targets stay visible afterwards.
	for i := len(path) - 1; i >= 0; i-- {
		if !path[i].hasAdjusted {
			continue
		}
		it := path[i]
		if isShadowRootNode(s.eventRootOf(it.adjusted)) ||
			(it.related != nil && isShadowRootNode(s.eventRootOf(it.related))) {
			clearTargets = true
		}
		break
	}
	return path, clearTargets
}

// isEventSlottable reports whether n is assigned to a slot (the DOM
// "assigned" check of the dispatch algorithm).
func (s *jswaniSession) isEventSlottable(n *dom.Node) bool {
	if n == s.winNode || n == s.docNode || s.standinDocs[n] != nil || !s.standinWins[n].IsZero() {
		return false
	}
	return s.b.findAssignedSlot(n) != nil
}

// composedPathNodes is the DOM composedPath() method steps over the
// event path items with current as the current target (Issue #959).
func composedPathNodes(path []eventPathItem, current *dom.Node) []*dom.Node {
	if len(path) == 0 {
		return nil
	}
	composed := []*dom.Node{current}
	currentTargetIndex := 0
	currentTargetHiddenSubtreeLevel := 0
	for index := len(path) - 1; index >= 0; index-- {
		if path[index].rootOfClosedTree {
			currentTargetHiddenSubtreeLevel++
		}
		if path[index].node == current {
			currentTargetIndex = index
			break
		}
		if path[index].slotInClosedTree {
			currentTargetHiddenSubtreeLevel--
		}
	}
	currentHiddenLevel := currentTargetHiddenSubtreeLevel
	maxHiddenLevel := currentTargetHiddenSubtreeLevel
	var before []*dom.Node
	for index := currentTargetIndex - 1; index >= 0; index-- {
		if path[index].rootOfClosedTree {
			currentHiddenLevel++
		}
		if currentHiddenLevel <= maxHiddenLevel {
			before = append(before, path[index].node)
		}
		if path[index].slotInClosedTree {
			currentHiddenLevel--
			if currentHiddenLevel < maxHiddenLevel {
				maxHiddenLevel = currentHiddenLevel
			}
		}
	}
	// before was collected walking down; prepending reverses it.
	out := make([]*dom.Node, 0, len(path))
	for i := len(before) - 1; i >= 0; i-- {
		out = append(out, before[i])
	}
	out = append(out, composed...)
	currentHiddenLevel = currentTargetHiddenSubtreeLevel
	maxHiddenLevel = currentTargetHiddenSubtreeLevel
	for index := currentTargetIndex + 1; index < len(path); index++ {
		if path[index].slotInClosedTree {
			currentHiddenLevel++
		}
		if currentHiddenLevel <= maxHiddenLevel {
			out = append(out, path[index].node)
		}
		if path[index].rootOfClosedTree {
			currentHiddenLevel--
			if currentHiddenLevel < maxHiddenLevel {
				maxHiddenLevel = currentHiddenLevel
			}
		}
	}
	return out
}

// legacyEventTypes maps the event types that have a legacy
// webkit-prefixed name to that name: the DOM invoke runs the legacy
// listeners of a trusted event when a node has none of its own type
// (Issue #896).
var legacyEventTypes = map[string]string{
	"animationend":       "webkitAnimationEnd",
	"animationiteration": "webkitAnimationIteration",
	"animationstart":     "webkitAnimationStart",
	"transitionend":      "webkitTransitionEnd",
}

// dispatchEventInternal runs one event object through the capture,
// target and bubble phases over the listener table. It is the single
// dispatch engine behind the host Dispatch* methods and the script
// dispatchEvent(). *ran and *prevented may be nil.
func (s *jswaniSession) dispatchEventInternal(ev *jswani.Object, st *eventState, target *dom.Node, ran, prevented *bool) {
	if ran == nil {
		ran = new(bool)
	}
	if prevented == nil {
		prevented = new(bool)
	}
	// The node behind relatedTarget, when it is one, is resolved
	// before the path is built: the DOM dispatch algorithm retargets
	// it against each path item and may cut the path short at it
	// (Issue #959). It is read from the event state, not the event
	// object, so a script-side property cannot stand in for it.
	var relatedNode *dom.Node
	if rv := st.related; !rv.IsZero() && !jswani.IsUndefined(rv) && !jswani.IsNull(rv) {
		relatedNode = s.b.nodeOf(rv)
	}
	// The DOM dispatch algorithm builds the path and invokes the
	// listeners only if the target is not the retargeted
	// relatedTarget, or is the event's relatedTarget itself. A
	// relatedTarget deep in the target's own shadow tree retargets
	// onto the target, so the whole dispatch is skipped: no
	// listener and no activation behavior run, and only the
	// post-dispatch reset applies (Issue #959).
	if relatedNode != nil && relatedNode != target && s.retarget(relatedNode, target) == target {
		st.stop, st.stopImm = false, false
		st.current = jswani.Null()
		st.phase = 0
		st.targetNode = nil
		st.currentNode = nil
		st.pathItems = nil
		*prevented = *prevented || st.prevented
		return
	}
	path, clearTargets := s.buildEventPath(target, relatedNode, st.typ, st.composed)
	// The activation target is chosen, and its legacy-pre-activation
	// behavior run, before any listener (Issue #881); its activation
	// behavior runs only after dispatchPath has fully reset the event
	// state, so the default actions observe eventPhase 0 and a null
	// currentTarget, as the DOM dispatch algorithm specifies. The
	// candidates are the invocation targets in path order (the
	// in-repo activation target choice is kept as it was).
	nodes := make([]*dom.Node, len(path))
	for i, it := range path {
		nodes[i] = it.node
	}
	act := s.beginActivation(st, target, nodes)
	if s.dispatchPath(ev, st, target, path, relatedNode != nil, clearTargets, ran, prevented) {
		// An interrupted dispatch runs no activation behavior.
		return
	}
	s.finishActivation(act, st.prevented)
}

// dispatchPath runs the listener phases of dispatchEventInternal
// over the event path items and resets the dispatch state when it
// ends. hasRelated tells whether relatedTarget named a node (the
// items then carry its retargeted value), and clearTargets is the
// DOM dispatch algorithm's flag that nulls target and relatedTarget
// afterwards. It reports whether the dispatch was cut short by an
// interrupt; a stopped propagation is no interrupt, as the walk then
// still visits every item to update target and relatedTarget.
func (s *jswaniSession) dispatchPath(ev *jswani.Object, st *eventState, target *dom.Node, path []eventPathItem, hasRelated, clearTargets bool, ran, prevented *bool) (interrupted bool) {
	vm := s.vm
	typ := st.typ
	st.target = s.targetOf(target)
	st.targetNode = target
	s.adjustMouseOffsets(ev, st)
	st.pathItems = path
	// effective[i] is the shadow-adjusted target the DOM invoke uses
	// at item i: that of the nearest item at or before i that has
	// one (Issue #959). The first item always has one.
	effective := make([]*dom.Node, len(path))
	var last *dom.Node
	for i, it := range path {
		if it.hasAdjusted {
			last = it.adjusted
		}
		effective[i] = last
	}
	// The stop flags are honored as the dispatch finds them (a
	// script may call stopPropagation before dispatching) and are
	// cleared when the dispatch ends, so the same event object can
	// be dispatched again (the DOM rule); the canceled flag is
	// kept across dispatches.
	st.dispatching = true
	defer func() {
		st.dispatching = false
		st.stop, st.stopImm = false, false
		st.current = jswani.Null()
		st.phase = 0
		st.targetNode = nil
		st.currentNode = nil
		st.pathItems = nil
		// The target and relatedTarget keep what the last invoke set,
		// unless clearTargets nulls both (the DOM dispatch algorithm,
		// Issue #959). The relatedTarget is nulled whatever it holds,
		// a non-Node EventTarget included.
		if clearTargets {
			st.target = jswani.Null()
			st.related = jswani.Null()
		}
		*prevented = *prevented || st.prevented
		if *ran {
			// A listener ran: it may have changed the document,
			// so the enclosing job counts as dirty (finishJob
			// folds this into DirtyJobs).
			s.jobDirty = true
		}
	}()

	// invoke runs the listeners of one path node for one phase.
	// capture is a mode, not a pointer: in the capturing traversal
	// only capture listeners run, in the bubbling traversal only
	// non-capture listeners run; at the target both traversals
	// invoke, with phase AT_TARGET, so a target's capture listeners
	// run before its bubble listeners and are snapshotted
	// separately. It reports true only when an interrupt aborts the
	// whole dispatch. stopPropagation / stopImmediatePropagation only
	// stop the listeners: the traversals keep calling invoke for every
	// remaining item, so target and relatedTarget end up as the last
	// item sets them, as the DOM dispatch algorithm does. Stopping
	// the walk instead would leave a closed shadow tree's node in
	// event.target after the dispatch (Issue #959).
	invoke := func(i int, phase int, capturing bool) (abort bool) {
		it := path[i]
		node := it.node
		// The DOM invoke sets the event's target to the item's
		// effective shadow-adjusted target and its relatedTarget to
		// the item's, before the stop propagation check (Issue #959).
		st.target = s.targetOf(effective[i])
		if hasRelated {
			st.related = s.targetOf(it.related)
		}
		// A submit / reset event fired at a form element as part of
		// form submission or resetting does not invoke listeners on
		// another form element in the propagation path: one form's
		// submission is its own, even when a form element is a
		// descendant of another form element (possible only through
		// DOM APIs, never through the HTML parser) (Issue #881).
		// Propagation continues past the skipped element, so
		// listeners on non-form ancestors still run.
		if st.formFired && node != target && node.Tag == "form" {
			return false
		}
		// window.event is the event being dispatched, set per listener
		// on the global of the listener's realm, and left alone while
		// the listeners of a node inside a shadow tree run (the HTML
		// inner invoke rule, Issue #881).
		shadow := it.inShadowTree
		// The DOM invoke step returns early when the stop propagation
		// flag is set. This is also what keeps a stopPropagation() or
		// cancelBubble = true issued before dispatchEvent from letting
		// even the ancestors' capture listeners run. The walk itself
		// goes on (abort stays false), so later items still update
		// target and relatedTarget (Issue #959).
		if st.stop {
			return false
		}
		// found is the DOM invoke flag: whether the node has any
		// listener of the event's type, whatever its capture mode.
		// Without one, a trusted event with a legacy name runs the
		// listeners of that name instead (Issue #896).
		found := false
		for _, l := range s.listeners[node] {
			if l.typ == typ {
				found = true
				break
			}
		}
		cur := s.targetOf(node)
		st.current = cur
		st.currentNode = node
		st.phase = phase
		// runFor runs the node's listeners of type matchTyp for this
		// phase (the DOM inner invoke). It reports true only for an
		// interrupt, which aborts the whole dispatch; a
		// stopImmediatePropagation ends the node's remaining
		// listeners and leaves st.stopImm for the caller to see
		// (Issue #959).
		runFor := func(matchTyp string) (aborted bool) {
			var ls []*listener
			for _, l := range s.listeners[node] {
				if l.typ != matchTyp {
					continue
				}
				if l.capture != capturing {
					continue
				}
				ls = append(ls, l)
			}
			for _, l := range ls {
				if l.removed {
					// Removed by an earlier listener of this same
					// dispatch: the snapshot still names it, but it
					// must not run (the DOM rule).
					continue
				}
				// The DOM inner invoke step skips a listener while the
				// target's document or the callback's home document is
				// not fully active, judged as each listener comes up
				// (Issue #881). A skipped listener neither counts as run
				// nor loses its once registration.
				if !s.targetActiveNow(st) {
					continue
				}
				if l.home != nil && !l.home.docFullyActive() {
					continue
				}
				*ran = true
				if l.once {
					s.removeListener(node, l)
				}
				prevPassive := st.inPassive
				st.inPassive = l.passive
				restore := s.pushEventForRealm(l, ev, shadow)
				stopped := s.callListener(matchTyp+" listener", l, cur, ev.Val())
				restore()
				st.inPassive = prevPassive
				if stopped {
					interrupted = true
					return true
				}
				if st.stopImm {
					return false
				}
			}
			return false
		}
		if runFor(typ) {
			return true
		}
		// stopImmediatePropagation also skips the node's on<type>
		// handler and the legacy pass, as before.
		if st.stopImm {
			return false
		}
		// The on<type> handler property (click / input / change /
		// submit / reset / toggle / load / error) runs after the node's
		// listeners, as before; a false return value prevents the
		// default. It is a bubble listener, so the capture phase does
		// not run it. The load / error pair is what script and link
		// loaders assign (script.onload = ..., Issue #569 / #581);
		// those events do not bubble, so in practice only the target's
		// handler runs. reset / toggle back the onreset / ontoggle
		// content attributes of forms and details (Issue #881).
		// The handler is a bubble-phase listener, so it runs in the
		// bubbling traversal only (which at the target runs whether
		// or not the event bubbles). A frame window's stand-in is
		// skipped like the window: its onload / onerror run through
		// wrapper listeners (Issue #881).
		if !capturing && node != s.winNode && node != s.docNode && s.standinWins[node].IsZero() {
			switch typ {
			case "click", "input", "change", "submit", "reset", "toggle", "load", "error":
				prop := "on" + typ
				hv := cur.ToObject(vm).Get(prop)
				// A handler from a session whose document is not
				// fully active does not run, nor does any handler while
				// the target's document is not fully active: the same
				// inner invoke checks as the listeners above (Issue #881).
				home := s.valueHome(hv)
				if fn, ok := jswani.AssertFunction(hv); ok && s.targetActiveNow(st) && (home == nil || home.docFullyActive()) {
					*ran = true
					restore := s.pushEventForRealm(&listener{home: home}, ev, shadow)
					result, err := fn(cur, ev.Val())
					restore()
					if err != nil {
						s.log("error", prop+": "+formatJSError(err))
						if _, stopped := err.(*jswani.InterruptedError); stopped {
							interrupted = true
							return true
						}
					} else if !result.IsZero() && result.StrictEquals(vm.ToValue(false)) {
						st.prevented = true
					}
				}
			}
		}
		// The legacy pass of the DOM invoke: a trusted animationend /
		// transitionend (and kin) reaching a node with no listener of
		// its own type runs the webkit-prefixed listeners, with the
		// event's type temporarily set to the legacy name (Issue #896).
		if legacy, ok := legacyEventTypes[typ]; ok && !found && st.trusted && !interrupted && !st.stopImm {
			st.typ = legacy
			aborted := runFor(legacy)
			st.typ = typ
			if aborted {
				return true
			}
		}
		return false
	}

	// Capturing traversal: from the top of the path down to and
	// including the target. An item with a shadow-adjusted target
	// (the target, or a host the event is retargeted to) reports
	// AT_TARGET, the others CAPTURING_PHASE; only capture listeners
	// run (the DOM dispatch algorithm, Issue #959).
	for i := len(path) - 1; i >= 0; i-- {
		phase := 1
		if path[i].hasAdjusted {
			phase = 2
		}
		if invoke(i, phase, true) {
			return
		}
	}
	// Bubbling traversal: from the target up. Items with a
	// shadow-adjusted target run at AT_TARGET whether or not the
	// event bubbles; the others run at BUBBLING_PHASE, and a
	// non-bubbling event skips them (Issue #959).
	for i := 0; i < len(path); i++ {
		phase := 2
		if !path[i].hasAdjusted {
			if !st.bubbles {
				continue
			}
			phase = 3
		}
		if invoke(i, phase, false) {
			return
		}
	}
	return interrupted
}

// adjustMouseOffsets recomputes offsetX / offsetY of a mouse event
// against the box of its dispatch target, as browsers derive them
// from clientX / clientY at dispatch time (Issue #881). It needs the
// host's geometry; without a box the values are left as they were.
// Geometry X / Y are the border box origin in CSS pixels, while
// offsetX / offsetY are relative to the padding edge: the two differ
// by the border width, which Geometry does not carry.
func (s *jswaniSession) adjustMouseOffsets(ev *jswani.Object, st *eventState) {
	if !st.mouseCoords || st.targetNode == nil {
		return
	}
	b := s.b
	n := st.targetNode
	if b == nil || b.geometry == nil || n.Tag == "" || !connectedTo(n, b.root) {
		return
	}
	cxv, cyv := ev.Get("clientX"), ev.Get("clientY")
	if cxv.IsZero() || cyv.IsZero() || jswani.IsUndefined(cxv) || jswani.IsUndefined(cyv) {
		return
	}
	resyncDocument(b.document, b.root)
	geo := b.geometry(n)
	if !geo.HasBox {
		return
	}
	_ = ev.Set("offsetX", cxv.ToFloat()-geo.X)
	_ = ev.Set("offsetY", cyv.ToFloat()-geo.Y)
}

// treeRootOf returns the root of the tree n belongs to: the
// topmost ancestor over Parent links. A shadow root is the
// topmost node of its own tree.
func treeRootOf(n *dom.Node) *dom.Node {
	if n == nil {
		return nil
	}
	for n.Parent != nil {
		n = n.Parent
	}
	return n
}

// retarget is the DOM "retarget A against B" (Issue #959): while
// A's root is a shadow root that is not a shadow-including inclusive
// ancestor of B, A becomes that shadow root's host. The window and
// the stand-ins are not in any shadow tree, so they come back as is.
func (s *jswaniSession) retarget(a, b *dom.Node) *dom.Node {
	for a != nil {
		r := s.eventRootOf(a)
		if !isShadowRootNode(r) || (b != nil && s.shadowIncludingInclusiveAncestor(r, b)) {
			return a
		}
		a = r.ShadowHost
	}
	return a
}

// removeListener drops one listener from node's table (once
// support, removeEventListener). The listener is flagged removed
// first, so a dispatch that already snapshotted it skips it.
func (s *jswaniSession) removeListener(node *dom.Node, target *listener) {
	target.removed = true
	ls := s.listeners[node]
	for i, l := range ls {
		if l == target {
			s.listeners[node] = append(ls[:i:i], ls[i+1:]...)
			return
		}
	}
}

// dispatchProps fires a host event of type typ, as one job. The
// build callback runs on the session's event loop and returns the
// dispatch target, the event prototype and the detail properties:
// every jswani value is created there, never on the caller's
// goroutine (the VM is loop-only). Host events are trusted.
func (s *jswaniSession) dispatchProps(typ string, bubbles, activate bool, build func() (*dom.Node, *jswani.Object, map[string]jswani.Value)) (ran, prevented bool) {
	s.submit(func() {
		s.runJobMaybe(func() bool {
			n, proto, props := build()
			if n == nil {
				return false
			}
			previous := s.clipboardActive
			s.clipboardActive = activate
			defer func() { s.clipboardActive = previous }()
			ev, st := s.newEvent(nil, typ, bubbles, true, proto, props)
			st.trusted = true
			s.dispatchEventInternal(ev, st, n, &ran, &prevented)
			return ran || prevented
		})
	})
	return ran, prevented
}

// dispatchMouse is the sessionImpl entry for Session.DispatchMouse.
func (s *jswaniSession) dispatchMouse(typ string, n *dom.Node, d MouseData) (ran, prevented bool) {
	if sub := s.route(n); sub != nil {
		return sub.dispatchMouse(typ, n, d)
	}
	bubbles := typ != "mouseenter" && typ != "mouseleave"
	return s.dispatchProps(typ, bubbles, typ == "click" && d.Button == 0, func() (*dom.Node, *jswani.Object, map[string]jswani.Value) {
		vm := s.vm
		props := map[string]jswani.Value{
			"view":             vm.GlobalObject().Val(),
			"detail":           vm.ToValue(d.Detail),
			"clientX":          vm.ToValue(d.ClientX),
			"clientY":          vm.ToValue(d.ClientY),
			"pageX":            vm.ToValue(d.ClientX),
			"pageY":            vm.ToValue(d.ClientY),
			"offsetX":          vm.ToValue(d.OffsetX),
			"offsetY":          vm.ToValue(d.OffsetY),
			"screenX":          vm.ToValue(d.ScreenX),
			"screenY":          vm.ToValue(d.ScreenY),
			"movementX":        vm.ToValue(0),
			"movementY":        vm.ToValue(0),
			"button":           vm.ToValue(d.Button),
			"buttons":          vm.ToValue(d.Buttons),
			"ctrlKey":          vm.ToValue(d.Ctrl),
			"altKey":           vm.ToValue(d.Alt),
			"shiftKey":         vm.ToValue(d.Shift),
			"metaKey":          vm.ToValue(d.Meta),
			"getModifierState": modifierStateValue(vm, d.Ctrl, d.Alt, d.Shift, d.Meta),
			"relatedTarget":    jswani.Null(),
		}
		var proto *jswani.Object
		if s.evProtos != nil {
			proto = s.evProtos.mouse
		}
		return n, proto, props
	})
}

// dispatchKey is the sessionImpl entry for Session.DispatchKey.
func (s *jswaniSession) dispatchKey(typ string, n *dom.Node, d KeyData) (ran, prevented bool) {
	if sub := s.route(n); sub != nil {
		return sub.dispatchKey(typ, n, d)
	}
	return s.dispatchProps(typ, true, typ == "keydown" && !d.Repeat && d.Key != "Escape", func() (*dom.Node, *jswani.Object, map[string]jswani.Value) {
		vm := s.vm
		code := keyCodeOf(d.Key)
		props := map[string]jswani.Value{
			"view":             vm.GlobalObject().Val(),
			"detail":           vm.ToValue(0),
			"key":              vm.ToValue(d.Key),
			"code":             vm.ToValue(d.Code),
			"location":         vm.ToValue(0),
			"repeat":           vm.ToValue(d.Repeat),
			"isComposing":      vm.ToValue(false),
			"keyCode":          vm.ToValue(code),
			"which":            vm.ToValue(code),
			"charCode":         vm.ToValue(0),
			"ctrlKey":          vm.ToValue(d.Ctrl),
			"altKey":           vm.ToValue(d.Alt),
			"shiftKey":         vm.ToValue(d.Shift),
			"metaKey":          vm.ToValue(d.Meta),
			"getModifierState": modifierStateValue(vm, d.Ctrl, d.Alt, d.Shift, d.Meta),
		}
		var proto *jswani.Object
		if s.evProtos != nil {
			proto = s.evProtos.keyboard
		}
		// Keys go to the focused element; with none, the target
		// the host named (normally body) receives them. A focused
		// element that has left the document no longer counts:
		// focus falls back instead of delivering keys into a
		// detached subtree, where document shortcuts would never
		// see them. Read on the loop: s.focused is loop state.
		if s.focused != nil && !connectedTo(s.focused, s.b.root) {
			s.focused = nil
		}
		target := n
		if s.focused != nil {
			target = s.focused
		}
		return target, proto, props
	})
}

// checkEventDispatchable enforces the two InvalidStateError
// conditions of the DOM dispatchEvent algorithm: the event's
// dispatch flag is set, or its initialized flag is not set.
func (s *jswaniSession) checkEventDispatchable(st *eventState) {
	if st.dispatching {
		panic(s.domException("InvalidStateError", "Failed to execute 'dispatchEvent' on 'EventTarget': The event is already being dispatched."))
	}
	if !st.initialized {
		panic(s.domException("InvalidStateError", "Failed to execute 'dispatchEvent' on 'EventTarget': The event provided is uninitialized."))
	}
}

// addDispatchMethods gives o (an element wrapper, document, or
// window) dispatchEvent, and elements click(), focus() and blur().
func (s *jswaniSession) addDispatchMethods(o *jswani.Object, n *dom.Node) {
	vm := s.vm
	o.Set("dispatchEvent", func(call jswani.FunctionCall) jswani.Value {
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
	})
	if n == s.docNode || n == s.winNode || n.IsText() {
		return
	}
	o.Set("click", func() { s.elementClick(n) })
	o.Set("focus", func() { s.doFocus(n, nil, true) })
	o.Set("blur", func() { s.doBlur(n, true) })
}

// formControlTag reports whether n is one of the form controls
// the disabled attribute (or a disabled fieldset ancestor) can
// disable. Other elements ignore disabled entirely: a div inside
// a disabled fieldset still receives click().
func formControlTag(n *dom.Node) bool {
	switch n.Tag {
	case "button", "fieldset", "input", "object", "output", "select", "textarea":
		return true
	}
	return false
}

// fireSyntheticClick dispatches the untrusted click event that
// HTMLElement.click() generates, at n, with zeroed coordinates and
// no modifiers, and reports whether the dispatch was canceled.
func (s *jswaniSession) fireSyntheticClick(n *dom.Node) (prevented bool) {
	vm := s.vm
	props := map[string]jswani.Value{
		"view":             vm.GlobalObject().Val(),
		"detail":           vm.ToValue(1),
		"clientX":          vm.ToValue(0),
		"clientY":          vm.ToValue(0),
		"pageX":            vm.ToValue(0),
		"pageY":            vm.ToValue(0),
		"offsetX":          vm.ToValue(0),
		"offsetY":          vm.ToValue(0),
		"screenX":          vm.ToValue(0),
		"screenY":          vm.ToValue(0),
		"movementX":        vm.ToValue(0),
		"movementY":        vm.ToValue(0),
		"button":           vm.ToValue(0),
		"buttons":          vm.ToValue(0),
		"ctrlKey":          vm.ToValue(false),
		"altKey":           vm.ToValue(false),
		"shiftKey":         vm.ToValue(false),
		"metaKey":          vm.ToValue(false),
		"getModifierState": modifierStateValue(vm, false, false, false, false),
		"relatedTarget":    jswani.Null(),
	}
	var proto *jswani.Object
	if s.evProtos != nil {
		proto = s.evProtos.mouse
	}
	ev, st := s.newEvent(nil, "click", true, true, proto, props)
	// The click fired by HTMLElement.click() is composed, as the
	// host-dispatched mouse click is: it crosses shadow boundaries
	// to the host (Issue #959).
	st.composed = true
	ran := false
	s.dispatchEventInternal(ev, st, n, &ran, &prevented)
	return prevented || st.prevented
}

// activateLink runs the activation behavior of a link element after
// a script-initiated click that was not canceled: it follows the
// link's href through navigateTo, which resolves it against the
// document base, keeps fragment-only changes inside the session and
// rejects schemes a page may not navigate to. Tracking libraries
// (Yahoo! JAPAN's DSCustomLogger, Issue #793) rely on this: they
// preventDefault the real click to log it, then re-trigger the
// navigation by dispatching a click on a cloned anchor or by calling
// click(), and without activation behavior the link simply dies.
// Host-initiated clicks do not come through here — the viewer
// follows those links itself, so activating here as well would
// navigate twice. A download link is left alone: saving the target
// is the host's job on a real click.
func (s *jswaniSession) activateLink(n *dom.Node) {
	// The activation behavior belongs to the nearest link at or
	// above the click target (a click on a span inside an anchor
	// follows the anchor, as in browsers).
	for ; n != nil; n = n.Parent {
		if n.Tag != "a" && n.Tag != "area" {
			continue
		}
		if _, has := n.Attr["download"]; has {
			return
		}
		href := strings.TrimSpace(n.Attr["href"])
		if href == "" {
			return
		}
		s.navigateTo(href, false)
		return
	}
}

// elementClick implements HTMLElement.click(): it fires a synthetic
// click at n. The activation behavior (checkable inputs, labels,
// links, submit / reset buttons, summary) runs inside the dispatch
// (activation_jswani.go, Issue #881). A disabled form control
// ignores click(). A click() call for an element whose click is
// already running does nothing (the spec's click-in-progress
// flag), so a listener that clicks its own element cannot recurse
// forever.
func (s *jswaniSession) elementClick(n *dom.Node) {
	if s.clicking[n] {
		return
	}
	if formControlTag(n) && form.Disabled(n) {
		return
	}
	s.clicking[n] = true
	defer delete(s.clicking, n)
	s.fireSyntheticClick(n)
}

// preClickToggle flips the checked state of a checkbox or radio
// input ahead of its click dispatch and reports whether anything
// changed, with a function that restores the previous state (used
// when the click is canceled). Clicking a checked radio changes
// nothing. The persistent effect is the nodes' FormChecked, the
// same state form.NewState + SetChecked would leave behind.
func preClickToggle(doc *dom.Document, n *dom.Node, typ string) (bool, func()) {
	set := func(m *dom.Node, v bool) { m.FormChecked = &v }
	if typ == "checkbox" {
		prev := form.Checked(n)
		set(n, !prev)
		return true, func() { set(n, prev) }
	}
	// radio
	if form.Checked(n) {
		return false, func() {}
	}
	// Checking this radio unchecks the group's current member;
	// remember it so a canceled click can restore it.
	var peer *dom.Node
	if name := n.Attr["name"]; name != "" && doc != nil && doc.Body != nil {
		owner := form.Owner(doc, n)
		var walk func(m *dom.Node)
		walk = func(m *dom.Node) {
			for _, c := range m.Children {
				if peer != nil {
					return
				}
				if c.Tag == "input" && c != n &&
					strings.EqualFold(strings.TrimSpace(c.Attr["type"]), "radio") &&
					c.Attr["name"] == name && form.Owner(doc, c) == owner &&
					form.Checked(c) {
					peer = c
					return
				}
				walk(c)
			}
		}
		walk(doc.Body)
	}
	if peer != nil {
		set(peer, false)
	}
	set(n, true)
	return true, func() {
		set(n, false)
		if peer != nil {
			set(peer, true)
		}
	}
}

// labelTargetNode finds the control a label activates: the element
// named by its for attribute, or its first labelable descendant.
// It mirrors the viewer's labelTarget for script-driven clicks.
func labelTargetNode(root, label *dom.Node) *dom.Node {
	labelable := func(m *dom.Node) bool {
		switch m.Tag {
		case "select", "textarea", "button":
			return true
		case "input":
			return !strings.EqualFold(strings.TrimSpace(m.Attr["type"]), "hidden")
		}
		return false
	}
	if id, hasFor := label.Attr["for"]; hasFor {
		if id == "" || root == nil {
			return nil
		}
		var found *dom.Node
		var walk func(m *dom.Node)
		walk = func(m *dom.Node) {
			for _, c := range m.Children {
				if found != nil {
					return
				}
				if !c.IsText() && c.Attr["id"] == id {
					found = c
					return
				}
				walk(c)
			}
		}
		walk(root)
		if found != nil && labelable(found) {
			return found
		}
		return nil
	}
	var first *dom.Node
	var walk func(m *dom.Node)
	walk = func(m *dom.Node) {
		for _, c := range m.Children {
			if first != nil {
				return
			}
			if c.IsText() {
				continue
			}
			if labelable(c) {
				first = c
				return
			}
			walk(c)
		}
	}
	walk(label)
	return first
}

// doFocus moves script focus to n, firing blur / focusout on the
// previously focused element and focus / focusin on n, each with
// relatedTarget naming the other side. It reports whether any of
// the focus listeners ran, for the host's no-op detection. An
// element that is not connected to the document cannot take
// focus, as in browsers.
func (s *jswaniSession) doFocus(n *dom.Node, _ any, _ bool) (ranAny bool) {
	if n == nil || s.focused == n || !IsFocusable(n) {
		return false
	}
	// An element inside a shadow tree attached to the document is
	// connected too, and can take focus (Issue #881).
	if s.b.root != nil && !shadowConnectedTo(n, s.b.root) {
		return false
	}
	old := s.focused
	if old != nil {
		ranAny = s.fireFocusPair("blur", "focusout", old, n) || ranAny
	}
	s.focused = n
	ranAny = s.fireFocusPair("focus", "focusin", n, old) || ranAny
	return ranAny
}

// doBlur removes focus from n when n holds it, reporting whether
// any of the blur listeners ran.
func (s *jswaniSession) doBlur(n *dom.Node, _ bool) (ranAny bool) {
	if n == nil || s.focused != n {
		return false
	}
	s.focused = nil
	return s.fireFocusPair("blur", "focusout", n, nil)
}

// fireFocusPair fires one non-bubbling focus-family event and its
// bubbling counterpart at target, with relatedTarget set, and
// reports whether any listener ran. Focus events are generated by
// the user agent — for a real focus change and for a script's
// focus() / blur() call alike — so they are trusted.
func (s *jswaniSession) fireFocusPair(single, bubbling string, target, related *dom.Node) (ranAny bool) {
	for _, spec := range []struct {
		typ     string
		bubbles bool
	}{{single, false}, {bubbling, true}} {
		props := map[string]jswani.Value{
			"view":   s.vm.GlobalObject().Val(),
			"detail": s.vm.ToValue(0),
		}
		if related != nil {
			props["relatedTarget"] = s.b.wrap(related)
		} else {
			props["relatedTarget"] = jswani.Null()
		}
		var proto *jswani.Object
		if s.evProtos != nil {
			proto = s.evProtos.focus
		}
		ev, st := s.newEvent(nil, spec.typ, spec.bubbles, false, proto, props)
		st.trusted = true
		// The focus-family events are composed, so focus changes
		// inside a shadow tree reach the host's listeners (Issue #881).
		st.composed = true
		ran := false
		s.dispatchEventInternal(ev, st, target, &ran, new(bool))
		ranAny = ranAny || ran
	}
	return ranAny
}

// focusElement is the sessionImpl entry for Session.FocusElement.
func (s *jswaniSession) focusElement(n *dom.Node) bool {
	if sub := s.route(n); sub != nil {
		// Focus moving into a frame leaves this tree's focus and
		// every other frame's focus behind, so FocusedElement
		// never reports a stale element afterwards (Issue #819).
		s.clearOwnFocus()
		for _, other := range s.subs() {
			if other != sub {
				other.clearFocus()
			}
		}
		return sub.focusElement(n)
	}
	// Focus moving into this session's own tree leaves any frame's
	// focus behind (Issue #819).
	for _, sub := range s.subs() {
		sub.clearFocus()
	}
	moved := false
	s.submit(func() {
		s.runJobMaybe(func() bool {
			before := s.focused
			ran := s.doFocus(n, nil, false)
			moved = s.focused != before && s.focused == n
			// A focus change with no listener cannot change the
			// rendering (state pseudo-classes such as :focus never
			// match in this engine), so it needs no finishJob.
			return ran
		})
	})
	return moved
}

// blurElement is the sessionImpl entry for Session.BlurElement.
func (s *jswaniSession) blurElement(n *dom.Node) {
	if sub := s.route(n); sub != nil {
		sub.blurElement(n)
		return
	}
	s.submit(func() {
		s.runJobMaybe(func() bool { return s.doBlur(n, false) })
	})
}

// clearFocus blurs this session's focused element, if any, and
// clears the focus of nested frames first.
func (s *jswaniSession) clearFocus() {
	for _, sub := range s.subs() {
		sub.clearFocus()
	}
	s.clearOwnFocus()
}

// clearOwnFocus blurs this session's focused element, if any,
// without touching sub-sessions.
func (s *jswaniSession) clearOwnFocus() {
	var cur *dom.Node
	s.submit(func() { cur = s.focused })
	if cur != nil {
		s.blurElement(cur)
	}
}

// focusedElement is the sessionImpl entry for Session.FocusedElement.
func (s *jswaniSession) focusedElement() *dom.Node {
	// The deepest focus wins: a frame's focused element is the
	// document's active element (Issue #819).
	for _, sub := range s.subs() {
		if f := sub.focusedElement(); f != nil {
			return f
		}
	}
	var out *dom.Node
	s.submit(func() { out = s.focused })
	return out
}

// setControlValue is the sessionImpl entry for
// Session.SetControlValue: a host edit updates the live value on
// the loop, then fires input and/or change in the same job.
func (s *jswaniSession) setControlValue(n *dom.Node, value string, fireInput, fireChange bool) {
	if n == nil {
		return
	}
	if sub := s.route(n); sub != nil {
		sub.setControlValue(n, value, fireInput, fireChange)
		return
	}
	s.submit(func() {
		s.runJob(func() {
			v := value
			n.FormValue = &v
			if fireInput {
				s.fire("input", n, new(bool), new(bool))
			}
			if fireChange {
				s.fire("change", n, new(bool), new(bool))
			}
		})
	})
}

func (s *jswaniSession) setEditableText(n *dom.Node, value string) {
	if sub := s.route(n); sub != nil {
		sub.setEditableText(n, value)
		return
	}
	s.submit(func() {
		if !dom.PlaintextEditor(n) || !connectedTo(n, s.b.root) {
			return
		}
		s.runJob(func() {
			s.b.setTextContentMutating(n, value)
			event, state := s.newEvent(nil, "input", true, false, s.evProtos.input, nil)
			state.trusted = true
			s.dispatchEventInternal(event, state, n, new(bool), new(bool))
		})
	})
}

// installActiveElement exposes document.activeElement and
// document.hasFocus(). The session does not track the browser
// window's own focus, so hasFocus reports the approximation this
// engine can give: whether an element of the document currently
// holds script focus.
func (s *jswaniSession) installActiveElement() {
	vm := s.vm
	s.b.doc.DefineAccessorProperty("activeElement", vm.ToValue(func() jswani.Value {
		if s.focused != nil {
			// A focused element removed from the tree drops focus
			// back to body, as in browsers.
			if connectedTo(s.focused, s.b.root) {
				return s.b.wrap(s.focused)
			}
			s.focused = nil
		}
		if s.doc.Body != nil {
			return s.b.wrap(s.doc.Body)
		}
		return jswani.Null()
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = s.b.doc.Set("hasFocus", func() bool { return s.focused != nil })
	s.b.selState = s.selectorState
}

// selectorState returns the dynamic pseudo-class state for one selector
// query: :target is the element the URL fragment indicates, :focus and
// :focus-within follow the script focus. Hover, active and visited state
// is not tracked, so those pseudo-classes never match. The target is
// looked up once per query, on first use.
func (s *jswaniSession) selectorState() func(name string, n *dom.Node) bool {
	// The indicated element is resolved once per document tree per
	// query: a frame's document is targeted by its own URL's
	// fragment, not the top document's (Issue #866).
	targets := map[*dom.Node]*dom.Node{}
	return func(name string, n *dom.Node) bool {
		switch name {
		case "target", "target-within":
			root := dom.RootOf(n)
			target, done := targets[root]
			if !done {
				target = s.fragmentTargetFor(root)
				targets[root] = target
			}
			if target == nil {
				return false
			}
			if name == "target" {
				return n == target
			}
			return isAncestorOrSelf(n, target)
		case "focus", "focus-within", "focus-visible":
			f := s.focused
			if f == nil || !connectedTo(f, s.b.root) {
				return false
			}
			if name == "focus-within" {
				return isAncestorOrSelf(n, f)
			}
			return n == f
		}
		return false
	}
}

// fragmentTarget returns the indicated element of the current URL's
// fragment in the main document.
func (s *jswaniSession) fragmentTarget() *dom.Node {
	if s.curURL == nil || s.b.root == nil {
		return nil
	}
	return findFragmentTarget(s.b.root, s.curURL.Fragment)
}

// fragmentTargetFor returns the indicated element of the document
// tree rooted at root: a frame's document is targeted by the
// fragment of the URL the frame was navigated to, the main document
// by the session's current URL.
func (s *jswaniSession) fragmentTargetFor(root *dom.Node) *dom.Node {
	if root == nil {
		return nil
	}
	s.framesMu.Lock()
	fr := s.frameRoots[root]
	s.framesMu.Unlock()
	if fr != nil {
		u, err := url.Parse(fr.href)
		if err != nil {
			return nil
		}
		return findFragmentTarget(root, u.Fragment)
	}
	if root == s.b.root {
		return s.fragmentTarget()
	}
	return nil
}

// findFragmentTarget returns the element a URL fragment indicates
// within root's tree: the first element whose id is the fragment,
// else the first <a> whose name is it (HTML "find a potential
// indicated element").
func findFragmentTarget(root *dom.Node, frag string) *dom.Node {
	if root == nil || frag == "" {
		return nil
	}
	var byID, byName *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if byID != nil {
			return
		}
		if !n.IsText() && !n.IsComment() {
			if id, ok := n.Attr["id"]; ok && id == frag {
				byID = n
				return
			}
			if byName == nil && n.Tag == "a" {
				if nm, ok := n.Attr["name"]; ok && nm == frag {
					byName = n
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	if byID != nil {
		return byID
	}
	return byName
}

// isAncestorOrSelf reports whether a is n or one of n's ancestors.
func isAncestorOrSelf(a, n *dom.Node) bool {
	for ; n != nil; n = n.Parent {
		if n == a {
			return true
		}
	}
	return false
}
