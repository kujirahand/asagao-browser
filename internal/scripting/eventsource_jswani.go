//go:build asagao_js

package scripting

import (
	"bufio"
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/privnet"
	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

// EventSource (Server-Sent Events) implementation (Issue #112).
func (s *jswaniSession) installEventSource() {
	vm := s.vm

	esProto := vm.NewObject()
	esProto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("EventSource"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	for k, v := range map[string]int{"CONNECTING": 0, "OPEN": 1, "CLOSED": 2} {
		_ = esProto.Set(k, v)
	}

	esCtor := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("EventSource: 1 argument required"))
		}
		rawURL := call.Argument(0).String()
		target, err := resolveXHRURL(s.resolveBaseURL(), rawURL)
		if err != nil {
			panic(s.namedError("SyntaxError", "EventSource: "+err.Error()))
		}
		withCreds := false
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) && !jswani.IsNull(call.Argument(1)) {
			if opts, ok := call.Argument(1).AsObject(); ok {
				if v := opts.Get("withCredentials"); !v.IsZero() && !jswani.IsUndefined(v) {
					withCreds = v.ToBoolean()
				}
			}
		}

		o := call.This
		_ = o.SetPrototype(esProto)

		var readyState atomic.Int32
		readyState.Store(0) // CONNECTING

		type esListener struct {
			typ string
			val jswani.Value
			fn  jswani.Callable
		}
		var ls []*esListener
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
			ls = append(ls, &esListener{typ: typ, val: c.Argument(1), fn: fn})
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
					s.call("EventSource on"+typ, fn, o.Val(), ev.Val())
				}
			}
			for _, l := range append([]*esListener(nil), ls...) {
				if l.typ == typ {
					s.call("EventSource "+typ, l.fn, o.Val(), ev.Val())
				}
			}
		}

		ctx, cancel := context.WithCancel(s.ctx)
		_ = o.Set("url", target.String())
		_ = o.Set("withCredentials", withCreds)
		_ = o.DefineAccessorProperty("readyState",
			vm.ToValue(func() int { return int(readyState.Load()) }), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.Set("onopen", jswani.Null())
		_ = o.Set("onmessage", jswani.Null())
		_ = o.Set("onerror", jswani.Null())
		_ = o.Set("close", func(jswani.FunctionCall) jswani.Value {
			readyState.Store(2)
			cancel()
			return jswani.Undefined()
		})

		// CORS is enforced for cross-origin streams (Issue #118): the
		// Origin header is sent and the response's
		// Access-Control-Allow-Origin is validated before any event is
		// delivered. Redirects remain pinned to the document origin by
		// sameOriginHTTPClient.
		docURL := s.currentURL()
		docOrigin := newLocationParts(docURL).Origin
		streamOrigin := newLocationParts(target).Origin
		crossOrigin := !corsSameOrigin(s.currentURL(), target)
		client := sameOriginHTTPClient(s.getHTTPClient(), docOrigin)
		if !credentialsModeForFlag(withCreds).allowsCookies(s.currentURL(), target) {
			// EventSource has no omit mode: withCredentials=false
			// still sends cookies same-origin, but never cross-origin
			// (Issue #245). A jar-less clone keeps the stream's
			// cookies unsent, and suppressing the cookie store keeps
			// its Set-Cookie headers from being persisted either.
			noJar := *client
			noJar.Jar = nil
			client = &noJar
			ctx = reqguard.SuppressCookieStore(ctx)
		}
		targetStr := target.String()

		// announceFailure fires the error event and drops back to
		// CONNECTING; the connection is then re-established after the
		// retry delay, per the EventSource algorithm.
		announceFailure := func() {
			s.submit(func() {
				s.runJob(func() {
					if readyState.Load() == 2 {
						return
					}
					readyState.Store(0) // CONNECTING
					fire("error", nil)
				})
			})
		}
		announceClosed := func() {
			s.submit(func() {
				s.runJob(func() {
					if readyState.Load() == 2 {
						return
					}
					readyState.Store(2) // CLOSED
					fire("error", nil)
				})
			})
		}

		go func() {
			defer cancel()
			var lastID string
			retryDelay := 3 * time.Second
			// throttleDelay is the Retry-After of a 429 response; it
			// replaces the reconnect delay for that cycle only.
			var throttleDelay time.Duration

			// connectOnce runs one connection until it ends. It
			// reports whether the source is permanently done
			// (closed by script, session over, or a 204 response).
			connectOnce := func() bool {
				// Private Network Access guard (Issue #251).
				// Redirects are pinned to the document origin by
				// sameOriginHTTPClient, so checking the initial
				// target on every (re)connect covers every hop.
				if err := privnet.Check(docURL, target); err != nil {
					announceClosed()
					return true
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetStr, nil)
				if err != nil {
					return true
				}
				req.Header.Set("Accept", "text/event-stream")
				req.Header.Set("Cache-Control", "no-cache")
				req.Header.Set("User-Agent", s.ua())
				req.Header.Set("Accept-Language", s.acceptLanguage())
				if crossOrigin {
					req.Header.Set("Origin", docOrigin)
				}
				if lastID != "" {
					req.Header.Set("Last-Event-ID", lastID)
				}

				resp, err := client.Do(req)
				if err != nil {
					return false
				}
				defer resp.Body.Close()

				if crossOrigin {
					if err := corsCheckResponse(docOrigin, withCreds, resp.Header); err != nil {
						// A CORS failure is fatal, like a 204: the
						// connection is closed without reconnecting.
						announceClosed()
						return true
					}
				}

				if resp.StatusCode == http.StatusNoContent {
					// 204: the server asks the client to stop.
					announceClosed()
					return true
				}
				if resp.StatusCode == http.StatusTooManyRequests {
					// Deliberate exception to the spec's
					// fail-the-connection rule for non-200 statuses:
					// 429 is transient throttling, and the server
					// explicitly asks the client to come back later
					// (Issue #258).
					if d, ok := reqguard.RetryDelay(resp.Header, time.Now()); ok {
						throttleDelay = d
					}
					return false
				}
				ct := strings.ToLower(resp.Header.Get("Content-Type"))
				if resp.StatusCode != http.StatusOK || !strings.Contains(ct, "text/event-stream") {
					// Per the EventSource processResponse steps, a
					// non-200 status or a non-event-stream
					// Content-Type fails the connection permanently
					// (Issue #258).
					announceClosed()
					return true
				}

				s.submit(func() {
					s.runJob(func() {
						if readyState.Load() == 2 {
							return
						}
						readyState.Store(1) // OPEN
						fire("open", nil)
					})
				})

				scanner := bufio.NewScanner(resp.Body)
				scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
				var eventType string
				var dataLines []string

				dispatchEvent := func() {
					if len(dataLines) == 0 {
						eventType = ""
						return
					}
					typ := eventType
					if typ == "" {
						typ = "message"
					}
					data := strings.Join(dataLines, "\n")
					evID := lastID
					eventType = ""
					dataLines = nil

					s.submit(func() {
						s.runJob(func() {
							if readyState.Load() == 2 {
								return
							}
							fire(typ, map[string]jswani.Value{
								"data":        vm.ToValue(data),
								"origin":      vm.ToValue(streamOrigin),
								"lastEventId": vm.ToValue(evID),
							})
						})
					})
				}

				for scanner.Scan() {
					if readyState.Load() == 2 {
						return true
					}
					line := strings.TrimSuffix(scanner.Text(), "\r")
					if line == "" {
						dispatchEvent()
						continue
					}
					if strings.HasPrefix(line, ":") {
						continue // comment
					}
					field, value, hasColon := strings.Cut(line, ":")
					if hasColon && strings.HasPrefix(value, " ") {
						value = value[1:]
					}
					switch field {
					case "event":
						eventType = value
					case "data":
						dataLines = append(dataLines, value)
					case "id":
						if !strings.ContainsRune(value, '\x00') {
							lastID = value
						}
					case "retry":
						if ms, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && ms >= 0 {
							d := time.Duration(ms) * time.Millisecond
							if d < 100*time.Millisecond {
								d = 100 * time.Millisecond
							}
							if d > 60*time.Second {
								d = 60 * time.Second
							}
							retryDelay = d
						}
					}
				}
				return false
			}

			for {
				if readyState.Load() == 2 || ctx.Err() != nil {
					return
				}
				if connectOnce() {
					return
				}
				if readyState.Load() == 2 || ctx.Err() != nil {
					return
				}
				announceFailure()
				delay := retryDelay
				if throttleDelay > 0 {
					delay, throttleDelay = throttleDelay, 0
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
			}
		}()

		return nil
	}).ToObject(vm)
	for k, v := range map[string]int{"CONNECTING": 0, "OPEN": 1, "CLOSED": 2} {
		_ = esCtor.Set(k, v)
	}
	_ = esCtor.Set("prototype", esProto)
	_ = esProto.Set("constructor", esCtor)
	_ = vm.Set("EventSource", esCtor)
}
