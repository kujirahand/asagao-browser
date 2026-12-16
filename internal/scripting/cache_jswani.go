//go:build asagao_js

package scripting

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"
)

type cacheRecord struct {
	reqURL  string
	method  string
	headers http.Header
	resp    xhrResult
}

type jsCacheBucket struct {
	name    string
	records []*cacheRecord
}

// installCaches exposes the global caches (CacheStorage) object along with
// CacheStorage and Cache interface constructors for instanceof checks.
func (s *jswaniSession) installCaches() {
	vm := s.vm

	// CacheStorage constructor & prototype
	csProto := vm.NewObject()
	csProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("CacheStorage"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	csCtor := vm.ToValue(func(jswani.ConstructorCall) *jswani.Object {
		panic(vm.NewTypeError("Illegal constructor"))
	}).ToObject(vm)
	_ = csCtor.Set("prototype", csProto)
	_ = csProto.Set("constructor", csCtor)
	_ = vm.Set("CacheStorage", csCtor)

	// Cache constructor & prototype
	cacheProto := vm.NewObject()
	cacheProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("Cache"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	cacheCtor := vm.ToValue(func(jswani.ConstructorCall) *jswani.Object {
		panic(vm.NewTypeError("Illegal constructor"))
	}).ToObject(vm)
	_ = cacheCtor.Set("prototype", cacheProto)
	_ = cacheProto.Set("constructor", cacheCtor)
	_ = vm.Set("Cache", cacheCtor)

	var order []string
	buckets := map[string]*jsCacheBucket{}
	// Total stored body bytes across all buckets, capped so a page
	// cannot grow the in-memory Cache Storage without limit.
	totalBytes := 0
	const maxCacheStorageBytes = 64 << 20

	resolveCacheReq := func(v jswani.Value) (reqURL, method string, hdrs http.Header, err error) {
		method = http.MethodGet
		hdrs = http.Header{}
		var raw string
		if str, ok := v.Export().(string); ok {
			raw = str
		} else if o, ok := v.AsObject(); ok {
			if uv := o.Get("url"); !uv.IsZero() && !jswani.IsUndefined(uv) && !jswani.IsNull(uv) {
				raw = uv.String()
			}
			if mv := o.Get("method"); !mv.IsZero() && !jswani.IsUndefined(mv) && !jswani.IsNull(mv) {
				method = strings.ToUpper(mv.String())
			}
			if hv := o.Get("headers"); !hv.IsZero() && !jswani.IsUndefined(hv) && !jswani.IsNull(hv) {
				s.populateHeaders(hdrs, hv)
			}
		} else {
			raw = v.String()
		}
		parsed, perr := url.Parse(raw)
		if perr != nil {
			return "", "", nil, perr
		}
		if base := s.resolveBaseURL(); base != nil {
			parsed = base.ResolveReference(parsed)
		}
		return parsed.String(), method, hdrs, nil
	}

	type cacheMatchOpts struct {
		ignoreSearch bool
		ignoreMethod bool
		ignoreVary   bool
		cacheName    string
	}
	parseMatchOpts := func(v jswani.Value) cacheMatchOpts {
		var opts cacheMatchOpts
		if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
			return opts
		}
		if o, ok := v.AsObject(); ok {
			if x := o.Get("ignoreSearch"); !x.IsZero() && !jswani.IsUndefined(x) {
				opts.ignoreSearch = x.ToBoolean()
			}
			if x := o.Get("ignoreMethod"); !x.IsZero() && !jswani.IsUndefined(x) {
				opts.ignoreMethod = x.ToBoolean()
			}
			if x := o.Get("ignoreVary"); !x.IsZero() && !jswani.IsUndefined(x) {
				opts.ignoreVary = x.ToBoolean()
			}
			if x := o.Get("cacheName"); !x.IsZero() && !jswani.IsUndefined(x) && !jswani.IsNull(x) {
				opts.cacheName = x.String()
			}
		}
		return opts
	}

	stripSearch := func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil {
			return raw
		}
		u.RawQuery = ""
		u.Fragment = ""
		return u.String()
	}

	recordMatches := func(rec *cacheRecord, reqURL, method string, reqHdrs http.Header, opts cacheMatchOpts) bool {
		if !opts.ignoreMethod && rec.method != method {
			return false
		}
		if opts.ignoreSearch {
			if stripSearch(rec.reqURL) != stripSearch(reqURL) {
				return false
			}
		} else if rec.reqURL != reqURL {
			return false
		}
		if !opts.ignoreVary {
			// A stored response only matches when the request headers
			// named by its Vary header agree with the stored request's.
			vary := rec.resp.headers.Get("Vary")
			if vary != "" {
				for _, name := range strings.Split(vary, ",") {
					name = strings.TrimSpace(name)
					if name == "*" {
						return false
					}
					if name != "" && rec.headers.Get(name) != reqHdrs.Get(name) {
						return false
					}
				}
			}
		}
		return true
	}

	extractResponse := func(v jswani.Value, fallbackURL string) (xhrResult, bool) {
		o, ok := v.AsObject()
		if !ok || o == nil {
			return xhrResult{}, false
		}
		if stored, exists := s.respData[o]; exists {
			return cloneXHRResult(stored), true
		}
		// Fallback for plain Response-like objects { status, statusText, headers, body }.
		res := xhrResult{
			status:      200,
			statusText:  "OK",
			responseURL: fallbackURL,
			headers:     http.Header{},
		}
		if sv := o.Get("status"); !sv.IsZero() && !jswani.IsUndefined(sv) {
			res.status = int(sv.ToInteger())
		}
		if st := o.Get("statusText"); !st.IsZero() && !jswani.IsUndefined(st) {
			res.statusText = st.String()
		}
		if uv := o.Get("url"); !uv.IsZero() && !jswani.IsUndefined(uv) && uv.String() != "" {
			res.responseURL = uv.String()
		}
		if hv := o.Get("headers"); !hv.IsZero() && !jswani.IsUndefined(hv) && !jswani.IsNull(hv) {
			s.populateHeaders(res.headers, hv)
		}
		if bv := o.Get("body"); !bv.IsZero() && !jswani.IsUndefined(bv) && !jswani.IsNull(bv) {
			res.body = []byte(bv.String())
		}
		return res, true
	}

	newRequestObj := func(rec *cacheRecord) *jswani.Object {
		o := vm.NewObject()
		_ = o.Set("url", rec.reqURL)
		_ = o.Set("method", rec.method)
		ho := vm.NewObject()
		_ = ho.Set("get", func(name string) jswani.Value {
			if v := rec.headers.Get(name); v != "" {
				return vm.ToValue(v)
			}
			return jswani.Null()
		})
		_ = ho.Set("has", func(name string) bool {
			return rec.headers.Get(name) != ""
		})
		_ = o.Set("headers", ho)
		return o
	}

	putRecord := func(b *jsCacheBucket, reqURL, method string, hdrs http.Header, res xhrResult) bool {
		rec := &cacheRecord{
			reqURL:  reqURL,
			method:  method,
			headers: hdrs.Clone(),
			resp:    cloneXHRResult(res),
		}
		delta := len(rec.resp.body)
		for i, existing := range b.records {
			if existing.reqURL == reqURL && existing.method == method {
				delta -= len(existing.resp.body)
				if totalBytes+delta > maxCacheStorageBytes {
					return false
				}
				totalBytes += delta
				b.records[i] = rec
				return true
			}
		}
		if totalBytes+delta > maxCacheStorageBytes {
			return false
		}
		totalBytes += delta
		b.records = append(b.records, rec)
		return true
	}

	wrapCache := func(b *jsCacheBucket) *jswani.Object {
		co := vm.NewObject()
		_ = co.SetPrototype(cacheProto)

		_ = co.Set("put", func(call jswani.FunctionCall) jswani.Value {
			p, resolve, reject := vm.NewPromise()
			if len(call.Arguments) < 2 {
				_ = reject(vm.NewTypeError("Cache.put: 2 arguments required"))
				return vm.ToValue(p)
			}
			reqURL, method, hdrs, err := resolveCacheReq(call.Argument(0))
			if err != nil {
				_ = reject(vm.NewTypeError("Cache.put: " + err.Error()))
				return vm.ToValue(p)
			}
			if method != http.MethodGet {
				_ = reject(vm.NewTypeError("Cache.put: Request method '" + method + "' is unsupported"))
				return vm.ToValue(p)
			}
			res, ok := extractResponse(call.Argument(1), reqURL)
			if !ok {
				_ = reject(vm.NewTypeError("Cache.put: second argument is not a Response"))
				return vm.ToValue(p)
			}
			if res.status == http.StatusPartialContent {
				_ = reject(vm.NewTypeError("Cache.put: Partial response (status code 206) is unsupported"))
				return vm.ToValue(p)
			}
			if !putRecord(b, reqURL, method, hdrs, res) {
				_ = reject(s.namedError("QuotaExceededError", "Cache.put: storage quota exceeded"))
				return vm.ToValue(p)
			}
			_ = resolve(jswani.Undefined())
			return vm.ToValue(p)
		})

		_ = co.Set("match", func(call jswani.FunctionCall) jswani.Value {
			p, resolve, reject := vm.NewPromise()
			if len(call.Arguments) < 1 {
				_ = reject(vm.NewTypeError("Cache.match: 1 argument required"))
				return vm.ToValue(p)
			}
			reqURL, method, hdrs, err := resolveCacheReq(call.Argument(0))
			if err != nil {
				_ = reject(vm.NewTypeError("Cache.match: " + err.Error()))
				return vm.ToValue(p)
			}
			opts := parseMatchOpts(call.Argument(1))
			for _, rec := range b.records {
				if recordMatches(rec, reqURL, method, hdrs, opts) {
					_ = resolve(s.newFetchResponse(cloneXHRResult(rec.resp), rec.reqURL))
					return vm.ToValue(p)
				}
			}
			_ = resolve(jswani.Undefined())
			return vm.ToValue(p)
		})

		_ = co.Set("matchAll", func(call jswani.FunctionCall) jswani.Value {
			p, resolve, reject := vm.NewPromise()
			var hasReq bool
			var reqURL, method string
			var reqHdrs http.Header
			var opts cacheMatchOpts
			if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) && !jswani.IsNull(call.Argument(0)) {
				var err error
				reqURL, method, reqHdrs, err = resolveCacheReq(call.Argument(0))
				if err != nil {
					_ = reject(vm.NewTypeError("Cache.matchAll: " + err.Error()))
					return vm.ToValue(p)
				}
				hasReq = true
				opts = parseMatchOpts(call.Argument(1))
			}
			var out []any
			for _, rec := range b.records {
				if !hasReq || recordMatches(rec, reqURL, method, reqHdrs, opts) {
					out = append(out, s.newFetchResponse(cloneXHRResult(rec.resp), rec.reqURL))
				}
			}
			_ = resolve(vm.NewArray(out...))
			return vm.ToValue(p)
		})

		_ = co.Set("delete", func(call jswani.FunctionCall) jswani.Value {
			p, resolve, reject := vm.NewPromise()
			if len(call.Arguments) < 1 {
				_ = reject(vm.NewTypeError("Cache.delete: 1 argument required"))
				return vm.ToValue(p)
			}
			reqURL, method, hdrs, err := resolveCacheReq(call.Argument(0))
			if err != nil {
				_ = reject(vm.NewTypeError("Cache.delete: " + err.Error()))
				return vm.ToValue(p)
			}
			opts := parseMatchOpts(call.Argument(1))
			deleted := false
			kept := b.records[:0]
			for _, rec := range b.records {
				if recordMatches(rec, reqURL, method, hdrs, opts) {
					deleted = true
					totalBytes -= len(rec.resp.body)
					continue
				}
				kept = append(kept, rec)
			}
			b.records = kept
			_ = resolve(vm.ToValue(deleted))
			return vm.ToValue(p)
		})

		_ = co.Set("keys", func(call jswani.FunctionCall) jswani.Value {
			p, resolve, reject := vm.NewPromise()
			var hasReq bool
			var reqURL, method string
			var reqHdrs http.Header
			var opts cacheMatchOpts
			if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Argument(0)) && !jswani.IsNull(call.Argument(0)) {
				var err error
				reqURL, method, reqHdrs, err = resolveCacheReq(call.Argument(0))
				if err != nil {
					_ = reject(vm.NewTypeError("Cache.keys: " + err.Error()))
					return vm.ToValue(p)
				}
				hasReq = true
				opts = parseMatchOpts(call.Argument(1))
			}
			var out []any
			for _, rec := range b.records {
				if !hasReq || recordMatches(rec, reqURL, method, reqHdrs, opts) {
					out = append(out, newRequestObj(rec))
				}
			}
			_ = resolve(vm.NewArray(out...))
			return vm.ToValue(p)
		})

		fetchRecord := func(rawReq jswani.Value, onDone func(*cacheRecord, jswani.Value)) {
			reqURL, method, hdrs, err := resolveCacheReq(rawReq)
			if err != nil {
				onDone(nil, vm.NewTypeError(err.Error()).Val())
				return
			}
			if method != http.MethodGet {
				onDone(nil, vm.NewTypeError("Cache.add: Request method '"+method+"' is unsupported").Val())
				return
			}
			target, err := resolveXHRURL(s.resolveBaseURL(), reqURL)
			if err != nil {
				onDone(nil, vm.NewTypeError(err.Error()).Val())
				return
			}
			for name := range hdrs {
				if isForbiddenRequestHeader(name) {
					delete(hdrs, name)
				}
			}
			origin := newLocationParts(s.currentURL()).Origin
			if newLocationParts(target).Origin != origin {
				onDone(nil, vm.NewTypeError("Cache.add: URL must stay on the document origin").Val())
				return
			}
			if hdrs.Get("User-Agent") == "" {
				hdrs.Set("User-Agent", s.ua())
			}
			if hdrs.Get("Accept-Language") == "" {
				hdrs.Set("Accept-Language", s.acceptLanguage())
			}
			ctx, cancel := context.WithCancel(s.ctx)
			client := sameOriginHTTPClient(s.getHTTPClient(), origin)
			targetStr := target.String()
			s.beginNetwork()
			go func() {
				defer cancel()
				res := executeXHR(ctx, client, method, targetStr, hdrs, nil, "", "", false)
				s.submitNetworkJob(func() {
					s.runJob(func() {
						if res.err != nil {
							onDone(nil, vm.NewTypeError("NetworkError: "+res.err.Error()).Val())
							return
						}
						if res.status < 200 || res.status > 299 {
							onDone(nil, vm.NewTypeError("Cache.add: bad response status").Val())
							return
						}
						onDone(&cacheRecord{reqURL: targetStr, method: method, headers: hdrs, resp: res}, jswani.Value{})
					})
				})
			}()
		}

		_ = co.Set("add", func(call jswani.FunctionCall) jswani.Value {
			p, resolve, reject := vm.NewPromise()
			if len(call.Arguments) < 1 {
				_ = reject(vm.NewTypeError("Cache.add: 1 argument required"))
				return vm.ToValue(p)
			}
			fetchRecord(call.Argument(0), func(rec *cacheRecord, errVal jswani.Value) {
				if !errVal.IsZero() {
					_ = reject(errVal)
					return
				}
				if !putRecord(b, rec.reqURL, rec.method, rec.headers, rec.resp) {
					_ = reject(s.namedError("QuotaExceededError", "Cache.add: storage quota exceeded"))
					return
				}
				_ = resolve(jswani.Undefined())
			})
			return vm.ToValue(p)
		})

		_ = co.Set("addAll", func(call jswani.FunctionCall) jswani.Value {
			p, resolve, reject := vm.NewPromise()
			if len(call.Arguments) < 1 {
				_ = reject(vm.NewTypeError("Cache.addAll: 1 argument required"))
				return vm.ToValue(p)
			}
			arrObj := call.Argument(0).ToObject(vm)
			if arrObj == nil {
				_ = reject(vm.NewTypeError("Cache.addAll: argument must be an array"))
				return vm.ToValue(p)
			}
			n := int(arrObj.Get("length").ToInteger())
			// The batch is fetched in parallel; cap it so a hostile
			// array-like cannot force a huge allocation or fan-out.
			const maxAddAllBatch = 256
			if n < 0 || n > maxAddAllBatch {
				_ = reject(vm.NewTypeError("Cache.addAll: batch size out of range"))
				return vm.ToValue(p)
			}
			if n == 0 {
				_ = resolve(jswani.Undefined())
				return vm.ToValue(p)
			}
			records := make([]*cacheRecord, n)
			remaining := n
			failed := false
			for i := 0; i < n; i++ {
				item := arrObj.Get(itoa(i))
				fetchRecord(item, func(rec *cacheRecord, errVal jswani.Value) {
					if failed {
						return
					}
					if !errVal.IsZero() {
						failed = true
						_ = reject(errVal)
						return
					}
					records[i] = rec
					remaining--
					if remaining == 0 {
						for _, rec := range records {
							if !putRecord(b, rec.reqURL, rec.method, rec.headers, rec.resp) {
								_ = reject(s.namedError("QuotaExceededError", "Cache.addAll: storage quota exceeded"))
								return
							}
						}
						_ = resolve(jswani.Undefined())
					}
				})
			}
			return vm.ToValue(p)
		})

		return co
	}

	cachesObj := vm.NewObject()
	_ = cachesObj.SetPrototype(csProto)

	_ = cachesObj.Set("open", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) < 1 {
			_ = reject(vm.NewTypeError("caches.open: cacheName is required"))
			return vm.ToValue(p)
		}
		name := call.Argument(0).String()
		b, ok := buckets[name]
		if !ok {
			b = &jsCacheBucket{name: name}
			buckets[name] = b
			order = append(order, name)
		}
		_ = resolve(wrapCache(b))
		return vm.ToValue(p)
	})

	_ = cachesObj.Set("has", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) < 1 {
			_ = reject(vm.NewTypeError("caches.has: cacheName is required"))
			return vm.ToValue(p)
		}
		_, ok := buckets[call.Argument(0).String()]
		_ = resolve(vm.ToValue(ok))
		return vm.ToValue(p)
	})

	_ = cachesObj.Set("delete", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) < 1 {
			_ = reject(vm.NewTypeError("caches.delete: cacheName is required"))
			return vm.ToValue(p)
		}
		name := call.Argument(0).String()
		b, ok := buckets[name]
		if ok {
			for _, rec := range b.records {
				totalBytes -= len(rec.resp.body)
			}
			delete(buckets, name)
			kept := order[:0]
			for _, k := range order {
				if k != name {
					kept = append(kept, k)
				}
			}
			order = kept
		}
		_ = resolve(vm.ToValue(ok))
		return vm.ToValue(p)
	})

	_ = cachesObj.Set("keys", func(jswani.FunctionCall) jswani.Value {
		p, resolve, _ := vm.NewPromise()
		out := make([]any, len(order))
		for i, k := range order {
			out[i] = k
		}
		_ = resolve(vm.NewArray(out...))
		return vm.ToValue(p)
	})

	_ = cachesObj.Set("match", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) < 1 {
			_ = reject(vm.NewTypeError("caches.match: request is required"))
			return vm.ToValue(p)
		}
		reqURL, method, hdrs, err := resolveCacheReq(call.Argument(0))
		if err != nil {
			_ = reject(vm.NewTypeError("caches.match: " + err.Error()))
			return vm.ToValue(p)
		}
		opts := parseMatchOpts(call.Argument(1))
		searchNames := order
		if opts.cacheName != "" {
			if _, ok := buckets[opts.cacheName]; ok {
				searchNames = []string{opts.cacheName}
			} else {
				searchNames = nil
			}
		}
		for _, name := range searchNames {
			b := buckets[name]
			for _, rec := range b.records {
				if recordMatches(rec, reqURL, method, hdrs, opts) {
					_ = resolve(s.newFetchResponse(cloneXHRResult(rec.resp), rec.reqURL))
					return vm.ToValue(p)
				}
			}
		}
		_ = resolve(jswani.Undefined())
		return vm.ToValue(p)
	})

	_ = vm.Set("caches", cachesObj)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}
