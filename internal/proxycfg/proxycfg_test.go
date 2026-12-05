package proxycfg

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// writeConfig writes a config.toml with the given body and returns
// its path.
func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// clearProxyEnv empties every environment variable Resolve looks
// at, so the host environment cannot leak into a test.
func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{EnvVar, "NO_PROXY", "no_proxy"} {
		t.Setenv(name, "")
	}
}

func TestResolveEnvWinsOverConfig(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv(EnvVar, "http://env-proxy.test:8080")
	path := writeConfig(t, "[proxy]\nurl = \"http://config-proxy.test:8080\"\n")
	s, err := ResolveAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "http://env-proxy.test:8080" {
		t.Errorf("URL = %q, want the environment value", s.URL)
	}
}

func TestResolveConfigOnly(t *testing.T) {
	clearProxyEnv(t)
	path := writeConfig(t, "[proxy]\nurl = \"socks5://config-proxy.test:1080\"\nno_proxy = \"example.test\"\n")
	s, err := ResolveAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "socks5://config-proxy.test:1080" {
		t.Errorf("URL = %q", s.URL)
	}
	if s.NoProxy != "example.test" {
		t.Errorf("NoProxy = %q", s.NoProxy)
	}
}

func TestResolveUnset(t *testing.T) {
	clearProxyEnv(t)
	// Missing file.
	s, err := ResolveAt(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "" {
		t.Errorf("URL = %q, want unset", s.URL)
	}
	// File without a [proxy] section.
	path := writeConfig(t, "[browser]\nuser_agent = \"x\"\n")
	s, err = ResolveAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.URL != "" {
		t.Errorf("URL = %q, want unset", s.URL)
	}
}

func TestResolveInvalidValues(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv(EnvVar, "ftp://proxy.test:21")
	if _, err := ResolveAt("unused.toml"); err == nil {
		t.Error("env: unsupported scheme accepted")
	}
	t.Setenv(EnvVar, "")
	for _, body := range []string{
		"[proxy]\nurl = \"proxy.test:8080\"\n", // no scheme
		"[proxy]\nurl = \"http://\"\n",        // no host
		"[proxy]\nurl = \"gopher://proxy.test\"\n",
	} {
		if _, err := ResolveAt(writeConfig(t, body)); err == nil {
			t.Errorf("config %q accepted, want error", body)
		}
	}
}

func TestResolveNoProxyPrecedence(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("NO_PROXY", "env.test")
	// Config defines no_proxy: it wins, even when empty.
	path := writeConfig(t, "[proxy]\nurl = \"http://p.test:8080\"\nno_proxy = \"config.test\"\n")
	s, err := ResolveAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.NoProxy != "config.test" {
		t.Errorf("NoProxy = %q, want config.test", s.NoProxy)
	}
	path = writeConfig(t, "[proxy]\nurl = \"http://p.test:8080\"\nno_proxy = \"\"\n")
	s, err = ResolveAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.NoProxy != "" {
		t.Errorf("NoProxy = %q, want the defined empty value", s.NoProxy)
	}
	// Config without no_proxy: the environment applies.
	path = writeConfig(t, "[proxy]\nurl = \"http://p.test:8080\"\n")
	s, err = ResolveAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.NoProxy != "env.test" {
		t.Errorf("NoProxy = %q, want env.test", s.NoProxy)
	}
}

func TestTransportProxyFunc(t *testing.T) {
	s := Settings{URL: "http://proxy.test:8080", NoProxy: "example.test"}
	tr, err := s.Transport()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "http://other.test/page", nil)
	proxyURL, err := tr.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if proxyURL == nil || proxyURL.String() != "http://proxy.test:8080" {
		t.Errorf("Proxy(other.test) = %v, want the configured proxy", proxyURL)
	}
	req = httptest.NewRequest("GET", "http://example.test/page", nil)
	proxyURL, err = tr.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if proxyURL != nil {
		t.Errorf("Proxy(example.test) = %v, want nil (bypassed)", proxyURL)
	}
	// The transport must be a clone: mutating it must not touch the
	// shared default.
	if tr == http.DefaultTransport {
		t.Error("Transport returned http.DefaultTransport itself")
	}
}

func TestTransportRejectsInvalid(t *testing.T) {
	if _, err := (Settings{}).Transport(); err == nil {
		t.Error("zero Settings accepted")
	}
	if _, err := (Settings{URL: "http://"}).Transport(); err == nil {
		t.Error("hostless URL accepted")
	}
}

// TestClientThroughProxy is the acceptance test: an HTTP client
// built on the resolved transport reaches an (otherwise
// unresolvable) target through the test proxy, and a NO_PROXY
// target is fetched directly without touching the proxy.
func TestClientThroughProxy(t *testing.T) {
	var proxyHits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		if r.URL.String() != "http://asagao.test/page" {
			t.Errorf("proxy got request for %q, want the absolute target URL", r.URL)
		}
		io.WriteString(w, "via proxy")
	}))
	defer proxy.Close()

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "direct")
	}))
	defer target.Close()
	targetURL, _ := url.Parse(target.URL)
	targetHost := targetURL.Hostname()

	s := Settings{URL: proxy.URL, NoProxy: targetHost}
	tr, err := s.Transport()
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: tr}

	resp, err := client.Get("http://asagao.test/page")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "via proxy" {
		t.Errorf("body = %q, want %q", body, "via proxy")
	}
	if proxyHits.Load() != 1 {
		t.Fatalf("proxy hits = %d, want 1", proxyHits.Load())
	}

	resp, err = client.Get(target.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "direct" {
		t.Errorf("body = %q, want %q", body, "direct")
	}
	if proxyHits.Load() != 1 {
		t.Errorf("proxy hits = %d after the bypassed request, want still 1", proxyHits.Load())
	}
}

func TestMaskURL(t *testing.T) {
	got := MaskURL("http://alice:secret@proxy.test:8080")
	if strings.Contains(got, "secret") {
		t.Errorf("MaskURL leaked the password: %q", got)
	}
	if !strings.Contains(got, "alice") || !strings.Contains(got, "proxy.test:8080") {
		t.Errorf("MaskURL = %q, want username and host kept", got)
	}
	if got := MaskURL("http://proxy.test:8080"); got != "http://proxy.test:8080" {
		t.Errorf("MaskURL without userinfo = %q", got)
	}
	if got := MaskURL("://broken"); got != "<invalid proxy URL>" {
		t.Errorf("MaskURL(broken) = %q", got)
	}
}

func TestBaseTransportUnset(t *testing.T) {
	clearProxyEnv(t)
	// Point HOME at an empty directory so no real config.toml is
	// found (the non-Windows config path derives from the home).
	t.Setenv("HOME", t.TempDir())
	if got := BaseTransport(); got != http.DefaultTransport {
		t.Errorf("BaseTransport = %T, want http.DefaultTransport when unset", got)
	}
}

// TestBaseTransportBrokenSettingGoesDirect pins the documented
// fallback: a broken explicit setting must connect directly, not
// silently fall back to the environment's HTTP_PROXY.
func TestBaseTransportBrokenSettingGoesDirect(t *testing.T) {
	clearProxyEnv(t)
	var proxyHits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		io.WriteString(w, "via env proxy")
	}))
	defer proxy.Close()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "direct")
	}))
	defer target.Close()

	t.Setenv(EnvVar, "gopher://invalid-scheme")
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("http_proxy", proxy.URL)

	client := &http.Client{Transport: BaseTransport()}
	resp, err := client.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "direct" {
		t.Errorf("body = %q, want a direct fetch", body)
	}
	if proxyHits.Load() != 0 {
		t.Errorf("env proxy hits = %d, want 0 (direct fallback)", proxyHits.Load())
	}
}

func TestBaseTransportFromEnv(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv(EnvVar, "http://proxy.test:8080")
	got := BaseTransport()
	tr, ok := got.(*http.Transport)
	if !ok {
		t.Fatalf("BaseTransport = %T, want *http.Transport", got)
	}
	req := httptest.NewRequest("GET", "http://other.test/", nil)
	proxyURL, err := tr.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if proxyURL == nil || proxyURL.String() != "http://proxy.test:8080" {
		t.Errorf("Proxy = %v, want the ASAGAO_PROXY value", proxyURL)
	}
}
