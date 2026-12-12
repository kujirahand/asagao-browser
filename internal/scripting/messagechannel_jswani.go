//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// messagePort is the Go-side state of one MessagePort (Issue #397).
type messagePort struct {
	obj       *jswani.Object
	peer      *messagePort
	closed    bool
	started   bool
	queue     []jswani.Value
	listeners []*messagePortListener
	onmessage jswani.Value
}

type messagePortListener struct {
	typ string
	val jswani.Value
	fn  jswani.Callable
}

// installMessageChannel exposes MessageChannel / MessagePort. Both ports
// live in the same runtime: data is handed over as-is (no structured
// clone), and the transfer list / options argument of postMessage is
// ignored. Messages are delivered as tasks (one task per message, queued
// at post time or at start for the backlog; Issue #569), not microtasks,
// and only once the
// receiving port is started (start(), an onmessage assignment or a
// "message" listener), matching the browser's port message queue
// enabling rules.
func (s *jswaniSession) installMessageChannel() {
	vm := s.vm

	// deliver runs as one task per message (Issue #569). Tasks are queued
	// at postMessage time (or at start for the backlog), so for messages
	// posted to already-started ports cross-port order follows posting
	// order, like the HTML port message queue task source; a backlog
	// queued before start is delivered in start order. Each task pops exactly one message; because every message
	// has its own task, an interrupted handler cannot strand the rest.
	deliver := func(p *messagePort) {
		if p.closed || !p.started || len(p.queue) == 0 {
			return
		}
		data := p.queue[0]
		p.queue[0] = jswani.Value{}
		p.queue = p.queue[1:]
		ev := vm.NewObject()
		_ = ev.Set("type", "message")
		_ = ev.Set("data", data)
		_ = ev.Set("origin", "")
		_ = ev.Set("source", jswani.Null())
		_ = ev.Set("ports", vm.NewArray())
		_ = ev.Set("target", p.obj)
		_ = ev.Set("currentTarget", p.obj)
		if fn, ok := jswani.AssertFunction(p.onmessage); ok {
			s.call("MessagePort message", fn, p.obj.Val(), ev.Val())
		}
		for _, l := range append([]*messagePortListener(nil), p.listeners...) {
			if l.typ == "message" {
				s.call("MessagePort message", l.fn, p.obj.Val(), ev.Val())
			}
		}
	}
	// start enables the port message queue. Only the not-started ->
	// started transition acts: it queues one delivery task per message
	// already waiting. Later calls (every onmessage assignment and
	// "message" listener registration) are no-ops.
	start := func(p *messagePort) {
		if p.started {
			return
		}
		p.started = true
		for range p.queue {
			s.enqueueTaskNamed("messagePort", func() { deliver(p) })
		}
	}

	// The second argument (options / transfer list) is ignored.
	postMessage := func(p *messagePort, c jswani.FunctionCall) jswani.Value {
		peer := p.peer
		if p.closed || peer == nil || peer.closed {
			return jswani.Undefined()
		}
		peer.queue = append(peer.queue, c.Argument(0))
		if peer.started && !peer.closed {
			s.enqueueTaskNamed("messagePort", func() { deliver(peer) })
		}
		return jswani.Undefined()
	}
	closePort := func(p *messagePort) jswani.Value {
		p.closed = true
		p.queue = nil
		return jswani.Undefined()
	}

	// ports maps a port object back to its state, for the methods on the
	// MessagePort prototype (MessagePort.prototype.postMessage.call(port)).
	ports := map[*jswani.Object]*messagePort{}
	portProto := s.illegalConstructor("MessagePort")
	portOf := func(c jswani.FunctionCall) *messagePort {
		if o, ok := c.This.AsObject(); ok {
			if p, ok := ports[o]; ok {
				return p
			}
		}
		panic(vm.NewTypeError("Illegal invocation"))
	}
	_ = portProto.Set("postMessage", func(c jswani.FunctionCall) jswani.Value {
		return postMessage(portOf(c), c)
	})
	_ = portProto.Set("start", func(c jswani.FunctionCall) jswani.Value {
		start(portOf(c))
		return jswani.Undefined()
	})
	_ = portProto.Set("close", func(c jswani.FunctionCall) jswani.Value {
		return closePort(portOf(c))
	})

	newPort := func() *messagePort {
		p := &messagePort{onmessage: jswani.Null()}
		o := vm.NewObject()
		o.SetPrototype(portProto)
		p.obj = o
		ports[o] = p
		o.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("MessagePort"),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.Set("postMessage", func(c jswani.FunctionCall) jswani.Value {
			return postMessage(p, c)
		})
		_ = o.Set("start", func(jswani.FunctionCall) jswani.Value {
			start(p)
			return jswani.Undefined()
		})
		_ = o.Set("close", func(jswani.FunctionCall) jswani.Value {
			return closePort(p)
		})
		o.DefineAccessorProperty("onmessage",
			vm.ToValue(func() jswani.Value { return p.onmessage }),
			vm.ToValue(func(c jswani.FunctionCall) jswani.Value {
				p.onmessage = c.Argument(0)
				// Only a callable handler enables the port message
				// queue: assigning null must not start delivery and
				// drop queued messages before a real handler is set
				// (Sol review, Issue #397).
				if _, ok := jswani.AssertFunction(p.onmessage); ok {
					start(p)
				}
				return jswani.Undefined()
			}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.Set("addEventListener", func(c jswani.FunctionCall) jswani.Value {
			typ := c.Argument(0).String()
			fn, ok := jswani.AssertFunction(c.Argument(1))
			if !ok {
				return jswani.Undefined()
			}
			for _, l := range p.listeners {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					return jswani.Undefined()
				}
			}
			p.listeners = append(p.listeners, &messagePortListener{typ: typ, val: c.Argument(1), fn: fn})
			if typ == "message" {
				start(p)
			}
			return jswani.Undefined()
		})
		_ = o.Set("removeEventListener", func(c jswani.FunctionCall) jswani.Value {
			typ := c.Argument(0).String()
			for i, l := range p.listeners {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					p.listeners = append(p.listeners[:i:i], p.listeners[i+1:]...)
					break
				}
			}
			return jswani.Undefined()
		})
		return p
	}

	ctor := func(c jswani.ConstructorCall) *jswani.Object {
		p1, p2 := newPort(), newPort()
		p1.peer, p2.peer = p2, p1
		o := c.This
		o.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("MessageChannel"),
			jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		_ = o.Set("port1", p1.obj)
		_ = o.Set("port2", p2.obj)
		return nil
	}
	_ = vm.GlobalObject().Set("MessageChannel", ctor)
}
