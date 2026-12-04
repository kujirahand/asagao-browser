package servecmd

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kujirahand/asagao-browser/internal/driver"
)

// elementKey is the W3C WebDriver element identifier key.
const elementKey = "element-6066-11e4-a52e-4f735466cecf"

// maxRequestBodySize caps the JSON body of one request. WebDriver
// command bodies are small (the largest is a sendKeys text), so a
// few MiB is generous; the cap keeps a client — above all a remote
// one admitted with -allow-remote — from exhausting memory with a
// huge body. A variable so tests can lower it.
var maxRequestBodySize int64 = 4 << 20

// protocolError is an error that already knows its W3C error name
// and HTTP status (routing, session and argument problems raised
// by this package rather than by the driver).
type protocolError struct {
	name    string
	status  int
	message string
}

func (e *protocolError) Error() string { return e.message }

func protoErr(status int, name, format string, args ...any) *protocolError {
	return &protocolError{name: name, status: status, message: fmt.Sprintf(format, args...)}
}

func invalidArgument(format string, args ...any) *protocolError {
	return protoErr(http.StatusBadRequest, "invalid argument", format, args...)
}

func staleReference() *protocolError {
	return protoErr(http.StatusNotFound, "stale element reference", "the element is no longer attached to the current document, or its reference is unknown")
}

// session is the one active WebDriver session: a driver plus its
// element reference table. The table is dropped wholesale whenever
// the tab's document generation changes, so references into an old
// document report stale element reference, as WebDriver requires.
type session struct {
	id       string
	driver   *driver.Driver
	elements map[string]*driver.Element
	tableGen uint64
}

func (ss *session) refreshGeneration() {
	gen := ss.driver.Tab().Gen()
	if gen != ss.tableGen {
		ss.elements = map[string]*driver.Element{}
		ss.tableGen = gen
	}
}

func (ss *session) reference(el *driver.Element) map[string]string {
	// The same node always gets the same reference within one
	// document generation, as in other WebDriver servers.
	for id, known := range ss.elements {
		if known.Node() == el.Node() {
			return map[string]string{elementKey: id}
		}
	}
	id := randomID()
	ss.elements[id] = el
	return map[string]string{elementKey: id}
}

func (ss *session) element(id string) (*driver.Element, error) {
	el, ok := ss.elements[id]
	if !ok {
		return nil, staleReference()
	}
	return el, nil
}

// server is the WebDriver HTTP handler. All commands are
// serialized through mu: there is one tab, and the driver's
// blocking calls must not interleave.
type server struct {
	token    string
	bindHost string // configured bind host, allowed as Host hostname
	port     string // actual listen port, required in the Host header when present
	version  string

	mu      sync.Mutex
	factory func() *driver.Driver
	session *session
}

// newServer builds the handler. factory creates a fresh driver
// (and tab) for each new session.
func newServer(token, bindHost, port, version string, factory func() *driver.Driver) *server {
	return &server{token: token, bindHost: bindHost, port: port, version: version, factory: factory}
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// No CORS headers are ever emitted; a request that carries an
	// Origin header is a browser request and is refused outright.
	if r.Header.Get("Origin") != "" {
		writeError(w, protoErr(http.StatusForbidden, "unknown error", "requests with an Origin header are refused"))
		return
	}
	if !s.allowedHost(r.Host) {
		writeError(w, protoErr(http.StatusForbidden, "unknown error", "Host header %q is not accepted", r.Host))
		return
	}
	path, ok := s.authenticate(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="asagao-webdriver"`)
		writeError(w, protoErr(http.StatusUnauthorized, "unknown error", "a valid access token is required"))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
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

// authenticate checks the access token, either as an
// "Authorization: Bearer <token>" header or as a "/wd/<token>"
// path prefix (for clients that cannot set headers, such as the
// stock selenium remote URL). It returns the path to route: the
// request path, with the prefix stripped in the second form.
func (s *server) authenticate(r *http.Request) (string, bool) {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		if secureEqual(strings.TrimPrefix(auth, "Bearer "), s.token) {
			return r.URL.Path, true
		}
		return "", false
	}
	const prefix = "/wd/"
	if strings.HasPrefix(r.URL.Path, prefix) {
		rest := strings.TrimPrefix(r.URL.Path, prefix)
		token, tail, _ := strings.Cut(rest, "/")
		if !secureEqual(token, s.token) {
			return "", false
		}
		return "/" + tail, true
	}
	return "", false
}

func secureEqual(a, b string) bool {
	ha, hb := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func (s *server) route(w http.ResponseWriter, r *http.Request, path string) {
	parts := splitPath(path)
	if r.Method == http.MethodGet && len(parts) == 1 && parts[0] == "status" {
		writeOK(w, map[string]any{
			"ready":   s.session == nil,
			"message": "asagao WebDriver server (W3C subset)",
		})
		return
	}
	if r.Method == http.MethodPost && len(parts) == 1 && parts[0] == "session" {
		s.newSession(w, r)
		return
	}
	if len(parts) < 2 || parts[0] != "session" {
		writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command: %s %s", r.Method, path))
		return
	}
	ss := s.session
	if ss == nil || ss.id != parts[1] {
		writeError(w, protoErr(http.StatusNotFound, "invalid session id", "no session with id %q", parts[1]))
		return
	}
	ss.refreshGeneration()
	if r.Method == http.MethodDelete && len(parts) == 2 {
		ss.driver.Quit()
		s.session = nil
		writeOK(w, nil)
		return
	}
	s.sessionRoute(w, r, ss, parts[2:])
}

func (s *server) newSession(w http.ResponseWriter, r *http.Request) {
	if s.session != nil {
		writeError(w, protoErr(http.StatusInternalServerError, "session not created", "a session is already active; this server runs one session at a time"))
		return
	}
	// The capabilities body is accepted and mostly ignored: there
	// is exactly one browser to offer. A body is optional.
	if r.Body != nil {
		var body struct {
			Capabilities json.RawMessage `json:"capabilities"`
		}
		// The body is optional and its errors are ignored, but the
		// read is still bounded so a huge body cannot be streamed
		// into the decoder without limit.
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodySize)).Decode(&body)
	}
	d := s.factory()
	if d == nil {
		writeError(w, protoErr(http.StatusInternalServerError, "session not created", "driver factory returned nil"))
		return
	}
	ss := &session{
		id:       randomID(),
		driver:   d,
		elements: map[string]*driver.Element{},
		tableGen: d.Tab().Gen(),
	}
	s.session = ss
	writeOK(w, map[string]any{
		"sessionId": ss.id,
		"capabilities": map[string]any{
			"browserName":               "asagao",
			"browserVersion":            s.version,
			"platformName":              "linux",
			"acceptInsecureCerts":       false,
			"pageLoadStrategy":          "normal",
			"strictFileInteractability": false,
			"timeouts":                  timeoutsValue(d),
		},
	})
}

func timeoutsValue(d *driver.Driver) map[string]int64 {
	implicit, pageLoad, script := d.Timeouts()
	return map[string]int64{
		"implicit": implicit.Milliseconds(),
		"pageLoad": pageLoad.Milliseconds(),
		"script":   script.Milliseconds(),
	}
}

func (s *server) sessionRoute(w http.ResponseWriter, r *http.Request, ss *session, p []string) {
	if len(p) == 0 {
		writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command"))
		return
	}
	switch p[0] {
	case "url":
		if len(p) == 1 && r.Method == http.MethodGet {
			writeResult(w, ss.driver.CurrentURL(), nil)
			return
		}
		if len(p) == 1 && r.Method == http.MethodPost {
			var body struct {
				URL string `json:"url"`
			}
			if !decodeBody(w, r, &body) {
				return
			}
			if body.URL == "" {
				writeError(w, invalidArgument("url is required"))
				return
			}
			// Unlike "gao run", serve refuses local files: a
			// remote client must not be able to read the
			// server's filesystem by navigating to it.
			if l := strings.ToLower(body.URL); !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
				writeError(w, invalidArgument("only http(s) URLs can be navigated to: %q", body.URL))
				return
			}
			writeResult(w, nil, ss.driver.Get(body.URL))
			return
		}
	case "title":
		if len(p) == 1 && r.Method == http.MethodGet {
			writeResult(w, ss.driver.Title(), nil)
			return
		}
	case "source":
		if len(p) == 1 && r.Method == http.MethodGet {
			writeResult(w, ss.driver.PageSource(), nil)
			return
		}
	case "back", "forward", "refresh":
		if len(p) == 1 && r.Method == http.MethodPost {
			var err error
			switch p[0] {
			case "back":
				err = ss.driver.Back()
			case "forward":
				err = ss.driver.Forward()
			default:
				err = ss.driver.Refresh()
			}
			writeResult(w, nil, err)
			return
		}
	case "timeouts":
		if len(p) == 1 {
			s.timeouts(w, r, ss)
			return
		}
	case "cookie":
		s.cookiesRoute(w, r, ss, p)
		return
	case "execute":
		if len(p) == 2 && p[1] == "sync" && r.Method == http.MethodPost {
			s.execute(w, r, ss)
			return
		}
		if len(p) == 2 && p[1] == "async" && r.Method == http.MethodPost {
			writeError(w, protoErr(http.StatusInternalServerError, "unsupported operation", "executeAsyncScript is not supported; use execute/sync"))
			return
		}
	case "screenshot":
		if len(p) == 1 && r.Method == http.MethodGet {
			png, err := ss.driver.TakeScreenshot()
			if err != nil {
				writeResult(w, nil, err)
				return
			}
			writeResult(w, base64.StdEncoding.EncodeToString(png), nil)
			return
		}
	case "element", "elements":
		s.elementsRoute(w, r, ss, p)
		return
	}
	writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command: %s /%s", r.Method, strings.Join(p, "/")))
}

func (s *server) elementsRoute(w http.ResponseWriter, r *http.Request, ss *session, p []string) {
	if len(p) == 1 && r.Method == http.MethodPost {
		s.find(w, r, ss, nil, p[0] == "elements")
		return
	}
	if len(p) < 2 || p[0] != "element" {
		writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command"))
		return
	}
	el, err := ss.element(p[1])
	if err != nil {
		writeResult(w, nil, err)
		return
	}
	if len(p) == 3 && (p[2] == "element" || p[2] == "elements") && r.Method == http.MethodPost {
		s.find(w, r, ss, el, p[2] == "elements")
		return
	}
	if len(p) < 3 {
		writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command"))
		return
	}
	s.elementCommand(w, r, ss, el, p[2:])
}

func (s *server) find(w http.ResponseWriter, r *http.Request, ss *session, parent *driver.Element, many bool) {
	var body struct {
		Using string `json:"using"`
		Value string `json:"value"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	loc, err := locator(body.Using, body.Value)
	if err != nil {
		writeError(w, err)
		return
	}
	if many {
		var els []*driver.Element
		if parent == nil {
			els, err = ss.driver.FindElements(loc)
		} else {
			els, err = parent.FindElements(loc)
		}
		if err != nil {
			writeResult(w, nil, err)
			return
		}
		out := make([]map[string]string, 0, len(els))
		for _, el := range els {
			out = append(out, ss.reference(el))
		}
		writeResult(w, out, nil)
		return
	}
	var el *driver.Element
	if parent == nil {
		el, err = ss.driver.FindElement(loc)
	} else {
		el, err = parent.FindElement(loc)
	}
	if err != nil {
		writeResult(w, nil, err)
		return
	}
	writeResult(w, ss.reference(el), nil)
}

func (s *server) elementCommand(w http.ResponseWriter, r *http.Request, ss *session, el *driver.Element, p []string) {
	switch p[0] {
	case "click":
		if len(p) == 1 && r.Method == http.MethodPost {
			writeResult(w, nil, el.Click())
			return
		}
	case "clear":
		if len(p) == 1 && r.Method == http.MethodPost {
			writeResult(w, nil, el.Clear())
			return
		}
	case "value":
		if len(p) == 1 && r.Method == http.MethodPost {
			var body struct {
				Text  *string  `json:"text"`
				Value any      `json:"value"`
				Keys  []string `json:"keys"` // legacy JSONWP form
			}
			if !decodeBody(w, r, &body) {
				return
			}
			text, err := keysText(body.Text, body.Value, body.Keys)
			if err != nil {
				writeError(w, err)
				return
			}
			writeResult(w, nil, el.SendKeys(text))
			return
		}
	case "text":
		if len(p) == 1 && r.Method == http.MethodGet {
			v, err := el.Text()
			writeResult(w, v, err)
			return
		}
	case "name":
		if len(p) == 1 && r.Method == http.MethodGet {
			v, err := el.TagName()
			writeResult(w, v, err)
			return
		}
	case "displayed", "enabled", "selected":
		if len(p) == 1 && r.Method == http.MethodGet {
			var v bool
			var err error
			switch p[0] {
			case "displayed":
				v, err = el.IsDisplayed()
			case "enabled":
				v, err = el.IsEnabled()
			default:
				v, err = el.IsSelected()
			}
			writeResult(w, v, err)
			return
		}
	case "rect":
		if len(p) == 1 && r.Method == http.MethodGet {
			v, err := el.Rect()
			if err != nil {
				writeResult(w, nil, err)
				return
			}
			writeResult(w, map[string]float64{
				"x": v.X, "y": v.Y, "width": v.Width, "height": v.Height,
			}, nil)
			return
		}
	case "attribute":
		if len(p) == 2 && r.Method == http.MethodGet {
			v, found, err := el.Attribute(p[1])
			if err != nil {
				writeResult(w, nil, err)
				return
			}
			if !found {
				writeResult(w, nil, nil)
				return
			}
			writeResult(w, v, nil)
			return
		}
	case "property":
		if len(p) == 2 && r.Method == http.MethodGet {
			v, err := el.Property(p[1])
			writeResult(w, v, err)
			return
		}
	}
	writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command: %s element/%s", r.Method, strings.Join(p, "/")))
}

// keysText extracts the text to type from an Element Send Keys
// body: the W3C "text" field, or the legacy "value" as a string or
// an array of strings, or a "keys" array.
func keysText(text *string, value any, keys []string) (string, error) {
	if text != nil {
		return *text, nil
	}
	switch v := value.(type) {
	case string:
		return v, nil
	case []any:
		var sb strings.Builder
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return "", invalidArgument("value array items must be strings")
			}
			sb.WriteString(s)
		}
		return sb.String(), nil
	case nil:
		if keys != nil {
			return strings.Join(keys, ""), nil
		}
		return "", invalidArgument("text is required")
	default:
		return "", invalidArgument("text must be a string")
	}
}

func (s *server) execute(w http.ResponseWriter, r *http.Request, ss *session) {
	var body struct {
		Script string `json:"script"`
		Args   []any  `json:"args"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	args := make([]any, len(body.Args))
	for i, a := range body.Args {
		v, err := ss.unwrapValue(a)
		if err != nil {
			writeResult(w, nil, err)
			return
		}
		args[i] = v
	}
	v, err := ss.driver.ExecuteScript(body.Script, args...)
	if err != nil {
		writeResult(w, nil, err)
		return
	}
	writeResult(w, ss.wrapValue(v), nil)
}

// unwrapValue turns a JSON argument into a driver argument:
// element reference objects become *driver.Element (also nested in
// arrays and objects).
func (ss *session) unwrapValue(v any) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		if raw, ok := t[elementKey]; ok {
			id, _ := raw.(string)
			return ss.element(id)
		}
		out := make(map[string]any, len(t))
		for k, el := range t {
			u, err := ss.unwrapValue(el)
			if err != nil {
				return nil, err
			}
			out[k] = u
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, el := range t {
			u, err := ss.unwrapValue(el)
			if err != nil {
				return nil, err
			}
			out[i] = u
		}
		return out, nil
	default:
		return v, nil
	}
}

// wrapValue turns a driver script result into its JSON form:
// elements become reference objects (also inside arrays).
func (ss *session) wrapValue(v any) any {
	switch t := v.(type) {
	case *driver.Element:
		return ss.reference(t)
	case []any:
		out := make([]any, len(t))
		for i, el := range t {
			out[i] = ss.wrapValue(el)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, el := range t {
			out[k] = ss.wrapValue(el)
		}
		return out
	default:
		return v
	}
}

func (s *server) timeouts(w http.ResponseWriter, r *http.Request, ss *session) {
	switch r.Method {
	case http.MethodGet:
		writeResult(w, timeoutsValue(ss.driver), nil)
	case http.MethodPost:
		var body map[string]any
		if !decodeBody(w, r, &body) {
			return
		}
		implicit, pageLoad, script := ss.driver.Timeouts()
		var err error
		if v, ok := body["implicit"]; ok {
			implicit, err = milliseconds(v)
		}
		if err == nil {
			if v, ok := body["pageLoad"]; ok {
				pageLoad, err = milliseconds(v)
			}
		}
		if err == nil {
			if v, ok := body["script"]; ok {
				script, err = milliseconds(v)
			}
		}
		if err != nil {
			writeError(w, err)
			return
		}
		ss.driver.SetTimeouts(implicit, pageLoad, script)
		writeResult(w, nil, nil)
	default:
		writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command"))
	}
}

func milliseconds(v any) (time.Duration, error) {
	n, ok := v.(float64)
	if !ok || n < 0 || n != float64(int64(n)) {
		return 0, invalidArgument("timeout values must be non-negative integers (milliseconds)")
	}
	return time.Duration(n) * time.Millisecond, nil
}

func (s *server) cookiesRoute(w http.ResponseWriter, r *http.Request, ss *session, p []string) {
	d := ss.driver
	if len(p) == 1 {
		switch r.Method {
		case http.MethodGet:
			v, err := d.Cookies()
			writeResult(w, v, err)
			return
		case http.MethodPost:
			var body struct {
				Cookie driver.Cookie `json:"cookie"`
			}
			if !decodeBody(w, r, &body) {
				return
			}
			if body.Cookie.Name == "" {
				writeError(w, invalidArgument("cookie name is required"))
				return
			}
			writeResult(w, nil, d.AddCookie(body.Cookie))
			return
		case http.MethodDelete:
			writeResult(w, nil, d.DeleteAllCookies())
			return
		}
	}
	if len(p) == 2 {
		name := p[1]
		switch r.Method {
		case http.MethodGet:
			all, err := d.Cookies()
			if err != nil {
				writeResult(w, nil, err)
				return
			}
			for _, c := range all {
				if c.Name == name {
					writeResult(w, c, nil)
					return
				}
			}
			writeError(w, invalidArgument("no cookie with name %q", name))
			return
		case http.MethodDelete:
			writeResult(w, nil, d.DeleteCookie(name))
			return
		}
	}
	writeError(w, protoErr(http.StatusNotFound, "unknown command", "unknown command"))
}

// locator maps a WebDriver locator strategy to a driver Locator.
// The xpath strategy is refused: the engine has no XPath
// implementation (Issue #287).
func locator(using, value string) (driver.Locator, error) {
	switch using {
	case "css selector":
		return driver.CSS(value), nil
	case "link text":
		return driver.LinkText(value), nil
	case "partial link text":
		return driver.PartialLinkText(value), nil
	case "tag name":
		return driver.TagName(value), nil
	case "class name":
		return driver.ClassName(value), nil
	case "id":
		return driver.ID(value), nil
	case "name":
		return driver.Name(value), nil
	default:
		return driver.Locator{}, invalidArgument("unsupported locator strategy %q", using)
	}
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return hex.EncodeToString(b[0:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" +
		hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" +
		hex.EncodeToString(b[10:])
}

func splitPath(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodySize))
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, invalidArgument("invalid JSON body: %v", err))
		return false
	}
	// A command body is exactly one JSON value. Decoding a second
	// value must hit EOF: anything else — trailing data, garbage, or
	// a body that keeps streaming past the cap, which a lone Decode
	// would never read — is refused, so the MaxBytesReader cap is
	// applied to the whole body, not just its first value.
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("more than one JSON value")
		}
		writeError(w, invalidArgument("invalid JSON body: %v", err))
		return false
	}
	return true
}

// writeResult writes a command result: the W3C error form for err,
// the {"value": ...} form otherwise.
func writeResult(w http.ResponseWriter, value any, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	writeOK(w, value)
}

func writeOK(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"value": value})
}

// writeError maps err to the W3C error JSON: a *protocolError
// carries its own name and status, a *driver.Error is mapped from
// its Selenium-style name, anything else is an unknown error.
func writeError(w http.ResponseWriter, err error) {
	var pe *protocolError
	if errors.As(err, &pe) {
		writeErrorBody(w, pe.status, pe.name, pe.message)
		return
	}
	name, status := webdriverError(driver.ErrorName(err))
	writeErrorBody(w, status, name, err.Error())
}

func writeErrorBody(w http.ResponseWriter, status int, name, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"value": map[string]string{
			"error":      name,
			"message":    message,
			"stacktrace": "",
		},
	})
}

// webdriverError maps a driver (Selenium-style) error name to the
// W3C WebDriver error string and HTTP status.
func webdriverError(name string) (string, int) {
	switch name {
	case driver.NoSuchElementError:
		return "no such element", http.StatusNotFound
	case driver.StaleElementReferenceError:
		return "stale element reference", http.StatusNotFound
	case driver.ElementNotInteractableError:
		return "element not interactable", http.StatusBadRequest
	case driver.InvalidSelectorError:
		return "invalid selector", http.StatusBadRequest
	case driver.InvalidArgumentError:
		return "invalid argument", http.StatusBadRequest
	case driver.InvalidCookieDomainError:
		return "invalid cookie domain", http.StatusBadRequest
	case driver.JavascriptError:
		return "javascript error", http.StatusInternalServerError
	case driver.TimeoutError:
		return "timeout", http.StatusInternalServerError
	case driver.UnsupportedOperationError:
		return "unsupported operation", http.StatusInternalServerError
	case driver.NoSuchWindowError:
		return "no such window", http.StatusNotFound
	default:
		return "unknown error", http.StatusInternalServerError
	}
}
