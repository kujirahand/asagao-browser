//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// MutationObserver (Issue #391). Cookpad's bundle — like most
// frameworks and analytics libraries — dies with a ReferenceError
// when the constructor is missing, so this implements the core of
// the API: observe / disconnect / takeRecords over childList,
// attributes and characterData, with subtree, attributeFilter and
// the oldValue options. Records are delivered as one batched call
// per observer at a microtask checkpoint, through the session's
// own queueMicrotask queue (s.microtasks): the delivery must not
// be built on Promise, whose species constructor a page can
// replace with a polyfill (Issue #365).
//
// Simplifications against the spec: transient registered
// observers cover only the removed node itself (its registration
// carries subtree, so its descendants are covered through it) and
// end at the next delivery rather than at the end of the
// microtask checkpoint, and
// setting an attribute to the value it already has queues no
// record (the notified setters below compare first, which also
// keeps internal writes through classList / style from queueing
// no-op records).

// mutationEvent is one DOM change as reported by the mutation
// paths in dom_jswani.go (through docBinding.onMutate) and the other
// notified writers. OldValue / HasOld carry the value before the
// change; whether a record exposes it depends on the matching
// registration's oldValue options, decided in recordMutation.
type mutationEvent struct {
	Type     string // "childList", "attributes" or "characterData"
	Target   *dom.Node
	Added    []*dom.Node
	Removed  []*dom.Node
	Prev     *dom.Node
	Next     *dom.Node
	AttrName string
	// AttrNS is the namespace URI of the changed attribute ("" for
	// the null namespace), reported as attributeNamespace.
	AttrNS   string
	OldValue string
	HasOld   bool
}

// moStateSym keys the observer state of a MutationObserver object.
// The symbol is never exposed to scripts.
var moStateSym = jswani.NewSymbol("asagao.mutationObserver")

type mutationObserverOptions struct {
	childList             bool
	attributes            bool
	characterData         bool
	subtree               bool
	attributeFilter       map[string]bool // nil observes every attribute
	attributeOldValue     bool
	characterDataOldValue bool
}

type mutationRegistration struct {
	target  *dom.Node
	options mutationObserverOptions
	// transient marks a registration created for a node removed
	// from an observed subtree: it lives only until the observer's
	// next delivery, so changes made to the removed node before
	// that checkpoint are still reported (the spec's transient
	// registered observers, in simplified form).
	transient bool
}

type mutationObserver struct {
	callback jswani.Callable
	obj      *jswani.Object
	regs     []mutationRegistration
	pending  []*mutationEvent
	// scheduled is true while a delivery microtask for this
	// observer is queued, so one checkpoint delivers at most once.
	scheduled bool
}

func (s *jswaniSession) installMutationObserver() {
	vm := s.vm
	proto := vm.NewObject()
	_ = proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("MutationObserver"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.mutProto = proto

	stateOf := func(v jswani.Value) *mutationObserver {
		if o, ok := v.AsObject(); ok && o != nil {
			if sv := o.GetSymbol(moStateSym); !sv.IsZero() {
				if st, ok := sv.Export().(*mutationObserver); ok {
					return st
				}
			}
		}
		panic(vm.NewTypeError("Illegal invocation"))
	}
	method := func(name string, f func(call jswani.FunctionCall, ob *mutationObserver) jswani.Value) {
		_ = proto.Set(name, func(call jswani.FunctionCall) jswani.Value {
			return f(call, stateOf(call.This))
		})
	}
	method("observe", func(call jswani.FunctionCall, ob *mutationObserver) jswani.Value {
		target := s.mutationTarget(call.Argument(0))
		opts := s.mutationOptions(call.Argument(1))
		// Re-observing a target replaces its registration.
		for i := range ob.regs {
			if ob.regs[i].target == target && !ob.regs[i].transient {
				ob.regs[i].options = opts
				return jswani.Undefined()
			}
		}
		ob.regs = append(ob.regs, mutationRegistration{target: target, options: opts})
		if !ob.registeredIn(s) {
			s.mutObservers = append(s.mutObservers, ob)
		}
		return jswani.Undefined()
	})
	method("disconnect", func(call jswani.FunctionCall, ob *mutationObserver) jswani.Value {
		ob.regs = nil
		ob.pending = nil
		for i, x := range s.mutObservers {
			if x == ob {
				s.mutObservers = append(s.mutObservers[:i:i], s.mutObservers[i+1:]...)
				break
			}
		}
		return jswani.Undefined()
	})
	method("takeRecords", func(call jswani.FunctionCall, ob *mutationObserver) jswani.Value {
		records := s.mutationRecordArray(ob.pending)
		ob.pending = nil
		return records
	})

	ctor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		cb, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("MutationObserver: callback is not a function"))
		}
		o := call.This
		ob := &mutationObserver{callback: cb, obj: o}
		_ = o.DefineDataPropertySymbol(moStateSym, vm.ToValue(ob),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
		return o
	}).ToObject(vm)
	_ = ctor.Set("prototype", proto)
	_ = proto.Set("constructor", ctor)
	_ = vm.Set("MutationObserver", ctor)
}

// registeredIn reports whether ob is on the session's observer list.
func (ob *mutationObserver) registeredIn(s *jswaniSession) bool {
	for _, x := range s.mutObservers {
		if x == ob {
			return true
		}
	}
	return false
}

// mutationTarget resolves an observe() target: a node wrapper, or
// the document object, which observes the root element.
func (s *jswaniSession) mutationTarget(v jswani.Value) *dom.Node {
	if o, ok := v.AsObject(); ok && o == s.b.doc {
		return s.b.root
	}
	if n := s.b.nodeOf(v); n != nil {
		return n
	}
	panic(s.vm.NewTypeError("MutationObserver.observe: target is not a Node"))
}

// mutationOptions parses an observe() options dictionary, applying
// the spec's defaults: attributeOldValue / attributeFilter imply
// attributes, and characterDataOldValue implies characterData,
// when the corresponding flag is not given.
func (s *jswaniSession) mutationOptions(v jswani.Value) mutationObserverOptions {
	vm := s.vm
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		panic(vm.NewTypeError("MutationObserver.observe: options are required"))
	}
	o, ok := v.AsObject()
	if !ok {
		panic(vm.NewTypeError("MutationObserver.observe: options are not an object"))
	}
	has := func(name string) bool {
		gv := o.Get(name)
		return !gv.IsZero() && !jswani.IsUndefined(gv)
	}
	opts := mutationObserverOptions{
		childList:             has("childList") && o.Get("childList").ToBoolean(),
		attributes:            has("attributes") && o.Get("attributes").ToBoolean(),
		characterData:         has("characterData") && o.Get("characterData").ToBoolean(),
		subtree:               has("subtree") && o.Get("subtree").ToBoolean(),
		attributeOldValue:     has("attributeOldValue") && o.Get("attributeOldValue").ToBoolean(),
		characterDataOldValue: has("characterDataOldValue") && o.Get("characterDataOldValue").ToBoolean(),
	}
	if has("attributeFilter") {
		opts.attributeFilter = map[string]bool{}
		if arr, ok := o.Get("attributeFilter").AsObject(); ok {
			length := int(arr.Get("length").ToInteger())
			for i := 0; i < length; i++ {
				opts.attributeFilter[arr.GetIdx(int64(i)).String()] = true
			}
		}
	}
	// An explicit false contradicts attributeOldValue /
	// attributeFilter (or characterDataOldValue): the spec throws
	// instead of implying the flag.
	if has("attributes") && !opts.attributes && (opts.attributeOldValue || has("attributeFilter")) {
		panic(vm.NewTypeError("MutationObserver.observe: attributeOldValue/attributeFilter require attributes"))
	}
	if has("characterData") && !opts.characterData && opts.characterDataOldValue {
		panic(vm.NewTypeError("MutationObserver.observe: characterDataOldValue requires characterData"))
	}
	if !has("attributes") && (opts.attributeOldValue || opts.attributeFilter != nil) {
		opts.attributes = true
	}
	if !has("characterData") && opts.characterDataOldValue {
		opts.characterData = true
	}
	if !opts.childList && !opts.attributes && !opts.characterData {
		panic(vm.NewTypeError("MutationObserver.observe: at least one of childList, attributes or characterData must be true"))
	}
	return opts
}

// recordMutation is docBinding.onMutate: it queues ev on every
// observer with a matching registration (at most one record per
// observer per event) and schedules its delivery microtask.
func (s *jswaniSession) recordMutation(ev *mutationEvent) {
	s.stylesDirty = true
	if ev != nil {
		s.docMutations++
	}
	if ev == nil || ev.Target == nil {
		return
	}
	for _, ob := range append([]*mutationObserver(nil), s.mutObservers...) {
		// Every matching registration counts: the event is recorded
		// once per observer, and oldValue is exposed when any
		// matching registration asked for it (the registrations are
		// not ordered by relevance, so the first match must not win).
		matched := false
		wantOld := false
		for i := range ob.regs {
			reg := &ob.regs[i]
			if ev.Target != reg.target &&
				!(reg.options.subtree && isDescendantOf(ev.Target, reg.target)) {
				continue
			}
			if !mutationMatches(ev, reg.options) {
				continue
			}
			matched = true
			switch ev.Type {
			case "attributes":
				wantOld = wantOld || reg.options.attributeOldValue
			case "characterData":
				wantOld = wantOld || reg.options.characterDataOldValue
			}
		}
		if ev.Type == "childList" && len(ev.Removed) > 0 {
			s.addTransientRegs(ob, ev)
		}
		if !matched {
			continue
		}
		record := *ev
		// oldValue is exposed only when a matching registration
		// asked for it; HasOld already records whether there was
		// a value before the change (an added attribute has none).
		if (ev.Type == "attributes" || ev.Type == "characterData") && !wantOld {
			record.HasOld = false
		}
		ob.pending = append(ob.pending, &record)
		s.queueMutationDelivery(ob)
	}
}

// addTransientRegs gives ob a transient registration on each node
// removed by ev, for every subtree registration that covered the
// removal's parent: changes to the removed nodes made before the
// next delivery are still reported, as the spec's transient
// registered observers require. The registrations end at that
// delivery (see queueMutationDelivery).
func (s *jswaniSession) addTransientRegs(ob *mutationObserver, ev *mutationEvent) {
	for i := range ob.regs {
		reg := &ob.regs[i]
		if !reg.options.subtree {
			continue
		}
		if ev.Target != reg.target && !isDescendantOf(ev.Target, reg.target) {
			continue
		}
		for _, removed := range ev.Removed {
			found := false
			for j := range ob.regs {
				if ob.regs[j].transient && ob.regs[j].target == removed {
					found = true
					break
				}
			}
			if !found {
				ob.regs = append(ob.regs, mutationRegistration{
					target: removed, options: reg.options, transient: true,
				})
			}
		}
	}
}

func mutationMatches(ev *mutationEvent, opts mutationObserverOptions) bool {
	switch ev.Type {
	case "childList":
		return opts.childList
	case "attributes":
		if !opts.attributes {
			return false
		}
		return opts.attributeFilter == nil || opts.attributeFilter[ev.AttrName]
	case "characterData":
		return opts.characterData
	}
	return false
}

// isDescendantOf reports whether n is strictly below ancestor.
func isDescendantOf(n, ancestor *dom.Node) bool {
	for a := n.Parent; a != nil; a = a.Parent {
		if a == ancestor {
			return true
		}
	}
	return false
}

// queueMutationDelivery appends the observer's delivery to the
// session microtask queue, once per checkpoint per observer.
func (s *jswaniSession) queueMutationDelivery(ob *mutationObserver) {
	if ob.scheduled {
		return
	}
	ob.scheduled = true
	s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
		ob.scheduled = false
		if len(ob.pending) == 0 {
			// takeRecords or disconnect emptied the queue first.
			return jswani.Undefined(), nil
		}
		records := ob.pending
		ob.pending = nil
		s.call("MutationObserver callback", ob.callback, ob.obj.Val(),
			s.mutationRecordArray(records), ob.obj.Val())
		// DOM changes can move elements across the intersection
		// thresholds; re-evaluate IntersectionObservers at the
		// same checkpoint (Issue #374).
		s.evaluateIntersectionObservers()
		// The same changes can resize elements; re-evaluate
		// ResizeObservers too (Issue #492).
		s.evaluateResizeObservers()
		// Transient registrations end with this delivery: records
		// queued by the callback itself stay queued, but no new
		// changes to the removed nodes are observed.
		kept := ob.regs[:0]
		for _, reg := range ob.regs {
			if !reg.transient {
				kept = append(kept, reg)
			}
		}
		ob.regs = kept
		return jswani.Undefined(), nil
	})
}

// mutationRecordArray builds the JS array of MutationRecord-shaped
// plain objects for records.
func (s *jswaniSession) mutationRecordArray(records []*mutationEvent) jswani.Value {
	vm := s.vm
	wrapNodes := func(nodes []*dom.Node) jswani.Value {
		vals := make([]interface{}, len(nodes))
		for i, n := range nodes {
			vals[i] = s.b.wrap(n)
		}
		return vm.NewArray(vals...).Val()
	}
	nodeOrNull := func(n *dom.Node) jswani.Value {
		if n == nil {
			return jswani.Null()
		}
		return s.b.wrap(n)
	}
	vals := make([]interface{}, len(records))
	for i, rec := range records {
		o := vm.NewObject()
		_ = o.Set("type", rec.Type)
		_ = o.Set("target", s.b.wrap(rec.Target))
		_ = o.Set("addedNodes", wrapNodes(rec.Added))
		_ = o.Set("removedNodes", wrapNodes(rec.Removed))
		_ = o.Set("previousSibling", nodeOrNull(rec.Prev))
		_ = o.Set("nextSibling", nodeOrNull(rec.Next))
		if rec.Type == "attributes" {
			_ = o.Set("attributeName", rec.AttrName)
		} else {
			_ = o.Set("attributeName", jswani.Null())
		}
		if rec.Type == "attributes" && rec.AttrNS != "" {
			_ = o.Set("attributeNamespace", rec.AttrNS)
		} else {
			_ = o.Set("attributeNamespace", jswani.Null())
		}
		if rec.HasOld {
			_ = o.Set("oldValue", rec.OldValue)
		} else {
			_ = o.Set("oldValue", jswani.Null())
		}
		vals[i] = o
	}
	return vm.NewArray(vals...).Val()
}

// --- Notified writers -------------------------------------------------
//
// The mutation paths that cannot reach a docBinding directly (the
// style / classList / dataset helpers and the form-control
// accessors) write attributes through these methods on the
// binding, so their changes are recorded like setAttribute. A nil
// binding or an unset onMutate makes them plain writes, and a write
// that changes nothing queues nothing.

// setAttrMutating is setAttr plus an attributes mutation event.
func (b *docBinding) setAttrMutating(n *dom.Node, name, value string) {
	old, had := n.Attr[name]
	setAttr(n, name, value)
	if b != nil && !had {
		// The attribute set changed: a live NamedNodeMap of n
		// gains an entry.
		b.syncNamedMap(n)
	}
	if b != nil && b.onMutate != nil && (!had || old != value) {
		// A record's attributeName is the attribute's local name;
		// the namespace travels separately as attributeNamespace.
		b.onMutate(&mutationEvent{Type: "attributes", Target: n, AttrName: n.AttrLocalName(name), AttrNS: n.AttrNamespace(name), OldValue: old, HasOld: had})
	}
}

// deleteAttrMutating removes an attribute plus an attributes
// mutation event, when the attribute was present.
func (b *docBinding) deleteAttrMutating(n *dom.Node, name string) {
	old, had := n.Attr[name]
	if !had {
		return
	}
	ns := n.AttrNamespace(name)
	local := n.AttrLocalName(name)
	n.DeleteAttrEntry(name)
	if b != nil {
		// An Attr object for the removed attribute becomes detached.
		b.detachAttr(n, name, old)
		b.syncNamedMap(n)
	}
	if b != nil && b.onMutate != nil {
		b.onMutate(&mutationEvent{Type: "attributes", Target: n, AttrName: local, AttrNS: ns, OldValue: old, HasOld: true})
	}
}

// childListMutating reports a childList event through the binding,
// when anything was actually added or removed.
func (b *docBinding) childListMutating(target *dom.Node, added, removed []*dom.Node, prev, next *dom.Node) {
	if b == nil || b.onMutate == nil || (len(added) == 0 && len(removed) == 0) {
		return
	}
	b.onMutate(&mutationEvent{
		Type: "childList", Target: target, Added: added, Removed: removed, Prev: prev, Next: next,
	})
}

// charDataString converts a value assigned to nodeValue to a string
// ([LegacyNullToEmptyString]): null and undefined become the empty string.
// CharacterData.data does not use it; it stringifies null as "null".
func charDataString(v jswani.Value) string {
	if v.IsZero() || jswani.IsNull(v) || jswani.IsUndefined(v) {
		return ""
	}
	return v.String()
}

// setCharacterDataMutating sets the data of a text or comment node and
// reports the characterData mutation (with the old value) it implies.
func (b *docBinding) setCharacterDataMutating(n *dom.Node, text string) {
	old := n.Text
	n.Text = text
	if b != nil && b.onMutate != nil && old != text {
		b.onMutate(&mutationEvent{Type: "characterData", Target: n, OldValue: old, HasOld: true})
	}
}

// setTextContentMutating is dom.SetTextContent plus the mutation
// events it implies: characterData on a text node itself, and a
// childList replacement (old children removed, the new text node
// added) on any other node.
func (b *docBinding) setTextContentMutating(n *dom.Node, text string) {
	if n.IsText() {
		old := n.Text
		// textContent on a CharacterData node is a replace data
		// (0, length, value) for live ranges (Issue #866).
		if b != nil && b.rangeReplaceData != nil {
			b.rangeReplaceData(n, 0, utf16Len(old), utf16Len(text))
		}
		dom.SetTextContent(n, text)
		if b != nil && b.onMutate != nil && old != text {
			b.onMutate(&mutationEvent{Type: "characterData", Target: n, OldValue: old, HasOld: true})
		}
		return
	}
	old := append([]*dom.Node(nil), n.Children...)
	// Run the NodeIterator pre-remove steps for the old children
	// before SetTextContent clears them in one go (Issue #860).
	b.preRemoveChildren(n)
	dom.SetTextContent(n, text)
	b.childListMutating(n, append([]*dom.Node(nil), n.Children...), old, nil, nil)
}
