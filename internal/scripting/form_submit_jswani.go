//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

type pendingSubmission struct {
	form, submitter *dom.Node
}

func (s *jswaniSession) setOnSubmitForm(f func(form, submitter *dom.Node)) {
	s.cbMu.Lock()
	s.onSubmitForm = f
	var p *pendingSubmission
	if f != nil {
		p, s.pendingSubmit = s.pendingSubmit, nil
	}
	s.cbMu.Unlock()
	if p != nil {
		f(p.form, p.submitter)
	}
}

// requestSubmitForm hands a script's form submission to the host, or
// remembers it (the last one wins) until the host registers a handler.
func (s *jswaniSession) requestSubmitForm(f, submitter *dom.Node) {
	s.cbMu.Lock()
	h := s.onSubmitForm
	if h == nil {
		s.pendingSubmit = &pendingSubmission{form: f, submitter: submitter}
	}
	s.cbMu.Unlock()
	if h != nil {
		h(f, submitter)
	}
}

// addFormSubmitMethods gives a form element submit() and
// requestSubmit(). submit() dispatches no submit event; requestSubmit()
// dispatches it first and submits unless a handler cancels it.
// Constraint validation is not implemented.
func (s *jswaniSession) addFormSubmitMethods(o *jswani.Object, n *dom.Node) {
	if n.Tag != "form" {
		return
	}
	o.Set("submit", func(call jswani.FunctionCall) jswani.Value {
		s.requestSubmitForm(n, nil)
		return jswani.Undefined()
	})
	o.Set("requestSubmit", func(call jswani.FunctionCall) jswani.Value {
		var submitter *dom.Node
		if a := call.Argument(0); !jswani.IsUndefined(a) && !jswani.IsNull(a) {
			submitter = s.b.nodeOf(a)
			if submitter == nil {
				panic(s.vm.NewTypeError("Failed to execute 'requestSubmit' on 'HTMLFormElement': parameter 1 is not of type 'HTMLElement'."))
			}
			if !form.IsSubmitButton(submitter) {
				panic(s.vm.NewTypeError("Failed to execute 'requestSubmit' on 'HTMLFormElement': The specified element is not a submit button."))
			}
			if form.Owner(s.doc, submitter) != n {
				panic(s.domException("NotFoundError", "Failed to execute 'requestSubmit' on 'HTMLFormElement': The specified element is not owned by this form element."))
			}
		}
		// A submit handler calling requestSubmit() again would recurse
		// forever; the nested call is ignored.
		if s.inRequestSubmit {
			return jswani.Undefined()
		}
		s.inRequestSubmit = true
		prevented := func() bool {
			defer func() { s.inRequestSubmit = false }()
			return s.dispatchSubmit(n)
		}()
		if prevented {
			return jswani.Undefined()
		}
		s.requestSubmitForm(n, submitter)
		return jswani.Undefined()
	})
}
