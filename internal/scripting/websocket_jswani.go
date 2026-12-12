//go:build asagao_js && asagao_websocket

package scripting

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/privnet"
)

// WebSocket implementation (Issue #119).
//
// This file is compiled only with both the asagao_js and asagao_websocket
// build tags, so the default build (and a JavaScript-only build) neither
// exposes WebSocket nor links github.com/coder/websocket. The protocol
// (framing, masking, ping/pong, the close handshake) is left to that
// library; no compression extension is negotiated.

const (
	wsConnecting = 0
	wsOpen       = 1
	wsClosing    = 2
	wsClosed     = 3

	// wsReadLimit is the largest message accepted from the peer.
	wsReadLimit = 16 << 20
	// wsMaxReasonBytes is the longest close reason a close frame can carry.
	wsMaxReasonBytes = 123
)

// parseWebSocketURL resolves raw against base and checks it as the
// WebSocket constructor requires: an absolute ws: or wss: URL with a host
// and no fragment.
func parseWebSocketURL(base *url.URL, raw string) (*url.URL, error) {
	if strings.Contains(raw, "#") {
		return nil, fmt.Errorf("the URL %q contains a fragment identifier", raw)
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	// The WebSocket constructor maps the base's http(s) scheme onto
	// ws(s), so relative URLs and http(s) URLs work as in browsers.
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	if u.Scheme != "ws" && u.Scheme != "wss" {
		return nil, fmt.Errorf("the URL's scheme must be either 'ws' or 'wss'; %q is not allowed", u.Scheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("missing host in WebSocket URL %q", raw)
	}
	if u.User != nil {
		return nil, fmt.Errorf("the URL %q contains credentials, which are not allowed", raw)
	}
	return u, nil
}

// wsOutgoing is one queued send, or the close request that follows them.
type wsOutgoing struct {
	typ    websocket.MessageType
	data   []byte
	close  bool
	code   websocket.StatusCode
	reason string
}

func (s *jswaniSession) installWebSocket() {
	vm := s.vm

	wsProto := vm.NewObject()
	wsProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("WebSocket"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	states := map[string]int{
		"CONNECTING": wsConnecting, "OPEN": wsOpen, "CLOSING": wsClosing, "CLOSED": wsClosed,
	}
	for k, v := range states {
		_ = wsProto.Set(k, v)
	}

	wsCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("WebSocket: 1 argument required"))
		}
		target, err := parseWebSocketURL(s.resolveBaseURL(), call.Argument(0).String())
		if err != nil {
			panic(s.namedError("SyntaxError", "WebSocket: "+err.Error()))
		}

		var protocols []string
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) {
			if arr, ok := call.Argument(1).Export().([]interface{}); ok {
				for _, e := range arr {
					protocols = append(protocols, fmt.Sprint(e))
				}
			} else {
				protocols = []string{call.Argument(1).String()}
			}
		}
		seen := map[string]bool{}
		for _, p := range protocols {
			if p == "" {
				panic(s.namedError("SyntaxError", "WebSocket: invalid subprotocol name"))
			}
			for i := 0; i < len(p); i++ {
				if !isHTTPTokenChar(p[i]) {
					panic(s.namedError("SyntaxError", "WebSocket: invalid subprotocol name "+strconv.Quote(p)))
				}
			}
			if seen[p] {
				panic(s.namedError("SyntaxError", "WebSocket: duplicate subprotocol "+strconv.Quote(p)))
			}
			seen[p] = true
		}

		o := call.This
		_ = o.SetPrototype(wsProto)

		var readyState atomic.Int32 // WebSocket.CONNECTING until the handshake ends
		var bufferedAmount atomic.Int64
		binaryType := "blob"
		protocol := ""
		// closeFired is touched only on the session loop. It makes sure
		// exactly one close event is ever delivered, however many paths
		// (dial failure, script close(), read loop exit) try to end the
		// socket.
		closeFired := false

		type wsListener struct {
			typ string
			val jswani.Value
			fn  jswani.Callable
		}
		var ls []*wsListener
		_ = o.Set("addEventListener", func(c jswani.FunctionCall) jswani.Value {
			typ := c.Argument(0).String()
			fn, ok := jswani.AssertFunction(c.Argument(1))
			if !ok {
				return jswani.Undefined()
			}
			for _, l := range ls {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					return jswani.Undefined()
				}
			}
			ls = append(ls, &wsListener{typ: typ, val: c.Argument(1), fn: fn})
			return jswani.Undefined()
		})
		_ = o.Set("removeEventListener", func(c jswani.FunctionCall) jswani.Value {
			typ := c.Argument(0).String()
			for i, l := range ls {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					ls = append(ls[:i:i], ls[i+1:]...)
					break
				}
			}
			return jswani.Undefined()
		})

		fire := func(typ string, props map[string]jswani.Value) {
			ev := vm.NewObject()
			_ = ev.Set("type", typ)
			_ = ev.Set("target", o)
			_ = ev.Set("currentTarget", o)
			for k, v := range props {
				_ = ev.Set(k, v)
			}
			if on := o.Get("on" + typ); !on.IsZero() && !jswani.IsUndefined(on) && !jswani.IsNull(on) {
				if fn, ok := jswani.AssertFunction(on); ok {
					s.call("WebSocket on"+typ, fn, o.Val(), ev.Val())
				}
			}
			for _, l := range append([]*wsListener(nil), ls...) {
				if l.typ == typ {
					s.call("WebSocket "+typ, l.fn, o.Val(), ev.Val())
				}
			}
		}

		// deliver runs fn as a job on the session loop and waits for it.
		// Network goroutines call it directly, so the events of one
		// socket keep their wire order.
		deliver := func(fn func()) bool {
			return s.submit(func() { s.runJob(fn) })
		}
		// post is deliver for callers already on the loop (the script
		// calling close(), or the constructor): the events must not fire
		// inside that call, so they are handed to a fresh goroutine.
		post := func(fn func()) {
			go deliver(fn)
		}

		// finish ends the socket: readyState CLOSED, an error event when
		// the end was abnormal, then the one close event. The error
		// event comes first, as in browsers.
		finish := func(code int, reason string, clean, fireError bool) {
			if closeFired {
				return
			}
			closeFired = true
			readyState.Store(wsClosed)
			if fireError {
				fire("error", nil)
			}
			fire("close", map[string]jswani.Value{
				"code":     vm.ToValue(code),
				"reason":   vm.ToValue(reason),
				"wasClean": vm.ToValue(clean),
			})
		}

		ctx, cancel := context.WithCancel(s.ctx)
		targetStr := target.String()

		_ = o.Set("url", targetStr)
		_ = o.DefineAccessorProperty("readyState",
			vm.ToValue(func() int { return int(readyState.Load()) }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("protocol",
			vm.ToValue(func() string { return protocol }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("extensions",
			vm.ToValue(func() string { return "" }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("bufferedAmount",
			vm.ToValue(func() int64 { return bufferedAmount.Load() }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.DefineAccessorProperty("binaryType",
			vm.ToValue(func() string { return binaryType }),
			vm.ToValue(func(c jswani.FunctionCall) jswani.Value {
				// Invalid assignments are ignored.
				if v := c.Argument(0).String(); v == "blob" || v == "arraybuffer" {
					binaryType = v
				}
				return jswani.Undefined()
			}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		for _, h := range []string{"onopen", "onmessage", "onerror", "onclose"} {
			_ = o.Set(h, jswani.Null())
		}

		var (
			qMu     sync.Mutex
			queue   []wsOutgoing
			wake    = make(chan struct{}, 1)
			closing atomic.Bool // close() was called while OPEN
			// closeDone is closed by the writer once Conn.Close has
			// returned; closeOK records whether the handshake completed.
			closeDone = make(chan struct{})
			closeOK   atomic.Bool
			closeCode = websocket.StatusNormalClosure
			closeWhy  string
		)
		enqueue := func(m wsOutgoing) {
			qMu.Lock()
			queue = append(queue, m)
			qMu.Unlock()
			select {
			case wake <- struct{}{}:
			default:
			}
		}

		_ = o.Set("send", func(c jswani.FunctionCall) jswani.Value {
			switch readyState.Load() {
			case wsConnecting:
				panic(s.namedError("InvalidStateError", "WebSocket: still in CONNECTING state"))
			case wsClosing, wsClosed:
				return jswani.Undefined()
			}
			arg := c.Argument(0)
			var m wsOutgoing
			if obj, ok := arg.AsObject(); ok {
				if bd, isBlob := s.blobs[obj]; isBlob {
					m = wsOutgoing{typ: websocket.MessageBinary, data: append([]byte(nil), bd.data...)}
				} else if buf, off, n, isView := viewBytes(arg); isView {
					m = wsOutgoing{typ: websocket.MessageBinary, data: append([]byte(nil), buf[off:off+n]...)}
				} else {
					panic(vm.NewTypeError("WebSocket.send: unsupported data type"))
				}
			} else {
				m = wsOutgoing{typ: websocket.MessageText, data: []byte(arg.String())}
			}
			bufferedAmount.Add(int64(len(m.data)))
			enqueue(m)
			return jswani.Undefined()
		})

		_ = o.Set("close", func(c jswani.FunctionCall) jswani.Value {
			code := websocket.StatusNormalClosure
			reason := ""
			if a := c.Argument(0); !jswani.IsUndefined(a) {
				n := a.ToInteger()
				if n != 1000 && (n < 3000 || n > 4999) {
					panic(s.namedError("InvalidAccessError",
						"WebSocket.close: the code must be either 1000, or between 3000 and 4999"))
				}
				code = websocket.StatusCode(n)
			}
			if a := c.Argument(1); !jswani.IsUndefined(a) {
				reason = a.String()
				if len(reason) > wsMaxReasonBytes {
					panic(s.namedError("SyntaxError",
						"WebSocket.close: the message must not be greater than 123 bytes"))
				}
			}
			switch readyState.Load() {
			case wsConnecting:
				// Abort the dial. The dial goroutine's own failure report
				// is dropped by finish's closeFired guard.
				readyState.Store(wsClosed)
				cancel()
				post(func() { finish(1006, "", false, true) })
			case wsOpen:
				// CLOSING until the read loop sees the end of the
				// handshake; it produces the close event. The close frame
				// is queued behind pending sends so none are lost.
				readyState.Store(wsClosing)
				closeCode, closeWhy = code, reason
				closing.Store(true)
				enqueue(wsOutgoing{close: true, code: code, reason: reason})
			}
			return jswani.Undefined()
		})

		// Mixed content: a plaintext ws: socket from an https: document
		// is refused without dialing. Like browsers, the constructor does
		// not throw; the failure is reported asynchronously. send() and
		// close() above are already in place, so script can still call
		// them (both are no-ops once CLOSED).
		if strings.EqualFold(s.currentURL().Scheme, "https") && target.Scheme == "ws" {
			cancel()
			post(func() { finish(1006, "", false, true) })
			return nil
		}

		// Private Network Access guard (Issue #251): a public page
		// must not open a WebSocket to a private/loopback destination.
		// Reported asynchronously like the mixed-content refusal
		// above. The handshake does not follow redirects, so checking
		// the dial target is sufficient.
		if err := privnet.Check(s.currentURL(), target); err != nil {
			cancel()
			post(func() { finish(1006, "", false, true) })
			return nil
		}

		// Like fetch and XMLHttpRequest in this engine, the connection may
		// be cross-origin (no CORS implementation); the Origin header is
		// sent so servers can apply their own policy. The library only
		// sets it by itself in browsers (wasm).
		hdr := http.Header{}
		hdr.Set("User-Agent", s.ua())
		hdr.Set("Accept-Language", s.acceptLanguage())
		if origin := newLocationParts(s.currentURL()).Origin; origin != "" {
			hdr.Set("Origin", origin)
		}
		client := s.getHTTPClient()

		go func() {
			defer cancel()
			conn, _, err := websocket.Dial(ctx, targetStr, &websocket.DialOptions{
				HTTPClient:   client,
				HTTPHeader:   hdr,
				Subprotocols: protocols,
			})
			if err != nil {
				deliver(func() { finish(1006, "", false, true) })
				return
			}
			conn.SetReadLimit(wsReadLimit)
			// The Dial context only covers the handshake, so tie the
			// established connection to ctx (session teardown, or the
			// end of this goroutine) explicitly.
			go func() {
				<-ctx.Done()
				_ = conn.CloseNow()
			}()

			opened := false
			if !deliver(func() {
				if readyState.Load() != wsConnecting {
					return // close() won the race
				}
				readyState.Store(wsOpen)
				protocol = conn.Subprotocol()
				opened = true
				fire("open", nil)
			}) || !opened {
				return
			}

			// Writer: sends are performed one at a time in call order.
			go func() {
				for {
					select {
					case <-ctx.Done():
						return
					case <-wake:
					}
					for {
						qMu.Lock()
						if len(queue) == 0 {
							qMu.Unlock()
							break
						}
						m := queue[0]
						queue = queue[1:]
						qMu.Unlock()

						if m.close {
							// Blocks until the peer replies (or the
							// library gives up).
							closeOK.Store(conn.Close(m.code, m.reason) == nil)
							close(closeDone)
							return
						}
						err := conn.Write(ctx, m.typ, m.data)
						bufferedAmount.Add(-int64(len(m.data)))
						if err != nil {
							// A write error fails the connection; the
							// read loop then reports error + close 1006.
							_ = conn.CloseNow()
							return
						}
					}
				}
			}()

			for {
				typ, data, err := conn.Read(ctx)
				if err != nil {
					code, reason, clean := 1006, "", false
					var ce websocket.CloseError
					if errors.As(err, &ce) {
						code, reason, clean = int(ce.Code), ce.Reason, true
					} else if closing.Load() {
						// Our Close may have consumed the peer's reply
						// itself, leaving Read with a plain error.
						select {
						case <-closeDone:
							if closeOK.Load() {
								code, reason, clean = int(closeCode), closeWhy, true
							}
						case <-ctx.Done():
						}
					}
					deliver(func() { finish(code, reason, clean, !clean) })
					return
				}
				if typ == websocket.MessageText && !utf8.Valid(data) {
					// Not valid UTF-8: fail the connection (1007), then
					// report it to script as an abnormal close.
					_ = conn.Close(websocket.StatusInvalidFramePayloadData, "invalid UTF-8")
					deliver(func() { finish(1006, "", false, true) })
					return
				}
				deliver(func() {
					if readyState.Load() == wsClosed {
						return
					}
					var payload jswani.Value
					switch {
					case typ == websocket.MessageText:
						payload = vm.ToValue(string(data))
					case binaryType == "arraybuffer":
						payload = s.newArrayBuffer(data)
					default:
						payload = s.newBlobObject(data, "").Val()
					}
					fire("message", map[string]jswani.Value{
						"data":        payload,
						"origin":      vm.ToValue(newLocationParts(target).Origin),
						"lastEventId": vm.ToValue(""),
					})
				})
			}
		}()

		return nil
	}).ToObject(vm)
	for k, v := range states {
		_ = wsCtor.Set(k, v)
	}
	_ = wsCtor.Set("prototype", wsProto)
	_ = wsProto.Set("constructor", wsCtor)
	_ = vm.Set("WebSocket", wsCtor)
}
