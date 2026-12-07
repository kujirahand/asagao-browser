//go:build asagao_js

package scripting

import (
	"github.com/grafana/sobek"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// addDisclosureMembers gives <details> and <dialog> wrappers their open
// property (backed by the open attribute) and, for dialogs, returnValue and
// show / showModal / close. The layout reads the attribute directly, so a
// change shows at the next layout.
func (s *sobekSession) addDisclosureMembers(o *sobek.Object, n *dom.Node) {
	if n.Tag != "details" && n.Tag != "dialog" {
		return
	}
	vm := s.vm
	isOpen := func() bool {
		_, ok := n.Attr["open"]
		return ok
	}
	// setOpen reports whether the attribute changed.
	setOpen := func(open bool) bool {
		if isOpen() == open {
			return false
		}
		if open {
			s.b.setAttrMutating(n, "open", "")
		} else {
			s.b.deleteAttrMutating(n, "open")
		}
		return true
	}
	if n.Tag == "details" {
		// The toggle event also fires when the open state changes
		// through setAttribute / removeAttribute, so wrap those members
		// (the generic ones in dom_sobek.go have no session access).
		for _, name := range []string{"setAttribute", "removeAttribute"} {
			orig, ok := sobek.AssertFunction(o.Get(name))
			if !ok {
				continue
			}
			o.Set(name, func(call sobek.FunctionCall) sobek.Value {
				was := isOpen()
				_, _ = orig(sobek.Undefined(), call.Arguments...)
				if isOpen() != was {
					s.fireToggle(n, was)
				}
				return sobek.Undefined()
			})
		}
		o.DefineAccessorProperty("open", vm.ToValue(isOpen), vm.ToValue(func(v bool) {
			was := isOpen()
			if setOpen(v) {
				// The spec queues the toggle event as a task; firing it
				// synchronously keeps the observed state at the change,
				// which is what listeners here can rely on.
				s.fireToggle(n, was)
			}
		}), sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		return
	}
	returnValue := ""
	// modal records an open-as-modal state: modal rendering (backdrop,
	// top layer) is not supported, but the state machine follows the
	// spec, so showModal on an open dialog and show on a modal dialog
	// throw InvalidStateError, as in a browser.
	modal := false
	o.DefineAccessorProperty("open", vm.ToValue(isOpen), vm.ToValue(func(v bool) {
		setOpen(v)
		if !v {
			modal = false
		}
	}), sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	o.DefineAccessorProperty("returnValue", vm.ToValue(func() string { return returnValue }),
		vm.ToValue(func(v string) { returnValue = v }), sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	o.Set("show", func() {
		if modal && isOpen() {
			panic(s.namedError("InvalidStateError", "show: the dialog is already open as a modal dialog"))
		}
		setOpen(true)
	})
	o.Set("showModal", func() {
		if isOpen() {
			panic(s.namedError("InvalidStateError", "showModal: the dialog is already open"))
		}
		setOpen(true)
		modal = true
	})
	o.Set("close", func(call sobek.FunctionCall) sobek.Value {
		if !isOpen() {
			return sobek.Undefined()
		}
		setOpen(false)
		modal = false
		if a := call.Argument(0); !sobek.IsUndefined(a) {
			returnValue = a.String()
		}
		s.fireOpts("close", n, new(bool), new(bool), false)
		return sobek.Undefined()
	})
}
