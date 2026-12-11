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
	if o, ok := v.(*jswani.Object); ok {
		// Error-like values read better as "Name: message" than as
		// their default string form when both parts are available.
		name, msg := o.Get("name"), o.Get("message")
		if name != nil && msg != nil && !jswani.IsUndefined(name) && !jswani.IsUndefined(msg) {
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
