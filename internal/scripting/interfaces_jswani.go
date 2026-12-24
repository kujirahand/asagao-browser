//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// interfaceSet holds the DOM interface constructors (Node, Element,
// HTMLElement, HTMLScriptElement, ...) exposed as globals, and the
// prototype object each node wrapper should carry so that
// `el instanceof HTMLScriptElement` and friends work. The
// constructors themselves throw, as in browsers ("Illegal
// constructor"); they exist for identity checks, not for calling.
type interfaceSet struct {
	byTag            map[string]*jswani.Object // tag name -> prototype
	eventTarget      *jswani.Object            // EventTarget.prototype
	node             *jswani.Object            // Node.prototype (also text nodes)
	documentFragment *jswani.Object            // DocumentFragment.prototype
	shadowRoot       *jswani.Object            // ShadowRoot.prototype
	text             *jswani.Object            // Text.prototype
	cdataSection     *jswani.Object            // CDATASection.prototype
	processingInstr  *jswani.Object            // ProcessingInstruction.prototype
	comment          *jswani.Object            // Comment.prototype
	documentType     *jswani.Object            // DocumentType.prototype
	element          *jswani.Object            // Element.prototype
	htmlElem         *jswani.Object            // HTMLElement.prototype (fallback)
	htmlUnknown      *jswani.Object            // HTMLUnknownElement.prototype
	svgElem          *jswani.Object            // SVGElement.prototype (fallback for SVG tags)
	mathElem         *jswani.Object            // MathMLElement.prototype (fallback for MathML tags)
	document         *jswani.Object            // HTMLDocument.prototype
	documentBase     *jswani.Object            // Document.prototype
	xmlDocument      *jswani.Object            // XMLDocument.prototype
	nodeList         *jswani.Object            // NodeList.prototype (array-backed)
	htmlCollection   *jswani.Object            // HTMLCollection.prototype (array-backed)
	htmlFormControls *jswani.Object            // HTMLFormControlsCollection.prototype
	attr             *jswani.Object            // Attr.prototype
	namedNodeMap     *jswani.Object            // NamedNodeMap.prototype
	// nnmTargets resolves a NamedNodeMap object (the `this` of the
	// shared prototype methods) to the element it reflects.
	nnmTargets map[*jswani.Object]*nnmTarget
	// collTargets resolves an HTMLCollection proxy (or its target)
	// to the live element list it reflects, for the shared
	// HTMLCollection.prototype methods (Issue #866).
	collTargets map[*jswani.Object]*collTarget
	// setEventTargetHook installs what `new EventTarget()` (and
	// super() of a subclass) returns.
	setEventTargetHook func(h func(newTarget jswani.Value) jswani.Value)
	// setDocumentFragmentHook installs what `new DocumentFragment()`
	// returns.
	setDocumentFragmentHook func(h func(newTarget jswani.Value) jswani.Value)
	// setTextHook and setCommentHook install what `new Text(data)` and
	// `new Comment(data)` return; the hooks receive the constructor
	// arguments.
	setTextHook    func(h func(newTarget jswani.Value, args []jswani.Value) jswani.Value)
	setCommentHook func(h func(newTarget jswani.Value, args []jswani.Value) jswani.Value)
	// setDocumentHook installs what `new Document()` returns (a
	// detached XML document, Issue #862).
	setDocumentHook func(h func(newTarget jswani.Value) jswani.Value)
	// setHTMLElementHook installs what `new HTMLElement()` (via
	// super() of a custom element class) returns.
	setHTMLElementHook func(h func(newTarget jswani.Value) jswani.Value)
}

// tagInterfaces maps tag names to their DOM interface names. Tags
// sharing an interface (h1-h6, q/blockquote) share one constructor.
var tagInterfaces = map[string]string{
	"a": "HTMLAnchorElement", "img": "HTMLImageElement",
	"input": "HTMLInputElement", "button": "HTMLButtonElement",
	"select": "HTMLSelectElement", "textarea": "HTMLTextAreaElement",
	"form": "HTMLFormElement", "body": "HTMLBodyElement",
	"head": "HTMLHeadElement", "html": "HTMLHtmlElement",
	"div": "HTMLDivElement", "span": "HTMLSpanElement",
	"p": "HTMLParagraphElement", "ul": "HTMLUListElement",
	"ol": "HTMLOListElement", "li": "HTMLLIElement",
	"table": "HTMLTableElement", "tr": "HTMLTableRowElement",
	"td": "HTMLTableCellElement", "th": "HTMLTableCellElement",
	"thead": "HTMLTableSectionElement", "tbody": "HTMLTableSectionElement",
	"tfoot": "HTMLTableSectionElement", "caption": "HTMLTableCaptionElement",
	"link": "HTMLLinkElement", "meta": "HTMLMetaElement",
	"title": "HTMLTitleElement", "label": "HTMLLabelElement",
	"option": "HTMLOptionElement", "iframe": "HTMLIFrameElement",
	"br": "HTMLBRElement", "hr": "HTMLHRElement",
	"h1": "HTMLHeadingElement", "h2": "HTMLHeadingElement",
	"h3": "HTMLHeadingElement", "h4": "HTMLHeadingElement",
	"h5": "HTMLHeadingElement", "h6": "HTMLHeadingElement",
	"script": "HTMLScriptElement", "style": "HTMLStyleElement",
	"canvas": "HTMLCanvasElement", "video": "HTMLVideoElement",
	"audio": "HTMLAudioElement", "source": "HTMLSourceElement",
	"pre": "HTMLPreElement", "blockquote": "HTMLQuoteElement",
	"q": "HTMLQuoteElement", "dl": "HTMLDListElement",
	"fieldset": "HTMLFieldSetElement", "legend": "HTMLLegendElement",
	"details": "HTMLDetailsElement", "dialog": "HTMLDialogElement",
	"template": "HTMLTemplateElement", "picture": "HTMLPictureElement",
	"main": "HTMLMainElement", "area": "HTMLAreaElement",
	"base": "HTMLBaseElement", "col": "HTMLTableColElement",
	"colgroup": "HTMLTableColElement", "data": "HTMLDataElement",
	"datalist": "HTMLDataListElement", "del": "HTMLModElement",
	"ins": "HTMLModElement", "embed": "HTMLEmbedElement",
	"map": "HTMLMapElement", "menu": "HTMLMenuElement",
	"meter": "HTMLMeterElement", "object": "HTMLObjectElement",
	"optgroup": "HTMLOptGroupElement", "output": "HTMLOutputElement",
	"progress": "HTMLProgressElement", "slot": "HTMLSlotElement",
	"time": "HTMLTimeElement", "track": "HTMLTrackElement",
	"dir": "HTMLDirectoryElement", "font": "HTMLFontElement",
	"frame": "HTMLFrameElement", "param": "HTMLParamElement",
	// The body/frameset WindowEventHandlers forwarding the WPT
	// Body-FrameSet-Event-Handlers file needs is implemented in
	// session_jswani.go, so the constructor can exist (Issue #881).
	"frameset": "HTMLFrameSetElement",
	"listing":  "HTMLPreElement", "xmp": "HTMLPreElement",
	"applet": "HTMLAppletElement", "marquee": "HTMLMarqueeElement",
	"basefont": "HTMLBaseFontElement",
	// SVG elements (Issue #702): tag names are the HTML parser's
	// adjusted names, camelCase included. dom.Node carries no
	// namespace, so interfaces are chosen by tag name alone — the
	// limitation the HTML interfaces have always had — and tags that
	// collide with HTML elements (a, title, script, style, font,
	// image) stay with their HTML interfaces even inside <svg>.
	// Without a global SVGElement, Vue's mount helper
	// (`el instanceof SVGElement`) throws a ReferenceError, and
	// MediaWiki's search app wipes the search box and never renders.
	"svg": "SVGElement", "path": "SVGElement",
	"circle": "SVGElement", "ellipse": "SVGElement",
	"line": "SVGElement", "polygon": "SVGElement",
	"polyline": "SVGElement", "rect": "SVGElement",
	"g": "SVGElement", "defs": "SVGElement",
	"use": "SVGElement", "symbol": "SVGElement",
	"tspan": "SVGElement", "clipPath": "SVGElement",
	"mask": "SVGElement", "linearGradient": "SVGElement",
	"radialGradient": "SVGElement", "stop": "SVGElement",
	"filter": "SVGElement", "foreignObject": "SVGElement",
	"desc": "SVGElement", "switch": "SVGElement",
	"view": "SVGElement", "text": "SVGElement",
	"textPath": "SVGElement", "pattern": "SVGElement",
	"marker": "SVGElement", "animate": "SVGElement",
	"animateMotion": "SVGElement", "animateTransform": "SVGElement",
	"mpath": "SVGElement", "set": "SVGElement",
	"metadata": "SVGElement", "feBlend": "SVGElement",
	"feColorMatrix": "SVGElement", "feComponentTransfer": "SVGElement",
	"feComposite": "SVGElement", "feConvolveMatrix": "SVGElement",
	"feDiffuseLighting": "SVGElement", "feDisplacementMap": "SVGElement",
	"feDistantLight": "SVGElement", "feDropShadow": "SVGElement",
	"feFlood": "SVGElement", "feFuncA": "SVGElement",
	"feFuncB": "SVGElement", "feFuncG": "SVGElement",
	"feFuncR": "SVGElement", "feGaussianBlur": "SVGElement",
	"feImage": "SVGElement", "feMerge": "SVGElement",
	"feMergeNode": "SVGElement", "feMorphology": "SVGElement",
	"feOffset": "SVGElement", "fePointLight": "SVGElement",
	"feSpecularLighting": "SVGElement", "feSpotLight": "SVGElement",
	"feTile": "SVGElement", "feTurbulence": "SVGElement",
	"altGlyph": "SVGElement", "altGlyphDef": "SVGElement",
	"altGlyphItem": "SVGElement", "glyphRef": "SVGElement",
	"missing-glyph": "SVGElement", "glyph": "SVGElement",
	"hkern": "SVGElement", "vkern": "SVGElement",
	"font-face": "SVGElement", "font-face-src": "SVGElement",
	"font-face-uri": "SVGElement", "font-face-format": "SVGElement",
	"font-face-name": "SVGElement", "definition-src": "SVGElement",
	"cursor": "SVGElement", "discard": "SVGElement",
	"hatch": "SVGElement", "hatchpath": "SVGElement",
	"solidColor": "SVGElement", "mesh": "SVGElement",
	"meshpatch": "SVGElement", "meshrow": "SVGElement",
	// MathML elements, for the same reason (Vue checks
	// `typeof MathMLElement === "function" && el instanceof
	// MathMLElement` when mounting).
	"math": "MathMLElement", "mi": "MathMLElement",
	"mo": "MathMLElement", "mn": "MathMLElement",
	"ms": "MathMLElement", "mtext": "MathMLElement",
	"mrow": "MathMLElement", "mfrac": "MathMLElement",
	"msqrt": "MathMLElement", "mroot": "MathMLElement",
	"msub": "MathMLElement", "msup": "MathMLElement",
	"msubsup": "MathMLElement", "munder": "MathMLElement",
	"mover": "MathMLElement", "munderover": "MathMLElement",
	"mtable": "MathMLElement", "mtr": "MathMLElement",
	"mtd": "MathMLElement", "mspace": "MathMLElement",
	"mpadded": "MathMLElement", "mphantom": "MathMLElement",
	"menclose": "MathMLElement", "merror": "MathMLElement",
	"mstyle": "MathMLElement", "maction": "MathMLElement",
	"semantics": "MathMLElement", "annotation": "MathMLElement",
	"annotation-xml": "MathMLElement", "mmultiscripts": "MathMLElement",
	"mprescripts": "MathMLElement", "mfenced": "MathMLElement",
	"mglyph": "MathMLElement", "mlabeledtr": "MathMLElement",
	"mstack": "MathMLElement", "msrow": "MathMLElement",
	"mscarry": "MathMLElement", "mscarries": "MathMLElement",
	"msline": "MathMLElement", "mlongdiv": "MathMLElement",
}

// plainHTMLElements are the HTML element names whose interface is
// plain HTMLElement (the HTML Standard's element index): they are
// known elements, so they are not HTMLUnknownElement, but they
// have no dedicated interface either.
var plainHTMLElements = map[string]bool{
	"abbr": true, "address": true, "article": true, "aside": true,
	"b": true, "bdi": true, "bdo": true, "cite": true, "code": true,
	"dd": true, "dfn": true, "dt": true, "em": true,
	"figcaption": true, "figure": true, "footer": true,
	"header": true, "hgroup": true, "i": true, "kbd": true,
	"mark": true, "nav": true, "noscript": true, "rp": true,
	"rt": true, "ruby": true, "s": true, "samp": true,
	"search": true, "section": true, "small": true, "strong": true,
	"sub": true, "sup": true, "u": true, "var": true, "wbr": true,
	// Obsolete elements the HTML Standard still lists with the
	// HTMLElement interface.
	"acronym": true, "big": true, "center": true, "noframes": true,
	"plaintext": true, "strike": true, "tt": true,
}

// nnmTarget is the element one NamedNodeMap object reflects; the
// NamedNodeMap.prototype methods are shared by every map of the
// runtime, so they find their element through this registry.
type nnmTarget struct {
	b *docBinding
	n *dom.Node
}

// collTarget is the live element list one HTMLCollection object
// reflects. lister re-runs the query on every access, which is what
// makes the collection live; wrap turns a node into its JS wrapper.
type collTarget struct {
	lister func() []*dom.Node
	wrap   func(*dom.Node) jswani.Value
}

// named returns the element a supported property name resolves to:
// the first element whose id matches (in any namespace), else the
// first HTML-namespace element whose name attribute matches, else
// nil. The empty name matches nothing.
func (t *collTarget) named(name string) *dom.Node {
	if name == "" {
		return nil
	}
	els := t.lister()
	for _, n := range els {
		if n.Attr["id"] == name {
			return n
		}
	}
	for _, n := range els {
		if n.NS == nsXHTML {
			if v, ok := n.Attr["name"]; ok && v == name {
				return n
			}
		}
	}
	return nil
}

// supportedNames lists the collection's supported property names in
// tree order (an element's id before its name), duplicates removed.
func (t *collTarget) supportedNames() []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, n := range t.lister() {
		add(n.Attr["id"])
		if n.NS == nsXHTML {
			add(n.Attr["name"])
		}
	}
	return out
}

// mustObject returns v as an object and panics when it is not one. It is
// the explicit form of the single-value v.(*jswani.Object) assertion, for
// places where v is known to be an object.
func mustObject(v jswani.Value) *jswani.Object {
	obj, ok := v.AsObject()
	if !ok {
		panic("scripting: expected a jswani object, got " + v.String())
	}
	return obj
}

func installInterfaces(vm *jswani.Runtime) *interfaceSet {
	// mk creates one interface constructor as a real JS function (so
	// instanceof works) whose prototype chains to parent.
	mk := func(name string, parent *jswani.Object) *jswani.Object {
		v, err := vm.RunString("(function " + name + "() { throw new TypeError('Illegal constructor'); })")
		if err != nil {
			panic(err)
		}
		ctor := mustObject(v)
		proto := mustObject(ctor.Get("prototype"))
		if parent != nil {
			proto.SetPrototype(parent)
		}
		proto.Set("constructor", ctor)
		// Object.prototype.toString must name the interface ("[object
		// HTMLDivElement]"): libraries classify elements by that string
		// (Issue #569). Same definition style as the other API groups.
		proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue(name),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		vm.Set(name, ctor)
		return proto
	}
	// mkHookedArgs replaces the Illegal-constructor function of name with
	// a constructible wrapper that delegates to a Go hook, which also
	// receives the constructor arguments (used for Text and Comment).
	// Without a hook, or when called without new, it throws TypeError
	// like mk.
	mkHookedArgs := func(name string, proto *jswani.Object) func(h func(newTarget jswani.Value, args []jswani.Value) jswani.Value) {
		v, err := vm.RunString(`(function() {
			var hook;
			function ` + name + `() {
				if (!hook || !new.target) throw new TypeError('Illegal constructor');
				return hook(new.target, ...arguments);
			}
			return [` + name + `, function(h) { hook = h; }];
		})()`)
		if err != nil {
			panic(err)
		}
		pair := mustObject(v)
		ctorObj := mustObject(pair.Get("0"))
		setter, _ := jswani.AssertFunction(pair.Get("1"))
		ctorObj.Set("prototype", proto)
		proto.Set("constructor", ctorObj)
		vm.Set(name, ctorObj)
		return func(h func(newTarget jswani.Value, args []jswani.Value) jswani.Value) {
			_, _ = setter(jswani.Undefined(), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				var args []jswani.Value
				if len(call.Arguments) > 1 {
					args = call.Arguments[1:]
				}
				return h(call.Argument(0), args)
			}))
		}
	}
	// mkHooked is mkHookedArgs for hooks that only need newTarget (used
	// for EventTarget, DocumentFragment, Document and HTMLElement).
	mkHooked := func(name string, proto *jswani.Object) func(h func(newTarget jswani.Value) jswani.Value) {
		setArgs := mkHookedArgs(name, proto)
		return func(h func(newTarget jswani.Value) jswani.Value) {
			setArgs(func(newTarget jswani.Value, _ []jswani.Value) jswani.Value { return h(newTarget) })
		}
	}
	set := &interfaceSet{byTag: map[string]*jswani.Object{}}
	set.eventTarget = mk("EventTarget", nil)
	set.setEventTargetHook = mkHooked("EventTarget", set.eventTarget)
	set.node = mk("Node", set.eventTarget)
	// The WebIDL constants of Node are exposed on both the constructor
	// and its prototype (Node.ELEMENT_NODE, node.DOCUMENT_POSITION_*).
	if nodeCtor, ok := set.node.Get("constructor").AsObject(); ok {
		for _, c := range []struct {
			name  string
			value int
		}{
			{"ELEMENT_NODE", 1}, {"ATTRIBUTE_NODE", 2}, {"TEXT_NODE", 3},
			{"CDATA_SECTION_NODE", 4}, {"ENTITY_REFERENCE_NODE", 5},
			{"ENTITY_NODE", 6}, {"PROCESSING_INSTRUCTION_NODE", 7},
			{"COMMENT_NODE", 8}, {"DOCUMENT_NODE", 9},
			{"DOCUMENT_TYPE_NODE", 10}, {"DOCUMENT_FRAGMENT_NODE", 11},
			{"NOTATION_NODE", 12},
			{"DOCUMENT_POSITION_DISCONNECTED", 1},
			{"DOCUMENT_POSITION_PRECEDING", 2},
			{"DOCUMENT_POSITION_FOLLOWING", 4},
			{"DOCUMENT_POSITION_CONTAINS", 8},
			{"DOCUMENT_POSITION_CONTAINED_BY", 16},
			{"DOCUMENT_POSITION_IMPLEMENTATION_SPECIFIC", 32},
		} {
			for _, target := range []*jswani.Object{nodeCtor, set.node} {
				_ = target.DefineDataProperty(c.name, vm.ToValue(c.value),
					jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
			}
		}
	}
	set.documentFragment = mk("DocumentFragment", set.node)
	set.setDocumentFragmentHook = mkHooked("DocumentFragment", set.documentFragment)
	// ShadowRoot (Issue #954): a real interface global whose
	// prototype chains to DocumentFragment.prototype, so shadow
	// roots answer instanceof ShadowRoot (and DocumentFragment).
	set.shadowRoot = mk("ShadowRoot", set.documentFragment)
	charData := mk("CharacterData", set.node)
	set.text = mk("Text", charData)
	set.setTextHook = mkHookedArgs("Text", set.text)
	set.cdataSection = mk("CDATASection", set.text)
	set.comment = mk("Comment", charData)
	set.setCommentHook = mkHookedArgs("Comment", set.comment)
	set.documentType = mk("DocumentType", set.node)
	set.processingInstr = mk("ProcessingInstruction", charData)
	set.element = mk("Element", set.node)
	set.htmlElem = mk("HTMLElement", set.element)
	set.htmlUnknown = mk("HTMLUnknownElement", set.htmlElem)
	// HTMLElement is constructible only for custom elements (Issue
	// #462): `class X extends HTMLElement` reaches it through super().
	// The hook, installed by installCustomElements, returns the element
	// object under construction; without a hook, or when called without
	// new, it throws like the other interface constructors.
	set.setHTMLElementHook = mkHooked("HTMLElement", set.htmlElem)
	docProto := mk("Document", set.node)
	set.documentBase = docProto
	set.document = mk("HTMLDocument", docProto)
	set.xmlDocument = mk("XMLDocument", docProto)
	// Document is constructible (Issue #862): `new Document()` makes
	// a detached XML document through the hook installed by
	// installDocument, like DocumentFragment above.
	set.setDocumentHook = mkHooked("Document", docProto)
	// NodeList is array-backed (see wrapColl), so its prototype
	// chains to Array.prototype, not Node.prototype.
	arrayProto := mustObject(mustObject(vm.GlobalObject().Get("Array")).Get("prototype"))
	set.nodeList = mk("NodeList", nil)
	set.nodeList.SetPrototype(arrayProto)
	set.htmlCollection = mk("HTMLCollection", nil)
	// HTMLCollection.prototype chains to Object.prototype (Issue
	// #905): HTMLCollection has no iterable declaration, so values /
	// entries / forEach must not exist on it, but as an interface
	// with an indexed property getter it still carries an own
	// [Symbol.iterator] that is %Array.prototype.values%.
	_ = set.htmlCollection.DefineDataPropertySymbol(jswani.SymIterator,
		arrayProto.Get("values"), jswani.FLAG_TRUE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// HTMLCollection (Issue #866, final phase): collections are
	// live proxies (see wrapLiveColl in dom_jswani.go), so length
	// and the item methods live on the prototype — never own
	// properties of a collection, so an element named "length" or
	// "item" cannot shadow them, and a script expando can. The
	// methods resolve their element list through collTargets by
	// `this`, like NamedNodeMap above.
	set.collTargets = map[*jswani.Object]*collTarget{}
	collTargetOf := func(call jswani.FunctionCall) *collTarget {
		if o, ok := call.This.AsObject(); ok {
			return set.collTargets[o]
		}
		return nil
	}
	collMethod := func(name string, f func(t *collTarget, call jswani.FunctionCall) jswani.Value) {
		_ = set.htmlCollection.DefineDataProperty(name, vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			t := collTargetOf(call)
			if t == nil {
				panic(vm.NewTypeError("Failed to execute '" + name + "' on 'HTMLCollection': the object is not an HTMLCollection."))
			}
			return f(t, call)
		}), jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	}
	_ = set.htmlCollection.DefineAccessorProperty("length", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		if t := collTargetOf(call); t != nil {
			return vm.ToValue(len(t.lister()))
		}
		// Brand check, like the item methods (Issue #905).
		panic(vm.NewTypeError("Failed to execute 'length' on 'HTMLCollection': the object is not an HTMLCollection."))
	}), jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	collMethod("item", func(t *collTarget, call jswani.FunctionCall) jswani.Value {
		els := t.lister()
		// WebIDL unsigned long conversion (Issue #905).
		idx := unsignedLong(call.Argument(0))
		if idx >= len(els) {
			return jswani.Null()
		}
		return t.wrap(els[idx])
	})
	collMethod("namedItem", func(t *collTarget, call jswani.FunctionCall) jswani.Value {
		if n := t.named(call.Argument(0).String()); n != nil {
			return t.wrap(n)
		}
		return jswani.Null()
	})
	// HTMLFormControlsCollection (form.elements) refines
	// HTMLCollection; its instances are built by wrapLiveColl and
	// re-prototyped by the form code.
	set.htmlFormControls = mk("HTMLFormControlsCollection", set.htmlCollection)
	// Attr is a Node (Issue #866): its prototype chains to
	// Node.prototype, so attribute objects answer instanceof Attr
	// and instanceof Node.
	set.attr = mk("Attr", set.node)
	// NamedNodeMap (Issue #866): one persistent object per element,
	// with length and the item methods on the prototype — never own
	// properties of the map, so an attribute named "length" or
	// "item" cannot shadow them. The methods resolve their element
	// through nnmTargets by `this`.
	set.namedNodeMap = mk("NamedNodeMap", nil)
	set.nnmTargets = map[*jswani.Object]*nnmTarget{}
	nnmTargetOf := func(call jswani.FunctionCall) *nnmTarget {
		if o, ok := call.This.AsObject(); ok {
			return set.nnmTargets[o]
		}
		return nil
	}
	nnmMethod := func(name string, f func(t *nnmTarget, call jswani.FunctionCall) jswani.Value) {
		_ = set.namedNodeMap.DefineDataProperty(name, vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			t := nnmTargetOf(call)
			if t == nil {
				panic(vm.NewTypeError("Failed to execute '" + name + "' on 'NamedNodeMap': the object is not a NamedNodeMap."))
			}
			return f(t, call)
		}), jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	}
	_ = set.namedNodeMap.DefineAccessorProperty("length", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		if t := nnmTargetOf(call); t != nil {
			return vm.ToValue(len(t.n.Attr))
		}
		return vm.ToValue(0)
	}), jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	nnmMethod("item", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return t.b.nnmItem(t.n, call.Argument(0))
	})
	nnmMethod("getNamedItem", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return t.b.nnmGetNamedItem(t.n, call.Argument(0).String())
	})
	nnmMethod("getNamedItemNS", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return t.b.nnmGetNamedItemNS(t.n, nsArg(call.Argument(0)), call.Argument(1).String())
	})
	nnmMethod("setNamedItem", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return t.b.setAttrNodeOn(t.n, call.Argument(0), false)
	})
	nnmMethod("setNamedItemNS", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return t.b.setAttrNodeOn(t.n, call.Argument(0), true)
	})
	nnmMethod("removeNamedItem", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return t.b.nnmRemoveNamedItem(t.n, call.Argument(0).String())
	})
	nnmMethod("removeNamedItemNS", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return t.b.nnmRemoveNamedItemNS(t.n, nsArg(call.Argument(0)), call.Argument(1).String())
	})
	// NamedNodeMap is a value iterable of its Attr objects. Its
	// [Symbol.iterator] is the same function object as values.
	nnmValues := vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		t := nnmTargetOf(call)
		if t == nil {
			panic(vm.NewTypeError("Failed to execute 'values' on 'NamedNodeMap': the object is not a NamedNodeMap."))
		}
		return newLiveIterator(vm, func() []jswani.Value {
			entries := t.n.AttrEntries()
			out := make([]jswani.Value, len(entries))
			for i, e := range entries {
				out[i] = t.b.makeAttr(t.n, e.Key).Val()
			}
			return out
		}).Val()
	})
	_ = set.namedNodeMap.DefineDataProperty("values", nnmValues, jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	_ = set.namedNodeMap.SetSymbol(jswani.SymIterator, nnmValues)
	nnmMethod("keys", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return newLiveIterator(vm, func() []jswani.Value {
			entries := t.n.AttrEntries()
			out := make([]jswani.Value, len(entries))
			for i := range entries {
				out[i] = vm.ToValue(i)
			}
			return out
		}).Val()
	})
	nnmMethod("entries", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		return newLiveIterator(vm, func() []jswani.Value {
			entries := t.n.AttrEntries()
			out := make([]jswani.Value, len(entries))
			for i, e := range entries {
				out[i] = vm.NewArray(i, t.b.makeAttr(t.n, e.Key)).Val()
			}
			return out
		}).Val()
	})
	nnmMethod("forEach", func(t *nnmTarget, call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("Failed to execute 'forEach' on 'NamedNodeMap': parameter 1 is not of type 'Function'."))
		}
		thisArg := call.Argument(1)
		for i, e := range t.n.AttrEntries() {
			if _, err := fn(thisArg, t.b.makeAttr(t.n, e.Key).Val(), vm.ToValue(i), call.This); err != nil {
				panic(err)
			}
		}
		return jswani.Undefined()
	})
	seen := map[string]*jswani.Object{}
	for tag, name := range tagInterfaces {
		proto, ok := seen[name]
		if !ok {
			// SVGElement and MathMLElement chain to Element, not
			// HTMLElement: an <svg> or <math> element is not an
			// HTMLElement in browsers, and instanceof checks
			// (e.g. Vue's mount helper) rely on that (Issue #702).
			parent := set.htmlElem
			if name == "SVGElement" || name == "MathMLElement" {
				parent = set.element
			}
			proto = mk(name, parent)
			seen[name] = proto
		}
		set.byTag[tag] = proto
	}
	set.svgElem = seen["SVGElement"]
	set.mathElem = seen["MathMLElement"]
	// Element.prototype[Symbol.unscopables] reports the
	// ChildNode / ParentNode methods as unscopable, as WebIDL
	// prescribes for them (Issue #866).
	unscopables := vm.NewObject()
	for _, name := range []string{"before", "after", "replaceWith", "remove", "append", "prepend", "replaceChildren"} {
		_ = unscopables.Set(name, true)
	}
	_ = set.element.SetSymbol(jswani.SymUnscopables, unscopables.Val())
	return set
}

// protoFor returns the prototype a wrapper for n should carry.
func (s *interfaceSet) protoFor(n *dom.Node) *jswani.Object {
	if n.Tag == fragmentTag {
		// A fragment that is a shadow root (its ShadowHost is set
		// by every creation path before wrapping) carries the
		// ShadowRoot prototype (Issue #954).
		if n.ShadowHost != nil {
			return s.shadowRoot
		}
		return s.documentFragment
	}
	if n.IsCDATA() {
		return s.cdataSection
	}
	if n.IsText() {
		return s.text
	}
	if n.IsComment() {
		return s.comment
	}
	if n.Tag == piTag {
		return s.processingInstr
	}
	if n.Tag == doctypeTag {
		return s.documentType
	}
	// The interface is chosen by namespace and local name: a
	// createElementNS element with qualified name "foo:div" in the
	// HTML namespace is an HTMLDivElement, while the same local
	// name in another namespace is a plain Element (Issue #866).
	local := n.Tag
	if n.Prefix != "" {
		local = n.Tag[len(n.Prefix)+1:]
	}
	switch n.NS {
	case nsXHTML:
		if p, ok := s.byTag[local]; ok {
			return p
		}
		// Known elements without a dedicated interface, and
		// valid custom element names (even before upgrade), are
		// plain HTMLElement; any other name is an
		// HTMLUnknownElement.
		if plainHTMLElements[local] || strings.Contains(local, "-") {
			return s.htmlElem
		}
		return s.htmlUnknown
	case nsSVG:
		if p, ok := s.byTag[local]; ok {
			return p
		}
		if s.svgElem != nil {
			return s.svgElem
		}
	case nsMathML:
		if p, ok := s.byTag[local]; ok {
			return p
		}
		if s.mathElem != nil {
			return s.mathElem
		}
	}
	if n.Tag != "" {
		return s.element
	}
	return s.node
}
