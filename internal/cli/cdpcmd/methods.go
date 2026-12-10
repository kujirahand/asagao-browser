package cdpcmd

import (
	"encoding/json"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/driver"
)

// decodeParams unmarshals a method's params. Absent params are fine:
// dst keeps its zero value.
func decodeParams(raw json.RawMessage, dst any) *rpcError {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return newRPCError(codeInvalidParams, "Invalid parameters: %v", err)
	}
	return nil
}

// dispatch runs one CDP method of the connection cs; sessionID is the
// request's sessionId. Callers hold mu. A nil result with a nil error
// is an empty-object success.
//
// Session routing: there is a single page, so a request on a flatten
// session (registered in cs) dispatches exactly like a browser-level
// one. An unregistered non-empty sessionId is accepted too and merely
// echoed (leniency kept for existing clients); registration only
// matters for event generation.
func (s *server) dispatch(cs *connState, sessionID, method string, raw json.RawMessage) (any, []event, *rpcError) {
	switch method {
	case "Browser.close":
		// Acknowledged but not acted on: the server's lifetime belongs
		// to the "gao cdp" process, and a client must not be able to
		// shut it down (or recreate the tab) from the protocol.
		return nil, nil, nil

	case "Target.getBrowserContexts":
		ids := []string{}
		for id := range s.contexts {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		return map[string]any{"browserContextIds": ids}, nil, nil

	case "Target.createBrowserContext":
		id := randomID()
		s.contexts[id] = struct{}{}
		return map[string]any{"browserContextId": id}, nil, nil

	case "Target.disposeBrowserContext":
		var p struct {
			BrowserContextID string `json:"browserContextId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		delete(s.contexts, p.BrowserContextID)
		return nil, nil, nil

	case "Target.getTargetInfo":
		var p struct {
			TargetID string `json:"targetId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		if p.TargetID != "" && p.TargetID != s.pageID {
			return nil, nil, newRPCError(codeServerError, "No target with given id found")
		}
		return map[string]any{"targetInfo": s.targetInfo()}, nil, nil

	case "Target.setDiscoverTargets":
		var p struct {
			Discover bool `json:"discover"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		cs.discover = p.Discover
		var events []event
		if p.Discover {
			events = []event{{Method: "Target.targetCreated", Params: map[string]any{"targetInfo": s.targetInfo()}}}
		}
		return nil, events, nil

	case "Target.attachToTarget":
		var p struct {
			TargetID string `json:"targetId"`
			Flatten  bool   `json:"flatten"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		if p.TargetID != s.pageID {
			return nil, nil, newRPCError(codeServerError, "No target with given id found")
		}
		if !p.Flatten {
			// Legacy (non-flatten) sessions are not supported.
			return nil, nil, nil
		}
		id, ev := s.attachSession(cs)
		return map[string]any{"sessionId": id}, []event{ev}, nil

	case "Target.detachFromTarget":
		var p struct {
			SessionID string `json:"sessionId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		// Always succeeds, even for a session this connection never
		// attached: unknown sessionIds are accepted everywhere (see
		// above), so detaching one is a harmless no-op.
		delete(cs.sessions, p.SessionID)
		return nil, nil, nil

	case "Target.setAutoAttach":
		var p struct {
			AutoAttach bool `json:"autoAttach"`
			Flatten    bool `json:"flatten"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		var events []event
		// Only the browser level attaches the page. On a page session,
		// auto-attach concerns child targets (workers, frames), of which
		// there are none; attaching the page to itself would make
		// clients that repeat setAutoAttach per session loop forever.
		if p.AutoAttach && p.Flatten && sessionID == "" && !cs.autoAttached {
			_, ev := s.attachSession(cs)
			events = []event{ev}
			cs.autoAttached = true
		}
		cs.autoAttach = p.AutoAttach
		if sessionID == "" {
			cs.autoAttachFlatten = p.AutoAttach && p.Flatten
		}
		return nil, events, nil

	case "Runtime.enable":
		// Special-cased before the generic enable rule: the client
		// needs the default execution context.
		cs.runtimeEnabled = true
		return nil, []event{s.defaultContextEvent()}, nil

	case "Page.getFrameTree":
		_, pageURL := s.pageState()
		return map[string]any{"frameTree": map[string]any{"frame": s.frameObject(s.lastLoaderID, pageURL)}}, nil, nil

	case "Page.createIsolatedWorld":
		var p struct {
			FrameID   string `json:"frameId"`
			WorldName string `json:"worldName"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		s.currentDefaultContextID() // the default context gets its id first
		id := s.allocContextID()
		cs.rememberWorld(p.WorldName, id)
		_, pageURL := s.pageState()
		ev := event{Method: "Runtime.executionContextCreated", Params: map[string]any{"context": map[string]any{
			"id":      id,
			"origin":  originOf(pageURL),
			"name":    p.WorldName,
			"auxData": map[string]any{"isDefault": false, "type": "isolated", "frameId": p.FrameID},
		}}}
		return map[string]any{"executionContextId": id}, []event{ev}, nil

	case "Runtime.runIfWaitingForDebugger":
		return map[string]any{}, nil, nil

	case "Page.addScriptToEvaluateOnNewDocument":
		var p struct {
			WorldName string `json:"worldName"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		if p.WorldName != "" {
			cs.rememberWorld(p.WorldName, 0)
		}
		return map[string]any{"identifier": "asagao-1"}, nil, nil

	case "Page.setLifecycleEventsEnabled", "Page.setBypassCSP", "Page.removeScriptToEvaluateOnNewDocument",
		"Emulation.setDeviceMetricsOverride", "Emulation.setTouchEmulationEnabled", "Emulation.setEmulatedMedia",
		"Emulation.setFocusEmulationEnabled", "Emulation.setVisibleSize",
		"Network.setCacheDisabled", "Network.setBypassServiceWorker", "Security.setIgnoreCertificateErrors",
		"Target.setRemoteLocations", "Browser.setDownloadBehavior", "Log.clear", "Runtime.discardConsoleEntries":
		// Benign setters: clients send them unconditionally while
		// setting a page up, and the headless tab has nothing to switch.
		return nil, nil, nil

	case "Page.getLayoutMetrics":
		layout := map[string]any{"pageX": 0, "pageY": 0, "clientWidth": 800, "clientHeight": 600, "scale": 1, "zoom": 1}
		visual := map[string]any{"offsetX": 0, "offsetY": 0, "pageX": 0, "pageY": 0, "clientWidth": 800, "clientHeight": 600, "scale": 1, "zoom": 1}
		content := map[string]any{"x": 0, "y": 0, "width": 800, "height": 600}
		return map[string]any{
			"layoutViewport": layout, "visualViewport": visual, "contentSize": content,
			"cssLayoutViewport": layout, "cssVisualViewport": visual, "cssContentSize": content,
		}, nil, nil

	case "Browser.getVersion":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"product":         "Asagao/" + s.version,
			"revision":        "",
			"userAgent":       s.userAgent(),
			"jsVersion":       "",
		}, nil, nil

	case "Target.getTargets":
		return map[string]any{"targetInfos": []any{s.targetInfo()}}, nil, nil

	case "Target.createTarget":
		var p struct {
			URL              string `json:"url"`
			BrowserContextID string `json:"browserContextId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		ctxID := p.BrowserContextID
		if ctxID == "" {
			ctxID = s.browserContextID
		} else if _, ok := s.contexts[ctxID]; !ok && ctxID != s.browserContextID {
			return nil, nil, newRPCError(codeServerError, "Failed to find browser context with given id")
		}
		// No second tab is ever created: the one tab navigates. A
		// connection that has no session on it yet is told about the
		// "new" page before the response, as Chrome does with auto-attach
		// (Playwright reads its page registry right after the response).
		var events []event
		attached := false
		for _, t := range cs.sessions {
			if t == s.pageID {
				attached = true
				break
			}
		}
		if !attached {
			if cs.autoAttachFlatten {
				events = append(events, event{Method: "Target.targetCreated", Params: map[string]any{"targetInfo": s.targetInfoFor(ctxID)}, pre: true})
				_, ev := s.attachSessionFor(cs, ctxID)
				ev.pre = true
				events = append(events, ev)
			}
		}
		// about:blank names the new page the client is asking for;
		// the shared tab keeps its current page and no navigation
		// events are emitted (Puppeteer / Playwright create pages
		// this way and then navigate themselves). Page.navigate to
		// about:blank does go to the blank page.
		if p.URL != "" && !strings.EqualFold(p.URL, "about:blank") {
			_, navErr, evs, rerr := s.navigate(cs, sessionID, p.URL, false)
			if rerr != nil {
				return nil, nil, rerr
			}
			if navErr != nil {
				return nil, nil, newRPCError(codeServerError, "%v", navErr)
			}
			events = append(events, evs...)
		}
		return map[string]any{"targetId": s.pageID}, events, nil

	case "Target.activateTarget":
		var p struct {
			TargetID string `json:"targetId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		if p.TargetID != s.pageID {
			return nil, nil, newRPCError(codeServerError, "No target with given id found")
		}
		return nil, nil, nil

	case "Target.closeTarget":
		var p struct {
			TargetID string `json:"targetId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		if p.TargetID != s.pageID {
			return nil, nil, newRPCError(codeServerError, "No target with given id found")
		}
		// The only tab is the session itself; closing it is a no-op
		// that reports success, and it stays usable.
		return map[string]any{"success": true}, nil, nil

	case "Page.navigate":
		var p struct {
			URL string `json:"url"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		loaderID, navErr, events, rerr := s.navigate(cs, sessionID, p.URL, false)
		if rerr != nil {
			return nil, nil, rerr
		}
		res := map[string]any{"frameId": s.pageID, "loaderId": loaderID}
		if navErr != nil {
			res["errorText"] = navErr.Error()
		}
		return res, events, nil

	case "Page.reload":
		_, navErr, events, rerr := s.navigate(cs, sessionID, "", true)
		if rerr != nil {
			return nil, nil, rerr
		}
		if navErr != nil {
			return nil, nil, newRPCError(codeServerError, "%v", navErr)
		}
		return nil, events, nil

	case "Page.captureScreenshot":
		var p struct {
			Format string `json:"format"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		if p.Format != "" && p.Format != "png" {
			return nil, nil, newRPCError(codeInvalidParams, "Unsupported screenshot format %q: only png is supported", p.Format)
		}
		png, err := s.getDriver().TakeScreenshot()
		if err != nil {
			return nil, nil, newRPCError(codeServerError, "%v", err)
		}
		return map[string]any{"data": screenshotData(png)}, nil, nil

	case "Runtime.evaluate":
		var p struct {
			Expression    string `json:"expression"`
			ReturnByValue bool   `json:"returnByValue"`
			AwaitPromise  bool   `json:"awaitPromise"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		res, rerr := s.bridgeEval(p.Expression, p.AwaitPromise, p.ReturnByValue)
		return res, nil, rerr

	case "Runtime.callFunctionOn":
		var p struct {
			FunctionDeclaration string `json:"functionDeclaration"`
			ObjectID            string `json:"objectId"`
			ReturnByValue       bool   `json:"returnByValue"`
			AwaitPromise        bool   `json:"awaitPromise"`
			Arguments           []struct {
				Value               json.RawMessage `json:"value"`
				UnserializableValue string          `json:"unserializableValue"`
				ObjectID            string          `json:"objectId"`
			} `json:"arguments"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		if p.FunctionDeclaration == "" {
			return nil, nil, newRPCError(codeInvalidParams, "functionDeclaration is required")
		}
		var thisDesc any
		if p.ObjectID != "" {
			thisDesc = map[string]any{"objectId": p.ObjectID}
		}
		args := make([]map[string]any, 0, len(p.Arguments))
		for _, a := range p.Arguments {
			switch {
			case a.UnserializableValue != "":
				if !validUnserializable(a.UnserializableValue) {
					return nil, nil, newRPCError(codeInvalidParams, "Invalid unserializableValue: %q", a.UnserializableValue)
				}
				args = append(args, map[string]any{"unserializableValue": a.UnserializableValue})
			case a.ObjectID != "":
				args = append(args, map[string]any{"objectId": a.ObjectID})
			case len(a.Value) > 0:
				var v any
				if err := json.Unmarshal(a.Value, &v); err != nil {
					return nil, nil, newRPCError(codeInvalidParams, "Invalid argument value: %v", err)
				}
				args = append(args, map[string]any{"value": v})
			default:
				// No value at all means undefined, not null.
				args = append(args, map[string]any{})
			}
		}
		res, rerr := s.bridgeCall(p.FunctionDeclaration, thisDesc, args, p.AwaitPromise, p.ReturnByValue)
		return res, nil, rerr

	case "Runtime.releaseObject":
		var p struct {
			ObjectID string `json:"objectId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		s.releaseObject(p.ObjectID)
		return nil, nil, nil

	case "Runtime.releaseObjectGroup":
		return nil, nil, nil

	case "DOM.getDocument":
		res, rerr := s.getDocument()
		return res, nil, rerr

	case "DOM.querySelector", "DOM.querySelectorAll":
		var p struct {
			NodeID   int    `json:"nodeId"`
			Selector string `json:"selector"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		all := method == "DOM.querySelectorAll"
		ids, rerr := s.query(p.NodeID, p.Selector, all)
		if rerr != nil {
			return nil, nil, rerr
		}
		if all {
			if ids == nil {
				ids = []int{}
			}
			return map[string]any{"nodeIds": ids}, nil, nil
		}
		id := 0
		if len(ids) > 0 {
			id = ids[0]
		}
		return map[string]any{"nodeId": id}, nil, nil

	case "DOM.getOuterHTML":
		var p struct {
			NodeID int `json:"nodeId"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		html, rerr := s.outerHTML(p.NodeID)
		if rerr != nil {
			return nil, nil, rerr
		}
		return map[string]any{"outerHTML": html}, nil, nil

	case "DOM.describeNode":
		var p struct {
			NodeID        *int   `json:"nodeId"`
			BackendNodeID *int   `json:"backendNodeId"`
			ObjectID      string `json:"objectId"`
			Depth         *int   `json:"depth"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		// The protocol's default depth is 1 (the node and its
		// children); -1 asks for the entire subtree.
		depth := 1
		if p.Depth != nil {
			depth = *p.Depth
		}
		var nodeID, backendNodeID int
		if p.NodeID != nil {
			nodeID = *p.NodeID
		}
		if p.BackendNodeID != nil {
			backendNodeID = *p.BackendNodeID
		}
		res, rerr := s.describeNode(nodeID, backendNodeID, p.ObjectID, depth)
		return res, nil, rerr

	case "DOM.resolveNode":
		var p struct {
			NodeID        *int   `json:"nodeId"`
			BackendNodeID *int   `json:"backendNodeId"`
			ObjectGroup   string `json:"objectGroup"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		var nodeID, backendNodeID int
		if p.NodeID != nil {
			nodeID = *p.NodeID
		}
		if p.BackendNodeID != nil {
			backendNodeID = *p.BackendNodeID
		}
		res, rerr := s.resolveNode(nodeID, backendNodeID)
		return res, nil, rerr
	}

	// Domain.enable / Domain.disable are accepted for any domain: the
	// server has nothing to switch on, and clients send them
	// unconditionally. Every other unknown method is an error.
	if domain, name, ok := strings.Cut(method, "."); ok && domain != "" && (name == "enable" || name == "disable") {
		return nil, nil, nil
	}
	return nil, nil, newRPCError(codeMethodNotFound, "'%s' wasn't found", method)
}

func (s *server) targetInfo() map[string]any {
	return s.targetInfoFor("")
}

// targetInfoFor builds the TargetInfo of the page in the given browser
// context ("" = the default context). Clients such as Playwright drop
// targets that carry no browserContextId.
func (s *server) targetInfoFor(browserContextID string) map[string]any {
	if browserContextID == "" {
		browserContextID = s.browserContextID
	}
	title, pageURL := s.pageState()
	return map[string]any{
		"targetId":         s.pageID,
		"browserContextId": browserContextID,
		"type":             "page",
		"title":            title,
		"url":              pageURL,
		"attached":         true,
		"canAccessOpener":  false,
	}
}

// navigate loads rawURL (or reloads the page) and returns the loader
// id, the load error, the events to send, and a protocol error for a
// URL that must not be navigated to at all. Like "gao serve", only
// http(s) URLs and about:blank are accepted: a remote client must
// not be able to read the server's filesystem by navigating to
// file: URLs. A load error
// is reported in-band (Page.navigate's errorText), as Chrome does for
// network failures. Callers hold mu.
func (s *server) navigate(cs *connState, sessionID, rawURL string, reload bool) (loaderID string, navErr error, events []event, rerr *rpcError) {
	d := s.getDriver()
	if !reload {
		if rawURL == "" {
			return "", nil, nil, newRPCError(codeInvalidParams, "Cannot navigate to invalid URL")
		}
		if l := strings.ToLower(rawURL); l != "about:blank" && !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
			return "", nil, nil, newRPCError(codeInvalidParams, "Cannot navigate to invalid URL: only http(s) URLs and about:blank can be navigated to: %q", rawURL)
		}
	}
	loaderID = randomID()
	s.lastLoaderID = loaderID
	if reload {
		navErr = d.Refresh()
	} else {
		navErr = d.Get(rawURL)
	}
	if navErr != nil {
		return loaderID, navErr, nil, nil
	}
	cur := d.CurrentURL()
	lifecycle := func(name string) event {
		return event{Method: "Page.lifecycleEvent", Params: map[string]any{
			"frameId": s.pageID, "loaderId": loaderID, "name": name, "timestamp": timestamp(),
		}}
	}
	events = []event{
		{Method: "Page.frameStartedLoading", Params: map[string]any{"frameId": s.pageID}},
		{Method: "Page.frameNavigated", Params: map[string]any{"frame": s.frameObject(loaderID, cur), "type": "Navigation"}},
		lifecycle("init"),
	}
	// The execution context of the old document is gone and a new
	// default one exists. Only clients that can have asked for it
	// (a session request, or Runtime.enable on any session of this
	// connection) get these events. Like Chrome, every document gets
	// fresh context ids.
	if sessionID != "" || cs.runtimeEnabled {
		s.defaultID = s.allocContextID()
		events = append(events, event{Method: "Runtime.executionContextsCleared", Params: map[string]any{}}, s.defaultContextEvent())
		// Chrome recreates the isolated worlds (Puppeteer's utility
		// world) for every new document; clients wait for them.
		for i := range cs.worlds {
			w := &cs.worlds[i]
			if w.id == 0 {
				continue
			}
			w.id = s.allocContextID()
			events = append(events, event{Method: "Runtime.executionContextCreated", Params: map[string]any{"context": map[string]any{
				"id":      w.id,
				"origin":  originOf(cur),
				"name":    w.name,
				"auxData": map[string]any{"isDefault": false, "type": "isolated", "frameId": s.pageID},
			}}})
		}
	}
	events = append(events,
		lifecycle("domContentLoaded"),
		event{Method: "Page.domContentEventFired", Params: map[string]any{"timestamp": timestamp()}},
		lifecycle("load"),
		event{Method: "Page.loadEventFired", Params: map[string]any{"timestamp": timestamp()}},
		lifecycle("networkAlmostIdle"),
		lifecycle("networkIdle"),
		event{Method: "Page.frameStoppedLoading", Params: map[string]any{"frameId": s.pageID}},
	)
	return loaderID, nil, events, nil
}

// frameObject is the CDP Frame of the page for the given loader and
// URL (about:blank when empty). Callers hold mu.
func (s *server) frameObject(loaderID, pageURL string) map[string]any {
	if pageURL == "" {
		pageURL = "about:blank"
	}
	return map[string]any{
		"id":             s.pageID,
		"loaderId":       loaderID,
		"url":            pageURL,
		"securityOrigin": originOf(pageURL),
		"mimeType":       "text/html",
	}
}

// defaultContextEvent announces the page's default execution context
// (a fresh id after every navigation). Callers hold mu.
func (s *server) defaultContextEvent() event {
	id := s.currentDefaultContextID()
	_, pageURL := s.pageState()
	return event{Method: "Runtime.executionContextCreated", Params: map[string]any{"context": map[string]any{
		"id":      id,
		"origin":  originOf(pageURL),
		"name":    "",
		"auxData": map[string]any{"isDefault": true, "type": "default", "frameId": s.pageID},
	}}}
}

// allocContextID hands out the next execution context id (1, 2, ...).
// Callers hold mu.
func (s *server) allocContextID() int {
	s.contextSeq++
	return s.contextSeq
}

// currentDefaultContextID returns the default context's id, allocating
// it on first use. Callers hold mu.
func (s *server) currentDefaultContextID() int {
	if s.defaultID == 0 {
		s.defaultID = s.allocContextID()
	}
	return s.defaultID
}

// attachSession registers a new flatten session for the page on cs and
// returns its id with the Target.attachedToTarget event announcing it.
// Callers hold mu.
func (s *server) attachSession(cs *connState) (string, event) {
	return s.attachSessionFor(cs, "")
}

// attachSessionFor is attachSession with the browser context the
// announced targetInfo belongs to ("" = the default context).
func (s *server) attachSessionFor(cs *connState, browserContextID string) (string, event) {
	id := randomID()
	cs.sessions[id] = s.pageID
	return id, event{Method: "Target.attachedToTarget", Params: map[string]any{
		"sessionId":          id,
		"targetInfo":         s.targetInfoFor(browserContextID),
		"waitingForDebugger": false,
	}}
}

func originOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func exceptionResult(msg string) map[string]any {
	exc := map[string]any{
		"type":        "object",
		"subtype":     "error",
		"className":   "Error",
		"description": msg,
	}
	return map[string]any{
		"result": exc,
		"exceptionDetails": map[string]any{
			"exceptionId":  1,
			"text":         "Uncaught",
			"lineNumber":   0,
			"columnNumber": 0,
			"exception":    exc,
		},
	}
}

// remoteObject converts a script result to a CDP RemoteObject. The
// value is always included, whatever returnByValue says. The page API
// reports both undefined and null as nil, so null shows up as
// undefined.
func remoteObject(v any) map[string]any {
	switch t := v.(type) {
	case nil:
		return map[string]any{"type": "undefined"}
	case bool:
		return map[string]any{"type": "boolean", "value": t}
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			// JSON cannot carry non-finite numbers; CDP spells
			// them as unserializableValue instead.
			return map[string]any{"type": "number", "unserializableValue": strconv.FormatFloat(t, 'g', -1, 64), "description": strconv.FormatFloat(t, 'g', -1, 64)}
		}
		return map[string]any{"type": "number", "value": t, "description": strconv.FormatFloat(t, 'g', -1, 64)}
	case string:
		return map[string]any{"type": "string", "value": t}
	case []any:
		return map[string]any{"type": "object", "subtype": "array", "className": "Array", "value": t,
			"description": "Array(" + strconv.Itoa(len(t)) + ")"}
	case map[string]any:
		return map[string]any{"type": "object", "className": "Object", "value": t, "description": "Object"}
	case *driver.Element:
		tag, _ := t.TagName()
		return map[string]any{"type": "object", "subtype": "node", "className": "HTMLElement", "description": tag}
	}
	return map[string]any{"type": "object", "value": v}
}

// documentNodeID is the nodeId of the synthetic #document node.
const documentNodeID = 1

// domState numbers DOM nodes for the DOM domain. Ids are stable
// within one document generation and restart when the page loads a
// new document, so an id from an old document is "not found".
type domState struct {
	gen    uint64
	next   int
	byID   map[int]*dom.Node
	byNode map[*dom.Node]int
}

// domSync resets the numbering when the tab's document changed.
// Callers hold mu.
func (s *server) domSync() {
	gen := s.getDriver().Tab().Gen()
	if s.dom.byID == nil || s.dom.gen != gen {
		s.dom = domState{gen: gen, next: documentNodeID + 1, byID: map[int]*dom.Node{}, byNode: map[*dom.Node]int{}}
	}
}

func (st *domState) alloc(n *dom.Node) int {
	if id, ok := st.byNode[n]; ok {
		return id
	}
	id := st.next
	st.next++
	st.byID[id] = n
	st.byNode[n] = id
	return id
}

var errNoDocument = newRPCError(codeServerError, "No document: no page is loaded")

func errNoNode() *rpcError {
	return newRPCError(codeServerError, "Could not find node with given id")
}

// build converts n and its subtree to a CDP Node. Called inside a
// session Sync.
func (st *domState) build(n *dom.Node, parentID int) map[string]any {
	return st.buildDepth(n, parentID, -1)
}

// buildDepth is build with a subtree depth limit: a negative depth
// is unlimited, 0 describes the node alone (no "children" key, but
// childNodeCount still reports the real count), and a positive
// depth counts down per level. Called inside a session Sync.
func (st *domState) buildDepth(n *dom.Node, parentID, depth int) map[string]any {
	id := st.alloc(n)
	out := map[string]any{"nodeId": id, "backendNodeId": id}
	if parentID != 0 {
		out["parentId"] = parentID
	}
	switch {
	case n.Tag == "#comment":
		out["nodeType"] = 8
		out["nodeName"] = "#comment"
		out["localName"] = ""
		out["nodeValue"] = n.Text
		out["childNodeCount"] = 0
	case n.IsText():
		out["nodeType"] = 3
		out["nodeName"] = "#text"
		out["localName"] = ""
		out["nodeValue"] = n.Text
		out["childNodeCount"] = 0
	default:
		out["nodeType"] = 1
		out["nodeName"] = strings.ToUpper(n.Tag)
		out["localName"] = n.Tag
		out["nodeValue"] = ""
		names := make([]string, 0, len(n.Attr))
		for name := range n.Attr {
			if name != dom.CanvasBitmapAttr {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		attrs := make([]string, 0, 2*len(names))
		for _, name := range names {
			attrs = append(attrs, name, n.Attr[name])
		}
		out["attributes"] = attrs
		out["childNodeCount"] = len(n.Children)
		if depth != 0 {
			childDepth := -1
			if depth > 0 {
				childDepth = depth - 1
			}
			children := make([]map[string]any, 0, len(n.Children))
			for _, c := range n.Children {
				children = append(children, st.buildDepth(c, id, childDepth))
			}
			out["children"] = children
		}
	}
	return out
}

// nodeIndex returns n's index within its parent's children, or -1.
func nodeIndex(n *dom.Node) int {
	if n == nil || n.Parent == nil {
		return -1
	}
	for i, c := range n.Parent.Children {
		if c == n {
			return i
		}
	}
	return -1
}

// nodePath returns the child indices that lead from root down to n
// (empty when n is root itself). The same indices walk the page's
// DOM from documentElement, whose childNodes mirror the Go tree.
func nodePath(root, n *dom.Node) ([]int, bool) {
	if root == nil || n == nil {
		return nil, false
	}
	path := []int{}
	for n != root {
		i := nodeIndex(n)
		if i < 0 {
			return nil, false
		}
		path = append(path, i)
		n = n.Parent
	}
	slices.Reverse(path)
	return path, true
}

// getDocument returns the whole tree under a synthetic #document node.
func (s *server) getDocument() (any, *rpcError) {
	d := s.getDriver()
	doc := d.Tab().Doc()
	if doc == nil || doc.Body == nil {
		return nil, errNoDocument
	}
	s.domSync()
	var root map[string]any
	d.Tab().Session().Sync(func() {
		root = s.dom.build(dom.RootOf(doc.Body), documentNodeID)
	})
	pageURL := d.CurrentURL()
	return map[string]any{"root": map[string]any{
		"nodeId":         documentNodeID,
		"backendNodeId":  documentNodeID,
		"nodeType":       9,
		"nodeName":       "#document",
		"localName":      "",
		"nodeValue":      "",
		"childNodeCount": 1,
		"children":       []any{root},
		"documentURL":    pageURL,
		"baseURL":        pageURL,
	}}, nil
}

// query finds the descendants of nodeId matching selector, in
// document order; only the first unless all is set. The document
// node searches the whole tree. The selector engine is the one the
// WebDriver locators use.
func (s *server) query(nodeID int, selector string, all bool) ([]int, *rpcError) {
	d := s.getDriver()
	doc := d.Tab().Doc()
	if doc == nil || doc.Body == nil {
		return nil, errNoDocument
	}
	s.domSync()
	if nodeID != documentNodeID && s.dom.byID[nodeID] == nil {
		return nil, errNoNode()
	}
	m, ok := css.CompileSelector(selector)
	if !ok {
		return nil, newRPCError(codeServerError, "DOM Error while querying: unsupported selector %q", selector)
	}
	var ids []int
	d.Tab().Session().Sync(func() {
		var root *dom.Node
		if nodeID == documentNodeID {
			root = dom.RootOf(doc.Body)
		} else {
			root = s.dom.byID[nodeID]
		}
		var walk func(n *dom.Node, self bool) bool
		walk = func(n *dom.Node, self bool) bool {
			if self && !n.IsText() && n.Tag != "#comment" && m.Matches(n) {
				ids = append(ids, s.dom.alloc(n))
				if !all {
					return true
				}
			}
			for _, c := range n.Children {
				if walk(c, true) {
					return true
				}
			}
			return false
		}
		// The document node's only child is the root element, so
		// the root itself is a candidate; an element is not its own
		// descendant.
		walk(root, nodeID == documentNodeID)
	})
	return ids, nil
}

// outerHTML serializes the node with the DOM package's serializer. For
// the document node that is the root element.
func (s *server) outerHTML(nodeID int) (string, *rpcError) {
	d := s.getDriver()
	doc := d.Tab().Doc()
	if doc == nil || doc.Body == nil {
		return "", errNoDocument
	}
	s.domSync()
	var html string
	var found bool
	d.Tab().Session().Sync(func() {
		var n *dom.Node
		if nodeID == documentNodeID {
			n = dom.RootOf(doc.Body)
		} else {
			n = s.dom.byID[nodeID]
		}
		if n == nil {
			return
		}
		found = true
		html = dom.Serialize(n)
	})
	if !found {
		return "", errNoNode()
	}
	return html, nil
}

// describeDocumentNode builds the synthetic #document node for
// DOM.describeNode, honouring the depth limit like buildDepth.
// Called inside a session Sync.
func (s *server) describeDocumentNode(root *dom.Node, pageURL string, depth int) map[string]any {
	out := map[string]any{
		"nodeId":         documentNodeID,
		"backendNodeId":  documentNodeID,
		"nodeType":       9,
		"nodeName":       "#document",
		"localName":      "",
		"nodeValue":      "",
		"childNodeCount": 1,
		"documentURL":    pageURL,
		"baseURL":        pageURL,
	}
	if depth != 0 {
		childDepth := -1
		if depth > 0 {
			childDepth = depth - 1
		}
		out["children"] = []any{s.dom.buildDepth(root, documentNodeID, childDepth)}
	}
	return out
}

// nodePathSource is the page-side function DOM.describeNode uses to
// turn an objectId back into a node: it returns the child indices
// from documentElement down to the object ([-1] for the document
// itself, null when the object is not a node in this document).
const nodePathSource = `function() {
  var n = this;
  if (!n || typeof n.nodeType !== 'number') return null;
  if (n.nodeType === 9) return n === document ? [-1] : null;
  var path = [];
  while (n && n !== n.ownerDocument.documentElement) {
    var p = n.parentNode;
    if (!p) return null;
    path.unshift(Array.prototype.indexOf.call(p.childNodes, n));
    n = p;
  }
  if (!n) return null;
  return path;
}`

// describeNode implements DOM.describeNode. The target is given by
// nodeId, backendNodeId or objectId (in that priority, as in
// Chrome); depth limits the returned subtree like buildDepth.
func (s *server) describeNode(nodeID, backendNodeID int, objectID string, depth int) (any, *rpcError) {
	if nodeID == 0 && backendNodeID == 0 && objectID == "" {
		return nil, newRPCError(codeInvalidParams, "Either nodeId, backendNodeId or objectId must be provided")
	}
	d := s.getDriver()
	if doc := d.Tab().Doc(); doc == nil || doc.Body == nil {
		return nil, errNoDocument
	}

	// An objectId is first resolved to a child-index path in the
	// page (bridge calls execute scripts, so this stays outside the
	// session Sync below).
	var objectPath []int
	startGen := d.Tab().Gen()
	if nodeID == 0 && backendNodeID == 0 {
		v, rerr := s.bridgeCall(nodePathSource, map[string]any{"objectId": objectID}, nil, false, true)
		if rerr != nil {
			return nil, rerr
		}
		m, _ := v.(map[string]any)
		res, _ := m["result"].(map[string]any)
		vals, _ := res["value"].([]any)
		if vals == nil {
			return nil, errNoNode()
		}
		objectPath = make([]int, len(vals))
		for i, fv := range vals {
			f, ok := fv.(float64)
			if !ok || f != float64(int(f)) {
				return nil, errNoNode()
			}
			objectPath[i] = int(f)
		}
	}

	var result any
	var rerr *rpcError
	d.Tab().Session().Sync(func() {
		doc := d.Tab().Doc()
		if doc == nil || doc.Body == nil {
			rerr = errNoDocument
			return
		}
		if nodeID == 0 && backendNodeID == 0 && d.Tab().Gen() != startGen {
			rerr = errNoNode()
			return
		}
		s.domSync()
		root := dom.RootOf(doc.Body)
		pageURL := d.CurrentURL()
		if nodeID == documentNodeID || (nodeID == 0 && backendNodeID == documentNodeID) ||
			(nodeID == 0 && backendNodeID == 0 && len(objectPath) == 1 && objectPath[0] == -1) {
			result = map[string]any{"node": s.describeDocumentNode(root, pageURL, depth)}
			return
		}
		var n *dom.Node
		if nodeID != 0 || backendNodeID != 0 {
			id := nodeID
			if id == 0 {
				id = backendNodeID
			}
			n = s.dom.byID[id]
			if n == nil {
				rerr = errNoNode()
				return
			}
		} else {
			n = root
			for _, idx := range objectPath {
				if idx < 0 || idx >= len(n.Children) {
					rerr = errNoNode()
					return
				}
				n = n.Children[idx]
			}
		}
		parentID := 0
		if n == root {
			parentID = documentNodeID
		} else if n.Parent != nil {
			parentID = s.dom.alloc(n.Parent)
		}
		result = map[string]any{"node": s.dom.buildDepth(n, parentID, depth)}
	})
	if rerr != nil {
		return nil, rerr
	}
	return result, nil
}

// resolveNode implements DOM.resolveNode: it returns the Runtime
// RemoteObject for the node with the given nodeId / backendNodeId
// so clients can call functions on it. The Go node is located in
// the page by its child-index path from documentElement.
func (s *server) resolveNode(nodeID, backendNodeID int) (any, *rpcError) {
	if nodeID == 0 && backendNodeID == 0 {
		return nil, newRPCError(codeInvalidParams, "Either nodeId or backendNodeId must be provided")
	}
	d := s.getDriver()
	if d.Tab().Session() == nil {
		return nil, errNoDocument
	}
	var path []int
	var pathGen uint64
	var rerr *rpcError
	d.Tab().Session().Sync(func() {
		doc := d.Tab().Doc()
		if doc == nil || doc.Body == nil {
			rerr = errNoDocument
			return
		}
		s.domSync()
		pathGen = d.Tab().Gen()
		id := nodeID
		if id == 0 {
			id = backendNodeID
		}
		if id == documentNodeID {
			path = []int{-1}
			return
		}
		n := s.dom.byID[id]
		if n == nil {
			rerr = errNoNode()
			return
		}
		var ok bool
		path, ok = nodePath(dom.RootOf(doc.Body), n)
		if !ok {
			rerr = errNoNode()
		}
	})
	if rerr != nil {
		return nil, rerr
	}
	var expr string
	if len(path) == 1 && path[0] == -1 {
		expr = "(function(){return document;})()"
	} else {
		expr = "(function(){var n=document.documentElement;var p=" + jsonLiteral(path) +
			";for(var i=0;i<p.length;i++){n=n.childNodes[p[i]];if(!n)return null;}return n;})()"
	}
	v, rerr := s.bridgeEval(expr, false, false)
	if rerr != nil {
		return nil, rerr
	}
	if d.Tab().Gen() != pathGen {
		return nil, errNoNode()
	}
	m, _ := v.(map[string]any)
	obj, _ := m["result"].(map[string]any)
	if obj == nil {
		return nil, errNoNode()
	}
	if _, ok := obj["objectId"].(string); !ok {
		return nil, errNoNode()
	}
	return map[string]any{"object": obj}, nil
}
