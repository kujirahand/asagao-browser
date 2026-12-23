//go:build asagao_js

package scripting

import (
	"strconv"

	"github.com/kujirahand/jswani-go/jswani"
)

// adoptParentWindow points a frame sub-session's window.parent (and
// window.top, the parent being the top window here) at a proxy for
// the parent session's window, so a framed document can postMessage
// to its parent (Issue #866). The proxy is the cross-session
// bridge's (framebridge_jswani.go, Issue #881): other properties of
// the parent window are read and written across sessions too. When
// the parent has no frame state running this session, only the
// postMessage proxy is installed.
func (s *jswaniSession) adoptParentWindow(parent *jswaniSession, sourceWin jswani.Value) {
	if s.bridge == nil {
		var fr *frameState
		parent.framesMu.Lock()
		if f := parent.frames[s.frameEl]; f != nil && f.sub == s {
			fr = f
		}
		parent.framesMu.Unlock()
		if fr == nil {
			s.adoptParentPostMessage(parent, sourceWin)
			return
		}
		s.bridge = newFrameBridge(parent, s, fr)
	}
	proxy := s.bridge.ensureParentProxy(sourceWin)
	g := s.vm.GlobalObject()
	_ = g.Set("parent", proxy)
	_ = g.Set("top", proxy)
}

// adoptParentPostMessage is the fallback of adoptParentWindow: the
// parent proxy carries postMessage only (Issue #866). The payload is
// exported to plain Go values and re-imported into the parent
// runtime, which is a structured clone for the JSON-shaped data
// cross-window messages carry in practice.
func (s *jswaniSession) adoptParentPostMessage(parent *jswaniSession, sourceWin jswani.Value) {
	proxy := s.vm.NewObject()
	_ = proxy.Set("postMessage", s.parentPostMessage(parent, sourceWin))
	g := s.vm.GlobalObject()
	_ = g.Set("parent", proxy)
	_ = g.Set("top", proxy)
}

// parentPostMessage returns the postMessage function of a frame
// sub-session's parent proxy: it delivers the message to parent, with
// sourceWin (the frame's contentWindow in parent) as its source.
func (s *jswaniSession) parentPostMessage(parent *jswaniSession, sourceWin jswani.Value) jswani.Value {
	return s.vm.ToValue(func(c jswani.FunctionCall) jswani.Value {
		data := c.Argument(0).Export()
		targetOrigin := ""
		if v := c.Argument(1); !jswani.IsUndefined(v) && !jswani.IsNull(v) {
			targetOrigin = v.String()
			if o, ok := v.AsObject(); ok {
				if tv := o.Get("targetOrigin"); !tv.IsZero() && !jswani.IsUndefined(tv) {
					targetOrigin = tv.String()
				}
			}
		}
		parent.deliverFrameMessage(data, targetOrigin, s, sourceWin)
		return jswani.Undefined()
	})
}

// deliverFrameMessage queues a message event on this session for a
// postMessage sent by a framed document's session (see
// adoptParentWindow). The event's source is the frame's
// contentWindow in this session.
func (s *jswaniSession) deliverFrameMessage(data interface{}, targetOrigin string, from *jswaniSession, sourceWin jswani.Value) {
	origin := newLocationParts(from.curURL).Origin
	if targetOrigin != "" && targetOrigin != "*" && targetOrigin != "/" &&
		targetOrigin != newLocationParts(s.curURL).Origin {
		return
	}
	vm := s.vm
	s.enqueueTaskNamed("windowMessage", func() {
		ev, st := s.newEvent(nil, "message", false, false, nil, map[string]jswani.Value{
			"data":   vm.ToValue(data),
			"origin": vm.ToValue(origin),
			"source": sourceWin,
			"ports":  vm.NewArray().Val(),
		})
		s.dispatchEventInternal(ev, st, s.winNode, nil, nil)
		if fn, ok := jswani.AssertFunction(vm.GlobalObject().Get("onmessage")); ok {
			s.call("window message", fn, vm.GlobalObject().Val(), ev.Val())
		}
	})
}

// installWindowPostMessage exposes window.postMessage (Issue #453). The
// only reachable target is the window itself: the message is handed over
// as-is (no structured clone), the transfer list is ignored, and
// cross-window / iframe delivery is not supported. Delivery is
// asynchronous, as a task (not a microtask) per the HTML spec (Issue #810).
func (s *jswaniSession) installWindowPostMessage() {
	vm := s.vm
	global := vm.GlobalObject()
	_ = global.Set("postMessage", func(c jswani.FunctionCall) jswani.Value {
		data := c.Argument(0)
		targetOrigin := ""
		var ports jswani.Value
		opt := c.Argument(1)
		if o, ok := opt.AsObject(); ok {
			if v := o.Get("targetOrigin"); !v.IsZero() && !jswani.IsUndefined(v) {
				targetOrigin = v.String()
			}
			ports = o.Get("ports")
		} else if !jswani.IsUndefined(opt) && !jswani.IsNull(opt) {
			targetOrigin = opt.String()
		}
		origin := newLocationParts(s.curURL).Origin
		if targetOrigin != "" && targetOrigin != "*" && targetOrigin != "/" && targetOrigin != origin {
			return jswani.Undefined()
		}
		var portVals []interface{}
		if arr, ok := ports.AsObject(); ok {
			n := int(arr.Get("length").ToInteger())
			for i := 0; i < n; i++ {
				portVals = append(portVals, arr.Get(strconv.Itoa(i)))
			}
		}
		portList := vm.NewArray(portVals...)
		s.enqueueTaskNamed("windowMessage", func() {
			ev, st := s.newEvent(nil, "message", false, false, nil, map[string]jswani.Value{
				"data":   data,
				"origin": vm.ToValue(origin),
				"source": global.Val(),
				"ports":  portList.Val(),
			})
			s.dispatchEventInternal(ev, st, s.winNode, nil, nil)
			if fn, ok := jswani.AssertFunction(global.Get("onmessage")); ok {
				s.call("window message", fn, global.Val(), ev.Val())
			}
		})
		return jswani.Undefined()
	})
}
