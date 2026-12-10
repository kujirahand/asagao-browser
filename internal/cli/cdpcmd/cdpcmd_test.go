//go:build asagao_js && asagao_websocket

package cdpcmd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

const testToken = "test-token-0123456789"

func page(title, body string) string {
	return "<!DOCTYPE html><html><head><title>" + title + "</title></head><body>" + body + "</body></html>"
}

// newTestSite serves two small pages the DevTools tests navigate to.
func newTestSite(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/a.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Page A", `<p id="p" class="x">hello</p><ul><li>one</li><li>two</li></ul>`))
	})
	mux.HandleFunc("/b.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Page B", `<p>second page</p>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// startServer runs the DevTools handler on a real loopback port (the
// Host check needs the real port) and returns the port and the server.
func startServer(t *testing.T) (string, *server) {
	t.Helper()
	loader := &netload.Loader{Client: netload.NewClient()}
	factory := func() *driver.Driver {
		tab := browser.NewTab(loader)
		tab.Timeout = 5 * time.Second
		tab.Settle = 100 * time.Millisecond
		return driver.New(tab)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	srv := newServer(testToken, "127.0.0.1", port, "test", factory)
	httpSrv := &http.Server{Handler: srv}
	go func() { _ = httpSrv.Serve(ln) }()
	t.Cleanup(func() {
		srv.close()
		_ = httpSrv.Close()
	})
	return port, srv
}

// httpGet performs a GET and returns the status and body. host, when
// not empty, overrides the Host header.
func httpGet(t *testing.T, rawurl, token, host string, headers map[string]string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawurl, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if host != "" {
		req.Host = host
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func getObject(t *testing.T, rawurl, token string) map[string]any {
	t.Helper()
	status, body := httpGet(t, rawurl, token, "", nil)
	if status != http.StatusOK {
		t.Fatalf("GET %s: status %d: %s", rawurl, status, body)
	}
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("GET %s: not a JSON object: %s", rawurl, body)
	}
	return m
}

// cdpClient is a minimal CDP client over one WebSocket.
type cdpClient struct {
	t      *testing.T
	c      *websocket.Conn
	next   int
	events []map[string]any
}

func dialCDP(t *testing.T, wsurl string) *cdpClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, wsurl, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", wsurl, err)
	}
	t.Cleanup(func() { c.CloseNow() })
	return &cdpClient{t: t, c: c}
}

func (c *cdpClient) read() map[string]any {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, data, err := c.c.Read(ctx)
	if err != nil {
		c.t.Fatalf("read: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		c.t.Fatalf("message is not JSON: %s", data)
	}
	return m
}

// call sends one command and returns its whole response; messages
// without an id that arrive meanwhile are kept in events.
func (c *cdpClient) call(method string, params map[string]any) map[string]any {
	c.t.Helper()
	return c.callSession("", method, params)
}

// callSession is call with a sessionId (none when empty).
func (c *cdpClient) callSession(sessionID, method string, params map[string]any) map[string]any {
	c.t.Helper()
	c.next++
	msg := map[string]any{"id": c.next, "method": method}
	if params != nil {
		msg["params"] = params
	}
	if sessionID != "" {
		msg["sessionId"] = sessionID
	}
	b, _ := json.Marshal(msg)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.c.Write(ctx, websocket.MessageText, b); err != nil {
		c.t.Fatalf("write: %v", err)
	}
	for {
		m := c.read()
		id, ok := m["id"].(float64)
		if !ok {
			c.events = append(c.events, m)
			continue
		}
		if int(id) != c.next {
			c.t.Fatalf("response id %v, want %d", m["id"], c.next)
		}
		return m
	}
}

// result is call, failing the test unless the response is a success.
func (c *cdpClient) result(method string, params map[string]any) map[string]any {
	c.t.Helper()
	m := c.call(method, params)
	if m["error"] != nil {
		c.t.Fatalf("%s: unexpected error %v", method, m["error"])
	}
	r, ok := m["result"].(map[string]any)
	if !ok {
		c.t.Fatalf("%s: no result object in %v", method, m)
	}
	return r
}

// event waits for the named event and returns its params.
func (c *cdpClient) event(method string) map[string]any {
	c.t.Helper()
	for {
		for i, e := range c.events {
			if e["method"] == method {
				c.events = append(c.events[:i], c.events[i+1:]...)
				p, _ := e["params"].(map[string]any)
				return p
			}
		}
		m := c.read()
		if _, ok := m["id"]; ok {
			c.t.Fatalf("unexpected response while waiting for %s: %v", method, m)
		}
		c.events = append(c.events, m)
	}
}

func errCode(t *testing.T, m map[string]any) int {
	t.Helper()
	e, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected an error response, got %v", m)
	}
	return int(e["code"].(float64))
}

// connectPage returns a client on the page endpoint, and the base URL.
func connectPage(t *testing.T) (*cdpClient, string, *server) {
	t.Helper()
	port, srv := startServer(t)
	base := "http://127.0.0.1:" + port
	list := httpGetList(t, base+"/json/list", testToken)
	wsurl := list[0]["webSocketDebuggerUrl"].(string)
	return dialCDP(t, wsurl), base, srv
}

func httpGetList(t *testing.T, rawurl, token string) []map[string]any {
	t.Helper()
	status, body := httpGet(t, rawurl, token, "", nil)
	if status != http.StatusOK {
		t.Fatalf("GET %s: status %d: %s", rawurl, status, body)
	}
	var l []map[string]any
	if err := json.Unmarshal(body, &l); err != nil || len(l) != 1 {
		t.Fatalf("GET %s: want a one-element array, got %s", rawurl, body)
	}
	return l[0:1]
}

func TestJSONVersion(t *testing.T) {
	port, _ := startServer(t)
	v := getObject(t, "http://127.0.0.1:"+port+"/json/version", testToken)
	if got := v["Browser"]; got != "Asagao/test" {
		t.Errorf("Browser = %v", got)
	}
	if got := v["Protocol-Version"]; got != "1.3" {
		t.Errorf("Protocol-Version = %v", got)
	}
	for _, k := range []string{"User-Agent", "V8-Version", "WebKit-Version"} {
		if _, ok := v[k].(string); !ok {
			t.Errorf("%s missing or not a string: %v", k, v[k])
		}
	}
	ws, _ := v["webSocketDebuggerUrl"].(string)
	wantPrefix := "ws://127.0.0.1:" + port + "/devtools/browser/"
	if !strings.HasPrefix(ws, wantPrefix) || !strings.HasSuffix(ws, "?token="+testToken) {
		t.Errorf("webSocketDebuggerUrl = %q, want prefix %q and the token query", ws, wantPrefix)
	}
}

func TestJSONList(t *testing.T) {
	port, srv := startServer(t)
	for _, p := range []string{"/json/list", "/json"} {
		l := httpGetList(t, "http://127.0.0.1:"+port+p, testToken)[0]
		if l["id"] != srv.pageID || l["type"] != "page" {
			t.Errorf("%s: id/type = %v / %v", p, l["id"], l["type"])
		}
		if l["url"] != "about:blank" || l["title"] != "" {
			t.Errorf("%s: a fresh tab should be about:blank, got url=%v title=%v", p, l["url"], l["title"])
		}
		ws, _ := l["webSocketDebuggerUrl"].(string)
		if !strings.HasPrefix(ws, "ws://127.0.0.1:"+port+"/devtools/page/"+srv.pageID+"?token=") {
			t.Errorf("%s: webSocketDebuggerUrl = %q", p, ws)
		}
	}
}

func TestHTTPAuthAndGuards(t *testing.T) {
	port, _ := startServer(t)
	base := "http://127.0.0.1:" + port

	if status, _ := httpGet(t, base+"/json/version", "", "", nil); status != http.StatusUnauthorized {
		t.Errorf("no token: status %d, want 401", status)
	}
	if status, _ := httpGet(t, base+"/json/version", "wrong", "", nil); status != http.StatusUnauthorized {
		t.Errorf("wrong token: status %d, want 401", status)
	}
	// The query token is for WebSocket paths only.
	if status, _ := httpGet(t, base+"/json/version?token="+testToken, "", "", nil); status != http.StatusUnauthorized {
		t.Errorf("query token on /json/version: status %d, want 401", status)
	}
	// The path prefix form (Puppeteer's browserURL).
	if status, _ := httpGet(t, base+"/cdp/"+testToken+"/json/version", "", "", nil); status != http.StatusOK {
		t.Errorf("path token: status %d, want 200", status)
	}
	if status, _ := httpGet(t, base+"/cdp/wrong/json/version", "", "", nil); status != http.StatusUnauthorized {
		t.Errorf("wrong path token: status %d, want 401", status)
	}
	if status, _ := httpGet(t, base+"/json/version", testToken, "", map[string]string{"Origin": "http://evil.example"}); status != http.StatusForbidden {
		t.Errorf("Origin header: status %d, want 403", status)
	}
	if status, _ := httpGet(t, base+"/json/version", testToken, "evil.example:"+port, nil); status != http.StatusForbidden {
		t.Errorf("foreign Host: status %d, want 403", status)
	}
	if status, _ := httpGet(t, base+"/json/version", testToken, "127.0.0.1:1", nil); status != http.StatusForbidden {
		t.Errorf("wrong Host port: status %d, want 403", status)
	}
	if status, _ := httpGet(t, base+"/json/nope", testToken, "", nil); status != http.StatusNotFound {
		t.Errorf("unknown path: status %d, want 404", status)
	}
}

func TestWebSocketAuth(t *testing.T) {
	port, srv := startServer(t)
	path := "ws://127.0.0.1:" + port + "/devtools/page/" + srv.pageID
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if c, _, err := websocket.Dial(ctx, path, nil); err == nil {
		c.CloseNow()
		t.Error("dial without a token succeeded")
	}
	if c, _, err := websocket.Dial(ctx, path+"?token=wrong", nil); err == nil {
		c.CloseNow()
		t.Error("dial with a wrong token succeeded")
	}
	// A page id that is not ours is a 404, even with the token.
	if c, _, err := websocket.Dial(ctx, "ws://127.0.0.1:"+port+"/devtools/page/other?token="+testToken, nil); err == nil {
		c.CloseNow()
		t.Error("dial to an unknown page id succeeded")
	}
	// The Bearer header works for WebSocket clients that can set it.
	c, _, err := websocket.Dial(ctx, path, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + testToken}},
	})
	if err != nil {
		t.Fatalf("dial with a Bearer header: %v", err)
	}
	c.CloseNow()
}

func TestBrowserEndpointGetVersion(t *testing.T) {
	port, _ := startServer(t)
	v := getObject(t, "http://127.0.0.1:"+port+"/json/version", testToken)
	c := dialCDP(t, v["webSocketDebuggerUrl"].(string))
	r := c.result("Browser.getVersion", nil)
	if r["protocolVersion"] != "1.3" || r["product"] != "Asagao/test" {
		t.Errorf("Browser.getVersion = %v", r)
	}
	if ua, _ := r["userAgent"].(string); ua == "" {
		t.Errorf("userAgent is empty: %v", r)
	}
	// A browser endpoint also answers page methods (single tab).
	if got := c.result("Target.getTargets", nil)["targetInfos"].([]any); len(got) != 1 {
		t.Errorf("targetInfos = %v", got)
	}
}

func TestNavigateAndEvents(t *testing.T) {
	site := newTestSite(t)
	c, base, srv := connectPage(t)

	r := c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	if r["frameId"] != srv.pageID {
		t.Errorf("frameId = %v, want %s", r["frameId"], srv.pageID)
	}
	loaderID, _ := r["loaderId"].(string)
	if loaderID == "" {
		t.Errorf("loaderId is empty: %v", r)
	}
	if _, bad := r["errorText"]; bad {
		t.Errorf("unexpected errorText: %v", r)
	}

	nav := c.event("Page.frameNavigated")
	frame, _ := nav["frame"].(map[string]any)
	if frame["url"] != site.URL+"/a.html" || frame["id"] != srv.pageID || frame["loaderId"] != loaderID {
		t.Errorf("Page.frameNavigated frame = %v", frame)
	}
	c.event("Page.loadEventFired")

	targets := c.result("Target.getTargets", nil)["targetInfos"].([]any)
	info := targets[0].(map[string]any)
	if info["targetId"] != srv.pageID || info["type"] != "page" || info["title"] != "Page A" || info["url"] != site.URL+"/a.html" {
		t.Errorf("targetInfo = %v", info)
	}
	if l := httpGetList(t, base+"/json/list", testToken)[0]; l["title"] != "Page A" || l["url"] != site.URL+"/a.html" {
		t.Errorf("/json/list after navigation = %v", l)
	}

	c.result("Page.reload", nil)
	c.event("Page.loadEventFired")
}

func TestNavigateRefusesNonHTTP(t *testing.T) {
	c, _, _ := connectPage(t)
	for _, u := range []string{"file:///etc/passwd", "javascript:alert(1)", "", "/etc/passwd"} {
		m := c.call("Page.navigate", map[string]any{"url": u})
		if got := errCode(t, m); got != -32602 {
			t.Errorf("Page.navigate(%q): code %d, want -32602", u, got)
		}
	}
}

func TestCreateActivateCloseTarget(t *testing.T) {
	site := newTestSite(t)
	c, _, srv := connectPage(t)

	r := c.result("Target.createTarget", map[string]any{"url": site.URL + "/b.html"})
	if r["targetId"] != srv.pageID {
		t.Errorf("createTarget targetId = %v, want the one tab %s", r["targetId"], srv.pageID)
	}
	info := c.result("Target.getTargets", nil)["targetInfos"].([]any)[0].(map[string]any)
	if info["title"] != "Page B" {
		t.Errorf("createTarget should navigate the existing tab, title = %v", info["title"])
	}

	c.result("Target.activateTarget", map[string]any{"targetId": srv.pageID})
	if got := errCode(t, c.call("Target.activateTarget", map[string]any{"targetId": "nope"})); got != -32000 {
		t.Errorf("activateTarget with a bad id: code %d", got)
	}
	if r := c.result("Target.closeTarget", map[string]any{"targetId": srv.pageID}); r["success"] != true {
		t.Errorf("closeTarget = %v", r)
	}
	// Closing is a no-op: the tab keeps working.
	if info := c.result("Target.getTargets", nil)["targetInfos"].([]any)[0].(map[string]any); info["title"] != "Page B" {
		t.Errorf("tab after closeTarget = %v", info)
	}
}

func TestRuntimeEvaluate(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})

	eval := func(expr string) map[string]any {
		return c.result("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
	}

	r := eval("1 + 2")["result"].(map[string]any)
	if r["type"] != "number" || r["value"] != float64(3) {
		t.Errorf("1 + 2 = %v", r)
	}
	r = eval("document.title")["result"].(map[string]any)
	if r["type"] != "string" || r["value"] != "Page A" {
		t.Errorf("document.title = %v", r)
	}
	r = eval("1 < 2")["result"].(map[string]any)
	if r["type"] != "boolean" || r["value"] != true {
		t.Errorf("1 < 2 = %v", r)
	}
	r = eval("({a: 1})")["result"].(map[string]any)
	if r["type"] != "object" || r["value"].(map[string]any)["a"] != float64(1) {
		t.Errorf("object = %v", r)
	}
	r = eval("[1, 2]")["result"].(map[string]any)
	if r["type"] != "object" || r["subtype"] != "array" {
		t.Errorf("array = %v", r)
	}
	if r := eval("undefined")["result"].(map[string]any); r["type"] != "undefined" {
		t.Errorf("undefined = %v", r)
	}

	// A statement list is run as written and yields its completion
	// value, like Chrome.
	if r := eval("var counter = 41; window.__n = counter + 1")["result"].(map[string]any); r["value"] != float64(42) {
		t.Errorf("statement = %v", r)
	}
	if r := eval("window.__n")["result"].(map[string]any); r["value"] != float64(42) {
		t.Errorf("the statement should have run exactly once, window.__n = %v", r)
	}

	// An exception is a successful response carrying exceptionDetails.
	res := eval("throw new Error('boom')")
	details, ok := res["exceptionDetails"].(map[string]any)
	if !ok {
		t.Fatalf("throw: no exceptionDetails in %v", res)
	}
	if details["text"] != "Uncaught" {
		t.Errorf("exceptionDetails.text = %v", details["text"])
	}
	exc := details["exception"].(map[string]any)
	if desc, _ := exc["description"].(string); !strings.Contains(desc, "boom") {
		t.Errorf("exception description = %q, want it to mention boom", desc)
	}
	// A runtime error inside an expression (not a syntax error) is
	// reported once, without a retry.
	res = eval("window.__n = window.__n + 1; null.x")
	if _, ok := res["exceptionDetails"].(map[string]any); !ok {
		t.Errorf("null.x: no exceptionDetails in %v", res)
	}
	if r := eval("window.__n")["result"].(map[string]any); r["value"] != float64(43) {
		t.Errorf("a runtime error must not trigger a second run, window.__n = %v", r)
	}
}

func TestRuntimeCallFunctionOn(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})

	call := func(fn string, args ...map[string]any) map[string]any {
		p := map[string]any{"functionDeclaration": fn, "executionContextId": 1, "returnByValue": true, "awaitPromise": true}
		if args != nil {
			p["arguments"] = args
		}
		return c.result("Runtime.callFunctionOn", p)
	}

	r := call("() => document.title")["result"].(map[string]any)
	if r["type"] != "string" || r["value"] != "Page A" {
		t.Errorf("title = %v", r)
	}
	r = call("(a, b) => a + b", map[string]any{"value": 2}, map[string]any{"value": 3})["result"].(map[string]any)
	if r["type"] != "number" || r["value"] != float64(5) {
		t.Errorf("a + b = %v", r)
	}
	r = call("(s) => s.toUpperCase()", map[string]any{"value": "ab"})["result"].(map[string]any)
	if r["type"] != "string" || r["value"] != "AB" {
		t.Errorf("toUpperCase = %v", r)
	}
	r = call("(x) => x === Infinity", map[string]any{"unserializableValue": "Infinity"})["result"].(map[string]any)
	if r["value"] != true {
		t.Errorf("Infinity argument = %v", r)
	}
	if res := call("() => { throw new Error('cf') }"); res["exceptionDetails"] == nil {
		t.Errorf("throw: no exceptionDetails in %v", res)
	}

	m := c.call("Runtime.callFunctionOn", map[string]any{
		"functionDeclaration": "(o) => o",
		"arguments":           []map[string]any{{"objectId": "x"}},
	})
	if code := errCode(t, m); code != -32000 {
		t.Errorf("objectId argument: code = %d, want -32000", code)
	}

	c.result("Runtime.releaseObject", map[string]any{"objectId": "x"})
	c.result("Runtime.releaseObjectGroup", map[string]any{"objectGroup": "g"})
}

func TestRuntimeObjectIDs(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})

	evalObj := func(expr string) string {
		r := c.result("Runtime.evaluate", map[string]any{"expression": expr})["result"].(map[string]any)
		id, _ := r["objectId"].(string)
		if id == "" {
			t.Fatalf("%s: no objectId in %v", expr, r)
		}
		return id
	}
	const objExpr = "({mark: 7, getMark: function(){ return this.mark; }})"

	// objectId as this.
	id := evalObj(objExpr)
	r := c.result("Runtime.callFunctionOn", map[string]any{
		"functionDeclaration": "function() { return this.getMark(); }",
		"objectId":            id,
		"returnByValue":       true,
	})["result"].(map[string]any)
	if r["value"] != float64(7) {
		t.Errorf("this.getMark() = %v", r)
	}

	// objectId as an argument.
	r = c.result("Runtime.callFunctionOn", map[string]any{
		"functionDeclaration": "(o) => o.getMark()",
		"arguments":           []map[string]any{{"objectId": id}},
		"returnByValue":       true,
	})["result"].(map[string]any)
	if r["value"] != float64(7) {
		t.Errorf("o.getMark() = %v", r)
	}

	// awaitPromise.
	r = c.result("Runtime.evaluate", map[string]any{"expression": "Promise.resolve(42)", "awaitPromise": true, "returnByValue": true})["result"].(map[string]any)
	if r["value"] != float64(42) {
		t.Errorf("await Promise.resolve(42) = %v", r)
	}
	r = c.result("Runtime.callFunctionOn", map[string]any{
		"functionDeclaration": "() => Promise.resolve('ok')",
		"awaitPromise":        true,
		"returnByValue":       true,
	})["result"].(map[string]any)
	if r["value"] != "ok" {
		t.Errorf("await callFunctionOn = %v", r)
	}

	// releaseObject makes the id stale.
	c.result("Runtime.releaseObject", map[string]any{"objectId": id})
	m := c.call("Runtime.callFunctionOn", map[string]any{
		"functionDeclaration": "(o) => o",
		"arguments":           []map[string]any{{"objectId": id}},
	})
	if code := errCode(t, m); code != -32000 {
		t.Errorf("released objectId: code = %d, want -32000", code)
	}

	// returnByValue yields a value and no objectId.
	r = c.result("Runtime.evaluate", map[string]any{"expression": "({a: 1})", "returnByValue": true})["result"].(map[string]any)
	if _, has := r["objectId"]; has {
		t.Errorf("returnByValue result has objectId: %v", r)
	}
	if v, _ := r["value"].(map[string]any); v["a"] != float64(1) {
		t.Errorf("returnByValue value = %v", r)
	}
}

// An objectId from an earlier document is stale after navigation.
func TestRuntimeObjectIDAcrossDocuments(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	idA, _ := c.result("Runtime.evaluate", map[string]any{"expression": "({a: 1})"})["result"].(map[string]any)["objectId"].(string)
	if idA == "" {
		t.Fatal("no objectId on document A")
	}
	c.result("Page.navigate", map[string]any{"url": site.URL + "/b.html"})
	idB, _ := c.result("Runtime.evaluate", map[string]any{"expression": "({b: 2})"})["result"].(map[string]any)["objectId"].(string)
	if idB == "" {
		t.Fatal("no objectId on document B")
	}
	m := c.call("Runtime.callFunctionOn", map[string]any{
		"functionDeclaration": "(o) => o",
		"arguments":           []map[string]any{{"objectId": idA}},
	})
	if code := errCode(t, m); code != -32000 {
		t.Errorf("stale objectId: code = %d, want -32000", code)
	}
}

func TestCallFunctionOnArgumentKinds(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	call := func(fn string, arg map[string]any) any {
		r := c.result("Runtime.callFunctionOn", map[string]any{
			"functionDeclaration": fn,
			"arguments":           []map[string]any{arg},
			"returnByValue":       true,
		})["result"].(map[string]any)
		return r["value"]
	}
	if v := call("(x) => x === undefined", map[string]any{}); v != true {
		t.Errorf("empty argument: x === undefined = %v", v)
	}
	if v := call("(x) => x === null", map[string]any{"value": nil}); v != true {
		t.Errorf("{value: null}: x === null = %v", v)
	}
}

func TestEvaluatePromises(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	r := c.result("Runtime.evaluate", map[string]any{
		"expression":    "new Promise(r => setTimeout(() => r(7), 50))",
		"awaitPromise":  true,
		"returnByValue": true,
	})
	if res, _ := r["result"].(map[string]any); res["value"] != float64(7) {
		t.Errorf("delayed promise = %v", r)
	}
	r = c.result("Runtime.evaluate", map[string]any{
		"expression":   "Promise.reject(new Error('no'))",
		"awaitPromise": true,
	})
	if r["exceptionDetails"] == nil {
		t.Errorf("rejected promise has no exceptionDetails: %v", r)
	}
}

func TestEvaluateReturnByValueFalse(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	r := c.result("Runtime.evaluate", map[string]any{
		"expression":    "({a: 1})",
		"returnByValue": false,
	})["result"].(map[string]any)
	if _, has := r["value"]; has {
		t.Errorf("returnByValue:false result has value: %v", r)
	}
	if id, _ := r["objectId"].(string); id == "" {
		t.Errorf("returnByValue:false result has no objectId: %v", r)
	}
}

func TestDOMGetDocumentAndQuery(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)

	// No page yet: a protocol error, not a crash.
	if got := errCode(t, c.call("DOM.getDocument", nil)); got != -32000 {
		t.Errorf("DOM.getDocument before any load: code %d", got)
	}

	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	root := c.result("DOM.getDocument", nil)["root"].(map[string]any)
	if root["nodeType"] != float64(9) || root["nodeName"] != "#document" || root["documentURL"] != site.URL+"/a.html" {
		t.Errorf("document node = %v", root)
	}
	docID := root["nodeId"].(float64)
	html := root["children"].([]any)[0].(map[string]any)
	if html["nodeType"] != float64(1) || html["nodeName"] != "HTML" || html["localName"] != "html" || html["parentId"] != docID {
		t.Errorf("root element = %v", html)
	}

	// Find <p id="p" class="x"> in the returned tree and check its shape.
	var p map[string]any
	var walk func(n map[string]any)
	walk = func(n map[string]any) {
		if n["nodeName"] == "P" {
			p = n
		}
		kids, _ := n["children"].([]any)
		for _, k := range kids {
			walk(k.(map[string]any))
		}
	}
	walk(root)
	if p == nil {
		t.Fatalf("no <p> in the document tree")
	}
	if fmt.Sprint(p["attributes"]) != "[class x id p]" {
		t.Errorf("attributes = %v, want name-sorted [class x id p]", p["attributes"])
	}
	text := p["children"].([]any)[0].(map[string]any)
	if text["nodeType"] != float64(3) || text["nodeName"] != "#text" || text["nodeValue"] != "hello" || text["parentId"] != p["nodeId"] {
		t.Errorf("text node = %v", text)
	}

	// querySelector from the document node.
	q := c.result("DOM.querySelector", map[string]any{"nodeId": docID, "selector": "#p"})
	if q["nodeId"] != p["nodeId"] {
		t.Errorf("querySelector(#p) = %v, want the id %v from getDocument", q["nodeId"], p["nodeId"])
	}
	if r := c.result("DOM.querySelector", map[string]any{"nodeId": docID, "selector": "#missing"}); r["nodeId"] != float64(0) {
		t.Errorf("querySelector(no match) = %v, want 0", r["nodeId"])
	}
	// Scoped to an element: descendants only.
	ul := c.result("DOM.querySelector", map[string]any{"nodeId": docID, "selector": "ul"})["nodeId"].(float64)
	li := c.result("DOM.querySelector", map[string]any{"nodeId": ul, "selector": "li"})["nodeId"].(float64)
	if li == 0 {
		t.Errorf("querySelector(li) under ul found nothing")
	}
	if r := c.result("DOM.querySelector", map[string]any{"nodeId": ul, "selector": "ul"}); r["nodeId"] != float64(0) {
		t.Errorf("an element must not match itself, got %v", r["nodeId"])
	}
	all := c.result("DOM.querySelectorAll", map[string]any{"nodeId": docID, "selector": "li"})["nodeIds"].([]any)
	if len(all) != 2 {
		t.Errorf("querySelectorAll(li) = %v, want 2 nodes", all)
	}

	// getOuterHTML.
	oh := c.result("DOM.getOuterHTML", map[string]any{"nodeId": p["nodeId"]})["outerHTML"]
	if oh != `<p class="x" id="p">hello</p>` {
		t.Errorf("outerHTML = %v", oh)
	}

	// Errors: unknown node, bad selector.
	if got := errCode(t, c.call("DOM.getOuterHTML", map[string]any{"nodeId": 9999})); got != -32000 {
		t.Errorf("getOuterHTML(unknown id): code %d", got)
	}
	if got := errCode(t, c.call("DOM.querySelector", map[string]any{"nodeId": 9999, "selector": "p"})); got != -32000 {
		t.Errorf("querySelector(unknown id): code %d", got)
	}

	// A new document renumbers: ids from the old one are gone.
	c.result("Page.navigate", map[string]any{"url": site.URL + "/b.html"})
	if got := errCode(t, c.call("DOM.getOuterHTML", map[string]any{"nodeId": p["nodeId"]})); got != -32000 {
		t.Errorf("an id from the previous document should not resolve, code %d", got)
	}
	root = c.result("DOM.getDocument", nil)["root"].(map[string]any)
	if root["documentURL"] != site.URL+"/b.html" {
		t.Errorf("second document = %v", root["documentURL"])
	}
}

func TestDOMDescribeAndResolveNode(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)

	// No page yet: a protocol error, not a crash.
	if got := errCode(t, c.call("DOM.describeNode", map[string]any{"nodeId": 2})); got != -32000 {
		t.Errorf("describeNode before any load: code %d", got)
	}
	if got := errCode(t, c.call("DOM.resolveNode", map[string]any{"nodeId": 2})); got != -32000 {
		t.Errorf("resolveNode before any load: code %d", got)
	}

	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	root := c.result("DOM.getDocument", nil)["root"].(map[string]any)
	docID := root["nodeId"].(float64)
	pID := c.result("DOM.querySelector", map[string]any{"nodeId": docID, "selector": "#p"})["nodeId"].(float64)

	// describeNode by nodeId.
	node := c.result("DOM.describeNode", map[string]any{"nodeId": pID})["node"].(map[string]any)
	if node["nodeId"] != pID || node["backendNodeId"] != pID || node["nodeName"] != "P" ||
		fmt.Sprint(node["attributes"]) != "[class x id p]" || node["childNodeCount"] != float64(1) {
		t.Errorf("describeNode(#p) = %v", node)
	}
	text := node["children"].([]any)[0].(map[string]any)
	if text["nodeType"] != float64(3) || text["nodeValue"] != "hello" || text["parentId"] != pID || text["localName"] != "" {
		t.Errorf("described text node = %v", text)
	}
	textID := text["nodeId"].(float64)

	// depth 0 drops the children but keeps the count.
	shallow := c.result("DOM.describeNode", map[string]any{"nodeId": pID, "depth": 0})["node"].(map[string]any)
	if _, ok := shallow["children"]; ok || shallow["childNodeCount"] != float64(1) {
		t.Errorf("describeNode depth 0 = %v", shallow)
	}

	// The protocol default depth is 1: an <li>'s text is a grandchild
	// of <ul> and stays out, while depth -1 includes it.
	ulID := c.result("DOM.querySelector", map[string]any{"nodeId": docID, "selector": "ul"})["nodeId"].(float64)
	ul := c.result("DOM.describeNode", map[string]any{"nodeId": ulID})["node"].(map[string]any)
	li := ul["children"].([]any)[0].(map[string]any)
	if _, ok := li["children"]; ok || li["childNodeCount"] != float64(1) {
		t.Errorf("describeNode default depth: li = %v", li)
	}
	ulDeep := c.result("DOM.describeNode", map[string]any{"nodeId": ulID, "depth": -1})["node"].(map[string]any)
	liDeep := ulDeep["children"].([]any)[0].(map[string]any)
	if got := liDeep["children"].([]any)[0].(map[string]any)["nodeValue"]; got != "one" {
		t.Errorf("describeNode depth -1: li text = %v", got)
	}

	// backendNodeId addresses the same node.
	byBackend := c.result("DOM.describeNode", map[string]any{"backendNodeId": pID})["node"].(map[string]any)
	if byBackend["nodeId"] != pID {
		t.Errorf("describeNode by backendNodeId = %v", byBackend)
	}

	// The document node describes as #document, with and without depth.
	doc := c.result("DOM.describeNode", map[string]any{"nodeId": docID})["node"].(map[string]any)
	if doc["nodeType"] != float64(9) || doc["nodeName"] != "#document" || doc["localName"] != "" || doc["documentURL"] != site.URL+"/a.html" {
		t.Errorf("describeNode(document) = %v", doc)
	}
	docShallow := c.result("DOM.describeNode", map[string]any{"nodeId": docID, "depth": 0})["node"].(map[string]any)
	if _, ok := docShallow["children"]; ok {
		t.Errorf("describeNode(document, depth 0) has children: %v", docShallow)
	}

	// An objectId for documentElement has an empty child path and must
	// still describe the root element.
	rootEval := c.result("Runtime.evaluate", map[string]any{"expression": "document.documentElement"})["result"].(map[string]any)
	rootDesc := c.result("DOM.describeNode", map[string]any{"objectId": rootEval["objectId"]})["node"].(map[string]any)
	rootChildren := root["children"].([]any)
	if len(rootChildren) == 0 || rootDesc["nodeName"] != "HTML" || rootDesc["nodeId"] != rootChildren[0].(map[string]any)["nodeId"] {
		t.Errorf("describeNode(documentElement objectId) = %v", rootDesc)
	}

	// Errors: no identifier at all, unknown node.
	if got := errCode(t, c.call("DOM.describeNode", map[string]any{})); got != -32602 {
		t.Errorf("describeNode with no id: code %d", got)
	}
	if got := errCode(t, c.call("DOM.describeNode", map[string]any{"nodeId": 9999})); got != -32000 {
		t.Errorf("describeNode(unknown id): code %d", got)
	}
	if got := errCode(t, c.call("DOM.resolveNode", map[string]any{})); got != -32602 {
		t.Errorf("resolveNode with no id: code %d", got)
	}
	if got := errCode(t, c.call("DOM.resolveNode", map[string]any{"nodeId": 9999})); got != -32000 {
		t.Errorf("resolveNode(unknown id): code %d", got)
	}

	// resolveNode round trip: the returned objectId is the element,
	// usable as `this` in callFunctionOn.
	obj := c.result("DOM.resolveNode", map[string]any{"nodeId": pID})["object"].(map[string]any)
	objID, _ := obj["objectId"].(string)
	if objID == "" || obj["subtype"] != "node" || obj["description"] != "p" {
		t.Fatalf("resolveNode(#p) object = %v", obj)
	}
	called := c.result("Runtime.callFunctionOn", map[string]any{
		"objectId":            objID,
		"functionDeclaration": "function() { return this.textContent; }",
		"returnByValue":       true,
	})
	if got := called["result"].(map[string]any)["value"]; got != "hello" {
		t.Errorf("callFunctionOn(resolved #p).textContent = %v", got)
	}

	// A text node resolves too, and so does the document.
	textObj := c.result("DOM.resolveNode", map[string]any{"backendNodeId": textID})["object"].(map[string]any)
	called = c.result("Runtime.callFunctionOn", map[string]any{
		"objectId":            textObj["objectId"],
		"functionDeclaration": "function() { return this.nodeValue; }",
		"returnByValue":       true,
	})
	if got := called["result"].(map[string]any)["value"]; got != "hello" {
		t.Errorf("callFunctionOn(resolved text).nodeValue = %v", got)
	}
	docObj := c.result("DOM.resolveNode", map[string]any{"nodeId": docID})["object"].(map[string]any)
	called = c.result("Runtime.callFunctionOn", map[string]any{
		"objectId":            docObj["objectId"],
		"functionDeclaration": "function() { return this.title; }",
		"returnByValue":       true,
	})
	if got := called["result"].(map[string]any)["value"]; got != "Page A" {
		t.Errorf("callFunctionOn(resolved document).title = %v", got)
	}

	// describeNode by objectId: evaluate hands out objectIds for the
	// element, its text child, and the document.
	evalObj := func(expr string) string {
		r := c.result("Runtime.evaluate", map[string]any{"expression": expr})
		id, _ := r["result"].(map[string]any)["objectId"].(string)
		if id == "" {
			t.Fatalf("evaluate %q gave no objectId: %v", expr, r)
		}
		return id
	}
	byObj := c.result("DOM.describeNode", map[string]any{"objectId": evalObj("document.querySelector('#p')")})["node"].(map[string]any)
	if byObj["nodeId"] != pID || byObj["nodeName"] != "P" {
		t.Errorf("describeNode by objectId = %v, want nodeId %v", byObj, pID)
	}
	byObjText := c.result("DOM.describeNode", map[string]any{"objectId": evalObj("document.querySelector('#p').firstChild")})["node"].(map[string]any)
	if byObjText["nodeId"] != textID || byObjText["nodeValue"] != "hello" {
		t.Errorf("describeNode by text objectId = %v, want nodeId %v", byObjText, textID)
	}
	byObjDoc := c.result("DOM.describeNode", map[string]any{"objectId": evalObj("document")})["node"].(map[string]any)
	if byObjDoc["nodeType"] != float64(9) {
		t.Errorf("describeNode by document objectId = %v", byObjDoc)
	}
	// A non-node object cannot be described as a node.
	numObj := evalObj("({a: 1})")
	if got := errCode(t, c.call("DOM.describeNode", map[string]any{"objectId": numObj})); got != -32000 {
		t.Errorf("describeNode(non-node object): code %d", got)
	}
}

func TestCaptureScreenshot(t *testing.T) {
	site := newTestSite(t)
	c, _, _ := connectPage(t)
	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	data := c.result("Page.captureScreenshot", map[string]any{"format": "png"})["data"].(string)
	png, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatalf("data is not base64: %v", err)
	}
	if !strings.HasPrefix(string(png), "\x89PNG\r\n\x1a\n") {
		t.Errorf("data is not a PNG (%d bytes)", len(png))
	}
	if got := errCode(t, c.call("Page.captureScreenshot", map[string]any{"format": "jpeg"})); got != -32602 {
		t.Errorf("jpeg: code %d, want -32602", got)
	}
}

func TestUnknownMethodsAndEnable(t *testing.T) {
	c, _, _ := connectPage(t)

	if got := errCode(t, c.call("Foo.bar", nil)); got != -32601 {
		t.Errorf("unknown method: code %d, want -32601", got)
	}
	if got := errCode(t, c.call("Page.printToPDF", nil)); got != -32601 {
		t.Errorf("unsupported method: code %d, want -32601", got)
	}
	// "enable" / "disable" succeed for any domain, but only those.
	for _, m := range []string{"Page.enable", "Runtime.enable", "DOM.enable", "Network.enable", "Log.enable", "Whatever.disable"} {
		if r := c.result(m, nil); len(r) != 0 {
			t.Errorf("%s = %v, want {}", m, r)
		}
	}
	if got := errCode(t, c.call("Page.enableX", nil)); got != -32601 {
		t.Errorf("Page.enableX: code %d, want -32601", got)
	}
	if got := errCode(t, c.call(".enable", nil)); got != -32601 {
		t.Errorf(".enable: code %d, want -32601", got)
	}
}

func TestMessageValidation(t *testing.T) {
	c, _, _ := connectPage(t)
	send := func(raw string) map[string]any {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.c.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
			t.Fatal(err)
		}
		return c.read()
	}
	if got := errCode(t, send(`not json`)); got != -32700 {
		t.Errorf("garbage: code %d, want -32700", got)
	}
	if got := errCode(t, send(`{"method":"Page.enable"}`)); got != -32600 {
		t.Errorf("missing id: code %d, want -32600", got)
	}
	if got := errCode(t, send(`{"id":7,"method":"Page.navigate","params":"x"}`)); got != -32602 {
		t.Errorf("bad params: code %d, want -32602", got)
	}
	// A sessionId is accepted, ignored, and echoed back.
	m := send(`{"id":8,"method":"Browser.getVersion","sessionId":"S1"}`)
	if m["sessionId"] != "S1" || m["id"] != float64(8) || m["result"] == nil {
		t.Errorf("sessionId request = %v", m)
	}
}

// After close, a message arriving on a still-open WebSocket must not
// recreate the driver: http.Server.Shutdown leaves hijacked
// connections alone, so the server itself has to refuse (Codex Terra
// review, Issue #448).
func TestHandleMessageAfterCloseRefuses(t *testing.T) {
	_, srv := startServer(t)
	srv.mu.Lock()
	_ = srv.getDriver()
	srv.mu.Unlock()
	if srv.drv == nil {
		t.Fatal("driver was not created")
	}
	resp, _ := srv.handleMessage([]byte(`{"id":1,"method":"Browser.getVersion"}`))
	if resp.Error != nil {
		t.Fatalf("before close: %v", resp.Error)
	}
	srv.close()
	resp, _ = srv.handleMessage([]byte(`{"id":2,"method":"Browser.getVersion"}`))
	if resp.Error == nil {
		t.Fatal("after close: expected an error, got a result")
	}
	if srv.drv != nil {
		t.Fatal("after close: the driver was recreated")
	}
}

// Non-finite numbers cannot travel in JSON; CDP spells them as
// unserializableValue (Codex Terra review, Issue #448).
func TestRemoteObjectNonFinite(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		obj := remoteObject(v)
		if _, ok := obj["value"]; ok {
			t.Errorf("remoteObject(%v) carries a JSON value: %v", v, obj)
		}
		if _, ok := obj["unserializableValue"]; !ok {
			t.Errorf("remoteObject(%v) has no unserializableValue: %v", v, obj)
		}
	}
}

// sessionResult is callSession, failing the test unless it succeeds.
func (c *cdpClient) sessionResult(sessionID, method string, params map[string]any) map[string]any {
	c.t.Helper()
	m := c.callSession(sessionID, method, params)
	if m["error"] != nil {
		c.t.Fatalf("%s: unexpected error %v", method, m["error"])
	}
	if sessionID != "" && m["sessionId"] != sessionID {
		c.t.Fatalf("%s: response sessionId = %v, want %s", method, m["sessionId"], sessionID)
	}
	r, ok := m["result"].(map[string]any)
	if !ok {
		c.t.Fatalf("%s: no result object in %v", method, m)
	}
	return r
}

// browserClient connects to the browser endpoint.
func browserClient(t *testing.T) (*cdpClient, string) {
	t.Helper()
	port, _ := startServer(t)
	base := "http://127.0.0.1:" + port
	v := getObject(t, base+"/json/version", testToken)
	return dialCDP(t, v["webSocketDebuggerUrl"].(string)), base
}

func TestTargetGetBrowserContexts(t *testing.T) {
	c, _ := browserClient(t)
	r := c.result("Target.getBrowserContexts", nil)
	ids, ok := r["browserContextIds"].([]any)
	if !ok || len(ids) != 0 {
		t.Errorf("getBrowserContexts = %v, want an empty list", r)
	}
	cr := c.result("Target.createBrowserContext", nil)
	newID, _ := cr["browserContextId"].(string)
	if newID == "" {
		t.Errorf("createBrowserContext = %v", cr)
	}
	r = c.result("Target.getBrowserContexts", nil)
	if ids, _ := r["browserContextIds"].([]any); len(ids) != 1 || ids[0] != newID {
		t.Errorf("getBrowserContexts = %v, want [%s]", r, newID)
	}
	if r := c.result("Target.disposeBrowserContext", map[string]any{"browserContextId": "x"}); len(r) != 0 {
		t.Errorf("disposeBrowserContext = %v", r)
	}
	if r := c.result("Browser.close", nil); len(r) != 0 {
		t.Errorf("Browser.close = %v", r)
	}
}

// callConn sends one message through handleConnMessage on cs.
func callConn(t *testing.T, srv *server, cs *connState, method string, params map[string]any) (map[string]any, []event) {
	t.Helper()
	msg, err := json.Marshal(map[string]any{"id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	resp, events := srv.handleConnMessage(cs, msg)
	if resp.Error != nil {
		t.Fatalf("%s error: %+v", method, resp.Error)
	}
	r, _ := resp.Result.(map[string]any)
	return r, events
}

func countEvents(events []event, method string) int {
	n := 0
	for _, e := range events {
		if e.Method == method {
			n++
		}
	}
	return n
}

func TestTargetInfoHasBrowserContextID(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()
	want := srv.browserContextID
	if want == "" {
		t.Fatal("default browserContextID is empty")
	}
	check := func(what string, info any) {
		m, _ := info.(map[string]any)
		if m["browserContextId"] != want {
			t.Errorf("%s browserContextId = %v, want %q", what, m["browserContextId"], want)
		}
	}
	r, _ := callConn(t, srv, cs, "Target.getTargets", nil)
	check("getTargets", r["targetInfos"].([]any)[0])
	r, _ = callConn(t, srv, cs, "Target.getTargetInfo", map[string]any{"targetId": srv.pageID})
	check("getTargetInfo", r["targetInfo"])
	_, events := callConn(t, srv, cs, "Target.attachToTarget", map[string]any{"targetId": srv.pageID, "flatten": true})
	if len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
	check("attachedToTarget", events[0].Params.(map[string]any)["targetInfo"])
}

func TestBrowserContextLifecycle(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()
	r, _ := callConn(t, srv, cs, "Target.createBrowserContext", nil)
	id, _ := r["browserContextId"].(string)
	if id == "" {
		t.Fatalf("createBrowserContext = %v", r)
	}
	has := func() bool {
		r, _ := callConn(t, srv, cs, "Target.getBrowserContexts", nil)
		ids, _ := r["browserContextIds"].([]string)
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}
	if !has() {
		t.Error("created context missing from getBrowserContexts")
	}
	r, _ = callConn(t, srv, cs, "Target.getBrowserContexts", nil)
	if ids, _ := r["browserContextIds"].([]string); len(ids) != 1 {
		t.Errorf("getBrowserContexts = %v, want only the created id", r)
	}
	callConn(t, srv, cs, "Target.disposeBrowserContext", map[string]any{"browserContextId": id})
	if has() {
		t.Error("disposed context still listed")
	}
	// The default id is never listed.
	callConn(t, srv, cs, "Target.disposeBrowserContext", map[string]any{"browserContextId": srv.browserContextID})
	r, _ = callConn(t, srv, cs, "Target.getBrowserContexts", nil)
	if ids, _ := r["browserContextIds"].([]string); len(ids) != 0 {
		t.Errorf("getBrowserContexts = %v, want empty", r)
	}
}

func TestCreateTargetAutoAttachPreEvents(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()
	// Browser-level flatten auto-attach attaches at once; detach so that
	// createTarget sees a connection with no page session.
	_, evs := callConn(t, srv, cs, "Target.setAutoAttach", map[string]any{"autoAttach": true, "flatten": true})
	if len(evs) != 1 || len(cs.sessions) != 1 {
		t.Fatalf("setAutoAttach events = %+v, sessions = %v", evs, cs.sessions)
	}
	for sid := range cs.sessions {
		callConn(t, srv, cs, "Target.detachFromTarget", map[string]any{"sessionId": sid})
	}
	if len(cs.sessions) != 0 {
		t.Fatalf("sessions = %v, want none", cs.sessions)
	}
	r, events := callConn(t, srv, cs, "Target.createTarget", map[string]any{"url": "about:blank"})
	if r["targetId"] != srv.pageID {
		t.Errorf("targetId = %v", r["targetId"])
	}
	if countEvents(events, "Target.targetCreated") != 1 || countEvents(events, "Target.attachedToTarget") != 1 {
		t.Fatalf("events = %+v, want targetCreated + attachedToTarget", events)
	}
	for _, e := range events {
		if !e.pre {
			t.Errorf("event %s is not pre", e.Method)
		}
	}
	if events[0].Method != "Target.targetCreated" {
		t.Errorf("first event = %s, want targetCreated", events[0].Method)
	}
	sid, _ := events[1].Params.(map[string]any)["sessionId"].(string)
	if cs.sessions[sid] != srv.pageID {
		t.Errorf("session %q not registered: %v", sid, cs.sessions)
	}

	// Already attached: no duplicate attach.
	_, events = callConn(t, srv, cs, "Target.createTarget", map[string]any{"url": "about:blank"})
	if n := countEvents(events, "Target.attachedToTarget") + countEvents(events, "Target.targetCreated"); n != 0 {
		t.Errorf("second createTarget emitted %d attach events: %+v", n, events)
	}
}

// Without flatten, auto-attach and discover alone emit no pre events.
func TestCreateTargetNoPreEventsWithoutFlatten(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()
	callConn(t, srv, cs, "Target.setAutoAttach", map[string]any{"autoAttach": true, "flatten": false})
	callConn(t, srv, cs, "Target.setDiscoverTargets", map[string]any{"discover": true})
	_, events := callConn(t, srv, cs, "Target.createTarget", map[string]any{"url": "about:blank"})
	if n := countEvents(events, "Target.targetCreated") + countEvents(events, "Target.attachedToTarget"); n != 0 {
		t.Errorf("events = %+v, want no attach events", events)
	}
	if len(cs.sessions) != 0 {
		t.Errorf("sessions = %v, want none", cs.sessions)
	}
}

func TestCreateTargetBrowserContextID(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()
	msg, _ := json.Marshal(map[string]any{"id": 1, "method": "Target.createTarget", "params": map[string]any{"url": "about:blank", "browserContextId": "nope"}})
	resp, _ := srv.handleConnMessage(cs, msg)
	if resp.Error == nil || resp.Error.Code != -32000 {
		t.Errorf("unknown browserContextId: error = %+v, want -32000", resp.Error)
	}
	r, _ := callConn(t, srv, cs, "Target.createBrowserContext", nil)
	id, _ := r["browserContextId"].(string)
	r, _ = callConn(t, srv, cs, "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": id})
	if r["targetId"] != srv.pageID {
		t.Errorf("createTarget in a created context = %v", r)
	}
}

func TestCreateTargetWithoutDiscoverOrAutoAttach(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()
	_, events := callConn(t, srv, cs, "Target.createTarget", map[string]any{"url": "about:blank"})
	if len(events) != 0 || len(cs.sessions) != 0 {
		t.Errorf("events = %+v, sessions = %v, want none", events, cs.sessions)
	}
}

func TestPuppeteerStyleFlow(t *testing.T) {
	c, _ := browserClient(t)
	site := newTestSite(t)

	c.result("Target.setDiscoverTargets", map[string]any{"discover": true})
	created := c.event("Target.targetCreated")
	info, _ := created["targetInfo"].(map[string]any)
	if info == nil || info["type"] != "page" {
		t.Fatalf("targetCreated = %v", created)
	}
	targetID := info["targetId"].(string)

	if got := errCode(t, c.call("Target.attachToTarget", map[string]any{"targetId": "nope", "flatten": true})); got != -32000 {
		t.Errorf("attach unknown target: code %d, want -32000", got)
	}
	r := c.result("Target.attachToTarget", map[string]any{"targetId": targetID, "flatten": true})
	sid, _ := r["sessionId"].(string)
	if sid == "" {
		t.Fatalf("attachToTarget = %v", r)
	}
	att := c.event("Target.attachedToTarget")
	if att["sessionId"] != sid || att["waitingForDebugger"] != false {
		t.Errorf("attachedToTarget = %v", att)
	}

	c.sessionResult(sid, "Runtime.enable", nil)
	ctxEv := c.event("Runtime.executionContextCreated")
	ctx, _ := ctxEv["context"].(map[string]any)
	aux, _ := ctx["auxData"].(map[string]any)
	if ctx["id"] != float64(1) || aux["isDefault"] != true {
		t.Errorf("default context = %v", ctxEv)
	}

	tree := c.sessionResult(sid, "Page.getFrameTree", nil)
	frame := tree["frameTree"].(map[string]any)["frame"].(map[string]any)
	if frame["url"] != "about:blank" || frame["id"] != targetID {
		t.Errorf("initial frame = %v", frame)
	}

	if r := c.sessionResult(sid, "Runtime.runIfWaitingForDebugger", nil); len(r) != 0 {
		t.Errorf("runIfWaitingForDebugger = %v, want {}", r)
	}
	// Puppeteer registers its utility world before creating it.
	c.sessionResult(sid, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": "1", "worldName": "w"})
	world := c.sessionResult(sid, "Page.createIsolatedWorld", map[string]any{"frameId": targetID, "worldName": "w"})
	if world["executionContextId"] != float64(2) {
		t.Errorf("createIsolatedWorld = %v", world)
	}
	iso := c.event("Runtime.executionContextCreated")["context"].(map[string]any)
	if iso["id"] != float64(2) || iso["name"] != "w" || iso["auxData"].(map[string]any)["isDefault"] != false {
		t.Errorf("isolated context = %v", iso)
	}

	c.sessionResult(sid, "Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	c.event("Page.frameNavigated")
	c.event("Runtime.executionContextsCleared")
	c.event("Runtime.executionContextCreated")
	c.event("Page.loadEventFired")
	c.event("Page.frameStoppedLoading") // the last event of a navigation
	names := map[string]bool{}
	isoCount := 0
	for _, e := range c.events {
		if e["method"] == "Runtime.executionContextCreated" {
			cx, _ := e["params"].(map[string]any)["context"].(map[string]any)
			if cx["name"] == "w" && cx["id"] != world["executionContextId"] {
				isoCount++
			}
			// The pre-navigation default context was id 1; the new
			// document's default context must have a fresh id.
			if aux, _ := cx["auxData"].(map[string]any); aux["isDefault"] == true && cx["id"] == float64(1) {
				t.Errorf("default context after navigation reused id 1: %v", cx)
			}
		}
		if e["method"] == "Page.lifecycleEvent" {
			names[e["params"].(map[string]any)["name"].(string)] = true
			if e["sessionId"] != sid {
				t.Errorf("lifecycle event sessionId = %v, want %s", e["sessionId"], sid)
			}
		}
	}
	for _, n := range []string{"init", "domContentLoaded", "load", "networkIdle"} {
		if !names[n] {
			t.Errorf("lifecycle event %q missing (got %v)", n, names)
		}
	}
	if isoCount != 1 {
		t.Errorf("isolated world recreated with a fresh id %d times after navigation, want 1", isoCount)
	}

	ev := c.sessionResult(sid, "Runtime.evaluate", map[string]any{"expression": "document.title", "contextId": 1, "returnByValue": true})
	if got := ev["result"].(map[string]any)["value"]; got != "Page A" {
		t.Errorf("document.title = %v, want Page A", got)
	}

	if r := c.result("Target.getTargetInfo", map[string]any{"targetId": targetID}); r["targetInfo"] == nil {
		t.Errorf("getTargetInfo = %v", r)
	}
	if got := errCode(t, c.call("Target.getTargetInfo", map[string]any{"targetId": "nope"})); got != -32000 {
		t.Errorf("getTargetInfo unknown: code %d", got)
	}

	// Detach succeeds; later calls on the old sessionId are still
	// accepted and echoed (documented leniency).
	if r := c.result("Target.detachFromTarget", map[string]any{"sessionId": sid}); len(r) != 0 {
		t.Errorf("detachFromTarget = %v", r)
	}
	c.sessionResult(sid, "Browser.getVersion", nil)
}

func TestSetAutoAttachFlatten(t *testing.T) {
	c, _ := browserClient(t)
	c.result("Target.setAutoAttach", map[string]any{"autoAttach": true, "flatten": true, "waitForDebuggerOnStart": false})
	if att := c.event("Target.attachedToTarget"); att["sessionId"] == nil || att["sessionId"] == "" {
		t.Errorf("attachedToTarget = %v", att)
	}
}

// TestSetAutoAttachFlattenTransition: a non-flatten setAutoAttach attaches
// nothing, a later flatten one attaches once, and repeating it does not
// attach again.
func TestSetAutoAttachFlattenTransition(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()
	attached := func(params map[string]any) int {
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		srv.mu.Lock()
		defer srv.mu.Unlock()
		_, events, rerr := srv.dispatch(cs, "", "Target.setAutoAttach", raw)
		if rerr != nil {
			t.Fatalf("setAutoAttach: %v", rerr)
		}
		n := 0
		for _, e := range events {
			if e.Method == "Target.attachedToTarget" {
				n++
			}
		}
		return n
	}
	if n := attached(map[string]any{"autoAttach": true, "flatten": false}); n != 0 {
		t.Errorf("non-flatten setAutoAttach emitted %d attachedToTarget, want 0", n)
	}
	if n := attached(map[string]any{"autoAttach": true, "flatten": true}); n != 1 {
		t.Errorf("flatten setAutoAttach emitted %d attachedToTarget, want 1", n)
	}
	if n := attached(map[string]any{"autoAttach": true, "flatten": true}); n != 0 {
		t.Errorf("repeated setAutoAttach emitted %d attachedToTarget, want 0", n)
	}
}

func TestPageStubsAndLayoutMetrics(t *testing.T) {
	c, _, _ := connectPage(t)
	for _, m := range []string{
		"Page.setLifecycleEventsEnabled", "Page.setBypassCSP", "Page.removeScriptToEvaluateOnNewDocument",
		"Emulation.setDeviceMetricsOverride", "Emulation.setTouchEmulationEnabled", "Emulation.setEmulatedMedia",
		"Emulation.setFocusEmulationEnabled", "Emulation.setVisibleSize", "Network.setCacheDisabled",
		"Network.setBypassServiceWorker", "Security.setIgnoreCertificateErrors", "Target.setRemoteLocations",
		"Browser.setDownloadBehavior", "Log.clear", "Runtime.discardConsoleEntries",
	} {
		if r := c.result(m, nil); len(r) != 0 {
			t.Errorf("%s = %v, want {}", m, r)
		}
	}
	if r := c.result("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": "1"}); r["identifier"] != "asagao-1" {
		t.Errorf("addScriptToEvaluateOnNewDocument = %v", r)
	}
	r := c.result("Page.getLayoutMetrics", nil)
	for _, k := range []string{"layoutViewport", "visualViewport", "contentSize", "cssLayoutViewport", "cssVisualViewport", "cssContentSize"} {
		if _, ok := r[k].(map[string]any); !ok {
			t.Errorf("getLayoutMetrics: %s missing in %v", k, r)
		}
	}
	if r["layoutViewport"].(map[string]any)["clientWidth"] != float64(800) {
		t.Errorf("layoutViewport = %v", r["layoutViewport"])
	}
}

// TestAttachToTargetRegistersSession pins the session registration that
// dispatch's leniency about unknown sessionIds would otherwise hide.
func TestAttachToTargetRegistersSession(t *testing.T) {
	_, srv := startServer(t)
	cs := newConnState()

	msg, err := json.Marshal(map[string]any{
		"id":     1,
		"method": "Target.attachToTarget",
		"params": map[string]any{"targetId": srv.pageID, "flatten": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, events := srv.handleConnMessage(cs, msg)
	if resp.Error != nil {
		t.Fatalf("attachToTarget error: %+v", resp.Error)
	}
	result, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result = %#v, want map", resp.Result)
	}
	sessionID, _ := result["sessionId"].(string)
	if sessionID == "" {
		t.Fatalf("sessionId missing in %v", result)
	}
	if got := cs.sessions[sessionID]; got != srv.pageID {
		t.Errorf("cs.sessions[%q] = %q, want %q", sessionID, got, srv.pageID)
	}
	attached := false
	for _, ev := range events {
		if ev.Method == "Target.attachedToTarget" {
			attached = true
		}
	}
	if !attached {
		t.Errorf("events = %+v, want Target.attachedToTarget", events)
	}

	msg, err = json.Marshal(map[string]any{
		"id":     2,
		"method": "Target.detachFromTarget",
		"params": map[string]any{"sessionId": sessionID},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, _ = srv.handleConnMessage(cs, msg)
	if resp.Error != nil {
		t.Fatalf("detachFromTarget error: %+v", resp.Error)
	}
	if _, still := cs.sessions[sessionID]; still {
		t.Errorf("session %q still registered after detach", sessionID)
	}
}

func TestJSONNewActivateClose(t *testing.T) {
	port, srv := startServer(t)
	site := newTestSite(t)
	base := "http://127.0.0.1:" + port
	aURL := site.URL + "/a.html"
	bURL := site.URL + "/b.html"

	status, _ := httpGet(t, base+"/json/new", "", "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("GET /json/new without token: status %d, want %d", status, http.StatusUnauthorized)
	}

	got := getObject(t, base+"/json/new?url="+aURL, testToken)
	if got["id"] != srv.pageID {
		t.Fatalf("GET /json/new: id %v, want %q", got["id"], srv.pageID)
	}
	if got["title"] != "Page A" {
		t.Fatalf("GET /json/new: title %v, want Page A", got["title"])
	}
	if got["url"] != aURL {
		t.Fatalf("GET /json/new: url %v, want %q", got["url"], aURL)
	}
	wsURL, _ := got["webSocketDebuggerUrl"].(string)
	if !strings.Contains(wsURL, "/devtools/page/"+srv.pageID) {
		t.Fatalf("GET /json/new: webSocketDebuggerUrl %q, want the page endpoint", wsURL)
	}

	// PUT is the verb Chrome requires for /json/new; it must work too.
	req, err := http.NewRequest(http.MethodPut, base+"/json/new?url="+bURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var putGot map[string]any
	decodeErr := json.NewDecoder(resp.Body).Decode(&putGot)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /json/new: status %d, want %d", resp.StatusCode, http.StatusOK)
	}
	if decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if putGot["title"] != "Page B" {
		t.Fatalf("PUT /json/new: title %v, want Page B", putGot["title"])
	}

	got = getObject(t, base+"/json/new", testToken)
	if got["title"] != "Page B" {
		t.Fatalf("GET /json/new without url: title %v, want Page B (no navigation)", got["title"])
	}

	status, _ = httpGet(t, base+"/json/new?url=file:///etc/passwd", testToken, "", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("GET /json/new with a file URL: status %d, want %d", status, http.StatusBadRequest)
	}

	status, body := httpGet(t, base+"/json/activate/"+srv.pageID, testToken, "", nil)
	if status != http.StatusOK || string(body) != "Target activated" {
		t.Fatalf("GET /json/activate/<id>: status %d body %q, want 200 %q", status, body, "Target activated")
	}
	status, _ = httpGet(t, base+"/json/activate/DEADBEEF", testToken, "", nil)
	if status != http.StatusNotFound {
		t.Fatalf("GET /json/activate/<unknown>: status %d, want %d", status, http.StatusNotFound)
	}
	status, _ = httpGet(t, base+"/json/close/DEADBEEF", testToken, "", nil)
	if status != http.StatusNotFound {
		t.Fatalf("GET /json/close/<unknown>: status %d, want %d", status, http.StatusNotFound)
	}

	status, body = httpGet(t, base+"/json/close/"+srv.pageID, testToken, "", nil)
	if status != http.StatusOK || string(body) != "Target closed" {
		t.Fatalf("GET /json/close/<id>: status %d body %q, want 200 %q", status, body, "Target closed")
	}
	status, body = httpGet(t, base+"/json/list", testToken, "", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /json/list after close: status %d, want %d", status, http.StatusOK)
	}
	var targets []map[string]any
	if err := json.Unmarshal(body, &targets); err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0]["url"] != "about:blank" || targets[0]["title"] != "" {
		t.Fatalf("GET /json/list after close: %v, want one about:blank target", targets)
	}

	// The target stays usable after a close.
	got = getObject(t, base+"/json/new?url="+aURL, testToken)
	if got["title"] != "Page A" {
		t.Fatalf("GET /json/new after close: title %v, want Page A", got["title"])
	}
}

func TestNavigateAboutBlank(t *testing.T) {
	site := newTestSite(t)
	c, base, srv := connectPage(t)

	c.result("Page.navigate", map[string]any{"url": site.URL + "/a.html"})
	c.event("Page.frameNavigated")
	c.event("Page.loadEventFired")

	r := c.result("Page.navigate", map[string]any{"url": "about:blank"})
	if _, bad := r["errorText"]; bad {
		t.Errorf("Page.navigate(about:blank): unexpected errorText: %v", r)
	}
	if r["frameId"] != srv.pageID {
		t.Errorf("frameId = %v, want %s", r["frameId"], srv.pageID)
	}
	nav := c.event("Page.frameNavigated")
	frame, _ := nav["frame"].(map[string]any)
	if frame["url"] != "about:blank" {
		t.Errorf("Page.frameNavigated frame = %v, want url about:blank", frame)
	}
	c.event("Page.loadEventFired")

	info := c.result("Target.getTargets", nil)["targetInfos"].([]any)[0].(map[string]any)
	if info["title"] != "" || info["url"] != "about:blank" {
		t.Errorf("targetInfo after about:blank = %v", info)
	}
	if l := httpGetList(t, base+"/json/list", testToken)[0]; l["url"] != "about:blank" {
		t.Errorf("/json/list after about:blank = %v", l)
	}

	// Scripts run on the blank document.
	res := c.result("Runtime.evaluate", map[string]any{"expression": "1+1", "returnByValue": true})["result"].(map[string]any)
	if res["value"] != float64(2) {
		t.Errorf("evaluate on about:blank = %v, want 2", res)
	}

	// createTarget with an http(s) URL navigates the one tab. With
	// about:blank it deliberately does not: that is the "new page"
	// call Puppeteer and Playwright make, and navigating there
	// would blank the shared tab and emit navigation events the
	// clients do not expect (see TestCreateTargetAutoAttachPreEvents).
	c.result("Target.createTarget", map[string]any{"url": site.URL + "/b.html"})
	info = c.result("Target.getTargets", nil)["targetInfos"].([]any)[0].(map[string]any)
	if info["title"] != "Page B" {
		t.Errorf("targetInfo after createTarget(b.html) = %v", info)
	}
	c.result("Target.createTarget", map[string]any{"url": "about:blank"})
	info = c.result("Target.getTargets", nil)["targetInfos"].([]any)[0].(map[string]any)
	if info["title"] != "Page B" {
		t.Errorf("targetInfo after createTarget(about:blank) = %v, want the tab left as Page B", info)
	}
	// The skip is case-insensitive, like the navigate guard: an
	// "ABOUT:BLANK" createTarget must not blank the tab either.
	c.result("Target.createTarget", map[string]any{"url": "ABOUT:BLANK"})
	info = c.result("Target.getTargets", nil)["targetInfos"].([]any)[0].(map[string]any)
	if info["title"] != "Page B" {
		t.Errorf("targetInfo after createTarget(ABOUT:BLANK) = %v, want the tab left as Page B", info)
	}

	// Reloading the blank page works and stays on about:blank.
	c.result("Page.navigate", map[string]any{"url": "about:blank"})
	c.event("Page.frameNavigated")
	c.event("Page.loadEventFired")
	c.result("Page.reload", nil)
	nav = c.event("Page.frameNavigated")
	frame, _ = nav["frame"].(map[string]any)
	if frame["url"] != "about:blank" {
		t.Errorf("Page.frameNavigated after reload = %v, want url about:blank", frame)
	}
	c.event("Page.loadEventFired")
}
