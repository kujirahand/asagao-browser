//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// DOMParser (Issue #866 stage 2): parseFromString builds a
// detached document that shares the session's node registry, so
// its nodes can be imported and adopted by the main document.
// HTML input goes through the usual HTML parser; XML input
// through dom.ParseXML, and a well-formedness error produces a
// parsererror document instead of throwing, as in browsers.
// Scripts inside a parsed document never run: the session only
// executes the main document's scripts, and a DOMParser document
// is never handed to it.

const parserErrorNS = "http://www.mozilla.org/newlayout/xml/parsererror.xml"

func (s *jswaniSession) installDOMParser() {
	vm := s.vm
	ctor := s.constructible("DOMParser", func(this *jswani.Object, argc int, a, b jswani.Value) {})
	proto := mustObject(ctor.Get("prototype"))
	proto.Set("parseFromString", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("Failed to execute 'parseFromString' on 'DOMParser': 2 arguments required, but only %d present.", len(call.Arguments)))
		}
		str := call.Argument(0).String()
		typ := call.Argument(1).String()
		// A DOMParser document has no browsing context.
		mkDoc := func(root *dom.Node, ddoc *dom.Document) jswani.Value {
			d := s.b.newDocument(root, ddoc)
			s.b.noBrowse[d] = true
			return d.Val()
		}
		switch typ {
		case "text/html":
			ddoc, err := dom.Parse(strings.NewReader(str))
			if err != nil {
				// A string is never binary content; the content
				// check is the only way Parse can refuse one.
				// Fall back to an empty document rather than
				// throwing, which parseFromString never does.
				ddoc, err = dom.Parse(strings.NewReader(""))
				if err != nil {
					panic(vm.NewTypeError("parseFromString: cannot create a document"))
				}
			}
			root := ddoc.Body
			for root.Parent != nil {
				root = root.Parent
			}
			return mkDoc(root, ddoc)
		case "text/xml", "application/xml", "application/xhtml+xml", "image/svg+xml":
			ddoc, err := dom.ParseXML(strings.NewReader(str))
			if err != nil {
				root := &dom.Node{Tag: "parsererror", NS: parserErrorNS, Attr: map[string]string{}}
				root.Children = []*dom.Node{{Text: err.Error(), Parent: root}}
				ddoc = &dom.Document{ContentType: typ, DocChildren: []*dom.Node{root}}
				return mkDoc(root, ddoc)
			}
			ddoc.ContentType = typ
			return mkDoc(ddoc.DocumentElement(), ddoc)
		}
		panic(vm.NewTypeError("Failed to execute 'parseFromString' on 'DOMParser': The provided value '" + typ + "' is not a valid enum value of type SupportedType."))
	})
}
