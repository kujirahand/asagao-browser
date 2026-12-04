//go:build asagao_js

package scripting

import "github.com/dop251/goja"

func (s *gojaSession) setDialogHandler(h DialogHandler) {
	s.cbMu.Lock()
	s.dialogHandler = h
	s.cbMu.Unlock()
}

// showDialog delivers req to the registered handler with the job's
// watchdog paused: the wait for a human answer is not script execution
// time (Issue #308). ok is false when no handler is registered.
func (s *gojaSession) showDialog(req DialogRequest) (text string, ok bool) {
	h := s.dialogHandlerSnapshot()
	if h == nil {
		return "", false
	}
	s.pauseGuard()
	defer s.resumeGuard()
	return h.ShowDialog(req)
}

func (s *gojaSession) installDialogs() {
	global := s.vm.GlobalObject()
	global.Set("alert", func(call goja.FunctionCall) goja.Value {
		message := dialogArgument(call.Arguments, 0)
		if s.dialogHandlerSnapshot() != nil {
			s.showDialog(DialogRequest{Kind: DialogAlert, Message: message})
		} else {
			s.log("log", "alert: "+message)
		}
		return goja.Undefined()
	})
	global.Set("confirm", func(call goja.FunctionCall) goja.Value {
		message := dialogArgument(call.Arguments, 0)
		if s.dialogHandlerSnapshot() != nil {
			_, ok := s.showDialog(DialogRequest{Kind: DialogConfirm, Message: message})
			return s.vm.ToValue(ok)
		}
		s.log("log", "confirm: "+message)
		return s.vm.ToValue(false)
	})
	global.Set("prompt", func(call goja.FunctionCall) goja.Value {
		message := dialogArgument(call.Arguments, 0)
		def := dialogDefaultArgument(call.Arguments, 1)
		if s.dialogHandlerSnapshot() != nil {
			text, ok := s.showDialog(DialogRequest{
				Kind:    DialogPrompt,
				Message: message,
				Default: def,
			})
			if ok {
				return s.vm.ToValue(text)
			}
			return goja.Null()
		}
		s.log("log", "prompt: "+message)
		return goja.Null()
	})
}

func (s *gojaSession) dialogHandlerSnapshot() DialogHandler {
	s.cbMu.Lock()
	h := s.dialogHandler
	s.cbMu.Unlock()
	return h
}

// dialogArgument converts a message argument the way Web IDL converts a
// DOMString: a missing argument is the empty string, but an explicit
// undefined converts to "undefined".
func dialogArgument(args []goja.Value, index int) string {
	if index >= len(args) {
		return ""
	}
	return args[index].String()
}

// dialogDefaultArgument converts prompt's default-value argument: both a
// missing argument and an explicit undefined fall back to "" (the Web IDL
// default for the parameter).
func dialogDefaultArgument(args []goja.Value, index int) string {
	if index >= len(args) || goja.IsUndefined(args[index]) {
		return ""
	}
	return args[index].String()
}
