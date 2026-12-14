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
	}
}

func legacyNullToEmpty(v jswani.Value) string {
	if v.IsZero() || jswani.IsNull(v) {
		return ""
	}
	return v.String()
}
