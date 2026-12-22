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

	"github.com/kujirahand/jswani-go/jswani"
)

// Fetch Web API types (Issue #112):
// AbortController, AbortSignal, FormData, Headers, Request, Response.

type abortSignalState struct {
	obj       *jswani.Object
	aborted   bool
	reason    jswani.Value
	listeners []*abortListener
	goHooks   []*abortHook
}

// abortHook is a Go-side abort callback registered on a signal. The
// pointer identity lets a settled fetch unregister its own hook so
// long-lived signals do not accumulate dead callbacks.
type abortHook struct{ fn func() }

type abortListener struct {
	val jswani.Value
	fn  jswani.Callable
}

type formDataEntry struct {
	name     string
	strVal   string
	blobVal  *jswani.Object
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

func (s *jswaniSession) installFetchTypes() {
	vm := s.vm
	if s.signals == nil {
		s.signals = map[*jswani.Object]*abortSignalState{}
	}
	if s.formDatas == nil {
		s.formDatas = map[*jswani.Object]*formDataState{}
	}
	if s.headersMap == nil {
		s.headersMap = map[*jswani.Object]*headersState{}
	}
	if s.reqData == nil {
		s.reqData = map[*jswani.Object]*jsRequestData{}
	}

	// ---- AbortSignal & AbortController ----
	sigProto := vm.NewObject()
	sigProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("AbortSignal"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.sigProto = sigProto

	newSignal := func() *abortSignalState {
		o := vm.NewObject()
		_ = o.SetPrototype(sigProto)
		st := &abortSignalState{obj: o, reason: jswani.Undefined()}
		_ = o.DefineAccessorProperty("aborted", vm.ToValue(func() bool { return st.aborted }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("reason", vm.ToValue(func() jswani.Value { return st.reason }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.Set("onabort", jswani.Null())
		_ = o.Set("throwIfAborted", func(jswani.FunctionCall) jswani.Value {
			if st.aborted {
				panic(st.reason)
			}
			return jswani.Undefined()
		})
		_ = o.Set("addEventListener", func(call jswani.FunctionCall) jswani.Value {
			if call.Argument(0).String() != "abort" {
				return jswani.Undefined()
			}
			fn, ok := jswani.AssertFunction(call.Argument(1))
			if !ok {
				return jswani.Undefined()
			}
			for _, l := range st.listeners {
				if l.val.StrictEquals(call.Argument(1)) {
					return jswani.Undefined()
				}
			}
			st.listeners = append(st.listeners, &abortListener{val: call.Argument(1), fn: fn})
			return jswani.Undefined()
		})
		_ = o.Set("removeEventListener", func(call jswani.FunctionCall) jswani.Value {
			if call.Argument(0).String() != "abort" {
				return jswani.Undefined()
			}
			for i, l := range st.listeners {
				if l.val.StrictEquals(call.Argument(1)) {
					st.listeners = append(st.listeners[:i:i], st.listeners[i+1:]...)
					break
				}
			}
			return jswani.Undefined()
		})
		s.signals[o] = st
		return st
	}

	triggerAbort := func(st *abortSignalState, reason jswani.Value) {
		if st.aborted {
			return
		}
		st.aborted = true
		if reason.IsZero() || jswani.IsUndefined(reason) {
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
		if on := st.obj.Get("onabort"); !on.IsZero() && !jswani.IsUndefined(on) && !jswani.IsNull(on) {
			if fn, ok := jswani.AssertFunction(on); ok {
				s.call("AbortSignal onabort", fn, st.obj.Val(), ev.Val())
			}
		}
		for _, l := range append([]*abortListener(nil), st.listeners...) {
			s.call("AbortSignal abort", l.fn, st.obj.Val(), ev.Val())
		}
	}

	sigCtor := vm.ToValue(func(jswani.ConstructorCall) *jswani.Object {
		panic(vm.NewTypeError("Illegal constructor"))
	}).ToObject(vm)
	_ = sigCtor.Set("prototype", sigProto)
	_ = sigProto.Set("constructor", sigCtor)
	_ = sigCtor.Set("abort", func(call jswani.FunctionCall) jswani.Value {
		st := newSignal()
		var reason jswani.Value
		if len(call.Arguments) > 0 {
			reason = call.Argument(0)
		}
		triggerAbort(st, reason)
		return st.obj.Val()
	})
	_ = sigCtor.Set("timeout", func(call jswani.FunctionCall) jswani.Value {
		ms := call.Argument(0).ToFloat()
		if !(ms >= 0) {
			ms = 0
		}
		st := newSignal()
		s.nextID++
		s.nextSeq++
		wrapped := func(jswani.FunctionCall) jswani.Value {
			triggerAbort(st, s.namedError("TimeoutError", "signal timed out"))
			return jswani.Undefined()
		}
		callable, _ := jswani.AssertFunction(vm.ToValue(wrapped))
		t := &jsTimer{
			id:   s.nextID,
			seq:  s.nextSeq,
			kind: timerInternal,
			name: "AbortSignal.timeout",
			when: s.clk.Now().Add(time.Duration(ms * float64(time.Millisecond))),
			fn:   callable,
		}
		s.timers[t.id] = t
		return st.obj.Val()
	})
	_ = sigCtor.Set("any", func(call jswani.FunctionCall) jswani.Value {
		st := newSignal()
		arrObj, ok := call.Argument(0).AsObject()
		if !ok {
			return st.obj.Val()
		}
		n := int(arrObj.Get("length").ToInteger())
		for i := 0; i < n; i++ {
			item, ok := arrObj.Get(itoa(i)).AsObject()
			if !ok {
				continue
			}
			src, exists := s.signals[item]
			if !exists {
				continue
			}
			if src.aborted {
				triggerAbort(st, src.reason)
				return st.obj.Val()
			}
			srcCopy := src
			srcCopy.goHooks = append(srcCopy.goHooks, &abortHook{fn: func() {
				triggerAbort(st, srcCopy.reason)
			}})
		}
		return st.obj.Val()
	})
	_ = vm.Set("AbortSignal", sigCtor)

	acProto := vm.NewObject()
	acProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("AbortController"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	acCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		o := call.This
		_ = o.SetPrototype(acProto)
		st := newSignal()
		_ = o.DefineAccessorProperty("signal", vm.ToValue(func() jswani.Value { return st.obj.Val() }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.Set("abort", func(c jswani.FunctionCall) jswani.Value {
			var reason jswani.Value
			if len(c.Arguments) > 0 {
				reason = c.Argument(0)
			}
			triggerAbort(st, reason)
			return jswani.Undefined()
		})
		return nil
	}).ToObject(vm)
	_ = acCtor.Set("prototype", acProto)
	_ = acProto.Set("constructor", acCtor)
	_ = vm.Set("AbortController", acCtor)

	// ---- FormData ----
	fdProto := vm.NewObject()
	fdProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("FormData"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	fdCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		o := call.This
		_ = o.SetPrototype(fdProto)
		st := &formDataState{}
		s.formDatas[o] = st
		// new FormData(form) starts from the form's entry list
		// (Issue #866).
		if len(call.Arguments) > 0 && s.b != nil {
			st.entries = append(st.entries, s.b.formDataEntriesOf(call.Argument(0))...)
		}

		makeEntry := func(name string, val jswani.Value, filename string) formDataEntry {
			if bo, ok := val.AsObject(); ok {
				if bd, exists := s.blobs[bo]; exists {
					return formDataEntry{name: name, blobVal: bo, blob: bd, filename: filename}
				}
			}
			return formDataEntry{name: name, strVal: val.String()}
		}
		entryValue := func(e formDataEntry) jswani.Value {
			if e.blobVal != nil {
				return e.blobVal.Val()
			}
			return vm.ToValue(e.strVal)
		}

		_ = o.Set("append", func(c jswani.FunctionCall) jswani.Value {
			if len(c.Arguments) < 2 {
				panic(vm.NewTypeError("FormData.append: 2 arguments required"))
			}
			fn := ""
			if len(c.Arguments) > 2 && !jswani.IsUndefined(c.Argument(2)) {
				fn = c.Argument(2).String()
			}
			st.entries = append(st.entries, makeEntry(c.Argument(0).String(), c.Argument(1), fn))
			return jswani.Undefined()
		})
		_ = o.Set("set", func(c jswani.FunctionCall) jswani.Value {
			if len(c.Arguments) < 2 {
				panic(vm.NewTypeError("FormData.set: 2 arguments required"))
			}
			name := c.Argument(0).String()
			fn := ""
			if len(c.Arguments) > 2 && !jswani.IsUndefined(c.Argument(2)) {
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
			return jswani.Undefined()
		})
		_ = o.Set("get", func(c jswani.FunctionCall) jswani.Value {
			name := c.Argument(0).String()
			for _, e := range st.entries {
				if e.name == name {
					return entryValue(e)
				}
			}
			return jswani.Null()
		})
		_ = o.Set("getAll", func(c jswani.FunctionCall) jswani.Value {
			name := c.Argument(0).String()
			var out []any
			for _, e := range st.entries {
				if e.name == name {
					out = append(out, entryValue(e))
				}
			}
			return vm.NewArray(out...).Val()
		})
		_ = o.Set("has", func(c jswani.FunctionCall) jswani.Value {
			name := c.Argument(0).String()
			for _, e := range st.entries {
				if e.name == name {
					return vm.ToValue(true)
				}
			}
			return vm.ToValue(false)
		})
		_ = o.Set("delete", func(c jswani.FunctionCall) jswani.Value {
			name := c.Argument(0).String()
			kept := st.entries[:0]
			for _, e := range st.entries {
				if e.name != name {
					kept = append(kept, e)
				}
			}
			st.entries = kept
			return jswani.Undefined()
		})
		keys := func() *jswani.Object {
			return newLiveIterator(vm, func() []jswani.Value {
				out := make([]jswani.Value, len(st.entries))
				for i, e := range st.entries {
					out[i] = vm.ToValue(e.name)
				}
				return out
			})
		}
		values := func() *jswani.Object {
			return newLiveIterator(vm, func() []jswani.Value {
				out := make([]jswani.Value, len(st.entries))
				for i, e := range st.entries {
					out[i] = entryValue(e)
				}
				return out
			})
		}
		entries := func() *jswani.Object {
			return newLiveIterator(vm, func() []jswani.Value {
				out := make([]jswani.Value, len(st.entries))
				for i, e := range st.entries {
					out[i] = vm.NewArray(e.name, entryValue(e)).Val()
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
		_ = o.SetSymbol(jswani.SymIterator, entriesFn)
		_ = o.Set("forEach", func(c jswani.FunctionCall) jswani.Value {
			fn, ok := jswani.AssertFunction(c.Argument(0))
			if !ok {
				return jswani.Undefined()
			}
			thisArg := c.Argument(1)
			for _, e := range append([]formDataEntry(nil), st.entries...) {
				_, _ = fn(thisArg, entryValue(e), vm.ToValue(e.name), o.Val())
			}
			return jswani.Undefined()
		})
		return nil
	}).ToObject(vm)
	_ = fdCtor.Set("prototype", fdProto)
	_ = fdProto.Set("constructor", fdCtor)
	_ = vm.Set("FormData", fdCtor)

	// ---- Headers ----
	hdrProto := vm.NewObject()
	hdrProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("Headers"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.hdrProto = hdrProto

	hdrCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		h := http.Header{}
		if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) && !jswani.IsNull(call.Argument(0)) {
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
	reqProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("Request"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.reqProto = reqProto

	reqCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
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
	respProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("Response"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.respProto = respProto

	respCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		res := xhrResult{
			status:     200,
			statusText: "",
			headers:    http.Header{},
		}
		if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) && !jswani.IsNull(call.Argument(0)) {
			bodyBytes, ct := s.extractBodyBytes(call.Argument(0))
			res.body = bodyBytes
			if ct != "" {
				res.headers.Set("Content-Type", ct)
			}
		}
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
			if init, ok := call.Argument(1).AsObject(); ok {
				if sv := init.Get("status"); !sv.IsZero() && !jswani.IsUndefined(sv) {
					st := int(sv.ToInteger())
					if st < 200 || st > 599 {
						panic(s.newRangeError("Response: status must be in range 200..599"))
					}
					res.status = st
				}
				if stv := init.Get("statusText"); !stv.IsZero() && !jswani.IsUndefined(stv) {
					res.statusText = stv.String()
				}
				if hv := init.Get("headers"); !hv.IsZero() && !jswani.IsUndefined(hv) && !jswani.IsNull(hv) {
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
	_ = respCtor.Set("json", func(call jswani.FunctionCall) jswani.Value {
		b, err := json.Marshal(call.Argument(0).Export())
		if err != nil {
			panic(vm.NewTypeError("Response.json: " + err.Error()))
		}
		res := xhrResult{
			status:  200,
			headers: http.Header{"Content-Type": {"application/json"}},
			body:    b,
		}
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
			if init, ok := call.Argument(1).AsObject(); ok {
				if sv := init.Get("status"); !sv.IsZero() && !jswani.IsUndefined(sv) {
					res.status = int(sv.ToInteger())
				}
				if stv := init.Get("statusText"); !stv.IsZero() && !jswani.IsUndefined(stv) {
					res.statusText = stv.String()
				}
				if hv := init.Get("headers"); !hv.IsZero() && !jswani.IsUndefined(hv) && !jswani.IsNull(hv) {
					s.populateHeaders(res.headers, hv)
				}
			}
		}
		o := vm.NewObject()
		return s.initFetchResponse(o, res, "", "default").Val()
	})
	_ = respCtor.Set("redirect", func(call jswani.FunctionCall) jswani.Value {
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
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) {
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
		}, "", "default").Val()
	})
	_ = respCtor.Set("error", func(jswani.FunctionCall) jswani.Value {
		o := vm.NewObject()
		return s.initFetchResponse(o, xhrResult{
			status:  0,
			headers: http.Header{},
		}, "", "error").Val()
	})
	_ = vm.Set("Response", respCtor)
}

func (s *jswaniSession) populateHeaders(h http.Header, v jswani.Value) {
	vm := s.vm
	if o, ok := v.AsObject(); ok {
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

func (s *jswaniSession) newHeadersObject(h http.Header, hideSetCookie bool) *jswani.Object {
	o := s.vm.NewObject()
	return s.initHeadersObject(o, h, hideSetCookie)
}

func (s *jswaniSession) initHeadersObject(o *jswani.Object, h http.Header, hideSetCookie bool) *jswani.Object {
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
	_ = o.Set("get", func(name string) jswani.Value {
		if v, ok := getJoined(name); ok {
			return vm.ToValue(v)
		}
		return jswani.Null()
	})
	_ = o.Set("has", func(name string) bool {
		_, ok := getJoined(name)
		return ok
	})
	keys := func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			names := sortedNames()
			out := make([]jswani.Value, len(names))
			for i, n := range names {
				out[i] = vm.ToValue(n)
			}
			return out
		})
	}
	values := func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			names := sortedNames()
			out := make([]jswani.Value, len(names))
			for i, n := range names {
				v, _ := getJoined(n)
				out[i] = vm.ToValue(v)
			}
			return out
		})
	}
	entries := func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			names := sortedNames()
			out := make([]jswani.Value, len(names))
			for i, n := range names {
				v, _ := getJoined(n)
				out[i] = vm.NewArray(n, v).Val()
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
	_ = o.SetSymbol(jswani.SymIterator, entriesFn)
	_ = o.Set("forEach", func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			return jswani.Undefined()
		}
		thisArg := call.Argument(1)
		for _, n := range sortedNames() {
			v, _ := getJoined(n)
			_, _ = fn(thisArg, vm.ToValue(v), vm.ToValue(n), o.Val())
		}
		return jswani.Undefined()
	})
	return o
}

func (s *jswaniSession) extractBodyBytes(v jswani.Value) ([]byte, string) {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil, ""
	}
	if o, ok := v.AsObject(); ok {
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

func (s *jswaniSession) parseRequestArgs(args []jswani.Value) *jsRequestData {
	vm := s.vm
	rd := &jsRequestData{
		method:      http.MethodGet,
		headers:     http.Header{},
		credentials: "same-origin",
	}
	var input jswani.Value = jswani.Undefined()
	if len(args) > 0 {
		input = args[0]
	}
	if str, ok := input.Export().(string); ok {
		rd.url = str
	} else if o, ok := input.AsObject(); ok {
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
				if len(args) > 1 && !jswani.IsUndefined(args[1]) && !jswani.IsNull(args[1]) {
					if io2 := args[1].ToObject(vm); io2 != nil {
						if bv := io2.Get("body"); !bv.IsZero() && !jswani.IsUndefined(bv) && !jswani.IsNull(bv) {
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
			if uv := o.Get("url"); !uv.IsZero() && !jswani.IsUndefined(uv) {
				rd.url = uv.String()
			}
			s.applyRequestInit(rd, o)
		}
	}
	if len(args) > 1 && !jswani.IsUndefined(args[1]) && !jswani.IsNull(args[1]) {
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

func (s *jswaniSession) applyRequestInit(rd *jsRequestData, o *jswani.Object) {
	if v := o.Get("method"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		rd.method = strings.ToUpper(v.String())
	}
	if v := o.Get("headers"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		h := http.Header{}
		s.populateHeaders(h, v)
		rd.headers = h
	}
	if v := o.Get("body"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		b, ct := s.extractBodyBytes(v)
		rd.body = b
		rd.hasBody = true
		rd.contentType = ct
	}
	if v := o.Get("credentials"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		if credentials := v.String(); credentials != "" {
			rd.credentials = credentials
		}
	}
	if v := o.Get("signal"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		if so, ok := v.AsObject(); ok {
			if st, exists := s.signals[so]; exists {
				rd.signal = st
			}
		}
	}
}

func (s *jswaniSession) initRequestObject(o *jswani.Object, rd *jsRequestData) *jswani.Object {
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
		_ = o.Set("signal", jswani.Null())
	}

	_ = o.DefineAccessorProperty("bodyUsed", vm.ToValue(func() bool { return rd.used }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	consume := func() ([]byte, bool) {
		if rd.used {
			return nil, false
		}
		rd.used = true
		return rd.body, true
	}
	_ = o.Set("text", func() jswani.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			_ = reject(vm.NewTypeError("Body has already been consumed"))
			return vm.ToValue(p)
		}
		_ = resolve(vm.ToValue(string(b)))
		return vm.ToValue(p)
	})
	_ = o.Set("json", func() jswani.Value {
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
	_ = o.Set("arrayBuffer", func() jswani.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			_ = reject(vm.NewTypeError("Body has already been consumed"))
			return vm.ToValue(p)
		}
		_ = resolve(s.newArrayBuffer(b))
		return vm.ToValue(p)
	})
	_ = o.Set("blob", func() jswani.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			_ = reject(vm.NewTypeError("Body has already been consumed"))
			return vm.ToValue(p)
		}
		_ = resolve(s.newBlobObject(b, rd.headers.Get("Content-Type")))
		return vm.ToValue(p)
	})
	_ = o.Set("clone", func() jswani.Value {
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
		return s.initRequestObject(no, cp).Val()
	})
	return o
}
