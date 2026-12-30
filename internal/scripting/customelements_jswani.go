//go:build asagao_js

package scripting

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Custom elements (Issue #462): window.customElements
// (CustomElementRegistry) for autonomous custom elements, with the
// connectedCallback / disconnectedCallback / attributeChangedCallback
// lifecycle, and adoptedCallback (Issue #980).
//
// The lifecycle follows the shadow-including tree: walk descends into
// shadow roots, and connected / disconnected follow connection to any
// document (docBinding.nodeConnected), not only the main one. Adoption
// is detected by docBinding.adopt (Document.adoptNode and every
// insertion), which compares the node document before and after;
// it runs after the removal record (disconnectedCallback) and before
// the insertion record (connectedCallback), and reports through
// docBinding.onAdopt, where adoptedCallback(oldDocument, newDocument)
// runs for the upgraded elements of the subtree in tree order.
//
// Simplifications against the spec:
//   - customized built-in elements are not supported: options.extends is
//     ignored (the name is registered as an autonomous element);
//   - ElementInternals / formAssociated are not implemented;
//   - template contents have no separate "template contents owner
//     document": a template's content belongs to the template's
//     document, so appending template.content elsewhere adopts from that
//     document, and moving a template element does not adopt its content;
//   - inserting a fragment of several nodes runs every adoptedCallback
//     before the connectedCallbacks (one insertion record covers them),
//     where the spec interleaves them per node;
//   - errors are Error objects whose name is the DOMException name
//     (SyntaxError, NotSupportedError), not DOMException instances;
//   - callbacks run synchronously from the mutation that triggered them
//     rather than from a reaction queue run when the API call returns;
//   - attributeChangedCallback is not called when an attribute is set to
//     the value it already has (the mutation path reports no change);
//   - only elements in the document tree are upgraded by define() and
//     by connection; detached elements upgrade through createElement,
//     cloneNode or customElements.upgrade();
//   - reactions nested more than ceMaxReactionDepth deep stop with a
//     logged RangeError, standing in for the JS stack limit (see
//     ceMaxReactionDepth).

// ceMaxReactionDepth bounds how deeply custom element reactions
// (upgrade constructors and lifecycle callbacks) may nest. Because
// callbacks run synchronously, a callback whose DOM change triggers
// another reaction recurses on the Go stack. The recursion can be
// legitimately unbounded: in WPT custom-elements/many-slots-crash.html
// each connectedCallback attaches a shadow root and inserts a fresh
// clone holding another instance of itself, which is connected
// (shadow-including) and so upgrades and connects in turn, forever.
// The tree is not cyclic; it grows a new level of new nodes per
// reaction. A browser ends that chain when the JS stack overflows (a
// RangeError reported from the innermost callback). Here the nesting
// crosses native calls, which the JS stack limit does not see, so it
// never ended (the WPT run hung in walk). The fix therefore belongs
// here, at the reaction nesting, rather than in walk (a visited set
// would not help: every level is new nodes) or in the tree-building
// paths (the structure they build is valid). Real pages nest a few
// levels; the cap is generous for them and cheap to unwind.
const ceMaxReactionDepth = 64

// ceDef is one registry entry.
type ceDef struct {
	name         string
	ctor         *jswani.Object
	proto        *jswani.Object
	observed     map[string]bool
	connected    jswani.Callable
	disconnected jswani.Callable
	adopted      jswani.Callable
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

	// walk visits n and its element descendants in shadow-including
	// tree order (a host, then its shadow tree, then its children),
	// over a snapshot of each child list. It assumes the
	// shadow-including tree is acyclic and needs no visited set; a
	// subtree that keeps growing while fn runs reactions is bounded by
	// ceMaxReactionDepth instead.
	var walk func(n *dom.Node, fn func(*dom.Node))
	walk = func(n *dom.Node, fn func(*dom.Node)) {
		if n.IsText() {
			return
		}
		fn(n)
		if n.Tag == "template" {
			return // template contents are inert
		}
		if n.ShadowRoot != nil {
			walk(n.ShadowRoot, fn)
		}
		for _, c := range slices.Clone(n.Children) {
			walk(c, fn)
		}
	}
	// inTemplate reports whether a shadow-including ancestor of n is
	// a <template>.
	inTemplate := func(n *dom.Node) bool {
		for a := n; a != nil; {
			if a != n && a.Tag == "template" {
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
	// live reports whether n is in the main document (shadow trees
	// included) and not inside a <template>: such elements are
	// upgraded, the others only when created or upgraded explicitly.
	live := func(n *dom.Node) bool {
		return shadowConnectedTo(n, s.b.root) && !inTemplate(n)
	}
	// attached reports whether n is connected to any document and not
	// inside a <template>: an upgraded element moved into another
	// document (adoptNode, appendChild across documents) is connected
	// there too.
	attached := func(n *dom.Node) bool {
		return s.b.nodeConnected(n) && !inTemplate(n)
	}
	// reactionDepth counts the reactions (upgrade constructors and
	// lifecycle callbacks) running on the stack right now.
	reactionDepth := 0
	// tooDeep reports, and logs as the RangeError a browser would
	// report, that a reaction for n would nest past
	// ceMaxReactionDepth (see there).
	tooDeep := func(n *dom.Node) bool {
		if reactionDepth < ceMaxReactionDepth {
			return false
		}
		s.log("error", "custom element <"+n.Tag+">: RangeError: Maximum call stack size exceeded (custom element reactions nested more than "+
			strconv.Itoa(ceMaxReactionDepth)+" deep)")
		return true
	}
	callCB := func(cb jswani.Callable, n *dom.Node, args ...jswani.Value) {
		if cb == nil || tooDeep(n) {
			return
		}
		reactionDepth++
		defer func() { reactionDepth-- }()
		s.call("custom element callback", cb, s.b.wrap(n), args...)
	}
	// connBlocked holds upgraded elements whose connectedCallback
	// tooDeep refused (see fireConnected).
	connBlocked := map[*dom.Node]bool{}
	// fireConnected runs connectedCallback for the upgraded element x
	// once per connection. The connected flag is set only when the
	// callback actually runs: if tooDeep refuses it, x stays
	// unconnected, so a later removal does not fire a
	// disconnectedCallback that was never paired with a
	// connectedCallback. The refusal leaves x in connBlocked so it
	// also holds when the mutation walk revisits x: the walk descends
	// into the subtree the callback just grew at an unwound depth and
	// would otherwise connect x there, driving the chain the cap
	// exists to stop (see ceMaxReactionDepth); the block also keeps
	// the RangeError from being logged again on each revisit. Leaving
	// the tree clears the block (see onMutate). Checking the flags
	// first also keeps a callback that connected x on its own (an
	// attributeChangedCallback during upgrade appending x, say) from
	// connecting it a second time. Without a connectedCallback there is
	// nothing to refuse: x is only marked connected, for the paired
	// disconnection.
	fireConnected := func(x *dom.Node, def *ceDef) {
		if connected[x] || connBlocked[x] {
			return
		}
		if def.connected == nil {
			connected[x] = true
			return
		}
		if tooDeep(x) {
			connBlocked[x] = true
			return
		}
		connected[x] = true
		callCB(def.connected, x)
	}

	upgrade := func(n *dom.Node, def *ceDef) {
		if upgraded[n] != nil || failed[n] {
			return
		}
		if tooDeep(n) {
			// The constructor would have thrown the RangeError: the
			// element is failed, as for any constructor exception.
			// Leaving it merely un-upgraded does not work here: the
			// mutation walk that is driving this upgrade descends
			// into the shadow tree the callback just grew, at an
			// unwound depth, and would upgrade (and connect) the
			// element there, driving the chain the cap exists to
			// stop (see ceMaxReactionDepth).
			failed[n] = true
			return
		}
		upgraded[n] = def
		obj := mustObject(s.b.wrap(n))
		obj.SetPrototype(def.proto)
		pending = n
		constructing[n] = true
		reactionDepth++
		res, err := runCtor(jswani.Undefined(), def.ctor.Val())
		reactionDepth--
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
		if attached(n) {
			fireConnected(n, def)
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

	// A removal without a record (the insert steps' second re-entrancy
	// pass, see insertChildMode) never reaches onMutate, so without this
	// an element moved into an unconnected subtree would stay marked
	// connected (or blocked), and when that subtree is really connected
	// later fireConnected would skip its connectedCallback. The guard
	// exists precisely because a callback there cannot run (a
	// disconnectedCallback could put the node back forever), so this
	// only brings the state in line and calls nothing.
	s.b.onStateClear = func(n *dom.Node) {
		walk(n, func(x *dom.Node) {
			delete(connBlocked, x)
			delete(connected, x)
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
					// Leaving the tree resets a depth block: a later
					// insertion tries to connect x afresh.
					delete(connBlocked, x)
					if connected[x] {
						delete(connected, x)
						callCB(upgraded[x].disconnected, x)
					}
				})
			}
			for _, a := range ev.Added {
				walk(a, func(x *dom.Node) {
					if !attached(x) {
						return
					}
					if def := upgraded[x]; def != nil {
						fireConnected(x, def)
					} else if def := defs[x.Tag]; def != nil && live(x) {
						upgrade(x, def)
					}
				})
			}
		}
	}

	// docBinding.adopt reports a subtree that changed documents after
	// its removal and before its insertion (Issue #980): every
	// upgraded element in it gets adoptedCallback(oldDocument,
	// newDocument), in shadow-including tree order.
	s.b.onAdopt = func(n *dom.Node, oldDoc, newDoc *jswani.Object) {
		if len(upgraded) == 0 {
			return
		}
		// Collect the targets before running any callback: the spec
		// enqueues a reaction for every inclusive descendant at the
		// moment of adoption, so a parent's adoptedCallback that
		// removes a child must not cost the child its callback (the
		// child's ownerDocument has already changed).
		type target struct {
			x   *dom.Node
			def *ceDef
		}
		var targets []target
		walk(n, func(x *dom.Node) {
			if def := upgraded[x]; def != nil && def.adopted != nil {
				targets = append(targets, target{x, def})
			}
		})
		for _, t := range targets {
			callCB(t.def.adopted, t.x, oldDoc.Val(), newDoc.Val())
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
		def.adopted = getCB("adoptedCallback")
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
