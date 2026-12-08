//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/grafana/sobek"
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
// installEvents, after installDocument, so s.b.doc exists.
func (s *sobekSession) installCreateEvent() {
	vm := s.vm
	p := s.evProtos
	_ = s.b.doc.Set("createEvent", func(call sobek.FunctionCall) sobek.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("Failed to execute 'createEvent' on 'Document': 1 argument required, but only 0 present."))
		}
		name := call.Argument(0).String()
		// The interface name is matched ASCII case-insensitively, and
		// the plural forms older pages use ("MouseEvents") are
		// accepted along with the interface names.
		var kind string
		var proto *sobek.Object
		switch strings.ToLower(name) {
		case "event", "htmlevents", "svgevents":
			kind, proto = "event", p.event
		case "uievent", "uievents":
			kind, proto = "ui", p.ui
		case "mouseevent", "mouseevents":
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
		return s.newUninitializedEvent(kind, proto)
	})
}

// newUninitializedEvent builds the event createEvent returns: type
// "", not bubbling, not cancelable, untrusted, with the zero state of
// the interface's own properties and its init*Event methods.
func (s *sobekSession) newUninitializedEvent(kind string, proto *sobek.Object) *sobek.Object {
	vm := s.vm
	props := map[string]sobek.Value{}
	if kind == "ui" || kind == "mouse" || kind == "keyboard" {
		props["view"] = sobek.Null()
		props["detail"] = vm.ToValue(0)
	}
	if kind == "mouse" {
		for _, k := range []string{"screenX", "screenY", "clientX", "clientY", "pageX", "pageY", "offsetX", "offsetY", "button", "buttons"} {
			props[k] = vm.ToValue(0)
		}
		props["relatedTarget"] = sobek.Null()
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
		props["detail"] = sobek.Null()
	}
	ev, st := s.newEvent(nil, "", false, false, proto, props)
	if kind == "mouse" || kind == "keyboard" {
		// Unlike the constructors' fixed modifierStateValue, this
		// reads the event's own flags per call, because initMouseEvent
		// / initKeyboardEvent change them after creation.
		_ = ev.Set("getModifierState", func(call sobek.FunctionCall) sobek.Value {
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
			return vm.ToValue(v != nil && v.ToBoolean())
		})
	}

	// arg helpers: a missing argument is undefined, which the legacy
	// init methods treat as the zero value rather than an error.
	str := func(v sobek.Value) string {
		if v == nil || sobek.IsUndefined(v) {
			return ""
		}
		return v.String()
	}
	num := func(v sobek.Value) float64 {
		if v == nil || sobek.IsUndefined(v) {
			return 0
		}
		return v.ToFloat()
	}
	orNull := func(v sobek.Value) sobek.Value {
		if v == nil || sobek.IsUndefined(v) {
			return sobek.Null()
		}
		return v
	}
	// initBase applies the shared (type, bubbles, cancelable) part and
	// reports false when the event is being dispatched, in which case
	// the DOM spec makes the init method do nothing at all.
	initBase := func(call sobek.FunctionCall) bool {
		if st.dispatching {
			return false
		}
		st.typ = str(call.Argument(0))
		st.bubbles = call.Argument(1).ToBoolean()
		st.cancelable = call.Argument(2).ToBoolean()
		// Re-initializing starts the event over, as in browsers:
		// a canceled flag or a stop request from an earlier
		// dispatch does not carry into the next one.
		st.prevented, st.stop, st.stopImm = false, false, false
		return true
	}
	setMods := func(call sobek.FunctionCall, first int) {
		for i, k := range []string{"ctrlKey", "altKey", "shiftKey", "metaKey"} {
			_ = ev.Set(k, call.Argument(first+i).ToBoolean())
		}
	}

	_ = ev.Set("initEvent", func(call sobek.FunctionCall) sobek.Value {
		initBase(call)
		return sobek.Undefined()
	})
	if kind == "event" {
		return ev
	}
	if kind == "custom" {
		_ = ev.Set("initCustomEvent", func(call sobek.FunctionCall) sobek.Value {
			if initBase(call) {
				_ = ev.Set("detail", orNull(call.Argument(3)))
			}
			return sobek.Undefined()
		})
		return ev
	}

	_ = ev.Set("initUIEvent", func(call sobek.FunctionCall) sobek.Value {
		if initBase(call) {
			_ = ev.Set("view", orNull(call.Argument(3)))
			_ = ev.Set("detail", vm.ToValue(int64(num(call.Argument(4)))))
		}
		return sobek.Undefined()
	})
	switch kind {
	case "mouse":
		_ = ev.Set("initMouseEvent", func(call sobek.FunctionCall) sobek.Value {
			if !initBase(call) {
				return sobek.Undefined()
			}
			_ = ev.Set("view", orNull(call.Argument(3)))
			_ = ev.Set("detail", vm.ToValue(int64(num(call.Argument(4)))))
			_ = ev.Set("screenX", vm.ToValue(num(call.Argument(5))))
			_ = ev.Set("screenY", vm.ToValue(num(call.Argument(6))))
			cx, cy := num(call.Argument(7)), num(call.Argument(8))
			_ = ev.Set("clientX", vm.ToValue(cx))
			_ = ev.Set("clientY", vm.ToValue(cy))
			// As in the constructor, page and offset coordinates
			// follow the client coordinates.
			_ = ev.Set("pageX", vm.ToValue(cx))
			_ = ev.Set("pageY", vm.ToValue(cy))
			_ = ev.Set("offsetX", vm.ToValue(cx))
			_ = ev.Set("offsetY", vm.ToValue(cy))
			setMods(call, 9)
			_ = ev.Set("button", vm.ToValue(int64(num(call.Argument(13)))))
			_ = ev.Set("relatedTarget", orNull(call.Argument(14)))
			return sobek.Undefined()
		})
	case "keyboard":
		_ = ev.Set("initKeyboardEvent", func(call sobek.FunctionCall) sobek.Value {
			if !initBase(call) {
				return sobek.Undefined()
			}
			_ = ev.Set("view", orNull(call.Argument(3)))
			key := str(call.Argument(4))
			_ = ev.Set("key", vm.ToValue(key))
			_ = ev.Set("location", vm.ToValue(int64(num(call.Argument(5)))))
			setMods(call, 6)
			code := keyCodeOf(key)
			_ = ev.Set("keyCode", vm.ToValue(code))
			_ = ev.Set("which", vm.ToValue(code))
			_ = ev.Set("charCode", vm.ToValue(0))
			return sobek.Undefined()
		})
	}
	return ev
}
