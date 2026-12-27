//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"
)

// document.createEvent (Issue #556): the legacy way to build an event,
// still used by pages written before the constructors existed (Yahoo!
// News' XHR onload handler calls it). createEvent returns an
// uninitialized event, with an empty type, that the init*Event
// methods fill in before dispatchEvent.
//
// The events are made with newEvent on the same prototypes as the
// constructors, so instanceof, dispatch and the read-only accessors
// behave exactly like the `new Event(...)` path; the init methods
// only rewrite the eventState and the plain own properties.

// installCreateEvent adds document.createEvent. It runs from
// installEvents, after installDocument, so s.b.doc exists. The
// function is also recorded on the binding (createEventFn), so
// makeDocument can give it to detached documents created later:
// createEvent does not depend on the document it is called on.
func (s *jswaniSession) installCreateEvent() {
	vm := s.vm
	p := s.evProtos
	createEvent := func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("Failed to execute 'createEvent' on 'Document': 1 argument required, but only 0 present."))
		}
		name := call.Argument(0).String()
		// The interface name is matched ASCII case-insensitively, and
		// the plural forms older pages use ("MouseEvents") are
		// accepted along with the interface names.
		var kind string
		var proto *jswani.Object
		switch asciiLower(name) {
		case "event", "events", "htmlevents", "svgevents", "beforeunloadevent", "devicemotionevent", "deviceorientationevent", "hashchangeevent", "messageevent", "storageevent":
			kind, proto = "event", p.event
		case "uievent", "uievents", "compositionevent", "textevent":
			kind, proto = "ui", p.ui
		case "focusevent":
			kind, proto = "ui", p.focus
		case "mouseevent", "mouseevents", "dragevent":
			kind, proto = "mouse", p.mouse
		case "keyboardevent", "keyboardevents":
			kind, proto = "keyboard", p.keyboard
		case "customevent":
			kind, proto = "custom", p.custom
		default:
			// MutationEvent is not returned: this engine has no
			// MutationEvent interface (MutationObserver delivers
			// MutationRecord objects), so an event of that name
			// could never be produced by the page-visible machinery.
			panic(s.namedError("NotSupportedError",
				"Failed to execute 'createEvent' on 'Document': The provided event type ('"+name+"') is invalid."))
		}
		return s.newUninitializedEvent(kind, proto).Val()
	}
	_ = s.b.doc.Set("createEvent", createEvent)
	s.b.createEventFn = vm.ToValue(createEvent)
}

// asciiLower lowercases ASCII letters only: the DOM spec matches
// the createEvent interface name ASCII case-insensitively, and a
// Unicode fold would wrongly accept names like "UİEvent".
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// newUninitializedEvent builds the event createEvent returns: type
// "", not bubbling, not cancelable, untrusted, with the zero state of
// the interface's own properties and its init*Event methods.
func (s *jswaniSession) newUninitializedEvent(kind string, proto *jswani.Object) *jswani.Object {
	vm := s.vm
	props := map[string]jswani.Value{}
	if kind == "ui" || kind == "mouse" || kind == "keyboard" {
		props["view"] = jswani.Null()
		props["detail"] = vm.ToValue(0)
	}
	if kind == "mouse" {
		for _, k := range []string{"screenX", "screenY", "clientX", "clientY", "pageX", "pageY", "offsetX", "offsetY", "button", "buttons"} {
			props[k] = vm.ToValue(0)
		}
		props["relatedTarget"] = jswani.Null()
	}
	if kind == "keyboard" {
		props["key"], props["code"] = vm.ToValue(""), vm.ToValue("")
		props["location"] = vm.ToValue(0)
		props["repeat"], props["isComposing"] = vm.ToValue(false), vm.ToValue(false)
		props["keyCode"], props["which"], props["charCode"] = vm.ToValue(0), vm.ToValue(0), vm.ToValue(0)
	}
	if kind == "mouse" || kind == "keyboard" {
		for _, k := range []string{"ctrlKey", "altKey", "shiftKey", "metaKey"} {
			props[k] = vm.ToValue(false)
		}
	}
	if kind == "custom" {
		props["detail"] = jswani.Null()
	}
	ev, st := s.newEvent(nil, "", false, false, proto, props)
	// newEvent has set the brand (mouseBrand) from proto, so
	// createEvent("MouseEvents") / ("DragEvent") pass the
	// initMouseEvent brand check like the constructors' events.
	st.initialized = false
	if kind == "mouse" || kind == "keyboard" {
		// Unlike the constructors' fixed modifierStateValue, this
		// reads the event's own flags per call, because initMouseEvent
		// / initKeyboardEvent change them after creation.
		_ = ev.Set("getModifierState", func(call jswani.FunctionCall) jswani.Value {
			var prop string
			switch call.Argument(0).String() {
			case "Control":
				prop = "ctrlKey"
			case "Alt":
				prop = "altKey"
			case "Shift":
				prop = "shiftKey"
			case "Meta":
				prop = "metaKey"
			default:
				return vm.ToValue(false)
			}
			v := ev.Get(prop)
			return vm.ToValue(!v.IsZero() && v.ToBoolean())
		})
	}

	// The init methods resolve their event from `this` (thisEvent),
	// exactly like the prototype methods, rather than capturing ev and
	// st: borrowed onto another receiver with .call they act on that
	// receiver (and brand-check it), never silently on this event
	// (Issue #959).
	_ = ev.Set("initEvent", func(call jswani.FunctionCall) jswani.Value {
		_, st := s.thisEvent(call)
		s.initEventBase(st, call)
		return jswani.Undefined()
	})
	if kind == "event" {
		return ev
	}
	if kind == "custom" {
		_ = ev.Set("initCustomEvent", func(call jswani.FunctionCall) jswani.Value {
			o, st := s.thisEvent(call)
			s.applyInitCustomEvent(o, st, call)
			return jswani.Undefined()
		})
		return ev
	}

	_ = ev.Set("initUIEvent", func(call jswani.FunctionCall) jswani.Value {
		o, st := s.thisEvent(call)
		s.applyInitUIEvent(o, st, call)
		return jswani.Undefined()
	})
	switch kind {
	case "mouse":
		_ = ev.Set("initMouseEvent", func(call jswani.FunctionCall) jswani.Value {
			o, st := s.thisEvent(call)
			s.applyInitMouseEvent(o, st, call)
			return jswani.Undefined()
		})
	case "keyboard":
		_ = ev.Set("initKeyboardEvent", func(call jswani.FunctionCall) jswani.Value {
			o, st := s.thisEvent(call)
			s.applyInitKeyboardEvent(o, st, call)
			return jswani.Undefined()
		})
	}
	return ev
}

// The legacy init*Event method bodies, shared by the own properties
// of createEvent events (above) and the interface prototypes
// (installInitEventMethods): an init method on an event being
// dispatched does nothing at all (the DOM rule), which
// initEventBase reports as false.

// initStrArg / initNumArg / initOrNull convert one legacy init
// argument: a missing argument after the first is undefined, which
// the legacy init methods treat as the zero value rather than an
// error. The type argument itself is required (WebIDL);
// initEventBase throws a TypeError when it is missing.
func initStrArg(v jswani.Value) string {
	if v.IsZero() || jswani.IsUndefined(v) {
		return ""
	}
	return v.String()
}

func initNumArg(v jswani.Value) float64 {
	if v.IsZero() || jswani.IsUndefined(v) {
		return 0
	}
	return v.ToFloat()
}

func initOrNull(v jswani.Value) jswani.Value {
	if v.IsZero() || jswani.IsUndefined(v) {
		return jswani.Null()
	}
	return v
}

// initEventBase applies the shared (type, bubbles, cancelable) part
// of every init*Event method and reports false when the event is
// being dispatched, in which case the DOM spec makes the init
// method do nothing at all.
func (s *jswaniSession) initEventBase(st *eventState, call jswani.FunctionCall) bool {
	if len(call.Arguments) < 1 {
		panic(s.vm.NewTypeError("Failed to execute 'initEvent' on 'Event': 1 argument required, but only 0 present."))
	}
	if st.dispatching {
		return false
	}
	st.initialized = true
	st.typ = initStrArg(call.Argument(0))
	st.bubbles = call.Argument(1).ToBoolean()
	st.cancelable = call.Argument(2).ToBoolean()
	// Re-initializing starts the event over, as in browsers:
	// a canceled flag or a stop request from an earlier
	// dispatch does not carry into the next one.
	st.prevented, st.stop, st.stopImm = false, false, false
	return true
}

func (s *jswaniSession) setInitMods(ev *jswani.Object, call jswani.FunctionCall, first int) {
	for i, k := range []string{"ctrlKey", "altKey", "shiftKey", "metaKey"} {
		_ = ev.Set(k, call.Argument(first+i).ToBoolean())
	}
}

func (s *jswaniSession) applyInitCustomEvent(ev *jswani.Object, st *eventState, call jswani.FunctionCall) {
	if s.initEventBase(st, call) {
		_ = ev.Set("detail", initOrNull(call.Argument(3)))
	}
}

func (s *jswaniSession) applyInitUIEvent(ev *jswani.Object, st *eventState, call jswani.FunctionCall) {
	if s.initEventBase(st, call) {
		_ = ev.Set("view", initOrNull(call.Argument(3)))
		_ = ev.Set("detail", s.vm.ToValue(int64(initNumArg(call.Argument(4)))))
	}
}

func (s *jswaniSession) applyInitMouseEvent(ev *jswani.Object, st *eventState, call jswani.FunctionCall) {
	vm := s.vm
	// The Web IDL brand check: initMouseEvent is a MouseEvent
	// operation, so a receiver that is no MouseEvent (a plain Event
	// it was borrowed onto with .call) is an illegal invocation.
	// Without it the call would set an internal relatedTarget that
	// such an event has no accessor for, and the next dispatch would
	// be suppressed by the relatedTarget retargeting check (Issue
	// #959). The brand is the mouseBrand flag newEvent records at
	// creation (WheelEvent and script subclasses included), not the
	// live prototype chain: Object.setPrototypeOf onto
	// MouseEvent.prototype does not make a plain Event pass, and
	// swapping a real MouseEvent's prototype does not make it fail.
	// It runs here so the createEvent own property and the prototype
	// method share it.
	if !st.mouseBrand {
		panic(vm.NewTypeError("Illegal invocation"))
	}
	if !s.initEventBase(st, call) {
		return
	}
	_ = ev.Set("view", initOrNull(call.Argument(3)))
	_ = ev.Set("detail", vm.ToValue(int64(initNumArg(call.Argument(4)))))
	_ = ev.Set("screenX", vm.ToValue(initNumArg(call.Argument(5))))
	_ = ev.Set("screenY", vm.ToValue(initNumArg(call.Argument(6))))
	cx, cy := initNumArg(call.Argument(7)), initNumArg(call.Argument(8))
	_ = ev.Set("clientX", vm.ToValue(cx))
	_ = ev.Set("clientY", vm.ToValue(cy))
	// As in the constructor, page and offset coordinates
	// follow the client coordinates.
	_ = ev.Set("pageX", vm.ToValue(cx))
	_ = ev.Set("pageY", vm.ToValue(cy))
	_ = ev.Set("offsetX", vm.ToValue(cx))
	_ = ev.Set("offsetY", vm.ToValue(cy))
	s.setInitMods(ev, call, 9)
	_ = ev.Set("button", vm.ToValue(int64(initNumArg(call.Argument(13)))))
	// relatedTarget lives in the event state behind a read-only
	// accessor (Issue #959), so it is written there, not on ev.
	st.related = initOrNull(call.Argument(14))
}

func (s *jswaniSession) applyInitKeyboardEvent(ev *jswani.Object, st *eventState, call jswani.FunctionCall) {
	vm := s.vm
	if !s.initEventBase(st, call) {
		return
	}
	_ = ev.Set("view", initOrNull(call.Argument(3)))
	key := initStrArg(call.Argument(4))
	_ = ev.Set("key", vm.ToValue(key))
	_ = ev.Set("location", vm.ToValue(int64(initNumArg(call.Argument(5)))))
	s.setInitMods(ev, call, 6)
	code := keyCodeOf(key)
	_ = ev.Set("keyCode", vm.ToValue(code))
	_ = ev.Set("which", vm.ToValue(code))
	_ = ev.Set("charCode", vm.ToValue(0))
}

// thisEvent resolves the event an init*Event method was called on
// from `this`; a receiver that is no event is an illegal invocation.
// The prototype methods (installInitEventMethods) and the createEvent
// own properties (newUninitializedEvent) share it, so a method
// borrowed with .call always works on its receiver (Issue #959).
func (s *jswaniSession) thisEvent(call jswani.FunctionCall) (*jswani.Object, *eventState) {
	o, ok := call.This.AsObject()
	if !ok || o == nil {
		panic(s.vm.NewTypeError("Illegal invocation"))
	}
	st := eventStateOf(o)
	if st == nil {
		panic(s.vm.NewTypeError("Illegal invocation"))
	}
	return o, st
}

// installInitEventMethods puts the legacy init*Event methods on
// the event interface prototypes, so constructor-created events
// answer them too (the createEvent events carry own properties
// with the same bodies). The methods resolve the event from
// `this` (thisEvent); anything else is an illegal invocation.
func (s *jswaniSession) installInitEventMethods() {
	p := s.evProtos
	thisEvent := s.thisEvent
	_ = p.event.Set("initEvent", func(call jswani.FunctionCall) jswani.Value {
		_, st := thisEvent(call)
		s.initEventBase(st, call)
		return jswani.Undefined()
	})
	_ = p.custom.Set("initCustomEvent", func(call jswani.FunctionCall) jswani.Value {
		o, st := thisEvent(call)
		s.applyInitCustomEvent(o, st, call)
		return jswani.Undefined()
	})
	_ = p.ui.Set("initUIEvent", func(call jswani.FunctionCall) jswani.Value {
		o, st := thisEvent(call)
		s.applyInitUIEvent(o, st, call)
		return jswani.Undefined()
	})
	_ = p.mouse.Set("initMouseEvent", func(call jswani.FunctionCall) jswani.Value {
		o, st := thisEvent(call)
		s.applyInitMouseEvent(o, st, call)
		return jswani.Undefined()
	})
	_ = p.keyboard.Set("initKeyboardEvent", func(call jswani.FunctionCall) jswani.Value {
		o, st := thisEvent(call)
		s.applyInitKeyboardEvent(o, st, call)
		return jswani.Undefined()
	})
}
