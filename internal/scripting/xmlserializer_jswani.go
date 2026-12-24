//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// XMLSerializer (Issue #907): serializeToString runs the DOM Parsing
// specification's XML serialization algorithm with "require
// well-formed" off, namespace fixup included. Each element works on
// a copy of the inherited namespace prefix map (namespace URI ->
// prefixes in declaration order, so the last entry is the nearest
// declaration) and a prefix index shared by the whole run, from
// which generated prefixes ns1, ns2, ... are drawn. Where the
// specification and the WPT expectations (which follow browsers)
// disagree, the WPT expectations win; those places are noted below.

func (s *jswaniSession) installXMLSerializer() {
	vm := s.vm
	ctor := s.constructible("XMLSerializer", func(this *jswani.Object, argc int, a, b jswani.Value) {})
	proto := mustObject(ctor.Get("prototype"))
	proto.Set("serializeToString", func(call jswani.FunctionCall) jswani.Value {
		notNode := func() {
			panic(vm.NewTypeError("Failed to execute 'serializeToString' on 'XMLSerializer': parameter 1 is not of type 'Node'."))
		}
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("Failed to execute 'serializeToString' on 'XMLSerializer': 1 argument required, but only 0 present."))
		}
		arg := call.Argument(0)
		obj, ok := arg.AsObject()
		if !ok {
			notNode()
		}
		x := &xmlSerializer{b: s.b, index: 1}
		initial := xmlPrefixMap{nsXML: {"xml"}}
		// A document serializes its own child list (doctype, PIs,
		// comments and the document element), which lives in the
		// binding rather than under a Go parent.
		if dk, isDoc := s.b.docLists[obj]; isDoc {
			x.children(dk.list, "", initial)
			return vm.ToValue(x.out.String())
		}
		// An Attr is a Node but serializes as the empty string.
		if _, isAttr := s.b.attrStates[obj]; isAttr {
			return vm.ToValue("")
		}
		n := s.b.nodeOf(arg)
		if n == nil {
			notNode()
		}
		x.node(n, "", initial)
		return vm.ToValue(x.out.String())
	})
}

// xmlPrefixMap is the namespace prefix map: namespace URI ("" for
// the null namespace) to its prefixes, oldest first.
type xmlPrefixMap map[string][]string

func (m xmlPrefixMap) clone() xmlPrefixMap {
	c := make(xmlPrefixMap, len(m))
	for k, v := range m {
		c[k] = append([]string(nil), v...)
	}
	return c
}

// has reports whether prefix is in the list of ns ("found" in the
// specification).
func (m xmlPrefixMap) has(ns, prefix string) bool {
	for _, p := range m[ns] {
		if p == prefix {
			return true
		}
	}
	return false
}

func (m xmlPrefixMap) add(ns, prefix string) {
	if !m.has(ns, prefix) {
		m[ns] = append(m[ns], prefix)
	}
}

// preferred retrieves a preferred prefix string: preferred itself
// when ns has it, otherwise the most recently declared prefix of
// ns, or "" when ns has none. The null namespace never yields a
// prefix (a prefix cannot stand for it, even one undeclared with
// xmlns:p="").
func (m xmlPrefixMap) preferred(ns, preferred string) string {
	if ns == "" {
		return ""
	}
	list := m[ns]
	for _, p := range list {
		if p == preferred {
			return p
		}
	}
	if len(list) == 0 {
		return ""
	}
	return list[len(list)-1]
}

// boundElsewhere reports whether prefix is bound in m to a namespace
// other than ns.
func (m xmlPrefixMap) boundElsewhere(ns, prefix string) bool {
	for other, list := range m {
		if other == ns {
			continue
		}
		for _, p := range list {
			if p == prefix {
				return true
			}
		}
	}
	return false
}

// xmlSerializer holds the state shared by one serializeToString run.
type xmlSerializer struct {
	b     *docBinding
	out   strings.Builder
	index int // the prefix index for generated prefixes
}

// generate makes the next "ns<index>" prefix and binds it to ns in m.
// As the specification (and WPT) has it, the prefix is not checked
// against existing declarations (DOM-Parsing issue #44).
func (x *xmlSerializer) generate(m xmlPrefixMap, ns string) string {
	p := "ns" + itoa(x.index)
	x.index++
	m.add(ns, p)
	return p
}

func (x *xmlSerializer) children(list []*dom.Node, ns string, m xmlPrefixMap) {
	for _, c := range list {
		x.node(c, ns, m)
	}
}

// node serializes n given the context namespace ns and prefix map m.
func (x *xmlSerializer) node(n *dom.Node, ns string, m xmlPrefixMap) {
	switch {
	case n.IsCDATA():
		x.out.WriteString("<![CDATA[" + n.Text + "]]>")
	case n.IsText():
		x.out.WriteString(xmlEscapeText(n.Text))
	case n.Tag == commentTag:
		x.out.WriteString("<!--" + n.Text + "-->")
	case n.Tag == piTag:
		if n.Text == "" {
			x.out.WriteString("<?" + n.Attr["target"] + "?>")
		} else {
			x.out.WriteString("<?" + n.Attr["target"] + " " + n.Text + "?>")
		}
	case n.Tag == doctypeTag:
		x.out.WriteString("<!DOCTYPE " + n.Text)
		pub, sys := n.Attr["publicId"], n.Attr["systemId"]
		if pub != "" {
			x.out.WriteString(` PUBLIC "` + pub + `"`)
		} else if sys != "" {
			x.out.WriteString(" SYSTEM")
		}
		if sys != "" {
			x.out.WriteString(` "` + sys + `"`)
		}
		x.out.WriteString(">")
	case n.Tag == fragmentTag || n.Tag == "#document":
		x.children(n.Children, ns, m)
	default:
		x.element(n, ns, m)
	}
}

// xmlnsDefaultDecl reports whether a is a default namespace
// declaration. Matching is on the local name, so a null-namespace
// "xmlns" attribute (setAttribute, or the HTML parser) counts too
// (DOM-Parsing issue #45, as browsers do).
func xmlnsDefaultDecl(a dom.AttrEntry) bool {
	return a.Prefix == "" && a.Local == "xmlns" && (a.NS == nsXMLNS || a.NS == "")
}

// xmlnsPrefixDecl returns the declared prefix when a is a namespace
// prefix declaration: xmlns:p in the XMLNS namespace, or a
// null-namespace attribute literally named "xmlns:p".
func xmlnsPrefixDecl(a dom.AttrEntry) (string, bool) {
	if a.NS == nsXMLNS && a.Prefix == "xmlns" {
		return a.Local, true
	}
	if a.NS == "" && a.Prefix == "" && strings.HasPrefix(a.Local, "xmlns:") {
		return a.Local[len("xmlns:"):], true
	}
	return "", false
}

// element serializes an element node given the inherited namespace
// inherited and the prefix map of its parent.
func (x *xmlSerializer) element(n *dom.Node, inherited string, parentMap xmlPrefixMap) {
	local := n.Tag
	if n.Prefix != "" && strings.HasPrefix(n.Tag, n.Prefix+":") {
		local = n.Tag[len(n.Prefix)+1:]
	}
	ns := n.NS
	m := parentMap.clone()
	attrs := n.AttrEntries()

	// Record the namespace information: the element's own default
	// declaration and the prefix declarations that are new in scope.
	localPrefixes := map[string]string{}
	localDefault, hasLocalDefault := "", false
	nullPrefixDecl := false
	hasLocalPrefixDecl := false
	for _, a := range attrs {
		if xmlnsDefaultDecl(a) {
			localDefault, hasLocalDefault = a.Value, true
			continue
		}
		p, ok := xmlnsPrefixDecl(a)
		if !ok || a.Value == nsXML {
			continue
		}
		hasLocalPrefixDecl = true
		if a.Value == "" {
			nullPrefixDecl = true
		}
		if m.has(a.Value, p) {
			continue
		}
		m.add(a.Value, p)
		localPrefixes[p] = a.Value
	}

	var tag strings.Builder
	qname := local
	ignoreDefault := false
	// autoDefault is set when the start tag itself carries the
	// generated default declaration, so any attribute one is dropped.
	autoDefault := false
	if inherited == ns {
		// The namespace is the inherited default: the prefix, if
		// any, is dropped.
		ignoreDefault = hasLocalDefault
		if ns == nsXML {
			qname = "xml:" + local
		}
		tag.WriteString(qname)
	} else {
		prefix := n.Prefix
		candidate := m.preferred(ns, prefix)
		if prefix == "xmlns" {
			candidate = prefix
		}
		switch {
		case candidate != "":
			qname = candidate + ":" + local
			if hasLocalDefault && localDefault != nsXML {
				inherited = localDefault
			}
			tag.WriteString(qname)
		case prefix != "":
			if _, clash := localPrefixes[prefix]; clash {
				prefix = x.generate(m, ns)
			} else {
				m.add(ns, prefix)
			}
			qname = prefix + ":" + local
			tag.WriteString(qname + " xmlns:" + prefix + `="` + xmlEscapeAttr(ns) + `"`)
			if hasLocalDefault {
				inherited = localDefault
			}
		case !hasLocalDefault || localDefault != ns:
			ignoreDefault, autoDefault = true, true
			inherited = ns
			tag.WriteString(qname + ` xmlns="` + xmlEscapeAttr(ns) + `"`)
		default:
			inherited = ns
			tag.WriteString(qname)
		}
	}

	// Serialize the attributes.
	for _, a := range attrs {
		if (a.NS == nsXMLNS || xmlnsDefaultDecl(a)) && a.Value == nsXML {
			continue
		}
		if xmlnsDefaultDecl(a) {
			if ignoreDefault {
				// An inconsistent declaration (not the element's
				// namespace) is always dropped, and so is one next
				// to the generated declaration. A consistent one is
				// redundant with the inherited default and dropped
				// too (DOM-Parsing issue #47), except beside a
				// prefix undeclared to the null namespace, where
				// WPT expects it kept ('Check if a prefix bound to
				// an empty namespace URI ("no namespace")
				// serialize').
				if autoDefault || a.Value != ns || !nullPrefixDecl {
					continue
				}
			}
			tag.WriteString(` xmlns="` + xmlEscapeAttr(a.Value) + `"`)
			continue
		}
		if p, ok := xmlnsPrefixDecl(a); ok {
			// A declaration that only repeats an ancestor's binding
			// was not recorded as local: drop it.
			if v, isLocal := localPrefixes[p]; (!isLocal || v != a.Value) && parentMap.has(a.Value, p) {
				continue
			}
			tag.WriteString(" xmlns:" + p + `="` + xmlEscapeAttr(a.Value) + `"`)
			continue
		}
		if a.NS == "" {
			tag.WriteString(" " + a.Local + `="` + xmlEscapeAttr(a.Value) + `"`)
			continue
		}
		// A namespaced attribute takes the nearest prefix bound to
		// its namespace (its own prefix when that is one of them).
		// Without one, WPT's XMLSerializer cases distinguish two
		// situations: on an element that declares no prefix itself,
		// the attribute's own prefix is adopted and declared here
		// (the XLink case); on an element that already carries a
		// prefix declaration, a prefix is generated instead (the
		// DOM-Parsing issue #29 case, where neither the attribute's
		// prefix nor its namespace was already used). A prefix bound
		// to another namespace in scope is never adopted.
		candidate := m.preferred(a.NS, a.Prefix)
		if candidate == "" {
			if a.Prefix != "" && a.Prefix != "xmlns" && !hasLocalPrefixDecl && !m.boundElsewhere(a.NS, a.Prefix) {
				candidate = a.Prefix
				m.add(a.NS, candidate)
			} else {
				candidate = x.generate(m, a.NS)
			}
			tag.WriteString(" xmlns:" + candidate + `="` + xmlEscapeAttr(a.NS) + `"`)
		}
		tag.WriteString(" " + candidate + ":" + a.Local + `="` + xmlEscapeAttr(a.Value) + `"`)
	}

	kids := n.Children
	if ns == nsXHTML && local == "template" {
		if f, ok := x.b.contents[n]; ok {
			kids = f.Children
		}
	}
	x.out.WriteString("<" + tag.String())
	if len(kids) == 0 {
		if ns == nsXHTML && xmlVoidElement(local) {
			x.out.WriteString(" />")
			return
		}
		if ns != nsXHTML {
			x.out.WriteString("/>")
			return
		}
	}
	x.out.WriteString(">")
	x.children(kids, inherited, m)
	x.out.WriteString("</" + qname + ">")
}

// xmlVoidElement reports whether an HTML-namespace element is void
// for the XML serializer, whose list adds legacy elements to the
// HTML serializer's.
func xmlVoidElement(local string) bool {
	switch local {
	case "basefont", "bgsound", "frame", "keygen", "menuitem":
		return true
	}
	return voidElements[local]
}

// xmlEscapeText escapes character data for the XML serialization.
func xmlEscapeText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// xmlEscapeAttr escapes an attribute value. Tab, LF and CR become
// character references so they survive attribute-value normalization
// on a round trip (WPT's tentative check, DOM-Parsing issue #59).
func xmlEscapeAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;",
		"\t", "&#x9;", "\n", "&#xA;", "\r", "&#xD;").Replace(s)
}
