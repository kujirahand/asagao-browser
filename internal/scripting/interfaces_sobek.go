//go:build asagao_js

package scripting

import (
	"github.com/grafana/sobek"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// interfaceSet holds the DOM interface constructors (Node, Element,
// HTMLElement, HTMLScriptElement, ...) exposed as globals, and the
// prototype object each node wrapper should carry so that
// `el instanceof HTMLScriptElement` and friends work. The
// constructors themselves throw, as in browsers ("Illegal
// constructor"); they exist for identity checks, not for calling.
type interfaceSet struct {
	byTag            map[string]*sobek.Object // tag name -> prototype
	eventTarget      *sobek.Object            // EventTarget.prototype
	node             *sobek.Object            // Node.prototype (also text nodes)
	documentFragment *sobek.Object            // DocumentFragment.prototype
	element          *sobek.Object            // Element.prototype
	htmlElem         *sobek.Object            // HTMLElement.prototype (fallback)
	document         *sobek.Object            // HTMLDocument.prototype
	// setEventTargetHook installs what `new EventTarget()` (and
	// super() of a subclass) returns.
	setEventTargetHook func(h func(newTarget sobek.Value) sobek.Value)
	// setDocumentFragmentHook installs what `new DocumentFragment()`
	// returns.
	setDocumentFragmentHook func(h func(newTarget sobek.Value) sobek.Value)
	// setHTMLElementHook installs what `new HTMLElement()` (via
	// super() of a custom element class) returns.
	setHTMLElementHook func(h func(newTarget sobek.Value) sobek.Value)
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
}

func installInterfaces(vm *sobek.Runtime) *interfaceSet {
	// mk creates one interface constructor as a real JS function (so
	// instanceof works) whose prototype chains to parent.
	mk := func(name string, parent *sobek.Object) *sobek.Object {
		v, err := vm.RunString("(function " + name + "() { throw new TypeError('Illegal constructor'); })")
		if err != nil {
			panic(err)
		}
		ctor := v.(*sobek.Object)
		proto := ctor.Get("prototype").(*sobek.Object)
		if parent != nil {
			proto.SetPrototype(parent)
		}
		proto.Set("constructor", ctor)
		// Object.prototype.toString must name the interface ("[object
		// HTMLDivElement]"): libraries classify elements by that string
		// (Issue #569). Same definition style as the other API groups.
		proto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue(name),
			sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		vm.Set(name, ctor)
		return proto
	}
	// mkHooked replaces the Illegal-constructor function of name with a
	// constructible wrapper that delegates to a Go hook (used for
	// EventTarget, DocumentFragment, and HTMLElement). Without a hook,
	// or when called without new, it throws TypeError like mk.
	mkHooked := func(name string, proto *sobek.Object) func(h func(newTarget sobek.Value) sobek.Value) {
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
		pair := v.(*sobek.Object)
		ctorObj := pair.Get("0").(*sobek.Object)
		setter, _ := sobek.AssertFunction(pair.Get("1"))
		ctorObj.Set("prototype", proto)
		proto.Set("constructor", ctorObj)
		vm.Set(name, ctorObj)
		return func(h func(newTarget sobek.Value) sobek.Value) {
			_, _ = setter(sobek.Undefined(), vm.ToValue(func(call sobek.FunctionCall) sobek.Value {
				return h(call.Argument(0))
			}))
		}
	}
	set := &interfaceSet{byTag: map[string]*sobek.Object{}}
	set.eventTarget = mk("EventTarget", nil)
	set.setEventTargetHook = mkHooked("EventTarget", set.eventTarget)
	set.node = mk("Node", set.eventTarget)
	set.documentFragment = mk("DocumentFragment", set.node)
	set.setDocumentFragmentHook = mkHooked("DocumentFragment", set.documentFragment)
	set.element = mk("Element", set.node)
	set.htmlElem = mk("HTMLElement", set.element)
	// HTMLElement is constructible only for custom elements (Issue
	// #462): `class X extends HTMLElement` reaches it through super().
	// The hook, installed by installCustomElements, returns the element
	// object under construction; without a hook, or when called without
	// new, it throws like the other interface constructors.
	set.setHTMLElementHook = mkHooked("HTMLElement", set.htmlElem)
	docProto := mk("Document", set.node)
	set.document = mk("HTMLDocument", docProto)
	seen := map[string]*sobek.Object{}
	for tag, name := range tagInterfaces {
		proto, ok := seen[name]
		if !ok {
			proto = mk(name, set.htmlElem)
			seen[name] = proto
		}
		set.byTag[tag] = proto
	}
	return set
}

// protoFor returns the prototype a wrapper for n should carry.
func (s *interfaceSet) protoFor(n *dom.Node) *sobek.Object {
	if n.Tag == fragmentTag {
		return s.documentFragment
	}
	if n.IsText() {
		return s.node
	}
	if p, ok := s.byTag[n.Tag]; ok {
		return p
	}
	if n.Tag != "" {
		return s.htmlElem
	}
	return s.node
}
