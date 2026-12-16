//go:build asagao_js

package scripting

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/privnet"
)

// maxLinkCSSBytes caps how much of a link's stylesheet body is read.
// The body is discarded; reaching the cap does not count as a failure.
const maxLinkCSSBytes = 8 << 20

// isLoadableLink reports whether a link element's rel / as make it a
// stylesheet (not alternate) or a preload of a style, the links whose
// load / error events React's suspensey commit waits for.
func isLoadableLink(attr map[string]string) bool {
	var sheet, alt, preload bool
	for _, tok := range strings.Fields(strings.ToLower(attr["rel"])) {
		switch tok {
		case "stylesheet":
			sheet = true
		case "alternate":
			alt = true
		case "preload":
			preload = true
		}
	}
	if sheet && !alt {
		return true
	}
	if preload {
		as := strings.TrimSpace(attr["as"])
		return as == "" || strings.EqualFold(as, "style")
	}
	return false
}

// onLinkInserted fires load / error on a stylesheet or preload link
// that a script inserted into the tree. It is the session's linkHook
// and runs on the event loop, inside the inserting job. The href is
// fetched (once per URL per session) and the body discarded: the CSS
// is not applied, only the event is delivered, as its own task so
// handlers do not share the inserting job's limits. A node is handled
// once per href; later href changes are not tracked.
func (s *jswaniSession) onLinkInserted(n *dom.Node) {
	if !isLoadableLink(n.Attr) {
		return
	}
	href := strings.TrimSpace(n.Attr["href"])
	if href == "" {
		return
	}
	// A data: URL needs no fetch (resolveXHRURL below only allows
	// http/https): the stylesheet is already here, so load fires.
	if strings.HasPrefix(strings.ToLower(href), "data:") {
		if s.linkNodes[n] == href {
			return
		}
		s.leaveLinkQueue(n)
		s.linkNodes[n] = href
		s.deliverLink(n, "load")
		return
	}
	target, err := resolveXHRURL(s.resolveBaseURL(), href)
	if err != nil {
		if prev, ok := s.linkNodes[n]; ok && prev == "!"+href {
			return
		}
		s.leaveLinkQueue(n)
		s.linkNodes[n] = "!" + href
		s.deliverLink(n, "error")
		return
	}
	url := target.String()
	if s.linkNodes[n] == url {
		return
	}
	s.leaveLinkQueue(n)
	s.linkNodes[n] = url
	if s.linkLoaded[url] {
		s.deliverLink(n, "load")
		return
	}
	if s.linkFailed[url] {
		s.deliverLink(n, "error")
		return
	}
	if waiting, ok := s.linkWaiting[url]; ok {
		s.linkWaiting[url] = append(waiting, n)
		s.pendingLink++
		return
	}
	// Private Network Access guard (Issue #251), as for scripts.
	if err := privnet.Check(s.pageURL, target); err != nil {
		s.log("warn", "dynamic link "+href+": "+err.Error())
		s.linkFailed[url] = true
		s.deliverLink(n, "error")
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
	s.linkWaiting[url] = []*dom.Node{n}
	s.pendingLink++
	// Captured here: the session's settings belong to the event loop.
	ua, acceptLang := s.ua(), s.acceptLanguage()
	// One network count per fetch: nodes that join this in-flight URL
	// later (pendingLink above) do not start another request and do
	// not add a count (Issue #835).
	s.beginNetwork()
	go func() {
		req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, url, nil)
		ok := false
		if err == nil {
			req.Header.Set("User-Agent", ua)
			req.Header.Set("Accept-Language", acceptLang)
			var resp *http.Response
			resp, err = client.Do(req)
			if err == nil {
				ok = resp.StatusCode >= 200 && resp.StatusCode <= 299
				if _, cerr := io.Copy(io.Discard, io.LimitReader(resp.Body, maxLinkCSSBytes+1)); cerr != nil {
					ok = false
					err = cerr
				}
				resp.Body.Close()
			}
		}
		s.submitNetworkJob(func() {
			nodes := s.linkWaiting[url]
			delete(s.linkWaiting, url)
			typ := "error"
			if ok {
				s.linkLoaded[url] = true
				typ = "load"
			} else {
				s.linkFailed[url] = true
				if err != nil {
					s.log("warn", "dynamic link "+url+": "+err.Error())
				} else {
					s.log("warn", "dynamic link "+url+": HTTP error")
				}
			}
			for _, w := range nodes {
				// pendingLink was counted when each node was queued.
				s.pendingLink--
				s.deliverLink(w, typ)
			}
		})
	}()
}

// leaveLinkQueue removes n from the wait queue of the in-flight URL it
// last reserved, if any, so a node whose href changed does not receive
// the old URL's event. data: and "!" (error) reservations are not
// queued (their task is already scheduled) and are left alone. The
// fetch itself continues even if the queue empties.
func (s *jswaniSession) leaveLinkQueue(n *dom.Node) {
	prev, ok := s.linkNodes[n]
	if !ok {
		return
	}
	waiting, ok := s.linkWaiting[prev]
	if !ok {
		return
	}
	for i, w := range waiting {
		if w == n {
			s.linkWaiting[prev] = append(waiting[:i:i], waiting[i+1:]...)
			s.pendingLink--
			return
		}
	}
}

// deliverLink queues the load / error event for n as a task of its own
// and holds the window load event back until it is delivered.
func (s *jswaniSession) deliverLink(n *dom.Node, typ string) {
	s.pendingLink++
	s.enqueueTask(func() {
		s.pendingLink--
		var ran, prevented bool
		s.fireOpts(typ, n, &ran, &prevented, false)
		s.maybeFireLoad()
	})
}
