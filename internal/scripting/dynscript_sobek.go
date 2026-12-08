//go:build asagao_js

package scripting

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/grafana/sobek"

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
func (s *sobekSession) onScriptInserted(n *dom.Node) {
	if s.started[n] {
		return
	}
	s.started[n] = true
	if t := strings.TrimSpace(n.Attr["type"]); t != "" && !isJavaScriptType(t) {
		return
	}
	src := strings.TrimSpace(n.Attr["src"])
	measure569Log("dynscript inserted src=%q", src)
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
		_, err := s.vm.RunScript("dynamic-inline", code)
		s.scriptDepth--
		s.logScriptError("dynamic-inline", err)
		if err == nil && measure569FireLoad {
			// MEASURE-569 experiment: browsers fire load on script
			// elements (inline ones included); asagao does not.
			var ran, prevented bool
			s.fire("load", n, &ran, &prevented)
			measure569Log("dynscript FIRELOAD inline ran=%v", ran)
		}
		return
	}
	target, err := resolveXHRURL(s.resolveBaseURL(), src)
	if err != nil {
		s.log("warn", "dynamic script "+src+": "+err.Error())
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
		s.submit(func() {
			s.runJob(func() {
				defer func() {
					s.pendingDyn--
					s.maybeFireLoad()
				}()
				if err != nil {
					s.log("warn", "dynamic script "+url+": "+err.Error())
					return
				}
				if status < 200 || status > 299 {
					s.log("warn", "dynamic script "+url+": HTTP status "+http.StatusText(status))
					return
				}
				if len(body) > maxDynamicScriptBytes {
					s.log("warn", "dynamic script "+url+": too large, skipped")
					return
				}
				_, rerr := s.vm.RunScript(url, string(body))
				s.logScriptError(url, rerr)
				measure569Log("dynscript executed url=%s err=%v", url, rerr)
				if rerr == nil && measure569FireLoad {
					// MEASURE-569 experiment: browsers fire load on
					// the script element once it has executed;
					// asagao does not (Issue #569 candidate (i)).
					var ran, prevented bool
					s.fire("load", n, &ran, &prevented)
					measure569Log("dynscript FIRELOAD url=%s ran=%v", url, ran)
				}
			})
		})
	}()
}

// logScriptError reports a script failure the way run does.
func (s *sobekSession) logScriptError(name string, err error) {
	if err == nil {
		return
	}
	if _, ok := err.(*sobek.InterruptedError); ok {
		s.log("error", name+": interrupted")
		return
	}
	s.log("error", name+": "+formatJSError(err))
}
