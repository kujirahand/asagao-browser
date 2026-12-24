//go:build asagao_js

package scripting

import (
	"slices"
	"strings"
	"unicode"

	"github.com/kujirahand/jswani-go/jswani"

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
	ctor         *jswani.Object
	proto        *jswani.Object
	observed     map[string]bool
	connected    jswani.Callable
	disconnected jswani.Callable
	attrChanged  jswani.Callable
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

func (s *jswaniSession) installCustomElements() {
	vm := s.vm
	defs := map[string]*ceDef{}
	s.b.ceDefined = func(name string) bool { return defs[name] != nil }
	byCtor := map[*jswani.Object]*ceDef{}
	upgraded := map[*dom.Node]*ceDef{}
	connected := map[*dom.Node]bool{}
	type deferred struct{ promise, resolve, reject jswani.Value }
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
	runCtor, _ := jswani.AssertFunction(ceRun(vm, `(function(C) {
		try { new C(); return null; }
		catch (e) { return String((e && e.stack) || e); }
	})`))

	mkErr, _ := jswani.AssertFunction(ceRun(vm, `(function(name, msg) {
		var e = new Error(msg); e.name = name; return e;
	})`))
	namedErr := func(name, msg string) *jswani.Object {
		v, _ := mkErr(jswani.Undefined(), vm.ToValue(name), vm.ToValue(msg))
		return mustObject(v)
	}
	mkDeferred, _ := jswani.AssertFunction(ceRun(vm, `(function() {
		var res, rej;
		var p = new Promise(function(a, b) { res = a; rej = b; });
		return [p, res, rej];
	})`))
	newDeferred := func() *deferred {
		v, _ := mkDeferred(jswani.Undefined())
		a := mustObject(v)
		return &deferred{a.Get("0"), a.Get("1"), a.Get("2")}
	}
	settle := func(f jswani.Value, arg jswani.Value) {
		if fn, ok := jswani.AssertFunction(f); ok {
			_, _ = fn(jswani.Undefined(), arg)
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
	callCB := func(cb jswani.Callable, n *dom.Node, args ...jswani.Value) {
		if cb != nil {
			s.call("custom element callback", cb, s.b.wrap(n), args...)
		}
	}

	upgrade := func(n *dom.Node, def *ceDef) {
		if upgraded[n] != nil || failed[n] {
			return
		}
		upgraded[n] = def
		obj := mustObject(s.b.wrap(n))
		obj.SetPrototype(def.proto)
		pending = n
		constructing[n] = true
		res, err := runCtor(jswani.Undefined(), def.ctor.Val())
		delete(constructing, n)
		pending = nil
		failure := ""
		if err != nil {
			failure = formatJSError(err)
		} else if !jswani.IsNull(res) {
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
			for _, e := range n.AttrEntries() {
				if def.observed[e.Name] {
					callCB(def.attrChanged, n, vm.ToValue(e.Name), jswani.Null(), vm.ToValue(e.Value))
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
	s.b.setHTMLElementHook(func(newTarget jswani.Value) jswani.Value {
		if pending != nil {
			n := pending
			pending = nil
			return s.b.wrap(n)
		}
		o, _ := newTarget.AsObject()
		def := byCtor[o]
		if def == nil {
			panic(vm.NewTypeError("Illegal constructor"))
		}
		n := &dom.Node{Tag: def.name, NS: nsXHTML, Attr: map[string]string{}}
		obj := mustObject(s.b.wrap(n))
		obj.SetPrototype(def.proto)
		upgraded[n] = def
		return obj.Val()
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
			var old, cur jswani.Value = jswani.Null(), jswani.Null()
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
	_ = protoR.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("CustomElementRegistry"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	ctorR := mustObject(ceRun(vm, `(function CustomElementRegistry() { throw new TypeError('Illegal constructor'); })`))
	_ = ctorR.Set("prototype", protoR)
	_ = protoR.Set("constructor", ctorR)
	_ = vm.Set("CustomElementRegistry", ctorR)

	_ = protoR.Set("define", func(call jswani.FunctionCall) jswani.Value {
		name := call.Argument(0).String()
		ctorV := call.Argument(1)
		ctor, _ := ctorV.AsObject()
		if _, ok := jswani.AssertConstructor(ctorV); !ok || ctor == nil {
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
		proto, ok := ctor.Get("prototype").AsObject()
		if !ok {
			panic(vm.NewTypeError("customElements.define: the constructor's prototype is not an object"))
		}
		getCB := func(cb string) jswani.Callable {
			v := proto.Get(cb)
			if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
				return nil
			}
			f, ok := jswani.AssertFunction(v)
			if !ok {
				panic(vm.NewTypeError("customElements.define: " + cb + " is not a function"))
			}
			return f
		}
		def := &ceDef{name: name, ctor: ctor, proto: proto, observed: map[string]bool{}}
		def.connected = getCB("connectedCallback")
		def.disconnected = getCB("disconnectedCallback")
		def.attrChanged = getCB("attributeChangedCallback")
		if def.attrChanged != nil {
			if v := ctor.Get("observedAttributes"); !v.IsZero() && !jswani.IsUndefined(v) {
				for _, n := range ceStringSequence(vm, v, "observedAttributes") {
					def.observed[n] = true
				}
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
			settle(w.resolve, ctor.Val())
		}
		return jswani.Undefined()
	})
	_ = protoR.Set("get", func(call jswani.FunctionCall) jswani.Value {
		if def := defs[call.Argument(0).String()]; def != nil {
			return def.ctor.Val()
		}
		return jswani.Undefined()
	})
	_ = protoR.Set("getName", func(call jswani.FunctionCall) jswani.Value {
		if o, ok := call.Argument(0).AsObject(); ok {
			if def := byCtor[o]; def != nil {
				return vm.ToValue(def.name)
			}
		}
		return jswani.Null()
	})
	_ = protoR.Set("whenDefined", func(call jswani.FunctionCall) jswani.Value {
		name := call.Argument(0).String()
		if !validCustomElementName(name) {
			d := newDeferred()
			settle(d.reject, namedErr("SyntaxError", "customElements.whenDefined: '"+name+"' is not a valid custom element name").Val())
			return d.promise
		}
		if def := defs[name]; def != nil {
			d := newDeferred()
			settle(d.resolve, def.ctor.Val())
			return d.promise
		}
		w := waiters[name]
		if w == nil {
			w = newDeferred()
			waiters[name] = w
		}
		return w.promise
	})
	_ = protoR.Set("upgrade", func(call jswani.FunctionCall) jswani.Value {
		root := s.b.nodeOf(call.Argument(0))
		if root == nil {
			panic(vm.NewTypeError("customElements.upgrade: argument is not a Node"))
		}
		walk(root, func(x *dom.Node) {
			if def := defs[x.Tag]; def != nil {
				upgrade(x, def)
			}
		})
		return jswani.Undefined()
	})

	registry := vm.NewObject()
	registry.SetPrototype(protoR)
	_ = vm.Set("customElements", registry)
}

// ceStringSequence converts v as a Web IDL sequence<DOMString>: it
// iterates v through its @@iterator and stringifies each value. A
// non-object, a missing or uncallable @@iterator, and a malformed
// iterator are TypeErrors; exceptions thrown by the iterator are
// rethrown as-is (Issue #924).
func ceStringSequence(vm *jswani.Runtime, v jswani.Value, what string) []string {
	notIterable := func() {
		panic(vm.NewTypeError("customElements.define: " + what + " is not iterable"))
	}
	obj, ok := v.AsObject()
	if !ok || jswani.IsNull(v) {
		notIterable()
	}
	method := obj.GetSymbol(jswani.SymIterator)
	if method.IsZero() || jswani.IsUndefined(method) || jswani.IsNull(method) {
		notIterable()
	}
	iterFn, ok := jswani.AssertFunction(method)
	if !ok {
		notIterable()
	}
	itV, err := iterFn(obj.Val())
	if err != nil {
		panic(err)
	}
	it, ok := itV.AsObject()
	if !ok {
		panic(vm.NewTypeError("customElements.define: " + what + "'s iterator is not an object"))
	}
	next, ok := jswani.AssertFunction(it.Get("next"))
	if !ok {
		panic(vm.NewTypeError("customElements.define: " + what + "'s iterator has no next method"))
	}
	var out []string
	for {
		resV, err := next(it.Val())
		if err != nil {
			panic(err)
		}
		res, ok := resV.AsObject()
		if !ok {
			panic(vm.NewTypeError("customElements.define: iterator result is not an object"))
		}
		if done := res.Get("done"); !done.IsZero() && done.ToBoolean() {
			return out
		}
		val := res.Get("value")
		if val.IsZero() {
			out = append(out, "undefined")
			continue
		}
		out = append(out, val.String())
	}
}

// ceRun evaluates a fixed JS snippet at install time.
func ceRun(vm *jswani.Runtime, src string) jswani.Value {
	v, err := vm.RunString(src)
	if err != nil {
		panic(err)
	}
	return v
}
