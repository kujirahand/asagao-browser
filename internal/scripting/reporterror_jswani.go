//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/file"
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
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
	s.reportExceptionAt(s.winNode, v)
}

// reportExceptionAt is reportException with the ErrorEvent fired at
// target: the window node, or a frame window's listener-table key
// (winStandinFor) when the exception belongs to that frame's realm
// (Issue #881).
func (s *jswaniSession) reportExceptionAt(target *dom.Node, v jswani.Value) {
	s.reportExceptionPos(target, v, file.Position{})
}

// reportExceptionPos is reportExceptionAt with the script position the
// ErrorEvent names; the zero Position stands for an unknown one.
func (s *jswaniSession) reportExceptionPos(target *dom.Node, v jswani.Value, pos file.Position) {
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
		"filename": s.vm.ToValue(pos.Filename),
		"lineno":   s.vm.ToValue(pos.Line),
		"colno":    s.vm.ToValue(pos.Column),
		"error":    v,
	})
	s.reportingException = true
	prevented := false
	s.dispatchEventInternal(evObj, st, target, nil, &prevented)
	s.reportingException = false
	if !prevented {
		s.log("error", describeReported(v))
	}
}

// reportExceptionFor reports v to the window of realm home, the
// session the throwing callback belongs to (Issue #881): this window
// for this session (or nil), the frame window's stand-in for a direct
// frame sub-session, and the parent session's reporting (with v
// translated across the bridge) when this session is a frame. Any
// other realm (a sibling, several hops away) is only logged.
func (s *jswaniSession) reportExceptionFor(home *jswaniSession, v jswani.Value) {
	if home == nil || home == s {
		s.reportException(v)
		return
	}
	if fr := s.directFrameOf(home); fr != nil {
		s.reportExceptionAt(s.winStandinFor(fr), v)
		return
	}
	if p := s.frameParent; p != nil && s.bridge != nil {
		// The parent's dispatch runs in the parent's context.
		s.bridge.into(p, func() { p.reportExceptionFor(home, s.bridge.toParentValue(v)) })
		return
	}
	s.log("error", describeReported(v))
}

// directFrameOf returns the frame state of this session whose
// sub-session is home, or nil when home is not a direct frame
// sub-session of this one (Issue #881).
func (s *jswaniSession) directFrameOf(home *jswaniSession) *frameState {
	if home == nil || home.frameParent != s {
		return nil
	}
	s.framesMu.Lock()
	fr := s.frames[home.frameEl]
	s.framesMu.Unlock()
	if fr == nil || fr.sub != home {
		return nil
	}
	return fr
}

// errorInRealm creates a TypeError carrying msg in realm home's
// runtime and returns it as a value of this session's runtime
// (Issue #881): home is this session, a direct frame sub-session or
// this session's frame parent. Any other home falls back to a
// TypeError of this realm.
func (s *jswaniSession) errorInRealm(home *jswaniSession, msg string) jswani.Value {
	if home == nil || home == s {
		return s.vm.NewTypeError(msg).Val()
	}
	if fr := s.directFrameOf(home); fr != nil && home.bridge != nil {
		var hv jswani.Value
		home.bridge.intoSub(func() { hv = home.vm.NewTypeError(msg).Val() })
		return home.bridge.toParentValue(hv)
	}
	if p := s.frameParent; p == home && s.bridge != nil {
		var hv jswani.Value
		s.bridge.into(p, func() { hv = p.vm.NewTypeError(msg).Val() })
		return s.bridge.toSubValue(hv)
	}
	return s.vm.NewTypeError(msg).Val()
}
