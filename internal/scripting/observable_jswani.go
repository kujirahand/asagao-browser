//go:build asagao_js

package scripting

import (
	"errors"
	"net/url"
	"path/filepath"

	"github.com/kujirahand/jswani-go/file"
	"github.com/kujirahand/jswani-go/jswani"
)

// observableScript is the source name of observableSource. Its stack
// frames are skipped when looking for the script position of a reported
// exception.
const observableScript = "DOM Observable"

// installObservable defines Observable, Subscriber and
// EventTarget.prototype.when of the WICG Observable API (Issue #1011).
//
// The interfaces are written in JavaScript (observableSource), like
// NodeIterator: nearly all of the API is callbacks calling callbacks,
// which then run as ordinary script code. What needs the session is
// passed in as the host object: abort signals, exception reporting,
// event listeners and the fully active check.
func (s *jswaniSession) installObservable() {
	vm := s.vm
	host := vm.NewObject()

	// signalArg converts a signal argument: undefined when it is not an
	// AbortSignal. A signal of another realm arrives as a bridge proxy;
	// a signal of this session then follows it through its event.
	_ = host.Set("signalArg", func(call jswani.FunctionCall) jswani.Value {
		v := call.Argument(0)
		if st := abortSignalOf(v); st != nil {
			return v
		}
		if st := s.followRemoteSignal(v); st != nil {
			return st.obj.Val()
		}
		return jswani.Undefined()
	})
	_ = host.Set("newSignal", func(jswani.FunctionCall) jswani.Value {
		return s.newAbortSignal().obj.Val()
	})
	_ = host.Set("anySignal", func(call jswani.FunctionCall) jswani.Value {
		var srcs []*abortSignalState
		for _, a := range call.Arguments {
			if st := abortSignalOf(a); st != nil {
				srcs = append(srcs, st)
			}
		}
		return s.anyAbortSignal(srcs).obj.Val()
	})
	signal := func(v jswani.Value) *abortSignalState {
		st := abortSignalOf(v)
		if st == nil {
			panic(vm.NewTypeError("not an AbortSignal"))
		}
		return st
	}
	_ = host.Set("release", func(call jswani.FunctionCall) jswani.Value {
		signal(call.Argument(0)).release()
		return jswani.Undefined()
	})
	_ = host.Set("abort", func(call jswani.FunctionCall) jswani.Value {
		s.abortSignal(signal(call.Argument(0)), call.Argument(1))
		return jswani.Undefined()
	})
	_ = host.Set("aborted", func(call jswani.FunctionCall) jswani.Value {
		return vm.ToValue(signal(call.Argument(0)).aborted)
	})
	_ = host.Set("reason", func(call jswani.FunctionCall) jswani.Value {
		return signal(call.Argument(0)).reason
	})
	// onAbort adds an abort algorithm and returns its remover.
	_ = host.Set("onAbort", func(call jswani.FunctionCall) jswani.Value {
		fn, _ := jswani.AssertFunction(call.Argument(1))
		remove := signal(call.Argument(0)).addHook(func() {
			s.call("abort algorithm", fn, jswani.Undefined())
		})
		return vm.ToValue(func(jswani.FunctionCall) jswani.Value {
			remove()
			return jswani.Undefined()
		})
	})
	_ = host.Set("active", func(jswani.FunctionCall) jswani.Value {
		return vm.ToValue(s.docFullyActive())
	})
	_ = host.Set("isPromise", func(call jswani.FunctionCall) jswani.Value {
		_, ok := call.Argument(0).Export().(*jswani.Promise)
		return vm.ToValue(ok)
	})
	_ = host.Set("report", func(call jswani.FunctionCall) jswani.Value {
		v := call.Argument(0)
		s.reportObservableError(v, s.errorPosition(vm.CaptureCallStack(0, nil)))
		return jswani.Undefined()
	})
	// callReport calls a function and reports what it throws. Unlike a
	// catch block it still knows where a thrown non-Error came from.
	_ = host.Set("callReport", func(call jswani.FunctionCall) jswani.Value {
		fn, _ := jswani.AssertFunction(call.Argument(0))
		_, err := fn(jswani.Undefined())
		if err == nil {
			return jswani.Undefined()
		}
		var ie *jswani.InterruptedError
		if errors.As(err, &ie) {
			panic(ie)
		}
		var ex *jswani.Exception
		if errors.As(err, &ex) && !ex.Value().IsZero() {
			s.reportObservableError(ex.Value(), s.errorPosition(ex.Stack()))
		}
		return jswani.Undefined()
	})
	// listen adds fn as an event listener of a target and returns its
	// remover; the arguments are the target, type, fn and options.
	add, _ := jswani.AssertFunction(s.b.eventTargetProto.Get("addEventListener"))
	remove, _ := jswani.AssertFunction(s.b.eventTargetProto.Get("removeEventListener"))
	_ = host.Set("listen", func(call jswani.FunctionCall) jswani.Value {
		target := call.Argument(0)
		args := append([]jswani.Value(nil), call.Arguments[1:]...)
		add, remove := add, remove
		if o, ok := target.AsObject(); ok && s.frameOfWindow(o) != nil {
			// The window of a frame without a session of its own
			// carries its listener methods itself.
			add, _ = jswani.AssertFunction(o.Get("addEventListener"))
			remove, _ = jswani.AssertFunction(o.Get("removeEventListener"))
			if add == nil || remove == nil {
				panic(vm.NewTypeError("Illegal invocation"))
			}
		}
		if _, err := add(target, args...); err != nil {
			panic(err)
		}
		return vm.ToValue(func(jswani.FunctionCall) jswani.Value {
			_, _ = remove(target, args...)
			return jswani.Undefined()
		})
	})

	v, err := vm.RunScript(observableScript, observableSource)
	if err != nil {
		panic(err)
	}
	setup, _ := jswani.AssertFunction(v)
	wv, err := setup(jswani.Undefined(), vm.GlobalObject().Val(), host.Val())
	if err != nil {
		panic(err)
	}
	when, _ := jswani.AssertFunction(wv)

	whenFn := vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		target := call.This
		if target.IsZero() || jswani.IsUndefined(target) || jswani.IsNull(target) {
			target = vm.GlobalObject().Val()
		}
		thisObj, _ := target.AsObject()
		// A frame's window belongs to the realm of its own session,
		// which has to make the Observable.
		fr := s.frameOfWindow(thisObj)
		if fr == nil && eventTargetStateOf(thisObj) == nil && s.domTargetOf(thisObj) == nil {
			panic(vm.NewTypeError("Illegal invocation"))
		}
		if len(call.Arguments) == 0 {
			panic(vm.NewTypeError("EventTarget.when: 1 argument required, but only 0 present"))
		}
		typ := vm.ToValue(call.Argument(0).String())
		opts := vm.NewObject()
		if o, ok := call.Argument(1).AsObject(); ok {
			capture, _, passive, passiveSet := listenerOptionsP(o.Val())
			_ = opts.Set("capture", capture)
			if passiveSet {
				_ = opts.Set("passive", passive)
			}
		} else if a := call.Argument(1); !jswani.IsUndefined(a) && !jswani.IsNull(a) {
			panic(vm.NewTypeError("EventTarget.when: options is not an object"))
		}
		if fr != nil {
			if sub := fr.sub; sub != nil && sub.bridge != nil && sub.observableWhen != nil {
				return sub.bridge.callInSub(sub.observableWhen, target, []jswani.Value{typ, opts.Val()})
			}
		}
		out, err := when(jswani.Undefined(), target, typ, opts.Val())
		if err != nil {
			panic(err)
		}
		return out
	})
	s.observableWhen, _ = jswani.AssertFunction(whenFn)
	wo := mustObject(whenFn)
	_ = wo.DefineDataProperty("name", vm.ToValue("when"), jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	_ = wo.DefineDataProperty("length", vm.ToValue(1), jswani.FLAG_FALSE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
	_ = s.b.eventTargetProto.Set("when", whenFn)
	// The global object does not inherit from EventTarget.prototype.
	_ = vm.GlobalObject().Set("when", whenFn)
}

// frameOfWindow returns the frame whose window object is o, or nil.
func (s *jswaniSession) frameOfWindow(o *jswani.Object) *frameState {
	if o == nil {
		return nil
	}
	if fr := s.winStandins[o]; fr != nil {
		return fr
	}
	s.framesMu.Lock()
	defer s.framesMu.Unlock()
	for _, fr := range s.frames {
		if fr.win == o {
			return fr
		}
	}
	return nil
}

// followRemoteSignal returns a signal of this session that follows v,
// the bridge proxy of another realm's AbortSignal, or nil when v is not
// one. The proxy offers the signal's public surface only, so the abort
// arrives with the event instead of among the abort algorithms.
func (s *jswaniSession) followRemoteSignal(v jswani.Value) *abortSignalState {
	o, ok := v.AsObject()
	if !ok || o == nil || s.remoteHome[o] == nil {
		return nil
	}
	aborted := o.Get("aborted")
	add, isFn := jswani.AssertFunction(o.Get("addEventListener"))
	if _, isBool := aborted.Export().(bool); !isBool || !isFn {
		return nil
	}
	st := s.newAbortSignal()
	if aborted.ToBoolean() {
		st.aborted, st.reason = true, o.Get("reason")
		return st
	}
	_, err := add(v, s.vm.ToValue("abort"), s.vm.ToValue(func(jswani.FunctionCall) jswani.Value {
		s.abortSignal(st, o.Get("reason"))
		return jswani.Undefined()
	}))
	if err != nil {
		panic(err)
	}
	return st
}

// reportObservableError reports v to this session's window, unless its
// document is no longer fully active.
func (s *jswaniSession) reportObservableError(v jswani.Value, pos file.Position) {
	if s.docFullyActive() {
		s.reportExceptionPos(s.winNode, v, pos)
	}
}

// errorPosition returns the script position to report an exception
// with: the innermost page script frame of stack. It is the zero
// Position when no page script is involved (a rejected promise, for
// example).
func (s *jswaniSession) errorPosition(stack []jswani.StackFrame) file.Position {
	for i := range stack {
		if name := stack[i].SrcName(); name == "<native>" || name == observableScript {
			continue
		}
		if p := stack[i].Position(); p.Line > 0 {
			p.Filename = s.scriptURL(p.Filename)
			return p
		}
	}
	return file.Position{}
}

// scriptURL returns the URL to name the script called name by in an
// ErrorEvent: the document's for an inline script, and for an external
// one the URL it was fetched from rather than the local copy the loader
// runs. It is "" when only a local path is known to a page that is not
// itself a local file.
func (s *jswaniSession) scriptURL(name string) string {
	doc := s.currentURL()
	if name == "inline" || name == "dynamic-inline" {
		if doc == nil {
			return ""
		}
		return doc.String()
	}
	if s.doc != nil {
		for _, ref := range s.doc.Scripts {
			if ref.Src == name && ref.OrigSrc != "" {
				return ref.OrigSrc
			}
		}
	}
	u, err := url.Parse(name)
	if err != nil || doc == nil {
		return ""
	}
	if u.IsAbs() && len(u.Scheme) > 1 {
		return u.String()
	}
	if doc.Scheme != "file" && filepath.IsAbs(name) {
		return ""
	}
	return doc.ResolveReference(u).String()
}

// observableSource evaluates to the function that defines the
// interfaces on a global object, given the host functions above. It
// returns when(target, type, options), the body of EventTarget.when.
//
// The functions ending in "To" (nextTo, errorTo, completeTo) are the
// Subscriber methods as the operators use them, out of reach of scripts
// that replace the public ones. The same goes for the built-ins
// captured at the top.
const observableSource = `(function(global, host) {
  "use strict";
  const { apply, ownKeys } = Reflect;
  const P = Promise;
  const promiseThen = P.prototype.then;
  const promiseResolve = P.resolve;
  const promiseReject = P.reject;
  const asyncIteratorSym = Symbol.asyncIterator;
  const iteratorSym = Symbol.iterator;
  const ILLEGAL = {};

  function isObject(v) {
    return (typeof v === "object" && v !== null) || typeof v === "function";
  }
  function call(fn, self, a, b, c) { return apply(fn, self, [a, b, c]); }
  function then(promise, ok, ng) { return call(promiseThen, promise, ok, ng); }
  function resolved(v) { return call(promiseResolve, P, v); }
  function rejected(v) { return call(promiseReject, P, v); }

  // callback checks a callback function argument.
  function callback(v, what) {
    if (typeof v !== "function") throw new TypeError(what + " is not a function");
    return v;
  }
  // member reads a callback member of a dictionary.
  function member(dict, name) {
    const v = dict[name];
    return v === undefined ? undefined : callback(v, "member " + name);
  }
  function getMethod(obj, key) {
    const m = obj[key];
    if (m === undefined || m === null) return undefined;
    return callback(m, "the iterator method");
  }
  // signalOption reads the signal of a SubscribeOptions dictionary.
  function signalOption(options) {
    if (options === undefined || options === null) return undefined;
    if (!isObject(options)) throw new TypeError("options is not an object");
    const v = options.signal;
    if (v === undefined) return undefined;
    const signal = host.signalArg(v);
    if (signal === undefined) throw new TypeError("member signal is not of type 'AbortSignal'");
    return signal;
  }
  // count converts an "unsigned long long" argument.
  function count(v) {
    let n = Math.trunc(+v);
    if (n !== n || n === Infinity || n === -Infinity) return 0;
    const two64 = 18446744073709551616;
    n %= two64;
    return n < 0 ? n + two64 : n;
  }
  function report(e) { host.report(e); }
  // invokeReport calls a page callback whose exceptions are reported.
  function invokeReport(fn, v) {
    try { call1(fn, v); } catch (e) { report(e); }
  }
  function call1(fn, v) { return apply(fn, undefined, [v]); }

  // ---- Subscriber ----

  let newSubscriber, nextTo, errorTo, completeTo, closeSub, isActive,
    signalOf, addObserver, removeObserver, addTeardownTo;

  class Subscriber {
    #active = true;
    #signal = null;
    // observers is replaced, never changed in place, so that a push
    // iterates over a snapshot.
    #observers = [];
    #teardowns = [];

    constructor(token) {
      if (token !== ILLEGAL) throw new TypeError("Illegal constructor");
      this.#signal = host.newSignal();
    }

    next(value) {
      if (!(#active in this)) throw new TypeError("Illegal invocation");
      if (arguments.length < 1) throw new TypeError("Subscriber.next: 1 argument required");
      nextTo(this, value);
    }
    error(error) {
      if (!(#active in this)) throw new TypeError("Illegal invocation");
      if (arguments.length < 1) throw new TypeError("Subscriber.error: 1 argument required");
      errorTo(this, error);
    }
    complete() {
      if (!(#active in this)) throw new TypeError("Illegal invocation");
      completeTo(this);
    }
    addTeardown(teardown) {
      if (!(#active in this)) throw new TypeError("Illegal invocation");
      addTeardownTo(this, callback(teardown, "teardown"));
    }
    get active() { return this.#active; }
    get signal() { return this.#signal; }

    static {
      newSubscriber = () => new Subscriber(ILLEGAL);
      isActive = s => s.#active;
      signalOf = s => s.#signal;
      nextTo = (s, value) => {
        if (!s.#active || !host.active()) return;
        const obs = s.#observers;
        for (let i = 0; i < obs.length; i++) obs[i].next(value);
      };
      errorTo = (s, error) => {
        if (!s.#active) { report(error); return; }
        if (!host.active()) return;
        const obs = s.#observers;
        closeSub(s, error);
        for (let i = 0; i < obs.length; i++) obs[i].error(error);
      };
      completeTo = s => {
        if (!s.#active || !host.active()) return;
        const obs = s.#observers;
        closeSub(s, undefined);
        for (let i = 0; i < obs.length; i++) obs[i].complete();
      };
      addTeardownTo = (s, teardown) => {
        if (!host.active()) return;
        if (s.#active) s.#teardowns[s.#teardowns.length] = teardown;
        else invokeReport(teardown, undefined);
      };
      // closeSub closes the subscription: the signal is aborted first,
      // which closes the upstream subscriptions that follow it, then
      // the teardowns run, the last added first.
      closeSub = (s, reason) => {
        if (!s.#active) return;
        s.#active = false;
        const obs = s.#observers;
        s.#observers = [];
        for (let i = 0; i < obs.length; i++) if (obs[i].off) obs[i].off();
        host.abort(s.#signal, reason);
        const teardowns = s.#teardowns;
        s.#teardowns = [];
        for (let i = teardowns.length - 1; i >= 0; i--) {
          if (!host.active()) return;
          invokeReport(teardowns[i], undefined);
        }
      };
      addObserver = (s, observer) => {
        const list = [];
        const old = s.#observers;
        for (let i = 0; i < old.length; i++) list[i] = old[i];
        list[old.length] = observer;
        s.#observers = list;
      };
      // removeObserver ends one consumer's subscription; the last one
      // closes the subscriber.
      removeObserver = (s, observer, reason) => {
        if (!s.#active) return;
        const list = [];
        const old = s.#observers;
        for (let i = 0; i < old.length; i++) {
          if (old[i] !== observer) list[list.length] = old[i];
        }
        s.#observers = list;
        if (list.length === 0) closeSub(s, reason);
      };
    }
  }

  // ---- Observable ----

  let subscribeTo, isObservable;

  // userObserver converts an observer argument of subscribe() to an
  // internal observer.
  function userObserver(v) {
    let next, error, complete;
    if (typeof v === "function") {
      next = v;
    } else if (v !== undefined && v !== null) {
      if (!isObject(v)) throw new TypeError("observer is not an object");
      complete = member(v, "complete");
      error = member(v, "error");
      next = member(v, "next");
    }
    return {
      next(value) { if (next) invokeReport(next, value); },
      error(e) { if (error) invokeReport(error, e); else report(e); },
      complete() { if (complete) invokeReport(complete, undefined); },
    };
  }

  class Observable {
    #subscribeCallback;
    #subscriber = null;

    constructor(callbackFn) {
      this.#subscribeCallback = callback(callbackFn, "Observable: the subscribe callback");
    }

    static from(value) {
      if (arguments.length < 1) throw new TypeError("Observable.from: 1 argument required");
      return toObservable(value);
    }

    subscribe(observer = undefined, options = undefined) {
      check(this);
      const internal = userObserver(observer);
      subscribeTo(this, internal, signalOption(options));
    }

    takeUntil(value) {
      check(this);
      if (arguments.length < 1) throw new TypeError("Observable.takeUntil: 1 argument required");
      const notifier = toObservable(value);
      return new Observable(sub => {
        const signal = signalOf(sub);
        const stop = () => completeTo(sub);
        subscribeTo(notifier, { next: stop, error: stop, complete() {} }, signal);
        if (isActive(sub)) subscribeTo(this, mirror(sub), signal);
      });
    }

    map(mapper) {
      check(this);
      callback(mapper, "mapper");
      return new Observable(sub => {
        let index = 0;
        subscribeTo(this, mirror(sub, value => {
          let mapped;
          try { mapped = apply(mapper, undefined, [value, index++]); }
          catch (e) { errorTo(sub, e); return; }
          nextTo(sub, mapped);
        }), signalOf(sub));
      });
    }

    filter(predicate) {
      check(this);
      callback(predicate, "predicate");
      return new Observable(sub => {
        let index = 0;
        subscribeTo(this, mirror(sub, value => {
          let passed;
          try { passed = apply(predicate, undefined, [value, index++]); }
          catch (e) { errorTo(sub, e); return; }
          if (passed) nextTo(sub, value);
        }), signalOf(sub));
      });
    }

    take(amount) {
      check(this);
      if (arguments.length < 1) throw new TypeError("Observable.take: 1 argument required");
      const limit = count(amount);
      return new Observable(sub => {
        let remaining = limit;
        if (remaining === 0) { completeTo(sub); return; }
        subscribeTo(this, mirror(sub, value => {
          nextTo(sub, value);
          if (--remaining === 0) completeTo(sub);
        }), signalOf(sub));
      });
    }

    drop(amount) {
      check(this);
      if (arguments.length < 1) throw new TypeError("Observable.drop: 1 argument required");
      const limit = count(amount);
      return new Observable(sub => {
        let remaining = limit;
        subscribeTo(this, mirror(sub, value => {
          if (remaining > 0) { remaining--; return; }
          nextTo(sub, value);
        }), signalOf(sub));
      });
    }

    flatMap(mapper) {
      check(this);
      callback(mapper, "mapper");
      return new Observable(sub => {
        const signal = signalOf(sub);
        let index = 0, queue = [], head = 0, busy = false, outerDone = false;
        const process = value => {
          let inner;
          try { inner = toObservable(apply(mapper, undefined, [value, index++])); }
          catch (e) { errorTo(sub, e); return; }
          subscribeTo(inner, {
            next: v => nextTo(sub, v),
            error: e => errorTo(sub, e),
            complete() {
              if (head < queue.length) {
                const v = queue[head];
                queue[head++] = undefined;
                if (head === queue.length) { queue = []; head = 0; }
                process(v);
                return;
              }
              busy = false;
              if (outerDone) completeTo(sub);
            },
          }, signal);
        };
        subscribeTo(this, {
          next(value) {
            if (busy) { queue[queue.length] = value; return; }
            busy = true;
            process(value);
          },
          error: e => errorTo(sub, e),
          complete() {
            outerDone = true;
            if (!busy) completeTo(sub);
          },
        }, signal);
      });
    }

    switchMap(mapper) {
      check(this);
      callback(mapper, "mapper");
      return new Observable(sub => {
        const signal = signalOf(sub);
        let index = 0, current = null, outerDone = false;
        subscribeTo(this, {
          next(value) {
            if (current) host.abort(current);
            const mine = current = host.newSignal();
            let inner;
            try { inner = toObservable(apply(mapper, undefined, [value, index++])); }
            catch (e) { errorTo(sub, e); return; }
            const both = host.anySignal(mine, signal);
            subscribeTo(inner, {
              next: v => nextTo(sub, v),
              error: e => errorTo(sub, e),
              complete() {
                host.release(both);
                if (current === mine) current = null;
                if (outerDone) completeTo(sub);
              },
            }, both);
          },
          error: e => errorTo(sub, e),
          complete() {
            outerDone = true;
            if (!current) completeTo(sub);
          },
        }, signal);
      });
    }

    inspect(inspector = undefined) {
      check(this);
      let onNext, onError, onComplete, onSubscribe, onAbort;
      if (typeof inspector === "function") {
        onNext = inspector;
      } else if (inspector !== undefined && inspector !== null) {
        if (!isObject(inspector)) throw new TypeError("inspector is not an object");
        onAbort = member(inspector, "abort");
        onComplete = member(inspector, "complete");
        onError = member(inspector, "error");
        onNext = member(inspector, "next");
        onSubscribe = member(inspector, "subscribe");
      }
      return new Observable(sub => {
        const signal = signalOf(sub);
        if (onSubscribe) {
          try { apply(onSubscribe, undefined, []); }
          catch (e) { errorTo(sub, e); return; }
        }
        let off = () => {};
        if (onAbort) off = host.onAbort(signal, () => invokeReport(onAbort, host.reason(signal)));
        subscribeTo(this, {
          next(value) {
            if (onNext) {
              try { call1(onNext, value); }
              catch (e) { off(); errorTo(sub, e); return; }
            }
            nextTo(sub, value);
          },
          error(error) {
            off();
            if (onError) {
              try { call1(onError, error); }
              catch (e) { errorTo(sub, e); return; }
            }
            errorTo(sub, error);
          },
          complete() {
            off();
            if (onComplete) {
              try { apply(onComplete, undefined, []); }
              catch (e) { errorTo(sub, e); return; }
            }
            completeTo(sub);
          },
        }, signal);
      });
    }

    catch(handler) {
      check(this);
      callback(handler, "catch callback");
      return new Observable(sub => {
        const signal = signalOf(sub);
        subscribeTo(this, {
          next: v => nextTo(sub, v),
          error(error) {
            let inner;
            try { inner = toObservable(call1(handler, error)); }
            catch (e) { errorTo(sub, e); return; }
            subscribeTo(inner, mirror(sub), signal);
          },
          complete: () => completeTo(sub),
        }, signal);
      });
    }

    finally(handler) {
      check(this);
      callback(handler, "finally callback");
      return new Observable(sub => {
        addTeardownTo(sub, () => { apply(handler, undefined, []); });
        subscribeTo(this, mirror(sub), signalOf(sub));
      });
    }

    toArray(options = undefined) {
      return consume(this, options, false, (resolve, reject) => {
        const values = [];
        return {
          next(v) { values[values.length] = v; },
          error: reject,
          complete: () => resolve(values),
        };
      });
    }

    forEach(visitor, options = undefined) {
      return consume(this, options, true, (resolve, reject, stop) => {
        callback(visitor, "callback");
        let index = 0;
        return {
          next(v) {
            try { apply(visitor, undefined, [v, index++]); }
            catch (e) { reject(e); stop(e); }
          },
          error: reject,
          complete: () => resolve(undefined),
        };
      });
    }

    every(predicate, options = undefined) {
      return consume(this, options, true, (resolve, reject, stop) => {
        const test = tester(predicate, reject, stop);
        return {
          next(v) { if (test(v) === false) { resolve(false); stop(); } },
          error: reject,
          complete: () => resolve(true),
        };
      });
    }

    some(predicate, options = undefined) {
      return consume(this, options, true, (resolve, reject, stop) => {
        const test = tester(predicate, reject, stop);
        return {
          next(v) { if (test(v) === true) { resolve(true); stop(); } },
          error: reject,
          complete: () => resolve(false),
        };
      });
    }

    find(predicate, options = undefined) {
      return consume(this, options, true, (resolve, reject, stop) => {
        const test = tester(predicate, reject, stop);
        return {
          next(v) { if (test(v) === true) { resolve(v); stop(); } },
          error: reject,
          complete: () => resolve(undefined),
        };
      });
    }

    first(options = undefined) {
      return consume(this, options, true, (resolve, reject, stop) => ({
        next(v) { resolve(v); stop(); },
        error: reject,
        complete: () => reject(new RangeError("No values in Observable")),
      }));
    }

    last(options = undefined) {
      return consume(this, options, false, (resolve, reject) => {
        let has = false, value;
        return {
          next(v) { has = true; value = v; },
          error: reject,
          complete() {
            if (has) resolve(value);
            else reject(new RangeError("No values in Observable"));
          },
        };
      });
    }

    reduce(reducer, initialValue = undefined, options = undefined) {
      return consume(this, options, true, (resolve, reject, stop) => {
        callback(reducer, "reducer");
        let has = initialValue !== undefined, acc = initialValue, index = 0;
        return {
          next(v) {
            if (!has) { has = true; acc = v; index++; return; }
            try { acc = apply(reducer, undefined, [acc, v, index++]); }
            catch (e) { reject(e); stop(e); }
          },
          error: reject,
          complete() {
            if (has) resolve(acc);
            else reject(new TypeError("Reduce of empty Observable with no initial value"));
          },
        };
      });
    }

    static {
      isObservable = v => isObject(v) && #subscribeCallback in v;
      // subscribeTo subscribes an internal observer. Subscriptions made
      // while the producer runs share its Subscriber.
      subscribeTo = (o, observer, signal) => {
        if (!host.active()) return;
        let sub = o.#subscriber;
        const fresh = !(sub && isActive(sub));
        if (fresh) sub = o.#subscriber = newSubscriber();
        else if (signal && host.aborted(signal)) return;
        addObserver(sub, observer);
        if (signal) {
          if (host.aborted(signal)) {
            closeSub(sub, host.reason(signal));
          } else {
            observer.off = host.onAbort(signal, () =>
              removeObserver(sub, observer, host.reason(signal)));
          }
        }
        if (!fresh) return;
        try { call1(o.#subscribeCallback, sub); }
        catch (e) { errorTo(sub, e); }
      };
    }
  }

  function check(o) {
    if (!isObservable(o)) throw new TypeError("Illegal invocation");
  }

  // mirror is the observer that passes everything on to sub, with an
  // optional replacement for next.
  function mirror(sub, next) {
    return {
      next: next || (v => nextTo(sub, v)),
      error: e => errorTo(sub, e),
      complete: () => completeTo(sub),
    };
  }

  // consume is the shared part of the operators that return a promise.
  // make(resolve, reject, stop) returns the observer; with ownSignal,
  // stop(reason) unsubscribes from the source. An invalid argument
  // rejects the promise, as for every promise-returning operation.
  function consume(source, options, ownSignal, make) {
    return new P((resolve, reject) => {
      check(source);
      let own, both, off = () => {};
      const observer = make(resolve, reject, reason => host.abort(own, reason));
      let signal = signalOption(options);
      if (ownSignal) {
        own = host.newSignal();
        if (signal) signal = both = host.anySignal(own, signal);
        else signal = own;
      }
      if (signal) {
        if (host.aborted(signal)) { reject(host.reason(signal)); return; }
        off = host.onAbort(signal, () => reject(host.reason(signal)));
      }
      const settle = () => {
        off();
        // Only the signal made here: the caller's stays linked.
        if (both) host.release(both);
      };
      subscribeTo(source, {
        next: v => observer.next(v),
        error(e) { settle(); observer.error(e); },
        complete() { settle(); observer.complete(); },
      }, signal);
    });
  }

  // tester wraps a predicate: it returns true or false, or undefined
  // when the predicate threw and the promise is rejected.
  function tester(predicate, reject, stop) {
    callback(predicate, "predicate");
    let index = 0;
    return value => {
      try { return !!apply(predicate, undefined, [value, index++]); }
      catch (e) { reject(e); stop(e); return undefined; }
    };
  }

  // ---- Conversion ----

  function toObservable(value) {
    if (isObservable(value)) return value;
    if (!isObject(value)) throw new TypeError("value cannot be converted to an Observable");
    if (getMethod(value, asyncIteratorSym)) return new Observable(sub => pullAsync(value, sub));
    if (getMethod(value, iteratorSym)) return new Observable(sub => pullSync(value, sub));
    if (host.isPromise(value)) {
      return new Observable(sub => {
        then(value, v => { nextTo(sub, v); completeTo(sub); }, e => errorTo(sub, e));
      });
    }
    throw new TypeError("value cannot be converted to an Observable");
  }

  function openIterator(value, method) {
    if (!method) throw new TypeError("value is not iterable");
    const iterator = apply(method, value, []);
    if (!isObject(iterator)) throw new TypeError("the iterator is not an object");
    return iterator;
  }
  function checkReturn(result) {
    if (!isObject(result)) throw new TypeError("the iterator's return() did not return an Object");
  }

  function pullSync(value, sub) {
    const signal = signalOf(sub);
    if (host.aborted(signal)) return;
    const iterator = openIterator(value, getMethod(value, iteratorSym));
    const next = iterator.next;
    if (host.aborted(signal)) return;
    let done = false;
    host.onAbort(signal, () => {
      if (done) return;
      done = true;
      host.callReport(() => {
        const close = getMethod(iterator, "return");
        if (close) checkReturn(apply(close, iterator, []));
      });
    });
    while (true) {
      let v;
      try {
        const result = apply(next, iterator, []);
        if (!isObject(result)) throw new TypeError("the iterator result is not an object");
        if (result.done) {
          done = true;
          completeTo(sub);
          return;
        }
        v = result.value;
      } catch (e) {
        done = true;
        errorTo(sub, e);
        return;
      }
      nextTo(sub, v);
      if (host.aborted(signal)) return;
    }
  }

  // openAsync returns {next(), close(reason)}, both returning promises,
  // over value's async iterator or, without one, its sync iterator.
  function openAsync(value) {
    const method = getMethod(value, asyncIteratorSym);
    const iterator = openIterator(value, method || getMethod(value, iteratorSym));
    let next, failed = false, failure;
    // An error in the "next" getter surfaces as a rejection.
    try { next = iterator.next; } catch (e) { failed = true; failure = e; }
    const step = () => {
      if (failed) throw failure;
      return apply(next, iterator, []);
    };
    const close = reason => {
      let result;
      try {
        const fn = getMethod(iterator, "return");
        if (!fn) return;
        result = call1m(fn, iterator, reason);
      } catch (e) { rejected(e); return; }
      then(resolved(result), checkReturn);
    };
    if (method) {
      return { next() { try { return resolved(step()); } catch (e) { return rejected(e); } }, close };
    }
    return {
      next() {
        try {
          const result = step();
          if (!isObject(result)) throw new TypeError("the iterator result is not an object");
          const done = !!result.done;
          return then(resolved(result.value), v => ({ value: v, done }));
        } catch (e) { return rejected(e); }
      },
      close,
    };
  }
  function call1m(fn, self, v) { return apply(fn, self, [v]); }

  function pullAsync(value, sub) {
    const signal = signalOf(sub);
    if (host.aborted(signal)) return;
    const iterator = openAsync(value);
    if (host.aborted(signal)) return;
    let done = false;
    host.onAbort(signal, () => {
      if (done) return;
      done = true;
      iterator.close(host.reason(signal));
    });
    const fail = e => { done = true; errorTo(sub, e); };
    const pull = () => {
      if (host.aborted(signal)) return;
      then(iterator.next(), result => {
        let v;
        try {
          if (!isObject(result)) throw new TypeError("the iterator result is not an object");
          if (result.done) {
            done = true;
            completeTo(sub);
            return;
          }
          v = result.value;
        } catch (e) { fail(e); return; }
        nextTo(sub, v);
        pull();
      }, fail);
    };
    pull();
  }

  // ---- Interface objects ----

  // Interface members are enumerable, unlike class members.
  function define(ctor, name) {
    const objs = [ctor.prototype, ctor];
    for (let i = 0; i < 2; i++) {
      const keys = ownKeys(objs[i]);
      for (let j = 0; j < keys.length; j++) {
        const k = keys[j];
        if (k === "constructor" || k === "prototype" || k === "length" || k === "name") continue;
        Object.defineProperty(objs[i], k, { enumerable: true });
      }
    }
    Object.defineProperty(ctor.prototype, Symbol.toStringTag, { value: name, configurable: true });
    Object.defineProperty(global, name, { value: ctor, writable: true, configurable: true });
  }
  define(Subscriber, "Subscriber");
  define(Observable, "Observable");

  return function(target, type, options) {
    return new Observable(sub => {
      const signal = signalOf(sub);
      if (host.aborted(signal)) return;
      host.onAbort(signal, host.listen(target, type, e => nextTo(sub, e), options));
    });
  };
})`
