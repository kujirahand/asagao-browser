//go:build asagao_js

package scripting

import (
	"strconv"

	"github.com/kujirahand/jswani-go/jswani"
)

// PerformanceObserver (Issue #711). performance itself (PR #73)
// shipped without the observer constructor, and MediaWiki's
// experiment-enrollment code on Wikipedia references the bare
// identifier, so every Wikipedia page logged
// "ReferenceError: PerformanceObserver is not defined" (twice, via
// jQuery.Deferred) even though the page otherwise worked.
//
// This implements the core of the Performance Timeline spec:
//   - new PerformanceObserver(callback), with a TypeError for a
//     non-function callback
//   - observe({entryTypes: [...]}) and observe({type, buffered})
//   - disconnect() and takeRecords()
//   - PerformanceObserver.supportedEntryTypes
//   - delivery of mark / measure entries created through
//     performance.mark() / performance.measure(), plus the seeded
//     navigation entry, as one microtask callback per checkpoint
//     with a PerformanceObserverEntryList
//     (getEntries / getEntriesByType / getEntriesByName)
//
// Simplifications against the spec:
//   - supportedEntryTypes honestly lists only the types this
//     engine produces ("mark", "measure", "navigation"). Observing
//     any other type ("resource", "paint", "longtask", ...) is
//     accepted and simply never delivers, instead of throwing:
//     real-world feature-detect code must not be killed by the
//     observer for a type it cannot serve.
//   - observe() options beyond entryTypes / type / buffered
//     (durationThreshold, droppedEntriesCount thresholds) are
//     accepted and ignored; droppedEntriesCount is always 0
//     because the per-observer queue is unbounded.
//   - A second observe() call adds to the observed type set
//     instead of following the spec's single-observation-type
//     state machine.

// perfObsStateSym keys the observer state of a PerformanceObserver object.
var perfObsStateSym = jswani.NewSymbol("asagao.performanceObserver")

// perfSupportedEntryTypes are the entry types this engine produces.
var perfSupportedEntryTypes = []string{"mark", "measure", "navigation"}

type perfObserver struct {
	callback  jswani.Callable
	obj       *jswani.Object
	types     map[string]bool
	pending   []perfEntry
	scheduled bool
	active    bool
}

func (s *jswaniSession) installPerformanceObserver() {
	vm := s.vm
	proto := vm.NewObject()
	_ = proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("PerformanceObserver"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.perfObsProto = proto

	stateOf := func(v jswani.Value) *perfObserver {
		if o, ok := v.AsObject(); ok && o != nil {
			if sv := o.GetSymbol(perfObsStateSym); !sv.IsZero() {
				if ob, ok := sv.Export().(*perfObserver); ok {
					return ob
				}
			}
		}
		panic(vm.NewTypeError("Illegal invocation"))
	}
	method := func(name string, f func(jswani.FunctionCall, *perfObserver) jswani.Value) {
		_ = proto.Set(name, func(call jswani.FunctionCall) jswani.Value {
			return f(call, stateOf(call.This))
		})
	}

	method("observe", func(call jswani.FunctionCall, ob *perfObserver) jswani.Value {
		opts := call.Argument(0)
		if opts.IsZero() || jswani.IsUndefined(opts) || jswani.IsNull(opts) {
			panic(vm.NewTypeError("PerformanceObserver.observe: an observe() call must include either entryTypes or type arguments"))
		}
		obj, ok := opts.AsObject()
		if !ok {
			panic(vm.NewTypeError("PerformanceObserver.observe: options must be an object"))
		}
		var types []string
		buffered := false
		if bv := obj.Get("buffered"); !bv.IsZero() && !jswani.IsUndefined(bv) {
			buffered = bv.ToBoolean()
		}
		entryTypes := obj.Get("entryTypes")
		typ := obj.Get("type")
		hasEntryTypes := !entryTypes.IsZero() && !jswani.IsUndefined(entryTypes) && !jswani.IsNull(entryTypes)
		hasType := !typ.IsZero() && !jswani.IsUndefined(typ) && !jswani.IsNull(typ) && typ.String() != ""
		switch {
		case hasEntryTypes && hasType:
			panic(vm.NewTypeError("PerformanceObserver.observe: an observe() call must not include both entryTypes and type arguments"))
		case hasEntryTypes:
			arr, ok := entryTypes.AsObject()
			if !ok {
				panic(vm.NewTypeError("PerformanceObserver.observe: entryTypes must be an array"))
			}
			types = perfEntryTypeList(arr)
			if len(types) == 0 {
				panic(vm.NewTypeError("PerformanceObserver.observe: an observe() call must include either entryTypes or type arguments"))
			}
		case hasType:
			types = []string{typ.String()}
		default:
			panic(vm.NewTypeError("PerformanceObserver.observe: an observe() call must include either entryTypes or type arguments"))
		}
		if ob.types == nil {
			ob.types = make(map[string]bool)
		}
		for _, t := range types {
			ob.types[t] = true
		}
		ob.active = true
		if !ob.registeredIn(s) {
			s.perfObservers = append(s.perfObservers, ob)
		}
		if buffered {
			want := make(map[string]bool, len(types))
			for _, ty := range types {
				want[ty] = true
			}
			queued := false
			for _, e := range s.perfEntries {
				if !want[e.entryType] || perfEntryIn(ob.pending, e) {
					continue
				}
				ob.pending = append(ob.pending, e)
				queued = true
			}
			if queued {
				s.queuePerfDelivery(ob)
			}
		}
		return jswani.Undefined()
	})
	method("disconnect", func(call jswani.FunctionCall, ob *perfObserver) jswani.Value {
		ob.active = false
		ob.types = make(map[string]bool)
		ob.pending = nil
		s.unregisterPerfObserver(ob)
		return jswani.Undefined()
	})
	method("takeRecords", func(call jswani.FunctionCall, ob *perfObserver) jswani.Value {
		records := ob.pending
		ob.pending = nil
		return s.perfEntryArray(records)
	})

	ctor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		callback, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("PerformanceObserver: callback is not a function"))
		}
		o := call.This
		ob := &perfObserver{
			callback: callback,
			obj:      o,
			types:    make(map[string]bool),
		}
		_ = o.DefineDataPropertySymbol(perfObsStateSym, vm.ToValue(ob),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
		_ = o.DefineAccessorProperty("droppedEntriesCount",
			vm.ToValue(func() int { return 0 }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		return o
	}).ToObject(vm)
	_ = ctor.Set("prototype", proto)
	_ = proto.Set("constructor", ctor)

	supported := make([]any, len(perfSupportedEntryTypes))
	for i, t := range perfSupportedEntryTypes {
		supported[i] = t
	}
	_ = ctor.DefineDataProperty("supportedEntryTypes", vm.NewArray(supported...).Val(),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = vm.Set("PerformanceObserver", ctor)

	// PerformanceEntry and PerformanceObserverEntryList exist as
	// globals in browsers (abstract interfaces; constructing them
	// directly is an illegal constructor). Entry and list objects
	// here are plain objects, so instanceof against these does not
	// hold — documented in docs/unsupported.
	for _, name := range []string{"PerformanceEntry", "PerformanceObserverEntryList"} {
		name := name
		stub := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
			panic(vm.NewTypeError(name + ": Illegal constructor"))
		}).ToObject(vm)
		stubProto := vm.NewObject()
		_ = stubProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue(name),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = stub.Set("prototype", stubProto)
		_ = stubProto.Set("constructor", stub)
		_ = vm.Set(name, stub)
	}
}

// perfEntryTypeList reads a JS array of entry type strings.
func perfEntryTypeList(arr *jswani.Object) []string {
	n := arr.Get("length").ToInteger()
	types := make([]string, 0, n)
	for i := int64(0); i < n; i++ {
		v := arr.Get(intToIndex(i))
		if v.IsZero() || jswani.IsUndefined(v) {
			continue
		}
		types = append(types, v.String())
	}
	return types
}

func intToIndex(i int64) string {
	// jswani Object.Get takes a string key; array indices are the
	// decimal form.
	return strconv.FormatInt(i, 10)
}

func (ob *perfObserver) registeredIn(s *jswaniSession) bool {
	for _, x := range s.perfObservers {
		if x == ob {
			return true
		}
	}
	return false
}

func (s *jswaniSession) unregisterPerfObserver(ob *perfObserver) {
	for i, x := range s.perfObservers {
		if x == ob {
			s.perfObservers = append(s.perfObservers[:i:i], s.perfObservers[i+1:]...)
			return
		}
	}
}

// queuePerfEntry offers one new performance entry to every active
// observer watching its type.
func (s *jswaniSession) queuePerfEntry(e perfEntry) {
	for _, ob := range s.perfObservers {
		if !ob.active || !ob.types[e.entryType] {
			continue
		}
		ob.pending = append(ob.pending, e)
		s.queuePerfDelivery(ob)
	}
}

func (s *jswaniSession) queuePerfDelivery(ob *perfObserver) {
	if ob.scheduled {
		return
	}
	ob.scheduled = true
	s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
		ob.scheduled = false
		if len(ob.pending) == 0 {
			return jswani.Undefined(), nil
		}
		entries := ob.pending
		ob.pending = nil
		list := s.perfEntryListObject(entries)
		opts := s.vm.NewObject()
		_ = opts.Set("droppedEntriesCount", 0)
		s.call("PerformanceObserver callback", ob.callback, ob.obj.Val(), list.Val(), ob.obj.Val(), opts.Val())
		return jswani.Undefined(), nil
	})
}

// perfEntryListObject builds a PerformanceObserverEntryList over a
// fixed snapshot of entries.
func (s *jswaniSession) perfEntryListObject(entries []perfEntry) *jswani.Object {
	vm := s.vm
	snapshot := append([]perfEntry(nil), entries...)
	o := vm.NewObject()
	_ = o.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("PerformanceObserverEntryList"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	o.Set("getEntries", func() jswani.Value {
		return s.perfEntryArray(snapshot)
	})
	o.Set("getEntriesByType", func(call jswani.FunctionCall) jswani.Value {
		typ := ""
		if len(call.Arguments) > 0 {
			typ = call.Argument(0).String()
		}
		var out []perfEntry
		for _, e := range snapshot {
			if e.entryType == typ {
				out = append(out, e)
			}
		}
		return s.perfEntryArray(out)
	})
	o.Set("getEntriesByName", func(call jswani.FunctionCall) jswani.Value {
		name := ""
		if len(call.Arguments) > 0 {
			name = call.Argument(0).String()
		}
		hasType := len(call.Arguments) >= 2 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1))
		typ := ""
		if hasType {
			typ = call.Argument(1).String()
		}
		var out []perfEntry
		for _, e := range snapshot {
			if e.name == name && (!hasType || e.entryType == typ) {
				out = append(out, e)
			}
		}
		return s.perfEntryArray(out)
	})
	return o
}

func (s *jswaniSession) perfEntryArray(entries []perfEntry) jswani.Value {
	vals := make([]any, len(entries))
	for i, e := range entries {
		vals[i] = s.perfEntryObject(e)
	}
	return s.vm.NewArray(vals...).Val()
}

// perfEntryIn reports whether an equal entry is already in list
// (used to keep a repeated buffered observe() from delivering the
// same past entry twice).
func perfEntryIn(list []perfEntry, e perfEntry) bool {
	for _, x := range list {
		if x.name == e.name && x.entryType == e.entryType &&
			x.startTime == e.startTime && x.duration == e.duration {
			return true
		}
	}
	return false
}
