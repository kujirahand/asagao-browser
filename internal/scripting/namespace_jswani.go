//go:build asagao_js

package scripting

import (
	"math"
	"strconv"
	"strings"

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

// The name productions of the current DOM Standard ("Name
// validation", Issue #866 stage 6). These replaced the XML Name /
// QName productions the standard used to reference: the checks are
// now character based, so names like "f}oo" or "f:o:o" are valid
// element names while "foo>" and "1foo" are not.
//
// isASCIIWhitespace reports whether r is one of the Infra ASCII
// whitespace code points (tab, LF, FF, CR, space — not VT).
func isASCIIWhitespace(r rune) bool {
	return r == '\t' || r == '\n' || r == '\f' || r == '\r' || r == ' '
}

// validNamespacePrefix: at least one code point, and no ASCII
// whitespace, NUL, "/" or ">".
func validNamespacePrefix(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if isASCIIWhitespace(r) || r == 0 || r == '/' || r == '>' {
			return false
		}
	}
	return true
}

// validAttributeLocalName: at least one code point, and no ASCII
// whitespace, NUL, "/", "=" or ">".
func validAttributeLocalName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if isASCIIWhitespace(r) || r == 0 || r == '/' || r == '=' || r == '>' {
			return false
		}
	}
	return true
}

// validElementLocalName is the DOM "valid element local name"
// production, used by createElement, createElementNS and
// createDocument: a name starting with an ASCII alpha may contain
// anything except ASCII whitespace, NUL, "/" and ">"; any other
// name must start with ":", "_" or a non-ASCII code point and
// continue with ASCII alphanumerics, "-", ".", ":", "_" or
// non-ASCII code points only.
func validElementLocalName(s string) bool {
	rs := []rune(s)
	if len(rs) == 0 {
		return false
	}
	first := rs[0]
	if (first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') {
		for _, r := range rs {
			if isASCIIWhitespace(r) || r == 0 || r == '/' || r == '>' {
				return false
			}
		}
		return true
	}
	if first != ':' && first != '_' && first < 0x80 {
		return false
	}
	for _, r := range rs[1:] {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
		case r == '-' || r == '.' || r == ':' || r == '_':
		case r >= 0x80:
		default:
			return false
		}
	}
	return true
}

// validDoctypeName is the DOM "valid doctype name" production used
// by createDocumentType: no ASCII whitespace, NUL or ">". The empty
// string is a valid doctype name.
func validDoctypeName(s string) bool {
	for _, r := range s {
		if isASCIIWhitespace(r) || r == 0 || r == '>' {
			return false
		}
	}
	return true
}

// nameContext selects the local-name production validateAndExtract
// applies: elements or attributes.
type nameContext int

const (
	nameContextElement nameContext = iota
	nameContextAttribute
)

// validateAndExtract is the DOM "validate and extract" algorithm:
// it splits qname at its first colon, validates the prefix and the
// local name (with the production for ctx), then checks the prefix
// against ns. It returns the prefix and local name, or an
// InvalidCharacterError / NamespaceError object to throw.
func (b *docBinding) validateAndExtract(ns, qname string, ctx nameContext) (prefix, local string, err *jswani.Object) {
	invalid := func() *jswani.Object {
		return mustObject(b.domExc("InvalidCharacterError", "'"+qname+"' is not a valid qualified name"))
	}
	local = qname
	hasPrefix := false
	if i := strings.IndexByte(qname, ':'); i >= 0 {
		prefix, local = qname[:i], qname[i+1:]
		hasPrefix = true
		if !validNamespacePrefix(prefix) {
			return "", "", invalid()
		}
	}
	if ctx == nameContextAttribute && !validAttributeLocalName(local) {
		return "", "", invalid()
	}
	if ctx == nameContextElement && !validElementLocalName(local) {
		return "", "", invalid()
	}
	nsErr := func(msg string) *jswani.Object {
		return mustObject(b.domExc("NamespaceError", msg))
	}
	switch {
	case hasPrefix && ns == "":
		return "", "", nsErr("The prefix '" + prefix + "' requires a namespace")
	case prefix == "xml" && ns != nsXML:
		return "", "", nsErr("The prefix 'xml' must be bound to the XML namespace")
	case (qname == "xmlns" || prefix == "xmlns") && ns != nsXMLNS:
		return "", "", nsErr("'" + qname + "' must be in the XMLNS namespace")
	case ns == nsXMLNS && qname != "xmlns" && prefix != "xmlns":
		return "", "", nsErr("The XMLNS namespace requires the 'xmlns' name or prefix")
	}
	return prefix, local, nil
}

// attrState is the state behind one Attr object. While the
// attribute is attached to an element, the value lives in the
// element's attribute map under key; name / ns / prefix / local
// are the attribute's identity, fixed at creation (setting an
// attribute through another prefix replaces the value, never the
// identity). doc is the owning document while detached.
type attrState struct {
	el     *dom.Node // nil when detached
	key    string    // storage key in el's attribute map
	name   string    // qualified name
	ns     string    // "" = null
	prefix string    // "" = null
	local  string
	value  string // value while detached
	doc    *jswani.Object
}

// currentValue is the attribute's live value.
func (st *attrState) currentValue() string {
	if st.el != nil {
		return st.el.Attr[st.key]
	}
	return st.value
}

// attrObject builds an Attr object over st and registers it. The
// object carries Attr.prototype (which chains to Node.prototype),
// so it answers the Node surface an attribute has: no parent, no
// children, no siblings (Issue #866).
func (b *docBinding) attrObject(vm *jswani.Runtime, st *attrState) *jswani.Object {
	o := vm.NewObject()
	if b.ifaces != nil && b.ifaces.attr != nil {
		o.SetPrototype(b.ifaces.attr)
	}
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
	getter("localName", func() jswani.Value { return vm.ToValue(st.local) })
	getter("ownerElement", func() jswani.Value {
		if st.el == nil {
			return jswani.Null()
		}
		return b.wrap(st.el)
	})
	// ownerDocument follows the owner element's document (so an
	// adopted element's attributes change document with it); a
	// detached attribute reports the document that created it.
	getter("ownerDocument", func() jswani.Value {
		if st.el != nil {
			return b.ownerDocOf(st.el).Val()
		}
		if st.doc != nil {
			return st.doc.Val()
		}
		return b.doc.Val()
	})
	// Node.baseURI: an attribute node's base URI is its document's
	// (the owner element's document when attached), matching the
	// other node kinds (Issue #866).
	getter("baseURI", func() jswani.Value {
		d := b.doc
		if st.el != nil {
			d = b.ownerDocOf(st.el)
		} else if st.doc != nil {
			d = st.doc
		}
		if d != nil {
			if v := d.Get("baseURI"); !v.IsZero() && !jswani.IsUndefined(v) && v.String() != "" {
				return v
			}
		}
		return vm.ToValue("about:blank")
	})
	// An attribute node is never in a tree: no parent, children or
	// siblings.
	for _, prop := range []string{"parentNode", "parentElement", "firstChild", "lastChild", "previousSibling", "nextSibling"} {
		o.Set(prop, jswani.Null())
	}
	getter("childNodes", func() jswani.Value { return b.emptyNodeList() })
	o.Set("hasChildNodes", func() bool { return false })
	o.Set("isSameNode", func(value jswani.Value) bool {
		return value.StrictEquals(o.Val())
	})
	o.Set("contains", func(call jswani.FunctionCall) jswani.Value {
		return vm.ToValue(call.Argument(0).StrictEquals(o.Val()))
	})
	o.Set("getRootNode", func() jswani.Value {
		if st.el == nil {
			return o.Val()
		}
		top := st.el
		for a := st.el; a != nil; a = a.Parent {
			if d, ok := b.docOwner[a]; ok {
				return d.Val()
			}
			top = a
		}
		return b.wrap(top)
	})
	o.Set("normalize", func() {})
	// cloneNode returns a detached copy with the same identity and
	// the current value.
	o.Set("cloneNode", func() jswani.Value {
		cp := &attrState{name: st.name, ns: st.ns, prefix: st.prefix, local: st.local,
			value: st.currentValue(), doc: st.doc}
		if cp.doc == nil && st.el != nil {
			cp.doc = b.ownerDocOf(st.el)
		}
		return b.attrObject(vm, cp).Val()
	})
	// isEqualNode compares attributes by namespace, local name and
	// value; the prefix is not compared.
	o.Set("isEqualNode", func(call jswani.FunctionCall) jswani.Value {
		ao, ok := call.Argument(0).AsObject()
		if !ok {
			return vm.ToValue(false)
		}
		other := b.attrStates[ao]
		return vm.ToValue(other != nil && other.ns == st.ns && other.local == st.local &&
			other.currentValue() == st.currentValue())
	})
	o.Set("compareDocumentPosition", func(call jswani.FunctionCall) jswani.Value {
		return vm.ToValue(b.attrDocPosition(st, call.Argument(0)))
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
			if v, ok := st.el.Attr[st.key]; ok {
				return vm.ToValue(v)
			}
		}
		return vm.ToValue(st.value)
	}
	set := func(v jswani.Value) {
		s := v.String()
		if st.el != nil {
			b.setAttrMutating(st.el, st.key, s)
			return
		}
		st.value = s
	}
	for _, name := range []string{"value", "nodeValue", "textContent"} {
		o.DefineAccessorProperty(name, vm.ToValue(get), vm.ToValue(set), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	return o
}

// makeAttr returns the Attr object for the attribute with the
// storage key of el, creating and caching it on first use so
// repeated lookups are identical objects.
func (b *docBinding) makeAttr(el *dom.Node, key string) *jswani.Object {
	if o, ok := b.attrCache[el][key]; ok {
		return o
	}
	st := &attrState{el: el, key: key, ns: el.AttrNamespace(key), prefix: el.AttrPrefix(key),
		local: el.AttrLocalName(key), value: el.Attr[key]}
	if st.prefix != "" {
		st.name = st.prefix + ":" + st.local
	} else {
		st.name = st.local
	}
	o := b.attrObject(b.rt, st)
	if b.attrCache[el] == nil {
		b.attrCache[el] = map[string]*jswani.Object{}
	}
	b.attrCache[el][key] = o
	return o
}

// detachedAttr makes an Attr with no owner element (createAttribute).
func (b *docBinding) detachedAttr(name, ns, prefix string) *jswani.Object {
	local := name
	if prefix != "" {
		local = name[len(prefix)+1:]
	}
	return b.attrObject(b.rt, &attrState{name: name, ns: ns, prefix: prefix, local: local})
}

// detachedAttrFor is detachedAttr owned by the document d.
func (b *docBinding) detachedAttrFor(d *jswani.Object, name, ns, prefix string) *jswani.Object {
	o := b.detachedAttr(name, ns, prefix)
	b.attrStates[o].doc = d
	return o
}

// detachAttr is called when the attribute with the storage key was
// removed from n: a cached Attr object becomes detached and keeps
// the old value and the element's document.
func (b *docBinding) detachAttr(n *dom.Node, key, oldValue string) {
	o, ok := b.attrCache[n][key]
	if !ok {
		return
	}
	if st := b.attrStates[o]; st != nil {
		st.el = nil
		st.value = oldValue
		st.doc = b.ownerDocOf(n)
	}
	delete(b.attrCache[n], key)
}

// attrDocPosition implements Attr.compareDocumentPosition: an
// attribute is contained by its owner element, ordered against
// the element's other attributes by list position, and
// disconnected from everything else.
func (b *docBinding) attrDocPosition(st *attrState, otherVal jswani.Value) int {
	const (
		disconnected = 1
		preceding    = 2
		following    = 4
		contains     = 8
		containedBy  = 16
		implSpecific = 32
	)
	otherObj, ok := otherVal.AsObject()
	if !ok {
		return disconnected | implSpecific | preceding
	}
	if other := b.attrStates[otherObj]; other != nil {
		if other == st {
			return 0
		}
		if st.el != nil && other.el == st.el {
			mine, theirs := indexOfKey(st.el, st.key), indexOfKey(st.el, other.key)
			if mine >= 0 && theirs >= 0 {
				if theirs > mine {
					return following | implSpecific
				}
				return preceding | implSpecific
			}
		}
		return disconnected | implSpecific | preceding
	}
	if st.el != nil {
		if otherVal.StrictEquals(b.wrap(st.el)) {
			return containedBy | implSpecific
		}
	}
	return disconnected | implSpecific | preceding
}

// indexOfKey is the position of key in n's attribute list, or -1.
func indexOfKey(n *dom.Node, key string) int {
	for i, e := range n.AttrEntries() {
		if e.Key == key {
			return i
		}
	}
	return -1
}

// emptyNodeList returns the binding's shared empty NodeList (the
// childNodes of an Attr).
func (b *docBinding) emptyNodeList() jswani.Value {
	arr := b.rt.NewArray()
	if b.ifaces != nil && b.ifaces.nodeList != nil {
		arr.SetPrototype(b.ifaces.nodeList)
	}
	return arr.Val()
}

// attrByQName returns the first attribute of n with the given
// qualified name, in attribute list order.
func attrByQName(n *dom.Node, qname string) (dom.AttrEntry, bool) {
	for _, e := range n.AttrEntries() {
		if e.Name == qname {
			return e, true
		}
	}
	return dom.AttrEntry{}, false
}

// attrByNS returns the attribute of n with the given namespace and
// local name (attributes are unique by that pair).
func attrByNS(n *dom.Node, ns, local string) (dom.AttrEntry, bool) {
	for _, e := range n.AttrEntries() {
		if e.NS == ns && e.Local == local {
			return e, true
		}
	}
	return dom.AttrEntry{}, false
}

// setAttrNodeOn implements setAttributeNode / setAttributeNodeNS
// (and NamedNodeMap.setNamedItem[NS]): the Attr takes the place of
// any attribute with the same namespace and local name; the
// replaced Attr is returned, or the Attr itself when it is already
// n's attribute.
func (b *docBinding) setAttrNodeOn(n *dom.Node, attrVal jswani.Value, byNS bool) jswani.Value {
	vm := b.rt
	var st *attrState
	ao, ok := attrVal.AsObject()
	if ok {
		st = b.attrStates[ao]
	}
	if st == nil {
		panic(vm.NewTypeError("Failed to execute 'setAttributeNode' on 'Element': parameter 1 is not of type 'Attr'."))
	}
	if st.el != nil && st.el != n {
		panic(b.domExc("InUseAttributeError", "Failed to execute 'setAttributeNode' on 'Element': The node provided is an attribute node that is already an attribute of another Element."))
	}
	if st.el == n {
		return attrVal
	}
	old := jswani.Null()
	pos := -1
	if e, found := attrByNS(n, st.ns, st.local); found {
		// Build the old Attr first: deleting the attribute
		// detaches it (detachAttr), keeping its value. The
		// replacement takes the replaced attribute's position
		// in the list rather than moving to the end.
		for i, en := range n.AttrEntries() {
			if en.Key == e.Key {
				pos = i
				break
			}
		}
		old = b.makeAttr(n, e.Key).Val()
		b.deleteAttrMutating(n, e.Key)
	}
	value := st.value
	key := dom.AttrKeyFor(st.ns, st.prefix, st.local)
	st.el = n
	st.key = key
	st.doc = nil
	if st.ns != "" || st.prefix != "" {
		n.SetAttrNS(key, st.ns, st.prefix)
	}
	// Register the object before the mutating write: the write
	// syncs the NamedNodeMap, which must find this very object in
	// the cache rather than minting a second Attr for the key.
	if b.attrCache[n] == nil {
		b.attrCache[n] = map[string]*jswani.Object{}
	}
	b.attrCache[n][key] = ao
	b.setAttrMutating(n, key, value)
	if pos >= 0 {
		moveAttrKeyTo(n, key, pos)
		b.syncNamedMap(n)
	}
	return old
}

// moveAttrKeyTo repositions key in n's attribute order.
func moveAttrKeyTo(n *dom.Node, key string, pos int) {
	rest := make([]string, 0, len(n.AttrOrder))
	for _, k := range n.AttrOrder {
		if k != key {
			rest = append(rest, k)
		}
	}
	if pos > len(rest) {
		pos = len(rest)
	}
	out := make([]string, 0, len(rest)+1)
	out = append(out, rest[:pos]...)
	out = append(out, key)
	out = append(out, rest[pos:]...)
	n.AttrOrder = out
}

// --- NamedNodeMap -------------------------------------------------
//
// element.attributes is one persistent object per element whose
// own properties are the indexed properties (enumerable) and the
// supported named properties (not enumerable), in attribute list
// order; length and the methods live on NamedNodeMap.prototype.
// syncNamedMap rebuilds the own properties after the attribute
// set changes; it runs from the binding's attribute writers.

// nnmReserved names the properties a NamedNodeMap never exposes
// as named properties, because the prototype chain already has
// them and they shadow named properties (WebIDL): the map's own
// prototype members and Object.prototype's.
var nnmReserved = map[string]bool{
	"length": true, "item": true, "getNamedItem": true, "getNamedItemNS": true,
	"setNamedItem": true, "setNamedItemNS": true,
	"removeNamedItem": true, "removeNamedItemNS": true,
	"keys": true, "values": true, "entries": true, "forEach": true,
	"constructor": true,
	"toString":    true, "toLocaleString": true, "valueOf": true,
	"hasOwnProperty": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"__defineGetter__": true, "__defineSetter__": true,
	"__lookupGetter__": true, "__lookupSetter__": true, "__proto__": true,
}

// namedMapFor returns n's NamedNodeMap object, creating and
// registering it on first use.
func (b *docBinding) namedMapFor(n *dom.Node) *jswani.Object {
	if b.namedMaps == nil {
		b.namedMaps = map[*dom.Node]*jswani.Object{}
		b.namedProps = map[*jswani.Object][]string{}
	}
	if o, ok := b.namedMaps[n]; ok {
		return o
	}
	o := b.rt.NewObject()
	if b.ifaces != nil && b.ifaces.namedNodeMap != nil {
		o.SetPrototype(b.ifaces.namedNodeMap)
		if b.ifaces.nnmTargets != nil {
			b.ifaces.nnmTargets[o] = &nnmTarget{b: b, n: n}
		}
	}
	b.namedMaps[n] = o
	b.syncNamedMap(n)
	return o
}

// syncNamedMap rebuilds the own properties of n's NamedNodeMap
// (if one exists) from the current attribute list.
func (b *docBinding) syncNamedMap(n *dom.Node) {
	o, ok := b.namedMaps[n]
	if !ok {
		return
	}
	for _, name := range b.namedProps[o] {
		_ = o.Delete(name)
	}
	names := []string{}
	entries := n.AttrEntries()
	for i, e := range entries {
		idx := strconv.Itoa(i)
		_ = o.DefineDataProperty(idx, b.makeAttr(n, e.Key).Val(),
			jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		names = append(names, idx)
	}
	// Supported property names: for an HTML element in an HTML
	// document only all-lowercase qualified names; the first
	// attribute with a name provides the value.
	htmlElInHTMLDoc := isElementNode(n) && n.NS == nsXHTML && !b.inXMLDoc(n)
	seen := map[string]bool{}
	for _, e := range entries {
		q := e.Name
		if seen[q] || nnmReserved[q] {
			continue
		}
		seen[q] = true
		if htmlElInHTMLDoc && q != asciiLowerAttrName(q) {
			continue
		}
		_ = o.DefineDataProperty(q, b.makeAttr(n, e.Key).Val(),
			jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
		names = append(names, q)
	}
	b.namedProps[o] = names
}

// nnmItem implements NamedNodeMap.item.
func (b *docBinding) nnmItem(n *dom.Node, arg jswani.Value) jswani.Value {
	f := arg.ToFloat()
	entries := n.AttrEntries()
	if math.IsNaN(f) || f < 0 || f >= float64(len(entries)) {
		return jswani.Null()
	}
	return b.makeAttr(n, entries[int(f)].Key).Val()
}

// nnmGetNamedItem implements NamedNodeMap.getNamedItem.
func (b *docBinding) nnmGetNamedItem(n *dom.Node, name string) jswani.Value {
	if e, ok := attrByQName(n, name); ok {
		return b.makeAttr(n, e.Key).Val()
	}
	return jswani.Null()
}

// nnmGetNamedItemNS implements NamedNodeMap.getNamedItemNS.
func (b *docBinding) nnmGetNamedItemNS(n *dom.Node, ns, local string) jswani.Value {
	if e, ok := attrByNS(n, ns, local); ok {
		return b.makeAttr(n, e.Key).Val()
	}
	return jswani.Null()
}

// nnmRemoveNamedItem implements NamedNodeMap.removeNamedItem.
func (b *docBinding) nnmRemoveNamedItem(n *dom.Node, name string) jswani.Value {
	e, ok := attrByQName(n, name)
	if !ok {
		panic(b.domExc("NotFoundError", "Failed to execute 'removeNamedItem' on 'NamedNodeMap': No item with name '"+name+"' was found."))
	}
	a := b.makeAttr(n, e.Key)
	b.deleteAttrMutating(n, e.Key)
	return a.Val()
}

// nnmRemoveNamedItemNS implements NamedNodeMap.removeNamedItemNS.
func (b *docBinding) nnmRemoveNamedItemNS(n *dom.Node, ns, local string) jswani.Value {
	e, ok := attrByNS(n, ns, local)
	if !ok {
		panic(b.domExc("NotFoundError", "Failed to execute 'removeNamedItemNS' on 'NamedNodeMap': No item with the given namespace and local name was found."))
	}
	a := b.makeAttr(n, e.Key)
	b.deleteAttrMutating(n, e.Key)
	return a.Val()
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
		if e, ok := attrByQName(node, key); ok {
			if e.Value == "" {
				return "", false
			}
			return e.Value, true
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
		for _, e := range node.AttrEntries() {
			if strings.HasPrefix(e.Name, "xmlns:") && e.Value == ns {
				return e.Name[len("xmlns:"):], true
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
		if e, ok := attrByQName(node, "xmlns"); ok {
			return e.Value == ns
		}
	}
	return ns == ""
}

// isValidElementName is the name check document.createElement
// applies: the DOM "valid element local name" production (see
// validElementLocalName). It deliberately accepts names the XML
// Name production rejects, such as "f<oo" or "f:o:o", which
// createElement must not throw for.
func isValidElementName(s string) bool {
	return validElementLocalName(s)
}
