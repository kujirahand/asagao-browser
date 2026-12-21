//go:build asagao_js

package scripting

import (
	"strings"
	"unicode"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// DOM namespace model (Issue #866): validation of qualified names,
// Attr objects, and the namespace lookup algorithms behind
// lookupNamespaceURI / lookupPrefix / isDefaultNamespace.

const (
	nsXHTML  = "http://www.w3.org/1999/xhtml"
	nsSVG    = "http://www.w3.org/2000/svg"
	nsMathML = "http://www.w3.org/1998/Math/MathML"
	nsXLink  = "http://www.w3.org/1999/xlink"
	nsXML    = "http://www.w3.org/XML/1998/namespace"
	nsXMLNS  = "http://www.w3.org/2000/xmlns/"
)

// nsArg reads a namespace argument: null and undefined are the null
// namespace ("").
func nsArg(v jswani.Value) string {
	if v.IsZero() || jswani.IsNull(v) || jswani.IsUndefined(v) {
		return ""
	}
	return v.String()
}

// isXMLName approximates the XML Name production: a letter, '_' or
// ':' first, then letters, digits, '-', '.', U+00B7 and combining
// marks. The empty string is not a name.
func isXMLName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if !unicode.IsLetter(r) && r != '_' && r != ':' {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.' && r != 0xB7 &&
			r != '_' && r != ':' && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r) {
			return false
		}
	}
	return true
}

// splitQName splits a qualified name into prefix and local part: at
// most one colon, with a non-empty name on each side of it.
func splitQName(s string) (prefix, local string, ok bool) {
	i := strings.IndexByte(s, ':')
	if i < 0 {
		return "", s, isXMLName(s)
	}
	prefix, local = s[:i], s[i+1:]
	if strings.Contains(local, ":") || prefix == "" || local == "" {
		return "", "", false
	}
	if !isXMLName(prefix) || !isXMLName(local) {
		return "", "", false
	}
	return prefix, local, true
}

// validateAndExtract is the DOM "validate and extract" algorithm: it
// checks ns against qname and returns the prefix and local name, or
// an InvalidCharacterError / NamespaceError object to throw.
func (b *docBinding) validateAndExtract(ns, qname string) (prefix, local string, err *jswani.Object) {
	prefix, local, ok := splitQName(qname)
	if !ok {
		return "", "", mustObject(b.domExc("InvalidCharacterError", "'"+qname+"' is not a valid qualified name"))
	}
	nsErr := func(msg string) *jswani.Object {
		return mustObject(b.domExc("NamespaceError", msg))
	}
	switch {
	case prefix == "xml" && ns != nsXML:
		return "", "", nsErr("The prefix 'xml' must be bound to the XML namespace")
	case (qname == "xmlns" || prefix == "xmlns") && ns != nsXMLNS:
		return "", "", nsErr("'" + qname + "' must be in the XMLNS namespace")
	case ns == nsXMLNS && qname != "xmlns" && prefix != "xmlns":
		return "", "", nsErr("The XMLNS namespace requires the 'xmlns' name or prefix")
	case prefix != "" && ns == "":
		return "", "", nsErr("The prefix '" + prefix + "' requires a namespace")
	}
	return prefix, local, nil
}

// attrState is the state behind one Attr object.
type attrState struct {
	el     *dom.Node // nil when detached
	name   string    // qualified name
	ns     string    // "" = null
	prefix string    // "" = null
	value  string    // value while detached
}

// attrObject builds an Attr object over st and registers it.
func (b *docBinding) attrObject(vm *jswani.Runtime, st *attrState) *jswani.Object {
	o := vm.NewObject()
	b.attrStates[o] = st
	o.Set("nodeType", 2)
	o.Set("specified", true)
	nullable := func(s string) jswani.Value {
		if s == "" {
			return jswani.Null()
		}
		return vm.ToValue(s)
	}
	getter := func(name string, f func() jswani.Value) {
		o.DefineAccessorProperty(name, vm.ToValue(f), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	getter("name", func() jswani.Value { return vm.ToValue(st.name) })
	getter("nodeName", func() jswani.Value { return vm.ToValue(st.name) })
	getter("namespaceURI", func() jswani.Value { return nullable(st.ns) })
	getter("prefix", func() jswani.Value { return nullable(st.prefix) })
	getter("localName", func() jswani.Value {
		if st.prefix != "" {
			return vm.ToValue(st.name[len(st.prefix)+1:])
		}
		return vm.ToValue(st.name)
	})
	getter("ownerElement", func() jswani.Value {
		if st.el == nil {
			return jswani.Null()
		}
		return b.wrap(st.el)
	})
	// The Node namespace lookups run against the owner element; a
	// detached Attr has no element context and resolves nothing.
	o.Set("lookupNamespaceURI", func(call jswani.FunctionCall) jswani.Value {
		if st.el != nil {
			if ns, ok := b.lookupNSURI(st.el, nsArg(call.Argument(0))); ok {
				return vm.ToValue(ns)
			}
		}
		return jswani.Null()
	})
	o.Set("lookupPrefix", func(call jswani.FunctionCall) jswani.Value {
		if st.el != nil {
			if p, ok := b.lookupNSPrefix(st.el, nsArg(call.Argument(0))); ok {
				return vm.ToValue(p)
			}
		}
		return jswani.Null()
	})
	o.Set("isDefaultNamespace", func(call jswani.FunctionCall) jswani.Value {
		ns := nsArg(call.Argument(0))
		if st.el != nil {
			return vm.ToValue(b.isDefaultNS(st.el, ns))
		}
		return vm.ToValue(ns == "")
	})
	get := func() jswani.Value {
		if st.el != nil {
			if v, ok := st.el.Attr[st.name]; ok {
				return vm.ToValue(v)
			}
		}
		return vm.ToValue(st.value)
	}
	set := func(v jswani.Value) {
		s := v.String()
		if st.el != nil {
			b.setAttrMutating(st.el, st.name, s)
			return
		}
		st.value = s
	}
	for _, name := range []string{"value", "nodeValue", "textContent"} {
		o.DefineAccessorProperty(name, vm.ToValue(get), vm.ToValue(set), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	return o
}

// makeAttr returns the Attr object for the attribute name of el,
// creating and caching it on first use so repeated lookups are
// identical objects.
func (b *docBinding) makeAttr(el *dom.Node, name string) *jswani.Object {
	if o, ok := b.attrCache[el][name]; ok {
		return o
	}
	st := &attrState{el: el, name: name, ns: el.AttrNamespace(name), prefix: el.AttrPrefix(name), value: el.Attr[name]}
	o := b.attrObject(b.rt, st)
	if b.attrCache[el] == nil {
		b.attrCache[el] = map[string]*jswani.Object{}
	}
	b.attrCache[el][name] = o
	return o
}

// detachedAttr makes an Attr with no owner element (createAttribute).
func (b *docBinding) detachedAttr(name, ns, prefix string) *jswani.Object {
	return b.attrObject(b.rt, &attrState{name: name, ns: ns, prefix: prefix})
}

// detachAttr is called when the attribute name was removed from n:
// a cached Attr object becomes detached and keeps the old value.
func (b *docBinding) detachAttr(n *dom.Node, name, oldValue string) {
	o, ok := b.attrCache[n][name]
	if !ok {
		return
	}
	if st := b.attrStates[o]; st != nil {
		st.el = nil
		st.value = oldValue
	}
	delete(b.attrCache[n], name)
}

// lookupNSURI implements Node.lookupNamespaceURI starting at n.
// The walk only resolves at elements: the "xml" and "xmlns"
// prefixes are well-known there, an element's own prefix counts,
// and xmlns / xmlns:prefix attributes declare the rest. Starting
// nodes with no element context (a detached Attr, a document with
// no root, a fragment) resolve nothing, not even "xml".
func (b *docBinding) lookupNSURI(n *dom.Node, prefix string) (string, bool) {
	for node := n; node != nil; node = node.Parent {
		// "#document" and the other sentinel tags are not elements.
		if !isElementNode(node) || strings.HasPrefix(node.Tag, "#") {
			continue
		}
		if prefix == "xml" {
			return nsXML, true
		}
		if prefix == "xmlns" {
			return nsXMLNS, true
		}
		if node.NS != "" && node.Prefix == prefix {
			return node.NS, true
		}
		key := "xmlns"
		if prefix != "" {
			key = "xmlns:" + prefix
		}
		if v, ok := node.Attr[key]; ok {
			if v == "" {
				return "", false
			}
			return v, true
		}
	}
	return "", false
}

// lookupNSPrefix implements Node.lookupPrefix starting at n. Like
// lookupNSURI it only resolves at elements, so a starting node
// with no element context finds no prefix.
func (b *docBinding) lookupNSPrefix(n *dom.Node, ns string) (string, bool) {
	if ns == "" {
		return "", false
	}
	for node := n; node != nil; node = node.Parent {
		if !isElementNode(node) || strings.HasPrefix(node.Tag, "#") {
			continue
		}
		if ns == nsXML {
			return "xml", true
		}
		if ns == nsXMLNS {
			return "xmlns", true
		}
		if node.NS == ns && node.Prefix != "" {
			return node.Prefix, true
		}
		for k, v := range node.Attr {
			if strings.HasPrefix(k, "xmlns:") && v == ns {
				return k[len("xmlns:"):], true
			}
		}
	}
	return "", false
}

// isDefaultNS implements Node.isDefaultNamespace starting at n. The
// nearest element decides: an element with no prefix contributes
// its own namespace as the default; a prefixed element contributes
// its xmlns attribute when it has one, and otherwise the search
// continues outward. With no element at all the default namespace
// is the null namespace.
func (b *docBinding) isDefaultNS(n *dom.Node, ns string) bool {
	for node := n; node != nil; node = node.Parent {
		if !isElementNode(node) || strings.HasPrefix(node.Tag, "#") {
			continue
		}
		if node.Prefix == "" {
			return node.NS == ns
		}
		if v, ok := node.Attr["xmlns"]; ok {
			return v == ns
		}
	}
	return ns == ""
}

// isValidElementName is the loose name check document.createElement
// applies (the DOM "valid element name"): the first character must
// be a letter, '_', ':' or non-ASCII, and the rest must not contain
// ASCII whitespace or '>'. It deliberately accepts names the XML
// Name production rejects, such as "f<oo" or "f:o:o", which
// createElement must not throw for.
func isValidElementName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '>' || r == ' ' || r == '\t' || r == '\n' || r == '\f' || r == '\r' {
			return false
		}
		if i == 0 && !unicode.IsLetter(r) && r != '_' && r != ':' && r < 0x80 {
			return false
		}
	}
	return true
}
