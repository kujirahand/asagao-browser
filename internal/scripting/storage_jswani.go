//go:build asagao_js

package scripting

import (
	"errors"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// installStorage defines localStorage and sessionStorage for the
// page's origin (Issue #62). Both are Storage objects backed by the
// session's webstorage.Store: local areas persist across runs,
// session areas last for the process. Values are strings; property
// access (storage.name, storage["name"]) mirrors the named keys,
// with the methods and length taking precedence, as in browsers.
func (s *jswaniSession) installStorage() {
	origin := storageOrigin(s.pageURL)
	s.vm.Set("localStorage", s.storageObject(s.store.Local(origin)))
	s.vm.Set("sessionStorage", s.storageObject(s.store.Session(origin)))
}

// storageObject builds one Storage object for area. A Proxy over a
// target holding the methods gives named-key property access
// without letting a stored key shadow a method.
func (s *jswaniSession) storageObject(area *webstorage.Area) jswani.Value {
	vm := s.vm
	target := vm.NewObject()
	methods := map[string]bool{
		"getItem": true, "setItem": true, "removeItem": true,
		"clear": true, "key": true, "length": true,
	}
	target.Set("getItem", func(call jswani.FunctionCall) jswani.Value {
		if v, ok := area.Get(call.Argument(0).String()); ok {
			return vm.ToValue(v)
		}
		return jswani.Null()
	})
	target.Set("setItem", func(call jswani.FunctionCall) jswani.Value {
		key, val := call.Argument(0).String(), call.Argument(1).String()
		if err := area.Set(key, val); err != nil {
			if errors.Is(err, webstorage.ErrQuota) {
				s.throwQuota(key)
			}
			panic(err)
		}
		return jswani.Undefined()
	})
	target.Set("removeItem", func(call jswani.FunctionCall) jswani.Value {
		area.Remove(call.Argument(0).String())
		return jswani.Undefined()
	})
	target.Set("clear", func(jswani.FunctionCall) jswani.Value {
		area.Clear()
		return jswani.Undefined()
	})
	target.Set("key", func(call jswani.FunctionCall) jswani.Value {
		idx := int(call.Argument(0).ToInteger())
		if k, ok := area.Key(idx); ok {
			return vm.ToValue(k)
		}
		return jswani.Null()
	})
	// length is a live, non-enumerable, configurable accessor (it
	// must stay configurable: the Proxy ownKeys invariant requires
	// every non-configurable target key to be listed).
	if err := target.DefineAccessorProperty("length",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(area.Len()) }),
		nil, jswani.FLAG_TRUE, jswani.FLAG_FALSE); err != nil {
		s.log("error", "storage length: "+err.Error())
	}

	handler := vm.NewObject()
	handler.Set("get", func(call jswani.FunctionCall) jswani.Value {
		if sym, ok := call.Argument(1).(*jswani.Symbol); ok {
			if v := call.Argument(0).ToObject(vm).GetSymbol(sym); v != nil {
				return v
			}
			return jswani.Undefined()
		}
		prop := call.Argument(1).String()
		if methods[prop] {
			return call.Argument(0).ToObject(vm).Get(prop)
		}
		if v, ok := area.Get(prop); ok {
			return vm.ToValue(v)
		}
		if v := call.Argument(0).ToObject(vm).Get(prop); v != nil {
			return v
		}
		return jswani.Undefined()
	})
	handler.Set("set", func(call jswani.FunctionCall) jswani.Value {
		if _, ok := call.Argument(1).(*jswani.Symbol); ok {
			return vm.ToValue(false)
		}
		prop := call.Argument(1).String()
		if methods[prop] {
			return vm.ToValue(false)
		}
		if err := area.Set(prop, call.Argument(2).String()); err != nil {
			if errors.Is(err, webstorage.ErrQuota) {
				s.throwQuota(prop)
			}
			panic(err)
		}
		return vm.ToValue(true)
	})
	handler.Set("deleteProperty", func(call jswani.FunctionCall) jswani.Value {
		if _, ok := call.Argument(1).(*jswani.Symbol); ok {
			return vm.ToValue(true)
		}
		area.Remove(call.Argument(1).String())
		return vm.ToValue(true)
	})
	handler.Set("has", func(call jswani.FunctionCall) jswani.Value {
		if sym, ok := call.Argument(1).(*jswani.Symbol); ok {
			return vm.ToValue(call.Argument(0).ToObject(vm).GetSymbol(sym) != nil)
		}
		prop := call.Argument(1).String()
		_, stored := area.Get(prop)
		return vm.ToValue(methods[prop] || stored || call.Argument(0).ToObject(vm).Get(prop) != nil)
	})
	handler.Set("ownKeys", func(jswani.FunctionCall) jswani.Value {
		keys := area.Keys()
		vals := make([]any, len(keys))
		for i, k := range keys {
			vals[i] = k
		}
		return vm.ToValue(vals)
	})
	handler.Set("getOwnPropertyDescriptor", func(call jswani.FunctionCall) jswani.Value {
		if _, ok := call.Argument(1).(*jswani.Symbol); ok {
			return jswani.Undefined()
		}
		prop := call.Argument(1).String()
		if v, ok := area.Get(prop); ok {
			d := vm.NewObject()
			d.Set("value", v)
			d.Set("writable", true)
			d.Set("enumerable", true)
			d.Set("configurable", true)
			return d
		}
		return jswani.Undefined()
	})

	ctor, ok := jswani.AssertConstructor(vm.Get("Proxy"))
	if !ok {
		s.log("error", "Proxy is not available; storage falls back to methods only")
		return target
	}
	proxy, err := ctor(nil, target, handler)
	if err != nil {
		s.log("error", "storage proxy: "+err.Error())
		return target
	}
	return proxy
}

// throwQuota panics with a JS error named QuotaExceededError,
// matching the DOMException browsers throw when storage is full.
func (s *jswaniSession) throwQuota(key string) {
	errObj := s.vm.NewGoError(quotaError(key))
	_ = errObj.Set("name", "QuotaExceededError")
	panic(errObj)
}

// quotaError builds the error thrown when a storage area is full,
// named after the DOMException browsers throw in that case.
func quotaError(key string) error {
	return errors.New("QuotaExceededError: setting the value of " + key + " would exceed the storage quota")
}
