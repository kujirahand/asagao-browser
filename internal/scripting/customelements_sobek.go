//go:build asagao_js

package scripting

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/grafana/sobek"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Custom elements (Issue #462): window.customElements
// (CustomElementRegistry) for autonomous custom elements, with the
// connectedCallback / disconnectedCallback / attributeChangedCallback
// lifecycle.
//
// Simplifications against the spec:
//   - customized built-in elements are not supported: options.extends is
//     ignored (the name is registered as an autonomous element);
//   - Shadow DOM, ElementInternals / formAssociated and adoptedCallback
//     are not implemented;
//   - errors are Error objects whose name is the DOMException name
//     (SyntaxError, NotSupportedError), not DOMException instances;
//   - callbacks run synchronously from the mutation that triggered them
//     rather than from a reaction queue run when the API call returns;
//   - attributeChangedCallback is not called when an attribute is set to
//     the value it already has (the mutation path reports no change);
//   - only elements in the document tree are upgraded by define() and
//     by connection; detached elements upgrade through createElement,
//     cloneNode or customElements.upgrade().

// ceDef is one registry entry.
type ceDef struct {
	name         string
	ctor         *sobek.Object
	proto        *sobek.Object
	observed     map[string]bool
	connected    sobek.Callable
	disconnected sobek.Callable
	attrChanged  sobek.Callable
}

// reservedElementNames are the hyphenated names the HTML spec forbids.
var reservedElementNames = map[string]bool{
	"annotation-xml": true, "color-profile": true, "font-face": true,
	"font-face-src": true, "font-face-uri": true, "font-face-format": true,
	"font-face-name": true, "missing-glyph": true,
}

// validCustomElementName reports whether name is a valid custom element
// name: lowercase ASCII start, a hyphen, no uppercase ASCII, not reserved.
func validCustomElementName(name string) bool {
	if reservedElementNames[name] || name == "" || name[0] < 'a' || name[0] > 'z' ||
		!strings.Contains(name, "-") {
		return false
	}
	for _, r := range name {
		switch {
		case r == '-' || r == '.' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z'):
		case r >= 0xB7 && !unicode.IsUpper(r) && !unicode.IsSpace(r):
		default:
			return false
		}
	}
	return true
}

func (s *sobekSession) installCustomElements() {
	vm := s.vm
	defs := map[string]*ceDef{}
	s.b.ceDefined = func(name string) bool { return defs[name] != nil }
	byCtor := map[*sobek.Object]*ceDef{}
	upgraded := map[*dom.Node]*ceDef{}
	connected := map[*dom.Node]bool{}
	type deferred struct{ promise, resolve, reject sobek.Value }
	waiters := map[string]*deferred{}
	var pending *dom.Node // element under construction by an upgrade
	// constructing holds elements whose constructor is running: their
	// attribute mutations are not reported (the upgrade reports the
	// final observed attributes once the constructor has returned).
	constructing := map[*dom.Node]bool{}
	// failed holds elements whose constructor threw: per spec they stay
	// "failed" and are never upgraded again (no retry on re-insertion,
	// no lifecycle callbacks).
	failed := map[*dom.Node]bool{}

	// runCtor runs `new C()` under a JS try/catch so a constructor
	// exception never reaches the enclosing native call. It returns
	// null on success or the error text.
	runCtor, _ := sobek.AssertFunction(ceRun(vm, `(function(C) {
		try { new C(); return null; }
		catch (e) { return String((e && e.stack) || e); }
	})`))

	mkErr, _ := sobek.AssertFunction(ceRun(vm, `(function(name, msg) {
		var e = new Error(msg); e.name = name; return e;
	})`))
	namedErr := func(name, msg string) *sobek.Object {
		v, _ := mkErr(sobek.Undefined(), vm.ToValue(name), vm.ToValue(msg))
		return v.(*sobek.Object)
	}
	mkDeferred, _ := sobek.AssertFunction(ceRun(vm, `(function() {
		var res, rej;
		var p = new Promise(function(a, b) { res = a; rej = b; });
		return [p, res, rej];
	})`))
	newDeferred := func() *deferred {
		v, _ := mkDeferred(sobek.Undefined())
		a := v.(*sobek.Object)
		return &deferred{a.Get("0"), a.Get("1"), a.Get("2")}
	}
	settle := func(f sobek.Value, arg sobek.Value) {
		if fn, ok := sobek.AssertFunction(f); ok {
			_, _ = fn(sobek.Undefined(), arg)
		}
	}

	// walk visits n and its element descendants in document order, over
	// a snapshot of each child list.
	var walk func(n *dom.Node, fn func(*dom.Node))
	walk = func(n *dom.Node, fn func(*dom.Node)) {
		if n.IsText() {
			return
		}
		fn(n)
		if n.Tag == "template" {
			return // template contents are inert
		}
		for _, c := range slices.Clone(n.Children) {
			walk(c, fn)
		}
	}
	// live reports whether n is in the document and not inside a
	// <template>.
	live := func(n *dom.Node) bool {
		if !connectedTo(n, s.b.root) {
			return false
		}
		for a := n.Parent; a != nil; a = a.Parent {
			if a.Tag == "template" {
				return false
			}
		}
		return true
	}
	callCB := func(cb sobek.Callable, n *dom.Node, args ...sobek.Value) {
		if cb != nil {
			s.call("custom element callback", cb, s.b.wrap(n), args...)
		}
	}

	upgrade := func(n *dom.Node, def *ceDef) {
		if upgraded[n] != nil || failed[n] {
			return
		}
		upgraded[n] = def
		obj := s.b.wrap(n).(*sobek.Object)
		obj.SetPrototype(def.proto)
		pending = n
		constructing[n] = true
		res, err := runCtor(sobek.Undefined(), def.ctor)
		delete(constructing, n)
		pending = nil
		failure := ""
		if err != nil {
			failure = formatJSError(err)
		} else if !sobek.IsNull(res) {
			failure = res.String()
		}
		if failure != "" {
			s.log("error", "custom element <"+def.name+">: "+failure)
			delete(upgraded, n)
			failed[n] = true
			obj.SetPrototype(s.b.protoFor(n))
			return
		}
		if def.attrChanged != nil {
			for _, name := range slices.Sorted(maps.Keys(n.Attr)) {
				if def.observed[name] {
					callCB(def.attrChanged, n, vm.ToValue(name), sobek.Null(), vm.ToValue(n.Attr[name]))
				}
			}
		}
		if live(n) {
			connected[n] = true
			callCB(def.connected, n)
		}
	}

	// super() of a custom element class: hand back the element being
	// upgraded, or make a fresh one for `new X()`.
	s.b.setHTMLElementHook(func(newTarget sobek.Value) sobek.Value {
		if pending != nil {
			n := pending
			pending = nil
			return s.b.wrap(n)
		}
		o, _ := newTarget.(*sobek.Object)
		def := byCtor[o]
		if def == nil {
			panic(vm.NewTypeError("Illegal constructor"))
		}
		n := &dom.Node{Tag: def.name, Attr: map[string]string{}}
		obj := s.b.wrap(n).(*sobek.Object)
		obj.SetPrototype(def.proto)
		upgraded[n] = def
		return obj
	})

	s.b.onCreate = func(n *dom.Node) {
		if len(defs) == 0 {
			return
		}
		walk(n, func(x *dom.Node) {
			if def := defs[x.Tag]; def != nil {
				upgrade(x, def)
			}
		})
	}

	prevMutate := s.b.onMutate
	s.b.onMutate = func(ev *mutationEvent) {
		if prevMutate != nil {
			prevMutate(ev)
		}
		if len(upgraded) == 0 && len(defs) == 0 {
			return
		}
		switch ev.Type {
		case "attributes":
			def := upgraded[ev.Target]
			if def == nil || constructing[ev.Target] || def.attrChanged == nil || !def.observed[ev.AttrName] {
				return
			}
			var old, cur sobek.Value = sobek.Null(), sobek.Null()
			if ev.HasOld {
				old = vm.ToValue(ev.OldValue)
			}
			if v, ok := ev.Target.Attr[ev.AttrName]; ok {
				cur = vm.ToValue(v)
			}
			callCB(def.attrChanged, ev.Target, vm.ToValue(ev.AttrName), old, cur)
		case "childList":
			for _, r := range ev.Removed {
				walk(r, func(x *dom.Node) {
					if connected[x] {
						delete(connected, x)
						callCB(upgraded[x].disconnected, x)
					}
				})
			}
			for _, a := range ev.Added {
				walk(a, func(x *dom.Node) {
					if !live(x) {
						return
					}
					if def := upgraded[x]; def != nil {
						if !connected[x] {
							connected[x] = true
							callCB(def.connected, x)
						}
					} else if def := defs[x.Tag]; def != nil {
						upgrade(x, def)
					}
				})
			}
		}
	}

	protoR := vm.NewObject()
	_ = protoR.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("CustomElementRegistry"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	ctorR := ceRun(vm, `(function CustomElementRegistry() { throw new TypeError('Illegal constructor'); })`).(*sobek.Object)
	_ = ctorR.Set("prototype", protoR)
	_ = protoR.Set("constructor", ctorR)
	_ = vm.Set("CustomElementRegistry", ctorR)

	_ = protoR.Set("define", func(call sobek.FunctionCall) sobek.Value {
		name := call.Argument(0).String()
		ctorV := call.Argument(1)
		ctor, _ := ctorV.(*sobek.Object)
		if _, ok := sobek.AssertConstructor(ctorV); !ok || ctor == nil {
			panic(vm.NewTypeError("customElements.define: the constructor is not a constructor"))
		}
		if !validCustomElementName(name) {
			panic(namedErr("SyntaxError", "customElements.define: '"+name+"' is not a valid custom element name"))
		}
		if defs[name] != nil {
			panic(namedErr("NotSupportedError", "customElements.define: the name '"+name+"' has already been used with this registry"))
		}
		if byCtor[ctor] != nil {
			panic(namedErr("NotSupportedError", "customElements.define: this constructor has already been used with this registry"))
		}
		proto, ok := ctor.Get("prototype").(*sobek.Object)
		if !ok {
			panic(vm.NewTypeError("customElements.define: the constructor's prototype is not an object"))
		}
		getCB := func(cb string) sobek.Callable {
			v := proto.Get(cb)
			if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
				return nil
			}
			f, ok := sobek.AssertFunction(v)
			if !ok {
				panic(vm.NewTypeError("customElements.define: " + cb + " is not a function"))
			}
			return f
		}
		def := &ceDef{name: name, ctor: ctor, proto: proto, observed: map[string]bool{}}
		def.connected = getCB("connectedCallback")
		def.disconnected = getCB("disconnectedCallback")
		def.attrChanged = getCB("attributeChangedCallback")
		if arr, ok := ctor.Get("observedAttributes").(*sobek.Object); ok && def.attrChanged != nil {
			length := int(arr.Get("length").ToInteger())
			for i := 0; i < length; i++ {
				def.observed[arr.Get(strconv.Itoa(i)).String()] = true
			}
		}
		defs[name] = def
		byCtor[ctor] = def
		// Record the name on the document so the CSS cascade can
		// evaluate :defined in style sheets too (Issue #571).
		if s.doc.DefinedCustomElements == nil {
			s.doc.DefinedCustomElements = map[string]bool{}
		}
		s.doc.DefinedCustomElements[name] = true
		// Elements already in the document are upgraded now.
		var found []*dom.Node
		walk(s.b.root, func(x *dom.Node) {
			if x.Tag == name {
				found = append(found, x)
			}
		})
		for _, x := range found {
			upgrade(x, def)
		}
		if w := waiters[name]; w != nil {
			delete(waiters, name)
			settle(w.resolve, ctor)
		}
		return sobek.Undefined()
	})
	_ = protoR.Set("get", func(call sobek.FunctionCall) sobek.Value {
		if def := defs[call.Argument(0).String()]; def != nil {
			return def.ctor
		}
		return sobek.Undefined()
	})
	_ = protoR.Set("getName", func(call sobek.FunctionCall) sobek.Value {
		if o, ok := call.Argument(0).(*sobek.Object); ok {
			if def := byCtor[o]; def != nil {
				return vm.ToValue(def.name)
			}
		}
		return sobek.Null()
	})
	_ = protoR.Set("whenDefined", func(call sobek.FunctionCall) sobek.Value {
		name := call.Argument(0).String()
		if !validCustomElementName(name) {
			d := newDeferred()
			settle(d.reject, namedErr("SyntaxError", "customElements.whenDefined: '"+name+"' is not a valid custom element name"))
			return d.promise
		}
		if def := defs[name]; def != nil {
			d := newDeferred()
			settle(d.resolve, def.ctor)
			return d.promise
		}
		w := waiters[name]
		if w == nil {
			w = newDeferred()
			waiters[name] = w
		}
		return w.promise
	})
	_ = protoR.Set("upgrade", func(call sobek.FunctionCall) sobek.Value {
		root := s.b.nodeOf(call.Argument(0))
		if root == nil {
			panic(vm.NewTypeError("customElements.upgrade: argument is not a Node"))
		}
		walk(root, func(x *dom.Node) {
			if def := defs[x.Tag]; def != nil {
				upgrade(x, def)
			}
		})
		return sobek.Undefined()
	})

	registry := vm.NewObject()
	registry.SetPrototype(protoR)
	_ = vm.Set("customElements", registry)
}

// ceRun evaluates a fixed JS snippet at install time.
func ceRun(vm *sobek.Runtime, src string) sobek.Value {
	v, err := vm.RunString(src)
	if err != nil {
		panic(err)
	}
	return v
}
