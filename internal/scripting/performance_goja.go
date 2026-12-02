//go:build asagao_js

package scripting

import (
	"fmt"
	"sort"
	"time"

	"github.com/dop251/goja"
)

type perfEntry struct {
	name      string
	entryType string
	startTime float64
	duration  float64
}

// installPerformance exposes the read-only performance object on the global
// scope (performance / window.performance).
func (s *gojaSession) installPerformance() {
	vm := s.vm
	origin := s.clk.Now()
	timeOrigin := float64(origin.UnixNano()) / float64(time.Millisecond)
	originMs := origin.UnixMilli()

	var entries []perfEntry

	nowMs := func() float64 {
		d := float64(s.clk.Now().Sub(origin)) / float64(time.Millisecond)
		if d < 0 {
			return 0
		}
		return d
	}

	toEntryObj := func(e perfEntry) *goja.Object {
		o := vm.NewObject()
		o.Set("name", e.name)
		o.Set("entryType", e.entryType)
		o.Set("startTime", e.startTime)
		o.Set("duration", e.duration)
		o.Set("toJSON", func() *goja.Object {
			j := vm.NewObject()
			j.Set("name", e.name)
			j.Set("entryType", e.entryType)
			j.Set("startTime", e.startTime)
			j.Set("duration", e.duration)
			return j
		})
		return o
	}

	entriesArray := func(filter func(perfEntry) bool) *goja.Object {
		var list []perfEntry
		for _, e := range entries {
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
		for i := len(entries) - 1; i >= 0; i-- {
			if entries[i].entryType == "mark" && entries[i].name == name {
				return entries[i].startTime, true
			}
		}
		return 0, false
	}

	perf := vm.NewObject()
	perf.DefineAccessorProperty("timeOrigin", vm.ToValue(func() float64 { return timeOrigin }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	perf.Set("now", func() float64 { return nowMs() })

	perf.Set("mark", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("performance.mark requires a mark name"))
		}
		name := call.Argument(0).String()
		t := nowMs()
		if len(call.Arguments) >= 2 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			if obj := call.Argument(1).ToObject(vm); obj != nil {
				if st := obj.Get("startTime"); st != nil && !goja.IsUndefined(st) {
					t = st.ToFloat()
				}
			}
		}
		e := perfEntry{name: name, entryType: "mark", startTime: t, duration: 0}
		entries = append(entries, e)
		return toEntryObj(e)
	})

	perf.Set("measure", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("performance.measure requires a measure name"))
		}
		name := call.Argument(0).String()
		start := 0.0
		end := nowMs()

		resolvePoint := func(v goja.Value) float64 {
			if goja.IsNumber(v) {
				return v.ToFloat()
			}
			markName := v.String()
			if t, ok := findMarkTime(markName); ok {
				return t
			}
			panic(vm.NewTypeError(fmt.Sprintf("SyntaxError: mark %q does not exist", markName)))
		}

		if len(call.Arguments) >= 2 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			start = resolvePoint(call.Argument(1))
		}
		if len(call.Arguments) >= 3 && !goja.IsUndefined(call.Argument(2)) && !goja.IsNull(call.Argument(2)) {
			end = resolvePoint(call.Argument(2))
		}
		e := perfEntry{name: name, entryType: "measure", startTime: start, duration: end - start}
		entries = append(entries, e)
		return toEntryObj(e)
	})

	clearByType := func(entryType string, call goja.FunctionCall) {
		hasName := len(call.Arguments) >= 1 && !goja.IsUndefined(call.Argument(0))
		name := ""
		if hasName {
			name = call.Argument(0).String()
		}
		kept := entries[:0]
		for _, e := range entries {
			if e.entryType == entryType && (!hasName || e.name == name) {
				continue
			}
			kept = append(kept, e)
		}
		entries = kept
	}

	perf.Set("clearMarks", func(call goja.FunctionCall) goja.Value {
		clearByType("mark", call)
		return goja.Undefined()
	})
	perf.Set("clearMeasures", func(call goja.FunctionCall) goja.Value {
		clearByType("measure", call)
		return goja.Undefined()
	})
	perf.Set("clearResourceTimings", func() {})
	perf.Set("setResourceTimingBufferSize", func() {})

	perf.Set("getEntries", func() goja.Value {
		return entriesArray(nil)
	})
	perf.Set("getEntriesByType", func(call goja.FunctionCall) goja.Value {
		typ := ""
		if len(call.Arguments) > 0 {
			typ = call.Argument(0).String()
		}
		return entriesArray(func(e perfEntry) bool { return e.entryType == typ })
	})
	perf.Set("getEntriesByName", func(call goja.FunctionCall) goja.Value {
		name := ""
		if len(call.Arguments) > 0 {
			name = call.Argument(0).String()
		}
		hasType := len(call.Arguments) >= 2 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1))
		typ := ""
		if hasType {
			typ = call.Argument(1).String()
		}
		return entriesArray(func(e perfEntry) bool {
			return e.name == name && (!hasType || e.entryType == typ)
		})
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
			nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	for _, field := range []string{
		"unloadEventStart", "unloadEventEnd", "redirectStart", "redirectEnd", "secureConnectionStart",
	} {
		timing.DefineAccessorProperty(field, vm.ToValue(func() int64 { return 0 }),
			nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	perf.DefineAccessorProperty("timing", vm.ToValue(func() goja.Value { return timing }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	// Legacy PerformanceNavigation object.
	nav := vm.NewObject()
	nav.Set("TYPE_NAVIGATE", 0)
	nav.Set("TYPE_RELOAD", 1)
	nav.Set("TYPE_BACK_FORWARD", 2)
	nav.Set("TYPE_RESERVED", 255)
	nav.DefineAccessorProperty("type", vm.ToValue(func() int { return 0 }), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	nav.DefineAccessorProperty("redirectCount", vm.ToValue(func() int { return 0 }), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	perf.DefineAccessorProperty("navigation", vm.ToValue(func() goja.Value { return nav }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)

	perf.Set("toJSON", func() *goja.Object {
		j := vm.NewObject()
		j.Set("timeOrigin", timeOrigin)
		j.Set("timing", timing)
		j.Set("navigation", nav)
		return j
	})

	vm.GlobalObject().DefineAccessorProperty("performance", vm.ToValue(func() goja.Value { return perf }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
}
