//go:build asagao_js

package scripting

import "github.com/dop251/goja"

// messagePort is the Go-side state of one MessagePort (Issue #397).
type messagePort struct {
	obj       *goja.Object
	peer      *messagePort
	closed    bool
	started   bool
	scheduled bool
	queue     []goja.Value
	listeners []*messagePortListener
	onmessage goja.Value
}

type messagePortListener struct {
	typ string
	val goja.Value
	fn  goja.Callable
}

// installMessageChannel exposes MessageChannel / MessagePort. Both ports
// live in the same runtime: data is handed over as-is (no structured
// clone), and the transfer list / options argument of postMessage is
// ignored. Messages are delivered from the microtask queue, and only
// once the receiving port is started (start(), an onmessage assignment
// or a "message" listener), matching the browser's port message queue
// enabling rules.
func (s *gojaSession) installMessageChannel() {
	vm := s.vm

	// schedule queues one microtask delivery for p, at most one at a time.
	schedule := func(p *messagePort) {
		if p.scheduled || !p.started || p.closed || len(p.queue) == 0 {
			return
		}
		p.scheduled = true
		s.microtasks = append(s.microtasks, func(goja.Value, ...goja.Value) (goja.Value, error) {
			p.scheduled = false
			// Drain what is queued now; messages posted by handlers are
			// picked up by a fresh microtask.
			pending := p.queue
			p.queue = nil
			for _, data := range pending {
				if p.closed {
					break
				}
				ev := vm.NewObject()
				_ = ev.Set("type", "message")
				_ = ev.Set("data", data)
				_ = ev.Set("origin", "")
				_ = ev.Set("source", goja.Null())
				_ = ev.Set("ports", vm.NewArray())
				_ = ev.Set("target", p.obj)
				_ = ev.Set("currentTarget", p.obj)
				if fn, ok := goja.AssertFunction(p.onmessage); ok {
					s.call("MessagePort message", fn, p.obj, ev)
				}
				for _, l := range append([]*messagePortListener(nil), p.listeners...) {
					if l.typ == "message" {
						s.call("MessagePort message", l.fn, p.obj, ev)
					}
				}
			}
			return goja.Undefined(), nil
		})
	}
	start := func(p *messagePort) {
		p.started = true
		schedule(p)
	}

	newPort := func() *messagePort {
		p := &messagePort{onmessage: goja.Null()}
		o := vm.NewObject()
		p.obj = o
		o.DefineDataPropertySymbol(goja.SymToStringTag, vm.ToValue("MessagePort"),
			goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
		// The second argument (options / transfer list) is ignored.
		_ = o.Set("postMessage", func(c goja.FunctionCall) goja.Value {
			peer := p.peer
			if p.closed || peer == nil || peer.closed {
				return goja.Undefined()
			}
			peer.queue = append(peer.queue, c.Argument(0))
			schedule(peer)
			return goja.Undefined()
		})
		_ = o.Set("start", func(goja.FunctionCall) goja.Value {
			start(p)
			return goja.Undefined()
		})
		_ = o.Set("close", func(goja.FunctionCall) goja.Value {
			p.closed = true
			p.queue = nil
			return goja.Undefined()
		})
		o.DefineAccessorProperty("onmessage",
			vm.ToValue(func() goja.Value { return p.onmessage }),
			vm.ToValue(func(c goja.FunctionCall) goja.Value {
				p.onmessage = c.Argument(0)
				// Only a callable handler enables the port message
				// queue: assigning null must not start delivery and
				// drop queued messages before a real handler is set
				// (Sol review, Issue #397).
				if _, ok := goja.AssertFunction(p.onmessage); ok {
					start(p)
				}
				return goja.Undefined()
			}), goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = o.Set("addEventListener", func(c goja.FunctionCall) goja.Value {
			typ := c.Argument(0).String()
			fn, ok := goja.AssertFunction(c.Argument(1))
			if !ok {
				return goja.Undefined()
			}
			for _, l := range p.listeners {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					return goja.Undefined()
				}
			}
			p.listeners = append(p.listeners, &messagePortListener{typ: typ, val: c.Argument(1), fn: fn})
			if typ == "message" {
				start(p)
			}
			return goja.Undefined()
		})
		_ = o.Set("removeEventListener", func(c goja.FunctionCall) goja.Value {
			typ := c.Argument(0).String()
			for i, l := range p.listeners {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					p.listeners = append(p.listeners[:i:i], p.listeners[i+1:]...)
					break
				}
			}
			return goja.Undefined()
		})
		return p
	}

	ctor := func(c goja.ConstructorCall) *goja.Object {
		p1, p2 := newPort(), newPort()
		p1.peer, p2.peer = p2, p1
		o := c.This
		o.DefineDataPropertySymbol(goja.SymToStringTag, vm.ToValue("MessageChannel"),
			goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
		_ = o.Set("port1", p1.obj)
		_ = o.Set("port2", p2.obj)
		return nil
	}
	_ = vm.GlobalObject().Set("MessageChannel", ctor)
}
