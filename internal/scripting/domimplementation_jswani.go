//go:build asagao_js

package scripting

import (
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
		// The title element exists only when a title argument was
		// given (an omitted or undefined argument leaves the head
		// empty); any other value converts to a string, null
		// included, per WebIDL.
		hasTitle := len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0))
		title := ""
		if hasTitle {
			title = call.Argument(0).String()
		}
		src := "<!DOCTYPE html><html><head>"
		if hasTitle {
			src += "<title></title>"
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
		s.b.noBrowse[d] = true
		if hasTitle {
			// The spec appends a Text node holding the title
			// verbatim — even when it is empty, and without the
			// newline normalization parsing would apply (Issue
			// #866).
			if t := findTag(root, "title"); t != nil {
				tn := &dom.Node{Text: title}
				tn.Parent = t
				t.Children = []*dom.Node{tn}
			}
		}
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
	// Each document has its own DOMImplementation object (the spec
	// ties a doctype's ownerDocument to the document whose
	// implementation created it), so implFor mints one object per
	// document and remembers the pairing for createDocumentType.
	impls := map[*jswani.Object]*jswani.Object{}
	implDocs := map[*jswani.Object]*jswani.Object{}
	implFor := func(docObj *jswani.Object) jswani.Value {
		if io, ok := impls[docObj]; ok {
			return io.Val()
		}
		io := vm.NewObject()
		io.SetPrototype(proto)
		impls[docObj] = io
		implDocs[io] = docObj
		return io.Val()
	}
	// implDocOf resolves the document an implementation method was
	// called on, through the method's this value.
	implDocOf := func(call jswani.FunctionCall) *jswani.Object {
		if o, ok := call.This.AsObject(); ok {
			if d, ok := implDocs[o]; ok {
				return d
			}
		}
		return s.b.doc
	}
	proto.Set("createDocumentType", func(call jswani.FunctionCall) jswani.Value {
		qname := arg(call, 0)
		if !validDoctypeName(qname) {
			panic(s.b.domExc("InvalidCharacterError", "Failed to execute 'createDocumentType' on 'DOMImplementation': The string contains invalid characters: "+qname))
		}
		n := &dom.Node{Tag: doctypeTag, Text: qname, Attr: map[string]string{
			"publicId": arg(call, 1),
			"systemId": arg(call, 2),
		}}
		s.b.createdDoc[n] = implDocOf(call)
		return s.b.wrap(n)
	})
	// createDocument makes a detached XML document (no head or body).
	// The documentElement is an element with the given namespace and
	// qualified name, validated as createElementNS does; with an empty
	// name there is no documentElement. A doctype argument becomes the
	// document's doctype: per the current spec it is simply appended,
	// which moves it out of any document that held it before (there
	// is no WrongDocumentError). contentType follows the namespace.
	proto.Set("createDocument", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("Failed to execute 'createDocument' on 'DOMImplementation': 2 arguments required, but only %d present.", len(call.Arguments)))
		}
		namespace := arg(call, 0)
		// qualifiedName is [LegacyNullToEmptyString]: null becomes
		// the empty string, but undefined converts to "undefined".
		qname := ""
		if v := call.Argument(1); !jswani.IsNull(v) {
			qname = v.String()
		}
		var dt *dom.Node
		if v := call.Argument(2); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
			dt = s.b.nodeOf(v)
			if dt == nil || dt.Tag != doctypeTag {
				panic(vm.NewTypeError("Failed to execute 'createDocument' on 'DOMImplementation': parameter 3 is not of type 'DocumentType'."))
			}
		}
		if dt != nil {
			// Appending the doctype to the new document moves it:
			// detach it from the document (or factory) that held it.
			s.b.removeDocChild(dt)
			delete(s.b.createdDoc, dt)
		}
		root := &dom.Node{Tag: "#document", Attr: map[string]string{}}
		if qname != "" {
			prefix, _, errObj := s.b.validateAndExtract(namespace, qname, nameContextElement)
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
		s.b.noBrowse[d] = true
		switch namespace {
		case nsXHTML:
			d.Set("contentType", "application/xhtml+xml")
		case nsSVG:
			d.Set("contentType", "image/svg+xml")
		default:
			// Every other namespace (including MathML) is a
			// plain XML document for contentType purposes.
			d.Set("contentType", "application/xml")
		}
		return d.Val()
	})

	// Detached documents made from now on pick their own object up
	// through the binding hook (see makeDocument).
	s.b.implementation = implFor
	s.b.doc.DefineAccessorProperty("implementation", vm.ToValue(func() jswani.Value { return implFor(s.b.doc) }),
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
