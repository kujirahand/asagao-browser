//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

// defineFormControlMembers exposes standard DOM properties (value, checked,
// disabled, name, type, placeholder, selected) on form controls. Range inputs
// get their specialized snapping value accessor from addRangeMembers instead.
func defineFormControlMembers(vm *jswani.Runtime, o *jswani.Object, doc *dom.Document, n *dom.Node, b *docBinding) {
	strAttr := func(prop, attr string) {
		o.DefineAccessorProperty(prop,
			vm.ToValue(func() string { return n.Attr[attr] }),
			vm.ToValue(func(v jswani.Value) { b.setAttrMutating(n, attr, legacyNullToEmpty(v)) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
	boolAttr := func(prop, attr string) {
		o.DefineAccessorProperty(prop,
			vm.ToValue(func() bool {
				_, ok := n.Attr[attr]
				return ok
			}),
			vm.ToValue(func(v bool) {
				if v {
					b.setAttrMutating(n, attr, "")
				} else {
					b.deleteAttrMutating(n, attr)
				}
			}),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}

	// urlAttr reflects a URL attribute: the getter resolves it against the
	// document base ("" when absent), the setter writes the attribute.
	urlAttr := func(prop, attr string) {
		o.DefineAccessorProperty(prop,
			vm.ToValue(func() string {
				raw, ok := n.Attr[attr]
				if !ok {
					return ""
				}
				if b.resolveHref == nil {
					return raw
				}
				return b.resolveHref(raw)
			}),
			vm.ToValue(func(v jswani.Value) { b.setAttrMutating(n, attr, legacyNullToEmpty(v)) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
	// methodAttr reflects a method attribute as a lower-cased string,
	// "get" when absent.
	methodAttr := func(prop, attr string) {
		o.DefineAccessorProperty(prop,
			vm.ToValue(func() string {
				if m := strings.ToLower(strings.TrimSpace(n.Attr[attr])); m != "" {
					return m
				}
				return "get"
			}),
			vm.ToValue(func(v jswani.Value) { b.setAttrMutating(n, attr, legacyNullToEmpty(v)) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
	// submitterOverrides defines the form* attributes a submit button uses
	// to override its form's settings (read by form.Build).
	submitterOverrides := func() {
		urlAttr("formAction", "formaction")
		methodAttr("formMethod", "formmethod")
		strAttr("formTarget", "formtarget")
		strAttr("formEnctype", "formenctype")
		boolAttr("formNoValidate", "formnovalidate")
	}

	liveValue := func() {
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string { return form.ControlValue(n) }),
			vm.ToValue(func(v jswani.Value) {
				value := legacyNullToEmpty(v)
				n.FormValue = &value
			}),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
	// The form-associated elements share two members: the form
	// property (the element's form owner) and checkValidity /
	// reportValidity, answered from the value-missing slice of
	// constraint validation below (Issue #866).
	switch n.Tag {
	case "button", "fieldset", "input", "object", "output", "select", "textarea":
		o.DefineAccessorProperty("form",
			vm.ToValue(func() jswani.Value {
				if owner := formOwnerOf(n); owner != nil {
					return b.wrap(owner)
				}
				return jswani.Null()
			}),
			jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		o.Set("checkValidity", func() bool { return !controlInvalid(n) })
		o.Set("reportValidity", func() bool { return !controlInvalid(n) })
	}
	switch n.Tag {
	case "input":
		strAttr("defaultValue", "value")
		switch strings.ToLower(strings.TrimSpace(n.Attr["type"])) {
		case "range":
			// Defined by addRangeMembers.
		case "checkbox", "radio":
			o.DefineAccessorProperty("value",
				vm.ToValue(func() string {
					if v, ok := n.Attr["value"]; ok {
						return v
					}
					return "on"
				}),
				vm.ToValue(func(v jswani.Value) { b.setAttrMutating(n, "value", legacyNullToEmpty(v)) }),
				jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		case "button", "submit", "reset", "image", "hidden":
			strAttr("value", "value")
		case "file":
			// File selection is unavailable to scripts.
			o.DefineAccessorProperty("value", vm.ToValue(func() string { return "" }),
				jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		default:
			liveValue()
		}
		o.DefineAccessorProperty("type",
			vm.ToValue(func() string {
				if t := strings.TrimSpace(n.Attr["type"]); t != "" {
					return strings.ToLower(t)
				}
				return "text"
			}),
			vm.ToValue(func(v jswani.Value) { b.setAttrMutating(n, "type", legacyNullToEmpty(v)) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		strAttr("name", "name")
		strAttr("placeholder", "placeholder")
		boolAttr("disabled", "disabled")
		boolAttr("required", "required")
		submitterOverrides()
		o.DefineAccessorProperty("checked",
			vm.ToValue(func() bool {
				if strings.EqualFold(n.Attr["type"], "radio") {
					if form.NewState(doc).Checked(n) {
						return true
					}
					// A radio outside the document tree (a detached
					// subtree or a clone) has no entry in the
					// document's form state; answer from the node
					// itself, as for a parentless node before.
					if doc == nil || doc.Body == nil || !connectedTo(n, doc.Body) {
						return form.Checked(n)
					}
					return false
				}
				return form.Checked(n)
			}),
			vm.ToValue(func(v bool) {
				if strings.EqualFold(n.Attr["type"], "radio") {
					form.NewState(doc).SetChecked(n, v)
				} else {
					n.FormChecked = &v
				}
				if b.onFormStateChange != nil {
					b.onFormStateChange()
				}
			}),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)

	case "textarea":
		liveValue()
		o.DefineAccessorProperty("defaultValue",
			vm.ToValue(func() string { return textContent(n) }),
			vm.ToValue(func(v jswani.Value) { b.setTextContentMutating(n, legacyNullToEmpty(v)) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		strAttr("name", "name")
		strAttr("placeholder", "placeholder")
		boolAttr("disabled", "disabled")
		boolAttr("required", "required")

	case "button":
		strAttr("value", "value")
		o.DefineAccessorProperty("type",
			vm.ToValue(func() string {
				if t := strings.TrimSpace(n.Attr["type"]); t != "" {
					return strings.ToLower(t)
				}
				return "submit"
			}),
			vm.ToValue(func(v jswani.Value) { b.setAttrMutating(n, "type", legacyNullToEmpty(v)) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		strAttr("name", "name")
		boolAttr("disabled", "disabled")
		submitterOverrides()

	case "form":
		// Reflect the form's IDL attributes. Scripts such as Rakuten Tag
		// Manager build a form purely through properties (method, target,
		// action) and call submit(); without reflection the submission
		// falls back to a GET of the document URL in the top frame.
		urlAttr("action", "action")
		methodAttr("method", "method")
		strAttr("target", "target")
		strAttr("name", "name")
		strAttr("acceptCharset", "accept-charset")
		strAttr("enctype", "enctype")
		strAttr("autocomplete", "autocomplete")
		boolAttr("noValidate", "novalidate")

	case "option":
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string { return form.OptionValue(n) }),
			vm.ToValue(func(v jswani.Value) { b.setAttrMutating(n, "value", legacyNullToEmpty(v)) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("selected",
			vm.ToValue(func() bool { return form.OptionSelected(n) }),
			vm.ToValue(func(v bool) { form.SetOptionSelected(n, v) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		boolAttr("disabled", "disabled")

	case "select":
		// HTMLSelectElement.options: the live collection of the
		// select's option descendants (Issue #866).
		if b.liveColl != nil {
			o.DefineAccessorProperty("options",
				vm.ToValue(func() jswani.Value {
					return b.liveColl(func() []*dom.Node {
						var opts []*dom.Node
						var walkOpts func(m *dom.Node)
						walkOpts = func(m *dom.Node) {
							for _, c := range m.Children {
								if c.Tag == "option" {
									opts = append(opts, c)
								} else {
									walkOpts(c)
								}
							}
						}
						walkOpts(n)
						return opts
					})
				}),
				jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		}
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string {
				if opts := form.SelectedOptions(n); len(opts) > 0 {
					return form.OptionValue(opts[0])
				}
				return ""
			}),
			vm.ToValue(func(v jswani.Value) { form.SetSelectValue(n, v.String()) }),
			jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		strAttr("name", "name")
		boolAttr("disabled", "disabled")
		boolAttr("required", "required")
	}
}

func legacyNullToEmpty(v jswani.Value) string {
	if v.IsZero() || jswani.IsNull(v) {
		return ""
	}
	return v.String()
}

// formOwnerOf returns n's form owner, resolved within n's own
// tree: the form element whose id the form attribute names, else
// the nearest ancestor form, else nil. A form attribute naming no
// form element yields nil — the ancestor fallback does not apply
// (Issue #866). Unlike form.Owner it needs no document, so it
// works for elements of detached documents too.
func formOwnerOf(n *dom.Node) *dom.Node {
	if id, ok := n.Attr["form"]; ok {
		if id == "" {
			return nil
		}
		root := n
		for root.Parent != nil {
			root = root.Parent
		}
		var found *dom.Node
		var walk func(m *dom.Node)
		walk = func(m *dom.Node) {
			if found != nil {
				return
			}
			if m.Tag == "form" && m.Attr["id"] == id {
				found = m
				return
			}
			for _, c := range m.Children {
				walk(c)
			}
		}
		walk(root)
		return found
	}
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Tag == "form" {
			return p
		}
	}
	return nil
}

// listedFormElements returns a form's listed elements — the
// form-associated elements whose form owner is form — in tree
// order (the contents of form.elements).
func listedFormElements(formEl *dom.Node) []*dom.Node {
	root := formEl
	for root.Parent != nil {
		root = root.Parent
	}
	var out []*dom.Node
	var walk func(m *dom.Node)
	walk = func(m *dom.Node) {
		switch m.Tag {
		case "button", "fieldset", "input", "object", "output", "select", "textarea":
			if formOwnerOf(m) == formEl {
				out = append(out, m)
			}
		}
		for _, c := range m.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

// controlCandidate reports whether n is a candidate for constraint
// validation: a submittable element that is not barred (disabled,
// or an input of type hidden).
func controlCandidate(n *dom.Node) bool {
	switch n.Tag {
	case "input":
		if strings.ToLower(strings.TrimSpace(n.Attr["type"])) == "hidden" {
			return false
		}
	case "select", "textarea", "button":
	default:
		return false
	}
	_, disabled := n.Attr["disabled"]
	return !disabled
}

// controlValueMissing reports the value-missing validity state of
// a control — the same slice of constraint validation the
// selector engine answers :invalid from (internal/css): a
// required control with no value; for a checkbox, unchecked; for
// a radio, no checked button in the group; for a select, no
// selection or only the placeholder label option selected.
func controlValueMissing(n *dom.Node) bool {
	if _, required := n.Attr["required"]; !required {
		return false
	}
	switch n.Tag {
	case "input":
		switch strings.ToLower(strings.TrimSpace(n.Attr["type"])) {
		case "checkbox":
			return !form.Checked(n)
		case "radio":
			name := n.Attr["name"]
			root := n
			for root.Parent != nil {
				root = root.Parent
			}
			anyChecked, anyRequired := false, false
			var walk func(m *dom.Node)
			walk = func(m *dom.Node) {
				if m.Tag == "input" && strings.ToLower(strings.TrimSpace(m.Attr["type"])) == "radio" && m.Attr["name"] == name {
					if form.Checked(m) {
						anyChecked = true
					}
					if _, req := m.Attr["required"]; req {
						anyRequired = true
					}
				}
				for _, c := range m.Children {
					walk(c)
				}
			}
			walk(root)
			return anyRequired && !anyChecked
		default:
			return form.ControlValue(n) == ""
		}
	case "textarea":
		return form.ControlValue(n) == ""
	case "select":
		var opts []*dom.Node
		var walkOpts func(m *dom.Node)
		walkOpts = func(m *dom.Node) {
			for _, c := range m.Children {
				if c.Tag == "option" {
					opts = append(opts, c)
				} else {
					walkOpts(c)
				}
			}
		}
		walkOpts(n)
		selected := form.SelectedOptions(n)
		if len(selected) == 0 {
			return true
		}
		if len(opts) > 0 && selected[0] == opts[0] && form.OptionValue(opts[0]) == "" {
			return true
		}
	}
	return false
}

// controlInvalid reports whether a control currently fails the
// (value-missing slice of) constraint validation.
func controlInvalid(n *dom.Node) bool {
	return controlCandidate(n) && controlValueMissing(n)
}

// formDataEntriesOf returns the entry list of the form element a
// FormData constructor argument refers to, or nil when the value
// is not a form element.
func (b *docBinding) formDataEntriesOf(v jswani.Value) []formDataEntry {
	fn := b.nodeOf(v)
	if fn == nil || fn.Tag != "form" {
		return nil
	}
	entries := form.Entries(b.document, fn, nil, nil)
	out := make([]formDataEntry, len(entries))
	for i, e := range entries {
		out[i] = formDataEntry{name: e.Name, strVal: e.Value}
	}
	return out
}
