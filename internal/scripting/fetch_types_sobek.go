//go:build asagao_js

package scripting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/grafana/sobek"
)

// Fetch Web API types (Issue #112):
// AbortController, AbortSignal, FormData, Headers, Request, Response.

type abortSignalState struct {
	obj       *sobek.Object
	aborted   bool
	reason    sobek.Value
	listeners []*abortListener
	goHooks   []*abortHook
}

// abortHook is a Go-side abort callback registered on a signal. The
// pointer identity lets a settled fetch unregister its own hook so
// long-lived signals do not accumulate dead callbacks.
type abortHook struct{ fn func() }

type abortListener struct {
	val sobek.Value
	fn  sobek.Callable
}

type formDataEntry struct {
	name     string
	strVal   string
	blobVal  *sobek.Object
	blob     *blobData
	filename string
}

type formDataState struct {
	entries []formDataEntry
}

func (fd *formDataState) encodeMultipart() ([]byte, string) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, e := range fd.entries {
		if e.blob != nil {
			fn := e.filename
			if fn == "" {
				fn = e.blob.name
			}
			if fn == "" {
				fn = "blob"
			}
			ct := e.blob.typ
			if ct == "" {
				ct = "application/octet-stream"
			}
			h := make(textproto.MIMEHeader)
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escapeQuotes(e.name), escapeQuotes(fn)))
			h.Set("Content-Type", ct)
			part, err := w.CreatePart(h)
			if err == nil {
				_, _ = part.Write(e.blob.data)
			}
		} else {
			_ = w.WriteField(e.name, e.strVal)
		}
	}
	_ = w.Close()
	return buf.Bytes(), w.FormDataContentType()
}

func escapeQuotes(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	return strings.ReplaceAll(s, `"`, `\"`)
}

type headersState struct {
	h             http.Header
	hideSetCookie bool
}

type jsRequestData struct {
	url         string
	method      string
	headers     http.Header
	body        []byte
	hasBody     bool
	contentType string
	credentials string
	signal      *abortSignalState
	// used is the shared bodyUsed flag: consuming the body through the
	// Request object, fetch(), or new Request() all observe it.
	used bool
	// err is set when the body could not be taken from an input
	// Request because it was already used.
	err error
}

// credentialsMode returns the request's credentials mode, defaulting to
// "same-origin" as in the Fetch spec.
func (rd *jsRequestData) credentialsMode() string {
	if rd.credentials == "" {
		return "same-origin"
	}
	return rd.credentials
}

// credentialed reports whether the request is credentialed for CORS
// purposes (credentials: "include").
func (rd *jsRequestData) credentialed() bool {
	return rd.credentialsMode() == "include"
}

// credentialsModeValue maps the credentials mode string onto the
// credentialsMode used by the CORS request runner.
func (rd *jsRequestData) credentialsModeValue() credentialsMode {
	switch rd.credentialsMode() {
	case "omit":
		return credentialsOmit
	case "include":
		return credentialsInclude
	default:
		return credentialsSameOrigin
	}
}

func (s *sobekSession) installFetchTypes() {
	vm := s.vm
	if s.signals == nil {
		s.signals = map[*sobek.Object]*abortSignalState{}
	}
	if s.formDatas == nil {
		s.formDatas = map[*sobek.Object]*formDataState{}
	}
	if s.headersMap == nil {
		s.headersMap = map[*sobek.Object]*headersState{}
	}
	if s.reqData == nil {
		s.reqData = map[*sobek.Object]*jsRequestData{}
	}

	// ---- AbortSignal & AbortController ----
	sigProto := vm.NewObject()
	sigProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("AbortSignal"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	s.sigProto = sigProto

	newSignal := func() *abortSignalState {
		o := vm.NewObject()
		_ = o.SetPrototype(sigProto)
		st := &abortSignalState{obj: o, reason: sobek.Undefined()}
		_ = o.DefineAccessorProperty("aborted", vm.ToValue(func() bool { return st.aborted }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		_ = o.DefineAccessorProperty("reason", vm.ToValue(func() sobek.Value { return st.reason }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		_ = o.Set("onabort", sobek.Null())
		_ = o.Set("throwIfAborted", func(sobek.FunctionCall) sobek.Value {
			if st.aborted {
				panic(st.reason)
			}
			return sobek.Undefined()
		})
		_ = o.Set("addEventListener", func(call sobek.FunctionCall) sobek.Value {
			if call.Argument(0).String() != "abort" {
				return sobek.Undefined()
			}
			fn, ok := sobek.AssertFunction(call.Argument(1))
			if !ok {
				return sobek.Undefined()
			}
			for _, l := range st.listeners {
				if l.val.StrictEquals(call.Argument(1)) {
					return sobek.Undefined()
				}
			}
			st.listeners = append(st.listeners, &abortListener{val: call.Argument(1), fn: fn})
			return sobek.Undefined()
		})
		_ = o.Set("removeEventListener", func(call sobek.FunctionCall) sobek.Value {
			if call.Argument(0).String() != "abort" {
				return sobek.Undefined()
			}
			for i, l := range st.listeners {
				if l.val.StrictEquals(call.Argument(1)) {
					st.listeners = append(st.listeners[:i:i], st.listeners[i+1:]...)
					break
				}
			}
			return sobek.Undefined()
		})
		s.signals[o] = st
		return st
	}

	triggerAbort := func(st *abortSignalState, reason sobek.Value) {
		if st.aborted {
			return
		}
		st.aborted = true
		if reason == nil || sobek.IsUndefined(reason) {
			st.reason = s.namedError("AbortError", "The operation was aborted.")
		} else {
			st.reason = reason
		}
		hooks := st.goHooks
		st.goHooks = nil
		for _, h := range hooks {
			h.fn()
		}
		ev := vm.NewObject()
		_ = ev.Set("type", "abort")
		_ = ev.Set("target", st.obj)
		_ = ev.Set("currentTarget", st.obj)
		if on := st.obj.Get("onabort"); on != nil && !sobek.IsUndefined(on) && !sobek.IsNull(on) {
			if fn, ok := sobek.AssertFunction(on); ok {
				s.call("AbortSignal onabort", fn, st.obj, ev)
			}
		}
		for _, l := range append([]*abortListener(nil), st.listeners...) {
			s.call("AbortSignal abort", l.fn, st.obj, ev)
		}
	}

	sigCtor := vm.ToValue(func(sobek.ConstructorCall) *sobek.Object {
		panic(vm.NewTypeError("Illegal constructor"))
	}).ToObject(vm)
	_ = sigCtor.Set("prototype", sigProto)
	_ = sigProto.Set("constructor", sigCtor)
	_ = sigCtor.Set("abort", func(call sobek.FunctionCall) sobek.Value {
		st := newSignal()
		var reason sobek.Value
		if len(call.Arguments) > 0 {
			reason = call.Argument(0)
		}
		triggerAbort(st, reason)
		return st.obj
	})
	_ = sigCtor.Set("timeout", func(call sobek.FunctionCall) sobek.Value {
		ms := call.Argument(0).ToFloat()
		if !(ms >= 0) {
			ms = 0
		}
		st := newSignal()
		s.nextID++
		s.nextSeq++
		wrapped := func(sobek.FunctionCall) sobek.Value {
			triggerAbort(st, s.namedError("TimeoutError", "signal timed out"))
			return sobek.Undefined()
		}
		callable, _ := sobek.AssertFunction(vm.ToValue(wrapped))
		t := &jsTimer{
			id:   s.nextID,
			seq:  s.nextSeq,
			kind: timerInternal,
			name: "AbortSignal.timeout",
			when: s.clk.Now().Add(time.Duration(ms * float64(time.Millisecond))),
			fn:   callable,
		}
		s.timers[t.id] = t
		return st.obj
	})
	_ = sigCtor.Set("any", func(call sobek.FunctionCall) sobek.Value {
		st := newSignal()
		arrObj, ok := call.Argument(0).(*sobek.Object)
		if !ok {
			return st.obj
		}
		n := int(arrObj.Get("length").ToInteger())
		for i := 0; i < n; i++ {
			item, ok := arrObj.Get(itoa(i)).(*sobek.Object)
			if !ok {
				continue
			}
			src, exists := s.signals[item]
			if !exists {
				continue
			}
			if src.aborted {
				triggerAbort(st, src.reason)
				return st.obj
			}
			srcCopy := src
			srcCopy.goHooks = append(srcCopy.goHooks, &abortHook{fn: func() {
				triggerAbort(st, srcCopy.reason)
			}})
		}
		return st.obj
	})
	_ = vm.Set("AbortSignal", sigCtor)

	acProto := vm.NewObject()
	acProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("AbortController"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	acCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		o := call.This
		_ = o.SetPrototype(acProto)
		st := newSignal()
		_ = o.DefineAccessorProperty("signal", vm.ToValue(func() sobek.Value { return st.obj }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		_ = o.Set("abort", func(c sobek.FunctionCall) sobek.Value {
			var reason sobek.Value
			if len(c.Arguments) > 0 {
				reason = c.Argument(0)
			}
			triggerAbort(st, reason)
			return sobek.Undefined()
		})
		return nil
	}).ToObject(vm)
	_ = acCtor.Set("prototype", acProto)
	_ = acProto.Set("constructor", acCtor)
	_ = vm.Set("AbortController", acCtor)

	// ---- FormData ----
	fdProto := vm.NewObject()
	fdProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("FormData"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	fdCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		o := call.This
		_ = o.SetPrototype(fdProto)
		st := &formDataState{}
		s.formDatas[o] = st

		makeEntry := func(name string, val sobek.Value, filename string) formDataEntry {
			if bo, ok := val.(*sobek.Object); ok {
				if bd, exists := s.blobs[bo]; exists {
					return formDataEntry{name: name, blobVal: bo, blob: bd, filename: filename}
				}
			}
			return formDataEntry{name: name, strVal: val.String()}
		}
		entryValue := func(e formDataEntry) sobek.Value {
			if e.blobVal != nil {
				return e.blobVal
			}
			return vm.ToValue(e.strVal)
		}

		_ = o.Set("append", func(c sobek.FunctionCall) sobek.Value {
			if len(c.Arguments) < 2 {
				panic(vm.NewTypeError("FormData.append: 2 arguments required"))
			}
			fn := ""
			if len(c.Arguments) > 2 && !sobek.IsUndefined(c.Argument(2)) {
				fn = c.Argument(2).String()
			}
			st.entries = append(st.entries, makeEntry(c.Argument(0).String(), c.Argument(1), fn))
			return sobek.Undefined()
		})
		_ = o.Set("set", func(c sobek.FunctionCall) sobek.Value {
			if len(c.Arguments) < 2 {
				panic(vm.NewTypeError("FormData.set: 2 arguments required"))
			}
			name := c.Argument(0).String()
			fn := ""
			if len(c.Arguments) > 2 && !sobek.IsUndefined(c.Argument(2)) {
				fn = c.Argument(2).String()
			}
			ne := makeEntry(name, c.Argument(1), fn)
			replaced := false
			kept := st.entries[:0]
			for _, e := range st.entries {
				if e.name == name {
					if !replaced {
						kept = append(kept, ne)
						replaced = true
					}
					continue
				}
				kept = append(kept, e)
			}
			if !replaced {
				kept = append(kept, ne)
			}
			st.entries = kept
			return sobek.Undefined()
		})
		_ = o.Set("get", func(c sobek.FunctionCall) sobek.Value {
			name := c.Argument(0).String()
			for _, e := range st.entries {
				if e.name == name {
					return entryValue(e)
				}
			}
			return sobek.Null()
		})
		_ = o.Set("getAll", func(c sobek.FunctionCall) sobek.Value {
			name := c.Argument(0).String()
			var out []any
			for _, e := range st.entries {
				if e.name == name {
					out = append(out, entryValue(e))
				}
			}
			return vm.NewArray(out...)
		})
		_ = o.Set("has", func(c sobek.FunctionCall) sobek.Value {
			name := c.Argument(0).String()
			for _, e := range st.entries {
				if e.name == name {
					return vm.ToValue(true)
				}
			}
			return vm.ToValue(false)
		})
		_ = o.Set("delete", func(c sobek.FunctionCall) sobek.Value {
			name := c.Argument(0).String()
			kept := st.entries[:0]
			for _, e := range st.entries {
				if e.name != name {
					kept = append(kept, e)
				}
			}
			st.entries = kept
			return sobek.Undefined()
		})
		keys := func() *sobek.Object {
			return newLiveIterator(vm, func() []sobek.Value {
				out := make([]sobek.Value, len(st.entries))
				for i, e := range st.entries {
					out[i] = vm.ToValue(e.name)
				}
				return out
			})
		}
		values := func() *sobek.Object {
			return newLiveIterator(vm, func() []sobek.Value {
				out := make([]sobek.Value, len(st.entries))
				for i, e := range st.entries {
					out[i] = entryValue(e)
				}
				return out
			})
		}
		entries := func() *sobek.Object {
			return newLiveIterator(vm, func() []sobek.Value {
				out := make([]sobek.Value, len(st.entries))
				for i, e := range st.entries {
					out[i] = vm.NewArray(e.name, entryValue(e))
				}
				return out
			})
		}
		_ = o.Set("keys", keys)
		_ = o.Set("values", values)
		// [Symbol.iterator] must be the same function object as
		// entries (Web IDL iterable), so convert once and share it.
		entriesFn := vm.ToValue(entries)
		_ = o.Set("entries", entriesFn)
		_ = o.SetSymbol(sobek.SymIterator, entriesFn)
		_ = o.Set("forEach", func(c sobek.FunctionCall) sobek.Value {
			fn, ok := sobek.AssertFunction(c.Argument(0))
			if !ok {
				return sobek.Undefined()
			}
			thisArg := c.Argument(1)
			for _, e := range append([]formDataEntry(nil), st.entries...) {
				_, _ = fn(thisArg, entryValue(e), vm.ToValue(e.name), o)
			}
			return sobek.Undefined()
		})
		return nil
	}).ToObject(vm)
	_ = fdCtor.Set("prototype", fdProto)
	_ = fdProto.Set("constructor", fdCtor)
	_ = vm.Set("FormData", fdCtor)

	// ---- Headers ----
	hdrProto := vm.NewObject()
	hdrProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("Headers"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	s.hdrProto = hdrProto

	hdrCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		h := http.Header{}
		if len(call.Arguments) > 0 && !sobek.IsUndefined(call.Argument(0)) && !sobek.IsNull(call.Argument(0)) {
			s.populateHeaders(h, call.Argument(0))
		}
		s.initHeadersObject(call.This, h, false)
		return nil
	}).ToObject(vm)
	_ = hdrCtor.Set("prototype", hdrProto)
	_ = hdrProto.Set("constructor", hdrCtor)
	_ = vm.Set("Headers", hdrCtor)

	// ---- Request ----
	reqProto := vm.NewObject()
	reqProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("Request"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	s.reqProto = reqProto

	reqCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("Request: 1 argument required"))
		}
		rd := s.parseRequestArgs(call.Arguments)
		if rd.err != nil {
			panic(vm.NewTypeError(rd.err.Error()))
		}
		s.initRequestObject(call.This, rd)
		return nil
	}).ToObject(vm)
	_ = reqCtor.Set("prototype", reqProto)
	_ = reqProto.Set("constructor", reqCtor)
	_ = vm.Set("Request", reqCtor)

	// ---- Response ----
	respProto := vm.NewObject()
	respProto.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("Response"),
		sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	s.respProto = respProto

	respCtor := vm.ToValue(func(call sobek.ConstructorCall) *sobek.Object {
		res := xhrResult{
			status:     200,
			statusText: "",
			headers:    http.Header{},
		}
		if len(call.Arguments) > 0 && !sobek.IsUndefined(call.Argument(0)) && !sobek.IsNull(call.Argument(0)) {
			bodyBytes, ct := s.extractBodyBytes(call.Argument(0))
			res.body = bodyBytes
			if ct != "" {
				res.headers.Set("Content-Type", ct)
			}
		}
		if len(call.Arguments) > 1 && !sobek.IsUndefined(call.Argument(1)) && !sobek.IsNull(call.Argument(1)) {
			if init, ok := call.Argument(1).(*sobek.Object); ok {
				if sv := init.Get("status"); sv != nil && !sobek.IsUndefined(sv) {
					st := int(sv.ToInteger())
					if st < 200 || st > 599 {
						panic(s.newRangeError("Response: status must be in range 200..599"))
					}
					res.status = st
				}
				if stv := init.Get("statusText"); stv != nil && !sobek.IsUndefined(stv) {
					res.statusText = stv.String()
				}
				if hv := init.Get("headers"); hv != nil && !sobek.IsUndefined(hv) && !sobek.IsNull(hv) {
					h := http.Header{}
					s.populateHeaders(h, hv)
					for k, vals := range h {
						res.headers[k] = append([]string(nil), vals...)
					}
				}
			}
		}
		s.initFetchResponse(call.This, res, "", "default")
		return nil
	}).ToObject(vm)
	_ = respCtor.Set("prototype", respProto)
	_ = respProto.Set("constructor", respCtor)
	_ = respCtor.Set("json", func(call sobek.FunctionCall) sobek.Value {
		b, err := json.Marshal(call.Argument(0).Export())
		if err != nil {
			panic(vm.NewTypeError("Response.json: " + err.Error()))
		}
		res := xhrResult{
			status:  200,
			headers: http.Header{"Content-Type": {"application/json"}},
			body:    b,
		}
		if len(call.Arguments) > 1 && !sobek.IsUndefined(call.Argument(1)) && !sobek.IsNull(call.Argument(1)) {
			if init, ok := call.Argument(1).(*sobek.Object); ok {
				if sv := init.Get("status"); sv != nil && !sobek.IsUndefined(sv) {
					res.status = int(sv.ToInteger())
				}
				if stv := init.Get("statusText"); stv != nil && !sobek.IsUndefined(stv) {
					res.statusText = stv.String()
				}
				if hv := init.Get("headers"); hv != nil && !sobek.IsUndefined(hv) && !sobek.IsNull(hv) {
					s.populateHeaders(res.headers, hv)
				}
			}
		}
		o := vm.NewObject()
		return s.initFetchResponse(o, res, "", "default")
	})
	_ = respCtor.Set("redirect", func(call sobek.FunctionCall) sobek.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("Response.redirect: url required"))
		}
		raw := call.Argument(0).String()
		u, err := url.Parse(raw)
		if err != nil {
			panic(vm.NewTypeError("Response.redirect: invalid URL"))
		}
		if base := s.resolveBaseURL(); base != nil {
			u = base.ResolveReference(u)
		}
		status := 302
		if len(call.Arguments) > 1 && !sobek.IsUndefined(call.Argument(1)) {
			status = int(call.Argument(1).ToInteger())
		}
		switch status {
		case 301, 302, 303, 307, 308:
		default:
			panic(s.newRangeError("Response.redirect: invalid redirect status"))
		}
		o := vm.NewObject()
		return s.initFetchResponse(o, xhrResult{
			status:  status,
			headers: http.Header{"Location": {u.String()}},
		}, "", "default")
	})
	_ = respCtor.Set("error", func(sobek.FunctionCall) sobek.Value {
		o := vm.NewObject()
		return s.initFetchResponse(o, xhrResult{
			status:  0,
			headers: http.Header{},
		}, "", "error")
	})
	_ = vm.Set("Response", respCtor)
}

func (s *sobekSession) populateHeaders(h http.Header, v sobek.Value) {
	vm := s.vm
	if o, ok := v.(*sobek.Object); ok {
		if st, exists := s.headersMap[o]; exists {
			for k, vals := range st.h {
				if st.hideSetCookie && isCookieResponseHeader(k) {
					continue
				}
				for _, val := range vals {
					h.Add(k, val)
				}
			}
			return
		}
	}
	if arr, ok := v.Export().([]interface{}); ok {
		for _, e := range arr {
			if pair, ok := e.([]interface{}); ok && len(pair) == 2 {
				name, _ := pair[0].(string)
				val, _ := pair[1].(string)
				if name != "" {
					h.Add(name, val)
				}
			}
		}
		return
	}
	if o := v.ToObject(vm); o != nil {
		for _, k := range o.Keys() {
			if k != "" {
				h.Add(k, o.Get(k).String())
			}
		}
	}
}

func isCookieResponseHeader(name string) bool {
	return strings.EqualFold(name, "Set-Cookie") || strings.EqualFold(name, "Set-Cookie2")
}

func (s *sobekSession) newHeadersObject(h http.Header, hideSetCookie bool) *sobek.Object {
	o := s.vm.NewObject()
	return s.initHeadersObject(o, h, hideSetCookie)
}

func (s *sobekSession) initHeadersObject(o *sobek.Object, h http.Header, hideSetCookie bool) *sobek.Object {
	vm := s.vm
	if h == nil {
		h = http.Header{}
	}
	_ = o.SetPrototype(s.hdrProto)
	st := &headersState{h: h, hideSetCookie: hideSetCookie}
	s.headersMap[o] = st

	hidden := func(name string) bool {
		return st.hideSetCookie && isCookieResponseHeader(name)
	}
	sortedNames := func() []string {
		var names []string
		for k := range st.h {
			if hidden(k) {
				continue
			}
			names = append(names, strings.ToLower(k))
		}
		sort.Strings(names)
		return names
	}
	getJoined := func(name string) (string, bool) {
		if hidden(name) {
			return "", false
		}
		vals := st.h.Values(name)
		if len(vals) == 0 {
			return "", false
		}
		return strings.Join(vals, ", "), true
	}

	_ = o.Set("append", func(name, value string) {
		st.h.Add(name, value)
	})
	_ = o.Set("set", func(name, value string) {
		st.h.Set(name, value)
	})
	_ = o.Set("delete", func(name string) {
		st.h.Del(name)
	})
	_ = o.Set("get", func(name string) sobek.Value {
		if v, ok := getJoined(name); ok {
			return vm.ToValue(v)
		}
		return sobek.Null()
	})
	_ = o.Set("has", func(name string) bool {
		_, ok := getJoined(name)
		return ok
	})
	keys := func() *sobek.Object {
		return newLiveIterator(vm, func() []sobek.Value {
			names := sortedNames()
			out := make([]sobek.Value, len(names))
			for i, n := range names {
				out[i] = vm.ToValue(n)
			}
			return out
		})
	}
	values := func() *sobek.Object {
		return newLiveIterator(vm, func() []sobek.Value {
			names := sortedNames()
			out := make([]sobek.Value, len(names))
			for i, n := range names {
				v, _ := getJoined(n)
				out[i] = vm.ToValue(v)
			}
			return out
		})
	}
	entries := func() *sobek.Object {
		return newLiveIterator(vm, func() []sobek.Value {
			names := sortedNames()
			out := make([]sobek.Value, len(names))
			for i, n := range names {
				v, _ := getJoined(n)
				out[i] = vm.NewArray(n, v)
			}
			return out
		})
	}
	_ = o.Set("keys", keys)
	_ = o.Set("values", values)
	// [Symbol.iterator] must be the same function object as entries
	// (Web IDL iterable), so convert once and share it.
	entriesFn := vm.ToValue(entries)
	_ = o.Set("entries", entriesFn)
	_ = o.SetSymbol(sobek.SymIterator, entriesFn)
	_ = o.Set("forEach", func(call sobek.FunctionCall) sobek.Value {
		fn, ok := sobek.AssertFunction(call.Argument(0))
		if !ok {
			return sobek.Undefined()
		}
		thisArg := call.Argument(1)
		for _, n := range sortedNames() {
			v, _ := getJoined(n)
			_, _ = fn(thisArg, vm.ToValue(v), vm.ToValue(n), o)
		}
		return sobek.Undefined()
	})
	return o
}

func (s *sobekSession) extractBodyBytes(v sobek.Value) ([]byte, string) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return nil, ""
	}
	if o, ok := v.(*sobek.Object); ok {
		if fd, exists := s.formDatas[o]; exists {
			return fd.encodeMultipart()
		}
		if bd, exists := s.blobs[o]; exists {
			return append([]byte(nil), bd.data...), bd.typ
		}
	}
	if buf, off, length, ok := viewBytes(v); ok {
		cp := make([]byte, length)
		copy(cp, buf[off:off+length])
		return cp, ""
	}
	return []byte(v.String()), "text/plain;charset=UTF-8"
}

func (s *sobekSession) parseRequestArgs(args []sobek.Value) *jsRequestData {
	vm := s.vm
	rd := &jsRequestData{
		method:      http.MethodGet,
		headers:     http.Header{},
		credentials: "same-origin",
	}
	var input sobek.Value = sobek.Undefined()
	if len(args) > 0 {
		input = args[0]
	}
	if str, ok := input.Export().(string); ok {
		rd.url = str
	} else if o, ok := input.(*sobek.Object); ok {
		if prev, exists := s.reqData[o]; exists {
			rd.url = prev.url
			rd.method = prev.method
			rd.headers = prev.headers.Clone()
			rd.credentials = prev.credentials
			if prev.hasBody {
				// Taking the body consumes the input Request (its
				// bodyUsed becomes true), unless an init body
				// replaces it below.
				initHasBody := false
				if len(args) > 1 && !sobek.IsUndefined(args[1]) && !sobek.IsNull(args[1]) {
					if io2 := args[1].ToObject(vm); io2 != nil {
						if bv := io2.Get("body"); bv != nil && !sobek.IsUndefined(bv) && !sobek.IsNull(bv) {
							initHasBody = true
						}
					}
				}
				if !initHasBody {
					if prev.used {
						rd.err = errors.New("Request body is already used")
					} else {
						prev.used = true
						rd.body = append([]byte(nil), prev.body...)
						rd.hasBody = true
						rd.contentType = prev.contentType
					}
				}
			}
			rd.signal = prev.signal
		} else {
			if uv := o.Get("url"); uv != nil && !sobek.IsUndefined(uv) {
				rd.url = uv.String()
			}
			s.applyRequestInit(rd, o)
		}
	}
	if len(args) > 1 && !sobek.IsUndefined(args[1]) && !sobek.IsNull(args[1]) {
		if initObj := args[1].ToObject(vm); initObj != nil {
			s.applyRequestInit(rd, initObj)
		}
	}
	// Resolve relative URL against current page URL
	if parsed, err := url.Parse(rd.url); err == nil {
		if base := s.resolveBaseURL(); base != nil {
			rd.url = base.ResolveReference(parsed).String()
		}
	}
	return rd
}

func (s *sobekSession) applyRequestInit(rd *jsRequestData, o *sobek.Object) {
	if v := o.Get("method"); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
		rd.method = strings.ToUpper(v.String())
	}
	if v := o.Get("headers"); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
		h := http.Header{}
		s.populateHeaders(h, v)
		rd.headers = h
	}
	if v := o.Get("body"); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
		b, ct := s.extractBodyBytes(v)
		rd.body = b
		rd.hasBody = true
		rd.contentType = ct
	}
	if v := o.Get("credentials"); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
		if credentials := v.String(); credentials != "" {
			rd.credentials = credentials
		}
	}
	if v := o.Get("signal"); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
		if so, ok := v.(*sobek.Object); ok {
			if st, exists := s.signals[so]; exists {
				rd.signal = st
			}
		}
	}
}

func (s *sobekSession) initRequestObject(o *sobek.Object, rd *jsRequestData) *sobek.Object {
	vm := s.vm
	_ = o.SetPrototype(s.reqProto)
	s.reqData[o] = rd

	_ = o.Set("url", rd.url)
	_ = o.Set("method", rd.method)
	_ = o.Set("headers", s.newHeadersObject(rd.headers, false))
	_ = o.Set("credentials", rd.credentialsMode())
	if rd.signal != nil {
		_ = o.Set("signal", rd.signal.obj)
	} else {
		_ = o.Set("signal", sobek.Null())
	}

	_ = o.DefineAccessorProperty("bodyUsed", vm.ToValue(func() bool { return rd.used }), nil, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
	consume := func() ([]byte, bool) {
		if rd.used {
			return nil, false
		}
		rd.used = true
		return rd.body, true
	}
	_ = o.Set("text", func() sobek.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			_ = reject(vm.NewTypeError("Body has already been consumed"))
			return vm.ToValue(p)
		}
		_ = resolve(vm.ToValue(string(b)))
		return vm.ToValue(p)
	})
	_ = o.Set("json", func() sobek.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			_ = reject(vm.NewTypeError("Body has already been consumed"))
			return vm.ToValue(p)
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			_ = reject(s.namedError("SyntaxError", err.Error()))
			return vm.ToValue(p)
		}
		_ = resolve(vm.ToValue(v))
		return vm.ToValue(p)
	})
	_ = o.Set("arrayBuffer", func() sobek.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			_ = reject(vm.NewTypeError("Body has already been consumed"))
			return vm.ToValue(p)
		}
		_ = resolve(s.newArrayBuffer(b))
		return vm.ToValue(p)
	})
	_ = o.Set("blob", func() sobek.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			_ = reject(vm.NewTypeError("Body has already been consumed"))
			return vm.ToValue(p)
		}
		_ = resolve(s.newBlobObject(b, rd.headers.Get("Content-Type")))
		return vm.ToValue(p)
	})
	_ = o.Set("clone", func() sobek.Value {
		if rd.used {
			panic(vm.NewTypeError("Request body is already used"))
		}
		cp := &jsRequestData{
			url:         rd.url,
			method:      rd.method,
			headers:     rd.headers.Clone(),
			body:        append([]byte(nil), rd.body...),
			hasBody:     rd.hasBody,
			contentType: rd.contentType,
			credentials: rd.credentials,
			signal:      rd.signal,
		}
		no := vm.NewObject()
		return s.initRequestObject(no, cp)
	})
	return o
}
