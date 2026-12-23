//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"
)

// installReportError installs the global reportError() function
// (Issue #551). Per the HTML spec it reports an exception to the
// global object: an "error" event is fired and, when not canceled,
// the error is reported to the console. Asagao's minimal version
// performs the reporting half: the value is written to the session
// log as an error, like an uncaught exception. It never throws.
// describeReported formats a reported value for the log. A hostile
// value (throwing toString or name/message getters) must not make
// reportError itself throw, so any panic during formatting falls
// back to a fixed placeholder.
func describeReported(v jswani.Value) (text string) {
	text = "undefined"
	defer func() {
		if recover() != nil {
			text = "[error value could not be serialized]"
		}
	}()
	if jswani.IsUndefined(v) {
		return text
	}
	text = v.String()
	if o, ok := v.AsObject(); ok {
		// Error-like values read better as "Name: message" than as
		// their default string form when both parts are available.
		name, msg := o.Get("name"), o.Get("message")
		if !name.IsZero() && !msg.IsZero() && !jswani.IsUndefined(name) && !jswani.IsUndefined(msg) {
			text = name.String() + ": " + msg.String()
		}
	}
	return text
}

func (s *jswaniSession) installReportError() {
	vm := s.vm
	_ = vm.Set("reportError", func(call jswani.FunctionCall) jswani.Value {
		s.log("error", describeReported(call.Argument(0)))
		return jswani.Undefined()
	})
}

// reportException performs the HTML "report an exception" step
// for a value thrown by an event listener: an ErrorEvent is
// fired at the window, so window.onerror and window "error"
// listeners observe it; when the event is not canceled, the
// value is also written to the session log, standing in for the
// console report. Reporting is not re-entrant: an exception
// raised while an error event is being dispatched (for example
// by an error listener) is only logged, so error reporting
// cannot recurse.
func (s *jswaniSession) reportException(v jswani.Value) {
	if s.reportingException || s.evProtos == nil || s.evProtos.error == nil {
		s.log("error", describeReported(v))
		return
	}
	msg := ""
	if o, ok := v.AsObject(); ok {
		_ = s.vm.Try(func() {
			if mv := o.Get("message"); !mv.IsZero() && !jswani.IsUndefined(mv) && !jswani.IsNull(mv) {
				msg = mv.String()
			}
		})
	}
	if msg == "" {
		msg = describeReported(v)
	}
	evObj, st := s.newEvent(nil, "error", false, true, s.evProtos.error, map[string]jswani.Value{
		"message":  s.vm.ToValue(msg),
		"filename": s.vm.ToValue(""),
		"lineno":   s.vm.ToValue(0),
		"colno":    s.vm.ToValue(0),
		"error":    v,
	})
	s.reportingException = true
	prevented := false
	s.dispatchEventInternal(evObj, st, s.winNode, nil, &prevented)
	s.reportingException = false
	if !prevented {
		s.log("error", describeReported(v))
	}
}
