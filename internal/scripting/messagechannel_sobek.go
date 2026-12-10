//go:build asagao_js

package scripting

import "github.com/grafana/sobek"

// messagePort is the Go-side state of one MessagePort (Issue #397).
type messagePort struct {
	obj       *sobek.Object
	peer      *messagePort
	closed    bool
	started   bool
	queue     []sobek.Value
	listeners []*messagePortListener
	onmessage sobek.Value
}

type messagePortListener struct {
	typ string
	val sobek.Value
	fn  sobek.Callable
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
func (s *sobekSession) installMessageChannel() {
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
		p.queue[0] = nil
		p.queue = p.queue[1:]
		ev := vm.NewObject()
		_ = ev.Set("type", "message")
		_ = ev.Set("data", data)
		_ = ev.Set("origin", "")
		_ = ev.Set("source", sobek.Null())
		_ = ev.Set("ports", vm.NewArray())
		_ = ev.Set("target", p.obj)
		_ = ev.Set("currentTarget", p.obj)
		if fn, ok := sobek.AssertFunction(p.onmessage); ok {
			s.call("MessagePort message", fn, p.obj, ev)
		}
		for _, l := range append([]*messagePortListener(nil), p.listeners...) {
			if l.typ == "message" {
				s.call("MessagePort message", l.fn, p.obj, ev)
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

	newPort := func() *messagePort {
		p := &messagePort{onmessage: sobek.Null()}
		o := vm.NewObject()
		p.obj = o
		o.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("MessagePort"),
			sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		// The second argument (options / transfer list) is ignored.
		_ = o.Set("postMessage", func(c sobek.FunctionCall) sobek.Value {
			peer := p.peer
			if p.closed || peer == nil || peer.closed {
				return sobek.Undefined()
			}
			peer.queue = append(peer.queue, c.Argument(0))
			if peer.started && !peer.closed {
				s.enqueueTaskNamed("messagePort", func() { deliver(peer) })
			}
			return sobek.Undefined()
		})
		_ = o.Set("start", func(sobek.FunctionCall) sobek.Value {
			start(p)
			return sobek.Undefined()
		})
		_ = o.Set("close", func(sobek.FunctionCall) sobek.Value {
			p.closed = true
			p.queue = nil
			return sobek.Undefined()
		})
		o.DefineAccessorProperty("onmessage",
			vm.ToValue(func() sobek.Value { return p.onmessage }),
			vm.ToValue(func(c sobek.FunctionCall) sobek.Value {
				p.onmessage = c.Argument(0)
				// Only a callable handler enables the port message
				// queue: assigning null must not start delivery and
				// drop queued messages before a real handler is set
				// (Sol review, Issue #397).
				if _, ok := sobek.AssertFunction(p.onmessage); ok {
					start(p)
				}
				return sobek.Undefined()
			}), sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		_ = o.Set("addEventListener", func(c sobek.FunctionCall) sobek.Value {
			typ := c.Argument(0).String()
			fn, ok := sobek.AssertFunction(c.Argument(1))
			if !ok {
				return sobek.Undefined()
			}
			for _, l := range p.listeners {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					return sobek.Undefined()
				}
			}
			p.listeners = append(p.listeners, &messagePortListener{typ: typ, val: c.Argument(1), fn: fn})
			if typ == "message" {
				start(p)
			}
			return sobek.Undefined()
		})
		_ = o.Set("removeEventListener", func(c sobek.FunctionCall) sobek.Value {
			typ := c.Argument(0).String()
			for i, l := range p.listeners {
				if l.typ == typ && l.val.StrictEquals(c.Argument(1)) {
					p.listeners = append(p.listeners[:i:i], p.listeners[i+1:]...)
					break
				}
			}
			return sobek.Undefined()
		})
		return p
	}

	ctor := func(c sobek.ConstructorCall) *sobek.Object {
		p1, p2 := newPort(), newPort()
		p1.peer, p2.peer = p2, p1
		o := c.This
		o.DefineDataPropertySymbol(sobek.SymToStringTag, vm.ToValue("MessageChannel"),
			sobek.FLAG_FALSE, sobek.FLAG_FALSE, sobek.FLAG_TRUE)
		_ = o.Set("port1", p1.obj)
		_ = o.Set("port2", p2.obj)
		return nil
	}
	_ = vm.GlobalObject().Set("MessageChannel", ctor)
}
