//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/dop251/goja"

	"github.com/kujirahand/html2pdf-go/internal/css"
	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// installDocument exposes doc to vm as a read-only document, and makes
// window an alias of the global object. Writes are J-3.
//
// dom.Node keeps attributes in a map, so their order is not preserved; no
// attribute-enumeration API (attributes, getAttributeNames) is provided,
// because its order would be undefined.
func installDocument(vm *goja.Runtime, doc *dom.Document) {
	wrapped := map[*dom.Node]*goja.Object{}
	var wrap func(n *dom.Node) goja.Value
	wrap = func(n *dom.Node) goja.Value {
		if n == nil {
			return goja.Null()
		}
		if o, ok := wrapped[n]; ok {
			return o
		}
		o := vm.NewObject()
		wrapped[n] = o
		o.Set("tagName", strings.ToUpper(n.Tag))
		o.Set("id", n.Attr["id"])
		o.Set("textContent", textContent(n))
		o.Set("getAttribute", func(name string) goja.Value {
			if v, ok := n.Attr[strings.ToLower(name)]; ok {
				return vm.ToValue(v)
			}
			return goja.Null()
		})
		o.Set("hasAttribute", func(name string) bool {
			_, ok := n.Attr[strings.ToLower(name)]
			return ok
		})
		return o
	}

	// all returns the elements under root (excluding root) in document order.
	all := func(root *dom.Node, match func(*dom.Node) bool) []*dom.Node {
		var out []*dom.Node
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			for _, c := range n.Children {
				if c.IsText() {
					continue
				}
				if match(c) {
					out = append(out, c)
				}
				walk(c)
			}
		}
		walk(root)
		return out
	}

	// root is the topmost element: the parent chain of body ends at <html>.
	root := doc.Body
	for root.Parent != nil {
		root = root.Parent
	}

	d := vm.NewObject()
	d.Set("title", doc.Title)
	d.Set("body", wrap(doc.Body))
	d.Set("documentElement", wrap(root))
	d.Set("getElementById", func(id string) goja.Value {
		if id == "" {
			return goja.Null()
		}
		top := all(root, func(n *dom.Node) bool { return n.Attr["id"] == id })
		if root.Attr["id"] == id {
			return wrap(root)
		}
		if len(top) == 0 {
			return goja.Null()
		}
		return wrap(top[0])
	})
	// matches compiles sel; an unsupported selector throws a SyntaxError.
	matches := func(sel string) func(*dom.Node) bool {
		m, ok := css.CompileSelector(sel)
		if !ok {
			panic(vm.NewGoError(&selectorError{sel}))
		}
		return m.Matches
	}
	d.Set("querySelector", func(sel string) goja.Value {
		found := all(root, matches(sel))
		if len(found) == 0 {
			return goja.Null()
		}
		return wrap(found[0])
	})
	d.Set("querySelectorAll", func(sel string) goja.Value {
		found := all(root, matches(sel))
		vals := make([]interface{}, len(found))
		for i, n := range found {
			vals[i] = wrap(n)
		}
		return vm.NewArray(vals...)
	})

	vm.Set("document", d)
	vm.Set("window", vm.GlobalObject())
}

type selectorError struct{ sel string }

func (e *selectorError) Error() string { return "unsupported selector: " + e.sel }

// textContent concatenates the text of n's descendants.
func textContent(n *dom.Node) string {
	var sb strings.Builder
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		for _, c := range n.Children {
			if c.IsText() {
				sb.WriteString(c.Text)
			} else {
				walk(c)
			}
		}
	}
	walk(n)
	return sb.String()
}
