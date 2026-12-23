//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

// Activation behavior (Issue #881). The DOM dispatch algorithm picks
// one activation target for a script-dispatched click — the first
// node on the propagation path (the target alone when the event does
// not bubble) that has activation behavior — runs its
// legacy-pre-activation behavior before the listeners, and after the
// dispatch either its activation behavior (not canceled) or its
// legacy-canceled-activation behavior (canceled). The HTML standard
// defines the behaviors per element: checkable inputs toggle, links
// navigate, labels forward the click, submit / reset buttons submit
// or reset their form and summary toggles its details.
//
// Only untrusted MouseEvent clicks (element.click(), dispatchEvent of
// a MouseEvent) come through here. Host clicks are trusted and the
// viewer runs their default actions itself, so activating them here
// too would follow a link or submit a form twice.

type activationKind int

const (
	actNone activationKind = iota
	actCheckable
	actLink
	actLabel
	actSubmit
	actReset
	actSummary
)

// activation is the state of one activation between the
// pre-activation step and the post-dispatch step.
type activation struct {
	kind   activationKind
	node   *dom.Node // the activation target
	target *dom.Node // the event's original target
	// changed and restore are the checkable input's toggle result:
	// whether the state flipped, and how to undo it.
	changed bool
	restore func()
}

// inputTypeOf returns the normalized type attribute of an input.
func inputTypeOf(n *dom.Node) string {
	return strings.ToLower(strings.TrimSpace(n.Attr["type"]))
}

// activationKindOf reports which activation behavior n has, if any.
func activationKindOf(n *dom.Node) activationKind {
	if n == nil || n.IsText() {
		return actNone
	}
	switch n.Tag {
	case "input":
		switch inputTypeOf(n) {
		case "checkbox", "radio":
			return actCheckable
		case "submit", "image":
			return actSubmit
		case "reset":
			return actReset
		}
	case "button":
		if form.IsSubmitButton(n) {
			return actSubmit
		}
		if isResetButton(n) {
			return actReset
		}
	case "a", "area":
		if _, ok := n.Attr["href"]; ok {
			return actLink
		}
	case "label":
		return actLabel
	case "summary":
		if isDetailsSummary(n) {
			return actSummary
		}
	}
	return actNone
}

// isResetButton reports whether n is an input or button of type reset.
func isResetButton(n *dom.Node) bool {
	switch n.Tag {
	case "input", "button":
		return inputTypeOf(n) == "reset"
	}
	return false
}

// isDetailsSummary reports whether n is the summary for its parent
// details: the parent is a details element and n is its first
// summary child.
func isDetailsSummary(n *dom.Node) bool {
	p := n.Parent
	if p == nil || p.Tag != "details" {
		return false
	}
	for _, c := range p.Children {
		if c.Tag == "summary" && !c.IsText() {
			return c == n
		}
	}
	return false
}

// beginActivation picks the activation target of a click dispatch
// over path ([0] is the target) and runs its legacy-pre-activation
// behavior. It returns nil when the event does not activate anything:
// it is not an untrusted MouseEvent click, or no node on the
// considered path has activation behavior.
func (s *jswaniSession) beginActivation(st *eventState, target *dom.Node, path []*dom.Node) *activation {
	if st.typ != "click" || !st.mouse || st.trusted {
		return nil
	}
	limit := len(path)
	if !st.bubbles && limit > 1 {
		limit = 1
	}
	for _, n := range path[:limit] {
		if n == s.docNode || n == s.winNode {
			continue
		}
		kind := activationKindOf(n)
		if kind == actNone {
			continue
		}
		act := &activation{kind: kind, node: n, target: target, restore: func() {}}
		if kind == actCheckable {
			act.changed, act.restore = preClickToggle(s.doc, n, inputTypeOf(n))
			s.stylesDirty = true
		}
		return act
	}
	return nil
}

// finishActivation runs the post-dispatch step: the
// legacy-canceled-activation behavior when the click was canceled,
// the activation behavior otherwise. The caller runs it only after
// the dispatch has fully ended (eventPhase 0, no currentTarget).
func (s *jswaniSession) finishActivation(act *activation, canceled bool) {
	if act == nil {
		return
	}
	n := act.node
	if canceled {
		if act.kind == actCheckable {
			act.restore()
			s.stylesDirty = true
		}
		return
	}
	switch act.kind {
	case actCheckable:
		if !act.changed {
			return
		}
		// The toggle survived the click: count it as a document
		// change for settle.
		s.docMutations++
		// input and change fire only for a connected element; a
		// disabled state set by a click listener does not suppress
		// them (the checkbox's activation behavior has no such check).
		if !shadowConnectedTo(n, s.b.root) {
			return
		}
		s.fire("input", n, new(bool), new(bool))
		s.fire("change", n, new(bool), new(bool))
	case actLink:
		href := strings.TrimSpace(n.Attr["href"])
		if len(href) >= len("javascript:") && strings.EqualFold(href[:len("javascript:")], "javascript:") {
			s.runJavaScriptURL(href[len("javascript:"):])
			return
		}
		s.activateLink(n)
	case actLabel:
		s.activateLabel(act)
	case actSubmit:
		// Listeners may have changed the button: check again.
		if !form.IsSubmitButton(n) || form.Disabled(n) {
			return
		}
		f := form.Owner(s.doc, n)
		if f == nil || !shadowConnectedTo(f, s.b.root) {
			return
		}
		if s.dispatchSubmit(f) {
			return
		}
		s.requestSubmitForm(f, n)
	case actReset:
		if !isResetButton(n) || form.Disabled(n) {
			return
		}
		f := form.Owner(s.doc, n)
		if f == nil || !shadowConnectedTo(f, s.b.root) {
			return
		}
		prevented := false
		s.fireFormEvent("reset", f, new(bool), &prevented)
		if prevented {
			return
		}
		s.resetForm(f)
	case actSummary:
		details := n.Parent
		if details == nil || details.Tag != "details" {
			return
		}
		// Same as the details open setter (disclosure_jswani.go): the
		// attribute changes with a mutation record and the toggle
		// event is queued as a coalescing task.
		_, wasOpen := details.Attr["open"]
		if wasOpen {
			s.b.deleteAttrMutating(details, "open")
		} else {
			s.b.setAttrMutating(details, "open", "")
		}
		s.stylesDirty = true
		s.docMutations++
		s.queueToggle(details, wasOpen)
	}
}

// activateLabel is a label's activation behavior: unless the click
// was aimed at interactive content inside the label (or at the
// labeled control itself), the click is forwarded to the labeled
// control.
func (s *jswaniSession) activateLabel(act *activation) {
	label := act.node
	ctrl := labelTargetNode(s.b.root, label)
	if ctrl == nil || ctrl == label {
		return
	}
	for m := act.target; m != nil && m != label; m = m.Parent {
		if m == ctrl || interactiveContent(m) {
			return
		}
	}
	s.elementClick(ctrl)
}

// interactiveContent reports whether n is interactive content in the
// sense of the label activation rule.
func interactiveContent(n *dom.Node) bool {
	if n.IsText() {
		return false
	}
	switch n.Tag {
	case "a", "area":
		_, ok := n.Attr["href"]
		return ok
	case "input":
		return inputTypeOf(n) != "hidden"
	case "img":
		_, ok := n.Attr["usemap"]
		return ok
	case "audio", "video":
		_, ok := n.Attr["controls"]
		return ok
	case "button", "details", "embed", "iframe", "label", "select", "summary", "textarea":
		return true
	}
	return false
}

// runJavaScriptURL evaluates the code of a javascript: link in the
// page's context. Unlike a navigation to a javascript: URL, a string
// result does not replace the document.
func (s *jswaniSession) runJavaScriptURL(raw string) {
	code := raw
	if dec, err := url.PathUnescape(raw); err == nil {
		code = dec
	}
	if _, err := s.vm.RunScript("javascript:", code); err != nil {
		s.log("error", "javascript: URL: "+formatJSError(err))
	}
	s.jobDirty = true
}

// resetForm runs the reset algorithm over the listed elements of f:
// each control goes back to its markup default. A select's default
// selection is derived from the option attributes by the form
// package once the overrides are cleared.
func (s *jswaniSession) resetForm(f *dom.Node) {
	for _, el := range listedFormElements(f) {
		switch el.Tag {
		case "input":
			_, checked := el.Attr["checked"]
			el.FormChecked = &checked
			el.FormValue = nil
		case "textarea":
			el.FormValue = nil
		case "select":
			var walk func(m *dom.Node)
			walk = func(m *dom.Node) {
				for _, c := range m.Children {
					if c.Tag == "option" {
						c.FormSelected = nil
					}
					walk(c)
				}
			}
			walk(el)
		}
	}
	s.stylesDirty = true
	s.docMutations++
}
