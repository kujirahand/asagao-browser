//go:build asagao_js

package scripting

import (
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

// timerKind distinguishes timer namespaces so clearTimeout cannot cancel
// a requestAnimationFrame or requestIdleCallback handle, and vice versa.
type timerKind uint8

const (
	timerTimeout timerKind = iota
	timerRAF
	timerIdle
	timerInternal
)

// installScheduling installs queueMicrotask, requestAnimationFrame /
// cancelAnimationFrame, and requestIdleCallback / cancelIdleCallback
// on the global object.
func (s *jswaniSession) installScheduling() {
	vm := s.vm

	// queueMicrotask is a plain FIFO queue drained by the session at
	// the end of each job and each initial script (drainMicrotasks).
	// It must not be built on Promise: pages that replace the global
	// Promise with a polyfill (core-js, bundled by Next.js sites)
	// turn Promise.prototype.then into a species-constructor call on
	// the polyfill, and the polyfill schedules its reaction flushes
	// through queueMicrotask — each call then constructs more
	// polyfill promises and the initial scripts never finish
	// (Issue #365).
	_ = vm.Set("queueMicrotask", func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("queueMicrotask: first argument is not a function"))
		}
		s.microtasks = append(s.microtasks, fn)
		return jswani.Undefined()
	})

	_ = vm.Set("requestAnimationFrame", func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("requestAnimationFrame: first argument is not a function"))
		}
		s.nextID++
		s.nextSeq++
		t := &jsTimer{
			id:   s.nextID,
			seq:  s.nextSeq,
			kind: timerRAF,
			name: "requestAnimationFrame",
			when: s.clk.Now().Add(16 * time.Millisecond),
			fn:   fn,
			makeArgs: func() []jswani.Value {
				return []jswani.Value{vm.ToValue(s.perfNowMs())}
			},
		}
		s.timers[t.id] = t
		return vm.ToValue(t.id)
	})

	_ = vm.Set("cancelAnimationFrame", func(call jswani.FunctionCall) jswani.Value {
		if v := call.Argument(0); !jswani.IsUndefined(v) && !jswani.IsNull(v) {
			id := int(v.ToInteger())
			if t, ok := s.timers[id]; ok && t.kind == timerRAF {
				delete(s.timers, id)
			}
		}
		return jswani.Undefined()
	})

	_ = vm.Set("requestIdleCallback", func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("requestIdleCallback: first argument is not a function"))
		}
		var hasTimeout bool
		var deadline time.Time
		if arg := call.Argument(1); !jswani.IsUndefined(arg) && !jswani.IsNull(arg) {
			if o, ok := arg.AsObject(); ok {
				if tv := o.Get("timeout"); !tv.IsZero() && !jswani.IsUndefined(tv) {
					ms := tv.ToFloat()
					if ms >= 0 {
						hasTimeout = true
						deadline = s.clk.Now().Add(time.Duration(ms * float64(time.Millisecond)))
					}
				}
			}
		}
		s.nextID++
		s.nextSeq++
		t := &jsTimer{
			id:   s.nextID,
			seq:  s.nextSeq,
			kind: timerIdle,
			name: "requestIdleCallback",
			when: s.clk.Now().Add(1 * time.Millisecond),
			fn:   fn,
			makeArgs: func() []jswani.Value {
				start := s.clk.Now()
				didTimeout := hasTimeout && !start.Before(deadline)
				dl := vm.NewObject()
				_ = dl.DefineAccessorProperty("didTimeout",
					vm.ToValue(func() bool { return didTimeout }),
					jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
				_ = dl.Set("timeRemaining", func() float64 {
					rem := 50.0 - float64(s.clk.Now().Sub(start))/float64(time.Millisecond)
					if rem < 0 {
						return 0
					}
					return rem
				})
				return []jswani.Value{dl.Val()}
			},
		}
		s.timers[t.id] = t
		return vm.ToValue(t.id)
	})

	_ = vm.Set("cancelIdleCallback", func(call jswani.FunctionCall) jswani.Value {
		if v := call.Argument(0); !jswani.IsUndefined(v) && !jswani.IsNull(v) {
			id := int(v.ToInteger())
			if t, ok := s.timers[id]; ok && t.kind == timerIdle {
				delete(s.timers, id)
			}
		}
		return jswani.Undefined()
	})
}

func (s *jswaniSession) perfNowMs() float64 {
	d := float64(s.clk.Now().Sub(s.perfOrigin)) / float64(time.Millisecond)
	if d < 0 {
		return 0
	}
	return d
}
