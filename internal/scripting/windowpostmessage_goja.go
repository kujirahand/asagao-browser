//go:build asagao_js

package scripting

import (
	"strconv"

	"github.com/dop251/goja"
)

// installWindowPostMessage exposes window.postMessage (Issue #453). The
// only reachable target is the window itself: the message is handed over
// as-is (no structured clone), the transfer list is ignored, and
// cross-window / iframe delivery is not supported. Delivery is
// asynchronous, from the microtask queue.
func (s *gojaSession) installWindowPostMessage() {
	vm := s.vm
	global := vm.GlobalObject()
	_ = global.Set("postMessage", func(c goja.FunctionCall) goja.Value {
		data := c.Argument(0)
		targetOrigin := ""
		var ports goja.Value
		opt := c.Argument(1)
		if o, ok := opt.(*goja.Object); ok {
			if v := o.Get("targetOrigin"); v != nil && !goja.IsUndefined(v) {
				targetOrigin = v.String()
			}
			ports = o.Get("ports")
		} else if !goja.IsUndefined(opt) && !goja.IsNull(opt) {
			targetOrigin = opt.String()
		}
		origin := newLocationParts(s.curURL).Origin
		if targetOrigin != "" && targetOrigin != "*" && targetOrigin != "/" && targetOrigin != origin {
			return goja.Undefined()
		}
		var portVals []interface{}
		if arr, ok := ports.(*goja.Object); ok {
			n := int(arr.Get("length").ToInteger())
			for i := 0; i < n; i++ {
				portVals = append(portVals, arr.Get(strconv.Itoa(i)))
			}
		}
		portList := vm.NewArray(portVals...)
		s.microtasks = append(s.microtasks, func(goja.Value, ...goja.Value) (goja.Value, error) {
			ev, st := s.newEvent(nil, "message", false, false, nil, map[string]goja.Value{
				"data":   data,
				"origin": vm.ToValue(origin),
				"source": global,
				"ports":  portList,
			})
			s.dispatchEventInternal(ev, st, s.winNode, nil, nil)
			if fn, ok := goja.AssertFunction(global.Get("onmessage")); ok {
				s.call("window message", fn, global, ev)
			}
			return goja.Undefined(), nil
		})
		return goja.Undefined()
	})
}
