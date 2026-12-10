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

// dispatch runs one CDP method. Callers hold mu. A nil result with a
// nil error is an empty-object success.
func (s *server) dispatch(method string, raw json.RawMessage) (any, []event, *rpcError) {
	switch method {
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
			URL string `json:"url"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		// No second tab is ever created: the one tab navigates.
		var events []event
		if p.URL != "" && p.URL != "about:blank" {
			_, navErr, evs, rerr := s.navigate(p.URL, false)
			if rerr != nil {
				return nil, nil, rerr
			}
			if navErr != nil {
				return nil, nil, newRPCError(codeServerError, "%v", navErr)
			}
			events = evs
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
		loaderID, navErr, events, rerr := s.navigate(p.URL, false)
		if rerr != nil {
			return nil, nil, rerr
		}
		res := map[string]any{"frameId": s.pageID, "loaderId": loaderID}
		if navErr != nil {
			res["errorText"] = navErr.Error()
		}
		return res, events, nil

	case "Page.reload":
		_, navErr, events, rerr := s.navigate("", true)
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
			Expression string `json:"expression"`
		}
		if rerr := decodeParams(raw, &p); rerr != nil {
			return nil, nil, rerr
		}
		res, rerr := s.evaluate(p.Expression)
		return res, nil, rerr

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
	title, pageURL := s.pageState()
	return map[string]any{
		"targetId":        s.pageID,
		"type":            "page",
		"title":           title,
		"url":             pageURL,
		"attached":        true,
		"canAccessOpener": false,
	}
}

// navigate loads rawURL (or reloads the page) and returns the loader
// id, the load error, the events to send, and a protocol error for a
// URL that must not be navigated to at all. Like "gao serve", only
// http(s) URLs are accepted: a remote client must not be able to read
// the server's filesystem by navigating to file: URLs. A load error
// is reported in-band (Page.navigate's errorText), as Chrome does for
// network failures. Callers hold mu.
func (s *server) navigate(rawURL string, reload bool) (loaderID string, navErr error, events []event, rerr *rpcError) {
	d := s.getDriver()
	if !reload {
		if rawURL == "" {
			return "", nil, nil, newRPCError(codeInvalidParams, "Cannot navigate to invalid URL")
		}
		if l := strings.ToLower(rawURL); !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
			return "", nil, nil, newRPCError(codeInvalidParams, "Cannot navigate to invalid URL: only http(s) URLs can be navigated to: %q", rawURL)
		}
	}
	loaderID = randomID()
	if reload {
		navErr = d.Refresh()
	} else {
		navErr = d.Get(rawURL)
	}
	if navErr != nil {
		return loaderID, navErr, nil, nil
	}
	cur := d.CurrentURL()
	frame := map[string]any{
		"id":             s.pageID,
		"loaderId":       loaderID,
		"url":            cur,
		"securityOrigin": originOf(cur),
		"mimeType":       "text/html",
	}
	events = []event{
		{Method: "Page.frameNavigated", Params: map[string]any{"frame": frame, "type": "Navigation"}},
		{Method: "Page.domContentEventFired", Params: map[string]any{"timestamp": timestamp()}},
		{Method: "Page.loadEventFired", Params: map[string]any{"timestamp": timestamp()}},
	}
	return loaderID, nil, events, nil
}

func originOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// evaluate runs a Runtime.evaluate expression. The page API runs
// source as a function body, so the expression is wrapped as
// "return (<expr>)". When that does not parse (a statement such as
// "var a = 1", or "throw ..."), the source is run unwrapped; the
// retry happens only for a SyntaxError, which fails before anything
// runs, so no side effect is ever executed twice. An unwrapped
// statement yields undefined.
func (s *server) evaluate(expr string) (any, *rpcError) {
	d := s.getDriver()
	if d.Tab().Session() == nil {
		return nil, newRPCError(codeServerError, "Cannot evaluate: no page is loaded")
	}
	v, err := d.ExecuteScript("return (" + expr + "\n)")
	if err != nil && strings.Contains(err.Error(), "SyntaxError") {
		v, err = d.ExecuteScript(expr)
	}
	if err != nil {
		if driver.ErrorName(err) == driver.JavascriptError {
			return exceptionResult(err.Error()), nil
		}
		return nil, newRPCError(codeServerError, "%v", err)
	}
	return map[string]any{"result": remoteObject(v)}, nil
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
	id := st.alloc(n)
	out := map[string]any{"nodeId": id, "backendNodeId": id, "parentId": parentID}
	switch {
	case n.Tag == "#comment":
		out["nodeType"] = 8
		out["nodeName"] = "#comment"
		out["nodeValue"] = n.Text
		out["childNodeCount"] = 0
	case n.IsText():
		out["nodeType"] = 3
		out["nodeName"] = "#text"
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
		children := make([]map[string]any, 0, len(n.Children))
		for _, c := range n.Children {
			children = append(children, st.build(c, id))
		}
		out["children"] = children
		out["childNodeCount"] = len(children)
	}
	return out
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
