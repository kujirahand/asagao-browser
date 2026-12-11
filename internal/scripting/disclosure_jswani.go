//go:build asagao_js

package scripting

import (
	"sync/atomic"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// modalSeqCounter hands out the DialogModalSeq values that order modal
// dialogs in the top layer. It is global (not per session) so values stay
// comparable wherever they are read; only their relative order matters.
var modalSeqCounter atomic.Int64

// addDisclosureMembers gives <details> and <dialog> wrappers their open
// property (backed by the open attribute) and, for dialogs, returnValue and
// show / showModal / close. The layout reads the attribute directly, so a
// change shows at the next layout.
func (s *jswaniSession) addDisclosureMembers(o *jswani.Object, n *dom.Node) {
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
		// (the generic ones in dom_jswani.go have no session access).
		for _, name := range []string{"setAttribute", "removeAttribute"} {
			orig, ok := jswani.AssertFunction(o.Get(name))
			if !ok {
				continue
			}
			o.Set(name, func(call jswani.FunctionCall) jswani.Value {
				was := isOpen()
				_, _ = orig(jswani.Undefined(), call.Arguments...)
				if isOpen() != was {
					s.queueToggle(n, was)
				}
				return jswani.Undefined()
			})
		}
		o.DefineAccessorProperty("open", vm.ToValue(isOpen), vm.ToValue(func(v bool) {
			was := isOpen()
			if setOpen(v) {
				// The toggle event is a task that coalesces changes made
				// before it runs (Issue #198), as in the HTML standard.
				s.queueToggle(n, was)
			}
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		return
	}
	returnValue := ""
	// The open-as-modal state lives on the node (dom.Node.DialogModal) so
	// the cascade and layout can position the dialog and draw its
	// backdrop. The state machine follows the spec: showModal on an open
	// dialog and show on a modal dialog throw InvalidStateError, as in a
	// browser.
	o.DefineAccessorProperty("open", vm.ToValue(isOpen), vm.ToValue(func(v bool) {
		setOpen(v)
		if !v {
			n.DialogModal = false
			n.DialogModalSeq = 0
		}
	}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	o.DefineAccessorProperty("returnValue", vm.ToValue(func() string { return returnValue }),
		vm.ToValue(func(v string) { returnValue = v }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	o.Set("show", func() {
		if n.DialogModal && isOpen() {
			panic(s.namedError("InvalidStateError", "show: the dialog is already open as a modal dialog"))
		}
		setOpen(true)
	})
	o.Set("showModal", func() {
		if isOpen() {
			panic(s.namedError("InvalidStateError", "showModal: the dialog is already open"))
		}
		setOpen(true)
		n.DialogModal = true
		n.DialogModalSeq = modalSeqCounter.Add(1)
	})
	o.Set("close", func(call jswani.FunctionCall) jswani.Value {
		if !isOpen() {
			return jswani.Undefined()
		}
		if a := call.Argument(0); !jswani.IsUndefined(a) {
			returnValue = a.String()
		}
		s.closeDialog(n)
		return jswani.Undefined()
	})
	o.Set("requestClose", func(call jswani.FunctionCall) jswani.Value {
		// returnValue is a closure local, so apply the argument here,
		// just before closing; a canceled request leaves it unchanged.
		s.requestClose(n, func() {
			if a := call.Argument(0); !jswani.IsUndefined(a) {
				returnValue = a.String()
			}
		})
		return jswani.Undefined()
	})
}

// closeDialog closes an open dialog: it removes the open attribute,
// leaves the modal state and fires close. It does nothing for a closed
// dialog. Loop goroutine only.
func (s *jswaniSession) closeDialog(n *dom.Node) {
	if _, ok := n.Attr["open"]; !ok {
		return
	}
	s.b.deleteAttrMutating(n, "open")
	n.DialogModal = false
	n.DialogModalSeq = 0
	s.fireOpts("close", n, new(bool), new(bool), false)
}

// requestClose is the HTML requestClose() algorithm: a closed
// dialog is left alone, otherwise a cancelable cancel event fires and the
// dialog closes unless a listener prevented it. beforeClose, when non-nil,
// runs just before closing. It reports whether the dialog closed. Loop
// goroutine only.
func (s *jswaniSession) requestClose(n *dom.Node, beforeClose func()) bool {
	if _, ok := n.Attr["open"]; !ok {
		return false
	}
	var prevented bool
	s.fireOpts("cancel", n, new(bool), &prevented, false)
	if prevented {
		return false
	}
	if _, ok := n.Attr["open"]; !ok {
		// A cancel listener already closed the dialog.
		return false
	}
	if beforeClose != nil {
		beforeClose()
	}
	s.closeDialog(n)
	return true
}

// requestCloseDialogHost runs requestClose as a job for a host that
// asked to close a dialog (Escape in the viewer) and waits for it.
func (s *jswaniSession) requestCloseDialogHost(n *dom.Node) bool {
	if n == nil {
		return false
	}
	closed := false
	s.submit(func() {
		s.runJobMaybe(func() bool {
			closed = s.requestClose(n, nil)
			return closed
		})
	})
	return closed
}
