package cdpcmd

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kujirahand/asagao-browser/internal/driver"
)

// protocolVersion is the CDP version reported by /json/version and
// Browser.getVersion (the last stable release, "1.3").
const protocolVersion = "1.3"

// maxMessageSize caps one WebSocket message. CDP messages are small
// (the largest is a Runtime.evaluate expression), so a few MiB is
// generous; the cap keeps a client from exhausting memory.
const maxMessageSize = 4 << 20

// Error codes of the JSON-RPC style CDP error object.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeServerError    = -32000
)

// rpcError is the "error" object of a CDP response.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func newRPCError(code int, format string, args ...any) *rpcError {
	return &rpcError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// request is one client message: {"id":1,"method":"X.y","params":{}}.
// SessionID is echoed back. There is only one page, so it selects
// nothing: a request on a flatten session dispatches exactly like a
// browser-level one (see connState).
type request struct {
	ID        json.RawMessage `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	SessionID string          `json:"sessionId"`
}

// response is the reply to one request.
type response struct {
	ID        json.RawMessage `json:"id,omitempty"`
	Result    any             `json:"result,omitempty"`
	Error     *rpcError       `json:"error,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
}

// event is a server-initiated message: it has no id.
type event struct {
	Method    string `json:"method"`
	Params    any    `json:"params"`
	SessionID string `json:"sessionId,omitempty"`

	// pre marks an event that must be sent before the response to the
	// request that caused it. Not part of the JSON.
	pre bool
}

// server is the DevTools HTTP / WebSocket handler. There is one tab,
// created on first use; every command is serialized through mu
// because the driver's blocking calls must not interleave.
type server struct {
	token     string
	bindHost  string // configured bind host, allowed as Host hostname
	port      string // actual listen port, required in the Host header when present
	version   string
	pageID    string
	browserID string

	browserContextID string              // the default browser context
	contexts         map[string]struct{} // contexts issued by Target.createBrowserContext; guarded by mu

	mu      sync.Mutex
	factory func() *driver.Driver
	drv     *driver.Driver
	dom     domState

	bridgeGen    uint64 // document generation the page-side object bridge was installed for
	bridgeReady  bool
	bridgePrefix string // random token of the current bridge install, part of every objectId
	closed       bool   // set by close: no new driver is created afterwards
	ws           wsRegistry

	// defaultConn backs handleMessage, which has no connection of its
	// own (used by tests); serveWS creates a fresh connState per
	// WebSocket connection. Guarded by mu.
	defaultConn  *connState
	lastLoaderID string // loader id of the last navigation, "" before the first
	contextSeq   int    // last execution context id handed out (default and isolated share it)
	defaultID    int    // id of the current default execution context (0 = not yet allocated)
}

// connState is the per-WebSocket-connection state: the flatten
// sessions attached over the connection and what the client switched
// on. Guarded by server.mu.
type connState struct {
	sessions          map[string]string // sessionId -> targetId
	discover          bool              // Target.setDiscoverTargets
	autoAttach        bool              // Target.setAutoAttach
	autoAttachFlatten bool              // browser-level Target.setAutoAttach with autoAttach and flatten both true
	autoAttached      bool              // setAutoAttach already emitted its attachedToTarget on this connection
	runtimeEnabled    bool              // Runtime.enable seen on any session of this connection
	worlds            []isolatedWorld   // isolated worlds the client asked for, recreated (with fresh ids) on every navigation
}

// isolatedWorld is a named isolated execution context. id 0 means the
// world was announced (addScriptToEvaluateOnNewDocument) but not yet
// created by Page.createIsolatedWorld.
type isolatedWorld struct {
	id   int
	name string
}

// rememberWorld records the world name; a non-zero id replaces the id of
// an existing entry, while id 0 never overwrites one.
func (cs *connState) rememberWorld(name string, id int) {
	for i := range cs.worlds {
		if cs.worlds[i].name == name {
			if id != 0 {
				cs.worlds[i].id = id
			}
			return
		}
	}
	cs.worlds = append(cs.worlds, isolatedWorld{id: id, name: name})
}

func newConnState() *connState {
	return &connState{sessions: map[string]string{}}
}

// newServer builds the handler. factory creates the driver (and
// tab) the first time a client needs it.
func newServer(token, bindHost, port, version string, factory func() *driver.Driver) *server {
	return &server{
		token: token, bindHost: bindHost, port: port, version: version,
		pageID: randomID(), browserID: randomID(), factory: factory,
		defaultConn:      newConnState(),
		browserContextID: randomID(),
		contexts:         map[string]struct{}{},
	}
}

// close shuts the server down: it refuses new commands, closes
// every live WebSocket connection (http.Server.Shutdown does not
// touch hijacked connections, so without this a connected client
// could keep driving — and even recreate — the tab after shutdown)
// and quits the tab, if one was created.
func (s *server) close() {
	s.mu.Lock()
	s.closed = true
	drv := s.drv
	s.drv = nil
	s.mu.Unlock()
	s.ws.closeAll()
	if drv != nil {
		drv.Quit()
	}
}

// getDriver returns the one driver, creating it on first use. Callers
// hold mu.
func (s *server) getDriver() *driver.Driver {
	if s.drv == nil {
		s.drv = s.factory()
	}
	return s.drv
}

func (s *server) userAgent() string {
	return "Mozilla/5.0 (compatible; Asagao/" + s.version + ")"
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// No CORS headers are ever emitted; a request that carries an
	// Origin header is a browser request and is refused outright.
	if r.Header.Get("Origin") != "" {
		writeHTTPError(w, http.StatusForbidden, "requests with an Origin header are refused")
		return
	}
	if !s.allowedHost(r.Host) {
		writeHTTPError(w, http.StatusForbidden, fmt.Sprintf("Host header %q is not accepted", r.Host))
		return
	}
	path, ok := s.authenticate(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="asagao-cdp"`)
		writeHTTPError(w, http.StatusUnauthorized, "a valid access token is required")
		return
	}
	s.route(w, r, path)
}

// allowedHost is the DNS-rebinding guard: the Host header's
// hostname must be a loopback name or the configured bind host, and
// its port, when present, must be the listen port.
func (s *server) allowedHost(host string) bool {
	name := host
	if h, p, err := net.SplitHostPort(host); err == nil {
		name = h
		if p != s.port {
			return false
		}
	}
	name = strings.Trim(strings.ToLower(name), "[]")
	switch name {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return name == strings.Trim(strings.ToLower(s.bindHost), "[]")
}

// authenticate checks the access token, in one of three forms:
//
//   - "Authorization: Bearer <token>" header;
//   - a "/cdp/<token>" path prefix, for clients that cannot set
//     headers (Puppeteer's browserURL: http://host:port/cdp/<token>);
//   - a "?token=<token>" query on a /devtools/ WebSocket path, because
//     browser-side WebSocket clients cannot set headers either. The
//     webSocketDebuggerUrl values this server hands out carry it.
//
// It returns the path to route: the request path, with the prefix
// stripped in the second form.
func (s *server) authenticate(r *http.Request) (string, bool) {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		if secureEqual(strings.TrimPrefix(auth, "Bearer "), s.token) {
			return r.URL.Path, true
		}
		return "", false
	}
	const prefix = "/cdp/"
	if strings.HasPrefix(r.URL.Path, prefix) {
		rest := strings.TrimPrefix(r.URL.Path, prefix)
		token, tail, _ := strings.Cut(rest, "/")
		if !secureEqual(token, s.token) {
			return "", false
		}
		return "/" + tail, true
	}
	if strings.HasPrefix(r.URL.Path, "/devtools/") {
		if secureEqual(r.URL.Query().Get("token"), s.token) {
			return r.URL.Path, true
		}
	}
	return "", false
}

func secureEqual(a, b string) bool {
	ha, hb := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func (s *server) route(w http.ResponseWriter, r *http.Request, path string) {
	parts := splitPath(path)
	// /json/new is the one endpoint that also accepts PUT (Chrome
	// requires PUT there; GET is accepted too, as many clients use it).
	isJSONNew := len(parts) == 2 && parts[0] == "json" && parts[1] == "new"
	if r.Method != http.MethodGet && !(r.Method == http.MethodPut && isJSONNew) {
		writeHTTPError(w, http.StatusNotFound, fmt.Sprintf("unknown command: %s %s", r.Method, path))
		return
	}
	switch {
	case isJSONNew:
		s.jsonNew(w, r)
		return
	case len(parts) == 2 && parts[0] == "json" && parts[1] == "version":
		s.jsonVersion(w, r)
		return
	case len(parts) == 1 && parts[0] == "json",
		len(parts) == 2 && parts[0] == "json" && parts[1] == "list":
		s.jsonList(w, r)
		return
	case len(parts) == 3 && parts[0] == "json" && parts[1] == "activate":
		s.jsonActivate(w, parts[2])
		return
	case len(parts) == 3 && parts[0] == "json" && parts[1] == "close":
		s.jsonClose(w, parts[2])
		return
	case len(parts) == 3 && parts[0] == "devtools" && parts[1] == "page" && parts[2] == s.pageID,
		len(parts) == 3 && parts[0] == "devtools" && parts[1] == "browser" && parts[2] == s.browserID:
		s.serveWS(w, r)
		return
	}
	writeHTTPError(w, http.StatusNotFound, fmt.Sprintf("unknown command: %s %s", r.Method, path))
}

// wsURL builds a webSocketDebuggerUrl for the Host the client used,
// with the access token as a query for WebSocket clients that cannot
// set headers.
func (s *server) wsURL(host, kind, id string) string {
	return "ws://" + host + "/devtools/" + kind + "/" + id + "?token=" + url.QueryEscape(s.token)
}

func (s *server) jsonVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"Browser":              "Asagao/" + s.version,
		"Protocol-Version":     protocolVersion,
		"User-Agent":           s.userAgent(),
		"V8-Version":           "",
		"WebKit-Version":       "",
		"webSocketDebuggerUrl": s.wsURL(r.Host, "browser", s.browserID),
	})
}

func (s *server) jsonList(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, []map[string]any{s.targetEntry(r.Host)})
}

// targetEntry is the /json/list entry for the one page target.
func (s *server) targetEntry(host string) map[string]any {
	s.mu.Lock()
	title, pageURL := s.pageState()
	s.mu.Unlock()
	return map[string]any{
		"description":          "",
		"devtoolsFrontendUrl":  "",
		"id":                   s.pageID,
		"title":                title,
		"type":                 "page",
		"url":                  pageURL,
		"webSocketDebuggerUrl": s.wsURL(host, "page", s.pageID),
	}
}

// jsonNew handles /json/new: with a ?url= it navigates the one tab
// (Target.createTarget does the same over the protocol) and answers
// the target entry; without one it just answers the entry.
func (s *server) jsonNew(w http.ResponseWriter, r *http.Request) {
	rawURL := r.URL.Query().Get("url")
	if rawURL != "" {
		s.mu.Lock()
		_, navErr, _, rerr := s.navigate(s.defaultConn, "", rawURL, false)
		s.mu.Unlock()
		if rerr != nil {
			writeHTTPError(w, http.StatusBadRequest, rerr.Message)
			return
		}
		if navErr != nil {
			writeHTTPError(w, http.StatusInternalServerError, fmt.Sprintf("navigation failed: %v", navErr))
			return
		}
	}
	writeJSON(w, s.targetEntry(r.Host))
}

// jsonActivate handles /json/activate/<id>. The one tab is always
// the active one, so a known id only needs the acknowledgement.
func (s *server) jsonActivate(w http.ResponseWriter, id string) {
	if id != s.pageID {
		writeHTTPError(w, http.StatusNotFound, fmt.Sprintf("No such target id: %s", id))
		return
	}
	writeText(w, "Target activated")
}

// jsonClose handles /json/close/<id>: the tab is shut down and the
// document state reset, so the target is back to about:blank and
// the next command recreates the tab. The server keeps running.
func (s *server) jsonClose(w http.ResponseWriter, id string) {
	s.mu.Lock()
	if id != s.pageID {
		s.mu.Unlock()
		writeHTTPError(w, http.StatusNotFound, fmt.Sprintf("No such target id: %s", id))
		return
	}
	s.closePageLocked()
	s.mu.Unlock()
	writeText(w, "Target closed")
}

// closePageLocked quits the tab and resets the per-document state.
// The server itself stays up (unlike close). Callers hold mu.
func (s *server) closePageLocked() {
	if s.drv != nil {
		s.drv.Quit()
		s.drv = nil
	}
	s.dom = domState{}
	s.lastLoaderID = ""
	s.defaultID = 0
	s.bridgeGen = 0
	s.bridgeReady = false
	s.bridgePrefix = ""
}

func writeText(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(text))
}

// pageState returns the title and URL of the tab; a tab that has
// loaded nothing is reported as about:blank. Callers hold mu.
func (s *server) pageState() (title, pageURL string) {
	d := s.getDriver()
	if d.Tab().Doc() == nil {
		return "", "about:blank"
	}
	pageURL = d.CurrentURL()
	if pageURL == "" {
		pageURL = "about:blank"
	}
	return d.Title(), pageURL
}

// handleMessage is handleConnMessage on the server-level default
// connection state.
func (s *server) handleMessage(data []byte) (response, []event) {
	return s.handleConnMessage(s.defaultConn, data)
}

// handleConnMessage parses one client message of the connection cs,
// runs it and returns the response plus the events to send after it.
func (s *server) handleConnMessage(cs *connState, data []byte) (response, []event) {
	var req request
	if err := json.Unmarshal(data, &req); err != nil {
		return response{Error: newRPCError(codeParse, "Message must be a valid JSON object")}, nil
	}
	if len(req.ID) == 0 || req.Method == "" {
		return response{ID: validID(req.ID), Error: newRPCError(codeInvalidRequest, "Message must have an 'id' and a 'method'"), SessionID: req.SessionID}, nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return response{ID: req.ID, Error: newRPCError(codeServerError, "the CDP server is shutting down"), SessionID: req.SessionID}, nil
	}
	result, events, rerr := s.dispatch(cs, req.SessionID, req.Method, req.Params)
	s.mu.Unlock()
	for i := range events {
		events[i].SessionID = req.SessionID
	}
	if rerr != nil {
		return response{ID: req.ID, Error: rerr, SessionID: req.SessionID}, nil
	}
	if result == nil {
		result = map[string]any{}
	}
	return response{ID: req.ID, Result: result, SessionID: req.SessionID}, events
}

func validID(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return nil
	}
	return id
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

func splitPath(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func writeHTTPError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// timestamp is the CDP "MonotonicTime / TimeSinceEpoch" form: seconds
// as a float.
// procStart anchors timestamp(): CDP timestamps are MonotonicTime
// (seconds since an arbitrary origin), so a wall clock must not be
// used — a clock correction could move it backwards.
var procStart = time.Now()

func timestamp() float64 {
	return time.Since(procStart).Seconds()
}

// screenshotData encodes PNG bytes for Page.captureScreenshot.
func screenshotData(png []byte) string {
	return base64.StdEncoding.EncodeToString(png)
}
