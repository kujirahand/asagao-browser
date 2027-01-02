//go:build asagao_js

package scripting

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

const fragmentTag = "#document-fragment"

// commentTag marks a comment node created by document.createComment.
// The parser drops comments, so only script-created nodes carry it.
const commentTag = "#comment"

// doctypeTag marks a DocumentType node made by
// document.implementation.createDocumentType (name in Text, publicId and
// systemId in Attr).
const doctypeTag = "#doctype"

// piTag marks a processing instruction node made by
// document.createProcessingInstruction (target in Attr["target"],
// data in Text).
const piTag = "#processing-instruction"

// docChildList is one document's ordered child list (see
// docBinding.docKids, Issue #862).
type docChildList struct{ list []*dom.Node }

// docMutators holds one document object's child-mutation methods
// in FunctionCall form, so the generic Node.prototype methods can
// dispatch to them when a script calls e.g.
// Node.prototype.insertBefore.call(doc, node, child) (Issue #866).
type docMutators struct {
	appendChild     func(call jswani.FunctionCall) jswani.Value
	insertBefore    func(call jswani.FunctionCall) jswani.Value
	removeChild     func(call jswani.FunctionCall) jswani.Value
	replaceChild    func(call jswani.FunctionCall) jswani.Value
	append          func(call jswani.FunctionCall) jswani.Value
	prepend         func(call jswani.FunctionCall) jswani.Value
	replaceChildren func(call jswani.FunctionCall) jswani.Value
}

func (l *docChildList) index(c *dom.Node) int {
	for i, x := range l.list {
		if x == c {
			return i
		}
	}
	return -1
}

func (l *docChildList) remove(c *dom.Node) bool {
	if i := l.index(c); i >= 0 {
		l.list = append(l.list[:i], l.list[i+1:]...)
		return true
	}
	return false
}

// topOf returns the document-level child at or above n, with the child
// list holding it; nil when n's tree is not a document's child (a
// detached tree).
func (b *docBinding) topOf(n *dom.Node) (*dom.Node, *docChildList) {
	for a := n; a != nil; a = a.Parent {
		if h, ok := b.docKids[a]; ok {
			return a, h
		}
	}
	return nil, nil
}

// inXMLDoc reports whether n belongs to an XML document: either
// its tree tops out at an XML document's child, or the factory
// that created it belonged to one.
func (b *docBinding) inXMLDoc(n *dom.Node) bool {
	if top, _ := b.topOf(n); top != nil {
		if owner, ok := b.docOwner[top]; ok {
			return b.docXML[owner]
		}
	}
	for a := n; a != nil; a = a.Parent {
		if d, ok := b.createdDoc[a]; ok {
			return b.docXML[d]
		}
	}
	return false
}

// ownerDocOf returns the document object owning n: the document
// of the tree n sits in, else the document whose factory created
// it, else the main document. A shadow tree belongs to its host's
// document: at the top of a shadow tree the lookup continues at the
// host (Issue #980).
func (b *docBinding) ownerDocOf(n *dom.Node) *jswani.Object {
	for n != nil {
		if top, _ := b.topOf(n); top != nil {
			if owner, ok := b.docOwner[top]; ok {
				return owner
			}
		}
		var last *dom.Node
		for a := n; a != nil; a = a.Parent {
			if d, ok := b.createdDoc[a]; ok {
				return d
			}
			last = a
		}
		n = last.ShadowHost
	}
	return b.doc
}

// hostIncludingInclusiveAncestor reports whether a is a host-including
// inclusive ancestor of n: n itself, or reached from n by following
// Parent and, at the top of a shadow tree, the shadow root's host.
// Insertion validity checks use it, so that a host cannot be inserted
// into its own shadow tree: that cycle would make every later walk
// up the shadow-including tree (connection checks) loop forever.
func hostIncludingInclusiveAncestor(a, n *dom.Node) bool {
	for x := n; x != nil; {
		if x == a {
			return true
		}
		if x.Parent != nil {
			x = x.Parent
		} else {
			x = x.ShadowHost
		}
	}
	return false
}

// nodeConnected reports whether n is connected: its shadow-including
// root is a document — in this model, the topmost ancestor is held in
// some document's child list (a document-level child or the root of
// its tree). Node.isConnected and the custom element lifecycle share
// it.
func (b *docBinding) nodeConnected(n *dom.Node) bool {
	for a := n; a != nil; {
		if _, ok := b.docOwner[a]; ok {
			return true
		}
		if a.Parent != nil {
			a = a.Parent
			continue
		}
		// The top of a shadow tree: continue from the host —
		// connectedness is shadow-including.
		if a.ShadowHost != nil {
			a = a.ShadowHost
			continue
		}
		_, held := b.docKids[a]
		return held
	}
	return false
}

// reown sets the node document of n and its shadow-including
// descendants to d, by recording d in createdDoc (ownerDocOf follows
// it while the nodes are detached). Template contents are not
// descendants of their template (they live in b.contents), and the
// spec gives them a separate inert document; this model has none, so a
// content fragment simply follows its template's document and is
// re-owned along with it. Otherwise a deep-imported template's content
// would stay recorded in the source document, and inserting a node of
// the destination document into that content would adopt it back.
//
// Following contents makes the walk a graph walk, and that graph can
// cycle: two templates can each hold the other in their content. When
// a template itself is adopted, detach cuts such a cycle first, but a
// content fragment adopted directly has no Parent and no document
// child entry, so detach has nothing to cut and the walk would come
// back around (template → content → descendant → template) until the
// stack overflows. A visited set therefore processes every node once.
func (b *docBinding) reown(n *dom.Node, d *jswani.Object) {
	b.reownVisit(n, d, map[*dom.Node]bool{})
}

// reownVisit is reown's walk; seen holds the nodes already re-owned.
func (b *docBinding) reownVisit(n *dom.Node, d *jswani.Object, seen map[*dom.Node]bool) {
	if seen[n] {
		return
	}
	seen[n] = true
	b.createdDoc[n] = d
	if n.ShadowRoot != nil {
		b.reownVisit(n.ShadowRoot, d, seen)
	}
	if f, ok := b.contents[n]; ok {
		b.reownVisit(f, d, seen)
	}
	for _, ch := range n.Children {
		b.reownVisit(ch, d, seen)
	}
}

// adopt is the DOM "adopt" steps for n into the document d (Issue
// #980): n is removed from its parent (the removal reports its
// childList record, so the custom element lifecycle runs
// disconnectedCallback first), and when n's node document differs
// from d the subtree is re-owned and onAdopt reports the change with
// both documents, so adoptedCallback runs before the caller inserts n
// and connectedCallback follows. Document.adoptNode and every insertion
// (insertChildMode, the document child list) come through here. The
// old document is read before the removal, as the spec's adopt steps
// do: the removal runs disconnectedCallback, which may re-enter and
// move n to yet another document, and reading afterwards would then
// report that document instead of the one n was adopted from.
//
// After the removal, two cases need no report. If n already belongs
// to d, either it always did or the disconnectedCallback inserted it
// into d itself, and that inner insertion has already run adopt and
// reported the move; reporting again would fire adoptedCallback
// twice. If n was d's to begin with but a callback moved it elsewhere,
// it stays where the callback put it: that move did its own reporting,
// and taking it back here would undo the callback's work.
func (b *docBinding) adopt(n *dom.Node, d *jswani.Object) {
	old := b.ownerDocOf(n)
	detach(b, n)
	if b.ownerDocOf(n) == d || old == d {
		return
	}
	b.reown(n, d)
	if b.onAdopt != nil {
		b.onAdopt(n, old, d)
	}
}

// docOwns reports whether the document object d owns n: n is in the
// tree under d's root, or at or below one of d's document-level children.
func (b *docBinding) docOwns(d *jswani.Object, n *dom.Node) bool {
	if r := b.docRoots[d]; r != nil && connectedTo(n, r) {
		return true
	}
	top, _ := b.topOf(n)
	return top != nil && b.docOwner[top] == d
}

// compareDocLevel orders two nodes of the same document whose Go trees
// differ (a doctype against the root element, say): the node whose
// document-level child comes first precedes the other. handled is false
// when the plain tree comparison applies (same tree, a detached tree, or
// different documents).
func (b *docBinding) compareDocLevel(n, other *dom.Node) (int, bool) {
	tn, hn := b.topOf(n)
	to, ho := b.topOf(other)
	if hn == nil || ho == nil || hn != ho || tn == to {
		return 0, false
	}
	if hn.index(to) < hn.index(tn) {
		return docPosPreceding, true
	}
	return docPosFollowing, true
}

// attrsEqualNode compares two nodes' attribute lists the way
// isEqualNode does: same length, and every attribute of a matched
// by one of c with the same namespace, local name and value. The
// prefix and the list order are not compared.
func attrsEqualNode(a, c *dom.Node) bool {
	ea, ec := a.AttrEntries(), c.AttrEntries()
	if len(ea) != len(ec) {
		return false
	}
	used := make([]bool, len(ec))
	for _, x := range ea {
		found := false
		for i, y := range ec {
			if !used[i] && x.NS == y.NS && x.Local == y.Local && x.Value == y.Value {
				used[i], found = true, true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// isEqualNode implements Node.isEqualNode: same kind, same character
// data, same tag and attribute set (order ignored) and pairwise equal
// children. Doctype name / ids and PI target live in Text / Attr.
func isEqualNode(a, c *dom.Node) bool {
	if a == c {
		return true
	}
	kind := func(x *dom.Node) int {
		switch {
		case x.Tag == fragmentTag:
			return 11
		case x.IsCDATA():
			return 4
		case x.IsText():
			return 3
		case x.Tag == commentTag:
			return 8
		case x.Tag == doctypeTag:
			return 10
		case x.Tag == piTag:
			return 7
		}
		return 1
	}
	if kind(a) != kind(c) || a.Tag != c.Tag {
		return false
	}
	if kind(a) == 10 {
		// Doctype equality is the name and the public / system
		// ids. The ids live in the attribute map only when they
		// were set, so compare them directly (absent reads as "")
		// instead of comparing the whole attribute set.
		if a.Text != c.Text || a.Attr["publicId"] != c.Attr["publicId"] || a.Attr["systemId"] != c.Attr["systemId"] {
			return false
		}
	} else if !attrsEqualNode(a, c) {
		return false
	}
	if a.NS != c.NS || a.Prefix != c.Prefix {
		return false
	}
	if kind(a) != 1 && a.Text != c.Text {
		return false
	}
	if len(a.Children) != len(c.Children) {
		return false
	}
	for i := range a.Children {
		if !isEqualNode(a.Children[i], c.Children[i]) {
			return false
		}
	}
	return true
}

// removeDocChild detaches c from whichever document's child list
// holds it, if any (Issue #862).
func (b *docBinding) removeDocChild(c *dom.Node) {
	b.removeDocChildMode(c, true)
}

// removeDocChildMode is removeDocChild; with emit=false no childList
// record is queued, matching detachMode's emit=false.
func (b *docBinding) removeDocChildMode(c *dom.Node, emit bool) {
	if b == nil {
		return
	}
	if h, ok := b.docKids[c]; ok {
		var prevSib, nextSib *dom.Node
		if i := h.index(c); i >= 0 {
			if i > 0 {
				prevSib = h.list[i-1]
			}
			if i+1 < len(h.list) {
				nextSib = h.list[i+1]
			}
		}
		h.remove(c)
		// A removed document child keeps its ownerDocument (see
		// removeDocChildNode in makeDocument).
		owner, hasOwner := b.docOwner[c]
		if hasOwner {
			b.createdDoc[c] = owner
		}
		delete(b.docKids, c)
		delete(b.docOwner, c)
		b.syncDocChildList(h)
		// Report the removal like any childList change, so a custom
		// element leaving the document gets disconnectedCallback. A
		// child of a placeholder document still has the placeholder
		// root as its Parent, and detachMode reports its removal from
		// there; reporting here as well would duplicate the record.
		if emit && hasOwner && c.Parent == nil {
			if r := b.docRoots[owner]; r != nil {
				b.childListMutating(r, nil, []*dom.Node{c}, prevSib, nextSib)
			}
		}
	}
}

// newLiveNodeList builds the array-backed NodeList object whose
// contents mirror the node list kids() returns: item() and
// namedItem() read the current list at call time, and
// syncNodeList rewrites the indexed properties and length.
func newLiveNodeList(vm *jswani.Runtime, proto *jswani.Object, kids func() []*dom.Node, wrap func(*dom.Node) jswani.Value) *jswani.Object {
	arr := vm.NewArray()
	if proto != nil {
		_ = arr.SetPrototype(proto)
	}
	_ = arr.DefineDataProperty("item", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		f := call.Argument(0).ToFloat()
		list := kids()
		if math.IsNaN(f) || f < 0 || f >= float64(len(list)) {
			return jswani.Null()
		}
		return wrap(list[int(f)])
	}), jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	_ = arr.DefineDataProperty("namedItem", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		name := call.Argument(0).String()
		for _, n := range kids() {
			if n.Attr["id"] == name {
				return wrap(n)
			}
		}
		for _, n := range kids() {
			if v, ok := n.Attr["name"]; ok && v == name {
				return wrap(n)
			}
		}
		return jswani.Null()
	}), jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	return arr
}

// syncNodeList rewrites o's indexed properties and length from
// kids: setting the indices first and the length last both grows
// and truncates the array correctly.
func syncNodeList(o *jswani.Object, kids []*dom.Node, wrap func(*dom.Node) jswani.Value) {
	for i, c := range kids {
		_ = o.Set(strconv.Itoa(i), wrap(c))
	}
	_ = o.Set("length", len(kids))
}

// syncChildList refreshes n's cached childNodes list, if one was
// ever taken, from its current children (Issue #866).
func (b *docBinding) syncChildList(n *dom.Node) {
	if b == nil || n == nil {
		return
	}
	if o, ok := b.childLists[n]; ok && o != nil {
		syncNodeList(o, n.Children, b.wrap)
	}
}

// childListFor returns n's childNodes list: the same live
// NodeList object on every access, kept in sync by the mutation
// funnels (Issue #866).
func (b *docBinding) childListFor(n *dom.Node) jswani.Value {
	if o, ok := b.childLists[n]; ok && o != nil {
		b.syncChildList(n)
		return o.Val()
	}
	o := newLiveNodeList(b.rt, b.ifaces.nodeList, func() []*dom.Node { return n.Children }, b.wrap)
	b.childLists[n] = o
	b.syncChildList(n)
	return o.Val()
}

// syncDocChildList refreshes a document's cached childNodes list.
func (b *docBinding) syncDocChildList(dk *docChildList) {
	if b == nil || dk == nil {
		return
	}
	if o, ok := b.docChildLists[dk]; ok && o != nil {
		syncNodeList(o, dk.list, b.wrap)
	}
}

// docChildListFor is childListFor for a document's child list.
func (b *docBinding) docChildListFor(dk *docChildList) jswani.Value {
	if o, ok := b.docChildLists[dk]; ok && o != nil {
		b.syncDocChildList(dk)
		return o.Val()
	}
	o := newLiveNodeList(b.rt, b.ifaces.nodeList, func() []*dom.Node { return dk.list }, b.wrap)
	b.docChildLists[dk] = o
	b.syncDocChildList(dk)
	return o.Val()
}

// installDocument exposes doc to vm as document, and makes window an alias
// of the global object. Scripts can read and mutate the tree (J-3),
// including innerHTML (Issue #92).
//
// docBinding is what installDocument hands back to the session.
type docBinding struct {
	// contents maps a <template> to its template contents fragment,
	// which lives outside the tree (Issue #542).
	contents map[*dom.Node]*dom.Node
	geometry func(*dom.Node) Geometry
	// ceDefined reports whether a custom element name is registered,
	// for the :defined pseudo-class. Set by installCustomElements.
	ceDefined func(string) bool
	// selState returns the dynamic pseudo-class state (:target, :focus,
	// :focus-within) for one selector query; see css.MatchEnv.State.
	// Set by installActiveElement; nil leaves every state unset.
	selState func() func(name string, n *dom.Node) bool
	// resolveHref resolves a raw href against the document base URL
	// for the href IDL property. Set by installLocation; nil outside
	// a session, where the attribute value is returned as is.
	resolveHref func(string) string
	// sanitizerOptions reads the sanitizer configuration of an HTML
	// insertion method's options (sanitizerConfigFromOptions, Issue
	// #953): nil for an unsafe method given no sanitizer. Set by
	// installSanitizer; nil leaves the insertion methods unsanitized.
	sanitizerOptions func(options jswani.Value, safe bool, dict, ctx string) *sanitizerConfig
	// ttHTML resolves an HTML insertion method's call through the
	// Trusted Types algorithms (Issue #958); markup is the call's
	// first argument stringified. It returns the markup to parse;
	// resolved is true when the resolved options are a
	// TrustedHTMLParserOptions, in which case cfg and run are final
	// and the caller must not consult the options argument. When
	// resolved is false the caller reads the configuration from the
	// options argument as usual (but uses the returned markup, which
	// a default policy may have rewritten). Set by
	// installTrustedTypes; nil outside a session.
	ttHTML func(call jswani.FunctionCall, markup string, unsafe bool, method, sink string) (string, *sanitizerConfig, bool, bool)
	// ttStream is ttHTML for the streaming insertion methods (Issue
	// #972), which take no markup argument: resolved reports that
	// cfg and run are final. Set by installTrustedTypes; nil outside
	// a session.
	ttStream func(call jswani.FunctionCall, unsafe bool, method, sink string) (cfg *sanitizerConfig, run bool, resolved bool)
	// newWritableStream wraps an underlying sink object in a
	// WritableStream for the streaming insertion methods (Issue
	// #972). Set by installStreams; nil outside a session.
	newWritableStream func(sink *jswani.Object) jswani.Value
	// ttLegacy resolves a legacy sink's value (innerHTML, outerHTML,
	// insertAdjacentHTML, Range.createContextualFragment) through the
	// Trusted Types algorithms (Issue #958): raw is the value, str
	// its stringification. It returns the markup to parse, the
	// sanitizer configuration a policy-provided
	// TrustedHTMLParserOptions carries (nil for none) and whether the
	// fragment's scripts run. active is false when trusted types do
	// not apply; the markup is then str and the caller keeps its
	// direct path. Set by installTrustedTypes.
	ttLegacy func(b *docBinding, raw jswani.Value, str string, n *dom.Node, sink string, runDefault bool) (markup string, cfg *sanitizerConfig, run bool, active bool)
	// preRemove, when set, runs the NodeIterator pre-remove steps
	// for a node just before it is detached (Issue #860). Set by
	// installDocument; nil in bindings without script support.
	preRemove func(n *dom.Node)
	// The Range live-adjustment dispatchers (Issue #866, phase 4),
	// set by installDocument next to preRemove; nil in bindings
	// without script support. rangeInsert runs after a child was
	// inserted into a parent (parent wrapper + index), rangeRemove
	// runs the pre-remove steps for a node still attached,
	// rangeReplaceData reports a CharacterData replace-data span,
	// rangeSplit a Text split (after the tail was inserted) and
	// rangeMerge a normalize merge (before the data is appended).
	rangeInsert      func(parent jswani.Value, index int)
	rangeRemove      func(n *dom.Node)
	rangeReplaceData func(n *dom.Node, offset, count, newLen int)
	rangeSplit       func(n, tail *dom.Node, offset int)
	rangeMerge       func(survivor, removed *dom.Node)
	// createRangeFor builds a Range whose initial boundary points
	// are the given document object.
	createRangeFor func(docObj *jswani.Object) jswani.Value
	// createEventFn is the session's document.createEvent function,
	// set by installCreateEvent after installDocument returns;
	// makeDocument gives it to detached documents created later as
	// an own property (Issue #881).
	createEventFn jswani.Value
	// document is the parsed document, used by the innerHTML
	// setter to register inserted <style> sheets.
	document *dom.Document
	// docKids and docOwner track document-level children (Issue
	// #862): a document's children are its doctype, its root element
	// and any nodes appended to the document itself. Those have no
	// place in the element tree (their Go Parent is nil, or the
	// "#document" placeholder of an empty document), so each
	// document keeps an ordered list and these maps let the node
	// wrappers answer parentNode / nextSibling / previousSibling
	// for them. docKids maps a child node to its document's list
	// holder; docOwner maps it to the document object.
	docKids  map[*dom.Node]*docChildList
	docOwner map[*dom.Node]*jswani.Object
	// docRoots maps a document object to its root node (the root
	// argument of makeDocument), for Node.contains /
	// compareDocumentPosition with a document argument.
	docRoots map[*jswani.Object]*dom.Node
	// docXML records which document objects are XML documents (no
	// body), for tag-name casing and the XMLDocument prototype.
	docXML map[*jswani.Object]bool
	// noBrowse records the document objects that have no browsing
	// context (created by new Document(), DOMImplementation,
	// DOMParser or a clone): an iframe inside one reports a null
	// contentWindow / contentDocument (Issue #866).
	noBrowse map[*jswani.Object]bool
	// docOpen records the documents document.open has opened and
	// close has not closed yet (Issue #907).
	docOpen map[*jswani.Object]bool
	// createdDoc records, for a script-created node, the document
	// object whose factory made it, so ownerDocument and the
	// tagName casing of not-yet-attached nodes follow their own
	// document rather than the main one (Issue #866).
	createdDoc map[*dom.Node]*jswani.Object
	// ifaces is the runtime's interface set (prototypes and
	// constructors), for building Attr and NamedNodeMap objects
	// outside the wrap closure.
	ifaces *interfaceSet
	// docLists maps a document object to its child list, for
	// Document.isEqualNode.
	docLists map[*jswani.Object]*docChildList
	// docMutate maps a document object to its child-mutation
	// methods, for the generic Node.prototype dispatch.
	docMutate map[*jswani.Object]*docMutators
	// docFactories maps a document object to its factory methods
	// (createElement, importNode, ...), for the generic
	// Document.prototype dispatch (Issue #876).
	docFactories map[*jswani.Object]map[string]jswani.Value
	// liveColl builds a live HTMLCollection proxy over a lister;
	// set by installDocument (where the wrap closure lives), for
	// the binding-level users: window named access and
	// HTMLSelectElement.options (Issue #866).
	liveColl func(lister func() []*dom.Node) jswani.Value
	// childLists caches each node's one live childNodes NodeList;
	// docChildLists does the same for a document's child list.
	// The mutation funnels keep them in sync (Issue #866).
	childLists    map[*dom.Node]*jswani.Object
	docChildLists map[*docChildList]*jswani.Object
	// namedMaps holds each element's persistent NamedNodeMap
	// object; namedProps records the own property names currently
	// defined on one map, so a sync can remove them again
	// (namespace_jswani.go).
	namedMaps  map[*dom.Node]*jswani.Object
	namedProps map[*jswani.Object][]string
	// attrStates / attrCache back the Attr objects (namespace_jswani.go).
	attrStates map[*jswani.Object]*attrState
	attrCache  map[*dom.Node]map[string]*jswani.Object
	// rt is the runtime the binding was installed on, for building
	// Attr objects outside the wrap closure.
	rt *jswani.Runtime
	// unitsOf returns the UTF-16 code units of a string value.
	// Converting a JS string to a Go string replaces lone
	// surrogates with U+FFFD, which would hide them from the
	// XML name / character validation of processing instruction
	// attributes (Issue #866); the units keep them visible.
	unitsOf func(v jswani.Value) []uint16
	// domExc builds a DOMException (or an Error named like one when
	// DOMException is missing) for use from the DOM bindings.
	domExc func(name, msg string) jswani.Value
	// root is the tree root (the html element), used to resync the
	// document after jobs.
	root *dom.Node
	// wrap maps a node to its (cached) JS object.
	wrap func(n *dom.Node) jswani.Value
	// nodeOf maps a JS value back to its node, or nil when v is not a
	// node wrapper.
	nodeOf func(v jswani.Value) *dom.Node
	// doc is the JS document object.
	doc *jswani.Object
	// newDocument makes a detached document object over root (see
	// domimplementation_jswani.go). It shares this binding's node registry,
	// so nodes made in it can be adopted by the main document.
	newDocument func(root *dom.Node, doc *dom.Document) *jswani.Object
	// scriptHook, when set by the session, is called from appendChild
	// for every script element in a subtree inserted into the
	// document (connected to the root), so dynamically added scripts
	// can run. Scripts in detached subtrees are not called until the
	// subtree is connected.
	scriptHook func(n *dom.Node)
	// linkHook, when set by the session, is called from appendChild
	// for every link element in a subtree inserted into the document
	// (connected to the root), so a dynamically added stylesheet link
	// can fire load / error. Links in detached subtrees are not called
	// until the subtree is connected.
	linkHook func(n *dom.Node)
	// frameConnected, when set by the session, reports whether n is
	// connected to the root of an iframe's own document rather than the
	// main document's root, so scripts and links inserted into a frame
	// document fire the hooks too (frames_jswani.go).
	frameConnected func(n *dom.Node) bool
	// onMutate, when set by the session, is called for every DOM
	// mutation the binding performs (childList, attributes and
	// characterData), so MutationObserver records can be queued
	// (mutation_jswani.go). It is the MutationObserver counterpart
	// of scriptHook.
	onMutate func(ev *mutationEvent)
	// onStateClear, when set by the session, is called with a node
	// that was just detached without a record (the insert steps'
	// re-entrancy guard), so the custom element engine can clear the
	// connection state of its subtree (customelements_jswani.go). It
	// only clears state: no callback runs.
	onStateClear func(n *dom.Node)
	// slotChanged, when set by the session, is called with a slot
	// whose assigned nodes changed, so a slotchange event can be
	// queued (slotchange_jswani.go, Issue #956).
	slotChanged func(slot *dom.Node)
	// readyState, when set by the session, reports the live
	// document.readyState of the main document ("loading",
	// "interactive" or "complete"). Without it the document counts as
	// fully parsed and reports "complete".
	readyState func() string
	// implementation, when set by the session, returns the
	// DOMImplementation object belonging to the given document
	// (each document has its own; see installDOMImplementation).
	implementation func(docObj *jswani.Object) jswani.Value
	// onFormStateChange, when set by the session, is called after a
	// script changes a control's checked state. That is not a DOM
	// mutation but can change which selectors (:checked) match.
	onFormStateChange func()
	// onCreate, when set by the session, is called with the root of a
	// subtree made by createElement or cloneNode, so defined custom
	// elements in it can be upgraded at once (customelements_jswani.go).
	onCreate func(n *dom.Node)
	// onAdopt, when set by the session, is called by adopt with the
	// root of a subtree that moved from document oldDoc to newDoc,
	// after its removal and before its insertion, so custom elements
	// in it get adoptedCallback (customelements_jswani.go, Issue #980).
	onAdopt func(n *dom.Node, oldDoc, newDoc *jswani.Object)
	// eventTargetProto is EventTarget.prototype (see interfaces_jswani.go).
	eventTargetProto *jswani.Object
	// setEventTargetHook sets what `new EventTarget()` (and super() of
	// a subclass) returns (see interfaceSet.setEventTargetHook).
	setEventTargetHook func(h func(newTarget jswani.Value) jswani.Value)
	// setHTMLElementHook sets what super() of a custom element class
	// returns (see interfaceSet.setHTMLElementHook).
	setHTMLElementHook func(h func(newTarget jswani.Value) jswani.Value)
	// protoFor returns the stock prototype for n, used to undo an
	// upgrade whose constructor failed.
	protoFor func(n *dom.Node) *jswani.Object
	// foreignProto, when set by the session, overrides the
	// prototype wrap gives a node that belongs to another session's
	// tree (framebridge_jswani.go, Issue #881); it reports false to
	// keep the stock prototype.
	foreignProto func(n *dom.Node) (*jswani.Object, bool)
	// nodeSheets / refSheets cache the CSSStyleSheet objects of
	// in-tree elements and of parsed document sheets (Issue #490,
	// cssom_jswani.go).
	nodeSheets map[*dom.Node]*jswani.Object
	refSheets  map[int]*jswani.Object
	// docRefSheets is refSheets for detached documents (DOMParser,
	// createHTMLDocument, ...): per document, the CSSStyleSheet
	// objects of its own doc.Sheets entries (Issue #907).
	docRefSheets map[*dom.Document]map[int]*jswani.Object
	// cssSheetProto is the CSSStyleSheet.prototype object, set by
	// installCSSStyleSheet; every sheet object gets it as prototype
	// so instanceof works for parsed and constructed sheets alike
	// (Issue #570). sheetStates maps a sheet object back to its
	// backing state for the prototype methods (replace/replaceSync).
	cssSheetProto *jswani.Object
	sheetStates   map[*jswani.Object]*cssSheet
	// sheetRefOf records, for a <style> element a script inserted,
	// the doc.Sheets entry the insertion registered, so the
	// element's sheet and the document.styleSheets entry are the
	// same object.
	sheetRefOf map[*dom.Node]int
	// linkRefOf caches the <link> element <-> doc.Sheets pairing
	// once resolved (the resolution itself is by document order;
	// caching keeps the pairing stable if scripts later reorder
	// or prepend links — Sol review, Issue #490).
	linkRefOf map[*dom.Node]int
	// shadow is the minimal Shadow DOM state (shadow_jswani.go).
	shadow *shadowState
}

// installDocument exposes doc to vm. decorate, if non-nil, is called once
// for every element object as it is created (the session adds event
// methods there).
func installDocument(vm *jswani.Runtime, doc *dom.Document, decorate func(o *jswani.Object, n *dom.Node)) *docBinding {
	ifaces := installInterfaces(vm)
	// mkAttrErr builds the error the DOM bindings throw: a real
	// DOMException (with its legacy code) when the constructor is
	// available, a named Error otherwise. Despite the name it is
	// used for every named DOM error of this binding, not only
	// attribute ones.
	mkAttrErr, _ := jswani.AssertFunction(ceRun(vm, `(function(name, msg) {
		if (typeof DOMException === "function") { return new DOMException(msg, name); }
		var e = new Error(msg); e.name = name; return e;
	})`))
	invalidName := func(name string) *jswani.Object {
		v, _ := mkAttrErr(jswani.Undefined(), vm.ToValue("InvalidCharacterError"),
			vm.ToValue("The string contains invalid characters: "+name))
		return mustObject(v)
	}
	// notFound builds an Error named NotFoundError, the
	// DOMException a browser throws from the child-manipulation
	// methods when the target node is not a child (Issue #727).
	notFound := func(msg string) *jswani.Object {
		v, _ := mkAttrErr(jswani.Undefined(), vm.ToValue("NotFoundError"), vm.ToValue(msg))
		return mustObject(v)
	}
	// indexSize builds an Error named IndexSizeError, thrown by the
	// CharacterData offset methods when the offset is past the end.
	indexSize := func(msg string) *jswani.Object {
		v, _ := mkAttrErr(jswani.Undefined(), vm.ToValue("IndexSizeError"), vm.ToValue(msg))
		return mustObject(v)
	}
	b := &docBinding{contents: map[*dom.Node]*dom.Node{},
		docKids: map[*dom.Node]*docChildList{}, docOwner: map[*dom.Node]*jswani.Object{},
		docRoots: map[*jswani.Object]*dom.Node{}, docXML: map[*jswani.Object]bool{},
		noBrowse:      map[*jswani.Object]bool{},
		docOpen:       map[*jswani.Object]bool{},
		ifaces:        ifaces,
		docLists:      map[*jswani.Object]*docChildList{},
		docMutate:     map[*jswani.Object]*docMutators{},
		docFactories:  map[*jswani.Object]map[string]jswani.Value{},
		childLists:    map[*dom.Node]*jswani.Object{},
		docChildLists: map[*docChildList]*jswani.Object{},
		namedMaps:     map[*dom.Node]*jswani.Object{},
		namedProps:    map[*jswani.Object][]string{},
		rt:            vm,
		createdDoc:    map[*dom.Node]*jswani.Object{},
		attrStates:    map[*jswani.Object]*attrState{},
		attrCache:     map[*dom.Node]map[string]*jswani.Object{}}
	b.domExc = func(name, msg string) jswani.Value {
		v, _ := mkAttrErr(jswani.Undefined(), vm.ToValue(name), vm.ToValue(msg))
		return v
	}
	if fnVal, err := vm.RunString(`(function (s) { s = String(s); var a = new Array(s.length); for (var i = 0; i < s.length; i++) { a[i] = s.charCodeAt(i); } return a; })`); err == nil {
		if fn, ok := jswani.AssertFunction(fnVal); ok {
			b.unitsOf = func(v jswani.Value) []uint16 {
				res, err := fn(jswani.Undefined(), v)
				if err != nil {
					return nil
				}
				arr, ok := res.Export().([]interface{})
				if !ok {
					return nil
				}
				units := make([]uint16, len(arr))
				for i, e := range arr {
					switch n := e.(type) {
					case int64:
						units[i] = uint16(n)
					case int:
						units[i] = uint16(n)
					case float64:
						units[i] = uint16(n)
					}
				}
				return units
			}
		}
	}
	wrapped := map[*dom.Node]*jswani.Object{}
	nodes := map[*jswani.Object]*dom.Node{}
	var wrap func(n *dom.Node) jswani.Value
	// all returns the elements under root (excluding root) in document
	// order; assigned below, before any script can call it.
	var all func(root *dom.Node, match func(*dom.Node) bool) []*dom.Node
	// matches compiles a selector for the query methods; assigned
	// below, before any script can call it.
	var matches func(sel string, scope *dom.Node) func(*dom.Node) bool
	// wrapAll returns the found nodes as an array carrying item() and
	// namedItem(), an approximation of HTMLCollection / NodeList. The
	// methods are non-enumerable so for-in over the array is unchanged.
	wrapAll := func(found []*dom.Node) jswani.Value {
		vals := make([]interface{}, len(found))
		for i, n := range found {
			vals[i] = wrap(n)
		}
		arr := vm.NewArray(vals...)
		_ = arr.DefineDataProperty("item", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			f := call.Argument(0).ToFloat()
			if math.IsNaN(f) || f < 0 || f >= float64(len(found)) {
				return jswani.Null()
			}
			return wrap(found[int(f)])
		}), jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
		_ = arr.DefineDataProperty("namedItem", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			name := call.Argument(0).String()
			for _, n := range found {
				if n.Attr["id"] == name {
					return wrap(n)
				}
			}
			for _, n := range found {
				if v, ok := n.Attr["name"]; ok && v == name {
					return wrap(n)
				}
			}
			return jswani.Null()
		}), jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
		return arr.Val()
	}
	// wrapColl is wrapAll with the array's prototype set to proto
	// (NodeList.prototype or HTMLCollection.prototype), so the result
	// is an instance of that global; both chain to Array.prototype.
	wrapColl := func(found []*dom.Node, proto *jswani.Object) jswani.Value {
		v := wrapAll(found)
		mustObject(v).SetPrototype(proto)
		return v
	}
	// wrapLiveColl builds a live HTMLCollection (Issue #866, final
	// phase): a proxy whose indexed and named properties are
	// answered from lister, which re-runs the query on every access,
	// so a held collection tracks DOM changes. HTMLCollection is a
	// WebIDL legacy platform object (Issue #905): its supported
	// indexed and named properties are virtual and refuse [[Set]],
	// [[DefineOwnProperty]] and [[Delete]] (the traps report failure,
	// which sloppy mode ignores and strict mode turns into a
	// TypeError); no indexed property can be defined at all, even
	// past the end. They appear in Object.getOwnPropertyNames ahead
	// of any expando. Expandos (own properties a script set or
	// defined) live on the plain target object, whose prototype is
	// HTMLCollection.prototype; they take precedence over named
	// properties, including ones that appear later, and can shadow
	// the prototype's item / namedItem. An assignment whose receiver
	// is not the collection itself (an Object.create child) creates
	// the property on that receiver instead.
	wrapLiveColl := func(lister func() []*dom.Node) jswani.Value {
		ct := &collTarget{lister: lister, wrap: wrap}
		target := vm.NewObject()
		target.SetPrototype(ifaces.htmlCollection)
		// ownExpandos names the target's own properties; ownDescs
		// keeps the descriptors of the ones made by defineProperty
		// (those made by assignment are plain writable / enumerable /
		// configurable data properties).
		ownExpandos := map[string]bool{}
		ownDescs := map[string]jswani.PropertyDescriptor{}
		// self is the proxy, assigned right after it is built.
		var self *jswani.Object
		isSelf := func(receiver jswani.Value) bool {
			ro, ok := receiver.AsObject()
			return !ok || ro == self || ro == target
		}
		hasOwn := func(prop string) bool {
			if ownExpandos[prop] {
				return true
			}
			return slices.Contains(target.GetOwnPropertyNames(), prop)
		}
		// canonIdx reports whether an integer key is an array index
		// (2^32-1 is not one); other integers are named-property keys.
		canonIdx := func(idx int) bool { return idx >= 0 && idx < math.MaxUint32 }
		idxOf := func(s string) (int, bool) {
			if s == "" {
				return 0, false
			}
			u, err := strconv.ParseUint(s, 10, 32)
			if err != nil || u == math.MaxUint32 || strconv.FormatUint(u, 10) != s {
				return 0, false
			}
			return int(u), true
		}
		descFor := func(prop string) (jswani.PropertyDescriptor, bool) {
			if idx, ok := idxOf(prop); ok {
				if els := lister(); idx < len(els) {
					return jswani.PropertyDescriptor{Value: wrap(els[idx]), Writable: jswani.FLAG_FALSE, Enumerable: jswani.FLAG_TRUE, Configurable: jswani.FLAG_TRUE}, true
				}
				return jswani.PropertyDescriptor{}, false
			}
			if n := ct.named(prop); n != nil {
				return jswani.PropertyDescriptor{Value: wrap(n), Writable: jswani.FLAG_FALSE, Enumerable: jswani.FLAG_FALSE, Configurable: jswani.FLAG_TRUE}, true
			}
			return jswani.PropertyDescriptor{}, false
		}
		// ownDesc is the descriptor of the expando prop: the recorded
		// defineProperty descriptor (its value refreshed), else a
		// plain writable / enumerable / configurable data property.
		ownDesc := func(prop string) jswani.PropertyDescriptor {
			if d, ok := ownDescs[prop]; ok {
				if !d.IsAccessor() {
					d.Value = target.Get(prop)
				}
				return d
			}
			return jswani.PropertyDescriptor{Value: target.Get(prop), Writable: jswani.FLAG_TRUE, Enumerable: jswani.FLAG_TRUE, Configurable: jswani.FLAG_TRUE}
		}
		// getOwnDesc resolves [[GetOwnProperty]] for a string key:
		// expandos first, then the supported indexed / named
		// properties, then a scan of the target.
		getOwnDesc := func(prop string) jswani.PropertyDescriptor {
			if hasOwn(prop) {
				return ownDesc(prop)
			}
			if d, ok := descFor(prop); ok {
				return d
			}
			for _, k := range target.GetOwnPropertyNames() {
				if k == prop {
					return jswani.PropertyDescriptor{Value: target.Get(prop), Writable: jswani.FLAG_TRUE, Enumerable: jswani.FLAG_TRUE, Configurable: jswani.FLAG_TRUE}
				}
			}
			return jswani.PropertyDescriptor{}
		}
		// setOnReceiver is an assignment whose receiver is not the
		// collection (an Object.create child): the property is
		// created on the receiver.
		setOnReceiver := func(receiver jswani.Value, prop string, value jswani.Value) bool {
			ro, ok := receiver.AsObject()
			if !ok {
				return false
			}
			return ro.DefineDataProperty(prop, value, jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_TRUE) == nil
		}
		// setNamed is [[Set]] on the collection itself for a key that
		// is not an array index.
		setNamed := func(prop string, value jswani.Value) bool {
			if hasOwn(prop) {
				return target.Set(prop, value) == nil
			}
			if ct.named(prop) != nil {
				return false
			}
			if target.Set(prop, value) != nil {
				return false
			}
			ownExpandos[prop] = true
			return true
		}
		// defineNamed is [[DefineOwnProperty]] for a key that is not
		// an array index: refused while a named property (not
		// shadowed by an expando) exists, otherwise forwarded to the
		// target and recorded as an expando. Fields the descriptor
		// leaves unset keep their previous values (or default to
		// false for a new property), as the target's own definition
		// does.
		defineNamed := func(prop string, desc jswani.PropertyDescriptor) bool {
			had := hasOwn(prop)
			if !had && ct.named(prop) != nil {
				return false
			}
			var err error
			if desc.IsAccessor() {
				err = target.DefineAccessorProperty(prop, desc.Getter, desc.Setter, desc.Configurable, desc.Enumerable)
			} else {
				err = target.DefineDataProperty(prop, desc.Value, desc.Writable, desc.Configurable, desc.Enumerable)
			}
			if err != nil {
				return false
			}
			var prev jswani.PropertyDescriptor
			if had {
				prev = ownDesc(prop)
			}
			rec := desc
			if rec.Configurable == jswani.FLAG_NOT_SET {
				rec.Configurable = prev.Configurable
			}
			if rec.Configurable == jswani.FLAG_NOT_SET {
				rec.Configurable = jswani.FLAG_FALSE
			}
			if rec.Enumerable == jswani.FLAG_NOT_SET {
				rec.Enumerable = prev.Enumerable
			}
			if rec.Enumerable == jswani.FLAG_NOT_SET {
				rec.Enumerable = jswani.FLAG_FALSE
			}
			generic := !desc.IsAccessor() && desc.Value.IsZero() && desc.Writable == jswani.FLAG_NOT_SET
			if desc.IsAccessor() || (generic && prev.IsAccessor()) {
				if rec.Getter.IsZero() {
					rec.Getter = prev.Getter
				}
				if rec.Setter.IsZero() {
					rec.Setter = prev.Setter
				}
				rec.Writable = jswani.FLAG_NOT_SET
			} else {
				if rec.Writable == jswani.FLAG_NOT_SET {
					rec.Writable = prev.Writable
				}
				if rec.Writable == jswani.FLAG_NOT_SET {
					rec.Writable = jswani.FLAG_FALSE
				}
			}
			ownExpandos[prop] = true
			ownDescs[prop] = rec
			return true
		}
		// deleteNamed is [[Delete]] for a key that is not an array
		// index: expandos are deleted, supported named properties
		// refuse, and anything else succeeds.
		deleteNamed := func(prop string) bool {
			if hasOwn(prop) {
				if target.Delete(prop) != nil {
					return false
				}
				delete(ownExpandos, prop)
				delete(ownDescs, prop)
				return true
			}
			return ct.named(prop) == nil
		}
		traps := &jswani.ProxyTrapConfig{
			Get: func(target *jswani.Object, prop string, receiver jswani.Value) jswani.Value {
				if hasOwn(prop) {
					return target.Get(prop)
				}
				if idx, ok := idxOf(prop); ok {
					if els := lister(); idx < len(els) {
						return wrap(els[idx])
					}
					return jswani.Undefined()
				}
				if n := ct.named(prop); n != nil {
					return wrap(n)
				}
				if prop == "length" && !isSelf(receiver) {
					// The length getter on HTMLCollection.prototype
					// brand-checks its receiver; resolving it through
					// target.Get would call it with the target as this
					// and lose the check (Issue #905).
					panic(vm.NewTypeError("Failed to execute 'length' on 'HTMLCollection': the object is not an HTMLCollection."))
				}
				if v := target.Get(prop); !v.IsZero() {
					return v
				}
				return jswani.Undefined()
			},
			GetIdx: func(target *jswani.Object, idx int, _ jswani.Value) jswani.Value {
				if canonIdx(idx) {
					if els := lister(); idx < len(els) {
						return wrap(els[idx])
					}
					return jswani.Undefined()
				}
				prop := strconv.Itoa(idx)
				if hasOwn(prop) {
					return target.Get(prop)
				}
				if n := ct.named(prop); n != nil {
					return wrap(n)
				}
				return jswani.Undefined()
			},
			Set: func(_ *jswani.Object, prop string, value jswani.Value, receiver jswani.Value) bool {
				if !isSelf(receiver) {
					return setOnReceiver(receiver, prop, value)
				}
				if !hasOwn(prop) {
					if _, ok := idxOf(prop); ok {
						return false
					}
				}
				return setNamed(prop, value)
			},
			SetIdx: func(_ *jswani.Object, idx int, value jswani.Value, receiver jswani.Value) bool {
				prop := strconv.Itoa(idx)
				if !isSelf(receiver) {
					return setOnReceiver(receiver, prop, value)
				}
				if canonIdx(idx) {
					return false
				}
				return setNamed(prop, value)
			},
			Has: func(target *jswani.Object, prop string) bool {
				if idx, ok := idxOf(prop); ok {
					return idx < len(lister())
				}
				if ct.named(prop) != nil {
					return true
				}
				v := target.Get(prop)
				return !v.IsZero()
			},
			HasIdx: func(_ *jswani.Object, idx int) bool {
				if canonIdx(idx) {
					return idx < len(lister())
				}
				prop := strconv.Itoa(idx)
				return hasOwn(prop) || ct.named(prop) != nil
			},
			GetOwnPropertyDescriptor: func(_ *jswani.Object, prop string) jswani.PropertyDescriptor {
				return getOwnDesc(prop)
			},
			GetOwnPropertyDescriptorIdx: func(_ *jswani.Object, idx int) jswani.PropertyDescriptor {
				if canonIdx(idx) {
					if els := lister(); idx < len(els) {
						return jswani.PropertyDescriptor{Value: wrap(els[idx]), Writable: jswani.FLAG_FALSE, Enumerable: jswani.FLAG_TRUE, Configurable: jswani.FLAG_TRUE}
					}
					return jswani.PropertyDescriptor{}
				}
				return getOwnDesc(strconv.Itoa(idx))
			},
			DefineProperty: func(_ *jswani.Object, prop string, desc jswani.PropertyDescriptor) bool {
				if _, ok := idxOf(prop); ok {
					return false
				}
				return defineNamed(prop, desc)
			},
			DefinePropertyIdx: func(_ *jswani.Object, idx int, desc jswani.PropertyDescriptor) bool {
				if canonIdx(idx) {
					return false
				}
				return defineNamed(strconv.Itoa(idx), desc)
			},
			OwnKeys: func(target *jswani.Object) *jswani.Object {
				els := lister()
				keys := make([]interface{}, 0, len(els))
				seen := map[string]bool{}
				for i := range els {
					s := strconv.Itoa(i)
					seen[s] = true
					keys = append(keys, s)
				}
				for _, name := range ct.supportedNames() {
					seen[name] = true
					keys = append(keys, name)
				}
				for _, k := range target.GetOwnPropertyNames() {
					if !seen[k] {
						keys = append(keys, k)
					}
				}
				return vm.NewArray(keys...)
			},
			DeleteProperty: func(_ *jswani.Object, prop string) bool {
				if !hasOwn(prop) {
					if idx, ok := idxOf(prop); ok {
						return idx >= len(lister())
					}
				}
				return deleteNamed(prop)
			},
			DeletePropertyIdx: func(_ *jswani.Object, idx int) bool {
				if canonIdx(idx) {
					return idx >= len(lister())
				}
				return deleteNamed(strconv.Itoa(idx))
			},
		}
		proxy := vm.NewProxy(target, traps)
		po := mustObject(vm.ToValue(proxy))
		self = po
		ifaces.collTargets[target] = ct
		ifaces.collTargets[po] = ct
		return po.Val()
	}
	b.liveColl = wrapLiveColl
	// byTag matches by qualified name. In an HTML document the
	// argument is ASCII-lowercased for HTML-namespace elements only;
	// every other element is compared with the argument as given.
	byTag := func(tag string, htmlDoc bool) func(*dom.Node) bool {
		lowered := asciiLowerAttrName(tag)
		return func(n *dom.Node) bool {
			// getElementsByTagName matches elements only: "*"
			// must not sweep up comments or text (Issue #866).
			if !isElementNode(n) {
				return false
			}
			if tag == "*" {
				return true
			}
			if htmlDoc && n.NS == nsXHTML {
				return n.Tag == lowered
			}
			return n.Tag == tag
		}
	}
	// byTagNS matches by namespace URI and local name; "*" matches any.
	byTagNS := func(nsURI, local string) func(*dom.Node) bool {
		return func(n *dom.Node) bool {
			if !isElementNode(n) {
				return false
			}
			if nsURI != "*" && n.NS != nsURI {
				return false
			}
			if local != "*" {
				l := n.Tag
				if n.Prefix != "" {
					l = l[len(n.Prefix)+1:]
				}
				if l != local {
					return false
				}
			}
			return true
		}
	}
	// byClass matches elements whose class attribute contains every
	// token in names, as getElementsByClassName requires. An empty
	// query matches nothing.
	byClass := func(names string) func(*dom.Node) bool {
		want := splitASCIIWhitespace(names)
		return func(n *dom.Node) bool {
			if len(want) == 0 {
				return false
			}
			have := splitASCIIWhitespace(n.Attr["class"])
			for _, w := range want {
				if !slices.Contains(have, w) {
					return false
				}
			}
			return true
		}
	}
	// unwrap maps a JS value back to its node; anything else throws TypeError.
	unwrap := func(v jswani.Value) *dom.Node {
		if o, ok := v.AsObject(); ok {
			if n, ok := nodes[o]; ok {
				return n
			}
		}
		panic(vm.NewTypeError("argument is not a node"))
	}
	// hierarchyErr builds the HierarchyRequestError DOMException
	// the child-manipulation methods throw when a validity check
	// fails (Issue #866). It is declared before insertChildMode so the
	// post-adoption revalidation there can throw it too.
	hierarchyErr := func(msg string) *jswani.Object {
		v, _ := mkAttrErr(jswani.Undefined(), vm.ToValue("HierarchyRequestError"), vm.ToValue(msg))
		return mustObject(v)
	}
	checkChild := func(n, c *dom.Node) {
		if n.IsText() {
			panic(vm.NewTypeError("cannot append to a text node"))
		}
		if hostIncludingInclusiveAncestor(c, n) {
			panic(vm.NewTypeError("cannot append a node to itself or its descendant"))
		}
	}
	var insertChild func(n, c, before *dom.Node)
	// insertChildMode is insertChild; with emit=false the childList
	// record for the insertion is suppressed, so a fragment's
	// children can be inserted one by one and reported as a single
	// record by the fragment branch (as browsers do).
	var insertChildMode func(n, c, before *dom.Node, emit bool)
	insertChild = func(n, c, before *dom.Node) { insertChildMode(n, c, before, true) }
	insertChildMode = func(n, c, before *dom.Node, emit bool) {
		checkChild(n, c)
		if c.Tag == fragmentTag {
			// Flatten (nested fragments contribute their leaves)
			// and insert every leaf, then report one record whose
			// addedNodes are all the leaves.
			var leaves []*dom.Node
			var gather func(f *dom.Node)
			gather = func(f *dom.Node) {
				for _, child := range slices.Clone(f.Children) {
					if child.Tag == fragmentTag {
						gather(child)
					} else {
						leaves = append(leaves, child)
					}
				}
			}
			gather(c)
			at := len(n.Children)
			for i, x := range n.Children {
				if x == before {
					at = i
					break
				}
			}
			var prevSib *dom.Node
			if at > 0 {
				prevSib = n.Children[at-1]
			}
			// Emptying the fragment removes its children with
			// observers suppressed, then queues a single record
			// for the fragment itself with all of them as
			// removedNodes. The spec's insert algorithm queues
			// that record even when the insertion into the parent
			// is suppressed (replace / replace-all), so it is not
			// gated on emit (Issue #866).
			for _, leaf := range leaves {
				detachMode(b, leaf, false)
			}
			b.childListMutating(c, nil, leaves, nil, nil)
			b.syncChildList(c)
			for _, leaf := range leaves {
				insertChildMode(n, leaf, before, false)
			}
			if emit {
				b.childListMutating(n, leaves, nil, prevSib, before)
			}
			b.syncChildList(n)
			return
		}
		// The DOM insert steps adopt the node into the parent's
		// document first: removal (disconnectedCallback), then
		// adoptedCallback when the document changes, then the
		// insertion below and its record (connectedCallback), in
		// that order (Issue #980).
		b.adopt(c, b.ownerDocOf(n))
		// Callbacks run synchronously, so the adoptedCallback (or
		// disconnectedCallback) that adopt just ran may already have
		// inserted c somewhere else. The spec defers those reactions
		// until the insertion completes; this model cannot, so take c
		// out again before linking it here, keeping it in one place.
		// That removal reports a record too, and a disconnectedCallback
		// can put c back every time, so a second pass removes it
		// without a record: no record means no callback, and c is
		// then guaranteed to sit nowhere else.
		if _, held := b.docKids[c]; c.Parent != nil || held {
			detach(b, c)
		}
		if _, held := b.docKids[c]; c.Parent != nil || held {
			detachMode(b, c, false)
			// That removal had no record, so the custom element
			// engine never saw c leave; clear its connection state
			// here as well.
			if b.onStateClear != nil {
				b.onStateClear(c)
			}
		}
		// The callbacks may also have rearranged the tree so that c is
		// now an ancestor of n (an adoptedCallback appending n to
		// c, say). The check at the top ran before that; linking now
		// would make the Parent chain a cycle and every recursive tree
		// walk would overflow the stack, so validate again. This is the
		// spec's pre-insertion hierarchy check, so it throws
		// HierarchyRequestError rather than checkChild's TypeError.
		if hostIncludingInclusiveAncestor(c, n) {
			panic(hierarchyErr("cannot insert a node into itself or its descendant"))
		}
		// A callback may have moved c to another document after adopt
		// re-owned it, and the guard above took it back from there; its
		// recorded owner would then be that other document, and
		// ownerDocOf reads c's own record before n's, so ownerDocument
		// would disagree with the tree c actually lands in. Align the
		// record before linking. This fires no callback: the move was
		// already reported by the insertion that made it.
		if od := b.ownerDocOf(n); b.ownerDocOf(c) != od {
			b.reown(c, od)
		}
		c.Parent = n
		at := len(n.Children)
		for i, x := range n.Children {
			if x == before {
				at = i
				break
			}
		}
		n.Children = append(n.Children, nil)
		copy(n.Children[at+1:], n.Children[at:])
		n.Children[at] = c
		if b.rangeInsert != nil {
			b.rangeInsert(wrap(n), at)
		}
		var prevSib, nextSib *dom.Node
		if at > 0 {
			prevSib = n.Children[at-1]
		}
		if at+1 < len(n.Children) {
			nextSib = n.Children[at+1]
		}
		if emit {
			b.childListMutating(n, []*dom.Node{c}, nil, prevSib, nextSib)
		}
		b.syncChildList(n)
		if (b.scriptHook != nil || b.linkHook != nil) && (shadowConnectedTo(n, b.root) || (b.frameConnected != nil && b.frameConnected(n))) {
			// Collect the subtree's scripts first, in document
			// order: a running inline script may mutate the
			// subtree being inserted. The walk is shadow-
			// including: a script in a newly connected shadow
			// tree runs its post-connection steps too
			// (Issue #866).
			var scripts, links []*dom.Node
			var walk func(x *dom.Node)
			walk = func(x *dom.Node) {
				if x.Tag == "script" {
					scripts = append(scripts, x)
				}
				if x.Tag == "link" {
					links = append(links, x)
				}
				if x.ShadowRoot != nil {
					walk(x.ShadowRoot)
				}
				for _, ch := range x.Children {
					walk(ch)
				}
			}
			walk(c)
			if b.scriptHook != nil {
				for _, sc := range scripts {
					b.scriptHook(sc)
				}
			}
			if b.linkHook != nil {
				for _, l := range links {
					b.linkHook(l)
				}
			}
		}
		if b.document != nil && connectedTo(n, b.root) {
			// Style elements in a subtree take effect when the
			// subtree becomes connected: register their texts
			// as document sheets, like inserted scripts running.
			var walk func(x *dom.Node)
			walk = func(x *dom.Node) {
				if x.Tag == "style" {
					if b.sheetRefOf == nil {
						b.sheetRefOf = map[*dom.Node]int{}
					}
					// Re-inserting or moving an element that
					// already registered refreshes its entry
					// instead of duplicating the sheet (Sol
					// review, Issue #490).
					if idx, ok := b.sheetRefOf[x]; ok && idx < len(b.document.Sheets) {
						b.document.Sheets[idx].Text = textContent(x)
					} else {
						b.sheetRefOf[x] = len(b.document.Sheets)
						b.document.Sheets = append(b.document.Sheets,
							dom.SheetRef{Text: textContent(x)})
					}
				}
				for _, ch := range x.Children {
					walk(ch)
				}
			}
			walk(c)
		}
	}
	// looseNode resolves v to its node without throwing: a nil
	// node with nonInsertable set means v is a node-like object of
	// a kind that can never be inserted (a Document or an Attr),
	// which the validity steps reject with HierarchyRequestError
	// only after the earlier steps have had their say; a nil node
	// with the flag clear is not a node at all (a TypeError).
	looseNode := func(v jswani.Value) (n *dom.Node, nonInsertable bool) {
		obj, ok := v.AsObject()
		if !ok {
			return nil, false
		}
		if n, ok := nodes[obj]; ok {
			return n, false
		}
		if _, isDoc := b.docRoots[obj]; isDoc {
			return nil, true
		}
		if b.attrStates[obj] != nil {
			return nil, true
		}
		return nil, false
	}
	// checkInsertSteps12 runs pre-insertion validity steps 1-2 for
	// a tree parent: the parent must be an Element or a
	// DocumentFragment, and the node must not be a host-including
	// inclusive ancestor of the parent. A nil node (a Document/Attr
	// argument) cannot be an ancestor, so step 2 passes for it.
	checkInsertSteps12 := func(parent, node *dom.Node) {
		if !isElementNode(parent) && parent.Tag != fragmentTag {
			panic(hierarchyErr("the parent is not a node that can have children"))
		}
		if node != nil && hostIncludingInclusiveAncestor(node, parent) {
			panic(hierarchyErr("the node is an inclusive ancestor of the parent"))
		}
	}
	// checkInsertSteps45 runs pre-insertion validity steps 4-5 for
	// a tree parent: the node must be of an insertable kind (not a
	// document), and a doctype can only go into a document.
	checkInsertSteps45 := func(node *dom.Node, nonInsertable bool) {
		if nonInsertable || (node != nil && node.Tag == "#document") {
			panic(hierarchyErr("the node is not of a type that can be inserted"))
		}
		if node != nil && node.Tag == doctypeTag {
			panic(hierarchyErr("a doctype can only be inserted into a document"))
		}
	}
	// nodeAppendChild / nodeInsertBefore / nodeRemoveChild /
	// nodeReplaceChild are the shared bodies of the Node child
	// manipulation methods: the per-node wrappers install them as
	// own properties, and the Node.prototype dispatch at the end of
	// installDocument calls them for .call(parent, ...) use.
	nodeAppendChild := func(parent *dom.Node, child jswani.Value) jswani.Value {
		c, nonIns := looseNode(child)
		if c == nil && !nonIns {
			unwrap(child) // panics TypeError
		}
		checkInsertSteps12(parent, c)
		checkInsertSteps45(c, nonIns)
		insertChild(parent, c, nil)
		return child
	}
	nodeInsertBefore := func(parent *dom.Node, child, ref jswani.Value) jswani.Value {
		var r *dom.Node
		if !jswani.IsNull(ref) && !jswani.IsUndefined(ref) {
			r = unwrap(ref)
		}
		c, nonIns := looseNode(child)
		if c == nil && !nonIns {
			unwrap(child) // panics TypeError
		}
		checkInsertSteps12(parent, c)
		if r != nil && r.Parent != parent {
			panic(notFound("the reference child is not a child of this node"))
		}
		checkInsertSteps45(c, nonIns)
		if c != r {
			insertChild(parent, c, r)
		}
		return child
	}
	nodeRemoveChild := func(parent *dom.Node, child jswani.Value) jswani.Value {
		// A Document argument is a Node whose parent is not the
		// context node: NotFoundError, not a TypeError (Issue #866).
		if obj, ok := child.AsObject(); ok {
			if _, isDoc := b.docRoots[obj]; isDoc {
				panic(notFound("the node to be removed is not a child of this node"))
			}
		}
		c := unwrap(child)
		if c.Parent != parent {
			panic(notFound("the node to be removed is not a child of this node"))
		}
		detach(b, c)
		return child
	}
	// nodeReplaceChild is Node.replaceChild (Issue #727): the new
	// node takes the old child's place, and the old child is
	// returned, detached. A DocumentFragment new node contributes
	// its children, as in insertChild.
	//
	// The spec's replace algorithm, as browsers apply it
	// (Issue #866): the new node's own removal from its old
	// parent is a normal, observable removal — for an internal
	// replacement it is the first record, and for a self
	// replacement (newChild === oldChild) it is the only
	// removal record, followed by a record for the re-insertion.
	// The old child's removal is silent and folds into the
	// single combined record queued at the end, whose
	// previousSibling / nextSibling are the child's neighbours
	// taken before anything moved. The validity checks run in
	// the spec's order: parent type and ancestry
	// (HierarchyRequestError) before the replaced child's
	// membership (NotFoundError) before the new node's kind.
	nodeReplaceChild := func(parent *dom.Node, newChild, oldChild jswani.Value) jswani.Value {
		old := unwrap(oldChild)
		c, nonIns := looseNode(newChild)
		if c == nil && !nonIns {
			unwrap(newChild) // panics TypeError
		}
		checkInsertSteps12(parent, c)
		if old.Parent != parent {
			panic(notFound("Failed to execute 'replaceChild' on 'Node': The node to be replaced is not a child of this node."))
		}
		checkInsertSteps45(c, nonIns)
		idx := childIndex(parent, old)
		var prevSib, ref *dom.Node
		if idx > 0 {
			prevSib = parent.Children[idx-1]
		}
		if idx+1 < len(parent.Children) {
			ref = parent.Children[idx+1]
		}
		if ref == c {
			// The reference is the node's own next sibling.
			if ci := childIndex(parent, c); ci >= 0 && ci+1 < len(parent.Children) {
				ref = parent.Children[ci+1]
			} else {
				ref = nil
			}
		}
		// addedNodes are the fragment's leaves when the new
		// node is a fragment (snapshotted now: the insertion
		// below empties it), the node itself otherwise.
		var added []*dom.Node
		if c.Tag == fragmentTag {
			var gather func(f *dom.Node)
			gather = func(f *dom.Node) {
				for _, ch := range slices.Clone(f.Children) {
					if ch.Tag == fragmentTag {
						gather(ch)
					} else {
						added = append(added, ch)
					}
				}
			}
			gather(c)
		} else {
			added = []*dom.Node{c}
		}
		if c.Tag != fragmentTag && c.Parent != nil {
			detach(b, c)
		}
		var removed []*dom.Node
		if old.Parent == parent {
			removed = []*dom.Node{old}
			detachMode(b, old, false)
		}
		insertChildMode(parent, c, ref, false)
		b.childListMutating(parent, added, removed, prevSib, ref)
		return oldChild
	}
	// inserter backs the HTML insertion methods (setHTML, beforeHTML,
	// ... — Issue #907) installed on each wrapper below.
	inserter := &htmlInserter{vm: vm, b: b, insert: insertChild}
	wrap = func(n *dom.Node) jswani.Value {
		if n == nil {
			return jswani.Null()
		}
		if o, ok := wrapped[n]; ok {
			return o.Val()
		}
		o := vm.NewObject()
		proto := ifaces.protoFor(n)
		if b.foreignProto != nil {
			if p, ok := b.foreignProto(n); ok {
				proto = p
			}
		}
		o.SetPrototype(proto)
		wrapped[n] = o
		nodes[o] = n
		if isHTMLTemplate(n) {
			b.ensureContent(n)
		}
		// tagName is the qualified name, upper-cased (ASCII only) just
		// for HTML-namespace elements of HTML documents.
		tagName := strings.ToUpper(n.Tag)
		if isElementNode(n) {
			tagName = n.Tag
			if n.NS == nsXHTML && !b.inXMLDoc(n) {
				tagName = asciiUpperName(n.Tag)
			}
			// An element's tagName (and nodeName, set in the branch
			// below) follows its current document: adoption into an
			// XML document drops the upper-casing (Issue #876), so
			// both are live accessors rather than snapshots.
			tagNameOf := func() string {
				if n.NS == nsXHTML && !b.inXMLDoc(n) {
					return asciiUpperName(n.Tag)
				}
				return n.Tag
			}
			getter := vm.ToValue(func() string { return tagNameOf() })
			o.DefineAccessorProperty("tagName", getter, jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			o.DefineAccessorProperty("nodeName", getter, jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		} else {
			o.Set("tagName", tagName)
		}
		if n.Tag == fragmentTag {
			if n.ShadowHost != nil {
				o.SetPrototype(ifaces.shadowRoot)
			} else {
				o.SetPrototype(ifaces.documentFragment)
			}
			o.Set("nodeName", fragmentTag)
			o.Set("nodeType", 11)
			b.decorateShadowRoot(vm, o, n)
		} else if n.IsCDATA() {
			o.Set("nodeName", "#cdata-section")
			o.Set("nodeType", 4)
		} else if n.IsText() {
			o.Set("nodeName", "#text")
			o.Set("nodeType", 3)
		} else if n.Tag == commentTag {
			o.SetPrototype(ifaces.comment)
			o.Set("nodeName", "#comment")
			o.Set("nodeType", 8)
		} else if n.Tag == doctypeTag {
			o.SetPrototype(ifaces.documentType)
			o.Set("nodeName", n.Text)
			o.Set("nodeType", 10)
			o.Set("name", n.Text)
			o.Set("publicId", n.Attr["publicId"])
			o.Set("systemId", n.Attr["systemId"])
		} else if n.Tag == piTag {
			o.SetPrototype(ifaces.processingInstr)
			o.Set("nodeName", n.Attr["target"])
			o.Set("nodeType", 7)
			o.Set("target", n.Attr["target"])
		} else {
			if !isElementNode(n) {
				// Elements got a live nodeName accessor above.
				o.Set("nodeName", tagName)
			}
			o.Set("nodeType", 1)
		}
		// CharacterData.data (text and comment nodes) and Node.nodeValue:
		// both read and write n.Text on character data nodes. nodeValue
		// is null on every other node and assigning to it is a no-op.
		// Both data and nodeValue are [LegacyNullToEmptyString]:
		// null becomes the empty string in the setter, while
		// undefined still stringifies to "undefined".
		isCharData := n.IsText() || n.Tag == commentTag || n.Tag == piTag
		if isCharData {
			o.DefineAccessorProperty("data", vm.ToValue(func() string { return n.Text }),
				vm.ToValue(func(v jswani.Value) {
					// The data setter is a replace data (0, length,
					// value) for live ranges (Issue #866).
					s := v.String()
					if jswani.IsNull(v) {
						s = ""
					}
					if b.rangeReplaceData != nil {
						b.rangeReplaceData(n, 0, utf16Len(n.Text), utf16Len(s))
					}
					b.setCharacterDataMutatingAlways(n, s)
				}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			// CharacterData offset methods: offsets and counts are UTF-16
			// code units; an offset past the end throws IndexSizeError,
			// and a count running past the end is clamped.
			o.DefineAccessorProperty("length", vm.ToValue(func() int { return utf16Len(n.Text) }),
				jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			// span validates offset against the data and clamps count,
			// returning the code units and the clamped range.
			span := func(method string, call jswani.FunctionCall, withCount bool) ([]uint16, int, int) {
				u := utf16Units(n.Text)
				off := unsignedLong(call.Argument(0))
				if off > len(u) {
					panic(indexSize("Failed to execute '" + method + "' on 'CharacterData': The offset " +
						strconv.Itoa(off) + " is greater than the node's length (" + strconv.Itoa(len(u)) + ")."))
				}
				count := 0
				if withCount {
					count = unsignedLong(call.Argument(1))
					if off+count > len(u) {
						count = len(u) - off
					}
				}
				return u, off, count
			}
			replaceUnits := func(u []uint16, off, count int, data string) {
				if b.rangeReplaceData != nil {
					b.rangeReplaceData(n, off, count, utf16Len(data))
				}
				res := make([]uint16, 0, len(u)+len(data))
				res = append(res, u[:off]...)
				res = append(res, utf16Units(data)...)
				res = append(res, u[off+count:]...)
				b.setCharacterDataMutatingAlways(n, utf16String(res))
			}
			// WebIDL arity: calling a CharacterData method with
			// fewer arguments than it requires is a TypeError.
			needArgs := func(method string, call jswani.FunctionCall, count int) {
				if len(call.Arguments) < count {
					panic(vm.NewTypeError("Failed to execute '" + method + "' on 'CharacterData': " +
						strconv.Itoa(count) + " arguments required, but only " +
						strconv.Itoa(len(call.Arguments)) + " present."))
				}
			}
			o.Set("appendData", func(call jswani.FunctionCall) jswani.Value {
				needArgs("appendData", call, 1)
				u := utf16Units(n.Text)
				replaceUnits(u, len(u), 0, call.Argument(0).String())
				return jswani.Undefined()
			})
			o.Set("insertData", func(call jswani.FunctionCall) jswani.Value {
				needArgs("insertData", call, 2)
				u, off, _ := span("insertData", call, false)
				replaceUnits(u, off, 0, call.Argument(1).String())
				return jswani.Undefined()
			})
			o.Set("deleteData", func(call jswani.FunctionCall) jswani.Value {
				needArgs("deleteData", call, 2)
				u, off, count := span("deleteData", call, true)
				replaceUnits(u, off, count, "")
				return jswani.Undefined()
			})
			o.Set("replaceData", func(call jswani.FunctionCall) jswani.Value {
				needArgs("replaceData", call, 3)
				u, off, count := span("replaceData", call, true)
				replaceUnits(u, off, count, call.Argument(2).String())
				return jswani.Undefined()
			})
			o.Set("substringData", func(call jswani.FunctionCall) jswani.Value {
				needArgs("substringData", call, 2)
				u, off, count := span("substringData", call, true)
				return vm.ToValue(utf16String(u[off : off+count]))
			})
			if n.IsText() {
				// Text.splitText: the tail becomes a new node inserted
				// right after n (so mutation records fire); the CDATA
				// flag is copied.
				o.Set("splitText", func(call jswani.FunctionCall) jswani.Value {
					u, off, _ := span("splitText", call, false)
					tail := &dom.Node{Text: utf16String(u[off:]), CDATA: n.CDATA}
					if p := n.Parent; p != nil {
						var next *dom.Node
						if i := childIndex(p, n); i >= 0 && i+1 < len(p.Children) {
							next = p.Children[i+1]
						}
						insertChild(p, tail, next)
						// The split steps run after the tail is in
						// the tree (its insertion already shifted
						// parent boundary points); the data cut
						// below then needs no replace-data dispatch
						// of its own (Issue #866).
						if b.rangeSplit != nil {
							b.rangeSplit(n, tail, off)
						}
					} else if b.rangeReplaceData != nil {
						// No parent: only the replace-data steps
						// of the split apply.
						b.rangeReplaceData(n, off, len(u)-off, 0)
					}
					b.setCharacterDataMutating(n, utf16String(u[:off]))
					return wrap(tail)
				})
			}
		}
		o.DefineAccessorProperty("nodeValue", vm.ToValue(func() jswani.Value {
			if isCharData {
				return vm.ToValue(n.Text)
			}
			return jswani.Null()
		}), vm.ToValue(func(v jswani.Value) {
			if isCharData {
				s := charDataString(v)
				if b.rangeReplaceData != nil {
					b.rangeReplaceData(n, 0, utf16Len(n.Text), utf16Len(s))
				}
				b.setCharacterDataMutatingAlways(n, s)
			}
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// prefix and namespaceURI come from the element's own namespace
		// data; they are null for every non-element node (Issue #866).
		o.DefineAccessorProperty("prefix", vm.ToValue(func() jswani.Value {
			if isElementNode(n) && n.Prefix != "" {
				return vm.ToValue(n.Prefix)
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("namespaceURI", vm.ToValue(func() jswani.Value {
			if isElementNode(n) && n.NS != "" {
				return vm.ToValue(n.NS)
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// attrNameFor converts a qualified name argument of the
		// non-namespace attribute methods: ASCII-lowercased only
		// for HTML elements in HTML documents. A foreign element
		// (any other namespace, e.g. an SVG element or one made
		// by createElementNS) keeps the name's case, so an
		// attribute set as "A" is not found as "a" (and SVG's
		// viewBox keeps its case).
		attrNameFor := func(name string) string {
			if b.inXMLDoc(n) {
				return name
			}
			if n.NS != "" && n.NS != nsXHTML {
				return name
			}
			return asciiLowerAttrName(name)
		}
		// findAttrByNS is attrByNS bound to n, returning the
		// storage key.
		findAttrByNS := func(ns, local string) (string, bool) {
			if e, ok := attrByNS(n, ns, local); ok {
				return e.Key, true
			}
			return "", false
		}
		// setAttrNode implements setAttributeNode /
		// setAttributeNodeNS (and NamedNodeMap.setNamedItem[NS])
		// for this element.
		setAttrNode := func(attrVal jswani.Value, byNS bool) jswani.Value {
			return b.setAttrNodeOn(n, attrVal, byNS)
		}
		o.DefineAccessorProperty("id", vm.ToValue(func() string { return n.Attr["id"] }),
			vm.ToValue(func(v string) { b.setAttrMutating(n, "id", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Element.slot reflects the slot attribute (Issue #866).
		o.DefineAccessorProperty("slot", vm.ToValue(func() string { return n.Attr["slot"] }),
			vm.ToValue(func(v string) { b.setAttrMutating(n, "slot", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Element.assignedSlot: the slot of the parent host's
		// shadow tree this node is assigned to (the first slot
		// whose name matches the slot attribute, "" being the
		// default slot, or the assign() slot in manual mode), or
		// null when there is none or the shadow root is closed.
		// Only the no-namespace slot attribute counts (Issues
		// #866, #956).
		o.DefineAccessorProperty("assignedSlot", vm.ToValue(func() jswani.Value {
			slot := b.findAssignedSlot(n)
			if slot == nil {
				return jswani.Null()
			}
			if b.shadow != nil && b.shadow.modes[n.Parent] == "closed" {
				return jswani.Null()
			}
			return wrap(slot)
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Node.textContent: a DocumentType's text content is null
		// and assigning to it does nothing (Issue #866).
		if n.Tag == doctypeTag {
			o.DefineAccessorProperty("textContent", vm.ToValue(func() jswani.Value { return jswani.Null() }),
				vm.ToValue(func(string) {}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		} else {
			o.DefineAccessorProperty("textContent", vm.ToValue(func() string { return textContent(n) }),
				vm.ToValue(func(v string) { b.setTextContentMutating(n, v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		if !n.IsText() {
			o.DefineAccessorProperty("innerText", vm.ToValue(func() string { return textContent(n) }),
				vm.ToValue(func(v string) { b.setTextContentMutating(n, v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			o.DefineAccessorProperty("innerHTML", vm.ToValue(func() string {
				// A <template>'s innerHTML is its contents fragment's
				// (Issue #542).
				if isHTMLTemplate(n) {
					return innerHTMLOf(b.ensureContent(n))
				}
				return innerHTMLOf(n)
			}), vm.ToValue(func(val jswani.Value) {
				// innerHTML is [LegacyNullToEmptyString] in the DOM
				// Parsing spec: null becomes "", while undefined
				// still stringifies to "undefined" (Issue #907,
				// WPT innerhtml-07).
				v := val.String()
				if jswani.IsNull(val) {
					v = ""
				}
				target, ctxTag := n, n.Tag
				if isHTMLTemplate(n) {
					target, ctxTag = b.ensureContent(n), "template"
				}
				// Trusted Types (Issue #958): when the document requires
				// them, the value goes through the default policy (or a
				// TrustedHTML unwraps), and a policy's parser options can
				// sanitize the fragment or let its scripts run.
				if b.ttLegacy != nil {
					sink := "Element innerHTML"
					if n.Tag == fragmentTag && n.ShadowHost != nil {
						sink = "ShadowRoot innerHTML"
					}
					if markup, cfg, run, active := b.ttLegacy(b, val, v, n, sink, false); active {
						setInnerHTMLResolved(b, target, ctxTag, markup, cfg, run)
						return
					}
				}
				setInnerHTMLIn(b, target, ctxTag, v)
			}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			if isHTMLTemplate(n) {
				// template.content (Issue #542): the contents fragment
				// holding the template's content outside the tree.
				o.DefineAccessorProperty("content", vm.ToValue(func() jswani.Value { return wrap(b.ensureContent(n)) }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
			if isElementNode(n) {
				// Element.outerHTML (Issue #866): the getter
				// serializes the element itself; the setter parses
				// the value as a fragment in the parent's context
				// and replaces the element with the result, like
				// insertAdjacentHTML splices its nodes (scripts in
				// the fragment do not run).
				o.DefineAccessorProperty("outerHTML", vm.ToValue(func() string {
					var sb strings.Builder
					serializeHTML(n, &sb)
					return sb.String()
				}), vm.ToValue(func(val jswani.Value) {
					// outerHTML is [LegacyNullToEmptyString], like
					// innerHTML above (Issue #907, WPT outerhtml-02).
					v := val.String()
					if jswani.IsNull(val) {
						v = ""
					}
					// Trusted Types (Issue #958) come first, before the
					// parent checks, as in the setter's steps. When
					// they apply, the fragment's scripts are marked
					// started unless a policy's options let them run.
					markup, cfg, run, ttActive := v, (*sanitizerConfig)(nil), false, false
					if b.ttLegacy != nil {
						markup, cfg, run, ttActive = b.ttLegacy(b, val, v, n, "Element outerHTML", false)
					}
					parent := n.Parent
					if parent == nil {
						if _, isDocChild := b.docKids[n]; isDocChild {
							panic(b.domExc("NoModificationAllowedError", "Failed to set 'outerHTML' on 'Element': This element's parent is of type '#document', which is not an element node."))
						}
						return
					}
					// A DocumentFragment parent parses as in a body
					// element (DOM Parsing, outerHTML setter step 4).
					ctxTag := parent.Tag
					if !isElementNode(parent) {
						ctxTag = "body"
					}
					nodes, sheets := parseLegacyFragment(ctxTag, markup, cfg, ttActive && !run)
					idx := childIndex(parent, n)
					if idx < 0 {
						return
					}
					var prevSib, nextSib *dom.Node
					if idx > 0 {
						prevSib = parent.Children[idx-1]
					}
					if idx+1 < len(parent.Children) {
						nextSib = parent.Children[idx+1]
					}
					for _, c := range nodes {
						c.Parent = parent
					}
					merged := make([]*dom.Node, 0, len(parent.Children)+len(nodes)-1)
					merged = append(merged, parent.Children[:idx]...)
					merged = append(merged, nodes...)
					merged = append(merged, parent.Children[idx+1:]...)
					parent.Children = merged
					n.Parent = nil
					b.childListMutating(parent, nodes, []*dom.Node{n}, prevSib, nextSib)
					b.syncChildList(parent)
					if b.document != nil && connectedTo(parent, b.root) {
						for _, t := range sheets {
							b.document.Sheets = append(b.document.Sheets, dom.SheetRef{Text: t})
						}
					}
					// Options that resolved runScripts true run the
					// fragment's scripts (Trusted Types only).
					if ttActive && run {
						b.runInsertedScripts(parent, nodes)
					}
				}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
			o.Set("insertAdjacentHTML", func(call jswani.FunctionCall) jswani.Value {
				// The raw text value is kept for Trusted Types (Issue
				// #958), which run before the position is checked.
				position, text := call.Argument(0).String(), call.Argument(1).String()
				markup, cfg, run, ttActive := text, (*sanitizerConfig)(nil), false, false
				if b.ttLegacy != nil {
					markup, cfg, run, ttActive = b.ttLegacy(b, call.Argument(1), text, n, "Element insertAdjacentHTML", false)
				}
				insertAdjacentHTMLWith(vm, b, n, position, markup, cfg, ttActive && run)
				return jswani.Undefined()
			})
			o.Set("insertAdjacentElement", func(position string, el jswani.Value) jswani.Value {
				c := unwrap(el)
				if !isElementNode(c) {
					panic(vm.NewTypeError("insertAdjacentElement: argument is not an element"))
				}
				switch asciiLower(position) {
				case "beforebegin", "afterbegin", "beforeend", "afterend":
				default:
					panic(b.domExc("SyntaxError", "insertAdjacentElement: invalid position "+position))
				}
				// beforebegin / afterend on a document's root
				// element would insert into the document itself,
				// which an element can never legally do
				// (HierarchyRequestError, Issue #866).
				docLevel := func() {
					if _, ok := b.docOwner[n]; ok && (n.Parent == nil || n.Parent.Tag == "#document") {
						panic(hierarchyErr("cannot insert an element next to the document element"))
					}
				}
				switch asciiLower(position) {
				case "beforebegin":
					docLevel()
					p := n.Parent
					if p == nil {
						return jswani.Null()
					}
					if c != n {
						insertChild(p, c, n)
					}
					return el
				case "afterbegin":
					var ref *dom.Node
					if len(n.Children) > 0 {
						ref = n.Children[0]
					}
					if c != ref { // already the first child: no-op, as in insertBefore
						insertChild(n, c, ref)
					}
					return el
				case "beforeend":
					insertChild(n, c, nil)
					return el
				case "afterend":
					docLevel()
					p := n.Parent
					if p == nil {
						return jswani.Null()
					}
					if c != n {
						var ref *dom.Node
						if i := childIndex(p, n); i+1 < len(p.Children) {
							ref = p.Children[i+1]
						}
						if c != ref { // already right after n: no-op, as in insertBefore
							insertChild(p, c, ref)
						}
					}
					return el
				}
				return jswani.Null()
			})
			o.Set("insertAdjacentText", func(position, text string) {
				c := &dom.Node{Text: text}
				switch asciiLower(position) {
				case "beforebegin", "afterend":
					// Next to a document's root element the
					// parent is the document, and a text node
					// can never go into a document
					// (HierarchyRequestError, Issue #866).
					if _, ok := b.docOwner[n]; ok && (n.Parent == nil || n.Parent.Tag == "#document") {
						panic(hierarchyErr("cannot insert text next to the document element"))
					}
					p := n.Parent
					if p == nil {
						return
					}
					var ref *dom.Node
					if asciiLower(position) == "beforebegin" {
						ref = n
					} else if i := childIndex(p, n); i+1 < len(p.Children) {
						ref = p.Children[i+1]
					}
					insertChild(p, c, ref)
				case "afterbegin":
					var ref *dom.Node
					if len(n.Children) > 0 {
						ref = n.Children[0]
					}
					insertChild(n, c, ref)
				case "beforeend":
					insertChild(n, c, nil)
				default:
					panic(b.domExc("SyntaxError", "insertAdjacentText: invalid position "+position))
				}
			})
		}
		o.Set("getAttribute", func(name string) jswani.Value {
			if e, ok := attrByQName(n, attrNameFor(name)); ok {
				return vm.ToValue(e.Value)
			}
			return jswani.Null()
		})
		o.Set("hasAttribute", func(name string) bool {
			_, ok := attrByQName(n, attrNameFor(name))
			return ok
		})
		if isElementNode(n) {
			o.Set("hasAttributes", func() bool { return len(n.Attr) > 0 })
			o.Set("getAttributeNS", func(call jswani.FunctionCall) jswani.Value {
				if k, ok := findAttrByNS(nsArg(call.Argument(0)), call.Argument(1).String()); ok {
					return vm.ToValue(n.Attr[k])
				}
				return jswani.Null()
			})
			o.Set("hasAttributeNS", func(call jswani.FunctionCall) jswani.Value {
				_, ok := findAttrByNS(nsArg(call.Argument(0)), call.Argument(1).String())
				return vm.ToValue(ok)
			})
			o.Set("setAttributeNS", func(call jswani.FunctionCall) jswani.Value {
				if len(call.Arguments) < 3 {
					panic(vm.NewTypeError("Failed to execute 'setAttributeNS' on 'Element': 3 arguments required, but only %d present.", len(call.Arguments)))
				}
				ns := nsArg(call.Argument(0))
				qname := call.Argument(1).String()
				prefix, local, errObj := b.validateAndExtract(ns, qname, nameContextAttribute)
				if errObj != nil {
					panic(errObj)
				}
				// An existing attribute with this namespace and
				// local name keeps its position and prefix; only
				// the value changes.
				if k, ok := findAttrByNS(ns, local); ok {
					b.setAttrMutating(n, k, call.Argument(2).String())
					return jswani.Undefined()
				}
				key := dom.AttrKeyFor(ns, prefix, local)
				if ns != "" || prefix != "" {
					n.SetAttrNS(key, ns, prefix)
				}
				b.setAttrMutating(n, key, call.Argument(2).String())
				return jswani.Undefined()
			})
			o.Set("removeAttributeNS", func(call jswani.FunctionCall) jswani.Value {
				if k, ok := findAttrByNS(nsArg(call.Argument(0)), call.Argument(1).String()); ok {
					b.deleteAttrMutating(n, k)
				}
				return jswani.Undefined()
			})
			o.Set("getAttributeNode", func(name string) jswani.Value {
				if e, ok := attrByQName(n, attrNameFor(name)); ok {
					return b.makeAttr(n, e.Key).Val()
				}
				return jswani.Null()
			})
			o.Set("getAttributeNodeNS", func(call jswani.FunctionCall) jswani.Value {
				if k, ok := findAttrByNS(nsArg(call.Argument(0)), call.Argument(1).String()); ok {
					return b.makeAttr(n, k).Val()
				}
				return jswani.Null()
			})
			o.Set("setAttributeNode", func(call jswani.FunctionCall) jswani.Value {
				return setAttrNode(call.Argument(0), false)
			})
			o.Set("setAttributeNodeNS", func(call jswani.FunctionCall) jswani.Value {
				return setAttrNode(call.Argument(0), true)
			})
			o.Set("removeAttributeNode", func(call jswani.FunctionCall) jswani.Value {
				var st *attrState
				if ao, ok := call.Argument(0).AsObject(); ok {
					st = b.attrStates[ao]
				}
				if st == nil {
					panic(vm.NewTypeError("Failed to execute 'removeAttributeNode' on 'Element': parameter 1 is not of type 'Attr'."))
				}
				if st.el != n {
					panic(b.domExc("NotFoundError", "Failed to execute 'removeAttributeNode' on 'Element': The node provided is not an attribute of this element."))
				}
				b.deleteAttrMutating(n, st.key)
				return call.Argument(0)
			})
			o.Set("getElementsByTagNameNS", func(call jswani.FunctionCall) jswani.Value {
				m := byTagNS(nsArg(call.Argument(0)), call.Argument(1).String())
				return wrapLiveColl(func() []*dom.Node { return all(n, m) })
			})
		}
		o.Set("setAttribute", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 2 {
				panic(vm.NewTypeError("Failed to execute 'setAttribute': 2 arguments required, but only %d present.", len(call.Arguments)))
			}
			name := call.Argument(0).String()
			if !validAttrName(name) {
				panic(invalidName(name))
			}
			// setAttribute sets the value of the first attribute
			// with the qualified name, or appends a new
			// null-namespace attribute.
			q := attrNameFor(name)
			if e, ok := attrByQName(n, q); ok {
				b.setAttrMutating(n, e.Key, call.Argument(1).String())
			} else {
				b.setAttrMutating(n, q, call.Argument(1).String())
			}
			return jswani.Undefined()
		})
		o.Set("removeAttribute", func(name string) {
			// removeAttribute does not validate (the spec only
			// lowercases and removes), so an odd name simply misses.
			if e, ok := attrByQName(n, attrNameFor(name)); ok {
				b.deleteAttrMutating(n, e.Key)
			}
		})
		o.Set("toggleAttribute", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) == 0 {
				panic(vm.NewTypeError("Failed to execute 'toggleAttribute': 1 argument required, but only 0 present."))
			}
			rawName := call.Argument(0).String()
			if !validAttrName(rawName) {
				panic(invalidName(rawName))
			}
			name := attrNameFor(rawName)
			e, has := attrByQName(n, name)
			want := !has
			if f := call.Argument(1); !jswani.IsUndefined(f) {
				want = f.ToBoolean()
			}
			switch {
			case want && !has:
				b.setAttrMutating(n, name, "")
			case !want && has:
				b.deleteAttrMutating(n, e.Key)
			}
			return vm.ToValue(want)
		})
		if n.Tag != "" {
			// attributes is the element's one persistent
			// NamedNodeMap (Issue #866): its indexed and named
			// properties follow the attribute list, and its
			// methods live on NamedNodeMap.prototype.
			o.DefineAccessorProperty("attributes", vm.ToValue(func() jswani.Value {
				return b.namedMapFor(n).Val()
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			// getAttributeNames returns a snapshot of the
			// qualified names in attribute list order. Unlike
			// attributes it is an Element-only API in the spec, so
			// the sentinel-tagged wrappers (comment, document
			// fragment, doctype — the doctype even keeps publicId
			// / systemId in its attribute map) must not expose it.
			if n.Tag != commentTag && n.Tag != fragmentTag && n.Tag != doctypeTag && n.Tag != piTag {
				o.Set("getAttributeNames", func() jswani.Value {
					entries := n.AttrEntries()
					values := make([]interface{}, len(entries))
					for i, e := range entries {
						values[i] = e.Name
					}
					return vm.NewArray(values...).Val()
				})
			}
			// Elements get style and classList (Issue #66), both
			// backed by the style / class attributes. style is
			// [PutForwards=cssText]: assigning to it sets the
			// declaration's cssText (and so the style attribute)
			// instead of replacing the object.
			styleObj := newStyleObject(vm, b, n)
			o.DefineAccessorProperty("style", vm.ToValue(func() jswani.Value { return styleObj }),
				vm.ToValue(func(v jswani.Value) {
					if ov, ok := v.AsObject(); ok {
						if so, sok := styleObj.AsObject(); sok && ov == so {
							return
						}
					}
					if s := v.String(); strings.TrimSpace(s) == "" {
						b.deleteAttrMutating(n, "style")
					} else {
						b.setAttrMutating(n, "style", s)
					}
				}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			if isElementNode(n) {
				// Element.localName: the tag without any prefix.
				o.DefineAccessorProperty("localName", vm.ToValue(func() string {
					if n.Prefix != "" {
						return n.Tag[len(n.Prefix)+1:]
					}
					return n.Tag
				}),
					jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
			// classList is [PutForwards=value]: the getter always
			// returns the same list, and assigning to it sets the
			// class attribute verbatim (like the value setter)
			// instead of replacing the list object.
			tokenErr := func(name, msg string) *jswani.Object {
				v, _ := mkAttrErr(jswani.Undefined(), vm.ToValue(name), vm.ToValue(msg))
				return mustObject(v)
			}
			classList, syncClassList := newTokenListObject(vm, b, n, "class", tokenErr)
			o.DefineAccessorProperty("classList", vm.ToValue(func() jswani.Value {
				syncClassList()
				return classList
			}),
				vm.ToValue(func(v jswani.Value) {
					b.setAttrMutating(n, "class", v.String())
					syncClassList()
				}),
				jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			// The other DOMTokenList reflecting attributes (Issue
			// #905), installed only on the elements that have them;
			// all are [PutForwards=value] like classList.
			installTokenList := func(prop, attr string) {
				list, syncList := newTokenListObject(vm, b, n, attr, tokenErr)
				o.DefineAccessorProperty(prop, vm.ToValue(func() jswani.Value {
					syncList()
					return list
				}),
					vm.ToValue(func(v jswani.Value) {
						b.setAttrMutating(n, attr, v.String())
						syncList()
					}),
					jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
			local := n.Tag
			if n.Prefix != "" {
				local = n.Tag[len(n.Prefix)+1:]
			}
			if (n.NS == nsXHTML && (local == "a" || local == "area" || local == "link")) ||
				((n.NS == nsSVG || n.NS == nsMathML) && local == "a") {
				installTokenList("relList", "rel")
			}
			if n.NS == nsXHTML && local == "output" {
				installTokenList("htmlFor", "for")
			}
			if n.NS == nsXHTML && local == "iframe" {
				installTokenList("sandbox", "sandbox")
			}
			if n.NS == nsXHTML && local == "link" {
				installTokenList("sizes", "sizes")
			}
			if n.Tag == "style" || n.Tag == "link" {
				// The element's own sheet (Issue #490): CSS-in-JS
				// libraries look here before scanning
				// document.styleSheets.
				o.DefineAccessorProperty("sheet", vm.ToValue(func() jswani.Value {
					return b.sheetForNode(vm, doc, n)
				}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
			o.Set("dataset", newDatasetObject(vm, b, n))
			o.DefineAccessorProperty("hidden", vm.ToValue(func() bool {
				_, hidden := n.Attr["hidden"]
				return hidden
			}), vm.ToValue(func(v bool) {
				if v {
					b.setAttrMutating(n, "hidden", "")
				} else {
					b.deleteAttrMutating(n, "hidden")
				}
			}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			insert := func(args []jswani.Value, replace, prepend bool) {
				children := make([]*dom.Node, 0, len(args))
				nonIns := false
				for _, arg := range args {
					var child *dom.Node
					if obj, ok := arg.AsObject(); ok {
						child = nodes[obj]
						if child == nil {
							if _, isDoc := b.docRoots[obj]; isDoc {
								nonIns = true
							}
							if b.attrStates[obj] != nil {
								nonIns = true
							}
						}
					}
					if child == nil {
						child = &dom.Node{Text: arg.String()}
					}
					children = append(children, child)
				}
				// Pre-insertion validity (Issue #866): the parent
				// type first, then each converted node's ancestry
				// and kind (a Document/Attr argument, or a doctype
				// going into a non-document, is a
				// HierarchyRequestError).
				checkInsertSteps12(n, nil)
				if nonIns {
					panic(hierarchyErr("the node is not of a type that can be inserted"))
				}
				for _, child := range children {
					if hostIncludingInclusiveAncestor(child, n) {
						panic(hierarchyErr("the node is an inclusive ancestor of the parent"))
					}
					if child.Tag == doctypeTag {
						panic(hierarchyErr("a doctype can only be inserted into a document"))
					}
				}
				if replace {
					// ParentNode.replaceChildren is the spec's
					// "replace all" (Issue #866): the existing
					// children are removed silently, the converted
					// node is inserted silently, and a single
					// combined record reports both sides. The
					// conversion follows "convert nodes into a
					// node": a single node is used as-is (so an
					// argument that is already a child folds into
					// the combined record, whatwg/dom#814), while
					// several nodes are wrapped in a fragment —
					// appending them there detaches them from
					// their old parents with normal records, which
					// is where a moved node's old parent gets its
					// removal records.
					var conv *dom.Node
					switch {
					case len(children) == 1:
						conv = children[0]
					case len(children) > 1:
						// The fragment belongs to n's document, so
						// the moves through it adopt only once
						// (Issue #980).
						frag := &dom.Node{Tag: fragmentTag}
						b.createdDoc[frag] = b.ownerDocOf(n)
						for _, child := range children {
							insertChild(frag, child, nil)
						}
						conv = frag
					}
					removed := slices.Clone(n.Children)
					var added []*dom.Node
					if conv != nil {
						if conv.Tag == fragmentTag {
							var gather func(f *dom.Node)
							gather = func(f *dom.Node) {
								for _, ch := range slices.Clone(f.Children) {
									if ch.Tag == fragmentTag {
										gather(ch)
									} else {
										added = append(added, ch)
									}
								}
							}
							gather(conv)
						} else {
							added = []*dom.Node{conv}
						}
					}
					for len(n.Children) > 0 {
						detachMode(b, n.Children[0], false)
					}
					if conv != nil {
						insertChildMode(n, conv, nil, false)
					}
					b.childListMutating(n, added, removed, nil, nil)
					return
				}
				var before *dom.Node
				if prepend {
					for _, existing := range n.Children {
						if !slices.Contains(children, existing) {
							before = existing
							break
						}
					}
				}
				for _, child := range children {
					insertChild(n, child, before)
				}
			}
			o.Set("append", func(args ...jswani.Value) { insert(args, false, false) })
			o.Set("replaceChildren", func(args ...jswani.Value) { insert(args, true, false) })
			o.Set("prepend", func(args ...jswani.Value) { insert(args, false, true) })
			o.DefineAccessorProperty("className", vm.ToValue(func() string { return n.Attr["class"] }),
				vm.ToValue(func(v string) { setClassTokens(b, n, classTokensOf(v)) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			o.Set("getElementsByTagName", func(tag string) jswani.Value {
				m := byTag(tag, !b.inXMLDoc(n))
				return wrapLiveColl(func() []*dom.Node { return all(n, m) })
			})
			o.Set("getElementsByClassName", func(names string) jswani.Value {
				m := byClass(names)
				return wrapLiveColl(func() []*dom.Node { return all(n, m) })
			})
			if n.Tag == fragmentTag {
				// DocumentFragment.getElementById (Issue #866):
				// the first descendant element with a matching
				// id, in tree order. The argument converts like
				// a WebIDL DOMString (null -> "null").
				o.Set("getElementById", func(call jswani.FunctionCall) jswani.Value {
					id := call.Argument(0).String()
					if id == "" {
						return jswani.Null()
					}
					found := all(n, func(x *dom.Node) bool { return x.Attr["id"] == id })
					if len(found) == 0 {
						return jswani.Null()
					}
					return wrap(found[0])
				})
			}
			// querySelector / querySelectorAll / closest / matches live
			// on the prototypes (see the query methods near installShadow).
		}
		if n.Tag == "script" {
			// The classic loader pattern sets script.src / .type as
			// properties; back them by the attributes, and .text by
			// the element's text.
			o.DefineAccessorProperty("src", vm.ToValue(func() string { return n.Attr["src"] }),
				vm.ToValue(func(v string) { b.setAttrMutating(n, "src", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			o.DefineAccessorProperty("type", vm.ToValue(func() string { return n.Attr["type"] }),
				vm.ToValue(func(v string) { b.setAttrMutating(n, "type", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			o.DefineAccessorProperty("text", vm.ToValue(func() string { return textContent(n) }),
				vm.ToValue(func(v string) { b.setTextContentMutating(n, v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			if n.NS == nsXHTML {
				// async is true while the force async flag is set, and
				// otherwise reflects the attribute. Setting it clears
				// the flag (Issue #907).
				o.DefineAccessorProperty("async", vm.ToValue(func() bool {
					_, has := n.Attr["async"]
					return has || !n.ScriptNotForceAsync
				}), vm.ToValue(func(v jswani.Value) {
					n.ScriptNotForceAsync = true
					if v.ToBoolean() {
						b.setAttrMutating(n, "async", "")
					} else {
						b.deleteAttrMutating(n, "async")
					}
				}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
		}
		if n.Tag == "a" || n.Tag == "area" || n.Tag == "link" || n.Tag == "base" {
			// The href property reflects the attribute, resolved to an
			// absolute URL ("" when the attribute is absent).
			o.DefineAccessorProperty("href", vm.ToValue(func() string {
				raw, ok := n.Attr["href"]
				if !ok {
					return ""
				}
				if b.resolveHref == nil {
					return raw
				}
				return b.resolveHref(raw)
			}), vm.ToValue(func(v string) { b.setAttrMutating(n, "href", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		if n.Tag == "a" || n.Tag == "area" {
			// URL decomposition (HTMLHyperlinkElementUtils, Issue #743).
			// Bundled axios does document.createElement("a").pathname
			// .charAt(0) at load time (Rakuten's webcx script), so
			// protocol / host / pathname and friends must exist. Only a
			// and area carry them; link and base have just href. Every
			// access re-reads the href attribute, resolved like the href
			// getter, so the parts stay live. An absent or unparseable
			// href yields "" for every part.
			parse := func() (*url.URL, bool) {
				raw, ok := n.Attr["href"]
				if !ok {
					return nil, false
				}
				if b.resolveHref != nil {
					raw = b.resolveHref(raw)
				}
				if raw == "" {
					return nil, false
				}
				u, err := url.Parse(raw)
				if err != nil {
					return nil, false
				}
				return u, true
			}
			getPart := func(pick func(p locationParts, u *url.URL) string) func() string {
				return func() string {
					u, ok := parse()
					if !ok {
						return ""
					}
					return pick(newLocationParts(u), u)
				}
			}
			// setPart rewrites the href attribute from the mutated
			// absolute URL. With no usable href it does nothing, so a
			// setter never creates an href from nothing.
			setPart := func(mutate func(u *url.URL, v string)) func(string) {
				return func(v string) {
					u, ok := parse()
					if !ok {
						return
					}
					mutate(u, v)
					b.setAttrMutating(n, "href", u.String())
				}
			}
			bracket := func(h string) string {
				if strings.Contains(h, ":") && !strings.HasPrefix(h, "[") {
					return "[" + h + "]"
				}
				return h
			}
			def := func(name string, get func() string, set func(string)) {
				o.DefineAccessorProperty(name, vm.ToValue(get), vm.ToValue(set), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
			def("protocol", getPart(func(p locationParts, _ *url.URL) string { return p.Protocol }),
				setPart(func(u *url.URL, v string) {
					v = strings.ToLower(strings.TrimSuffix(v, ":"))
					if v != "" {
						u.Scheme = v
					}
				}))
			def("host", getPart(func(p locationParts, _ *url.URL) string { return p.Host }),
				setPart(func(u *url.URL, v string) {
					if v != "" {
						u.Host = v
					}
				}))
			def("hostname", getPart(func(p locationParts, _ *url.URL) string { return p.Hostname }),
				setPart(func(u *url.URL, v string) {
					if v == "" {
						return
					}
					host := bracket(v)
					if port := u.Port(); port != "" {
						host += ":" + port
					}
					u.Host = host
				}))
			def("port", getPart(func(p locationParts, _ *url.URL) string { return p.Port }),
				func(v string) {
					// Invalid ports are ignored without touching href.
					if v != "" {
						for _, r := range v {
							if r < '0' || r > '9' {
								return
							}
						}
						num, err := strconv.Atoi(v)
						if err != nil || num > 65535 {
							return
						}
						v = strconv.Itoa(num)
					}
					u, ok := parse()
					if !ok {
						return
					}
					host := bracket(u.Hostname())
					if v != "" && v != defaultPorts[strings.ToLower(u.Scheme)] {
						host += ":" + v
					}
					u.Host = host
					b.setAttrMutating(n, "href", u.String())
				})
			def("pathname", getPart(func(p locationParts, _ *url.URL) string { return p.Pathname }),
				setPart(func(u *url.URL, v string) {
					if v != "" && !strings.HasPrefix(v, "/") && u.Opaque == "" {
						v = "/" + v
					}
					if dec, err := url.PathUnescape(v); err == nil {
						u.Path = dec
						u.RawPath = ""
						if (&url.URL{Path: dec}).EscapedPath() != v {
							u.RawPath = v
						}
					} else {
						u.Path = v
						u.RawPath = ""
					}
				}))
			def("search", getPart(func(p locationParts, _ *url.URL) string { return p.Search }),
				setPart(func(u *url.URL, v string) {
					u.RawQuery = strings.TrimPrefix(v, "?")
					u.ForceQuery = false
				}))
			def("hash", getPart(func(p locationParts, _ *url.URL) string { return p.Hash }),
				setPart(func(u *url.URL, v string) {
					v = strings.TrimPrefix(v, "#")
					if dec, err := url.PathUnescape(v); err == nil {
						u.Fragment = dec
						u.RawFragment = ""
						if (&url.URL{Fragment: dec}).EscapedFragment() != v {
							u.RawFragment = v
						}
					} else {
						u.Fragment = v
						u.RawFragment = ""
					}
				}))
			def("username", getPart(func(_ locationParts, u *url.URL) string {
				if u.User == nil {
					return ""
				}
				return u.User.Username()
			}), setPart(func(u *url.URL, v string) {
				pw := ""
				if u.User != nil {
					pw, _ = u.User.Password()
				}
				if pw == "" {
					u.User = url.User(v)
				} else {
					u.User = url.UserPassword(v, pw)
				}
			}))
			def("password", getPart(func(_ locationParts, u *url.URL) string {
				if u.User == nil {
					return ""
				}
				pw, _ := u.User.Password()
				return pw
			}), setPart(func(u *url.URL, v string) {
				un := ""
				if u.User != nil {
					un = u.User.Username()
				}
				u.User = url.UserPassword(un, v)
			}))
			// origin is read-only.
			o.DefineAccessorProperty("origin", vm.ToValue(getPart(func(p locationParts, _ *url.URL) string { return p.Origin })),
				jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		if n.Tag == "link" {
			// The IDL attributes a page sets before inserting the
			// element (the React preinit pattern assigns rel / as
			// as properties); back them by the attributes so the
			// insertion hooks and the CSSOM see them.
			for _, prop := range []string{"rel", "as", "media", "type"} {
				prop := prop
				o.DefineAccessorProperty(prop, vm.ToValue(func() string { return n.Attr[prop] }),
					vm.ToValue(func(v string) { b.setAttrMutating(n, prop, v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
		}
		if n.Tag == "img" {
			// img.src is backed by the attribute, so a script can
			// point an image at a data: URI and draw it on a canvas
			// (drawImage reads the attribute). Nothing is loaded.
			o.DefineAccessorProperty("src", vm.ToValue(func() string { return n.Attr["src"] }),
				vm.ToValue(func(v string) { b.setAttrMutating(n, "src", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		if n.Tag == "iframe" || n.Tag == "frame" {
			// HTMLIFrameElement.name reflects the name attribute.
			// Tag managers (Issue #806) name a hidden iframe through
			// the property and then aim a form at it (form.target =
			// iframe.name); form targeting and the in-page frame
			// lookup both read the attribute.
			o.DefineAccessorProperty("name", vm.ToValue(func() string { return n.Attr["name"] }),
				vm.ToValue(func(v string) { b.setAttrMutating(n, "name", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			// HTMLIFrameElement.src is a plain reflection of the
			// content attribute ("" when absent); actually
			// navigating the frame is the loader's business, not
			// the IDL getter's (Issue #866).
			o.DefineAccessorProperty("src", vm.ToValue(func() string { return n.Attr["src"] }),
				vm.ToValue(func(v string) { b.setAttrMutating(n, "src", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			// HTMLIFrameElement.srcdoc is likewise a plain reflection
			// of the content attribute ("" when absent); actually
			// navigating the frame is left to the mutation side
			// (noteFrameNav), not the IDL accessor (Issue #881).
			o.DefineAccessorProperty("srcdoc", vm.ToValue(func() string { return n.Attr["srcdoc"] }),
				vm.ToValue(func(v string) { b.setAttrMutating(n, "srcdoc", v) }), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		// HTMLSlotElement's name, assignedNodes, assignedElements and
		// assign live on its prototype (installShadow, Issue #956).
		if (n.Tag == "body" || n.Tag == "frameset") && b.noBrowse[b.ownerDocOf(n)] {
			// The WindowEventHandlers properties of a body in a
			// document without a browsing context read null
			// (there is no window to forward them to) and ignore
			// assignments (Issue #866). With a window, the
			// forwarding itself is the events-side work noted
			// in interfaces_jswani.go and stays untouched here.
			for _, prop := range []string{
				"onafterprint", "onbeforeprint", "onbeforeunload", "onblur", "onerror",
				"onfocus", "onhashchange", "onload", "onmessage", "onoffline", "ononline",
				"onpagehide", "onpageshow", "onpopstate", "onresize", "onscroll",
				"onstorage", "onunload",
			} {
				o.DefineAccessorProperty(prop,
					vm.ToValue(func() jswani.Value { return jswani.Null() }),
					vm.ToValue(func(jswani.Value) {}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
		}
		defineFormControlMembers(vm, o, doc, n, b)
		// The namespace lookups are Node methods: every node kind
		// answers them, resolving through its element ancestors
		// (Issue #866).
		o.Set("lookupNamespaceURI", func(call jswani.FunctionCall) jswani.Value {
			if ns, ok := b.lookupNSURI(n, nsArg(call.Argument(0))); ok {
				return vm.ToValue(ns)
			}
			return jswani.Null()
		})
		o.Set("lookupPrefix", func(call jswani.FunctionCall) jswani.Value {
			if p, ok := b.lookupNSPrefix(n, nsArg(call.Argument(0))); ok {
				return vm.ToValue(p)
			}
			return jswani.Null()
		})
		o.Set("isDefaultNamespace", func(call jswani.FunctionCall) jswani.Value {
			return vm.ToValue(b.isDefaultNS(n, nsArg(call.Argument(0))))
		})
		o.Set("appendChild", func(child jswani.Value) jswani.Value {
			return nodeAppendChild(n, child)
		})
		o.Set("hasChildNodes", func() bool { return len(n.Children) > 0 })
		o.Set("insertBefore", func(child, ref jswani.Value) jswani.Value {
			return nodeInsertBefore(n, child, ref)
		})
		o.DefineAccessorProperty("childNodes", vm.ToValue(func() jswani.Value { return b.childListFor(n) }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// ParentNode.children / childElementCount / firstElementChild /
		// lastElementChild (Issue #587): element children only.
		elementChildren := func() []*dom.Node {
			var els []*dom.Node
			for _, c := range n.Children {
				if isElementNode(c) {
					els = append(els, c)
				}
			}
			return els
		}
		o.DefineAccessorProperty("children", vm.ToValue(func() jswani.Value { return wrapLiveColl(elementChildren) }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("childElementCount", vm.ToValue(func() int { return len(elementChildren()) }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("firstElementChild", vm.ToValue(func() jswani.Value {
			if els := elementChildren(); len(els) > 0 {
				return wrap(els[0])
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("lastElementChild", vm.ToValue(func() jswani.Value {
			if els := elementChildren(); len(els) > 0 {
				return wrap(els[len(els)-1])
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// parentNode: a document-level child (a document's root
		// element, or a node appended to the document itself) has
		// the document object as its parent, not a tree node
		// (Issue #862).
		o.DefineAccessorProperty("parentNode", vm.ToValue(func() jswani.Value {
			if n.Parent == nil || n.Parent.Tag == "#document" {
				if dobj, ok := b.docOwner[n]; ok {
					return dobj.Val()
				}
			}
			return wrap(n.Parent)
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("parentElement", vm.ToValue(func() jswani.Value {
			if n.Parent == nil || n.Parent.Tag == fragmentTag || n.Parent.Tag == "#document" {
				return jswani.Null()
			}
			return wrap(n.Parent)
		}),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("firstChild", vm.ToValue(func() jswani.Value {
			if len(n.Children) == 0 {
				return jswani.Null()
			}
			return wrap(n.Children[0])
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("lastChild", vm.ToValue(func() jswani.Value {
			if len(n.Children) == 0 {
				return jswani.Null()
			}
			return wrap(n.Children[len(n.Children)-1])
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("nextSibling", vm.ToValue(func() jswani.Value {
			// Document-level children sibling through their
			// document's child list (Issue #862).
			if h, ok := b.docKids[n]; ok && (n.Parent == nil || n.Parent.Tag == "#document") {
				if i := h.index(n); i >= 0 && i+1 < len(h.list) {
					return wrap(h.list[i+1])
				}
				return jswani.Null()
			}
			if n.Parent == nil {
				return jswani.Null()
			}
			sibs := n.Parent.Children
			for i, c := range sibs {
				if c == n {
					if i+1 < len(sibs) {
						return wrap(sibs[i+1])
					}
					break
				}
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		o.DefineAccessorProperty("previousSibling", vm.ToValue(func() jswani.Value {
			if h, ok := b.docKids[n]; ok && (n.Parent == nil || n.Parent.Tag == "#document") {
				if i := h.index(n); i > 0 {
					return wrap(h.list[i-1])
				}
				return jswani.Null()
			}
			if n.Parent == nil {
				return jswani.Null()
			}
			sibs := n.Parent.Children
			for i, c := range sibs {
				if c == n {
					if i > 0 {
						return wrap(sibs[i-1])
					}
					break
				}
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// NonDocumentTypeChildNode.nextElementSibling / previousElementSibling
		// (Issue #587): defined on elements and on CharacterData
		// (text, CDATA, comments, processing instructions) —
		// every node kind except DocumentType (Issue #866).
		if isElementNode(n) || n.IsText() || n.Tag == commentTag || n.Tag == piTag {
			elementSibling := func(step int) jswani.Value {
				if n.Parent == nil {
					return jswani.Null()
				}
				sibs := n.Parent.Children
				for i, c := range sibs {
					if c != n {
						continue
					}
					for j := i + step; j >= 0 && j < len(sibs); j += step {
						if isElementNode(sibs[j]) {
							return wrap(sibs[j])
						}
					}
					break
				}
				return jswani.Null()
			}
			o.DefineAccessorProperty("nextElementSibling", vm.ToValue(func() jswani.Value { return elementSibling(1) }),
				jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			o.DefineAccessorProperty("previousElementSibling", vm.ToValue(func() jswani.Value { return elementSibling(-1) }),
				jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		o.Set("cloneNode", func(deep jswani.Value) jswani.Value {
			c := b.cloneWithContent(n, !deep.IsZero() && !jswani.IsUndefined(deep) && deep.ToBoolean())
			v := wrap(c)
			if b.onCreate != nil {
				b.onCreate(c)
			}
			return v
		})
		o.Set("removeChild", func(child jswani.Value) jswani.Value {
			return nodeRemoveChild(n, child)
		})
		// Node.replaceChild: see nodeReplaceChild above.
		o.Set("replaceChild", func(newChild, oldChild jswani.Value) jswani.Value {
			return nodeReplaceChild(n, newChild, oldChild)
		})
		o.Set("remove", func() { detach(b, n) })
		// ChildNode.before / after / replaceWith (Issue #397): arguments
		// are nodes or strings (turned into text nodes). The node
		// itself is skipped if passed.
		childNodeArgs := func(args []jswani.Value, includeSelf bool) []*dom.Node {
			out := make([]*dom.Node, 0, len(args))
			for _, arg := range args {
				var child *dom.Node
				if obj, ok := arg.AsObject(); ok {
					child = nodes[obj]
				}
				if child == nil {
					child = &dom.Node{Text: arg.String()}
				}
				if includeSelf || child != n {
					out = append(out, child)
				}
			}
			return out
		}
		// validateChildNodeArgs runs the pre-insertion validity
		// checks for a ChildNode mixin call against the node's
		// parent (Issue #866): a Document/Attr argument, an
		// inclusive ancestor, or a doctype going into a
		// non-document is a HierarchyRequestError. A document-level
		// parent is skipped (its children are managed by the
		// document object, not the tree).
		validateChildNodeArgs := func(parent *dom.Node, args []jswani.Value, list []*dom.Node) {
			if parent == nil || parent.Tag == "#document" {
				return
			}
			if !isElementNode(parent) && parent.Tag != fragmentTag {
				panic(hierarchyErr("the parent is not a node that can have children"))
			}
			for _, arg := range args {
				if obj, ok := arg.AsObject(); ok && nodes[obj] == nil {
					if _, isDoc := b.docRoots[obj]; isDoc {
						panic(hierarchyErr("the node is not of a type that can be inserted"))
					}
					if b.attrStates[obj] != nil {
						panic(hierarchyErr("the node is not of a type that can be inserted"))
					}
				}
			}
			for _, child := range list {
				if hostIncludingInclusiveAncestor(child, parent) {
					panic(hierarchyErr("the node is an inclusive ancestor of the parent"))
				}
				if child.Tag == doctypeTag {
					panic(hierarchyErr("a doctype can only be inserted into a document"))
				}
			}
		}
		o.Set("before", func(args ...jswani.Value) {
			parent := n.Parent
			if parent == nil {
				return
			}
			// The context object itself may appear among the
			// arguments (Issue #866): arguments listed before it
			// are inserted before it, arguments listed after it
			// go after it (before its viable next sibling), and
			// the node itself does not move — the same shape
			// replaceWith uses below.
			list := childNodeArgs(args, true)
			validateChildNodeArgs(parent, args, list)
			var ref *dom.Node
			seen := false
			for _, c := range parent.Children {
				if c == n {
					seen = true
					continue
				}
				if seen && !slices.Contains(list, c) {
					ref = c
					break
				}
			}
			afterSelf := false
			for _, child := range list {
				if child == n {
					afterSelf = true
					continue
				}
				if afterSelf {
					insertChild(parent, child, ref)
				} else {
					insertChild(parent, child, n)
				}
			}
		})
		o.Set("after", func(args ...jswani.Value) {
			parent := n.Parent
			if parent == nil {
				return
			}
			// The context object itself may appear among the
			// arguments (Issue #866): inserting the arguments in
			// order before the viable next sibling moves it along
			// with them, as the spec's fragment insertion does.
			list := childNodeArgs(args, true)
			validateChildNodeArgs(parent, args, list)
			// The reference is the first following sibling that is not
			// itself being moved, so the inserted nodes keep their order.
			var ref *dom.Node
			seen := false
			for _, c := range parent.Children {
				if c == n {
					seen = true
					continue
				}
				if seen && !slices.Contains(list, c) {
					ref = c
					break
				}
			}
			for _, child := range list {
				insertChild(parent, child, ref)
			}
		})
		o.Set("replaceWith", func(args ...jswani.Value) {
			parent := n.Parent
			if parent == nil {
				return
			}
			// Unlike before/after, replaceWith keeps the node itself
			// when it appears among the arguments: nodes listed before
			// it go before it, nodes listed after it go after it, and
			// the node is only detached when it is not listed at all
			// (Sol review, Issue #397).
			list := childNodeArgs(args, true)
			validateChildNodeArgs(parent, args, list)
			containsSelf := slices.Contains(list, n)
			var ref *dom.Node
			seen := false
			for _, c := range parent.Children {
				if c == n {
					seen = true
					continue
				}
				if seen && !slices.Contains(list, c) {
					ref = c
					break
				}
			}
			afterSelf := false
			for _, child := range list {
				if child == n {
					afterSelf = true
					continue
				}
				if afterSelf {
					insertChild(parent, child, ref)
				} else {
					insertChild(parent, child, n)
				}
			}
			if !containsSelf {
				detach(b, n)
			}
		})
		o.Set("contains", func(value jswani.Value) bool {
			obj, _ := value.AsObject()
			if _, isDoc := b.docRoots[obj]; isDoc {
				return false
			}
			return connectedTo(nodes[obj], n)
		})
		// Node.compareDocumentPosition (Issue #490): React DOM
		// calls it while reconciling; the bitmask follows the
		// spec (DISCONNECTED 1, PRECEDING 2, FOLLOWING 4,
		// CONTAINS 8, CONTAINED_BY 16, IMPLEMENTATION_SPECIFIC 32).
		o.Set("compareDocumentPosition", func(value jswani.Value) int {
			obj, _ := value.AsObject()
			if dr, isDoc := b.docRoots[obj]; isDoc {
				if b.docOwns(obj, n) {
					return docPosContains | docPosPreceding
				}
				return disconnectedPosition(n, dr)
			}
			other := nodes[obj]
			if other == nil {
				panic(vm.NewTypeError("compareDocumentPosition: argument is not a Node"))
			}
			if r, ok := b.compareDocLevel(n, other); ok {
				return r
			}
			return compareDocumentPosition(n, other)
		})
		// Node.getRootNode: the owning document for a node in a
		// document's tree (or a document-level child), otherwise the
		// topmost ancestor (a detached tree's root or a fragment).
		// With {composed: true} the walk crosses shadow roots to
		// their hosts, so a node in an attached shadow tree roots
		// at the document (Issue #866).
		o.Set("getRootNode", func(call jswani.FunctionCall) jswani.Value {
			composed := false
			if len(call.Arguments) > 0 {
				if oo, ok := call.Argument(0).AsObject(); ok {
					composed = oo.Get("composed").ToBoolean()
				}
			}
			top := n
			for a := n; a != nil; {
				if d, ok := b.docOwner[a]; ok {
					return d.Val()
				}
				top = a
				if a.Parent != nil {
					a = a.Parent
				} else if composed && a.ShadowHost != nil {
					a = a.ShadowHost
				} else {
					break
				}
			}
			return wrap(top)
		})
		// Node.normalize: drop empty text nodes and merge runs of
		// adjacent plain text nodes into the first (CDATA sections and
		// comments are left alone).
		o.Set("normalize", func() { b.normalizeTree(n) })
		// Node.isConnected: true when the node's shadow-including
		// root is a document (see nodeConnected).
		o.DefineAccessorProperty("isConnected", vm.ToValue(func() bool {
			return b.nodeConnected(n)
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Node.isSameNode: identity, the legacy alias of ===.
		o.Set("isSameNode", func(value jswani.Value) bool {
			obj, ok := value.AsObject()
			if !ok {
				return false
			}
			if _, isDoc := b.docRoots[obj]; isDoc {
				return false
			}
			return nodes[obj] == n
		})
		o.Set("isEqualNode", func(value jswani.Value) bool {
			obj, _ := value.AsObject()
			other := nodes[obj]
			return other != nil && isEqualNode(n, other)
		})
		// Scripts such as UAL reach window through node.ownerDocument.defaultView.
		o.DefineAccessorProperty("ownerDocument", vm.ToValue(func() jswani.Value { return b.ownerDocOf(n).Val() }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Node.baseURI: the base URL of the node's document (the
		// document's own baseURI when it has one, else its URL,
		// else about:blank for a document with neither).
		o.DefineAccessorProperty("baseURI", vm.ToValue(func() jswani.Value {
			d := b.ownerDocOf(n)
			if v := d.Get("baseURI"); !v.IsZero() && !jswani.IsUndefined(v) && v.String() != "" {
				return v
			}
			if v := d.Get("URL"); !v.IsZero() && !jswani.IsUndefined(v) && v.String() != "" {
				return v
			}
			return vm.ToValue("about:blank")
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Text.wholeText: the data of the contiguous text nodes
		// (this node and the text-node siblings directly adjacent
		// to it, CDATA sections included) in tree order.
		if n.IsText() {
			o.DefineAccessorProperty("wholeText", vm.ToValue(func() string {
				if n.Parent == nil {
					return n.Text
				}
				sibs := n.Parent.Children
				i := childIndex(n.Parent, n)
				lo, hi := i, i
				for lo > 0 && sibs[lo-1].IsText() {
					lo--
				}
				for hi+1 < len(sibs) && sibs[hi+1].IsText() {
					hi++
				}
				var sb strings.Builder
				for ; lo <= hi; lo++ {
					sb.WriteString(sibs[lo].Text)
				}
				return sb.String()
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		if n.Tag != "" {
			measure := func() Geometry {
				if b.geometry == nil || !connectedTo(n, b.root) {
					return Geometry{}
				}
				resyncDocument(b.document, b.root)
				return b.geometry(n)
			}
			newRect := func(g Geometry) *jswani.Object {
				r := vm.NewObject()
				for _, f := range []struct {
					name  string
					value float64
				}{
					{"x", g.X}, {"y", g.Y}, {"top", g.Y}, {"left", g.X},
					{"right", g.X + g.Width}, {"bottom", g.Y + g.Height},
					{"width", g.Width}, {"height", g.Height},
				} {
					r.Set(f.name, f.value)
				}
				return r
			}
			o.Set("getBoundingClientRect", func() jswani.Value {
				return newRect(measure()).Val()
			})
			o.Set("getClientRects", func() jswani.Value {
				g := measure()
				var rects []interface{}
				if g.HasBox || g.Width > 0 || g.Height > 0 {
					rects = []interface{}{newRect(g)}
				}
				arr := vm.NewArray(rects...)
				arr.Set("item", func(i int) jswani.Value {
					if i < 0 || i >= len(rects) {
						return jswani.Null()
					}
					return rects[i].(*jswani.Object).Val()
				})
				return arr.Val()
			})
			for name, read := range map[string]func(Geometry) float64{
				"offsetWidth":  func(g Geometry) float64 { return g.Width },
				"offsetHeight": func(g Geometry) float64 { return g.Height },
				"clientWidth":  func(g Geometry) float64 { return g.ClientWidth },
				"clientHeight": func(g Geometry) float64 { return g.ClientHeight },
			} {
				o.DefineAccessorProperty(name, vm.ToValue(func() float64 {
					return math.Round(read(measure()))
				}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
			o.Set("offsetLeft", 0)
			o.Set("offsetTop", 0)
			o.Set("scrollTop", 0)
			o.Set("scrollLeft", 0)
			o.Set("offsetParent", jswani.Null())
		}
		if n.Tag == piTag {
			// The attribute interface of a processing
			// instruction works on its pseudo-attributes, not
			// on the node attribute map (Issue #866).
			b.installPIAttributes(vm, o, n)
		}
		// The HTML insertion methods (Issue #907): setHTML /
		// appendHTML / prependHTML on elements and shadow roots,
		// beforeHTML / afterHTML / replaceWithHTML on the ChildNode
		// kinds (elements and character data; not doctypes or
		// fragments). Installed after the other own properties so
		// none of them shadows these.
		// Their streaming forms (Issue #972) go on the same kinds.
		if (isElementNode(n) && n.Tag != "#document") || (n.Tag == fragmentTag && n.ShadowHost != nil) {
			inserter.installContainer(o, n)
			inserter.installStreamContainer(o, n)
		}
		if n.Tag != doctypeTag && n.Tag != fragmentTag && n.Tag != "#document" {
			inserter.installChildNode(o, n)
			inserter.installStreamChildNode(o, n)
		}
		if decorate != nil {
			decorate(o, n)
		}
		if n.Tag == "form" {
			// Resolve named controls against the live tree on each read.
			proxy := vm.NewProxy(o, &jswani.ProxyTrapConfig{
				Get: func(target *jswani.Object, name string, _ jswani.Value) jswani.Value {
					if value := target.Get(name); !value.IsZero() {
						return value
					}
					if name == "" {
						return jswani.Undefined()
					}
					root := n
					for root.Parent != nil {
						root = root.Parent
					}
					controls := all(root, func(c *dom.Node) bool {
						if c.Attr["name"] != name && c.Attr["id"] != name {
							return false
						}
						switch c.Tag {
						case "button", "fieldset", "input", "object", "output", "select", "textarea":
							return form.Owner(doc, c) == n
						}
						return false
					})
					if len(controls) != 0 {
						return wrap(controls[0])
					}
					return jswani.Undefined()
				},
			})
			o = mustObject(vm.ToValue(proxy))
			wrapped[n] = o
			nodes[o] = n
		}
		return o.Val()
	}

	// all returns the elements under root (excluding root) in document order.
	all = func(root *dom.Node, match func(*dom.Node) bool) []*dom.Node {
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

	// matches compiles sel; an unsupported selector throws a SyntaxError.
	matches = func(sel string, scope *dom.Node) func(*dom.Node) bool {
		env := &css.MatchEnv{Defined: func(name string) bool {
			// Read b.ceDefined at query time: installCustomElements sets
			// it after installDocument.
			return b.ceDefined != nil && b.ceDefined(name)
		}}
		if b.selState != nil {
			env.State = b.selState()
		}
		m, ok := css.CompileSelectorEnv(sel, env)
		if !ok {
			panic(b.domExc("SyntaxError", "The provided selector is invalid: "+sel))
		}
		return func(n *dom.Node) bool { return m.MatchesScoped(n, scope) }
	}
	// Unlike the element versions, the document's queries also match the
	// root element itself: document.querySelector("html") finds <html>.
	// (Used by the Document.prototype query methods below; makeDocument
	// defines its own per-document version for detached documents.)
	docAll := func(m func(*dom.Node) bool) []*dom.Node {
		found := all(root, m)
		if m(root) {
			found = append([]*dom.Node{root}, found...)
		}
		return found
	}

	// makeDocument builds a document object over root. The main document
	// and detached ones (document.implementation) share wrap, nodes and
	// insertChild, so a node made in one can be adopted by the other; the
	// queries below search only their own root. An element's
	// ownerDocument follows its tree or the factory that created it
	// (see ownerDocOf).
	newTreeWalker := installTreeWalker(vm)
	newNodeIterator := installNodeIterator(vm)
	b.preRemove = func(n *dom.Node) {
		// The dispatcher only walks live iterators' pointers over
		// the wrappers; a failure here must not break the removal.
		_, _ = newNodeIterator.preRemove(jswani.Undefined(), wrap(n))
	}
	newRange := installRanges(vm)
	// The Range dispatchers only walk live ranges' boundary points
	// over the wrappers; a failure must not break the mutation.
	b.rangeInsert = func(parent jswani.Value, index int) {
		_, _ = newRange.onInsert(jswani.Undefined(), parent, vm.ToValue(index))
	}
	b.rangeRemove = func(n *dom.Node) {
		_, _ = newRange.onRemove(jswani.Undefined(), wrap(n))
	}
	b.rangeReplaceData = func(n *dom.Node, offset, count, newLen int) {
		_, _ = newRange.onReplaceData(jswani.Undefined(), wrap(n),
			vm.ToValue(offset), vm.ToValue(count), vm.ToValue(newLen))
	}
	b.rangeSplit = func(n, tail *dom.Node, offset int) {
		_, _ = newRange.onSplit(jswani.Undefined(), wrap(n), wrap(tail), vm.ToValue(offset))
	}
	b.rangeMerge = func(survivor, removed *dom.Node) {
		_, _ = newRange.onMerge(jswani.Undefined(), wrap(survivor), wrap(removed))
	}
	// Range.prototype.createContextualFragment's parse (Issue #907):
	// arguments are the context element (or null), the markup, and the
	// range's document, which owns the returned fragment. A fourth
	// argument is the raw markup value, for Trusted Types (Issue #958).
	_, _ = newRange.setFragmentParser(jswani.Undefined(), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		var ctx *dom.Node
		if o, ok := call.Argument(0).AsObject(); ok {
			ctx = nodes[o]
		}
		markup := call.Argument(1).String()
		var parsed []*dom.Node
		ttActive := false
		if b.ttLegacy != nil && len(call.Arguments) > 3 {
			// Without a context element the range's document decides
			// whether this is an XML document. A contextual fragment's
			// scripts run by default, so the UA-built options have
			// runScripts true.
			docNode := ctx
			if docNode == nil {
				if d, ok := call.Argument(2).AsObject(); ok {
					docNode = b.docRoots[d]
				}
			}
			if m, cfg, run, active := b.ttLegacy(b, call.Argument(3), markup, docNode, "Range createContextualFragment", true); active {
				parsed, ttActive = parseContextualFragmentWith(ctx, m, cfg, !run), true
			}
		}
		if !ttActive {
			parsed = parseContextualFragment(ctx, markup)
		}
		frag := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
		if d, ok := call.Argument(2).AsObject(); ok {
			if _, isDoc := b.docRoots[d]; isDoc {
				b.createdDoc[frag] = d
			}
		}
		for _, c := range parsed {
			c.Parent = frag
			frag.Children = append(frag.Children, c)
		}
		return wrap(frag)
	}))
	b.createRangeFor = func(docObj *jswani.Object) jswani.Value {
		v, _ := newRange.create(jswani.Undefined(), docObj.Val())
		return v
	}
	metaCharsetOf := func(root *dom.Node) string {
		// The first <meta charset> in document order, as the HTML
		// prescan finds it; "" when none declares a known encoding.
		var found string
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			if found != "" || n == nil {
				return
			}
			if n.Tag == "meta" {
				if label, ok := n.Attr["charset"]; ok {
					found = encodingNameForLabel(label)
				}
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(root)
		return found
	}
	makeDocument := func(root *dom.Node, doc *dom.Document, detached bool) *jswani.Object {
		d := vm.NewObject()
		d.SetPrototype(ifaces.document)
		// document.title reads and writes the <title> element live
		// (the same accessor createHTMLDocument installs): a static
		// snapshot of doc.Title goes stale when a script replaces
		// the head, e.g. setHTML on the html element (Issue #907).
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
			b.setTextContentMutating(t, v)
		}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.Set("nodeName", "#document")
		d.Set("nodeType", 9)
		// document.contentType: HTML documents are "text/html"; the
		// XML-document makers (`new Document()`, createDocument)
		// override it after construction (Issue #862). A parsed
		// document (DOMParser) carries its type on doc.ContentType.
		d.Set("contentType", "text/html")
		if doc.ContentType != "" {
			d.Set("contentType", doc.ContentType)
		}
		// nodeValue is always null on a document; assignment is a no-op.
		d.DefineAccessorProperty("nodeValue", vm.ToValue(func() jswani.Value { return jswani.Null() }),
			vm.ToValue(func(jswani.Value) {}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// A document without a body is an XML document (createDocument /
		// `new Document()`); HTML documents always have one.
		xmlDoc := doc.Body == nil
		b.docXML[d] = xmlDoc
		if xmlDoc {
			d.SetPrototype(ifaces.xmlDocument)
		}
		// A detached document has no location and no URL of its own.
		if detached {
			d.Set("location", jswani.Null())
			d.Set("URL", "about:blank")
			d.Set("documentURI", "about:blank")
		}
		// document.defaultView: null unless the document has a
		// browsing context; installDocument replaces it with the
		// window for the session's main document (Issue #866).
		d.Set("defaultView", jswani.Null())
		d.Set("characterSet", "UTF-8")
		// document.charset is the legacy alias of characterSet.
		d.Set("charset", "UTF-8")
		d.Set("inputEncoding", "UTF-8")
		if !detached {
			// A document with a browsing context reports the
			// encoding its <meta charset> declares, as the HTML
			// prescan determines it in browsers (Issue #907).
			// Detached documents (DOMParser, createHTMLDocument,
			// clones) always stay UTF-8.
			if enc := metaCharsetOf(root); enc != "" {
				d.Set("characterSet", enc)
				d.Set("charset", enc)
				d.Set("inputEncoding", enc)
			}
		}
		d.Set("compatMode", func() string {
			if doc.Doctype != nil || xmlDoc {
				return "CSS1Compat"
			}
			return "BackCompat"
		}())
		// A document has no parent or siblings, no namespace or prefix,
		// no owner document, and a null textContent that ignores
		// assignment.
		for _, k := range []string{"parentNode", "parentElement", "nextSibling", "previousSibling", "namespaceURI", "prefix", "ownerDocument"} {
			d.Set(k, jswani.Null())
		}
		d.DefineAccessorProperty("textContent", vm.ToValue(func() jswani.Value { return jswani.Null() }),
			vm.ToValue(func(jswani.Value) {}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// cloneNode: a shallow clone is an empty document; a deep clone
		// copies the root tree. b.newDocument is assigned after
		// makeDocument but before any script runs.
		d.Set("cloneNode", func(deep jswani.Value) jswani.Value {
			var clone *jswani.Object
			if deep.IsZero() || jswani.IsUndefined(deep) || !deep.ToBoolean() {
				clone = b.newDocument(&dom.Node{Tag: "#document"}, &dom.Document{})
			} else {
				cloned := cloneNode(root, true)
				clone = b.newDocument(cloned, &dom.Document{Doctype: doc.Doctype, Title: doc.Title, Body: findBody(cloned)})
			}
			// A cloned document has no browsing context.
			b.noBrowse[clone] = true
			// A cloned document keeps the source's content type and
			// URL-ish properties: the makers override contentType on
			// the object after construction, which a fresh document
			// would otherwise lose (Issue #866).
			for _, k := range []string{"contentType", "URL", "documentURI", "charset", "characterSet", "inputEncoding", "compatMode"} {
				clone.Set(k, d.Get(k))
			}
			return clone.Val()
		})
		// body is looked up on every access: scripts can remove or replace
		// it, and a snapshot would go stale.
		d.DefineAccessorProperty("body", vm.ToValue(func() jswani.Value {
			if b := findBody(root); b != nil {
				return wrap(b)
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("head", vm.ToValue(func() jswani.Value {
			if h := findHead(root); h != nil {
				return wrap(h)
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// document.readyState: a detached document (createHTMLDocument)
		// is "complete"; the main document follows the session's
		// loading -> interactive -> complete lifecycle. Read-only.
		d.DefineAccessorProperty("readyState", vm.ToValue(func() jswani.Value {
			if detached || b.readyState == nil {
				return vm.ToValue("complete")
			}
			return vm.ToValue(b.readyState())
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// document.implementation on detached documents: the main
		// document's accessor is defined by installDOMImplementation,
		// which also sets this hook; each document gets its own
		// DOMImplementation object through it.
		if b.implementation != nil {
			d.DefineAccessorProperty("implementation", vm.ToValue(func() jswani.Value {
				return b.implementation(d)
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		// The document's own child list (Issue #862): the doctype,
		// the root element and any nodes appended to the document
		// itself. These are not in the element tree under root, so
		// the list is kept here and registered in b.docKids /
		// b.docOwner for the node wrappers' parent/sibling
		// accessors. An empty document (root is the "#document"
		// placeholder) starts with no children.
		placeholder := root.Tag == "#document"
		dk := &docChildList{}
		if doc.DocChildren != nil {
			// A parsed XML document (DOMParser): the full ordered
			// child list, prolog and epilog nodes included.
			dk.list = append(dk.list, doc.DocChildren...)
		} else {
			if doc.Doctype != nil {
				dk.list = append(dk.list, doc.Doctype)
			}
			if !placeholder {
				dk.list = append(dk.list, root)
			}
		}
		for _, k := range dk.list {
			b.docKids[k] = dk
			b.docOwner[k] = d
		}
		b.docLists[d] = dk
		// docSearch returns every node of this document matching m, in
		// document order. A placeholder document (an empty
		// `new Document()`) holds its children only in dk.list — the
		// placeholder root has no Children — so the search walks each
		// child list entry's tree, the entry itself included; any other
		// document's tree hangs under its root element, which the
		// search covers the same way (root itself included when it
		// matches).
		docSearch := func(m func(*dom.Node) bool) []*dom.Node {
			if !placeholder {
				found := all(root, m)
				if m(root) {
					found = append([]*dom.Node{root}, found...)
				}
				return found
			}
			var found []*dom.Node
			for _, k := range dk.list {
				if m(k) {
					found = append(found, k)
				}
				found = append(found, all(k, m)...)
			}
			return found
		}
		// Document.isEqualNode: the child lists (doctype and root
		// element included) compared pairwise; document properties
		// such as the URL do not take part.
		d.Set("isEqualNode", func(call jswani.FunctionCall) jswani.Value {
			other, ok := call.Argument(0).AsObject()
			if !ok {
				return vm.ToValue(false)
			}
			if other == d {
				return vm.ToValue(true)
			}
			ol, ok := b.docLists[other]
			if !ok || len(ol.list) != len(dk.list) {
				return vm.ToValue(false)
			}
			for i, k := range dk.list {
				if !isEqualNode(k, ol.list[i]) {
					return vm.ToValue(false)
				}
			}
			return vm.ToValue(true)
		})
		d.DefineAccessorProperty("documentElement", vm.ToValue(func() jswani.Value {
			for _, k := range dk.list {
				if isElementNode(k) {
					return wrap(k)
				}
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Document.rootElement (SVG, Issue #907): the document
		// element when it is an SVG svg element, else null.
		d.DefineAccessorProperty("rootElement", vm.ToValue(func() jswani.Value {
			for _, k := range dk.list {
				if !isElementNode(k) {
					continue
				}
				local := k.Tag
				if k.Prefix != "" && len(k.Tag) > len(k.Prefix) {
					local = k.Tag[len(k.Prefix)+1:]
				}
				if k.NS == nsSVG && local == "svg" {
					return wrap(k)
				}
				return jswani.Null()
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("doctype", vm.ToValue(func() jswani.Value {
			for _, k := range dk.list {
				if k.Tag == doctypeTag {
					return wrap(k)
				}
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("childNodes", vm.ToValue(func() jswani.Value {
			return b.docChildListFor(dk)
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("firstChild", vm.ToValue(func() jswani.Value {
			if len(dk.list) > 0 {
				return wrap(dk.list[0])
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("lastChild", vm.ToValue(func() jswani.Value {
			if len(dk.list) > 0 {
				return wrap(dk.list[len(dk.list)-1])
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.Set("hasChildNodes", func() bool { return len(dk.list) > 0 })
		// Document.normalize normalizes every subtree under the
		// document's children (the root element's included).
		d.Set("normalize", func() {
			for _, k := range dk.list {
				b.normalizeTree(k)
			}
		})
		b.docRoots[d] = root
		// Node.contains / compareDocumentPosition on the document: d
		// owns the nodes in its tree and its document-level children.
		d.Set("contains", func(value jswani.Value) bool {
			obj, ok := value.AsObject()
			if !ok {
				return false
			}
			if obj == d {
				return true
			}
			if _, isDoc := b.docRoots[obj]; isDoc {
				return false
			}
			other := nodes[obj]
			return other != nil && b.docOwns(d, other)
		})
		d.Set("compareDocumentPosition", func(value jswani.Value) int {
			obj, _ := value.AsObject()
			if obj == d {
				return 0
			}
			if otherRoot, isDoc := b.docRoots[obj]; isDoc {
				return disconnectedPosition(root, otherRoot)
			}
			other := nodes[obj]
			if other == nil {
				panic(vm.NewTypeError("compareDocumentPosition: argument is not a Node"))
			}
			if b.docOwns(d, other) {
				return docPosContainedBy | docPosFollowing
			}
			return disconnectedPosition(root, other)
		})
		// appendChild / insertBefore / removeChild / replaceChild
		// and the ParentNode methods on the document itself, with
		// the spec's pre-insertion validity (Issue #866): a
		// document can hold at most one element child and one
		// doctype, an element cannot go before the doctype nor a
		// doctype after the element, and text never goes into a
		// document; violations throw HierarchyRequestError, as in
		// browsers.
		insertDocChild := func(c, before *dom.Node) {
			if c == nil {
				panic(vm.NewTypeError("the node to be inserted is not a Node"))
			}
			// Tree detach (also leaves any document list) and
			// adoption into this document (Issue #980).
			b.adopt(c, d)
			// Callbacks run synchronously, so the adoptedCallback (or
			// disconnectedCallback) that adopt just ran may already
			// have inserted c somewhere else. The spec defers those
			// reactions until the insertion completes; this model
			// cannot, so take c out again to keep it in one place.
			// A disconnectedCallback can put c back on every removal,
			// so a second pass removes it without a record (no record,
			// no callback), which always leaves c in no other list.
			if _, held := b.docKids[c]; c.Parent != nil || held {
				detach(b, c)
			}
			if _, held := b.docKids[c]; c.Parent != nil || held {
				detachMode(b, c, false)
				// That removal had no record, so the custom element
				// engine never saw c leave; clear its connection
				// state here as well.
				if b.onStateClear != nil {
					b.onStateClear(c)
				}
			}
			// Resolve the insertion position now, after the callbacks,
			// so the revalidation below and the linking agree on it.
			at := len(dk.list)
			if before != nil {
				if i := dk.index(before); i >= 0 {
					at = i
				}
			}
			// The callbacks may also have added another element or
			// doctype to this document after the caller validated the
			// insertion, which can break the one-element / one-doctype
			// constraints or the doctype-before-element order (a
			// doctype appended after the insertion point, say), so
			// check both again before linking c.
			if isEl, isDt := isElementNode(c), c.Tag == doctypeTag; isEl || isDt {
				for i, k := range dk.list {
					if k == c {
						continue
					}
					if isEl && isElementNode(k) {
						panic(hierarchyErr("the document already has an element child"))
					}
					if isDt && k.Tag == doctypeTag {
						panic(hierarchyErr("the document already has a doctype"))
					}
					if isEl && k.Tag == doctypeTag && i >= at {
						panic(hierarchyErr("the document element cannot precede a doctype"))
					}
					if isDt && isElementNode(k) && i < at {
						panic(hierarchyErr("a doctype cannot follow the document element"))
					}
				}
			}
			// A callback may have moved c to another document after
			// adopt re-owned it, and the guard above took it back; its
			// recorded owner would then be that other document rather
			// than d, the document it is about to join. Align the record
			// before linking. This fires no callback: the move was
			// already reported by the insertion that made it.
			if b.ownerDocOf(c) != d {
				b.reown(c, d)
			}
			if placeholder {
				c.Parent = root
			} else {
				c.Parent = nil
			}
			dk.list = append(dk.list, nil)
			copy(dk.list[at+1:], dk.list[at:])
			dk.list[at] = c
			b.docKids[c] = dk
			b.docOwner[c] = d
			b.syncDocChildList(dk)
			if b.rangeInsert != nil {
				b.rangeInsert(d.Val(), at)
			}
			// Report the insertion like any childList change, so a
			// custom element appended to the document itself gets
			// connectedCallback.
			// Take both siblings from the final list: a callback may
			// have removed before, in which case c went to the end and
			// before is no longer a sibling at all.
			var prevSib, nextSib *dom.Node
			if at > 0 {
				prevSib = dk.list[at-1]
			}
			if at+1 < len(dk.list) {
				nextSib = dk.list[at+1]
			}
			b.childListMutating(root, []*dom.Node{c}, nil, prevSib, nextSib)
		}
		// fragLeaves flattens a fragment into the nodes it
		// contributes (nested fragments contribute their leaves).
		fragLeaves := func(f *dom.Node) []*dom.Node {
			var leaves []*dom.Node
			var gather func(x *dom.Node)
			gather = func(x *dom.Node) {
				for _, ch := range slices.Clone(x.Children) {
					if ch.Tag == fragmentTag {
						gather(ch)
					} else {
						leaves = append(leaves, ch)
					}
				}
			}
			gather(f)
			return leaves
		}
		// validateDocInsert checks one node against the document
		// constraints; excluded is the child being replaced, whose
		// presence does not count.
		validateDocInsert := func(c, before, excluded *dom.Node) {
			if c.IsText() {
				panic(hierarchyErr("a text node cannot be inserted into a document"))
			}
			isEl := isElementNode(c)
			isDt := c.Tag == doctypeTag
			if !isEl && !isDt {
				return
			}
			var stays []*dom.Node
			for _, k := range dk.list {
				if k != c && k != excluded {
					stays = append(stays, k)
				}
			}
			at := len(stays)
			if before != nil {
				for i, k := range stays {
					if k == before {
						at = i
						break
					}
				}
			}
			for i, k := range stays {
				if isEl {
					if isElementNode(k) {
						panic(hierarchyErr("the document already has an element child"))
					}
					if k.Tag == doctypeTag && i >= at {
						panic(hierarchyErr("an element cannot be inserted before the doctype"))
					}
				}
				if isDt {
					if k.Tag == doctypeTag {
						panic(hierarchyErr("the document already has a doctype"))
					}
					if isElementNode(k) && i < at {
						panic(hierarchyErr("a doctype cannot be inserted after the document element"))
					}
				}
			}
		}
		// validateDocArgs validates a converted argument list
		// (ParentNode-style, or a single node) as a whole before
		// anything is inserted: the flattened leaves must not
		// contain text, more than one element, or more than one
		// doctype, and each leaf must satisfy validateDocInsert.
		validateDocArgs := func(children []*dom.Node, nonIns bool, before *dom.Node) []*dom.Node {
			if nonIns {
				panic(hierarchyErr("the node is not of a type that can be inserted"))
			}
			var leaves []*dom.Node
			for _, c := range children {
				if c.Tag == fragmentTag {
					leaves = append(leaves, fragLeaves(c)...)
				} else {
					leaves = append(leaves, c)
				}
			}
			// Multiple nodes are validated as a whole up front, order
			// included, so a doctype after the element fails before
			// anything is inserted instead of partway through.
			els, dts := 0, 0
			for _, leaf := range leaves {
				if leaf.IsText() {
					panic(hierarchyErr("a text node cannot be inserted into a document"))
				}
				if isElementNode(leaf) {
					els++
				}
				if leaf.Tag == doctypeTag {
					if els > 0 {
						panic(hierarchyErr("a doctype cannot be inserted after the document element"))
					}
					dts++
				}
			}
			if els > 1 {
				panic(hierarchyErr("a document can have only one element child"))
			}
			if dts > 1 {
				panic(hierarchyErr("a document can have only one doctype"))
			}
			for _, leaf := range leaves {
				validateDocInsert(leaf, before, nil)
			}
			return leaves
		}
		insertDocLeaves := func(leaves []*dom.Node, before *dom.Node) {
			for _, leaf := range leaves {
				insertDocChild(leaf, before)
			}
		}
		// convertDocArgs converts ParentNode arguments: nodes stay
		// nodes, anything else becomes a text node; a Document or
		// Attr argument is flagged instead (it converts to a node
		// the validity steps then reject).
		convertDocArgs := func(args []jswani.Value) ([]*dom.Node, bool) {
			children := make([]*dom.Node, 0, len(args))
			nonIns := false
			for _, arg := range args {
				var child *dom.Node
				if obj, ok := arg.AsObject(); ok {
					child = nodes[obj]
					if child == nil {
						if _, isDoc := b.docRoots[obj]; isDoc {
							nonIns = true
						}
						if b.attrStates[obj] != nil {
							nonIns = true
						}
					}
				}
				if child == nil {
					child = &dom.Node{Text: arg.String()}
				}
				children = append(children, child)
			}
			// Several arguments are first gathered into a temporary
			// fragment, which cannot hold a doctype, so they fail here
			// even where the document would accept the doctype; a lone
			// argument skips the fragment (Issue #990). As on
			// elements, the earlier arguments are left where they
			// were rather than stranded in that fragment.
			if len(children) > 1 {
				for _, c := range children {
					if c.Tag == doctypeTag {
						panic(hierarchyErr("a doctype can only be inserted into a document"))
					}
				}
			}
			return children, nonIns
		}
		removeDocChildNode := func(c *dom.Node) {
			// A callback that ran since the caller looked (one of the
			// lifecycle callbacks of a replace or replaceChildren) may
			// already have moved c out of this document; clearing its
			// registrations now would clobber those of its new place.
			if dk.index(c) < 0 {
				return
			}
			// NodeIterator pre-remove steps run while c is still a
			// child (Issue #860).
			if b.preRemove != nil {
				b.preRemove(c)
			}
			if b.rangeRemove != nil {
				b.rangeRemove(c)
			}
			var prevSib, nextSib *dom.Node
			if i := dk.index(c); i >= 0 {
				if i > 0 {
					prevSib = dk.list[i-1]
				}
				if i+1 < len(dk.list) {
					nextSib = dk.list[i+1]
				}
			}
			dk.remove(c)
			// A removed document child keeps its ownerDocument:
			// record the owner as its creation document before
			// the registration goes away (ownerDocOf consults
			// createdDoc once the node tops out parentless).
			if owner, ok := b.docOwner[c]; ok {
				b.createdDoc[c] = owner
			}
			delete(b.docKids, c)
			delete(b.docOwner, c)
			c.Parent = nil
			// Report the removal like any childList change, so a
			// custom element removed from the document itself gets
			// disconnectedCallback; the live childNodes is synced
			// first so the callback sees the list without c.
			b.syncDocChildList(dk)
			b.childListMutating(root, nil, []*dom.Node{c}, prevSib, nextSib)
		}
		docAppendChild := func(call jswani.FunctionCall) jswani.Value {
			child := call.Argument(0)
			c, nonIns := looseNode(child)
			if c == nil && !nonIns {
				unwrap(child) // panics TypeError
			}
			leaves := validateDocArgs([]*dom.Node{c}, nonIns, nil)
			insertDocLeaves(leaves, nil)
			return child
		}
		docInsertBefore := func(call jswani.FunctionCall) jswani.Value {
			child, ref := call.Argument(0), call.Argument(1)
			var r *dom.Node
			if !jswani.IsNull(ref) && !jswani.IsUndefined(ref) {
				r = unwrap(ref)
				if dk.index(r) < 0 {
					panic(notFound("the reference node is not a child of this document"))
				}
			}
			c, nonIns := looseNode(child)
			if c == nil && !nonIns {
				unwrap(child) // panics TypeError
			}
			// A non-insertable child (a Document or an Attr) must
			// be rejected even when it equals the reference node:
			// with a null reference both are nil here, and the
			// c != r guard below would swallow the check
			// (Node-insertBefore #6).
			if nonIns {
				validateDocArgs([]*dom.Node{c}, nonIns, r) // panics
			}
			if c != r {
				leaves := validateDocArgs([]*dom.Node{c}, nonIns, r)
				insertDocLeaves(leaves, r)
			}
			return child
		}
		docRemoveChild := func(call jswani.FunctionCall) jswani.Value {
			child := call.Argument(0)
			c := unwrap(child)
			if c == nil || dk.index(c) < 0 {
				panic(notFound("the node to be removed is not a child of this document"))
			}
			removeDocChildNode(c)
			return child
		}
		docReplaceChild := func(call jswani.FunctionCall) jswani.Value {
			newChild, oldChild := call.Argument(0), call.Argument(1)
			old := unwrap(oldChild)
			c, nonIns := looseNode(newChild)
			if c == nil && !nonIns {
				unwrap(newChild) // panics TypeError
			}
			if dk.index(old) < 0 {
				panic(notFound("the node to be replaced is not a child of this document"))
			}
			if nonIns {
				panic(hierarchyErr("the node is not of a type that can be inserted"))
			}
			if c == old {
				return oldChild
			}
			var ref *dom.Node
			if i := dk.index(old); i+1 < len(dk.list) {
				ref = dk.list[i+1]
			}
			var leaves []*dom.Node
			if c.Tag == fragmentTag {
				leaves = fragLeaves(c)
			} else {
				leaves = []*dom.Node{c}
			}
			// Multiple nodes are validated as a whole up front, order
			// included, so a doctype after the element fails before
			// anything is inserted instead of partway through.
			els, dts := 0, 0
			for _, leaf := range leaves {
				if leaf.IsText() {
					panic(hierarchyErr("a text node cannot be inserted into a document"))
				}
				if isElementNode(leaf) {
					els++
				}
				if leaf.Tag == doctypeTag {
					if els > 0 {
						panic(hierarchyErr("a doctype cannot be inserted after the document element"))
					}
					dts++
				}
			}
			if els > 1 || dts > 1 {
				panic(hierarchyErr("a document can have only one element child and one doctype"))
			}
			for _, leaf := range leaves {
				validateDocInsert(leaf, ref, old)
			}
			// Remove the old child before inserting, as the spec's
			// replace does: inserting first would let the new root's
			// connectedCallback observe a document with two element
			// children, and run before the old root's
			// disconnectedCallback.
			removeDocChildNode(old)
			insertDocLeaves(leaves, ref)
			return oldChild
		}
		docAppend := func(call jswani.FunctionCall) jswani.Value {
			children, nonIns := convertDocArgs(call.Arguments)
			leaves := validateDocArgs(children, nonIns, nil)
			insertDocLeaves(leaves, nil)
			return jswani.Undefined()
		}
		docPrepend := func(call jswani.FunctionCall) jswani.Value {
			children, nonIns := convertDocArgs(call.Arguments)
			// The spec converts the arguments into one temporary
			// fragment before inserting, so an argument that is already
			// a document child has left the list by the time the
			// reference is used. Taking the reference from the current
			// first child would pick such an argument itself: it then
			// moves away when inserted, the later leaves are validated
			// against a position that no longer exists, and a failure
			// leaves the earlier leaves applied. Use the first existing
			// child that is not among the flattened leaves instead; it
			// stays put, so validation and insertion see the same
			// position. If every child is an argument, nil (append at
			// the end) is what the emptied fragment-based insert means.
			inArgs := make(map[*dom.Node]bool, len(children))
			for _, c := range children {
				if c.Tag == fragmentTag {
					for _, leaf := range fragLeaves(c) {
						inArgs[leaf] = true
					}
				} else {
					inArgs[c] = true
				}
			}
			var first *dom.Node
			for _, k := range dk.list {
				if !inArgs[k] {
					first = k
					break
				}
			}
			leaves := validateDocArgs(children, nonIns, first)
			insertDocLeaves(leaves, first)
			return jswani.Undefined()
		}
		docReplaceChildren := func(call jswani.FunctionCall) jswani.Value {
			children, nonIns := convertDocArgs(call.Arguments)
			if nonIns {
				panic(hierarchyErr("the node is not of a type that can be inserted"))
			}
			// Replace-all removes the existing children first, so
			// the constraints are evaluated against the emptied
			// document; the node-kind checks (text, element and
			// doctype counts) still run before anything is
			// removed.
			var leaves []*dom.Node
			for _, c := range children {
				if c.Tag == fragmentTag {
					leaves = append(leaves, fragLeaves(c)...)
				} else {
					leaves = append(leaves, c)
				}
			}
			// Multiple nodes are validated as a whole up front, order
			// included, so a doctype after the element fails before
			// anything is inserted instead of partway through.
			els, dts := 0, 0
			for _, leaf := range leaves {
				if leaf.IsText() {
					panic(hierarchyErr("a text node cannot be inserted into a document"))
				}
				if isElementNode(leaf) {
					els++
				}
				if leaf.Tag == doctypeTag {
					if els > 0 {
						panic(hierarchyErr("a doctype cannot be inserted after the document element"))
					}
					dts++
				}
			}
			if els > 1 || dts > 1 {
				panic(hierarchyErr("a document can have only one element child and one doctype"))
			}
			for len(dk.list) > 0 {
				removeDocChildNode(dk.list[0])
			}
			insertDocLeaves(leaves, nil)
			return jswani.Undefined()
		}
		d.Set("appendChild", docAppendChild)
		d.Set("insertBefore", docInsertBefore)
		d.Set("removeChild", docRemoveChild)
		d.Set("replaceChild", docReplaceChild)
		d.Set("append", docAppend)
		d.Set("prepend", docPrepend)
		d.Set("replaceChildren", docReplaceChildren)
		b.docMutate[d] = &docMutators{
			appendChild: docAppendChild, insertBefore: docInsertBefore,
			removeChild: docRemoveChild, replaceChild: docReplaceChild,
			append: docAppend, prepend: docPrepend, replaceChildren: docReplaceChildren,
		}
		// ParentNode's element-children accessors on the document
		// (Issue #866): the document's element children are the
		// element members of its child list (just the root
		// element in practice).
		docElementChildren := func() []*dom.Node {
			var els []*dom.Node
			for _, k := range dk.list {
				if isElementNode(k) {
					els = append(els, k)
				}
			}
			return els
		}
		d.DefineAccessorProperty("children", vm.ToValue(func() jswani.Value {
			return wrapLiveColl(docElementChildren)
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("childElementCount", vm.ToValue(func() int {
			return len(docElementChildren())
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("firstElementChild", vm.ToValue(func() jswani.Value {
			if els := docElementChildren(); len(els) > 0 {
				return wrap(els[0])
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.DefineAccessorProperty("lastElementChild", vm.ToValue(func() jswani.Value {
			if els := docElementChildren(); len(els) > 0 {
				return wrap(els[len(els)-1])
			}
			return jswani.Null()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		// Node.isSameNode / getRootNode on the document itself.
		// A document is its own root, so it is always connected.
		d.DefineAccessorProperty("isConnected", vm.ToValue(func() bool { return true }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.Set("isSameNode", func(other jswani.Value) bool {
			obj, ok := other.AsObject()
			return ok && obj == d
		})
		d.Set("getRootNode", func(call jswani.FunctionCall) jswani.Value {
			return d.Val()
		})
		// importNode / adoptNode (Issue #866): the imported clone
		// and the adopted node belong to this document while they
		// are detached, which createdDoc records for every node of
		// the shadow-including subtree (reown; ownerDocOf follows it
		// until the node joins a tree).
		nodeArg := func(call jswani.FunctionCall, method string) *dom.Node {
			obj, _ := call.Argument(0).AsObject()
			if obj != nil {
				if _, isDoc := b.docRoots[obj]; isDoc {
					panic(b.domExc("NotSupportedError", "Failed to execute '"+method+"' on 'Document': the node is a document."))
				}
			}
			src := nodes[obj]
			if src == nil {
				panic(vm.NewTypeError("Failed to execute '" + method + "' on 'Document': parameter 1 is not of type 'Node'."))
			}
			return src
		}
		d.Set("importNode", func(call jswani.FunctionCall) jswani.Value {
			// An Attr imports as a detached copy owned by this
			// document (Issue #866); it is not a tree node, so
			// nodeArg cannot see it.
			if ao, ok := call.Argument(0).AsObject(); ok {
				if st := b.attrStates[ao]; st != nil {
					cp := &attrState{name: st.name, ns: st.ns, prefix: st.prefix, local: st.local,
						value: st.currentValue(), doc: d}
					return b.attrObject(vm, cp).Val()
				}
			}
			src := nodeArg(call, "importNode")
			deep := len(call.Arguments) > 1 && call.Argument(1).ToBoolean()
			c := b.cloneWithContent(src, deep)
			b.reown(c, d)
			return wrap(c)
		})
		d.Set("adoptNode", func(call jswani.FunctionCall) jswani.Value {
			// Adopting an Attr detaches it from its element and
			// re-owns it to this document.
			if ao, ok := call.Argument(0).AsObject(); ok {
				if st := b.attrStates[ao]; st != nil {
					if st.el != nil {
						b.deleteAttrMutating(st.el, st.key)
					}
					st.doc = d
					return ao.Val()
				}
			}
			// The adopt steps remove the node (disconnectedCallback)
			// and, for a node of another document, re-own its
			// subtree and run adoptedCallback (Issue #980).
			src := nodeArg(call, "adoptNode")
			// A shadow root cannot be adopted on its own: it stays
			// with its host, which the spec enforces by throwing.
			if src.ShadowHost != nil {
				panic(hierarchyErr("a shadow root cannot be adopted"))
			}
			b.adopt(src, d)
			return wrap(src)
		})
		// document.links / anchors / images / forms (Issue #580): static
		// snapshots rebuilt on every access, like getElementsByTagName.
		collection := func(name string, m func(*dom.Node) bool) {
			d.DefineAccessorProperty(name, vm.ToValue(func() jswani.Value {
				return wrapAll(docSearch(m))
			}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		}
		hasAttr := func(n *dom.Node, k string) bool { _, ok := n.Attr[k]; return ok }
		collection("links", func(n *dom.Node) bool {
			return (n.Tag == "a" || n.Tag == "area") && hasAttr(n, "href")
		})
		collection("anchors", func(n *dom.Node) bool { return n.Tag == "a" && hasAttr(n, "name") })
		collection("images", func(n *dom.Node) bool { return n.Tag == "img" })
		collection("forms", func(n *dom.Node) bool { return n.Tag == "form" })
		// adoptedStyleSheets (Issue #570) is stored only; layout ignores it.
		d.Set("adoptedStyleSheets", vm.NewArray())
		// document.styleSheets (Issue #490, cssom_jswani.go): a snapshot
		// list rebuilt on every access, like the other collections here.
		d.DefineAccessorProperty("styleSheets", vm.ToValue(func() jswani.Value {
			if detached {
				// A detached document (DOMParser, createHTMLDocument,
				// ...) lists the sheets of its own doc.Sheets and of
				// <style> elements put into its tree (Issue #907),
				// through a per-document cache: the index-keyed
				// refSheets belongs to the main document. Without a
				// browsing context, stylesheet links are never
				// fetched, so they have no sheet.
				return b.detachedStyleSheetsList(vm, doc, docSearch(func(n *dom.Node) bool {
					return n.Tag == "style" && (n.NS == nsXHTML || n.NS == nsSVG)
				}))
			}
			return b.styleSheetsList(vm, doc, root)
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		d.Set("getElementById", func(call jswani.FunctionCall) jswani.Value {
			// The argument converts like a WebIDL DOMString
			// (null -> "null"), which the Go string conversion
			// does not do (Issue #866).
			id := call.Argument(0).String()
			if id == "" {
				return jswani.Null()
			}
			top := docSearch(func(n *dom.Node) bool { return n.Attr["id"] == id })
			if len(top) == 0 {
				return jswani.Null()
			}
			return wrap(top[0])
		})
		// Unlike the element versions, the document's queries also match the
		// root element itself: document.querySelector("html") finds <html>.
		docAll := func(m func(*dom.Node) bool) []*dom.Node {
			return docSearch(m)
		}
		// The main document uses the Document.prototype query methods
		// installed below (Issue #541); only detached documents get own
		// properties, because the prototype versions are bound to the
		// main document (docThis) and would throw for them.
		if detached {
			needArg := func(call jswani.FunctionCall, method string) string {
				if len(call.Arguments) < 1 {
					panic(vm.NewTypeError("Failed to execute '" + method + "': 1 argument required, but only 0 present."))
				}
				return call.Argument(0).String()
			}
			d.Set("querySelector", func(call jswani.FunctionCall) jswani.Value {
				found := docAll(matches(needArg(call, "querySelector"), root))
				if len(found) == 0 {
					return jswani.Null()
				}
				return wrap(found[0])
			})
			d.Set("querySelectorAll", func(call jswani.FunctionCall) jswani.Value {
				return wrapColl(docAll(matches(needArg(call, "querySelectorAll"), root)), ifaces.nodeList)
			})
		}
		// Unlike a browser's live HTMLCollection, the result is a static
		// array snapshot, as with querySelectorAll above. The document
		// version also matches the root element itself.
		d.Set("getElementsByTagName", func(tag string) jswani.Value {
			m := byTag(tag, !xmlDoc)
			return wrapLiveColl(func() []*dom.Node {
				return docSearch(m)
			})
		})
		d.Set("getElementsByTagNameNS", func(call jswani.FunctionCall) jswani.Value {
			m := byTagNS(nsArg(call.Argument(0)), call.Argument(1).String())
			return wrapLiveColl(func() []*dom.Node { return docAll(m) })
		})
		// lookupNamespaceURI / lookupPrefix / isDefaultNamespace on a
		// document run against its root element; with no element they
		// answer null / false.
		docElem := func() *dom.Node {
			for _, k := range dk.list {
				if isElementNode(k) {
					return k
				}
			}
			return nil
		}
		d.Set("lookupNamespaceURI", func(call jswani.FunctionCall) jswani.Value {
			if el := docElem(); el != nil {
				if ns, ok := b.lookupNSURI(el, nsArg(call.Argument(0))); ok {
					return vm.ToValue(ns)
				}
			}
			return jswani.Null()
		})
		d.Set("lookupPrefix", func(call jswani.FunctionCall) jswani.Value {
			if el := docElem(); el != nil {
				if p, ok := b.lookupNSPrefix(el, nsArg(call.Argument(0))); ok {
					return vm.ToValue(p)
				}
			}
			return jswani.Null()
		})
		d.Set("isDefaultNamespace", func(call jswani.FunctionCall) jswani.Value {
			el := docElem()
			return vm.ToValue(el != nil && b.isDefaultNS(el, nsArg(call.Argument(0))))
		})

		// htmlish reports whether the element factories assign
		// the XHTML namespace: HTML documents always do, and so do
		// XHTML documents even though they are XML documents
		// otherwise — the rule keys off the content type, which
		// createDocument only sets on the object after
		// construction, hence the live lookup (Issue #866). The
		// ASCII lower-casing step is narrower: it applies to HTML
		// documents only, not to XHTML documents (Issue #876).
		htmlish := func() bool {
			return !xmlDoc || doc.ContentType == "application/xhtml+xml" ||
				d.Get("contentType").String() == "application/xhtml+xml"
		}
		d.Set("createElement", func(call jswani.FunctionCall) jswani.Value {
			tag := call.Argument(0).String()
			if !isValidElementName(tag) {
				panic(b.domExc("InvalidCharacterError", "Failed to execute 'createElement' on 'Document': The string contains invalid characters: "+tag))
			}
			if !xmlDoc {
				tag = asciiLowerAttrName(tag)
			}
			n := &dom.Node{Tag: tag, Attr: map[string]string{}}
			if htmlish() {
				n.NS = nsXHTML
			}
			b.createdDoc[n] = d
			v := wrap(n)
			if b.onCreate != nil {
				b.onCreate(n)
			}
			return v
		})
		d.Set("createElementNS", func(call jswani.FunctionCall) jswani.Value {
			ns := nsArg(call.Argument(0))
			qname := call.Argument(1).String()
			prefix, _, errObj := b.validateAndExtract(ns, qname, nameContextElement)
			if errObj != nil {
				panic(errObj)
			}
			n := &dom.Node{Tag: qname, Attr: map[string]string{}, NS: ns, Prefix: prefix}
			b.createdDoc[n] = d
			v := wrap(n)
			if b.onCreate != nil {
				b.onCreate(n)
			}
			return v
		})
		d.Set("createAttribute", func(call jswani.FunctionCall) jswani.Value {
			name := call.Argument(0).String()
			if !validAttrName(name) {
				panic(b.domExc("InvalidCharacterError", "Failed to execute 'createAttribute' on 'Document': The string contains invalid characters: "+name))
			}
			if !xmlDoc {
				name = asciiLowerAttrName(name)
			}
			return b.detachedAttrFor(d, name, "", "").Val()
		})
		d.Set("createAttributeNS", func(call jswani.FunctionCall) jswani.Value {
			ns := nsArg(call.Argument(0))
			qname := call.Argument(1).String()
			prefix, _, errObj := b.validateAndExtract(ns, qname, nameContextAttribute)
			if errObj != nil {
				panic(errObj)
			}
			return b.detachedAttrFor(d, qname, ns, prefix).Val()
		})
		d.Set("createTextNode", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 1 {
				panic(vm.NewTypeError("Failed to execute 'createTextNode' on 'Document': 1 argument required, but only 0 present."))
			}
			n := &dom.Node{Text: call.Argument(0).String()}
			b.createdDoc[n] = d
			return wrap(n)
		})
		d.Set("createComment", func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) < 1 {
				panic(vm.NewTypeError("Failed to execute 'createComment' on 'Document': 1 argument required, but only 0 present."))
			}
			n := &dom.Node{Tag: commentTag, Text: call.Argument(0).String(), Attr: map[string]string{}}
			b.createdDoc[n] = d
			return wrap(n)
		})
		// createCDATASection (Issue #862): a CDATA section is a text
		// node carrying the CDATA flag, so character-data behaviour
		// (data, textContent, layout) is the text behaviour; only
		// nodeType / nodeName differ. On an HTML document it throws
		// NotSupportedError, as in browsers (Issue #866).
		d.Set("createCDATASection", func(data string) jswani.Value {
			if !xmlDoc {
				panic(b.domExc("NotSupportedError", "Failed to execute 'createCDATASection' on 'Document': The document is an HTML document."))
			}
			n := &dom.Node{Text: data, CDATA: true}
			b.createdDoc[n] = d
			return wrap(n)
		})
		// createProcessingInstruction validates the target against
		// the XML Name production (a lone surrogate target is
		// invalid, which only the UTF-16 code units still show) and
		// rejects a data containing "?>" (Issue #866).
		d.Set("createProcessingInstruction", func(call jswani.FunctionCall) jswani.Value {
			targetVal := call.Argument(0)
			target := targetVal.String()
			data := call.Argument(1).String()
			if !b.validPINameValue(targetVal) || strings.Contains(data, "?>") {
				panic(b.domExc("InvalidCharacterError", "Failed to execute 'createProcessingInstruction' on 'Document': The string contains invalid characters: "+target))
			}
			n := &dom.Node{Tag: piTag, Text: data, Attr: map[string]string{"target": target}}
			b.createdDoc[n] = d
			return wrap(n)
		})
		d.Set("createDocumentFragment", func() jswani.Value {
			n := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
			b.createdDoc[n] = d
			return wrap(n)
		})
		d.Set("getElementsByName", func(name string) jswani.Value {
			m := func(n *dom.Node) bool {
				v, ok := n.Attr["name"]
				return ok && v == name
			}
			found := docSearch(m)
			return wrapColl(found, ifaces.nodeList)
		})
		d.Set("getElementsByClassName", func(names string) jswani.Value {
			m := byClass(names)
			return wrapLiveColl(func() []*dom.Node {
				return docSearch(m)
			})
		})
		// document.write: asagao runs scripts after parsing, so there is
		// no parser insertion point; the parsed fragment is appended to
		// the body instead. Without document.open, write does not
		// clear the document, and scripts inside the written markup do
		// not run. Legacy ad and analytics snippets mostly write small
		// markup or beacons, which this covers. In a document with no
		// browsing context (createHTMLDocument, DOMParser, ...) the
		// written scripts are marked already started, so they stay
		// inert even when moved or cloned into the main document
		// (Issue #907).
		writeHTML := func(s string) {
			body := doc.Body
			if detached {
				// A detached document's dom.Document is not
				// resynced; follow the live tree.
				body = findBody(root)
			}
			if body == nil || s == "" {
				return
			}
			nodes, _, err := dom.ParseFragment("body", s)
			if err != nil {
				return
			}
			if b.noBrowse[d] {
				for _, c := range nodes {
					markScriptsStarted(c)
				}
			}
			for _, c := range nodes {
				insertChild(body, c, nil)
			}
		}
		// document.open (Issue #907): the document's content is
		// cleared so later writes form its new content. asagao keeps
		// the html / head / body skeleton (as createHTMLDocument
		// builds it) and empties head and body, rather than removing
		// every child and re-parsing from scratch; the written
		// markup is still appended to the body. The open state is
		// recorded per document and cleared by close. An XML
		// document cannot be opened.
		d.Set("open", func() jswani.Value {
			if b.docXML[d] {
				panic(b.domExc("InvalidStateError", "Failed to execute 'open' on 'Document': Only HTML documents support open()."))
			}
			html := root
			if html.Tag != "html" {
				html = findTag(root, "html")
			}
			head, body := findHead(root), findBody(root)
			if html != nil && head == nil {
				head = &dom.Node{Tag: "head", NS: nsXHTML, Attr: map[string]string{}}
				var first *dom.Node
				if len(html.Children) > 0 {
					first = html.Children[0]
				}
				insertChild(html, head, first)
			}
			if html != nil && body == nil {
				body = &dom.Node{Tag: "body", NS: nsXHTML, Attr: map[string]string{}}
				insertChild(html, body, nil)
			}
			for _, n := range []*dom.Node{head, body} {
				if n != nil && len(n.Children) > 0 {
					b.replaceChildrenParsed(n, nil, nil)
				}
			}
			if !detached && body != nil {
				doc.Body = body
			}
			b.docOpen[d] = true
			return d.Val()
		})
		d.Set("close", func() {
			delete(b.docOpen, d)
		})
		d.Set("write", func(args ...jswani.Value) {
			var sb strings.Builder
			for _, a := range args {
				sb.WriteString(a.String())
			}
			writeHTML(sb.String())
		})
		d.Set("writeln", func(args ...jswani.Value) {
			var sb strings.Builder
			for _, a := range args {
				sb.WriteString(a.String())
			}
			sb.WriteString("\n")
			writeHTML(sb.String())
		})
		d.Set("elementFromPoint", func(call jswani.FunctionCall) jswani.Value {
			return jswani.Null()
		})
		// document.createTreeWalker(root, whatToShow, filter) (Issue #828).
		// A fourth (legacy entityReferenceExpansion) argument is ignored.
		d.Set("createTreeWalker", func(call jswani.FunctionCall) jswani.Value {
			w, err := newTreeWalker(jswani.Undefined(), vm.ToValue(d), call.Argument(0), call.Argument(1), call.Argument(2))
			if err != nil {
				panic(err)
			}
			return w
		})
		// document.createNodeIterator(root, whatToShow, filter)
		// (Issue #860). A fourth (legacy entityReferenceExpansion)
		// argument is ignored, as with createTreeWalker.
		d.Set("createNodeIterator", func(call jswani.FunctionCall) jswani.Value {
			it, err := newNodeIterator.create(jswani.Undefined(), vm.ToValue(d), call.Argument(0), call.Argument(1), call.Argument(2))
			if err != nil {
				panic(err)
			}
			return it
		})
		// document.createRange() (Issue #866): a full Range whose
		// boundary points start at this document; detached documents
		// get their own, as the DOMParser clone-and-range tests use.
		d.Set("createRange", func() jswani.Value {
			return b.createRangeFor(d)
		})
		// document.createEvent is installed by the session on the
		// main document only (installCreateEvent runs after
		// installDocument); a document created later receives the
		// same function as an own property here, so the recording
		// below picks it up. Without it the recording would capture
		// the Document.prototype dispatcher itself for createEvent,
		// and dispatching createEvent on this document would call
		// itself without bound (Issue #881).
		if !b.createEventFn.IsZero() {
			d.Set("createEvent", b.createEventFn)
		}
		// Record the factory-style methods for the generic
		// Document.prototype dispatch (Issue #876): a script may
		// capture Document.prototype.createElement and apply it to
		// a different document, and the operation must follow that
		// document — the closures above do, since they capture this
		// document's state. A name the document does not carry as
		// its own operation resolves through the prototype chain
		// to the dispatcher itself; recording that would make the
		// dispatcher call itself, so it is skipped.
		factories := map[string]jswani.Value{}
		for _, name := range []string{
			"createElement", "createElementNS", "createAttribute", "createAttributeNS",
			"createTextNode", "createComment", "createCDATASection",
			"createProcessingInstruction", "createDocumentFragment",
			"createTreeWalker", "createNodeIterator", "createRange",
			"createEvent", "importNode", "adoptNode", "cloneNode",
			"open", "write", "writeln", "close",
		} {
			if v := d.Get(name); !v.IsZero() {
				if disp := ifaces.documentBase.Get(name); !disp.IsZero() && v.StrictEquals(disp) {
					continue
				}
				if _, ok := jswani.AssertFunction(v); ok {
					factories[name] = v
				}
			}
		}
		b.docFactories[d] = factories
		return d
	}
	d := makeDocument(root, doc, false)
	b.newDocument = func(r *dom.Node, ddoc *dom.Document) *jswani.Object {
		return makeDocument(r, ddoc, true)
	}
	// `new Document()` (Issue #862): a detached XML document with no
	// children — no documentElement, no head or body. The root node is
	// a placeholder the queries search (it matches nothing itself);
	// nodes the script creates through the document work as usual,
	// and createElement / createCDATASection / createTreeWalker on it
	// are what the WPT traversal setup needs.
	ifaces.setDocumentHook(func(newTarget jswani.Value) jswani.Value {
		d := b.newDocument(&dom.Node{Tag: "#document"}, &dom.Document{})
		b.noBrowse[d] = true
		d.Set("contentType", "application/xml")
		if nt, ok := newTarget.AsObject(); ok {
			if proto, ok := nt.Get("prototype").AsObject(); ok && proto != ifaces.documentBase {
				d.SetPrototype(proto)
			} else {
				// Plain `new Document()`: the prototype is
				// Document.prototype itself. The document is an
				// XML document by content type, but the object
				// must not be an instance of XMLDocument
				// (Document-constructor #0).
				d.SetPrototype(ifaces.documentBase)
			}
		}
		return d.Val()
	})

	// new Image() makes a detached <img>. Nothing is ever loaded from it,
	// so tracking pixels set up by analytics scripts stay inert.
	vm.Set("Image", func(call jswani.ConstructorCall) *jswani.Object {
		n := &dom.Node{Tag: "img", NS: nsXHTML, Attr: map[string]string{}}
		if len(call.Arguments) > 0 {
			setAttr(n, "width", call.Argument(0).String())
		}
		if len(call.Arguments) > 1 {
			setAttr(n, "height", call.Argument(1).String())
		}
		return mustObject(wrap(n))
	})
	vm.Set("document", d)
	vm.Set("window", vm.GlobalObject())
	g := vm.GlobalObject()
	for _, k := range []string{"self", "top", "parent", "frames", "globalThis"} {
		g.Set(k, g)
	}
	d.Set("defaultView", g)
	installDOMSelection(vm, d, g)
	for _, k := range []string{"pageXOffset", "pageYOffset", "scrollX", "scrollY", "screenX", "screenY"} {
		g.Set(k, 0)
	}
	for _, k := range []string{"scrollTo", "scroll", "scrollBy"} {
		g.Set(k, func(call jswani.FunctionCall) jswani.Value { return jswani.Undefined() })
	}
	// window.name is an empty string by default; Matomo splits it.
	g.Set("name", "")
	g.Set("innerWidth", 1024)
	g.Set("innerHeight", 768)
	g.Set("devicePixelRatio", 1)
	ifaces.setDocumentFragmentHook(func(newTarget jswani.Value) jswani.Value {
		o := mustObject(wrap(&dom.Node{Tag: fragmentTag, Attr: map[string]string{}}))
		if nt, ok := newTarget.AsObject(); ok {
			if proto, ok := nt.Get("prototype").AsObject(); ok && proto != ifaces.documentFragment {
				o.SetPrototype(proto)
			}
		}
		return o.Val()
	})
	// `new Text(data)` / `new Comment(data)`: data is a DOMString, so a
	// missing or undefined argument is "" and null is "null".
	charDataCtor := func(newTarget jswani.Value, args []jswani.Value, n *dom.Node, base *jswani.Object) jswani.Value {
		if len(args) > 0 && !jswani.IsUndefined(args[0]) {
			n.Text = args[0].String()
		}
		o := mustObject(wrap(n))
		if nt, ok := newTarget.AsObject(); ok {
			if proto, ok := nt.Get("prototype").AsObject(); ok && proto != base {
				o.SetPrototype(proto)
			}
		}
		return o.Val()
	}
	ifaces.setTextHook(func(newTarget jswani.Value, args []jswani.Value) jswani.Value {
		return charDataCtor(newTarget, args, &dom.Node{}, ifaces.text)
	})
	ifaces.setCommentHook(func(newTarget jswani.Value, args []jswani.Value) jswani.Value {
		return charDataCtor(newTarget, args, &dom.Node{Tag: commentTag, Attr: map[string]string{}}, ifaces.comment)
	})
	b.root, b.wrap, b.doc = root, wrap, d
	// Move the parsed templates' content into their fragments.
	var initTemplates func(x *dom.Node)
	initTemplates = func(x *dom.Node) {
		if isHTMLTemplate(x) {
			for _, c := range b.ensureContent(x).Children {
				initTemplates(c)
			}
			return
		}
		for _, c := range x.Children {
			initTemplates(c)
		}
	}
	initTemplates(root)
	b.eventTargetProto = ifaces.eventTarget
	b.setEventTargetHook = ifaces.setEventTargetHook
	b.setHTMLElementHook = ifaces.setHTMLElementHook
	b.protoFor = ifaces.protoFor
	b.nodeOf = func(v jswani.Value) *dom.Node {
		if o, ok := v.AsObject(); ok {
			return nodes[o]
		}
		return nil
	}
	installShadow(vm, b, ifaces, wrapAll)
	// Parsed <template shadowrootmode> become shadow roots (Issue #902).
	b.attachDeclarativeShadowRoots(root)
	// Their slots' current assignment is the slotchange baseline
	// (Issue #956).
	b.snapshotSlotSignals()
	// Query methods live on the prototypes so that polyfills which save
	// and wrap Element.prototype.querySelector etc. (GitHub's popover
	// polyfill) find an original, and so that their non-writable
	// replacements do not block per-wrapper assignment.
	queryNode := func(this jswani.Value, method string) *dom.Node {
		n := b.nodeOf(this)
		if n == nil || n.IsText() || n.Tag == commentTag {
			panic(vm.NewTypeError(method + ": illegal invocation"))
		}
		return n
	}
	// needSelectorArg enforces the WebIDL arity of the selector
	// methods: calling one with no argument is a TypeError, not a
	// query for the string "undefined" (Issue #866).
	needSelectorArg := func(call jswani.FunctionCall, method string) string {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("Failed to execute '" + method + "': 1 argument required, but only 0 present."))
		}
		return call.Argument(0).String()
	}
	// Element-scoped queries: the selector is matched against the whole
	// tree (as in browsers) and the results are filtered to the
	// descendants of the receiver.
	scopedQuery := func(proto *jswani.Object) {
		proto.Set("querySelector", func(call jswani.FunctionCall) jswani.Value {
			n := queryNode(call.This, "querySelector")
			found := all(n, matches(needSelectorArg(call, "querySelector"), n))
			if len(found) == 0 {
				return jswani.Null()
			}
			return wrap(found[0])
		})
		proto.Set("querySelectorAll", func(call jswani.FunctionCall) jswani.Value {
			n := queryNode(call.This, "querySelectorAll")
			return wrapColl(all(n, matches(needSelectorArg(call, "querySelectorAll"), n)), ifaces.nodeList)
		})
	}
	scopedQuery(ifaces.element)
	scopedQuery(ifaces.documentFragment)
	// DocumentFragment.getElementById also lives on the prototype
	// (Issue #866): the per-wrapper own property above covers
	// direct calls, but scripts and the WPT suite also reach it
	// through DocumentFragment.prototype with an explicit this.
	if ifaces.documentFragment != nil {
		ifaces.documentFragment.Set("getElementById", func(call jswani.FunctionCall) jswani.Value {
			n := b.nodeOf(call.This)
			if n == nil || n.Tag != fragmentTag {
				panic(vm.NewTypeError("getElementById: illegal invocation"))
			}
			id := call.Argument(0).String()
			if id == "" {
				return jswani.Null()
			}
			found := all(n, func(x *dom.Node) bool { return x.Attr["id"] == id })
			if len(found) == 0 {
				return jswani.Null()
			}
			return wrap(found[0])
		})
	}
	ifaces.element.Set("closest", func(call jswani.FunctionCall) jswani.Value {
		n := queryNode(call.This, "closest")
		match := matches(call.Argument(0).String(), n)
		for ancestor := n; ancestor != nil; ancestor = ancestor.Parent {
			if match(ancestor) {
				return wrap(ancestor)
			}
		}
		return jswani.Null()
	})
	matchesSelector := func(call jswani.FunctionCall) jswani.Value {
		n := queryNode(call.This, "matches")
		return vm.ToValue(matches(needSelectorArg(call, "matches"), n)(n))
	}
	ifaces.element.Set("matches", matchesSelector)
	ifaces.element.Set("webkitMatchesSelector", matchesSelector)
	// The document's queries also match the root element itself.
	docThis := func(call jswani.FunctionCall, method string) {
		if o, ok := call.This.AsObject(); !ok || o != d {
			panic(vm.NewTypeError(method + ": illegal invocation"))
		}
	}
	ifaces.document.Set("querySelector", func(call jswani.FunctionCall) jswani.Value {
		docThis(call, "querySelector")
		found := docAll(matches(needSelectorArg(call, "querySelector"), root))
		if len(found) == 0 {
			return jswani.Null()
		}
		return wrap(found[0])
	})
	ifaces.document.Set("querySelectorAll", func(call jswani.FunctionCall) jswani.Value {
		docThis(call, "querySelectorAll")
		return wrapColl(docAll(matches(needSelectorArg(call, "querySelectorAll"), root)), ifaces.nodeList)
	})
	// Polyfills patch Document.prototype (the parent of
	// HTMLDocument.prototype), so the same methods must exist there
	// for their saved originals to be callable.
	if ctor, ok := vm.GlobalObject().Get("Document").AsObject(); ok {
		if proto, ok := ctor.Get("prototype").AsObject(); ok && proto != ifaces.document {
			proto.Set("querySelector", ifaces.document.Get("querySelector"))
			proto.Set("querySelectorAll", ifaces.document.Get("querySelectorAll"))
		}
	}
	// The Node.prototype child-manipulation methods (Issue #866):
	// the per-node wrappers carry the same operations as own
	// properties, but scripts also capture the prototype methods
	// and call them with an arbitrary parent as this (the WPT
	// pre-insertion validity battery does exactly that), so the
	// prototype versions dispatch on the this value: a document
	// object goes to its registered mutators, a node wrapper to
	// the shared node bodies.
	protoMutator := func(name string,
		pick func(*docMutators) func(jswani.FunctionCall) jswani.Value,
		body func(*dom.Node, jswani.FunctionCall) jswani.Value) {
		ifaces.node.Set(name, func(call jswani.FunctionCall) jswani.Value {
			obj, ok := call.This.AsObject()
			if !ok {
				panic(vm.NewTypeError("Illegal invocation"))
			}
			if ops := b.docMutate[obj]; ops != nil {
				return pick(ops)(call)
			}
			n := nodes[obj]
			if n == nil {
				panic(vm.NewTypeError("Illegal invocation"))
			}
			return body(n, call)
		})
	}
	protoMutator("appendChild",
		func(ops *docMutators) func(jswani.FunctionCall) jswani.Value { return ops.appendChild },
		func(n *dom.Node, call jswani.FunctionCall) jswani.Value { return nodeAppendChild(n, call.Argument(0)) })
	protoMutator("insertBefore",
		func(ops *docMutators) func(jswani.FunctionCall) jswani.Value { return ops.insertBefore },
		func(n *dom.Node, call jswani.FunctionCall) jswani.Value {
			return nodeInsertBefore(n, call.Argument(0), call.Argument(1))
		})
	protoMutator("removeChild",
		func(ops *docMutators) func(jswani.FunctionCall) jswani.Value { return ops.removeChild },
		func(n *dom.Node, call jswani.FunctionCall) jswani.Value { return nodeRemoveChild(n, call.Argument(0)) })
	protoMutator("replaceChild",
		func(ops *docMutators) func(jswani.FunctionCall) jswani.Value { return ops.replaceChild },
		func(n *dom.Node, call jswani.FunctionCall) jswani.Value {
			return nodeReplaceChild(n, call.Argument(0), call.Argument(1))
		})
	// The Document.prototype factory methods (Issue #876): the
	// per-document wrappers carry the factories as own properties,
	// but scripts also capture the prototype methods and apply
	// them to another document (the cross-realm WPT tests invoke
	// an iframe realm's Document.prototype methods on the
	// top-level document). The prototype versions dispatch on the
	// this value through the registry makeDocument filled; the
	// recorded closures capture their own document, so the
	// created nodes belong to the this document.
	docFactoryNames := []string{
		"createElement", "createElementNS", "createAttribute", "createAttributeNS",
		"createTextNode", "createComment", "createCDATASection",
		"createProcessingInstruction", "createDocumentFragment",
		"createTreeWalker", "createNodeIterator", "createRange",
		"createEvent", "importNode", "adoptNode",
		// document.open / write / writeln / close (Issue #907).
		"open", "write", "writeln", "close",
	}
	for _, name := range docFactoryNames {
		name := name
		ifaces.documentBase.Set(name, func(call jswani.FunctionCall) jswani.Value {
			obj, ok := call.This.AsObject()
			if !ok {
				panic(vm.NewTypeError("Illegal invocation"))
			}
			fn, ok := b.docFactories[obj][name]
			if !ok {
				panic(vm.NewTypeError("Illegal invocation"))
			}
			f, _ := jswani.AssertFunction(fn)
			v, err := f(call.This, call.Arguments...)
			if err != nil {
				panic(err)
			}
			return v
		})
	}
	// Node.prototype.cloneNode (Issue #876), dispatching like the
	// mutators above: a node wrapper clones through the shared
	// body, a document object through its recorded own method.
	ifaces.node.Set("cloneNode", func(call jswani.FunctionCall) jswani.Value {
		obj, ok := call.This.AsObject()
		if !ok {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		if fn, ok := b.docFactories[obj]["cloneNode"]; ok {
			f, _ := jswani.AssertFunction(fn)
			v, err := f(call.This, call.Arguments...)
			if err != nil {
				panic(err)
			}
			return v
		}
		n := nodes[obj]
		if n == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		deep := len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) && call.Argument(0).ToBoolean()
		c := b.cloneWithContent(n, deep)
		v := wrap(c)
		if b.onCreate != nil {
			b.onCreate(c)
		}
		return v
	})
	b.document = doc
	return b
}

// unsignedLong converts v like a WebIDL unsigned long: truncate toward
// zero, then wrap modulo 2^32 (NaN and infinities become 0).
func unsignedLong(v jswani.Value) int {
	f := v.ToFloat()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	f = math.Mod(math.Trunc(f), 4294967296)
	if f < 0 {
		f += 4294967296
	}
	return int(f)
}

// connectedTo reports whether n is in the tree rooted at root.
func connectedTo(n, root *dom.Node) bool {
	for a := n; a != nil; a = a.Parent {
		if a == root {
			return true
		}
	}
	return false
}

// shadowConnectedTo is connectedTo with a shadow-including
// ancestor walk: from a shadow root it continues at the host, so
// a node inside a connected shadow tree counts as connected
// (Issue #866).
func shadowConnectedTo(n, root *dom.Node) bool {
	for a := n; a != nil; {
		if a == root {
			return true
		}
		if a.Parent != nil {
			a = a.Parent
		} else {
			a = a.ShadowHost
		}
	}
	return false
}

// findHead returns the first head element under root in document order.
func findHead(root *dom.Node) *dom.Node {
	var found *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if found != nil {
			return
		}
		if n.Tag == "head" {
			found = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return found
}

// findBody returns the first body element under root in document order.
func findBody(root *dom.Node) *dom.Node {
	var found *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if found != nil {
			return
		}
		if n.Tag == "body" {
			found = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return found
}

// resyncDocument points doc.Body and doc.Frameset at the live tree after
// scripts have run: mutations may have removed or replaced the elements
// the parser recorded, and layout reads the document through these
// fields. A document whose body was removed gets a fresh empty one under
// the root, mirroring the parser's own guarantee that Body is never nil.
func resyncDocument(doc *dom.Document, root *dom.Node) {
	if root == nil {
		return
	}
	if b := findBody(root); b != nil {
		doc.Body = b
	} else {
		b := &dom.Node{Tag: "body", NS: nsXHTML, Attr: map[string]string{}, Parent: root}
		root.Children = append(root.Children, b)
		doc.Body = b
	}
	doc.Frameset = nil
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if doc.Frameset != nil {
			return
		}
		if n.Tag == "frameset" {
			doc.Frameset = n
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

// setAttr sets an attribute under its storage key, allocating the
// map for nodes that have none and recording the key's position
// in the attribute order.
func setAttr(n *dom.Node, name, value string) {
	n.SetAttrEntry(name, value)
}

// ensureContent returns the template contents fragment of t. The parser
// keeps a template's content as ordinary children, so the first call
// moves them into the fragment (Issue #542). Idempotent.
// encodingNameForLabel maps an encoding label (from a document's
// <meta charset>) to the encoding name document.characterSet
// reports, following the WHATWG Encoding Standard's label table
// for the common labels. An unknown label yields "" (the meta is
// ignored, as when the standard's get-an-encoding fails).
func encodingNameForLabel(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "utf-8", "utf8", "unicode-1-1-utf-8", "unicode11utf8", "unicode20utf8", "x-unicode20utf8":
		return "UTF-8"
	case "windows-1252", "latin1", "iso-8859-1", "iso8859-1", "iso88591", "iso_8859-1", "iso_8859-1:1987", "us-ascii", "ascii", "iso-ir-100", "l1", "csisolatin1":
		return "windows-1252"
	case "iso-8859-2", "latin2", "iso8859-2", "iso88592", "iso_8859-2", "iso_8859-2:1987", "l2", "csisolatin2":
		return "ISO-8859-2"
	case "shift_jis", "shift-jis", "sjis", "ms932", "mskanji", "windows-31j", "csshiftjis", "x-sjis":
		return "Shift_JIS"
	case "euc-jp", "cseucpkdfmtjapanese", "x-euc-jp":
		return "EUC-JP"
	case "iso-2022-jp", "csiso2022jp":
		return "ISO-2022-JP"
	case "utf-16le", "utf-16", "unicode", "iso-10646-ucs-2", "ucs-2", "csunicode":
		return "UTF-16LE"
	case "utf-16be", "unicodebigunmarked", "unicodefeff":
		return "UTF-16BE"
	}
	return ""
}

// isHTMLTemplate reports whether n is a template element in the
// HTML namespace. Only those get contents-fragment semantics; a
// template element in the SVG (or another) namespace is an ordinary
// element: no content property, and its children are its own
// (Issue #907, WPT svg-template).
func isHTMLTemplate(n *dom.Node) bool {
	return n.Tag == "template" && (n.NS == nsXHTML || n.NS == "")
}

func (b *docBinding) ensureContent(t *dom.Node) *dom.Node {
	if f, ok := b.contents[t]; ok {
		return f
	}
	f := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
	// The fragment has no parent, so without a recorded document
	// ownerDocOf would fall back to the main document, and inserting
	// a node of t's document into the content would adopt it into the
	// main document. Record t's document as the content's owner.
	if b != nil {
		b.createdDoc[f] = b.ownerDocOf(t)
	}
	for _, c := range t.Children {
		c.Parent = f
	}
	f.Children = t.Children
	t.Children = nil
	b.contents[t] = f
	return f
}

// migrateTemplates moves the content of every <template> under the
// given nodes (including nested ones) into its fragment.
func (b *docBinding) migrateTemplates(nodes []*dom.Node) {
	for _, x := range nodes {
		if isHTMLTemplate(x) {
			b.migrateTemplates(b.ensureContent(x).Children)
			continue
		}
		b.migrateTemplates(x.Children)
	}
}

// cloneWithContent is cloneNode plus the template contents: a deep
// clone also copies each <template>'s fragment (recursively, so nested
// templates work); a shallow clone leaves the content empty.
func (b *docBinding) cloneWithContent(n *dom.Node, deep bool) *dom.Node {
	c := cloneNode(n, deep)
	// A clonable shadow root is copied even by a shallow clone (DOM
	// clone steps, step 6; Issue #902).
	b.cloneShadowInto(n, c)
	if deep {
		b.copyContents(n, c)
	}
	return c
}

// copyContents walks the original and its deep clone in parallel and
// fills each cloned template's fragment from the original's. Shadow
// hosts among the descendants get their clonable shadow roots copied
// as well (Issue #902).
func (b *docBinding) copyContents(src, dst *dom.Node) {
	if isHTMLTemplate(src) {
		sf, df := b.ensureContent(src), b.ensureContent(dst)
		for _, ch := range sf.Children {
			cc := b.cloneWithContent(ch, true)
			cc.Parent = df
			df.Children = append(df.Children, cc)
		}
		return
	}
	for i, ch := range src.Children {
		if i < len(dst.Children) {
			b.cloneShadowInto(ch, dst.Children[i])
			b.copyContents(ch, dst.Children[i])
		}
	}
}

// cloneShadowInto gives the clone dst of a shadow host src a deep
// copy of src's shadow root when that root is clonable (Issue #902).
// Non-clonable roots, and nodes that are not hosts, are left alone.
func (b *docBinding) cloneShadowInto(src, dst *dom.Node) {
	st := b.shadow
	if st == nil || dst.ShadowRoot != nil {
		return
	}
	sr := st.roots[src]
	if sr == nil || !st.clonable[src] {
		return
	}
	root := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}, SlotAssignment: sr.SlotAssignment}
	st.roots[dst], st.hosts[root], st.modes[dst] = root, dst, st.modes[src]
	st.clonable[dst] = true
	dst.ShadowRoot, root.ShadowHost = root, dst
	for _, ch := range sr.Children {
		cc := b.cloneWithContent(ch, true)
		cc.Parent = root
		root.Children = append(root.Children, cc)
	}
	// Manual assignment (slot.assign()) is deliberately not copied
	// (Issue #956): the manually assigned nodes belong to the original
	// host's tree, and copying the references made the clone slot's
	// assignedNodes() disagree with assignedSlot, which follows
	// manualOf and still points at the original slot. Clone slots
	// start with no manual assignment.
}

// detach removes n from its parent, if any, and clears n.Parent.
// cloneNode returns a copy of n that shares no mutable state with the
// original: the attribute map and form-state overrides are copied, and
// children are cloned recursively when deep is true. The clone itself
// has no parent; cloned children point at their cloned parent.
func cloneNode(n *dom.Node, deep bool) *dom.Node {
	// ScriptStarted carries over, as the HTML "clone a script"
	// steps copy the already-started flag (Issue #907).
	c := &dom.Node{Tag: n.Tag, Text: n.Text, Line: n.Line, NS: n.NS, Prefix: n.Prefix, ScriptStarted: n.ScriptStarted}
	if n.AttrNS != nil {
		c.AttrNS = make(map[string]dom.AttrNSInfo, len(n.AttrNS))
		for k, v := range n.AttrNS {
			c.AttrNS[k] = v
		}
	}
	if n.Attr != nil {
		c.Attr = make(map[string]string, len(n.Attr))
		for k, v := range n.Attr {
			c.Attr[k] = v
		}
	}
	c.AttrOrder = append(c.AttrOrder, n.AttrOrder...)
	if n.FormValue != nil {
		v := *n.FormValue
		c.FormValue = &v
	}
	if n.FormSelected != nil {
		v := *n.FormSelected
		c.FormSelected = &v
	}
	if n.FormChecked != nil {
		v := *n.FormChecked
		c.FormChecked = &v
	}
	if deep {
		for _, ch := range n.Children {
			cc := cloneNode(ch, true)
			cc.Parent = c
			c.Children = append(c.Children, cc)
		}
	}
	return c
}

// preRemoveChildren runs the NodeIterator pre-remove steps for
// each child of n, in tree order, detaching each child as it goes,
// so the steps for a later child observe the earlier removals —
// exactly as sequential remove steps would. The bulk
// child-replacement paths (innerHTML, textContent, replaceChildren)
// clear children in one go in their Go helpers; they call this
// first so live iterators still retarget (Issue #860). With no
// preRemove hook set it is just the sequential detach itself. Like
// detachMode, it keeps each removed child's node document.
func (b *docBinding) preRemoveChildren(n *dom.Node) {
	for len(n.Children) > 0 {
		c := n.Children[0]
		if b != nil && b.preRemove != nil {
			b.preRemove(c)
		}
		if b != nil && b.rangeRemove != nil {
			b.rangeRemove(c)
		}
		var owner *jswani.Object
		if b != nil {
			owner = b.ownerDocOf(c)
		}
		n.Children = n.Children[1:]
		c.Parent = nil
		if b != nil && b.ownerDocOf(c) != owner {
			b.createdDoc[c] = owner
		}
	}
}

// detach removes n from its parent, running the range and
// NodeIterator pre-remove steps while n is still attached. The
// removal is reported through b as a childList mutation on the
// old parent, with the siblings n had just before it.
func detach(b *docBinding, n *dom.Node) {
	detachMode(b, n, true)
}

// detachMode is detach; with emit=false the removal still runs
// every pre-remove step (live ranges and NodeIterators retarget,
// transient observer registrations are added) but queues no
// childList record — the spec's remove with suppressObservers set,
// used inside replace / replace-all where a single combined
// record covers the operation (Issue #866).
func detachMode(b *docBinding, n *dom.Node, emit bool) {
	// Range pre-remove steps run first, while the node is still
	// attached — for a document-level child its parentNode and
	// index stop resolving once it leaves the document's list
	// below (Issue #866).
	if b != nil && b.rangeRemove != nil {
		b.rangeRemove(n)
	}
	// A node held in a document's child list leaves that list when
	// it is detached or moved into the tree (Issue #862).
	if b != nil {
		b.removeDocChildMode(n, emit)
	}
	p := n.Parent
	if p == nil {
		return
	}
	// NodeIterator pre-remove steps run while n is still attached,
	// so they can see its parent and siblings (Issue #860).
	if b != nil && b.preRemove != nil {
		b.preRemove(n)
	}
	// Removal keeps the node document: ownerDocOf derives it from
	// the tree while n is attached, so it is pinned in createdDoc
	// when the detached n would otherwise resolve to another one
	// (adopt reads it as the old document, Issue #980).
	var owner *jswani.Object
	if b != nil {
		owner = b.ownerDocOf(n)
	}
	var prevSib, nextSib *dom.Node
	for i, c := range p.Children {
		if c == n {
			if i > 0 {
				prevSib = p.Children[i-1]
			}
			if i+1 < len(p.Children) {
				nextSib = p.Children[i+1]
			}
			p.Children = append(p.Children[:i:i], p.Children[i+1:]...)
			break
		}
	}
	n.Parent = nil
	if b != nil && b.ownerDocOf(n) != owner {
		b.createdDoc[n] = owner
	}
	if emit {
		b.childListMutating(p, nil, []*dom.Node{n}, prevSib, nextSib)
	}
	if b != nil {
		b.syncChildList(p)
	}
}

// normalizeTree implements Node.normalize below n: empty text
// nodes are dropped and runs of adjacent plain text nodes merge
// into the first (CDATA sections and comments are left alone).
// Shared by the node wrappers and the document objects.
//
// Children are processed left to right as the DOM normalize steps
// do (Issue #902): an empty text node is removed with the ordinary
// remove steps (never merged, so a range point before a trailing
// empty node stays on the parent), and a non-empty one merges into
// its preceding sibling only when that sibling is plain text.
func (b *docBinding) normalizeTree(n *dom.Node) {
	isPlain := func(x *dom.Node) bool { return x.IsText() && !x.CDATA }
	var normalize func(x *dom.Node)
	normalize = func(x *dom.Node) {
		for i := 0; i < len(x.Children); {
			c := x.Children[i]
			if !isPlain(c) {
				normalize(c)
				i++
				continue
			}
			if c.Text == "" {
				detach(b, c)
				continue
			}
			if i > 0 && isPlain(x.Children[i-1]) {
				prev := x.Children[i-1]
				// The normalize merge steps read the survivor's
				// length before the data is appended (Issue #866);
				// the detach afterwards applies the remove steps.
				if b.rangeMerge != nil {
					b.rangeMerge(prev, c)
				}
				b.setCharacterDataMutating(prev, prev.Text+c.Text)
				detach(b, c)
				// The next child shifts into index i and is checked
				// against the same survivor.
				continue
			}
			i++
		}
	}
	normalize(n)
}

// textContent concatenates the text of n's descendants (the data of a text node).
func textContent(n *dom.Node) string {
	if n.IsText() || n.Tag == commentTag || n.Tag == piTag {
		return n.Text
	}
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

// isElementNode reports whether n is an element (nodeType 1): not a text,
// comment or document-fragment node.
func isElementNode(n *dom.Node) bool {
	return n != nil && !n.IsText() && n.Tag != commentTag && n.Tag != fragmentTag && n.Tag != piTag && n.Tag != doctypeTag
}
