//go:build asagao_js

package scripting

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/privnet"
)

// maxDynamicScriptBytes caps a dynamically inserted external script.
const maxDynamicScriptBytes = 4 << 20

// maxDynamicScriptDepth bounds chains of inline scripts that insert
// further inline scripts; the job's time limit is the outer bound,
// this keeps the Go stack shallow.
const maxDynamicScriptDepth = 32

// onScriptInserted runs a script element that a script inserted into
// the tree (appendChild). It is the session's scriptHook and runs on
// the event loop, inside the inserting job. Inline scripts execute
// synchronously, as in browsers; external scripts are fetched with
// the session's HTTP client and executed when they arrive. A node
// runs at most once: the parser's scripts are pre-marked at install,
// and every inserted node is marked here before it runs.
func (s *jswaniSession) onScriptInserted(n *dom.Node) {
	// A script in an iframe's own document runs with that frame's
	// window / document (runInFrame); fr is nil for the main document.
	fr := s.ownerFrame(n)
	if s.started[n] {
		return
	}
	// A script already started elsewhere (one a DOMParser document
	// parsed, or a clone of one) never runs (Issue #907).
	if n.ScriptStarted {
		return
	}
	s.started[n] = true
	if t := strings.TrimSpace(n.Attr["type"]); t != "" && !isJavaScriptType(t) {
		return
	}
	src := strings.TrimSpace(n.Attr["src"])
	if src == "" {
		code := textContent(n)
		if strings.TrimSpace(code) == "" {
			return
		}
		if s.scriptDepth >= maxDynamicScriptDepth {
			s.log("warn", "dynamic script: nesting too deep, skipped")
			return
		}
		s.scriptDepth++
		prev := s.curScript
		s.curScript = n
		var err error
		if fr != nil {
			err = s.runInFrame(fr, "dynamic-inline-frame", code)
		} else {
			_, err = s.vm.RunScript("dynamic-inline", code)
		}
		s.curScript = prev
		s.scriptDepth--
		s.logScriptError("dynamic-inline", err)
		return
	}
	target, err := resolveXHRURL(s.resolveBaseURL(), src)
	if err != nil {
		s.log("warn", "dynamic script "+src+": "+err.Error())
		return
	}
	if target.Scheme == "data" {
		// A data: script's body is the URL itself (Issue #907):
		// decode it in place of a fetch and run it through the
		// usual completion path, so load fires as for a fetched
		// script. There is no network access to guard. Like any
		// external script it does not run inside the inserting job:
		// it is a task of its own, which the window load event waits
		// for. Only a parser-blocking script of a streaming parse
		// runs in place, before the markup after it is handled.
		run := func() {
			body, _, _, derr := datauri.DecodeAny(target.String())
			if derr != nil {
				s.log("warn", "dynamic script "+src+": "+derr.Error())
				s.fireScriptEvent(n, "error")
				return
			}
			if len(body) > maxDynamicScriptBytes {
				s.log("warn", "dynamic script "+src+": too large, skipped")
				s.fireScriptEvent(n, "error")
				return
			}
			s.runDynamicBody(n, fr, target.String(), string(body), true)
			s.fireScriptEvent(n, "load")
		}
		if n.ScriptParserBlocking {
			run()
			return
		}
		s.pendingDyn++
		s.enqueueTaskNamed("dynscript", func() {
			defer func() {
				s.pendingDyn--
				s.maybeFireLoad()
			}()
			run()
		})
		return
	}
	// Private Network Access guard (Issue #251): a script element a
	// page inserts is a page-initiated subresource load, so the same
	// guard as fetch applies, including on redirect hops.
	if err := privnet.Check(s.pageURL, target); err != nil {
		s.log("warn", "dynamic script "+src+": "+err.Error())
		return
	}
	client := s.getHTTPClient()
	guarded := *client
	prevRedirect := guarded.CheckRedirect
	guarded.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := privnet.Check(s.pageURL, req.URL); err != nil {
			return err
		}
		if prevRedirect != nil {
			return prevRedirect(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	client = &guarded
	url := target.String()
	s.pendingDyn++
	s.beginNetwork()
	go func() {
		req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, url, nil)
		var body []byte
		status := 0
		if err == nil {
			req.Header.Set("User-Agent", s.ua())
			req.Header.Set("Accept-Language", s.acceptLanguage())
			var resp *http.Response
			resp, err = client.Do(req)
			if err == nil {
				status = resp.StatusCode
				// Read one byte past the cap so an oversize body is
				// rejected instead of executed truncated.
				body, err = io.ReadAll(io.LimitReader(resp.Body, maxDynamicScriptBytes+1))
				resp.Body.Close()
			}
		}
		s.submitNetworkJob(func() {
			s.runJobNamed("dynscript", func() {
				retrying := false
				defer func() {
					if retrying {
						return
					}
					s.pendingDyn--
					s.maybeFireLoad()
				}()
				if err != nil {
					s.log("warn", "dynamic script "+url+": "+err.Error())
					s.fireScriptEvent(n, "error")
					return
				}
				if status < 200 || status > 299 {
					s.log("warn", "dynamic script "+url+": HTTP status "+http.StatusText(status))
					s.fireScriptEvent(n, "error")
					return
				}
				if len(body) > maxDynamicScriptBytes {
					s.log("warn", "dynamic script "+url+": too large, skipped")
					s.fireScriptEvent(n, "error")
					return
				}
				if s.runDynamicBody(n, fr, url, string(body), false) {
					// Issue #835: a browser never stops a classic script
					// mid-run, so a script the watchdog aborted is re-run
					// once from the already-fetched body, in a fresh job
					// with a fresh time budget. A second interruption is
					// final. pendingDyn stays raised and load stays
					// unfired until the retry completes; the queued task
					// keeps the session busy meanwhile.
					//
					// The retry is best-effort, not a rollback: side
					// effects of the partial first run stay in place, so
					// a script that is not safe to run twice, or whose
					// first run already passed top-level let/const/class
					// declarations (the retry then fails at once with a
					// redeclaration error), ends where it does today —
					// load fires and the failure is logged. The retry
					// recovers the common case behind Issue #835: a
					// registration-style script (one mw.loader.impl
					// call) whose first run was slowed past the limit
					// by transient CPU contention.
					retrying = true
					s.enqueueTaskNamed("dynscript", func() {
						defer func() {
							s.pendingDyn--
							s.maybeFireLoad()
						}()
						s.runDynamicBody(n, fr, url, string(body), true)
						s.fireScriptEvent(n, "load")
					})
					return
				}
				// The fetch succeeded, so load fires even when the
				// script threw, as in browsers. Firing inside the job
				// keeps it ahead of the window load event.
				s.fireScriptEvent(n, "load")
			})
		})
	}()
}

// runDynamicBody executes a fetched dynamic script body with
// document.currentScript naming n. It reports whether the run ended in a
// watchdog interruption that the caller should retry; an interruption is
// logged only on the final attempt, other errors are always logged.
func (s *jswaniSession) runDynamicBody(n *dom.Node, fr *frameState, url, body string, final bool) (interrupted bool) {
	// document.currentScript names the element while its code runs
	// (Turbopack chunks self-register with it).
	prev := s.curScript
	s.curScript = n
	var rerr error
	if fr != nil {
		rerr = s.runInFrame(fr, url, body)
	} else {
		_, rerr = s.vm.RunScript(url, body)
	}
	s.curScript = prev
	if _, ok := rerr.(*jswani.InterruptedError); ok && !final {
		return true
	}
	s.logScriptError(url, rerr)
	return false
}

// fireScriptEvent delivers a load or error event to a dynamically
// inserted script element's own handlers (it does not bubble).
func (s *jswaniSession) fireScriptEvent(n *dom.Node, typ string) {
	var ran, prevented bool
	s.fireOpts(typ, n, &ran, &prevented, false)
}

// logScriptError reports a script failure the way run does.
func (s *jswaniSession) logScriptError(name string, err error) {
	if err == nil {
		return
	}
	if _, ok := err.(*jswani.InterruptedError); ok {
		s.log("error", name+": interrupted")
		return
	}
	s.log("error", name+": "+formatJSError(err))
}
