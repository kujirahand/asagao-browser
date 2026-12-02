//go:build asagao_js

package scripting

import (
	"fmt"
	"time"

	"github.com/dop251/goja"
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
func (s *gojaSession) installScheduling() {
	vm := s.vm

	_ = vm.Set("queueMicrotask", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("queueMicrotask: first argument is not a function"))
		}
		p, resolve, _ := vm.NewPromise()
		_ = resolve(goja.Undefined())
		pObj := vm.ToValue(p).ToObject(vm)
		thenFn, ok := goja.AssertFunction(pObj.Get("then"))
		if !ok {
			panic(vm.NewTypeError("queueMicrotask: Promise.prototype.then is not available"))
		}
		wrapper := vm.ToValue(func(goja.FunctionCall) goja.Value {
			if _, err := fn(goja.Undefined()); err != nil {
				if _, isInt := err.(*goja.InterruptedError); isInt {
					panic(err)
				}
				s.log("error", fmt.Sprintf("queueMicrotask: %s", formatJSError(err)))
			}
			return goja.Undefined()
		})
		_, _ = thenFn(pObj, wrapper)
		return goja.Undefined()
	})

	_ = vm.Set("requestAnimationFrame", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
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
			makeArgs: func() []goja.Value {
				return []goja.Value{vm.ToValue(s.perfNowMs())}
			},
		}
		s.timers[t.id] = t
		return vm.ToValue(t.id)
	})

	_ = vm.Set("cancelAnimationFrame", func(call goja.FunctionCall) goja.Value {
		if v := call.Argument(0); !goja.IsUndefined(v) && !goja.IsNull(v) {
			id := int(v.ToInteger())
			if t, ok := s.timers[id]; ok && t.kind == timerRAF {
				delete(s.timers, id)
			}
		}
		return goja.Undefined()
	})

	_ = vm.Set("requestIdleCallback", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("requestIdleCallback: first argument is not a function"))
		}
		var hasTimeout bool
		var deadline time.Time
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			if o, ok := arg.(*goja.Object); ok {
				if tv := o.Get("timeout"); tv != nil && !goja.IsUndefined(tv) {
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
			makeArgs: func() []goja.Value {
				start := s.clk.Now()
				didTimeout := hasTimeout && !start.Before(deadline)
				dl := vm.NewObject()
				_ = dl.DefineAccessorProperty("didTimeout",
					vm.ToValue(func() bool { return didTimeout }),
					nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
				_ = dl.Set("timeRemaining", func() float64 {
					rem := 50.0 - float64(s.clk.Now().Sub(start))/float64(time.Millisecond)
					if rem < 0 {
						return 0
					}
					return rem
				})
				return []goja.Value{dl}
			},
		}
		s.timers[t.id] = t
		return vm.ToValue(t.id)
	})

	_ = vm.Set("cancelIdleCallback", func(call goja.FunctionCall) goja.Value {
		if v := call.Argument(0); !goja.IsUndefined(v) && !goja.IsNull(v) {
			id := int(v.ToInteger())
			if t, ok := s.timers[id]; ok && t.kind == timerIdle {
				delete(s.timers, id)
			}
		}
		return goja.Undefined()
	})
}

func (s *gojaSession) perfNowMs() float64 {
	d := float64(s.clk.Now().Sub(s.perfOrigin)) / float64(time.Millisecond)
	if d < 0 {
		return 0
	}
	return d
}
