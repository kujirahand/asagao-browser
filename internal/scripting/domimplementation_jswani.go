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
		// The title element exists only when a title argument
		// was given; an omitted argument leaves the head empty.
		src := "<!DOCTYPE html><html><head>"
		if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) {
			src += "<title>" + html.EscapeString(title) + "</title>"
		}
		src += "</head><body></body></html>"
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
				t = &dom.Node{Tag: "title", NS: nsXHTML, Attr: map[string]string{}}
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
	// createDocument makes a detached XML document (no head or body).
	// The documentElement is an element with the given namespace and
	// qualified name, validated as createElementNS does; with an empty
	// name there is no documentElement. A doctype argument becomes the
	// document's doctype, unless another document already owns it.
	// contentType follows the root element's namespace.
	proto.Set("createDocument", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("Failed to execute 'createDocument' on 'DOMImplementation': 2 arguments required, but only %d present.", len(call.Arguments)))
		}
		namespace := arg(call, 0)
		qname := arg(call, 1)
		var dt *dom.Node
		if v := call.Argument(2); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
			dt = s.b.nodeOf(v)
		}
		if dt != nil {
			_, owned := s.b.docOwner[dt]
			_, created := s.b.createdDoc[dt]
			if owned || created {
				panic(s.b.domExc("WrongDocumentError", "Failed to execute 'createDocument' on 'DOMImplementation': the doctype already belongs to a document."))
			}
		}
		root := &dom.Node{Tag: "#document", Attr: map[string]string{}}
		if qname != "" {
			prefix, _, errObj := s.b.validateAndExtract(namespace, qname)
			if errObj != nil {
				panic(errObj)
			}
			root = &dom.Node{Tag: qname, NS: namespace, Prefix: prefix, Attr: map[string]string{}}
		}
		ddoc := &dom.Document{}
		if dt != nil {
			ddoc.Doctype = dt
		}
		d := s.b.newDocument(root, ddoc)
		switch root.NS {
		case nsXHTML:
			d.Set("contentType", "application/xhtml+xml")
		case nsSVG:
			d.Set("contentType", "image/svg+xml")
		default:
			d.Set("contentType", "application/xml")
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
