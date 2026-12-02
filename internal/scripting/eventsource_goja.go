//go:build asagao_js

package scripting

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/dop251/goja"
)

// EventSource (Server-Sent Events) implementation (Issue #112).
func (s *gojaSession) installEventSource() {
	vm := s.vm

	esProto := vm.NewObject()
	esProto.DefineDataPropertySymbol(goja.SymToStringTag, vm.ToValue("EventSource"),
		goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
	for k, v := range map[string]int{"CONNECTING": 0, "OPEN": 1, "CLOSED": 2} {
		_ = esProto.Set(k, v)
	}

	esCtor := vm.ToValue(func(call goja.ConstructorCall) *goja.Object {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("EventSource: 1 argument required"))
		}
		rawURL := call.Argument(0).String()
		target, err := resolveXHRURL(s.currentURL(), rawURL)
		if err != nil {
			panic(s.namedError("SyntaxError", "EventSource: "+err.Error()))
		}
		withCreds := false
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) && !goja.IsNull(call.Argument(1)) {
			if opts, ok := call.Argument(1).(*goja.Object); ok {
				if v := opts.Get("withCredentials"); v != nil && !goja.IsUndefined(v) {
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
			val goja.Value
			fn  goja.Callable
		}
		var ls []*esListener
		_ = o.Set("addEventListener", func(c goja.FunctionCall) goja.Value {
			typ := c.Argument(0).String()
			fn, ok := goja.AssertFunction(c.Argument(1))
			if !ok {
				return goja.Undefined()
			}
			for _, l := range ls {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					return goja.Undefined()
				}
			}
			ls = append(ls, &esListener{typ: typ, val: c.Argument(1), fn: fn})
			return goja.Undefined()
		})
		_ = o.Set("removeEventListener", func(c goja.FunctionCall) goja.Value {
			typ := c.Argument(0).String()
			for i, l := range ls {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					ls = append(ls[:i:i], ls[i+1:]...)
					break
				}
			}
			return goja.Undefined()
		})

		fire := func(typ string, props map[string]goja.Value) {
			ev := vm.NewObject()
			_ = ev.Set("type", typ)
			_ = ev.Set("target", o)
			_ = ev.Set("currentTarget", o)
			for k, v := range props {
				_ = ev.Set(k, v)
			}
			if on := o.Get("on" + typ); on != nil && !goja.IsUndefined(on) && !goja.IsNull(on) {
				if fn, ok := goja.AssertFunction(on); ok {
					s.call("EventSource on"+typ, fn, o, ev)
				}
			}
			for _, l := range append([]*esListener(nil), ls...) {
				if l.typ == typ {
					s.call("EventSource "+typ, l.fn, o, ev)
				}
			}
		}

		ctx, cancel := context.WithCancel(s.ctx)
		_ = o.Set("url", target.String())
		_ = o.Set("withCredentials", withCreds)
		_ = o.DefineAccessorProperty("readyState",
			vm.ToValue(func() int { return int(readyState.Load()) }), nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = o.Set("onopen", goja.Null())
		_ = o.Set("onmessage", goja.Null())
		_ = o.Set("onerror", goja.Null())
		_ = o.Set("close", func(goja.FunctionCall) goja.Value {
			readyState.Store(2)
			cancel()
			return goja.Undefined()
		})

		client := s.getHTTPClient()
		origin := newLocationParts(target).Origin
		targetStr := target.String()

		go func() {
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetStr, nil)
			if err != nil {
				s.submit(func() {
					s.runJob(func() {
						readyState.Store(2)
						fire("error", nil)
					})
				})
				return
			}
			req.Header.Set("Accept", "text/event-stream")
			req.Header.Set("Cache-Control", "no-cache")
			req.Header.Set("User-Agent", DefaultUserAgent)

			resp, err := client.Do(req)
			if err != nil {
				if readyState.Load() == 2 {
					return
				}
				s.submit(func() {
					s.runJob(func() {
						readyState.Store(2)
						fire("error", nil)
					})
				})
				return
			}
			defer resp.Body.Close()

			ct := strings.ToLower(resp.Header.Get("Content-Type"))
			if resp.StatusCode != http.StatusOK || !strings.Contains(ct, "text/event-stream") {
				s.submit(func() {
					s.runJob(func() {
						readyState.Store(2)
						fire("error", nil)
					})
				})
				return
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
			var lastID string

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
						fire(typ, map[string]goja.Value{
							"data":        vm.ToValue(data),
							"origin":      vm.ToValue(origin),
							"lastEventId": vm.ToValue(evID),
						})
					})
				})
			}

			for scanner.Scan() {
				if readyState.Load() == 2 {
					return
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
					// Accepted and ignored (no automatic reconnect loop in single-shot SSE).
				}
			}
			// Stream ended.
			if readyState.Load() != 2 {
				s.submit(func() {
					s.runJob(func() {
						if readyState.Load() == 2 {
							return
						}
						readyState.Store(2)
						fire("error", nil)
					})
				})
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
