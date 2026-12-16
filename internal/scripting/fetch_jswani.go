//go:build asagao_js

package scripting

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"

	"github.com/kujirahand/jswani-go/jswani"
)

// fetch support (Issue #92, extended in Issue #112).
// fetch() performs an HTTP request with the session's client (cookies and
// cache included) on a goroutine and settles the returned promise from a loop
// job. Supports Request / Response / Headers constructors, FormData / Blob /
// BufferSource bodies, Response.body ReadableStream, and AbortSignal.

func (s *jswaniSession) installFetch() {
	vm := s.vm
	_ = vm.Set("fetch", func(call jswani.FunctionCall) jswani.Value {
		promise, resolve, reject := vm.NewPromise()
		fail := func(err error) jswani.Value {
			_ = reject(vm.NewTypeError(err.Error()))
			return vm.ToValue(promise)
		}
		if len(call.Arguments) == 0 {
			return fail(errors.New("fetch: at least one argument is required"))
		}
		rd := s.parseRequestArgs(call.Arguments)
		if rd.err != nil {
			return fail(rd.err)
		}
		if rd.signal != nil && rd.signal.aborted {
			_ = reject(rd.signal.reason)
			return vm.ToValue(promise)
		}
		target, err := resolveXHRURL(s.resolveBaseURL(), rd.url)
		if err != nil {
			return fail(err)
		}
		m, err := normalizeXHRMethod(rd.method)
		if err != nil {
			return fail(err)
		}
		if rd.hasBody && (m == http.MethodGet || m == http.MethodHead) {
			return fail(errors.New("Request with GET/HEAD method cannot have body"))
		}
		hdrs := http.Header{}
		for k, vals := range rd.headers {
			if isForbiddenRequestHeader(k) {
				continue
			}
			hdrs[k] = append([]string(nil), vals...)
		}
		if hdrs.Get("User-Agent") == "" {
			hdrs.Set("User-Agent", s.ua())
		}
		if hdrs.Get("Accept-Language") == "" {
			hdrs.Set("Accept-Language", s.acceptLanguage())
		}
		var bodyBytes []byte
		if rd.hasBody {
			bodyBytes = rd.body
			if hdrs.Get("Content-Type") == "" {
				if rd.contentType != "" {
					hdrs.Set("Content-Type", rd.contentType)
				} else {
					hdrs.Set("Content-Type", "text/plain;charset=UTF-8")
				}
			}
		}
		ctx, cancel := context.WithCancel(s.ctx)
		sig := rd.signal
		var hook *abortHook
		if sig != nil {
			hook = &abortHook{fn: func() { cancel() }}
			sig.goHooks = append(sig.goHooks, hook)
		}
		client := s.getHTTPClient()
		targetStr := target.String()
		docURL := s.currentURL()
		s.beginNetwork()
		go func() {
			defer cancel()
			res := executeCORSRequest(ctx, client, corsFetchRequest{
				Doc:          docURL,
				Method:       m,
				Target:       target,
				Headers:      hdrs,
				Body:         bodyBytes,
				Credentialed: rd.credentialed(),
				Credentials:  rd.credentialsModeValue(),
			})
			s.submitNetworkJob(func() {
				s.runJobNamed("fetch", func() {
					// Unregister this fetch's abort hook so a reused
					// signal does not accumulate settled callbacks.
					if sig != nil && hook != nil {
						for i, h := range sig.goHooks {
							if h == hook {
								sig.goHooks = append(sig.goHooks[:i:i], sig.goHooks[i+1:]...)
								break
							}
						}
					}
					if sig != nil && sig.aborted {
						_ = reject(sig.reason)
						return
					}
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

// newFetchResponse builds a Response object for a completed request.
func (s *jswaniSession) newFetchResponse(res xhrResult, requestURL string) jswani.Value {
	o := s.vm.NewObject()
	return s.initFetchResponse(o, res, requestURL, "basic").Val()
}

func (s *jswaniSession) initFetchResponse(o *jswani.Object, res xhrResult, requestURL, respType string) *jswani.Object {
	vm := s.vm
	if s.respProto != nil {
		_ = o.SetPrototype(s.respProto)
	}
	_ = o.Set("status", res.status)
	_ = o.Set("statusText", res.statusText)
	_ = o.Set("ok", res.status >= 200 && res.status <= 299)
	_ = o.Set("url", res.responseURL)
	_ = o.Set("redirected", requestURL != "" && res.responseURL != "" && res.responseURL != requestURL)
	_ = o.Set("type", respType)

	hdrCopy := http.Header{}
	if res.headers != nil {
		hdrCopy = res.headers.Clone()
	}
	_ = o.Set("headers", s.newHeadersObject(hdrCopy, respType == "basic"))

	used := false
	var bodyStream *jswani.Object
	bodyUsed := func() bool {
		return used || (bodyStream != nil && s.readStreams[bodyStream].disturbed)
	}
	bodyUnavailable := func() bool {
		return bodyUsed() || (bodyStream != nil && s.readStreams[bodyStream].locked)
	}
	_ = o.DefineAccessorProperty("body",
		vm.ToValue(func() jswani.Value {
			if len(res.body) == 0 && respType == "error" {
				return jswani.Null()
			}
			if bodyStream == nil {
				if used {
					bodyStream = s.newBytesReadableStream(nil)
				} else {
					bodyStream = s.newBytesReadableStream(res.body)
				}
			}
			return bodyStream.Val()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	_ = o.DefineAccessorProperty("bodyUsed",
		vm.ToValue(bodyUsed),
		vm.ToValue(func() {}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	consume := func() ([]byte, bool) {
		if bodyUnavailable() {
			return nil, false
		}
		used = true
		if bodyStream != nil {
			s.readStreams[bodyStream].queue = nil
		}
		// The stored copy for Cache.put extraction is no longer
		// needed once the body is consumed.
		delete(s.respData, o)
		return res.body, true
	}
	consumed := func(reject func(interface{}) error) {
		_ = reject(vm.NewTypeError("Body has already been consumed"))
	}
	_ = o.Set("text", func() jswani.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			consumed(reject)
			return vm.ToValue(p)
		}
		_ = resolve(vm.ToValue(string(b)))
		return vm.ToValue(p)
	})
	_ = o.Set("json", func() jswani.Value {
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
	_ = o.Set("arrayBuffer", func() jswani.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			consumed(reject)
			return vm.ToValue(p)
		}
		_ = resolve(s.newArrayBuffer(b))
		return vm.ToValue(p)
	})
	_ = o.Set("blob", func() jswani.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			consumed(reject)
			return vm.ToValue(p)
		}
		ct := ""
		if res.headers != nil {
			ct = res.headers.Get("Content-Type")
		}
		_ = resolve(s.newBlobObject(b, ct))
		return vm.ToValue(p)
	})
	_ = o.Set("formData", func() jswani.Value {
		p, resolve, reject := vm.NewPromise()
		b, ok := consume()
		if !ok {
			consumed(reject)
			return vm.ToValue(p)
		}
		ct := ""
		if res.headers != nil {
			ct = res.headers.Get("Content-Type")
		}
		fdCtor, _ := jswani.AssertConstructor(vm.Get("FormData"))
		fdObj, err := fdCtor(nil)
		if err != nil {
			_ = reject(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		appendFn, _ := jswani.AssertFunction(fdObj.Get("append"))
		mediaType, params, _ := mime.ParseMediaType(ct)
		switch {
		case mediaType == "multipart/form-data" && params["boundary"] != "":
			mr := multipart.NewReader(bytes.NewReader(b), params["boundary"])
			for {
				part, err := mr.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					_ = reject(vm.NewTypeError("Response.formData: " + err.Error()))
					return vm.ToValue(p)
				}
				buf, rerr := io.ReadAll(part)
				if rerr != nil {
					_ = reject(vm.NewTypeError("Response.formData: " + rerr.Error()))
					return vm.ToValue(p)
				}
				if part.FileName() != "" {
					bl := s.newBlobObject(buf, part.Header.Get("Content-Type"))
					_, _ = appendFn(fdObj.Val(), vm.ToValue(part.FormName()), bl.Val(), vm.ToValue(part.FileName()))
				} else {
					_, _ = appendFn(fdObj.Val(), vm.ToValue(part.FormName()), vm.ToValue(string(buf)))
				}
			}
		case mediaType == "application/x-www-form-urlencoded":
			vals, perr := url.ParseQuery(string(b))
			if perr != nil {
				_ = reject(vm.NewTypeError("Response.formData: " + perr.Error()))
				return vm.ToValue(p)
			}
			for k, vs := range vals {
				for _, val := range vs {
					_, _ = appendFn(fdObj.Val(), vm.ToValue(k), vm.ToValue(val))
				}
			}
		default:
			_ = reject(vm.NewTypeError("Response.formData: unsupported Content-Type " + ct))
			return vm.ToValue(p)
		}
		_ = resolve(fdObj)
		return vm.ToValue(p)
	})
	_ = o.Set("clone", func() jswani.Value {
		if bodyUnavailable() {
			panic(vm.NewTypeError("Response body is already used"))
		}
		cp := cloneXHRResult(res)
		no := vm.NewObject()
		return s.initFetchResponse(no, cp, requestURL, respType).Val()
	})
	if s.respData == nil {
		s.respData = map[*jswani.Object]xhrResult{}
	}
	s.respData[o] = cloneXHRResult(res)
	return o
}

func cloneXHRResult(res xhrResult) xhrResult {
	cp := res
	if res.headers != nil {
		cp.headers = res.headers.Clone()
	}
	if res.body != nil {
		cp.body = append([]byte(nil), res.body...)
	}
	return cp
}
