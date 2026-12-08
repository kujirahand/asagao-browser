//go:build asagao_js

package scripting

import (
	"fmt"

	"github.com/grafana/sobek"
)

// messagePort is the Go-side state of one MessagePort (Issue #397).
type messagePort struct {
	obj       *sobek.Object
	peer      *messagePort
	closed    bool
	started   bool
	scheduled bool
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
// ignored. Messages are delivered from the microtask queue, and only
// once the receiving port is started (start(), an onmessage assignment
// or a "message" listener), matching the browser's port message queue
// enabling rules.
func (s *sobekSession) installMessageChannel() {
	vm := s.vm

	// schedule queues one microtask delivery for p, at most one at a time.
	schedule := func(p *messagePort) {
		if p.scheduled || !p.started || p.closed || len(p.queue) == 0 {
			return
		}
		p.scheduled = true
		s.microtasks = append(s.microtasks, func(sobek.Value, ...sobek.Value) (sobek.Value, error) {
			p.scheduled = false
			// Drain what is queued now; messages posted by handlers are
			// picked up by a fresh microtask.
			pending := p.queue
			p.queue = nil
			for _, data := range pending {
				if p.closed {
					break
				}
				if n := mpDeliveries.Add(1); measureMPEnabled && n%200 == 0 {
					measureMPLog("deliveries=%d %s", n, measureMPCounters())
				}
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
			return sobek.Undefined(), nil
		})
	}
	start := func(p *messagePort) {
		p.started = true
		schedule(p)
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
			if n := mpPosts.Add(1); measureMPEnabled && (n <= 5 || n%2000 == 0) {
				data := c.Argument(0)
				preview := data.String()
				if len(preview) > 60 {
					preview = preview[:60]
				}
				frames := vm.CaptureCallStack(8, nil)
				stack := ""
				for _, f := range frames {
					stack += fmt.Sprintf(" <- %s(%s)", f.FuncName(), f.SrcName())
				}
				typeName := "unknown"
				if et := data.ExportType(); et != nil {
					typeName = et.String()
				}
				measureMPLog("post #%d dataType=%s data=%q stack%s", n, typeName, preview, stack)
			}
			measureMPStart()
			schedule(peer)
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
		mpChannels.Add(1)
		measureMPStart()
		measureMPLog("MessageChannel created: %s", measureMPCounters())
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
