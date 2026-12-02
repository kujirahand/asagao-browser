//go:build asagao_js

package scripting

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/dop251/goja"
)

// fetch support (Issue #92). fetch() performs an HTTP request
// with the session's client (cookies and cache included) on a
// goroutine and settles the returned promise from a loop job,
// like XMLHttpRequest's async path. Only http/https URLs are
// allowed, resolved against the page URL. The Response surface
// is status / statusText / ok / url / redirected / type,
// a headers object (get / has / forEach; Set-Cookie is hidden,
// as with XHR), and the body readers text() / json() /
// arrayBuffer(), which consume the body once (bodyUsed).
// Request / Response / Headers constructors, blob(), formData()
// and clone() are not provided.

func (s *gojaSession) installFetch() {
	vm := s.vm
	_ = vm.Set("fetch", func(call goja.FunctionCall) goja.Value {
		promise, resolve, reject := vm.NewPromise()
		fail := func(err error) goja.Value {
			_ = reject(vm.NewTypeError(err.Error()))
			return vm.ToValue(promise)
		}
		if len(call.Arguments) == 0 {
			return fail(errors.New("fetch: at least one argument is required"))
		}
		rawURL, method, hdrs, body, hasBody := parseFetchInput(vm, call)
		target, err := resolveXHRURL(s.pageURL, rawURL)
		if err != nil {
			return fail(err)
		}
		m, err := normalizeXHRMethod(method)
		if err != nil {
			return fail(err)
		}
		if hasBody && (m == http.MethodGet || m == http.MethodHead) {
			return fail(errors.New("Request with GET/HEAD method cannot have body"))
		}
		if hdrs.Get("User-Agent") == "" {
			hdrs.Set("User-Agent", DefaultUserAgent)
		}
		var bodyBytes []byte
		if hasBody {
			bodyBytes = []byte(body)
			if hdrs.Get("Content-Type") == "" {
				hdrs.Set("Content-Type", "text/plain;charset=UTF-8")
			}
		}
		ctx, cancel := context.WithCancel(s.ctx)
		client := s.getHTTPClient()
		targetStr := target.String()
		go func() {
			defer cancel()
			res := executeXHR(ctx, client, m, targetStr, hdrs, bodyBytes, "", "", false)
			s.submit(func() {
				s.runJob(func() {
					if res.err != nil {
						_ = reject(vm.NewTypeError("NetworkError: " + res.err.Error()))
						return
					}
					_ = resolve(s.newFetchResponse(res, targetStr))
				})
			})
		}()
		return vm.ToValue(promise)
	})
}

// parseFetchInput reads fetch(input, init): input is a URL
// string or a Request-like object with a url property; init may
// carry method, headers and body, overriding the input's.
func parseFetchInput(vm *goja.Runtime, call goja.FunctionCall) (rawURL, method string, hdrs http.Header, body string, hasBody bool) {
	method = http.MethodGet
	hdrs = http.Header{}
	input := call.Argument(0)
	if _, isStr := input.Export().(string); isStr {
		rawURL = input.String()
	} else if o := input.ToObject(vm); o != nil {
		if u := o.Get("url"); u != nil && !goja.IsUndefined(u) {
			rawURL = u.String()
		}
		method, hdrs, body, hasBody = fetchInit(vm, o, method, hdrs, body, hasBody)
	}
	if len(call.Arguments) > 1 {
		if o := call.Argument(1).ToObject(vm); o != nil {
			method, hdrs, body, hasBody = fetchInit(vm, o, method, hdrs, body, hasBody)
		}
	}
	return rawURL, method, hdrs, body, hasBody
}

// fetchInit reads method / headers / body properties from a
// Request-like or init object.
func fetchInit(vm *goja.Runtime, o *goja.Object, method string, hdrs http.Header, body string, hasBody bool) (string, http.Header, string, bool) {
	if v := o.Get("method"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
		method = v.String()
	}
	if v := o.Get("headers"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
		hdrs = fetchHeaders(vm, v)
	}
	if v := o.Get("body"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
		body, hasBody = v.String(), true
	}
	return method, hdrs, body, hasBody
}

// fetchHeaders builds request headers from a plain object or an
// array of [name, value] pairs. Forbidden headers are skipped,
// as the Fetch spec requires.
func fetchHeaders(vm *goja.Runtime, v goja.Value) http.Header {
	h := http.Header{}
	add := func(name, value string) {
		if name == "" || isForbiddenRequestHeader(name) {
			return
		}
		if existing := h.Get(name); existing != "" {
			h.Set(name, existing+", "+value)
		} else {
			h.Set(name, value)
		}
	}
	if arr, ok := v.Export().([]interface{}); ok {
		for _, e := range arr {
			if pair, ok := e.([]interface{}); ok && len(pair) == 2 {
				name, _ := pair[0].(string)
				val, _ := pair[1].(string)
				add(name, val)
			}
		}
		return h
	}
	o := v.ToObject(vm)
	for _, k := range o.Keys() {
		add(k, o.Get(k).String())
	}
	return h
}

// newFetchResponse builds the Response object for a completed
// request, on the loop goroutine.
func (s *gojaSession) newFetchResponse(res xhrResult, requestURL string) goja.Value {
	vm := s.vm
	o := vm.NewObject()
	_ = o.Set("status", res.status)
	_ = o.Set("statusText", res.statusText)
	_ = o.Set("ok", res.status >= 200 && res.status <= 299)
	_ = o.Set("url", res.responseURL)
	_ = o.Set("redirected", res.responseURL != "" && res.responseURL != requestURL)
	_ = o.Set("type", "basic")

	ho := vm.NewObject()
	_ = ho.Set("get", func(name string) goja.Value {
		if v, ok := lookupResponseHeader(res.headers, name); ok {
			return vm.ToValue(v)
		}
		return goja.Null()
	})
	_ = ho.Set("has", func(name string) bool {
		_, ok := lookupResponseHeader(res.headers, name)
		return ok
	})
	_ = ho.Set("forEach", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			return goja.Undefined()
		}
		names := make([]string, 0, len(res.headers))
		for k := range res.headers {
			lower := strings.ToLower(k)
			if lower == "set-cookie" || lower == "set-cookie2" {
				continue
			}
			names = append(names, lower)
		}
		sort.Strings(names)
		for _, name := range names {
			v, _ := lookupResponseHeader(res.headers, name)
			_, _ = fn(goja.Undefined(), vm.ToValue(v), vm.ToValue(name), ho)
		}
		return goja.Undefined()
	})
	_ = o.Set("headers", ho)

	used := false
	_ = o.DefineAccessorProperty("bodyUsed",
		vm.ToValue(func() bool { return used }),
		vm.ToValue(func() {}), goja.FLAG_FALSE, goja.FLAG_TRUE)
	consume := func() ([]byte, bool) {
		if used {
			return nil, false
		}
		used = true
		return res.body, true
	}
	consumed := func(reject func(interface{}) error) {
		_ = reject(vm.NewTypeError("Body has already been consumed"))
	}
	_ = o.Set("text", func() goja.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			consumed(reject)
			return vm.ToValue(p)
		}
		_ = resolve(vm.ToValue(string(b)))
		return vm.ToValue(p)
	})
	_ = o.Set("json", func() goja.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			consumed(reject)
			return vm.ToValue(p)
		}
		var v interface{}
		if err := json.Unmarshal(b, &v); err != nil {
			_ = reject(s.namedError("SyntaxError", err.Error()))
			return vm.ToValue(p)
		}
		_ = resolve(vm.ToValue(v))
		return vm.ToValue(p)
	})
	_ = o.Set("arrayBuffer", func() goja.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			consumed(reject)
			return vm.ToValue(p)
		}
		_ = resolve(s.newArrayBuffer(b))
		return vm.ToValue(p)
	})
	return o
}
