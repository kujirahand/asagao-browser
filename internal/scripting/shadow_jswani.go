//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// shadowState is the minimal Shadow DOM bookkeeping (Issue #541): a
// shadow root is a document fragment outside the host's Children. The
// cascade renders it in place of the host's light children (Issue #198).
type shadowState struct {
	roots     map[*dom.Node]*dom.Node // host element -> shadow root
	hosts     map[*dom.Node]*dom.Node // shadow root -> host element
	modes     map[*dom.Node]string    // host element -> "open" / "closed"
	internals map[*dom.Node]*jswani.Object
}

// installShadow defines attachShadow, shadowRoot and attachInternals on
// the element prototypes. They live on the prototypes (not on each
// wrapper) so that libraries that save and wrap
// HTMLElement.prototype.attachShadow, such as GitHub's invoker
// polyfill, find an original to call.
func installShadow(vm *jswani.Runtime, b *docBinding, ifaces *interfaceSet) {
	st := &shadowState{
		roots:     map[*dom.Node]*dom.Node{},
		hosts:     map[*dom.Node]*dom.Node{},
		modes:     map[*dom.Node]string{},
		internals: map[*dom.Node]*jswani.Object{},
	}
	b.shadow = st
	hostOf := func(this jswani.Value, method string) *dom.Node {
		n := b.nodeOf(this)
		if n == nil || n.IsText() || n.Tag == fragmentTag || n.Tag == commentTag {
			panic(vm.NewTypeError(method + ": illegal invocation"))
		}
		return n
	}
	ifaces.htmlElem.Set("attachShadow", func(call jswani.FunctionCall) jswani.Value {
		n := hostOf(call.This, "attachShadow")
		init, _ := call.Argument(0).AsObject()
		if init == nil {
			panic(vm.NewTypeError("attachShadow: a ShadowRootInit dictionary with a mode is required"))
		}
		mode := ""
		if m := init.Get("mode"); !m.IsZero() && !jswani.IsUndefined(m) {
			mode = m.String()
		}
		if mode != "open" && mode != "closed" {
			panic(vm.NewTypeError("attachShadow: mode must be \"open\" or \"closed\""))
		}
		if st.roots[n] != nil {
			panic(vm.NewTypeError("attachShadow: this element already has a shadow root"))
		}
		root := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
		st.roots[n], st.hosts[root], st.modes[n] = root, n, mode
		n.ShadowRoot, root.ShadowHost = root, n
		return b.wrap(root)
	})
	ifaces.element.DefineAccessorProperty("shadowRoot", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		n := b.nodeOf(call.This)
		if n == nil || st.modes[n] != "open" {
			return jswani.Null()
		}
		return b.wrap(st.roots[n])
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	ifaces.htmlElem.Set("attachInternals", func(call jswani.FunctionCall) jswani.Value {
		n := hostOf(call.This, "attachInternals")
		if o, ok := st.internals[n]; ok {
			return o.Val()
		}
		o := vm.NewObject()
		o.DefineAccessorProperty("shadowRoot", vm.ToValue(func() jswani.Value {
			if r := st.roots[n]; r != nil {
				return b.wrap(r)
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		st.internals[n] = o
		return o.Val()
	})
}

// decorateShadowRoot gives a shadow root wrapper its host accessor.
func (b *docBinding) decorateShadowRoot(vm *jswani.Runtime, o *jswani.Object, n *dom.Node) {
	if b.shadow == nil {
		return
	}
	host, ok := b.shadow.hosts[n]
	if !ok {
		return
	}
	o.DefineAccessorProperty("host", vm.ToValue(func() jswani.Value { return b.wrap(host) }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}
