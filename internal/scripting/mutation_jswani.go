//go:build asagao_js

package scripting

import (
	"sort"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// MutationObserver (Issue #391). Cookpad's bundle — like most
// frameworks and analytics libraries — dies with a ReferenceError
// when the constructor is missing, so this implements the API:
// observe / disconnect / takeRecords over childList, attributes
// and characterData, with subtree, attributeFilter and the
// oldValue options. Records are delivered as one batched call per
// observer at a microtask checkpoint. Delivery rides the engine's
// promise job queue through the Promise intrinsics captured at
// install time (before any page script can replace them, Issue
// #365): the spec's single microtask queue orders deliveries
// against promise continuations, which the session's own
// queueMicrotask queue cannot do (Issue #866). When the
// intrinsics are unavailable the session queue is the fallback.
//
// Transient registered observers follow the spec's source model:
// a transient registration's source is the normal registration it
// derives from, and one created from another transient one carries
// that original source over, so re-observing the original target
// removes the whole chain; a node gets at most one transient
// registration per source; and observe() removes the transient
// registrations whose source is the registration it replaces.
//
// Simplifications against the spec: internal characterData writes
// that are not the spec's replace-data operation (the normalize
// merge and the splitText tail cut) queue no record when the data
// is unchanged, where replace data itself always queues one.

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
	// id identifies a normal (non-transient) registration among
	// its observer's registrations. It is kept when observe()
	// replaces the options, so the registration stays the source
	// of the transient registrations created from it. Transient
	// registrations have no id of their own (0).
	id int64
	// transient marks a registration created for a node removed
	// from an observed subtree: it lives only until the observer's
	// next delivery, so changes made to the removed node before
	// that checkpoint are still reported (the spec's transient
	// registered observers).
	transient bool
	// source is, for a transient registration, the id of the
	// normal registration it derives from (the spec's source). A
	// transient registration created from another transient one
	// carries the original source over.
	source int64
}

type mutationObserver struct {
	callback jswani.Callable
	obj      *jswani.Object
	regs     []mutationRegistration
	// regSeq numbers the observer's normal registrations (their id).
	regSeq  int64
	pending []*mutationEvent
	// creation is the observer's creation index: the notify
	// delivers the pending mutation observers in creation order
	// (DOM 4.3, Issue #956).
	creation int64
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
		// Re-observing a target replaces its registration (DOM 4.3.1
		// observe()): first the transient registrations whose source is
		// that registration are removed, then its options are replaced.
		// It keeps its id, and transient registrations from other
		// sources remain.
		var id int64
		for _, reg := range ob.regs {
			if reg.target == target && !reg.transient {
				id = reg.id
				break
			}
		}
		if id != 0 {
			kept := ob.regs[:0]
			for _, reg := range ob.regs {
				if !reg.transient || reg.source != id {
					kept = append(kept, reg)
				}
			}
			clear(ob.regs[len(kept):])
			ob.regs = kept
			for i := range ob.regs {
				if ob.regs[i].id == id && !ob.regs[i].transient {
					ob.regs[i].options = opts
					break
				}
			}
			return jswani.Undefined()
		}
		ob.regSeq++
		ob.regs = append(ob.regs, mutationRegistration{target: target, options: opts, id: ob.regSeq})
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
		s.mutCreationSeq++
		ob := &mutationObserver{callback: cb, obj: o, creation: s.mutCreationSeq}
		_ = o.DefineDataPropertySymbol(moStateSym, vm.ToValue(ob),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
		return o
	}).ToObject(vm)
	_ = ctor.Set("prototype", proto)
	_ = proto.Set("constructor", ctor)
	_ = vm.Set("MutationObserver", ctor)

	// MutationRecord is an illegal constructor; records are
	// instances of it (see mutationRecordArray), which is what
	// `record instanceof MutationRecord` checks (Issue #866).
	recordProto := vm.NewObject()
	_ = recordProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("MutationRecord"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.mutRecordProto = recordProto
	recordCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		panic(vm.NewTypeError("Illegal constructor"))
	}).ToObject(vm)
	_ = recordCtor.Set("prototype", recordProto)
	_ = recordProto.Set("constructor", recordCtor)
	_ = vm.Set("MutationRecord", recordCtor)

	// Capture the Promise intrinsics now, before any page script
	// runs: mutation delivery is scheduled as a promise job so it
	// orders with the page's own promise continuations in the
	// engine's single job queue (Issue #866). Capturing the
	// functions here keeps delivery working when a page later
	// replaces the global Promise (Issue #365). The stored resolve
	// callable closes over the constructor, which Promise.resolve
	// requires as its receiver.
	if pv := vm.Get("Promise"); !pv.IsZero() && !jswani.IsUndefined(pv) && !jswani.IsNull(pv) {
		if po, ok := pv.AsObject(); ok && po != nil {
			if resolveFn, ok := jswani.AssertFunction(po.Get("resolve")); ok {
				s.mutPromiseResolve = func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
					return resolveFn(pv)
				}
			}
			if protoObj, ok := po.Get("prototype").AsObject(); ok && protoObj != nil {
				if thenFn, ok := jswani.AssertFunction(protoObj.Get("then")); ok {
					s.mutPromiseThen = thenFn
				}
			}
		}
	}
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
// when the corresponding flag is not given. The implication is by
// presence, not truthiness: {attributeOldValue: false} alone still
// turns attributes on (the old value is simply not recorded).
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
	if !has("attributes") && (has("attributeOldValue") || has("attributeFilter")) {
		opts.attributes = true
	}
	if !has("characterData") && has("characterDataOldValue") {
		opts.characterData = true
	}
	if !opts.childList && !opts.attributes && !opts.characterData {
		panic(vm.NewTypeError("MutationObserver.observe: at least one of childList, attributes or characterData must be true"))
	}
	return opts
}

// recordMutation is docBinding.onMutate: it queues ev on every
// observer with a matching registration (at most one record per
// observer per event) and queues the notify mutation observers
// microtask when any observer received a record.
func (s *jswaniSession) recordMutation(ev *mutationEvent) {
	s.stylesDirty = true
	if ev != nil {
		s.docMutations++
	}
	if ev == nil || ev.Target == nil {
		return
	}
	// The same funnels that feed MutationObserver are where a
	// script-driven iframe navigation starts (Issue #866).
	s.noteFrameNav(ev)
	// Adding an async attribute clears a script's force async flag, so
	// removing it again leaves async false (Issue #907). A removal
	// implies the attribute was there, so either event clears it.
	if ev.Type == "attributes" && ev.AttrNS == "" && ev.AttrName == "async" && ev.Target.Tag == "script" {
		ev.Target.ScriptNotForceAsync = true
	}
	queued := false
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
		s.markPending(ob)
		queued = true
	}
	if queued {
		s.queueMutationNotify()
	}
	// The same funnel finds the elements whose style may have
	// changed, for the transition / animation events (Issue #896).
	s.noteAnimMutations(ev)
}

// addTransientRegs gives ob a transient registration on each node
// removed by ev, for every subtree registration that covered the
// removal's parent: changes to the removed nodes made before the
// next delivery are still reported, as the spec's transient
// registered observers require. Each carries the options and the
// source of the registration it derives from (a transient one
// passes its own source on), and a removed node gets one per
// source, so registrations with different options covering the
// same removal each keep observing it. The registrations end at
// the observer's own delivery, before its callback runs (see
// deliverMutationObservers).
func (s *jswaniSession) addTransientRegs(ob *mutationObserver, ev *mutationEvent) {
	for i := range ob.regs {
		// A copy: appending below may move ob.regs.
		reg := ob.regs[i]
		if !reg.options.subtree {
			continue
		}
		if ev.Target != reg.target && !isDescendantOf(ev.Target, reg.target) {
			continue
		}
		source := reg.id
		if reg.transient {
			source = reg.source
		}
		for _, removed := range ev.Removed {
			found := false
			for j := range ob.regs {
				if ob.regs[j].transient && ob.regs[j].target == removed && ob.regs[j].source == source {
					found = true
					break
				}
			}
			if !found {
				ob.regs = append(ob.regs, mutationRegistration{
					target: removed, options: reg.options, transient: true, source: source,
				})
				// An observer with transient registered observers is
				// a pending mutation observer even with an empty
				// record queue (DOM 4.3).
				s.markPending(ob)
				// Schedule the notify microtask even when no record was
				// queued for ob, so the transient registration ends at
				// the next checkpoint (DOM 4.3). queueMutationNotify
				// deduplicates via mutNotifyQueued.
				s.queueMutationNotify()
			}
		}
	}
}

// markPending adds ob to the pending mutation observers: the set
// the next notify mutation observers takes and empties (DOM 4.3).
func (s *jswaniSession) markPending(ob *mutationObserver) {
	if s.mutPending == nil {
		s.mutPending = map[*mutationObserver]bool{}
	}
	s.mutPending[ob] = true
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

// queueMutationNotify queues the session's single "notify mutation
// observers" microtask (deliverMutationObservers) as a promise job,
// once until it runs: it must run in enqueue order against the
// page's own promise continuations (a mutation made before a
// Promise.resolve().then(...) is delivered before that continuation
// runs). The captured Promise intrinsics provide that ordering;
// without them the session microtask queue is the fallback.
func (s *jswaniSession) queueMutationNotify() {
	if s.mutNotifyQueued {
		return
	}
	s.mutNotifyQueued = true
	if s.mutPromiseResolve != nil && s.mutPromiseThen != nil {
		if p, err := s.mutPromiseResolve(jswani.Undefined()); err == nil && !p.IsZero() {
			cb := s.vm.ToValue(func(jswani.FunctionCall) jswani.Value {
				s.deliverMutationObservers()
				return jswani.Undefined()
			})
			if _, err := s.mutPromiseThen(p, cb); err == nil {
				return
			}
		}
	}
	s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
		s.deliverMutationObservers()
		return jswani.Undefined(), nil
	})
}

// deliverMutationObservers is the DOM's "notify mutation observers"
// (DOM 4.3, Issue #956): it takes the signal slots and the pending
// mutation observers, both fixed at the start and emptied before any
// callback runs, and walks the observers in creation order. Each
// observer's records are taken at its own turn, so records an earlier
// callback queued for a later observer in the list are delivered in
// the same round, and disconnect() / takeRecords() from an earlier
// callback take effect. Only after all callbacks does it fire
// slotchange for the taken slots, so slots signalled by a callback
// wait for the next notify.
func (s *jswaniSession) deliverMutationObservers() {
	s.mutNotifyQueued = false
	batch := s.takeSlotSignals()
	// The notify list is the pending mutation observers, fixed
	// here and emptied before any callback runs: an observer that
	// was not pending now is not delivered this round even if an
	// earlier callback queues records for it (they wait for the
	// next round), and transient cleanup below reaches only the
	// observers in this list.
	notifyList := make([]*mutationObserver, 0, len(s.mutPending))
	for ob := range s.mutPending {
		notifyList = append(notifyList, ob)
	}
	s.mutPending = map[*mutationObserver]bool{}
	sort.Slice(notifyList, func(i, j int) bool {
		return notifyList[i].creation < notifyList[j].creation
	})
	delivered := false
	for _, ob := range notifyList {
		records := ob.pending
		ob.pending = nil
		// Transient registrations end at the observer's own delivery,
		// before its callback runs, whatever their source (DOM 4.3
		// removes every transient registered observer of the
		// observer here): records queued by the callback itself stay
		// queued, but no new changes to the removed nodes are
		// observed. The normal registrations, and so their ids,
		// remain.
		kept := ob.regs[:0]
		for _, reg := range ob.regs {
			if !reg.transient {
				kept = append(kept, reg)
			}
		}
		clear(ob.regs[len(kept):])
		ob.regs = kept
		if len(records) == 0 {
			continue
		}
		s.call("MutationObserver callback", ob.callback, ob.obj.Val(),
			s.mutationRecordArray(records), ob.obj.Val())
		delivered = true
	}
	s.fireSlotChanges(batch)
	if delivered {
		// DOM changes can move elements across the intersection
		// thresholds; re-evaluate IntersectionObservers at the
		// same checkpoint (Issue #374).
		s.evaluateIntersectionObservers()
		// The same changes can resize elements; re-evaluate
		// ResizeObservers too (Issue #492).
		s.evaluateResizeObservers()
	}
}

// mutationRecordArray builds the JS array of MutationRecord
// instances for records: plain objects whose prototype is
// MutationRecord.prototype, so instanceof and
// Object.prototype.toString behave per spec.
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
		if s.mutRecordProto != nil {
			_ = o.SetPrototype(s.mutRecordProto)
		}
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
// binding or an unset onMutate makes them plain writes. Attribute
// writes and the spec's replace-data operation queue a record
// even when the value is unchanged: the spec's algorithms queue
// unconditionally, and only the internal characterData merges
// (normalize, splitText) keep a change check.

// setAttrMutating is setAttr plus an attributes mutation event.
// The event is queued even when the new value equals the old:
// the spec's "set an attribute value" queues a record for every
// call, which is also what makes classList.add of a present token
// or classList.replace(x, x) observable (Issue #866).
func (b *docBinding) setAttrMutating(n *dom.Node, name, value string) {
	old, had := n.Attr[name]
	setAttr(n, name, value)
	if b != nil && !had {
		// The attribute set changed: a live NamedNodeMap of n
		// gains an entry.
		b.syncNamedMap(n)
	}
	if b != nil && b.onMutate != nil {
		// A record's attributeName is the attribute's local name;
		// the namespace travels separately as attributeNamespace.
		ev := &mutationEvent{Type: "attributes", Target: n, AttrName: n.AttrLocalName(name), AttrNS: n.AttrNamespace(name), OldValue: old, HasOld: had}
		b.onMutate(ev)
		// A slot or name attribute can change slot assignment
		// (Issue #956).
		b.noteSlotChange(ev)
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
		ev := &mutationEvent{Type: "attributes", Target: n, AttrName: local, AttrNS: ns, OldValue: old, HasOld: true}
		b.onMutate(ev)
		b.noteSlotChange(ev)
	}
}

// childListMutating reports a childList event through the binding,
// when anything was actually added or removed.
func (b *docBinding) childListMutating(target *dom.Node, added, removed []*dom.Node, prev, next *dom.Node) {
	if b == nil || b.onMutate == nil || (len(added) == 0 && len(removed) == 0) {
		return
	}
	ev := &mutationEvent{
		Type: "childList", Target: target, Added: added, Removed: removed, Prev: prev, Next: next,
	}
	b.onMutate(ev)
	// Inserting or removing children can change slot assignment
	// (Issue #956).
	b.noteSlotChange(ev)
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
// reports the characterData mutation (with the old value) it implies,
// when the data actually changed. Internal merges (normalize,
// splitText) use this form.
func (b *docBinding) setCharacterDataMutating(n *dom.Node, text string) {
	b.setCharacterDataMode(n, text, false)
}

// setCharacterDataMutatingAlways is the spec's replace-data
// operation (the data setter, appendData / insertData /
// deleteData / replaceData, nodeValue and textContent on a
// CharacterData node): it queues a characterData record even when
// the resulting data is unchanged — deleteData(0, 0) is observable
// (Issue #866).
func (b *docBinding) setCharacterDataMutatingAlways(n *dom.Node, text string) {
	b.setCharacterDataMode(n, text, true)
}

func (b *docBinding) setCharacterDataMode(n *dom.Node, text string, always bool) {
	old := n.Text
	n.Text = text
	if b != nil && b.onMutate != nil && (always || old != text) {
		b.onMutate(&mutationEvent{Type: "characterData", Target: n, OldValue: old, HasOld: true})
	}
}

// setTextContentMutating is dom.SetTextContent plus the mutation
// events it implies: characterData on a text node itself, and a
// childList replacement (old children removed, the new text node
// added) on any other node.
func (b *docBinding) setTextContentMutating(n *dom.Node, text string) {
	if n.IsText() || n.Tag == commentTag || n.Tag == piTag {
		// textContent on a CharacterData node is a replace data
		// (0, length, value) for live ranges (Issue #866), and
		// replace data queues its record even when the value is
		// unchanged.
		if b != nil && b.rangeReplaceData != nil {
			b.rangeReplaceData(n, 0, utf16Len(n.Text), utf16Len(text))
		}
		b.setCharacterDataMutatingAlways(n, text)
		return
	}
	old := append([]*dom.Node(nil), n.Children...)
	// Run the NodeIterator pre-remove steps for the old children
	// before SetTextContent clears them in one go (Issue #860).
	b.preRemoveChildren(n)
	dom.SetTextContent(n, text)
	b.childListMutating(n, append([]*dom.Node(nil), n.Children...), old, nil, nil)
	b.syncChildList(n)
}
