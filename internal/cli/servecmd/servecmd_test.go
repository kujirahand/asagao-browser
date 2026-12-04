//go:build asagao_js

package servecmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

const testToken = "test-token-0123456789"

// testSite is the local site the protocol E2E drives: a login form
// (which also sets a cookie), a keys page recording keydown events,
// and a multipart upload form.
type testSite struct {
	srv *httptest.Server

	mu          sync.Mutex
	loginBodies []string
	uploadName  string
	uploadBody  string
}

func page(title, body string) string {
	return "<!DOCTYPE html><html><head><title>" + title + "</title></head><body>" + body + "</body></html>"
}

func newTestSite(t *testing.T) *testSite {
	t.Helper()
	s := &testSite{}
	mux := http.NewServeMux()
	mux.HandleFunc("/login.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Login", `
<form id="login" method="post" action="/login">
<label>User <input type="text" name="user"></label>
<label>Pass <input type="password" name="pass"></label>
<button type="submit">Sign in</button>
</form>`))
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		vals, _ := url.ParseQuery(string(body))
		s.mu.Lock()
		s.loginBodies = append(s.loginBodies, string(body))
		s.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "abc123", Path: "/"})
		http.Redirect(w, r, "/home?user="+url.QueryEscape(vals.Get("user")), http.StatusFound)
	})
	mux.HandleFunc("/home", func(w http.ResponseWriter, r *http.Request) {
		user := r.URL.Query().Get("user")
		fmt.Fprint(w, page("Home", `<p class="welcome">ようこそ `+user+` さん</p>
<ul><li>one</li><li>two</li><li>three</li></ul>
<a href="/other">Exact Link</a>`))
	})
	mux.HandleFunc("/other", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Other", `<p>other page</p>`))
	})
	mux.HandleFunc("/keys.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Keys", `
<input type="text" id="k" name="k">
<input type="text" id="k2" name="k2">
<div id="log"></div>
<script>
window.__keys = [];
var k = document.getElementById('k');
k.addEventListener('keydown', function (ev) {
  window.__keys.push(ev.key);
  document.getElementById('log').textContent = window.__keys.join(',');
});
</script>`))
	})
	mux.HandleFunc("/deep/set", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "deep", Value: "1", Path: "/deep"})
		fmt.Fprint(w, page("Set", `<p>set</p>`))
	})
	mux.HandleFunc("/deep/sub/page", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Deep", `<p>deep page</p>`))
	})
	mux.HandleFunc("/upload.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, page("Upload", `
<form method="post" action="/upload" enctype="multipart/form-data">
<input type="file" name="f">
<button type="submit">Send</button>
</form>`))
	})
	mux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err == nil && r.MultipartForm != nil {
			if fhs := r.MultipartForm.File["f"]; len(fhs) > 0 {
				f, _ := fhs[0].Open()
				if f != nil {
					b, _ := io.ReadAll(f)
					f.Close()
					s.mu.Lock()
					s.uploadName = fhs[0].Filename
					s.uploadBody = string(b)
					s.mu.Unlock()
				}
			}
		}
		fmt.Fprint(w, page("Uploaded", `<p>uploaded</p>`))
	})
	s.srv = httptest.NewServer(mux)
	t.Cleanup(s.srv.Close)
	return s
}

func (s *testSite) url(path string) string { return s.srv.URL + path }

// startServer runs the WebDriver handler on a real loopback port
// (the Host check needs the real port) and returns its base URL.
func startServer(t *testing.T) string {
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
	return "http://127.0.0.1:" + port
}

// wd performs one WebDriver request and returns the HTTP status
// and the decoded "value".
func wd(t *testing.T, method, rawurl, token string, body any) (int, any) {
	t.Helper()
	status, resp := wdRaw(t, method, rawurl, token, nil, body)
	var decoded struct {
		Value any `json:"value"`
	}
	if err := json.Unmarshal(resp, &decoded); err != nil {
		t.Fatalf("%s %s: response is not WebDriver JSON: %s", method, rawurl, resp)
	}
	return status, decoded.Value
}

func wdRaw(t *testing.T, method, rawurl, token string, headers map[string]string, body any) (int, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, rawurl, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		if k == "Host" {
			req.Host = v // the transport ignores a Host header
			continue
		}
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

// newSession creates a session and returns its id.
func newSession(t *testing.T, base string) string {
	t.Helper()
	status, v := wd(t, http.MethodPost, base+"/session", testToken, map[string]any{
		"capabilities": map[string]any{"alwaysMatch": map[string]any{"browserName": "asagao"}},
	})
	if status != http.StatusOK {
		t.Fatalf("new session: status %d, value %v", status, v)
	}
	m, ok := v.(map[string]any)
	if !ok || m["sessionId"] == "" {
		t.Fatalf("new session: unexpected value %v", v)
	}
	return m["sessionId"].(string)
}

func sessURL(base, sid, rest string) string {
	return base + "/session/" + sid + rest
}

// findOne finds one element and returns its reference id.
func findOne(t *testing.T, base, sid, using, value string) string {
	t.Helper()
	status, v := wd(t, http.MethodPost, sessURL(base, sid, "/element"), testToken, map[string]any{
		"using": using, "value": value,
	})
	if status != http.StatusOK {
		t.Fatalf("find %s=%q: status %d, value %v", using, value, status, v)
	}
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("find: unexpected value %v", v)
	}
	id, _ := m[elementKey].(string)
	if id == "" {
		t.Fatalf("find: no element reference in %v", v)
	}
	return id
}

func errName(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	s, _ := m["error"].(string)
	return s
}

func TestWebDriverLoginE2E(t *testing.T) {
	site := newTestSite(t)
	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)

	// Navigate to the login page.
	status, _ := wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{
		"url": site.url("/login.html"),
	})
	if status != http.StatusOK {
		t.Fatalf("navigate: status %d", status)
	}
	_, title := wd(t, http.MethodGet, sessURL(base, sid, "/title"), testToken, nil)
	if title != "Login" {
		t.Fatalf("title = %v, want Login", title)
	}

	// Fill and submit the form.
	user := findOne(t, base, sid, "css selector", "input[name=user]")
	pass := findOne(t, base, sid, "css selector", "input[name=pass]")
	btn := findOne(t, base, sid, "css selector", "button[type=submit]")
	wd(t, http.MethodPost, sessURL(base, sid, "/element/"+user+"/value"), testToken, map[string]any{"text": "alice"})
	wd(t, http.MethodPost, sessURL(base, sid, "/element/"+pass+"/value"), testToken, map[string]any{"text": "s3cret"})
	status, _ = wd(t, http.MethodPost, sessURL(base, sid, "/element/"+btn+"/click"), testToken, nil)
	if status != http.StatusOK {
		t.Fatalf("click submit: status %d", status)
	}
	_, cur := wd(t, http.MethodGet, sessURL(base, sid, "/url"), testToken, nil)
	if !strings.Contains(fmt.Sprint(cur), "/home?user=alice") {
		t.Fatalf("after login url = %v", cur)
	}
	welcome := findOne(t, base, sid, "css selector", ".welcome")
	_, txt := wd(t, http.MethodGet, sessURL(base, sid, "/element/"+welcome+"/text"), testToken, nil)
	if txt != "ようこそ alice さん" {
		t.Fatalf("welcome text = %v", txt)
	}

	// Find by link text and follow it, then go back.
	link := findOne(t, base, sid, "link text", "Exact Link")
	wd(t, http.MethodPost, sessURL(base, sid, "/element/"+link+"/click"), testToken, nil)
	_, title = wd(t, http.MethodGet, sessURL(base, sid, "/title"), testToken, nil)
	if title != "Other" {
		t.Fatalf("after link title = %v", title)
	}
	wd(t, http.MethodPost, sessURL(base, sid, "/back"), testToken, nil)
	_, title = wd(t, http.MethodGet, sessURL(base, sid, "/title"), testToken, nil)
	if title != "Home" {
		t.Fatalf("after back title = %v", title)
	}
	wd(t, http.MethodPost, sessURL(base, sid, "/forward"), testToken, nil)
	_, title = wd(t, http.MethodGet, sessURL(base, sid, "/title"), testToken, nil)
	if title != "Other" {
		t.Fatalf("after forward title = %v", title)
	}
	wd(t, http.MethodPost, sessURL(base, sid, "/refresh"), testToken, nil)

	// Page source and screenshot.
	_, src := wd(t, http.MethodGet, sessURL(base, sid, "/source"), testToken, nil)
	if !strings.Contains(fmt.Sprint(src), "other page") {
		t.Fatalf("source does not contain the page text: %v", src)
	}
	_, shot := wd(t, http.MethodGet, sessURL(base, sid, "/screenshot"), testToken, nil)
	png, err := base64.StdEncoding.DecodeString(fmt.Sprint(shot))
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("screenshot is not base64 PNG (err=%v)", err)
	}

	// Timeouts round-trip.
	wd(t, http.MethodPost, sessURL(base, sid, "/timeouts"), testToken, map[string]any{"implicit": 250})
	_, tos := wd(t, http.MethodGet, sessURL(base, sid, "/timeouts"), testToken, nil)
	tm, _ := tos.(map[string]any)
	if tm["implicit"] != float64(250) {
		t.Fatalf("timeouts = %v, want implicit 250", tos)
	}
}

func TestWebDriverExecuteScriptElements(t *testing.T) {
	site := newTestSite(t)
	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/home?user=bob")})

	// Scalar result.
	_, v := wd(t, http.MethodPost, sessURL(base, sid, "/execute/sync"), testToken, map[string]any{
		"script": "return document.querySelectorAll('li').length;", "args": []any{},
	})
	if v != float64(3) {
		t.Fatalf("script result = %v, want 3", v)
	}

	// Element argument in, element result out.
	welcome := findOne(t, base, sid, "css selector", ".welcome")
	_, v = wd(t, http.MethodPost, sessURL(base, sid, "/execute/sync"), testToken, map[string]any{
		"script": "return arguments[0].textContent;",
		"args":   []any{map[string]any{elementKey: welcome}},
	})
	if v != "ようこそ bob さん" {
		t.Fatalf("element arg script result = %v", v)
	}
	_, v = wd(t, http.MethodPost, sessURL(base, sid, "/execute/sync"), testToken, map[string]any{
		"script": "return document.querySelector('.welcome');", "args": []any{},
	})
	m, ok := v.(map[string]any)
	if !ok || m[elementKey] == "" {
		t.Fatalf("element result = %v, want a reference", v)
	}
	_, txt := wd(t, http.MethodGet, sessURL(base, sid, "/element/"+fmt.Sprint(m[elementKey])+"/text"), testToken, nil)
	if txt != "ようこそ bob さん" {
		t.Fatalf("returned element text = %v", txt)
	}

	// The same element returned twice resolves both entries, and
	// elements nested in returned objects convert too.
	_, v = wd(t, http.MethodPost, sessURL(base, sid, "/execute/sync"), testToken, map[string]any{
		"script": "var e = document.querySelector('.welcome'); return [e, e];", "args": []any{},
	})
	arr, _ := v.([]any)
	if len(arr) != 2 {
		t.Fatalf("duplicate element result = %v", v)
	}
	id0, _ := arr[0].(map[string]any)[elementKey].(string)
	id1, _ := arr[1].(map[string]any)[elementKey].(string)
	if id0 == "" || id0 != id1 {
		t.Fatalf("duplicate element ids = %q, %q", id0, id1)
	}
	_, v = wd(t, http.MethodPost, sessURL(base, sid, "/execute/sync"), testToken, map[string]any{
		"script": "return {el: document.querySelector('.welcome')};", "args": []any{},
	})
	obj, _ := v.(map[string]any)
	nested, _ := obj["el"].(map[string]any)
	if nested[elementKey] != id0 {
		t.Fatalf("nested element result = %v, want the same reference", v)
	}

	// A throwing script is a javascript error.
	status, v := wd(t, http.MethodPost, sessURL(base, sid, "/execute/sync"), testToken, map[string]any{
		"script": "throw new Error('boom');", "args": []any{},
	})
	if status != http.StatusInternalServerError || errName(v) != "javascript error" {
		t.Fatalf("throwing script: status %d value %v", status, v)
	}
}

func TestWebDriverSecurity(t *testing.T) {
	base := startServer(t)

	// No token → 401.
	status, _ := wdRaw(t, http.MethodGet, base+"/status", "", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("no token: status %d, want 401", status)
	}
	// Wrong token → 401.
	status, _ = wdRaw(t, http.MethodGet, base+"/status", "wrong-token", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong token: status %d, want 401", status)
	}
	// Origin header → 403 even with the token.
	status, _ = wdRaw(t, http.MethodGet, base+"/status", testToken, map[string]string{"Origin": "http://evil.example"}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("origin: status %d, want 403", status)
	}
	// Foreign Host header → 403 (DNS rebinding).
	status, _ = wdRaw(t, http.MethodGet, base+"/status", testToken, map[string]string{"Host": "evil.example:1234"}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("foreign host: status %d, want 403", status)
	}
	// Right host, wrong port → 403.
	status, _ = wdRaw(t, http.MethodGet, base+"/status", testToken, map[string]string{"Host": "127.0.0.1:1"}, nil)
	if status != http.StatusForbidden {
		t.Fatalf("wrong port host: status %d, want 403", status)
	}
	// Path-prefix token works (clients that cannot set headers).
	status, v := wd(t, http.MethodGet, base+"/wd/"+testToken+"/status", "", nil)
	if status != http.StatusOK {
		t.Fatalf("path token: status %d value %v", status, v)
	}
	// No CORS headers are emitted.
	_, resp := wdRaw(t, http.MethodGet, base+"/status", testToken, nil, nil)
	_ = resp
	req, _ := http.NewRequest(http.MethodGet, base+"/status", nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	httpResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer httpResp.Body.Close()
	if h := httpResp.Header.Get("Access-Control-Allow-Origin"); h != "" {
		t.Fatalf("CORS header emitted: %q", h)
	}
}

func TestWebDriverSessionRules(t *testing.T) {
	base := startServer(t)
	sid := newSession(t, base)

	// A second session is refused.
	status, v := wd(t, http.MethodPost, base+"/session", testToken, map[string]any{})
	if status != http.StatusInternalServerError || errName(v) != "session not created" {
		t.Fatalf("second session: status %d value %v", status, v)
	}
	// An unknown session id is refused.
	status, v = wd(t, http.MethodGet, base+"/session/does-not-exist/title", testToken, nil)
	if status != http.StatusNotFound || errName(v) != "invalid session id" {
		t.Fatalf("unknown session: status %d value %v", status, v)
	}
	// After deleting, a new session can be created.
	wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)
	sid2 := newSession(t, base)
	wd(t, http.MethodDelete, sessURL(base, sid2, ""), testToken, nil)
}

func TestWebDriverStaleAndErrors(t *testing.T) {
	site := newTestSite(t)
	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/login.html")})
	user := findOne(t, base, sid, "css selector", "input[name=user]")

	// After a full navigation the old reference is stale.
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/home?user=x")})
	status, v := wd(t, http.MethodGet, sessURL(base, sid, "/element/"+user+"/text"), testToken, nil)
	if status != http.StatusNotFound || errName(v) != "stale element reference" {
		t.Fatalf("stale: status %d value %v", status, v)
	}
	// An unknown reference is stale too.
	status, v = wd(t, http.MethodGet, sessURL(base, sid, "/element/00000000-0000-4000-8000-000000000000/text"), testToken, nil)
	if status != http.StatusNotFound || errName(v) != "stale element reference" {
		t.Fatalf("unknown element: status %d value %v", status, v)
	}
	// Missing element → no such element.
	status, v = wd(t, http.MethodPost, sessURL(base, sid, "/element"), testToken, map[string]any{
		"using": "css selector", "value": ".does-not-exist",
	})
	if status != http.StatusNotFound || errName(v) != "no such element" {
		t.Fatalf("missing element: status %d value %v", status, v)
	}
	// xpath is refused as an invalid argument.
	status, v = wd(t, http.MethodPost, sessURL(base, sid, "/element"), testToken, map[string]any{
		"using": "xpath", "value": "//p",
	})
	if status != http.StatusBadRequest || errName(v) != "invalid argument" {
		t.Fatalf("xpath: status %d value %v", status, v)
	}
	// A selector the engine cannot compile → invalid selector.
	status, v = wd(t, http.MethodPost, sessURL(base, sid, "/element"), testToken, map[string]any{
		"using": "css selector", "value": ":::bogus",
	})
	if status != http.StatusBadRequest || errName(v) != "invalid selector" {
		t.Fatalf("bad selector: status %d value %v", status, v)
	}
	// Local files cannot be navigated to over serve.
	status, v = wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{
		"url": "file:///etc/passwd",
	})
	if status != http.StatusBadRequest || errName(v) != "invalid argument" {
		t.Fatalf("file navigation: status %d value %v", status, v)
	}
}

func TestWebDriverCookies(t *testing.T) {
	site := newTestSite(t)
	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)

	// Log in: the /login response sets the session cookie.
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/login.html")})
	user := findOne(t, base, sid, "css selector", "input[name=user]")
	btn := findOne(t, base, sid, "css selector", "button[type=submit]")
	wd(t, http.MethodPost, sessURL(base, sid, "/element/"+user+"/value"), testToken, map[string]any{"text": "carol"})
	wd(t, http.MethodPost, sessURL(base, sid, "/element/"+btn+"/click"), testToken, nil)

	_, v := wd(t, http.MethodGet, sessURL(base, sid, "/cookie"), testToken, nil)
	list, _ := v.([]any)
	found := false
	for _, item := range list {
		if m, _ := item.(map[string]any); m["name"] == "session" && m["value"] == "abc123" {
			found = true
		}
	}
	if !found {
		t.Fatalf("cookies after login = %v, want the session cookie", v)
	}
	// Named cookie.
	_, v = wd(t, http.MethodGet, sessURL(base, sid, "/cookie/session"), testToken, nil)
	if m, _ := v.(map[string]any); m["value"] != "abc123" {
		t.Fatalf("named cookie = %v", v)
	}
	// Add, read back, delete.
	wd(t, http.MethodPost, sessURL(base, sid, "/cookie"), testToken, map[string]any{
		"cookie": map[string]any{"name": "extra", "value": "yes"},
	})
	_, v = wd(t, http.MethodGet, sessURL(base, sid, "/cookie/extra"), testToken, nil)
	if m, _ := v.(map[string]any); m["value"] != "yes" {
		t.Fatalf("added cookie = %v", v)
	}
	wd(t, http.MethodDelete, sessURL(base, sid, "/cookie/extra"), testToken, nil)
	status, v := wd(t, http.MethodGet, sessURL(base, sid, "/cookie/extra"), testToken, nil)
	if status != http.StatusBadRequest || errName(v) != "invalid argument" {
		t.Fatalf("deleted cookie read: status %d value %v", status, v)
	}
	// A cookie for a foreign domain is refused.
	status, v = wd(t, http.MethodPost, sessURL(base, sid, "/cookie"), testToken, map[string]any{
		"cookie": map[string]any{"name": "bad", "value": "x", "domain": "other.test"},
	})
	if status != http.StatusBadRequest || errName(v) != "invalid cookie domain" {
		t.Fatalf("foreign-domain cookie: status %d value %v", status, v)
	}
	// Delete all.
	wd(t, http.MethodDelete, sessURL(base, sid, "/cookie"), testToken, nil)
	_, v = wd(t, http.MethodGet, sessURL(base, sid, "/cookie"), testToken, nil)
	if list, _ := v.([]any); len(list) != 0 {
		t.Fatalf("cookies after delete all = %v", v)
	}

	// A cookie set with Path=/deep is deleted while the current
	// page is deeper (/deep/sub/page): every ancestor path of the
	// URL is expired, not just "/" and the default path.
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/deep/set")})
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/deep/sub/page")})
	wd(t, http.MethodDelete, sessURL(base, sid, "/cookie/deep"), testToken, nil)
	status, v = wd(t, http.MethodGet, sessURL(base, sid, "/cookie/deep"), testToken, nil)
	if status != http.StatusBadRequest || errName(v) != "invalid argument" {
		t.Fatalf("deep cookie after delete: status %d value %v", status, v)
	}
}

func TestWebDriverKeys(t *testing.T) {
	site := newTestSite(t)
	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/keys.html")})
	k := findOne(t, base, sid, "css selector", "#k")

	send := func(text string) {
		t.Helper()
		status, v := wd(t, http.MethodPost, sessURL(base, sid, "/element/"+k+"/value"), testToken, map[string]any{"text": text})
		if status != http.StatusOK {
			t.Fatalf("sendKeys %q: status %d value %v", text, status, v)
		}
	}
	value := func() string {
		t.Helper()
		_, v := wd(t, http.MethodGet, sessURL(base, sid, "/element/"+k+"/property/value"), testToken, nil)
		s, _ := v.(string)
		return s
	}
	send("abc")
	if got := value(); got != "abc" {
		t.Fatalf("value = %q, want abc", got)
	}
	send("\uE003") // Backspace
	if got := value(); got != "ab" {
		t.Fatalf("after Backspace value = %q, want ab", got)
	}
	send("\uE012") // ArrowLeft: key event only
	_, v := wd(t, http.MethodPost, sessURL(base, sid, "/execute/sync"), testToken, map[string]any{
		"script": "return window.__keys.join(',');", "args": []any{},
	})
	if v != "Backspace,ArrowLeft" {
		t.Fatalf("recorded keys = %v, want Backspace,ArrowLeft", v)
	}
	if got := value(); got != "ab" {
		t.Fatalf("after ArrowLeft value = %q, want ab", got)
	}
	// Tab moves focus: text after a Tab lands in the next field.
	send("\uE004xy")
	k2 := findOne(t, base, sid, "css selector", "#k2")
	_, v = wd(t, http.MethodGet, sessURL(base, sid, "/element/"+k2+"/property/value"), testToken, nil)
	if v != "xy" {
		t.Fatalf("second field after Tab+type = %v, want xy", v)
	}
	if got := value(); got != "ab" {
		t.Fatalf("first field after Tab+type = %q, want ab (unchanged)", got)
	}
}

func TestWebDriverFileInput(t *testing.T) {
	site := newTestSite(t)
	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)
	wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": site.url("/upload.html")})

	path := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(path, []byte("file-contents-123"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := findOne(t, base, sid, "css selector", "input[type=file]")
	status, v := wd(t, http.MethodPost, sessURL(base, sid, "/element/"+f+"/value"), testToken, map[string]any{"text": path})
	if status != http.StatusOK {
		t.Fatalf("file sendKeys: status %d value %v", status, v)
	}
	btn := findOne(t, base, sid, "css selector", "button[type=submit]")
	wd(t, http.MethodPost, sessURL(base, sid, "/element/"+btn+"/click"), testToken, nil)
	site.mu.Lock()
	name, body := site.uploadName, site.uploadBody
	site.mu.Unlock()
	if name != "hello.txt" || body != "file-contents-123" {
		t.Fatalf("upload = (%q, %q), want (hello.txt, file-contents-123)", name, body)
	}
}

func TestRunRefusesRemoteBind(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"-addr", "0.0.0.0"}, &out, &errb); code != 2 {
		t.Fatalf("Run(-addr 0.0.0.0) = %d, want 2 (stderr: %s)", code, errb.String())
	}
	if !strings.Contains(errb.String(), "-allow-remote") {
		t.Fatalf("refusal should name the override flag: %s", errb.String())
	}
}

// Request bodies are capped with http.MaxBytesReader (Issue #330):
// a command body over the cap fails as an invalid argument instead
// of being decoded without limit.
func TestServeRejectsOversizedBody(t *testing.T) {
	saved := maxRequestBodySize
	maxRequestBodySize = 128
	defer func() { maxRequestBodySize = saved }()

	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)
	longURL := "http://example.com/" + strings.Repeat("a", 256)
	status, v := wd(t, http.MethodPost, sessURL(base, sid, "/url"), testToken, map[string]any{"url": longURL})
	if status != http.StatusBadRequest {
		t.Fatalf("oversized body: status %d value %v, want 400", status, v)
	}
}

// The session capabilities body stays optional, but its read is
// bounded too: an over-cap body does not break session creation.
func TestNewSessionOversizedBodyStillCreates(t *testing.T) {
	saved := maxRequestBodySize
	maxRequestBodySize = 128
	defer func() { maxRequestBodySize = saved }()

	base := startServer(t)
	body := `{"capabilities":{"alwaysMatch":{"browserName":"asagao","padding":"` + strings.Repeat("x", 512) + `"}}}`
	status, resp := wdRaw(t, http.MethodPost, base+"/session", testToken, nil, json.RawMessage(body))
	if status != http.StatusOK {
		t.Fatalf("new session with oversized body: status %d, resp %s", status, resp)
	}
	var decoded struct {
		Value struct {
			SessionID string `json:"sessionId"`
		} `json:"value"`
	}
	if err := json.Unmarshal(resp, &decoded); err != nil || decoded.Value.SessionID == "" {
		t.Fatalf("new session response = %s (err %v)", resp, err)
	}
	defer wd(t, http.MethodDelete, sessURL(base, decoded.Value.SessionID, ""), testToken, nil)
}

// The -profile directory holds cookies and Web Storage, so Run
// creates it with 0o700 permissions (Issue #330).
func TestRunProfileDirPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permission bits are not meaningful on Windows")
	}
	profile := filepath.Join(t.TempDir(), "nested", "profile")
	// Pre-create the profile loosely, as an older version did:
	// Run must tighten it, not leave it at 0o755.
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	var out, errb bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- Run([]string{"-profile", profile, "-port", fmt.Sprint(port), "-token", testToken}, &out, &errb)
	}()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(10 * time.Second)
	for {
		// Poll directly: wdRaw would t.Fatal on the connection
		// refusals that happen before the listener is up.
		req, _ := http.NewRequest(http.MethodGet, base+"/status", nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not come up; stderr: %s", errb.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	fi, err := os.Stat(profile)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 || perm&0o700 != 0o700 {
		t.Errorf("profile dir mode = %v, want owner-only 0700", perm)
	}
	proc, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := proc.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("Run exit = %d, stderr: %s", code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not shut down on SIGINT")
	}
}

// The body cap covers the whole body, not just the first JSON
// value: a small valid value followed by data streaming past the
// cap is refused too (Issue #330, review follow-up).
func TestServeRejectsTrailingOversizedBody(t *testing.T) {
	saved := maxRequestBodySize
	maxRequestBodySize = 128
	defer func() { maxRequestBodySize = saved }()

	base := startServer(t)
	sid := newSession(t, base)
	defer wd(t, http.MethodDelete, sessURL(base, sid, ""), testToken, nil)
	body := `{"url":"http://example.com/"}` + strings.Repeat(" ", 512)
	// Send the body verbatim (wdRaw would compact a json.RawMessage
	// and strip the trailing padding this test is about).
	req, err := http.NewRequest(http.MethodPost, sessURL(base, sid, "/url"), strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("trailing oversized body: status %d resp %s, want 400", resp.StatusCode, respBody)
	}
}
