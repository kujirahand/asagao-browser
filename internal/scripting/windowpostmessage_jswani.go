//go:build asagao_js

package scripting

import (
	"strconv"

	"github.com/kujirahand/jswani-go/jswani"
)

// installWindowPostMessage exposes window.postMessage (Issue #453). The
// only reachable target is the window itself: the message is handed over
// as-is (no structured clone), the transfer list is ignored, and
// cross-window / iframe delivery is not supported. Delivery is
// asynchronous, from the microtask queue.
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
		s.microtasks = append(s.microtasks, func(jswani.Value, ...jswani.Value) (jswani.Value, error) {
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
			return jswani.Undefined(), nil
		})
		return jswani.Undefined()
	})
}
