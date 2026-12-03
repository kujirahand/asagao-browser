//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/dop251/goja"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// defineFormControlMembers exposes standard DOM properties (value, checked,
// disabled, name, type, placeholder, selected) on form controls. Range inputs
// get their specialized snapping value accessor from addRangeMembers instead.
func defineFormControlMembers(vm *goja.Runtime, o *goja.Object, n *dom.Node) {
	strAttr := func(prop, attr string) {
		o.DefineAccessorProperty(prop,
			vm.ToValue(func() string { return n.Attr[attr] }),
			vm.ToValue(func(v goja.Value) { setAttr(n, attr, legacyNullToEmpty(v)) }),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
	}
	boolAttr := func(prop, attr string) {
		o.DefineAccessorProperty(prop,
			vm.ToValue(func() bool {
				_, ok := n.Attr[attr]
				return ok
			}),
			vm.ToValue(func(v bool) {
				if v {
					setAttr(n, attr, "")
				} else {
					delete(n.Attr, attr)
				}
			}),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
	}

	switch n.Tag {
	case "input":
		if strings.ToLower(strings.TrimSpace(n.Attr["type"])) != "range" {
			strAttr("value", "value")
			strAttr("defaultValue", "value")
		}
		o.DefineAccessorProperty("type",
			vm.ToValue(func() string {
				if t := strings.TrimSpace(n.Attr["type"]); t != "" {
					return strings.ToLower(t)
				}
				return "text"
			}),
			vm.ToValue(func(v goja.Value) { setAttr(n, "type", legacyNullToEmpty(v)) }),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
		strAttr("name", "name")
		strAttr("placeholder", "placeholder")
		boolAttr("disabled", "disabled")
		boolAttr("checked", "checked")

	case "textarea":
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string { return textContent(n) }),
			vm.ToValue(func(v goja.Value) { setTextContent(n, legacyNullToEmpty(v)) }),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
		o.DefineAccessorProperty("defaultValue",
			vm.ToValue(func() string { return textContent(n) }),
			vm.ToValue(func(v goja.Value) { setTextContent(n, legacyNullToEmpty(v)) }),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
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
			vm.ToValue(func(v goja.Value) { setAttr(n, "type", legacyNullToEmpty(v)) }),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
		strAttr("name", "name")
		boolAttr("disabled", "disabled")

	case "option":
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string { return optionElementValue(n) }),
			vm.ToValue(func(v goja.Value) { setAttr(n, "value", legacyNullToEmpty(v)) }),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
		boolAttr("selected", "selected")
		boolAttr("disabled", "disabled")

	case "select":
		o.DefineAccessorProperty("value",
			vm.ToValue(func() string {
				opts := collectOptions(n)
				for _, opt := range opts {
					if _, ok := opt.Attr["selected"]; ok {
						return optionElementValue(opt)
					}
				}
				if len(opts) > 0 {
					return optionElementValue(opts[0])
				}
				return ""
			}),
			vm.ToValue(func(v goja.Value) {
				target := legacyNullToEmpty(v)
				opts := collectOptions(n)
				matched := false
				for _, opt := range opts {
					if !matched && optionElementValue(opt) == target {
						setAttr(opt, "selected", "")
						matched = true
					} else {
						delete(opt.Attr, "selected")
					}
				}
			}),
			goja.FLAG_TRUE, goja.FLAG_TRUE)
		strAttr("name", "name")
		boolAttr("disabled", "disabled")
	}
}

func legacyNullToEmpty(v goja.Value) string {
	if v == nil || goja.IsNull(v) {
		return ""
	}
	return v.String()
}

func optionElementValue(opt *dom.Node) string {
	if v, ok := opt.Attr["value"]; ok {
		return v
	}
	return textContent(opt)
}

func collectOptions(n *dom.Node) []*dom.Node {
	var out []*dom.Node
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		for _, c := range x.Children {
			if c.Tag == "option" {
				out = append(out, c)
			} else if !c.IsText() {
				walk(c)
			}
		}
	}
	walk(n)
	return out
}
