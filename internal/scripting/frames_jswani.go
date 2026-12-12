//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// iframe contentWindow / contentDocument (Issue #787, stage 1).
//
// Each iframe element gets, on first access, its own document tree (empty,
// or parsed from srcdoc), a Document object over it and a Window-like
// object. There is no separate realm: the frame's scripts run in the main
// realm, with only the identifiers window / document / self / parent / top
// / frameElement / location / navigator / console replaced by the frame's
// objects (see runInFrame).

// frameState is the per-iframe state.
type frameState struct {
	el   *dom.Node      // the iframe/frame element in the parent document
	root *dom.Node      // root (html element) of the frame's own document tree
	doc  *jswani.Object // the frame's Document object
	win  *jswani.Object // the frame's Window-like object

	loc     *jswani.Object // the frame's location stub
	nav     jswani.Value   // navigator seen by the frame's scripts
	console jswani.Value   // console seen by the frame's scripts
}

const emptyFrameDocument = "<!DOCTYPE html><html><head></head><body></body></html>"

// frameFor returns the state of iframe/frame element el, creating the
// frame's document and window on first use.
func (s *jswaniSession) frameFor(el *dom.Node) *frameState {
	if fr, ok := s.frames[el]; ok {
		return fr
	}
	vm := s.vm
	src := emptyFrameDocument
	srcdoc, hasSrcdoc := el.Attr["srcdoc"]
	if hasSrcdoc {
		src = srcdoc
	}
	// A src attribute is not loaded yet (stage 2): the frame gets an empty
	// document, as about:blank does.
	parsed, err := dom.Parse(strings.NewReader(src))
	if err != nil || parsed.Body == nil {
		parsed, err = dom.Parse(strings.NewReader(emptyFrameDocument))
		if err != nil || parsed.Body == nil {
			panic(vm.NewTypeError("iframe: cannot create document"))
		}
	}
	root := parsed.Body
	for root.Parent != nil {
		root = root.Parent
	}
	docObj := s.b.newDocument(root, parsed)
	global := vm.GlobalObject()
	win := vm.NewObject()
	// A real frame's Window exposes the same constructors and functions
	// (fetch, MutationObserver, TextEncoder, ...) as its parent. With no
	// separate realm, approximate that by inheriting from the main global
	// object; the own properties set below still take precedence.
	win.SetPrototype(global)
	fr := &frameState{el: el, root: root, doc: docObj, win: win}

	win.Set("window", win.Val())
	win.Set("self", win.Val())
	win.Set("frames", win.Val())
	win.Set("parent", global.Val())
	win.Set("top", global.Val())
	win.Set("frameElement", s.b.wrap(el))
	win.Set("document", docObj.Val())

	href, pathname := "about:blank", "blank"
	if hasSrcdoc {
		href, pathname = "about:srcdoc", "srcdoc"
	}
	loc := vm.NewObject()
	loc.Set("href", href)
	loc.Set("protocol", "about:")
	loc.Set("host", "")
	loc.Set("hostname", "")
	loc.Set("port", "")
	loc.Set("search", "")
	loc.Set("hash", "")
	loc.Set("pathname", pathname)
	loc.Set("origin", "null")
	loc.Set("toString", func(call jswani.FunctionCall) jswani.Value { return vm.ToValue(href) })
	fr.loc = loc
	// location must be an own data property: the main global's location
	// is an accessor with a navigation setter, and a plain Set on win
	// would invoke that setter (through the prototype chain) instead of
	// shadowing it.
	win.DefineDataProperty("location", loc.Val(), jswani.FLAG_TRUE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)

	fr.nav, fr.console = jswani.Undefined(), jswani.Undefined()
	if v := vm.Get("navigator"); !v.IsZero() && !jswani.IsUndefined(v) {
		fr.nav = v
		win.Set("navigator", v)
	}
	if v := vm.Get("console"); !v.IsZero() && !jswani.IsUndefined(v) {
		fr.console = v
		win.Set("console", v)
	}
	for _, name := range []string{"setTimeout", "clearTimeout", "setInterval", "clearInterval"} {
		if v := global.Get(name); !v.IsZero() && !jswani.IsUndefined(v) {
			win.Set(name, v)
		}
	}
	win.Set("name", "")

	s.frames[el] = fr
	s.frameRoots[root] = fr
	return fr
}

// ownerFrame returns the frame whose own document tree n belongs to, or nil
// when n is not in a frame document (including the main document).
func (s *jswaniSession) ownerFrame(n *dom.Node) *frameState {
	if len(s.frameRoots) == 0 {
		return nil
	}
	for x := n; x != nil; x = x.Parent {
		if fr, ok := s.frameRoots[x]; ok {
			return fr
		}
	}
	return nil
}

// runInFrame runs code as a script of frame fr. It is an approximation: no
// separate realm exists, so the code is wrapped in a function whose
// parameters shadow window / document / self / parent / top / frameElement /
// location / navigator / console with the frame's objects, and `this` is the
// frame's window. Globals the script declares with var therefore stay local
// to the wrapper instead of landing on the frame's window.
func (s *jswaniSession) runInFrame(fr *frameState, name, code string) error {
	wrapped := "(function(window, document, self, parent, top, frameElement, location, navigator, console) {" +
		code + "\n})"
	v, err := s.vm.RunScript(name, wrapped)
	if err != nil {
		return err
	}
	fn, ok := jswani.AssertFunction(v)
	if !ok {
		return nil
	}
	global := s.vm.GlobalObject().Val()
	_, err = fn(fr.win.Val(),
		fr.win.Val(), fr.doc.Val(), fr.win.Val(), global, global,
		s.b.wrap(fr.el), fr.loc.Val(), fr.nav, fr.console)
	return err
}

// installFrames defines contentWindow / contentDocument on the iframe
// prototype, and the top-level window's frameElement and length.
func (s *jswaniSession) installFrames() {
	vm := s.vm
	global := vm.GlobalObject()
	isFrame := func(n *dom.Node) bool { return n != nil && (n.Tag == "iframe" || n.Tag == "frame") }
	define := func(proto *jswani.Object) {
		proto.DefineAccessorProperty("contentWindow", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			n := s.b.nodeOf(call.This)
			if !isFrame(n) {
				return jswani.Undefined()
			}
			return s.frameFor(n).win.Val()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		proto.DefineAccessorProperty("contentDocument", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			n := s.b.nodeOf(call.This)
			if !isFrame(n) {
				return jswani.Undefined()
			}
			return s.frameFor(n).doc.Val()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	// The interface table has no separate name for <frame>, so only
	// HTMLIFrameElement gets the accessors.
	if ctor, ok := vm.Get("HTMLIFrameElement").AsObject(); ok {
		if proto, ok := ctor.Get("prototype").AsObject(); ok {
			define(proto)
		}
	}

	global.Set("frameElement", jswani.Null())
	global.DefineAccessorProperty("length", vm.ToValue(func() int {
		count := 0
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			if isFrame(n) {
				count++
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(s.b.root)
		return count
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}
