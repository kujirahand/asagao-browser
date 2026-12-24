//go:build asagao_js

package scripting

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/proxycfg"
	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

const (
	xhrUnsent          = 0
	xhrOpened          = 1
	xhrHeadersReceived = 2
	xhrLoading         = 3
	xhrDone            = 4

	maxXHRBytes = 16 << 20
)

// defaultXHRClient is the shared fallback client of every session without
// an injected one (XHR, fetch, EventSource, script loading). It goes through
// reqguard so identical in-flight requests are coalesced and a 429 puts the
// host in a cooldown.
var defaultXHRClient = &http.Client{
	Timeout:   30 * time.Second,
	Transport: reqguard.NewTransport(proxycfg.BaseTransport()),
}

// installXHR exposes the XMLHttpRequest constructor on the global object.
func (s *jswaniSession) installXHR() {
	vm := s.vm
	ctorVal := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		x := &xhrState{
			session: s,
			obj:     call.This,
			async:   true,
			reqHdrs: http.Header{},
			onProps: map[string]jswani.Value{},
		}
		x.attach(call.This)
		return nil
	})
	ctorObj := ctorVal.ToObject(vm)
	setXHRConstants(ctorObj)
	vm.Set("XMLHttpRequest", ctorObj)
}

func setXHRConstants(o *jswani.Object) {
	o.Set("UNSENT", xhrUnsent)
	o.Set("OPENED", xhrOpened)
	o.Set("HEADERS_RECEIVED", xhrHeadersReceived)
	o.Set("LOADING", xhrLoading)
	o.Set("DONE", xhrDone)
}

type xhrListener struct {
	typ string
	val jswani.Value
	fn  jswani.Callable
}

type xhrResult struct {
	status      int
	statusText  string
	responseURL string
	headers     http.Header
	body        []byte
	err         error
	timedOut    bool
}

// xhrState holds the loop-owned state of one XMLHttpRequest instance.
// All fields are accessed only on the session's event-loop goroutine.
type xhrState struct {
	session *jswaniSession
	obj     *jswani.Object

	readyState      int
	status          int
	statusText      string
	responseText    string
	responseURL     string
	responseType    string
	respHdrs        http.Header
	parsedJSON      jswani.Value
	parsedJSONReady bool
	// responseDoc caches the document response (responseType
	// "document" and responseXML, Issue #907).
	responseDoc      jswani.Value
	responseDocReady bool

	timeout         int64
	withCredentials bool

	method   string
	target   *url.URL
	async    bool
	user     string
	password string
	hasAuth  bool
	reqHdrs  http.Header
	override string

	sent   bool
	gen    int
	cancel context.CancelFunc

	onProps   map[string]jswani.Value
	listeners []*xhrListener
}

func (x *xhrState) attach(o *jswani.Object) {
	vm := x.session.vm
	setXHRConstants(o)

	ro := func(name string, get func() jswani.Value) {
		o.DefineAccessorProperty(name, vm.ToValue(get), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	ro("readyState", func() jswani.Value { return vm.ToValue(x.readyState) })
	ro("status", func() jswani.Value { return vm.ToValue(x.status) })
	ro("statusText", func() jswani.Value { return vm.ToValue(x.statusText) })
	ro("responseURL", func() jswani.Value { return vm.ToValue(x.responseURL) })
	// responseXML is the document response for responseType "" or
	// "document" (Issue #907); other response types give null.
	ro("responseXML", func() jswani.Value {
		if x.responseType != "" && x.responseType != "document" {
			return jswani.Null()
		}
		return x.responseDocument()
	})
	ro("responseText", func() jswani.Value {
		if x.responseType != "" && x.responseType != "text" {
			panic(vm.NewTypeError("InvalidStateError: responseText is only available when responseType is '' or 'text'"))
		}
		return vm.ToValue(x.responseText)
	})
	ro("response", func() jswani.Value {
		switch x.responseType {
		case "", "text":
			return vm.ToValue(x.responseText)
		case "json":
			if x.readyState != xhrDone {
				return jswani.Null()
			}
			if !x.parsedJSONReady {
				x.parsedJSON = x.parseJSONResponse()
				x.parsedJSONReady = true
			}
			return x.parsedJSON
		case "document":
			return x.responseDocument()
		default:
			return vm.ToValue(x.responseText)
		}
	})

	o.DefineAccessorProperty("responseType",
		vm.ToValue(func() string { return x.responseType }),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			if x.readyState == xhrLoading || x.readyState == xhrDone {
				panic(vm.NewTypeError("InvalidStateError: cannot set responseType while loading or done"))
			}
			v := call.Argument(0).String()
			switch v {
			case "", "text", "json", "document":
				x.responseType = v
			default:
				x.session.log("warn", fmt.Sprintf("XMLHttpRequest: unsupported responseType %q ignored", v))
			}
			return jswani.Undefined()
		}),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	o.DefineAccessorProperty("timeout",
		vm.ToValue(func() int64 { return x.timeout }),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			n := call.Argument(0).ToInteger()
			if n < 0 {
				n = 0
			}
			x.timeout = n
			return jswani.Undefined()
		}),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	o.DefineAccessorProperty("withCredentials",
		vm.ToValue(func() bool { return x.withCredentials }),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			x.withCredentials = call.Argument(0).ToBoolean()
			return jswani.Undefined()
		}),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	for _, evName := range []string{"readystatechange", "load", "error", "abort", "timeout", "loadstart", "loadend"} {
		evName := evName
		o.DefineAccessorProperty("on"+evName,
			vm.ToValue(func() jswani.Value {
				if v, ok := x.onProps[evName]; ok && !v.IsZero() {
					return v
				}
				return jswani.Null()
			}),
			vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				arg := call.Argument(0)
				if _, ok := jswani.AssertFunction(arg); ok {
					x.onProps[evName] = arg
				} else {
					delete(x.onProps, evName)
				}
				return jswani.Undefined()
			}),
			jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}

	o.Set("addEventListener", func(call jswani.FunctionCall) jswani.Value {
		typ := call.Argument(0).String()
		arg := call.Argument(1)
		fn, ok := jswani.AssertFunction(arg)
		if !ok {
			return jswani.Undefined()
		}
		for _, l := range x.listeners {
			if l.typ == typ && l.val.StrictEquals(arg) {
				return jswani.Undefined()
			}
		}
		x.listeners = append(x.listeners, &xhrListener{typ: typ, val: arg, fn: fn})
		return jswani.Undefined()
	})
	o.Set("removeEventListener", func(call jswani.FunctionCall) jswani.Value {
		typ := call.Argument(0).String()
		arg := call.Argument(1)
		for i, l := range x.listeners {
			if l.typ == typ && l.val.StrictEquals(arg) {
				x.listeners = append(x.listeners[:i:i], x.listeners[i+1:]...)
				break
			}
		}
		return jswani.Undefined()
	})

	o.Set("dispatchEvent", x.dispatchEvent)
	o.Set("open", x.open)
	o.Set("setRequestHeader", x.setRequestHeader)
	o.Set("getResponseHeader", x.getResponseHeader)
	o.Set("getAllResponseHeaders", x.getAllResponseHeaders)
	o.Set("overrideMimeType", x.overrideMimeType)
	o.Set("send", x.send)
	o.Set("abort", x.abort)
}

func (x *xhrState) parseJSONResponse() jswani.Value {
	if x.responseText == "" {
		return jswani.Null()
	}
	vm := x.session.vm
	jsonObj := vm.Get("JSON")
	if jsonObj.IsZero() {
		return jswani.Null()
	}
	parseFn, ok := jswani.AssertFunction(jsonObj.ToObject(vm).Get("parse"))
	if !ok {
		return jswani.Null()
	}
	v, err := parseFn(jsonObj, vm.ToValue(x.responseText))
	if err != nil {
		return jswani.Null()
	}
	return v
}

func (x *xhrState) open(call jswani.FunctionCall) jswani.Value {
	vm := x.session.vm
	if len(call.Arguments) < 2 {
		panic(vm.NewTypeError("XMLHttpRequest.open requires at least 2 arguments"))
	}
	method, err := normalizeXHRMethod(call.Argument(0).String())
	if err != nil {
		panic(vm.NewTypeError("SyntaxError: " + err.Error()))
	}
	target, err := resolveXHRURL(x.session.resolveBaseURL(), call.Argument(1).String())
	if err != nil {
		panic(vm.NewTypeError("SyntaxError: " + err.Error()))
	}
	async := true
	if len(call.Arguments) >= 3 && !jswani.IsUndefined(call.Argument(2)) {
		async = call.Argument(2).ToBoolean()
	}
	var user, pass string
	hasAuth := false
	if len(call.Arguments) >= 4 && !jswani.IsUndefined(call.Argument(3)) && !jswani.IsNull(call.Argument(3)) {
		user = call.Argument(3).String()
		hasAuth = true
		if len(call.Arguments) >= 5 && !jswani.IsUndefined(call.Argument(4)) && !jswani.IsNull(call.Argument(4)) {
			pass = call.Argument(4).String()
		}
	}

	// Terminate any in-flight request.
	if x.cancel != nil {
		x.cancel()
		x.cancel = nil
	}
	x.gen++
	x.sent = false
	x.method = method
	x.target = target
	x.async = async
	x.user = user
	x.password = pass
	x.hasAuth = hasAuth
	x.reqHdrs = http.Header{}
	x.resetResponse()

	if x.readyState != xhrOpened {
		x.readyState = xhrOpened
		x.fireEvent("readystatechange", 0, 0)
	}
	return jswani.Undefined()
}

func (x *xhrState) resetResponse() {
	x.status = 0
	x.statusText = ""
	x.responseText = ""
	x.responseURL = ""
	x.respHdrs = nil
	x.parsedJSON = jswani.Value{}
	x.parsedJSONReady = false
	x.responseDoc = jswani.Value{}
	x.responseDocReady = false
}

func (x *xhrState) setRequestHeader(call jswani.FunctionCall) jswani.Value {
	vm := x.session.vm
	if x.readyState != xhrOpened || x.sent {
		panic(vm.NewTypeError("InvalidStateError: setRequestHeader requires OPENED state before send()"))
	}
	if len(call.Arguments) < 2 {
		panic(vm.NewTypeError("XMLHttpRequest.setRequestHeader requires 2 arguments"))
	}
	name := strings.TrimSpace(call.Argument(0).String())
	value := strings.TrimSpace(call.Argument(1).String())
	if name == "" {
		panic(vm.NewTypeError("SyntaxError: empty header name"))
	}
	if isForbiddenRequestHeader(name) {
		return jswani.Undefined()
	}
	if existing := x.reqHdrs.Get(name); existing != "" {
		x.reqHdrs.Set(name, existing+", "+value)
	} else {
		x.reqHdrs.Set(name, value)
	}
	return jswani.Undefined()
}

func (x *xhrState) getResponseHeader(call jswani.FunctionCall) jswani.Value {
	vm := x.session.vm
	if x.readyState < xhrHeadersReceived || x.respHdrs == nil || len(call.Arguments) == 0 {
		return jswani.Null()
	}
	if v, ok := lookupResponseHeader(x.respHdrs, call.Argument(0).String()); ok {
		return vm.ToValue(v)
	}
	return jswani.Null()
}

func (x *xhrState) getAllResponseHeaders() string {
	if x.readyState < xhrHeadersReceived || x.respHdrs == nil {
		return ""
	}
	return formatResponseHeaders(x.respHdrs)
}

func (x *xhrState) overrideMimeType(call jswani.FunctionCall) jswani.Value {
	vm := x.session.vm
	if x.readyState == xhrLoading || x.readyState == xhrDone {
		panic(vm.NewTypeError("InvalidStateError: cannot call overrideMimeType while loading or done"))
	}
	if len(call.Arguments) > 0 {
		x.override = call.Argument(0).String()
	}
	return jswani.Undefined()
}

func (x *xhrState) send(call jswani.FunctionCall) jswani.Value {
	vm := x.session.vm
	if x.readyState != xhrOpened || x.sent {
		panic(vm.NewTypeError("InvalidStateError: send() requires OPENED state"))
	}
	var bodyBytes []byte
	if x.method != http.MethodGet && x.method != http.MethodHead && len(call.Arguments) > 0 {
		arg := call.Argument(0)
		if !jswani.IsUndefined(arg) && !jswani.IsNull(arg) {
			bodyBytes = []byte(arg.String())
		}
	}

	hdrs := x.reqHdrs.Clone()
	if hdrs.Get("User-Agent") == "" {
		hdrs.Set("User-Agent", x.session.ua())
	}
	if hdrs.Get("Accept-Language") == "" {
		hdrs.Set("Accept-Language", x.session.acceptLanguage())
	}
	if len(bodyBytes) > 0 && hdrs.Get("Content-Type") == "" {
		hdrs.Set("Content-Type", "text/plain;charset=UTF-8")
	}

	x.sent = true
	x.gen++
	gen := x.gen
	client := x.session.getHTTPClient()

	var reqCtx context.Context
	var cancel context.CancelFunc
	if x.timeout > 0 {
		reqCtx, cancel = context.WithTimeout(x.session.ctx, time.Duration(x.timeout)*time.Millisecond)
	} else {
		reqCtx, cancel = context.WithCancel(x.session.ctx)
	}
	x.cancel = cancel

	method := x.method
	user, pass, hasAuth := x.user, x.password, x.hasAuth
	corsReq := corsFetchRequest{
		Doc:          x.session.currentURL(),
		Method:       method,
		Target:       x.target,
		Headers:      hdrs,
		Body:         bodyBytes,
		User:         user,
		Pass:         pass,
		HasAuth:      hasAuth,
		Credentialed: x.withCredentials,
		Credentials:  credentialsModeForFlag(x.withCredentials),
	}

	// A data: URL is answered from the URL itself (Issue #907): no
	// network fetch, no CORS check, nothing read from disk.
	fetch := func() xhrResult { return executeCORSRequest(reqCtx, client, corsReq) }
	if strings.EqualFold(x.target.Scheme, "data") {
		target := x.target
		fetch = func() xhrResult { return dataURLXHRResult(target) }
	}

	if !x.async {
		res := fetch()
		cancel()
		x.cancel = nil
		x.sent = false
		if res.err != nil {
			x.resetResponse()
			x.readyState = xhrDone
			panic(vm.NewTypeError("NetworkError: " + res.err.Error()))
		}
		x.applySuccess(res)
		return jswani.Undefined()
	}

	x.fireEvent("loadstart", 0, 0)
	x.session.beginNetwork()
	go func() {
		defer cancel()
		res := fetch()
		x.session.submitNetworkJob(func() {
			x.session.runJobNamed("xhr", func() {
				x.finishAsync(gen, res)
			})
		})
	}()
	return jswani.Undefined()
}

func (x *xhrState) finishAsync(gen int, res xhrResult) {
	if x.gen != gen {
		return // aborted or reopened
	}
	x.cancel = nil
	x.sent = false
	if res.err != nil {
		x.resetResponse()
		x.readyState = xhrDone
		x.fireEvent("readystatechange", 0, 0)
		if res.timedOut {
			x.fireEvent("timeout", 0, 0)
		} else {
			x.fireEvent("error", 0, 0)
		}
		x.fireEvent("loadend", 0, 0)
		return
	}
	x.applySuccess(res)
}

func (x *xhrState) applySuccess(res xhrResult) {
	x.status = res.status
	x.statusText = res.statusText
	x.responseURL = res.responseURL
	x.respHdrs = res.headers
	x.responseText = string(res.body)
	x.parsedJSON = jswani.Value{}
	x.parsedJSONReady = false
	x.responseDoc = jswani.Value{}
	x.responseDocReady = false

	n := int64(len(res.body))
	x.readyState = xhrHeadersReceived
	x.fireEvent("readystatechange", 0, n)
	x.readyState = xhrLoading
	x.fireEvent("readystatechange", n, n)
	x.readyState = xhrDone
	x.fireEvent("readystatechange", n, n)
	x.fireEvent("load", n, n)
	x.fireEvent("loadend", n, n)
}

func (x *xhrState) abort() {
	if x.cancel != nil {
		x.cancel()
		x.cancel = nil
	}
	wasSent := x.sent
	x.gen++
	x.sent = false
	x.resetResponse()
	if wasSent && x.readyState != xhrDone {
		x.readyState = xhrDone
		x.fireEvent("readystatechange", 0, 0)
		x.fireEvent("abort", 0, 0)
		x.fireEvent("loadend", 0, 0)
	}
	x.readyState = xhrUnsent
}

func (x *xhrState) fireEvent(typ string, loaded, total int64) {
	vm := x.session.vm
	ev := vm.NewObject()
	ev.Set("type", typ)
	ev.Set("target", x.obj)
	ev.Set("currentTarget", x.obj)
	ev.Set("loaded", loaded)
	ev.Set("total", total)
	ev.Set("lengthComputable", total > 0)

	defer x.session.pushCurrentEvent(ev.Val())()
	x.deliver(typ, ev.Val(), nil)
}

// deliver runs the on<typ> handler and then the listeners of typ
// with ev. st is the state of a script-created event (dispatchEvent),
// whose stopImmediatePropagation ends the delivery; nil for the
// plain progress events of fireEvent. It reports whether anything ran.
func (x *xhrState) deliver(typ string, ev jswani.Value, st *eventState) (ran bool) {
	stopped := func() bool { return st != nil && st.stopImm }
	if v, ok := x.onProps[typ]; ok && !v.IsZero() {
		if fn, ok := jswani.AssertFunction(v); ok {
			ran = true
			if x.session.call("XMLHttpRequest.on"+typ, fn, x.obj.Val(), ev) || stopped() {
				return ran
			}
		}
	}
	ls := append([]*xhrListener(nil), x.listeners...)
	for _, l := range ls {
		if l.typ != typ {
			continue
		}
		ran = true
		if x.session.call("XMLHttpRequest "+typ+" listener", l.fn, x.obj.Val(), ev) || stopped() {
			return ran
		}
	}
	return ran
}

// dispatchEvent is XMLHttpRequest's EventTarget.dispatchEvent: it
// delivers a script-created event at the request, with window.event
// set to it while the handlers run (Issue #881).
func (x *xhrState) dispatchEvent(call jswani.FunctionCall) jswani.Value {
	s := x.session
	vm := s.vm
	evObj, ok := call.Argument(0).AsObject()
	if !ok || evObj == nil {
		panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
	}
	st := eventStateOf(evObj)
	if st == nil {
		panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
	}
	s.checkEventDispatchable(st)
	st.target = x.obj.Val()
	st.current = x.obj.Val()
	st.phase = 2 // AT_TARGET
	st.dispatching = true
	ran := false
	defer func() {
		st.dispatching = false
		st.stop, st.stopImm = false, false
		st.current = jswani.Null()
		st.phase = 0
		if ran {
			s.jobDirty = true
		}
	}()
	defer s.pushCurrentEvent(evObj.Val())()
	if !st.stop {
		ran = x.deliver(st.typ, evObj.Val(), st)
	}
	return vm.ToValue(!st.prevented)
}

// dataURLXHRResult answers an XMLHttpRequest for a data: URL (Issue
// #907) with the decoded payload: status 200, the URL's media type as
// Content-Type, and the URL without its fragment as responseURL. A
// malformed data: URL is a network error.
func dataURLXHRResult(target *url.URL) xhrResult {
	u := *target
	u.Fragment = ""
	u.RawFragment = ""
	src := u.String()
	data, mediaType, _, err := datauri.DecodeAny(src)
	if err != nil {
		return xhrResult{err: err}
	}
	if int64(len(data)) > maxXHRBytes {
		return xhrResult{err: fmt.Errorf("response exceeds %d bytes", maxXHRBytes)}
	}
	return xhrResult{
		status:      http.StatusOK,
		statusText:  "OK",
		responseURL: src,
		headers:     http.Header{"Content-Type": []string{mediaType}},
		body:        data,
	}
}

// responseDocument is the XHR document response (Issue #907), parsed
// once after the request is done: an HTML MIME type (only for
// responseType "document", as the XHR spec has it) parses like
// DOMParser's text/html — scripts restored and already started, the
// document's own styleSheets — and an XML MIME type through
// dom.ParseXML, a well-formedness error giving a parsererror document.
// Any other type has no document. The final MIME type is the
// overrideMimeType value when set, else the response Content-Type; the
// document's URL is the response URL (for a data: URL, the URL
// itself).
func (x *xhrState) responseDocument() jswani.Value {
	if x.readyState != xhrDone {
		return jswani.Null()
	}
	if x.responseDocReady {
		return x.responseDoc
	}
	x.responseDocReady = true
	x.responseDoc = jswani.Null()
	mimeType := x.override
	if mimeType == "" && x.respHdrs != nil {
		mimeType, _ = lookupResponseHeader(x.respHdrs, "Content-Type")
	}
	essence := strings.ToLower(strings.TrimSpace(strings.SplitN(mimeType, ";", 2)[0]))
	href := x.responseURL
	if href == "" && x.target != nil {
		href = x.target.String()
	}
	switch {
	case essence == "text/html":
		if x.responseType == "document" {
			x.responseDoc = x.session.parseHTMLDocument(x.responseText, href, nil)
		}
	case essence == "text/xml" || essence == "application/xml" || strings.HasSuffix(essence, "+xml"):
		x.responseDoc = x.session.parseXMLDocument(x.responseText, essence, href, false)
	}
	return x.responseDoc
}

func executeXHR(ctx context.Context, client *http.Client, method, targetURL string, hdrs http.Header, body []byte, user, pass string, hasAuth bool) xhrResult {
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return xhrResult{err: err}
	}
	for k, vals := range hdrs {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}
	if hasAuth {
		req.SetBasicAuth(user, pass)
	}
	resp, err := client.Do(req)
	if err != nil {
		return xhrResult{err: err, timedOut: errors.Is(ctx.Err(), context.DeadlineExceeded)}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxXHRBytes+1))
	if err != nil {
		return xhrResult{err: err, timedOut: errors.Is(ctx.Err(), context.DeadlineExceeded)}
	}
	if int64(len(data)) > maxXHRBytes {
		return xhrResult{err: fmt.Errorf("response exceeds %d bytes", maxXHRBytes)}
	}
	finalURL := targetURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return xhrResult{
		status:      resp.StatusCode,
		statusText:  statusTextFromResponse(resp),
		responseURL: finalURL,
		headers:     resp.Header.Clone(),
		body:        data,
	}
}

// sameOriginHTTPClient restricts redirects for APIs that require the document origin.
func sameOriginHTTPClient(base *http.Client, origin string) *http.Client {
	client := *base
	checkRedirect := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !isHTTPURL(req.URL) || newLocationParts(req.URL).Origin != origin {
			return errors.New("redirect must stay on the document origin")
		}
		if checkRedirect != nil {
			return checkRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &client
}
