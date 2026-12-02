//go:build asagao_js

package scripting

import (
	"github.com/dop251/goja"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// addDisclosureMembers gives <details> and <dialog> wrappers their open
// property (backed by the open attribute) and, for dialogs, returnValue and
// show / showModal / close. The layout reads the attribute directly, so a
// change shows at the next layout.
func (s *gojaSession) addDisclosureMembers(o *goja.Object, n *dom.Node) {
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
			setAttr(n, "open", "")
		} else {
			delete(n.Attr, "open")
		}
		return true
	}
	if n.Tag == "details" {
		// The toggle event also fires when the open state changes
		// through setAttribute / removeAttribute, so wrap those members
		// (the generic ones in dom_goja.go have no session access).
		for _, name := range []string{"setAttribute", "removeAttribute"} {
			orig, ok := goja.AssertFunction(o.Get(name))
			if !ok {
				continue
			}
			o.Set(name, func(call goja.FunctionCall) goja.Value {
				was := isOpen()
				_, _ = orig(goja.Undefined(), call.Arguments...)
				if isOpen() != was {
					s.fireOpts("toggle", n, new(bool), new(bool), false)
				}
				return goja.Undefined()
			})
		}
		o.DefineAccessorProperty("open", vm.ToValue(isOpen), vm.ToValue(func(v bool) {
			if setOpen(v) {
				// The spec queues the toggle event as a task; firing it
				// synchronously keeps the observed state at the change,
				// which is what listeners here can rely on.
				s.fireOpts("toggle", n, new(bool), new(bool), false)
			}
		}), goja.FLAG_FALSE, goja.FLAG_TRUE)
		return
	}
	returnValue := ""
	o.DefineAccessorProperty("open", vm.ToValue(isOpen), vm.ToValue(func(v bool) { setOpen(v) }),
		goja.FLAG_FALSE, goja.FLAG_TRUE)
	o.DefineAccessorProperty("returnValue", vm.ToValue(func() string { return returnValue }),
		vm.ToValue(func(v string) { returnValue = v }), goja.FLAG_FALSE, goja.FLAG_TRUE)
	// Modal rendering (backdrop, top layer) is not supported: showModal is
	// show.
	o.Set("show", func() { setOpen(true) })
	o.Set("showModal", func() { setOpen(true) })
	o.Set("close", func(call goja.FunctionCall) goja.Value {
		if !isOpen() {
			return goja.Undefined()
		}
		setOpen(false)
		if a := call.Argument(0); !goja.IsUndefined(a) {
			returnValue = a.String()
		}
		s.fireOpts("close", n, new(bool), new(bool), false)
		return goja.Undefined()
	})
}
