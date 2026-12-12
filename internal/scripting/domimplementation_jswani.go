//go:build asagao_js

package scripting

import (
	"html"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// installDOMImplementation defines the DOMImplementation interface and
// document.implementation. jQuery calls
// document.implementation.createHTMLDocument("") while it initializes.
//
// Documents made here are detached: they get their own root, so queries
// and body/head stay inside them, but they share the main document's
// node registry (see docBinding.newDocument), so an element made in one
// can be appended to the other.
func (s *jswaniSession) installDOMImplementation() {
	vm := s.vm
	proto := s.illegalConstructor("DOMImplementation")
	arg := func(call jswani.FunctionCall, i int) string {
		if v := call.Argument(i); !jswani.IsUndefined(v) && !jswani.IsNull(v) {
			return v.String()
		}
		return ""
	}
	proto.Set("hasFeature", func(call jswani.FunctionCall) jswani.Value {
		// Deprecated: always true, as in current browsers.
		return vm.ToValue(true)
	})
	proto.Set("createHTMLDocument", func(call jswani.FunctionCall) jswani.Value {
		title := arg(call, 0)
		src := "<!DOCTYPE html><html><head><title>" + html.EscapeString(title) +
			"</title></head><body></body></html>"
		ddoc, err := dom.Parse(strings.NewReader(src))
		if err != nil || ddoc.Body == nil {
			panic(vm.NewTypeError("createHTMLDocument: cannot create document"))
		}
		root := ddoc.Body
		for root.Parent != nil {
			root = root.Parent
		}
		d := s.b.newDocument(root, ddoc)
		// document.title reads and writes the <title> element.
		d.DefineAccessorProperty("title", vm.ToValue(func() string {
			if t := findTag(root, "title"); t != nil {
				return strings.Join(strings.Fields(textContent(t)), " ")
			}
			return ""
		}), vm.ToValue(func(v string) {
			t := findTag(root, "title")
			if t == nil {
				head := findHead(root)
				if head == nil {
					return
				}
				t = &dom.Node{Tag: "title", Attr: map[string]string{}}
				t.Parent = head
				head.Children = append(head.Children, t)
			}
			s.b.setTextContentMutating(t, v)
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		return d.Val()
	})
	proto.Set("createDocumentType", func(call jswani.FunctionCall) jswani.Value {
		return s.b.wrap(&dom.Node{Tag: doctypeTag, Text: arg(call, 0), Attr: map[string]string{
			"publicId": arg(call, 1),
			"systemId": arg(call, 2),
		}})
	})
	// createDocument is a simplification: asagao has no XML document
	// model, so the result is a detached document whose documentElement is
	// an element named qualifiedName (no head or body; createElement and
	// the queries still work). Namespaces are not tracked and a doctype
	// argument is ignored. With an empty name there is no documentElement.
	proto.Set("createDocument", func(call jswani.FunctionCall) jswani.Value {
		name := arg(call, 1)
		if _, local, ok := strings.Cut(name, ":"); ok {
			name = local
		}
		root := &dom.Node{Tag: strings.ToLower(name), Attr: map[string]string{}}
		if name == "" {
			root.Tag = "#document"
		}
		d := s.b.newDocument(root, &dom.Document{})
		if name == "" {
			d.Set("documentElement", jswani.Null())
		}
		return d.Val()
	})

	impl := vm.NewObject()
	impl.SetPrototype(proto)
	// Detached documents made from now on pick the same object up
	// through the binding hook (see makeDocument).
	s.b.implementation = func() jswani.Value { return impl.Val() }
	s.b.doc.DefineAccessorProperty("implementation", vm.ToValue(func() jswani.Value { return impl.Val() }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}

// findTag returns the first element named tag under root, or nil.
func findTag(root *dom.Node, tag string) *dom.Node {
	if root.Tag == tag {
		return root
	}
	for _, c := range root.Children {
		if f := findTag(c, tag); f != nil {
			return f
		}
	}
	return nil
}
