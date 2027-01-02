//go:build asagao_js

package scripting

import (
	"net/url"
	"sort"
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
// is never handed to it. Its script elements are also marked
// already started (dom.Node.ScriptStarted), so they stay inert
// when imported, adopted or cloned into the main document
// (Issue #907).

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
		switch typ {
		case "text/html":
			// parseFromString takes no sanitizer options (Issue #953):
			// it never sanitizes.
			return s.parseHTMLDocument(str, s.parserDocURL(call.This), nil)
		case "text/xml", "application/xml", "application/xhtml+xml", "image/svg+xml":
			// parseFromString creates a Document, never an
			// XMLDocument, whatever the type (Issue #907, WPT
			// DOMParser-parseFromString-xml).
			return s.parseXMLDocument(str, typ, s.parserDocURL(call.This), true)
		}
		panic(vm.NewTypeError("Failed to execute 'parseFromString' on 'DOMParser': The provided value '" + typ + "' is not a valid enum value of type SupportedType."))
	})

	// Document.parseHTMLUnsafe(html) (Issue #907): the static
	// counterpart of DOMParser's text/html parse, giving the same
	// frameless document (scripts restored to the tree and marked
	// already started, the document's own styleSheets) at the same
	// URL. It sanitizes only when options has a sanitizer member, with
	// permissive defaults and without removing unsafe content (Issue
	// #953).
	//
	// Document.parseHTML(html, options) (Issue #953) is the safe
	// counterpart: it always sanitizes, with options.sanitizer or the
	// "default" preset, and removes unsafe content whatever the
	// configuration allows.
	if docCtor, ok := s.b.ifaces.documentBase.Get("constructor").AsObject(); ok {
		for _, safe := range []bool{true, false} {
			name, dict := "parseHTML", "SetHTMLOptions"
			if !safe {
				name, dict = "parseHTMLUnsafe", "ParseHTMLUnsafeOptions"
			}
			docCtor.Set(name, func(call jswani.FunctionCall) jswani.Value {
				ctx := "Failed to execute '" + name + "' on 'Document': "
				if len(call.Arguments) < 1 {
					panic(vm.NewTypeError("%s", ctx+"1 argument required, but only 0 present."))
				}
				raw, options := call.Argument(0), call.Argument(1)
				html := raw.String()
				// Trusted Types (Issue #958): a TrustedHTMLParserOptions
				// argument decides the sanitizing in any document.
				// parseHTML consults no policy; parseHTMLUnsafe runs the
				// compliant input when trusted types are required.
				// Otherwise the options dictionary decides, as without
				// Trusted Types.
				if s.tt != nil {
					if h := s.ttOptionsOf(options); h != nil {
						if safe {
							return s.parseHTMLDocument(html, s.parsedDocURL(), s.ttSafeConfig(h, ctx))
						}
						return s.parseHTMLDocument(html, s.parsedDocURL(), h.cfg)
					}
					if !safe && s.tt.required {
						sink := "Document " + name
						markup, resolved := s.ttCompliantInput(raw, html, options, sink, true, false)
						if h := s.ttOptionsOf(resolved); h != nil {
							return s.parseHTMLDocument(markup, s.parsedDocURL(), h.cfg)
						}
						html = markup
					}
				}
				cfg := s.sanitizerConfigFromOptions(options, safe, dict, ctx)
				return s.parseHTMLDocument(html, s.parsedDocURL(), cfg)
			})
		}
	}
}

// parsedDocURL is the URL of a DOMParser (or parseHTMLUnsafe)
// document: the current URL of its associated document — this
// session's main document, pushState included — taken at parse time
// (Issue #907).
func (s *jswaniSession) parsedDocURL() string {
	return newLocationParts(s.currentURL()).Href
}

// parserDocURL is the URL of a document the DOMParser this parses: the
// current URL of the parser's own document. A parser of another window,
// borrowed across the frame bridge
// (DOMParser.prototype.parseFromString.call(frameParser, ...)), keeps
// the URL of the window it was constructed in, not of the window the
// method came from (Issue #907).
func (s *jswaniSession) parserDocURL(this jswani.Value) string {
	if o, ok := this.AsObject(); ok && o != nil {
		if home := s.remoteHome[o]; home != nil && home != s {
			return s.docURLOf(home)
		}
	}
	return s.parsedDocURL()
}

// docURLOf reads the current document URL of another session from this
// session's loop. As in frameBridge.into, a session whose loop is
// stopped in a synchronous wait is read directly; any other runs the
// read on its own loop while this one is marked as waiting. A session
// that has shut down no longer changes, so it is read directly too.
func (s *jswaniSession) docURLOf(other *jswaniSession) string {
	if other.syncWait.Load() > 0 {
		return other.parsedDocURL()
	}
	var href string
	s.syncWait.Add(1)
	defer s.syncWait.Add(-1)
	if !other.submit(func() { href = other.parsedDocURL() }) {
		return other.parsedDocURL()
	}
	return href
}

// parsedDocument wraps a parsed tree as a document object with no
// browsing context (DOMParser, Document.parseHTMLUnsafe and the XHR
// response document, Issue #907) whose URL and documentURI are href;
// location stays null. b.docXML still marks an XML document, which
// drives its XML behaviour; plainDocument gives such a document the
// Document prototype instead of XMLDocument. An HTML document keeps
// its HTMLDocument prototype either way.
func (s *jswaniSession) parsedDocument(root *dom.Node, ddoc *dom.Document, href string, plainDocument bool) jswani.Value {
	d := s.b.newDocument(root, ddoc)
	s.b.noBrowse[d] = true
	if plainDocument && s.b.docXML[d] {
		d.SetPrototype(s.b.ifaces.documentBase)
	}
	d.Set("URL", href)
	d.Set("documentURI", href)
	// baseURI: the first <base href> of the parsed document
	// resolved against its URL, else the URL; the associated
	// document's own <base> plays no part.
	d.DefineAccessorProperty("baseURI", s.vm.ToValue(func() string {
		return parsedDocBaseURI(root, href)
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	return d.Val()
}

// parseHTMLDocument parses str as a frameless HTML document at href.
// The script elements dom.Parse extracted are restored to the tree
// and all marked already started, so they never run (Issue #907).
// A non-nil cfg sanitizes the parsed tree (Document.parseHTML and
// parseHTMLUnsafe with a sanitizer, Issue #953); it runs after the
// scripts are restored, so it sees them where they were parsed.
func (s *jswaniSession) parseHTMLDocument(str, href string, cfg *sanitizerConfig) jswani.Value {
	ddoc, err := dom.Parse(strings.NewReader(str))
	if err != nil {
		// A string is never binary content; the content check is
		// the only way Parse can refuse one. Fall back to an empty
		// document rather than throwing, which the parse entry
		// points never do.
		ddoc, err = dom.Parse(strings.NewReader(""))
		if err != nil {
			panic(s.vm.NewTypeError("parseFromString: cannot create a document"))
		}
	}
	root := ddoc.Body
	for root.Parent != nil {
		root = root.Parent
	}
	restoreParsedScripts(ddoc)
	if cfg != nil {
		root = cfg.sanitizeDocument(ddoc, root)
	}
	markScriptsStarted(root)
	return s.parsedDocument(root, ddoc, href, false)
}

// parseXMLDocument parses str as a frameless XML document of content
// type typ at href. A well-formedness error produces a parsererror
// document instead of throwing, as in browsers.
func (s *jswaniSession) parseXMLDocument(str, typ, href string, plainDocument bool) jswani.Value {
	ddoc, err := dom.ParseXML(strings.NewReader(str))
	if err != nil {
		root := &dom.Node{Tag: "parsererror", NS: parserErrorNS, Attr: map[string]string{}}
		root.Children = []*dom.Node{{Text: err.Error(), Parent: root}}
		ddoc = &dom.Document{ContentType: typ, DocChildren: []*dom.Node{root}}
		return s.parsedDocument(root, ddoc, href, plainDocument)
	}
	ddoc.ContentType = typ
	root := ddoc.DocumentElement()
	markScriptsStarted(root)
	return s.parsedDocument(root, ddoc, href, plainDocument)
}

// parsedDocBaseURI is a DOMParser document's base URL: the href of
// its first HTML <base> element with one, resolved against the
// document URL, or the document URL itself. It is computed on each
// call, so a <base> a script inserts takes effect.
func parsedDocBaseURI(root *dom.Node, docURL string) string {
	var base *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if base != nil {
			return
		}
		if _, ok := n.Attr["href"]; ok && n.Tag == "base" && n.NS == nsXHTML {
			base = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	if base == nil {
		return docURL
	}
	u, err := url.Parse(docURL)
	if err != nil {
		return docURL
	}
	ref, err := url.Parse(strings.TrimSpace(base.Attr["href"]))
	if err != nil {
		return docURL
	}
	return u.ResolveReference(ref).String()
}

// restoreParsedScripts puts the <script> elements dom.Parse
// extracted into doc.Scripts back into the tree of a DOMParser HTML
// document (Issue #907), so querySelector('script') and the other
// tree APIs find them as in browsers. The rendering model keeps
// scripts out of the tree; only this parse path restores them. Each
// element is rebuilt from its ScriptRef (attributes and text) and
// inserted right after ref.Prev in ref.Parent (first when Prev is
// nil). Consecutive scripts record the same Prev, so the insertion
// point skips scripts already restored there, keeping document
// order. The parser does not record a script's namespace: one whose
// parent is an SVG element other than an HTML integration point is
// taken to be an SVG script. Attribute order is not recorded either;
// the attributes are added in name order.
func restoreParsedScripts(doc *dom.Document) {
	restored := map[*dom.Node]bool{}
	for _, ref := range doc.Scripts {
		parent := ref.Parent
		if parent == nil {
			continue
		}
		ns := nsXHTML
		if parent.NS == nsSVG && parent.Tag != "foreignObject" && parent.Tag != "desc" && parent.Tag != "title" {
			ns = nsSVG
		}
		n := &dom.Node{Tag: "script", Attr: map[string]string{}, Parent: parent, NS: ns, ScriptNotForceAsync: true}
		keys := make([]string, 0, len(ref.Attr))
		for k := range ref.Attr {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			n.SetAttrEntry(k, ref.Attr[k])
		}
		if ref.Text != "" {
			n.Children = []*dom.Node{{Text: ref.Text, Parent: n}}
		}
		pos := 0
		if ref.Prev != nil {
			for i, c := range parent.Children {
				if c == ref.Prev {
					pos = i + 1
					break
				}
			}
		}
		for pos < len(parent.Children) && restored[parent.Children[pos]] {
			pos++
		}
		parent.Children = append(parent.Children, nil)
		copy(parent.Children[pos+1:], parent.Children[pos:])
		parent.Children[pos] = n
		restored[n] = true
	}
}

// markScriptsStarted sets the already-started flag on every
// <script> element under root (Issue #907): a DOMParser document's
// scripts never run, wherever they are moved or cloned later.
func markScriptsStarted(root *dom.Node) {
	if root == nil {
		return
	}
	if root.Tag == "script" {
		root.ScriptStarted = true
	}
	for _, c := range root.Children {
		markScriptsStarted(c)
	}
}
