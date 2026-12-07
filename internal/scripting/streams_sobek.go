//go:build asagao_js

package scripting

import (
	"github.com/grafana/sobek"
)

// Streams API implementation (Issue #112):
// ReadableStream, WritableStream, TransformStream,
// ByteLengthQueuingStrategy, and CountQueuingStrategy.

type readableStreamState struct {
	obj       *sobek.Object
	queue     []sobek.Value
	waiters   []readWaiter
	closed    bool
	errored   bool
	errVal    sobek.Value
	locked    bool
	disturbed bool
	pullFn    sobek.Callable
	cancelFn  sobek.Callable
	sourceObj sobek.Value
	ctrlObj   *sobek.Object
	hwm       float64
	closedP   *sobek.Promise
	closedRes func(any) error
	closedRej func(any) error
	// onRead, when set, is invoked whenever a read consumes a queued
	// chunk or registers a waiter (used by tee for backpressure).
	onRead func()
}

type readWaiter struct {
	resolve func(any) error
	reject  func(any) error
}

type writableStreamState struct {
	obj       *sobek.Object
	closed    bool
	errored   bool
	errVal    sobek.Value
	locked    bool
	writeFn   sobek.Callable
	closeFn   sobek.Callable
	abortFn   sobek.Callable
	sinkObj   sobek.Value
	ctrlObj   *sobek.Object
	hwm       float64
	closedP   *sobek.Promise
	closedRes func(any) error
	closedRej func(any) error
	// Write/close operations are serialized through this queue: a job
	// runs only after the previous job reports completion.
	busy bool
	jobs []func(finish func())
}

func (s *sobekSession) installStreams() {
	vm := s.vm
	if s.readStreams == nil {
		s.readStreams = map[*sobek.Object]*readableStreamState{}
	}
	if s.writeStreams == nil {
		s.writeStreams = map[*sobek.Object]*writableStreamState{}
	}

	// ByteLengthQueuingStrategy
	blProto := vm.NewObject()
	blProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("ByteLengthQueuingStrategy"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	_ = blProto.Set("size", func(call sobek.FunctionCall) sobek.Value {
		if o, ok := call.Argument(0).(*sobek.Object); ok {
			if bl := o.Get("byteLength"); bl != nil && !sobek.IsUndefined(bl) {
				return bl
			}
		}
		return sobek.Undefined()
	})
	blCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		hwm := 0.0
		if len(call.Arguments) > 0 {
			if o, ok := call.Argument(0).(*sobek.Object); ok {
				if v := o.Get("highWaterMark"); v != nil && !sobek.IsUndefined(v) {
					hwm = v.ToFloat()
				}
			}
		}
		_ = call.This.SetPrototype(blProto)
		_ = call.This.Set("highWaterMark", hwm)
		return nil
	}).ToObject(vm)
	_ = blCtor.Set("prototype", blProto)
	_ = blProto.Set("constructor", blCtor)
	_ = vm.Set("ByteLengthQueuingStrategy", blCtor)

	// CountQueuingStrategy
	cqProto := vm.NewObject()
	cqProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("CountQueuingStrategy"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	_ = cqProto.Set("size", func(sobek.FunctionCall) sobek.Value {
		return vm.ToValue(1)
	})
	cqCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		hwm := 1.0
		if len(call.Arguments) > 0 {
			if o, ok := call.Argument(0).(*sobek.Object); ok {
				if v := o.Get("highWaterMark"); v != nil && !sobek.IsUndefined(v) {
					hwm = v.ToFloat()
				}
			}
		}
		_ = call.This.SetPrototype(cqProto)
		_ = call.This.Set("highWaterMark", hwm)
		return nil
	}).ToObject(vm)
	_ = cqCtor.Set("prototype", cqProto)
	_ = cqProto.Set("constructor", cqCtor)
	_ = vm.Set("CountQueuingStrategy", cqCtor)

	// ReadableStream
	rsProto := vm.NewObject()
	rsProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("ReadableStream"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	s.rsProto = rsProto

	rsCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		var src sobek.Value
		if len(call.Arguments) > 0 {
			src = call.Argument(0)
		}
		hwm := 1.0
		if len(call.Arguments) > 1 {
			if o, ok := call.Argument(1).(*sobek.Object); ok {
				if v := o.Get("highWaterMark"); v != nil && !sobek.IsUndefined(v) {
					hwm = v.ToFloat()
				}
			}
		}
		s.initReadableStream(call.This, src, hwm)
		return nil
	}).ToObject(vm)
	_ = rsCtor.Set("prototype", rsProto)
	_ = rsProto.Set("constructor", rsCtor)
	_ = vm.Set("ReadableStream", rsCtor)

	// WritableStream
	wsProto := vm.NewObject()
	wsProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("WritableStream"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	s.wsProto = wsProto

	wsCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		var sink sobek.Value
		if len(call.Arguments) > 0 {
			sink = call.Argument(0)
		}
		hwm := 1.0
		if len(call.Arguments) > 1 {
			if o, ok := call.Argument(1).(*sobek.Object); ok {
				if v := o.Get("highWaterMark"); v != nil && !sobek.IsUndefined(v) {
					hwm = v.ToFloat()
				}
			}
		}
		s.initWritableStream(call.This, sink, hwm)
		return nil
	}).ToObject(vm)
	_ = wsCtor.Set("prototype", wsProto)
	_ = wsProto.Set("constructor", wsCtor)
	_ = vm.Set("WritableStream", wsCtor)

	// TransformStream
	tsProto := vm.NewObject()
	tsProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("TransformStream"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	tsCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		o := call.This
		_ = o.SetPrototype(tsProto)

		var transformerObj *sobek.Object
		if len(call.Arguments) > 0 && !sobek.IsUndefined(call.Argument(0)) && !sobek.IsNull(call.Argument(0)) {
			transformerObj, _ = call.Argument(0).(*sobek.Object)
		}
		var startFn, transformFn, flushFn sobek.Callable
		if transformerObj != nil {
			startFn, _ = sobek.AssertFunction(transformerObj.Get("start"))
			transformFn, _ = sobek.AssertFunction(transformerObj.Get("transform"))
			flushFn, _ = sobek.AssertFunction(transformerObj.Get("flush"))
		}

		// Create readable side
		rObj := vm.NewObject()
		rs := s.initReadableStream(rObj, sobek.Undefined(), 1)

		// Controller passed to transformer callbacks
		tCtrl := vm.NewObject()
		_ = tCtrl.Set("enqueue", func(c sobek.FunctionCall) sobek.Value {
			s.rsEnqueue(rs, c.Argument(0))
			return sobek.Undefined()
		})
		_ = tCtrl.Set("terminate", func(sobek.FunctionCall) sobek.Value {
			s.rsClose(rs)
			return sobek.Undefined()
		})
		_ = tCtrl.Set("error", func(c sobek.FunctionCall) sobek.Value {
			s.rsError(rs, c.Argument(0))
			return sobek.Undefined()
		})
		_ = tCtrl.DefineAccessorProperty("desiredSize",
			vm.ToValue(func() float64 { return rs.hwm - float64(len(rs.queue)) }),
			nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)

		// Create writable side backed by transformer
		sinkObj := vm.NewObject()
		_ = sinkObj.Set("write", func(c sobek.FunctionCall) sobek.Value {
			chunk := c.Argument(0)
			if transformFn != nil {
				ret, err := transformFn(transformerObj, chunk, tCtrl)
				if err != nil {
					if ex, ok := err.(*sobek.Exception); ok {
						s.rsError(rs, ex.Value())
						panic(err)
					}
					s.rsError(rs, vm.NewGoError(err))
					panic(err)
				}
				return ret
			}
			s.rsEnqueue(rs, chunk)
			return sobek.Undefined()
		})
		_ = sinkObj.Set("close", func(sobek.FunctionCall) sobek.Value {
			if flushFn != nil {
				ret, err := flushFn(transformerObj, tCtrl)
				if err != nil {
					s.rsError(rs, vm.NewGoError(err))
					panic(err)
				}
				// If flush returned a Promise, close readable after it resolves.
				if ro, ok := ret.(*sobek.Object); ok {
					if thenFn, ok := sobek.AssertFunction(ro.Get("then")); ok {
						p, res, rej := vm.NewPromise()
						_, _ = thenFn(ro,
							vm.ToValue(func(sobek.FunctionCall) sobek.Value {
								s.rsClose(rs)
								_ = res(sobek.Undefined())
								return sobek.Undefined()
							}),
							vm.ToValue(func(ec sobek.FunctionCall) sobek.Value {
								s.rsError(rs, ec.Argument(0))
								_ = rej(ec.Argument(0))
								return sobek.Undefined()
							}),
						)
						return vm.ToValue(p)
					}
				}
			}
			s.rsClose(rs)
			return sobek.Undefined()
		})
		_ = sinkObj.Set("abort", func(c sobek.FunctionCall) sobek.Value {
			s.rsError(rs, c.Argument(0))
			return sobek.Undefined()
		})

		wObj := vm.NewObject()
		s.initWritableStream(wObj, sinkObj, 1)

		if startFn != nil {
			if _, err := startFn(transformerObj, tCtrl); err != nil {
				panic(err)
			}
		}

		_ = o.Set("readable", rObj)
		_ = o.Set("writable", wObj)
		return nil
	}).ToObject(vm)
	_ = tsCtor.Set("prototype", tsProto)
	_ = tsProto.Set("constructor", tsCtor)
	_ = vm.Set("TransformStream", tsCtor)
}

func (s *sobekSession) newBytesReadableStream(data []byte) *sobek.Object {
	vm := s.vm
	o := vm.NewObject()
	rs := s.initReadableStream(o, sobek.Undefined(), 1)
	if len(data) > 0 {
		s.rsEnqueue(rs, s.newUint8Array(data))
	}
	s.rsClose(rs)
	return o
}

func (s *sobekSession) rsEnqueue(rs *readableStreamState, chunk sobek.Value) {
	if rs.closed || rs.errored {
		return
	}
	if len(rs.waiters) > 0 {
		w := rs.waiters[0]
		rs.waiters = rs.waiters[1:]
		res := s.vm.NewObject()
		_ = res.Set("value", chunk)
		_ = res.Set("done", false)
		_ = w.resolve(res)
		return
	}
	rs.queue = append(rs.queue, chunk)
}

func (s *sobekSession) rsClose(rs *readableStreamState) {
	if rs.closed || rs.errored {
		return
	}
	rs.closed = true
	for _, w := range rs.waiters {
		res := s.vm.NewObject()
		_ = res.Set("value", sobek.Undefined())
		_ = res.Set("done", true)
		_ = w.resolve(res)
	}
	rs.waiters = nil
	if rs.closedRes != nil {
		_ = rs.closedRes(sobek.Undefined())
	}
}

func (s *sobekSession) rsError(rs *readableStreamState, errVal sobek.Value) {
	if rs.closed || rs.errored {
		return
	}
	rs.errored = true
	rs.errVal = errVal
	rs.queue = nil
	for _, w := range rs.waiters {
		_ = w.reject(errVal)
	}
	rs.waiters = nil
	if rs.closedRej != nil {
		_ = rs.closedRej(errVal)
	}
}

func (s *sobekSession) initReadableStream(o *sobek.Object, src sobek.Value, hwm float64) *readableStreamState {
	vm := s.vm
	_ = o.SetPrototype(s.rsProto)
	cp, cres, crej := vm.NewPromise()
	rs := &readableStreamState{
		obj:       o,
		hwm:       hwm,
		sourceObj: src,
		closedP:   cp,
		closedRes: cres,
		closedRej: crej,
	}

	ctrl := vm.NewObject()
	_ = ctrl.Set("enqueue", func(call sobek.FunctionCall) sobek.Value {
		if rs.closed || rs.errored {
			panic(vm.NewTypeError("ReadableStreamDefaultController.enqueue: stream is closed or errored"))
		}
		s.rsEnqueue(rs, call.Argument(0))
		return sobek.Undefined()
	})
	_ = ctrl.Set("close", func(sobek.FunctionCall) sobek.Value {
		s.rsClose(rs)
		return sobek.Undefined()
	})
	_ = ctrl.Set("error", func(call sobek.FunctionCall) sobek.Value {
		s.rsError(rs, call.Argument(0))
		return sobek.Undefined()
	})
	_ = ctrl.DefineAccessorProperty("desiredSize",
		vm.ToValue(func() sobek.Value {
			if rs.errored {
				return sobek.Null()
			}
			if rs.closed {
				return vm.ToValue(0)
			}
			return vm.ToValue(rs.hwm - float64(len(rs.queue)))
		}), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	rs.ctrlObj = ctrl

	if so, ok := src.(*sobek.Object); ok && so != nil {
		rs.pullFn, _ = sobek.AssertFunction(so.Get("pull"))
		rs.cancelFn, _ = sobek.AssertFunction(so.Get("cancel"))
		if startFn, ok := sobek.AssertFunction(so.Get("start")); ok {
			if _, err := startFn(so, ctrl); err != nil {
				panic(err)
			}
		}
	}

	_ = o.DefineAccessorProperty("locked", vm.ToValue(func() bool { return rs.locked }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)

	readOne := func() sobek.Value {
		rs.disturbed = true
		p, resolve, reject := vm.NewPromise()
		if len(rs.queue) > 0 {
			chunk := rs.queue[0]
			rs.queue = rs.queue[1:]
			res := vm.NewObject()
			_ = res.Set("value", chunk)
			_ = res.Set("done", false)
			_ = resolve(res)
			if rs.onRead != nil {
				rs.onRead()
			}
			return vm.ToValue(p)
		}
		if rs.errored {
			_ = reject(rs.errVal)
			return vm.ToValue(p)
		}
		if rs.closed {
			res := vm.NewObject()
			_ = res.Set("value", sobek.Undefined())
			_ = res.Set("done", true)
			_ = resolve(res)
			return vm.ToValue(p)
		}
		rs.waiters = append(rs.waiters, readWaiter{resolve: resolve, reject: reject})
		if rs.onRead != nil {
			rs.onRead()
		}
		if rs.pullFn != nil {
			if _, err := rs.pullFn(rs.sourceObj, rs.ctrlObj); err != nil {
				if ex, ok := err.(*sobek.Exception); ok {
					s.rsError(rs, ex.Value())
				} else {
					s.rsError(rs, vm.NewGoError(err))
				}
			}
		}
		return vm.ToValue(p)
	}

	cancelStream := func(reason sobek.Value) sobek.Value {
		rs.disturbed = true
		p, resolve, reject := vm.NewPromise()
		rs.queue = nil
		s.rsClose(rs)
		if rs.cancelFn != nil {
			if _, err := rs.cancelFn(rs.sourceObj, reason); err != nil {
				if ex, ok := err.(*sobek.Exception); ok {
					_ = reject(ex.Value())
				} else {
					_ = reject(vm.NewGoError(err))
				}
				return vm.ToValue(p)
			}
		}
		_ = resolve(sobek.Undefined())
		return vm.ToValue(p)
	}

	_ = o.Set("getReader", func(sobek.FunctionCall) sobek.Value {
		if rs.locked {
			panic(vm.NewTypeError("ReadableStream is locked"))
		}
		rs.locked = true
		released := false
		reader := vm.NewObject()
		_ = reader.Set("read", func(sobek.FunctionCall) sobek.Value {
			if released {
				p, _, reject := vm.NewPromise()
				_ = reject(vm.NewTypeError("Reader has been released"))
				return vm.ToValue(p)
			}
			return readOne()
		})
		_ = reader.Set("releaseLock", func(sobek.FunctionCall) sobek.Value {
			if !released {
				released = true
				rs.locked = false
				// Reads still pending on this reader are rejected,
				// not left to resolve under a future reader.
				errVal := vm.NewTypeError("Reader has been released")
				for _, w := range rs.waiters {
					_ = w.reject(errVal)
				}
				rs.waiters = nil
			}
			return sobek.Undefined()
		})
		_ = reader.Set("cancel", func(call sobek.FunctionCall) sobek.Value {
			return cancelStream(call.Argument(0))
		})
		_ = reader.DefineAccessorProperty("closed", vm.ToValue(func() sobek.Value { return vm.ToValue(rs.closedP) }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		return reader
	})

	_ = o.Set("cancel", func(call sobek.FunctionCall) sobek.Value {
		if rs.locked {
			p, _, reject := vm.NewPromise()
			_ = reject(vm.NewTypeError("Cannot cancel a locked ReadableStream"))
			return vm.ToValue(p)
		}
		return cancelStream(call.Argument(0))
	})

	_ = o.Set("tee", func(sobek.FunctionCall) sobek.Value {
		if rs.locked {
			panic(vm.NewTypeError("Cannot tee a locked ReadableStream"))
		}
		rs.locked = true
		b1Obj, b2Obj := vm.NewObject(), vm.NewObject()
		b1 := s.initReadableStream(b1Obj, sobek.Undefined(), 1)
		b2 := s.initReadableStream(b2Obj, sobek.Undefined(), 1)
		// Backpressure: the source is pulled only while at least one
		// branch has a waiting reader or an empty queue. Without this
		// gate an on-demand source would be drained into the branch
		// queues as fast as promises resolve, growing them without
		// bound when nobody reads a branch.
		pumping := false
		demand := func() bool {
			return len(b1.waiters) > 0 || len(b1.queue) == 0 ||
				len(b2.waiters) > 0 || len(b2.queue) == 0
		}
		var pump func()
		pump = func() {
			if pumping || !demand() {
				return
			}
			pumping = true
			pVal := readOne()
			pObj := pVal.ToObject(vm)
			thenFn, _ := sobek.AssertFunction(pObj.Get("then"))
			_, _ = thenFn(pObj,
				vm.ToValue(func(c sobek.FunctionCall) sobek.Value {
					pumping = false
					resObj := c.Argument(0).ToObject(vm)
					if resObj.Get("done").ToBoolean() {
						s.rsClose(b1)
						s.rsClose(b2)
						return sobek.Undefined()
					}
					val := resObj.Get("value")
					s.rsEnqueue(b1, val)
					s.rsEnqueue(b2, val)
					pump()
					return sobek.Undefined()
				}),
				vm.ToValue(func(c sobek.FunctionCall) sobek.Value {
					pumping = false
					s.rsError(b1, c.Argument(0))
					s.rsError(b2, c.Argument(0))
					return sobek.Undefined()
				}),
			)
		}
		b1.onRead = pump
		b2.onRead = pump
		pump()
		return vm.NewArray(b1Obj, b2Obj)
	})

	_ = o.Set("pipeTo", func(call sobek.FunctionCall) sobek.Value {
		p, resolve, reject := vm.NewPromise()
		if rs.locked {
			_ = reject(vm.NewTypeError("Cannot pipe a locked ReadableStream"))
			return vm.ToValue(p)
		}
		destObj, ok := call.Argument(0).(*sobek.Object)
		ws, exists := s.writeStreams[destObj]
		if !ok || !exists {
			_ = reject(vm.NewTypeError("pipeTo: destination is not a WritableStream"))
			return vm.ToValue(p)
		}
		if ws.locked {
			_ = reject(vm.NewTypeError("pipeTo: destination WritableStream is locked"))
			return vm.ToValue(p)
		}
		rs.locked = true
		ws.locked = true

		var step func()
		step = func() {
			rP := readOne().ToObject(vm)
			thenFn, _ := sobek.AssertFunction(rP.Get("then"))
			_, _ = thenFn(rP,
				vm.ToValue(func(c sobek.FunctionCall) sobek.Value {
					resObj := c.Argument(0).ToObject(vm)
					if resObj.Get("done").ToBoolean() {
						cP := s.wsClose(ws).ToObject(vm)
						cThen, _ := sobek.AssertFunction(cP.Get("then"))
						_, _ = cThen(cP,
							vm.ToValue(func(sobek.FunctionCall) sobek.Value {
								rs.locked = false
								ws.locked = false
								_ = resolve(sobek.Undefined())
								return sobek.Undefined()
							}),
							vm.ToValue(func(ec sobek.FunctionCall) sobek.Value {
								rs.locked = false
								ws.locked = false
								_ = reject(ec.Argument(0))
								return sobek.Undefined()
							}),
						)
						return sobek.Undefined()
					}
					wP := s.wsWrite(ws, resObj.Get("value")).ToObject(vm)
					wThen, _ := sobek.AssertFunction(wP.Get("then"))
					_, _ = wThen(wP,
						vm.ToValue(func(sobek.FunctionCall) sobek.Value {
							step()
							return sobek.Undefined()
						}),
						vm.ToValue(func(ec sobek.FunctionCall) sobek.Value {
							rs.locked = false
							ws.locked = false
							_ = reject(ec.Argument(0))
							return sobek.Undefined()
						}),
					)
					return sobek.Undefined()
				}),
				vm.ToValue(func(ec sobek.FunctionCall) sobek.Value {
					rs.locked = false
					ws.locked = false
					_ = reject(ec.Argument(0))
					return sobek.Undefined()
				}),
			)
		}
		step()
		return vm.ToValue(p)
	})

	_ = o.Set("pipeThrough", func(call sobek.FunctionCall) sobek.Value {
		trObj, ok := call.Argument(0).(*sobek.Object)
		if !ok || trObj == nil {
			panic(vm.NewTypeError("pipeThrough: argument must be a TransformStream"))
		}
		writable := trObj.Get("writable")
		readable := trObj.Get("readable")
		pipeToFn, _ := sobek.AssertFunction(o.Get("pipeTo"))
		_, _ = pipeToFn(o, writable)
		return readable
	})

	s.readStreams[o] = rs
	return rs
}

// wsPump runs queued write/close jobs one at a time, in call order.
func (s *sobekSession) wsPump(ws *writableStreamState) {
	if ws.busy || len(ws.jobs) == 0 {
		return
	}
	ws.busy = true
	job := ws.jobs[0]
	ws.jobs = ws.jobs[1:]
	job(func() {
		ws.busy = false
		s.wsPump(ws)
	})
}

func (s *sobekSession) wsWrite(ws *writableStreamState, chunk sobek.Value) sobek.Value {
	vm := s.vm
	p, resolve, reject := vm.NewPromise()
	if ws.errored {
		_ = reject(ws.errVal)
		return vm.ToValue(p)
	}
	if ws.closed {
		_ = reject(vm.NewTypeError("WritableStream is closed"))
		return vm.ToValue(p)
	}
	ws.jobs = append(ws.jobs, func(finish func()) {
		if ws.errored {
			_ = reject(ws.errVal)
			finish()
			return
		}
		if ws.writeFn == nil {
			_ = resolve(sobek.Undefined())
			finish()
			return
		}
		ret, err := ws.writeFn(ws.sinkObj, chunk, ws.ctrlObj)
		if err != nil {
			if ex, ok := err.(*sobek.Exception); ok {
				ws.errored = true
				ws.errVal = ex.Value()
				_ = reject(ex.Value())
			} else {
				ws.errored = true
				ws.errVal = vm.NewGoError(err)
				_ = reject(ws.errVal)
			}
			finish()
			return
		}
		if ro, ok := ret.(*sobek.Object); ok {
			if thenFn, ok := sobek.AssertFunction(ro.Get("then")); ok {
				// The job stays in flight until the sink's promise
				// settles, so the next write cannot overtake it.
				_, _ = thenFn(ro,
					vm.ToValue(func(sobek.FunctionCall) sobek.Value {
						_ = resolve(sobek.Undefined())
						finish()
						return sobek.Undefined()
					}),
					vm.ToValue(func(ec sobek.FunctionCall) sobek.Value {
						ws.errored = true
						ws.errVal = ec.Argument(0)
						_ = reject(ec.Argument(0))
						finish()
						return sobek.Undefined()
					}),
				)
				return // finish runs from the callbacks above
			}
		}
		_ = resolve(sobek.Undefined())
		finish()
	})
	s.wsPump(ws)
	return vm.ToValue(p)
}

func (s *sobekSession) wsClose(ws *writableStreamState) sobek.Value {
	vm := s.vm
	p, resolve, reject := vm.NewPromise()
	if ws.errored {
		_ = reject(ws.errVal)
		return vm.ToValue(p)
	}
	if ws.closed {
		_ = resolve(sobek.Undefined())
		return vm.ToValue(p)
	}
	ws.closed = true
	// The sink's close runs only after all queued writes settle.
	ws.jobs = append(ws.jobs, func(finish func()) {
		if ws.closeFn == nil {
			_ = ws.closedRes(sobek.Undefined())
			_ = resolve(sobek.Undefined())
			finish()
			return
		}
		ret, err := ws.closeFn(ws.sinkObj)
		if err != nil {
			if ex, ok := err.(*sobek.Exception); ok {
				_ = reject(ex.Value())
			} else {
				_ = reject(vm.NewGoError(err))
			}
			finish()
			return
		}
		if ro, ok := ret.(*sobek.Object); ok {
			if thenFn, ok := sobek.AssertFunction(ro.Get("then")); ok {
				_, _ = thenFn(ro,
					vm.ToValue(func(sobek.FunctionCall) sobek.Value {
						_ = ws.closedRes(sobek.Undefined())
						_ = resolve(sobek.Undefined())
						finish()
						return sobek.Undefined()
					}),
					vm.ToValue(func(ec sobek.FunctionCall) sobek.Value {
						_ = ws.closedRej(ec.Argument(0))
						_ = reject(ec.Argument(0))
						finish()
						return sobek.Undefined()
					}),
				)
				return // finish runs from the callbacks above
			}
		}
		_ = ws.closedRes(sobek.Undefined())
		_ = resolve(sobek.Undefined())
		finish()
	})
	s.wsPump(ws)
	return vm.ToValue(p)
}

func (s *sobekSession) initWritableStream(o *sobek.Object, sink sobek.Value, hwm float64) *writableStreamState {
	vm := s.vm
	_ = o.SetPrototype(s.wsProto)
	cp, cres, crej := vm.NewPromise()
	ws := &writableStreamState{
		obj:       o,
		hwm:       hwm,
		sinkObj:   sink,
		closedP:   cp,
		closedRes: cres,
		closedRej: crej,
	}

	ctrl := vm.NewObject()
	_ = ctrl.Set("error", func(call sobek.FunctionCall) sobek.Value {
		ws.errored = true
		ws.errVal = call.Argument(0)
		_ = ws.closedRej(ws.errVal)
		return sobek.Undefined()
	})
	ws.ctrlObj = ctrl

	if so, ok := sink.(*sobek.Object); ok && so != nil {
		ws.writeFn, _ = sobek.AssertFunction(so.Get("write"))
		ws.closeFn, _ = sobek.AssertFunction(so.Get("close"))
		ws.abortFn, _ = sobek.AssertFunction(so.Get("abort"))
		if startFn, ok := sobek.AssertFunction(so.Get("start")); ok {
			if _, err := startFn(so, ctrl); err != nil {
				panic(err)
			}
		}
	}

	abortStream := func(reason sobek.Value) sobek.Value {
		p, resolve, _ := vm.NewPromise()
		ws.errored = true
		ws.errVal = reason
		if ws.abortFn != nil {
			_, _ = ws.abortFn(ws.sinkObj, reason)
		}
		_ = ws.closedRej(reason)
		_ = resolve(sobek.Undefined())
		return vm.ToValue(p)
	}

	_ = o.DefineAccessorProperty("locked", vm.ToValue(func() bool { return ws.locked }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	_ = o.Set("close", func(sobek.FunctionCall) sobek.Value {
		if ws.locked {
			p, _, reject := vm.NewPromise()
			_ = reject(vm.NewTypeError("WritableStream is locked"))
			return vm.ToValue(p)
		}
		return s.wsClose(ws)
	})
	_ = o.Set("abort", func(call sobek.FunctionCall) sobek.Value {
		if ws.locked {
			p, _, reject := vm.NewPromise()
			_ = reject(vm.NewTypeError("WritableStream is locked"))
			return vm.ToValue(p)
		}
		return abortStream(call.Argument(0))
	})
	_ = o.Set("getWriter", func(sobek.FunctionCall) sobek.Value {
		if ws.locked {
			panic(vm.NewTypeError("WritableStream is locked"))
		}
		ws.locked = true
		released := false
		writer := vm.NewObject()
		readyP, readyRes, _ := vm.NewPromise()
		_ = readyRes(sobek.Undefined())
		_ = writer.Set("write", func(call sobek.FunctionCall) sobek.Value {
			if released {
				p, _, reject := vm.NewPromise()
				_ = reject(vm.NewTypeError("Writer has been released"))
				return vm.ToValue(p)
			}
			return s.wsWrite(ws, call.Argument(0))
		})
		_ = writer.Set("close", func(sobek.FunctionCall) sobek.Value {
			if released {
				p, _, reject := vm.NewPromise()
				_ = reject(vm.NewTypeError("Writer has been released"))
				return vm.ToValue(p)
			}
			return s.wsClose(ws)
		})
		_ = writer.Set("abort", func(call sobek.FunctionCall) sobek.Value {
			return abortStream(call.Argument(0))
		})
		_ = writer.Set("releaseLock", func(sobek.FunctionCall) sobek.Value {
			if !released {
				released = true
				ws.locked = false
			}
			return sobek.Undefined()
		})
		_ = writer.DefineAccessorProperty("ready", vm.ToValue(func() sobek.Value { return vm.ToValue(readyP) }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		_ = writer.DefineAccessorProperty("closed", vm.ToValue(func() sobek.Value { return vm.ToValue(ws.closedP) }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		_ = writer.DefineAccessorProperty("desiredSize", vm.ToValue(func() float64 { return ws.hwm }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		return writer
	})

	s.writeStreams[o] = ws
	return ws
}
