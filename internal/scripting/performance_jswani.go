//go:build asagao_js

package scripting

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

type perfEntry struct {
	name      string
	entryType string
	startTime float64
	duration  float64
	detail    jswani.Value // measure detail (nil for marks)
}

// installPerformance exposes the read-only performance object on the global
// scope (performance / window.performance).
func (s *jswaniSession) installPerformance() {
	vm := s.vm
	origin := s.perfOrigin
	timeOrigin := float64(origin.UnixNano()) / float64(time.Millisecond)
	originMs := origin.UnixMilli()

	nowMs := s.perfNowMs

	toEntryObj := s.perfEntryObject

	// Seed the single navigation entry every document has
	// (Issue #711): performance.getEntriesByType("navigation")
	// and a buffered PerformanceObserver both expect it. Its
	// duration stays 0: the session does not time the host load.
	if s.perfEntries == nil {
		navName := ""
		if s.pageURL != nil {
			navName = s.pageURL.String()
		}
		s.perfEntries = []perfEntry{{name: navName, entryType: "navigation", startTime: 0, duration: 0}}
	}

	entriesArray := func(filter func(perfEntry) bool) *jswani.Object {
		var list []perfEntry
		for _, e := range s.perfEntries {
			if filter == nil || filter(e) {
				list = append(list, e)
			}
		}
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].startTime < list[j].startTime
		})
		vals := make([]any, len(list))
		for i, e := range list {
			vals[i] = toEntryObj(e)
		}
		return vm.NewArray(vals...)
	}

	findMarkTime := func(name string) (float64, bool) {
		for i := len(s.perfEntries) - 1; i >= 0; i-- {
			if s.perfEntries[i].entryType == "mark" && s.perfEntries[i].name == name {
				return s.perfEntries[i].startTime, true
			}
		}
		return 0, false
	}

	perf := vm.NewObject()
	s.installTargetMethods(perf, s.newTargetState(perf))
	perf.DefineAccessorProperty("timeOrigin", vm.ToValue(func() float64 { return timeOrigin }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	// performance.now() and Event.timeStamp (newEvent) share one clock
	// coarsened to the same 5µs grid, so a performance.now() taken before
	// an event's construction never exceeds that event's timeStamp.
	perf.Set("now", func() float64 { return math.Floor(nowMs()/0.005) * 0.005 })

	perf.Set("mark", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("performance.mark requires a mark name"))
		}
		name := call.Argument(0).String()
		t := nowMs()
		if len(call.Arguments) >= 2 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
			if obj := call.Argument(1).ToObject(vm); obj != nil {
				if st := obj.Get("startTime"); !st.IsZero() && !jswani.IsUndefined(st) {
					t = st.ToFloat()
				}
			}
		}
		e := perfEntry{name: name, entryType: "mark", startTime: t, duration: 0}
		s.perfEntries = append(s.perfEntries, e)
		s.queuePerfEntry(e)
		return toEntryObj(e).Val()
	})

	perf.Set("measure", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("performance.measure requires a measure name"))
		}
		name := call.Argument(0).String()
		start := 0.0
		end := nowMs()

		resolvePoint := func(v jswani.Value) float64 {
			if jswani.IsNumber(v) {
				return v.ToFloat()
			}
			// A PerformanceMark (or any object carrying a numeric
			// startTime) resolves to that timestamp (Issue #566).
			if o, ok := v.AsObject(); ok {
				if st := o.Get("startTime"); !st.IsZero() && jswani.IsNumber(st) {
					return st.ToFloat()
				}
			}
			markName := v.String()
			if t, ok := findMarkTime(markName); ok {
				return t
			}
			panic(vm.NewTypeError(fmt.Sprintf("SyntaxError: mark %q does not exist", markName)))
		}

		// The options form measure(name, {start, end, duration,
		// detail}): per the User Timing spec an object second
		// argument is always the options dictionary (Issue #566).
		optionsForm := false
		var detailVal jswani.Value
		if len(call.Arguments) >= 2 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
			if opts, ok := call.Argument(1).AsObject(); ok {
				optionsForm = true
				var duration float64
				var hasStart, hasDuration, hasEnd bool
				if d := opts.Get("duration"); !d.IsZero() && !jswani.IsUndefined(d) && !jswani.IsNull(d) {
					duration, hasDuration = d.ToFloat(), true
				}
				if sv := opts.Get("start"); !sv.IsZero() && !jswani.IsUndefined(sv) && !jswani.IsNull(sv) {
					start, hasStart = resolvePoint(sv), true
				}
				if ev := opts.Get("end"); !ev.IsZero() && !jswani.IsUndefined(ev) && !jswani.IsNull(ev) {
					end, hasEnd = resolvePoint(ev), true
				}
				if dv := opts.Get("detail"); !dv.IsZero() && !jswani.IsUndefined(dv) {
					detailVal = dv
				}
				switch {
				case hasStart && hasEnd && hasDuration:
					panic(vm.NewTypeError("performance.measure: start, end and duration cannot all be given"))
				case hasEnd && hasDuration && !hasStart:
					start = end - duration
				case hasDuration && !hasStart && !hasEnd:
					panic(vm.NewTypeError("performance.measure: duration requires a start or an end"))
				case hasDuration && !hasEnd:
					end = start + duration
				case !hasEnd:
					end = nowMs()
				}
			} else {
				start = resolvePoint(call.Argument(1))
			}
		}
		if len(call.Arguments) >= 3 && !jswani.IsUndefined(call.Argument(2)) && !jswani.IsNull(call.Argument(2)) {
			if optionsForm {
				panic(vm.NewTypeError("performance.measure: an end mark cannot be combined with options"))
			}
			end = resolvePoint(call.Argument(2))
		}
		e := perfEntry{name: name, entryType: "measure", startTime: start, duration: end - start, detail: detailVal}
		s.perfEntries = append(s.perfEntries, e)
		s.queuePerfEntry(e)
		return toEntryObj(e).Val()
	})

	clearByType := func(entryType string, call jswani.FunctionCall) {
		hasName := len(call.Arguments) >= 1 && !jswani.IsUndefined(call.Argument(0))
		name := ""
		if hasName {
			name = call.Argument(0).String()
		}
		kept := s.perfEntries[:0]
		for _, e := range s.perfEntries {
			if e.entryType == entryType && (!hasName || e.name == name) {
				continue
			}
			kept = append(kept, e)
		}
		// Copy out: kept aliases the old backing array, which the
		// loop above has already compacted in place, so it is safe
		// to adopt directly.
		s.perfEntries = kept
	}

	perf.Set("clearMarks", func(call jswani.FunctionCall) jswani.Value {
		clearByType("mark", call)
		return jswani.Undefined()
	})
	perf.Set("clearMeasures", func(call jswani.FunctionCall) jswani.Value {
		clearByType("measure", call)
		return jswani.Undefined()
	})
	perf.Set("clearResourceTimings", func() {})
	perf.Set("setResourceTimingBufferSize", func() {})

	perf.Set("getEntries", func() jswani.Value {
		return entriesArray(nil).Val()
	})
	perf.Set("getEntriesByType", func(call jswani.FunctionCall) jswani.Value {
		typ := ""
		if len(call.Arguments) > 0 {
			typ = call.Argument(0).String()
		}
		return entriesArray(func(e perfEntry) bool { return e.entryType == typ }).Val()
	})
	perf.Set("getEntriesByName", func(call jswani.FunctionCall) jswani.Value {
		name := ""
		if len(call.Arguments) > 0 {
			name = call.Argument(0).String()
		}
		hasType := len(call.Arguments) >= 2 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1))
		typ := ""
		if hasType {
			typ = call.Argument(1).String()
		}
		return entriesArray(func(e perfEntry) bool {
			return e.name == name && (!hasType || e.entryType == typ)
		}).Val()
	})

	// Legacy PerformanceTiming object used by analytics and older scripts.
	timing := vm.NewObject()
	for _, field := range []string{
		"navigationStart", "fetchStart", "domainLookupStart", "domainLookupEnd",
		"connectStart", "connectEnd", "requestStart", "responseStart", "responseEnd",
		"domLoading", "domInteractive", "domContentLoadedEventStart", "domContentLoadedEventEnd",
		"domComplete", "loadEventStart", "loadEventEnd",
	} {
		val := originMs
		timing.DefineAccessorProperty(field, vm.ToValue(func() int64 { return val }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	for _, field := range []string{
		"unloadEventStart", "unloadEventEnd", "redirectStart", "redirectEnd", "secureConnectionStart",
	} {
		timing.DefineAccessorProperty(field, vm.ToValue(func() int64 { return 0 }),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	perf.DefineAccessorProperty("timing", vm.ToValue(func() jswani.Value { return timing.Val() }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	// Legacy PerformanceNavigation object.
	nav := vm.NewObject()
	nav.Set("TYPE_NAVIGATE", 0)
	nav.Set("TYPE_RELOAD", 1)
	nav.Set("TYPE_BACK_FORWARD", 2)
	nav.Set("TYPE_RESERVED", 255)
	nav.DefineAccessorProperty("type", vm.ToValue(func() int { return 0 }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	nav.DefineAccessorProperty("redirectCount", vm.ToValue(func() int { return 0 }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	perf.DefineAccessorProperty("navigation", vm.ToValue(func() jswani.Value { return nav.Val() }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	perf.Set("toJSON", func() *jswani.Object {
		j := vm.NewObject()
		j.Set("timeOrigin", timeOrigin)
		j.Set("timing", timing)
		j.Set("navigation", nav)
		return j
	})

	// The Performance interface: its prototype carries the same methods
	// as the instance (the closures ignore this), so grumi-style
	// Performance.prototype.getEntriesByType works (Issue #787).
	perfProto := s.illegalConstructor("Performance")
	for _, name := range []string{"now", "mark", "measure", "clearMarks", "clearMeasures",
		"clearResourceTimings", "setResourceTimingBufferSize", "getEntries",
		"getEntriesByType", "getEntriesByName", "toJSON"} {
		_ = perfProto.Set(name, perf.Get(name))
	}
	_ = perfProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("Performance"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	perf.SetPrototype(perfProto)

	vm.GlobalObject().DefineAccessorProperty("performance", vm.ToValue(func() jswani.Value { return perf.Val() }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	s.installPerformanceObserver()
}

// perfEntryObject builds the JS PerformanceEntry object for one
// stored entry. It is shared by performance.getEntries* and by
// PerformanceObserverEntryList (Issue #711).
func (s *jswaniSession) perfEntryObject(e perfEntry) *jswani.Object {
	vm := s.vm
	o := vm.NewObject()
	o.Set("name", e.name)
	o.Set("entryType", e.entryType)
	o.Set("startTime", e.startTime)
	o.Set("duration", e.duration)
	if e.entryType == "measure" {
		if !e.detail.IsZero() {
			o.Set("detail", e.detail)
		} else {
			o.Set("detail", jswani.Null())
		}
	}
	if e.entryType == "navigation" {
		o.Set("initiatorType", "navigation")
		o.Set("type", "navigate")
		o.Set("redirectCount", 0)
		o.Set("workerStart", 0)
		o.Set("redirectStart", 0)
		o.Set("redirectEnd", 0)
		o.Set("fetchStart", 0)
		o.Set("domainLookupStart", 0)
		o.Set("domainLookupEnd", 0)
		o.Set("connectStart", 0)
		o.Set("connectEnd", 0)
		o.Set("requestStart", 0)
		o.Set("responseStart", 0)
		o.Set("responseEnd", e.duration)
		o.Set("domInteractive", 0)
		o.Set("domContentLoadedEventStart", 0)
		o.Set("domContentLoadedEventEnd", 0)
		o.Set("domComplete", 0)
		o.Set("loadEventStart", 0)
		o.Set("loadEventEnd", 0)
		o.Set("unloadEventStart", 0)
		o.Set("unloadEventEnd", 0)
		o.Set("nextHopProtocol", "")
		o.Set("serverTiming", vm.NewArray())
	}
	o.Set("toJSON", func() *jswani.Object {
		j := vm.NewObject()
		j.Set("name", e.name)
		j.Set("entryType", e.entryType)
		j.Set("startTime", e.startTime)
		j.Set("duration", e.duration)
		return j
	})
	return o
}
