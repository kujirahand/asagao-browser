//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/grafana/sobek"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

// defineFormControlMembers exposes standard DOM properties (value, checked,
// disabled, name, type, placeholder, selected) on form controls. Range inputs
// get their specialized snapping value accessor from addRangeMembers instead.
func defineFormControlMembers(vm *sobek.Runtime, o *sobek.Object, doc *dom.Document, n *dom.Node, b *docBinding) {
	strAttr := func(prop, attr string) {
		o.DefineAccessorProperty(prop,
			vm.ToValue(func() string { return n.Attr[attr] }),
			vm.ToValue(func(v sobek.Value) { b.setAttrMutating(n, attr, legacyNullToEmpty(v)) }),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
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
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
	}

	liveValue := func() {
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string { return form.ControlValue(n) }),
			vm.ToValue(func(v sobek.Value) {
				value := legacyNullToEmpty(v)
				n.FormValue = &value
			}),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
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
				vm.ToValue(func(v sobek.Value) { b.setAttrMutating(n, "value", legacyNullToEmpty(v)) }),
				sobek.FLAG_TRUE, sobek.FLAG_TRUE)
		case "button", "submit", "reset", "image", "hidden":
			strAttr("value", "value")
		case "file":
			// File selection is unavailable to scripts.
			o.DefineAccessorProperty("value", vm.ToValue(func() string { return "" }),
				nil, sobek.FLAG_TRUE, sobek.FLAG_TRUE)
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
			vm.ToValue(func(v sobek.Value) { b.setAttrMutating(n, "type", legacyNullToEmpty(v)) }),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
		strAttr("name", "name")
		strAttr("placeholder", "placeholder")
		boolAttr("disabled", "disabled")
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
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)

	case "textarea":
		liveValue()
		o.DefineAccessorProperty("defaultValue",
			vm.ToValue(func() string { return textContent(n) }),
			vm.ToValue(func(v sobek.Value) { b.setTextContentMutating(n, legacyNullToEmpty(v)) }),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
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
			vm.ToValue(func(v sobek.Value) { b.setAttrMutating(n, "type", legacyNullToEmpty(v)) }),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
		strAttr("name", "name")
		boolAttr("disabled", "disabled")

	case "option":
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string { return form.OptionValue(n) }),
			vm.ToValue(func(v sobek.Value) { b.setAttrMutating(n, "value", legacyNullToEmpty(v)) }),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
		o.DefineAccessorProperty("selected",
			vm.ToValue(func() bool { return form.OptionSelected(n) }),
			vm.ToValue(func(v bool) { form.SetOptionSelected(n, v) }),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
		boolAttr("disabled", "disabled")

	case "select":
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string {
				if opts := form.SelectedOptions(n); len(opts) > 0 {
					return form.OptionValue(opts[0])
				}
				return ""
			}),
			vm.ToValue(func(v sobek.Value) { form.SetSelectValue(n, v.String()) }),
			sobek.FLAG_TRUE, sobek.FLAG_TRUE)
		strAttr("name", "name")
		boolAttr("disabled", "disabled")
	}
}

func legacyNullToEmpty(v sobek.Value) string {
	if v == nil || sobek.IsNull(v) {
		return ""
	}
	return v.String()
}
