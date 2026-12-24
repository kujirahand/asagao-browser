//go:build asagao_js

package scripting

import (
	"strings"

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
	clonable  map[*dom.Node]bool      // host element -> clonable (Issue #902)
	internals map[*dom.Node]*jswani.Object
}

// validShadowHostNames is the DOM spec's list of local names that
// may host a shadow root without being custom elements (Issue #954).
var validShadowHostNames = map[string]bool{
	"article": true, "aside": true, "blockquote": true, "body": true,
	"div": true, "footer": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "main": true,
	"nav": true, "p": true, "section": true, "span": true,
}

// installShadow defines attachShadow on Element.prototype (with the
// spec's host validation, Issue #954), shadowRoot, and attachInternals
// on HTMLElement.prototype. They live on the prototypes (not on each
// wrapper) so that libraries that save and wrap
// HTMLElement.prototype.attachShadow, such as GitHub's invoker
// polyfill, find an original to call.
func installShadow(vm *jswani.Runtime, b *docBinding, ifaces *interfaceSet) {
	st := &shadowState{
		roots:     map[*dom.Node]*dom.Node{},
		hosts:     map[*dom.Node]*dom.Node{},
		modes:     map[*dom.Node]string{},
		clonable:  map[*dom.Node]bool{},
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
	ifaces.element.Set("attachShadow", func(call jswani.FunctionCall) jswani.Value {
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
		// The "attach a shadow root" steps (Issue #954): the host
		// must be an HTML-namespace element whose local name is a
		// valid shadow host name or a valid custom element name,
		// and it must not already host a shadow root. All three
		// failures are NotSupportedError DOMExceptions.
		if n.NS != nsXHTML {
			panic(b.domExc("NotSupportedError", "Failed to execute 'attachShadow' on 'Element': this element is not in the HTML namespace."))
		}
		local := n.Tag
		if n.Prefix != "" {
			local = n.Tag[len(n.Prefix)+1:]
		}
		if !validShadowHostNames[local] && !validCustomElementName(local) {
			panic(b.domExc("NotSupportedError", "Failed to execute 'attachShadow' on 'Element': this element is not a valid shadow host."))
		}
		if st.roots[n] != nil {
			panic(b.domExc("NotSupportedError", "Failed to execute 'attachShadow' on 'Element': this element already hosts a shadow root."))
		}
		root := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
		st.roots[n], st.hosts[root], st.modes[n] = root, n, mode
		// A clonable root is copied along with its host by cloneNode
		// (Issue #902).
		if c := init.Get("clonable"); !c.IsZero() && c.ToBoolean() {
			st.clonable[n] = true
		}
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

// attachDeclarativeShadowRoots turns each parsed <template
// shadowrootmode="open|closed"> under root into a shadow root of its
// parent element, as the HTML parser does for declarative shadow
// roots (Issue #902). The template's contents become the root's
// children and the template itself leaves the tree. A template with an
// invalid mode, a non-element parent, or a parent that already has a
// shadow root stays an ordinary template. shadowrootclonable is
// recorded; shadowrootserializable and shadowrootdelegatesfocus are
// ignored.
func (b *docBinding) attachDeclarativeShadowRoots(root *dom.Node) {
	st := b.shadow
	if st == nil || root == nil {
		return
	}
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		if isHTMLTemplate(x) {
			for _, c := range b.ensureContent(x).Children {
				walk(c)
			}
			return
		}
		for i := 0; i < len(x.Children); {
			c := x.Children[i]
			mode, ok := c.Attr["shadowrootmode"]
			mode = strings.ToLower(mode)
			if c.Tag != "template" || !ok || (mode != "open" && mode != "closed") ||
				!isElementNode(x) || st.roots[x] != nil {
				walk(c)
				i++
				continue
			}
			sr := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
			f := b.ensureContent(c)
			for _, k := range f.Children {
				k.Parent = sr
			}
			sr.Children, f.Children = f.Children, nil
			x.Children = append(x.Children[:i:i], x.Children[i+1:]...)
			c.Parent = nil
			st.roots[x], st.hosts[sr], st.modes[x] = sr, x, mode
			if _, ok := c.Attr["shadowrootclonable"]; ok {
				st.clonable[x] = true
			}
			x.ShadowRoot, sr.ShadowHost = sr, x
			// Nested declarative templates inside the new root.
			for _, k := range sr.Children {
				walk(k)
			}
		}
	}
	walk(root)
}
