//go:build asagao_js

package scripting

import (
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
	text             *jswani.Object            // Text.prototype
	cdataSection     *jswani.Object            // CDATASection.prototype
	processingInstr  *jswani.Object            // ProcessingInstruction.prototype
	comment          *jswani.Object            // Comment.prototype
	documentType     *jswani.Object            // DocumentType.prototype
	element          *jswani.Object            // Element.prototype
	htmlElem         *jswani.Object            // HTMLElement.prototype (fallback)
	document         *jswani.Object            // HTMLDocument.prototype
	documentBase     *jswani.Object            // Document.prototype
	// setEventTargetHook installs what `new EventTarget()` (and
	// super() of a subclass) returns.
	setEventTargetHook func(h func(newTarget jswani.Value) jswani.Value)
	// setDocumentFragmentHook installs what `new DocumentFragment()`
	// returns.
	setDocumentFragmentHook func(h func(newTarget jswani.Value) jswani.Value)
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
	// mkHooked replaces the Illegal-constructor function of name with a
	// constructible wrapper that delegates to a Go hook (used for
	// EventTarget, DocumentFragment, and HTMLElement). Without a hook,
	// or when called without new, it throws TypeError like mk.
	mkHooked := func(name string, proto *jswani.Object) func(h func(newTarget jswani.Value) jswani.Value) {
		v, err := vm.RunString(`(function() {
			var hook;
			function ` + name + `() {
				if (!hook || !new.target) throw new TypeError('Illegal constructor');
				return hook(new.target);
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
		return func(h func(newTarget jswani.Value) jswani.Value) {
			_, _ = setter(jswani.Undefined(), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				return h(call.Argument(0))
			}))
		}
	}
	set := &interfaceSet{byTag: map[string]*jswani.Object{}}
	set.eventTarget = mk("EventTarget", nil)
	set.setEventTargetHook = mkHooked("EventTarget", set.eventTarget)
	set.node = mk("Node", set.eventTarget)
	set.documentFragment = mk("DocumentFragment", set.node)
	set.setDocumentFragmentHook = mkHooked("DocumentFragment", set.documentFragment)
	charData := mk("CharacterData", set.node)
	set.text = mk("Text", charData)
	set.cdataSection = mk("CDATASection", set.text)
	set.comment = mk("Comment", charData)
	set.documentType = mk("DocumentType", set.node)
	set.processingInstr = mk("ProcessingInstruction", charData)
	set.element = mk("Element", set.node)
	set.htmlElem = mk("HTMLElement", set.element)
	// HTMLElement is constructible only for custom elements (Issue
	// #462): `class X extends HTMLElement` reaches it through super().
	// The hook, installed by installCustomElements, returns the element
	// object under construction; without a hook, or when called without
	// new, it throws like the other interface constructors.
	set.setHTMLElementHook = mkHooked("HTMLElement", set.htmlElem)
	docProto := mk("Document", set.node)
	set.documentBase = docProto
	set.document = mk("HTMLDocument", docProto)
	// Document is constructible (Issue #862): `new Document()` makes
	// a detached XML document through the hook installed by
	// installDocument, like DocumentFragment above.
	set.setDocumentHook = mkHooked("Document", docProto)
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
	return set
}

// protoFor returns the prototype a wrapper for n should carry.
func (s *interfaceSet) protoFor(n *dom.Node) *jswani.Object {
	if n.Tag == fragmentTag {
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
	if p, ok := s.byTag[n.Tag]; ok {
		return p
	}
	if n.Tag != "" {
		return s.htmlElem
	}
	return s.node
}
