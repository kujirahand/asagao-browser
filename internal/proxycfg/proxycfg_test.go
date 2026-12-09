package proxycfg

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
		"[proxy]\nurl = \"http://\"\n",         // no host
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
	got := BaseTransport()
	tr, ok := got.(*http.Transport)
	if !ok {
		t.Fatalf("BaseTransport = %T, want *http.Transport when unset", got)
	}
	// The transport is a tuned clone, not the shared default
	// itself: mutating it must not touch http.DefaultTransport, and
	// the only tuning is the per-host idle connection pool.
	if tr == http.DefaultTransport {
		t.Error("BaseTransport returned http.DefaultTransport itself, want a clone")
	}
	if tr.MaxIdleConnsPerHost != maxIdleConnsPerHost {
		t.Errorf("MaxIdleConnsPerHost = %d, want %d", tr.MaxIdleConnsPerHost, maxIdleConnsPerHost)
	}
	if def, ok := http.DefaultTransport.(*http.Transport); ok && def.MaxIdleConnsPerHost == maxIdleConnsPerHost {
		t.Error("http.DefaultTransport was mutated by BaseTransport")
	}
	// Proxy resolution still comes from the default transport, so
	// the environment's proxy variables keep working.
	if tr.Proxy == nil {
		t.Error("Proxy = nil, want the default environment resolver")
	}
}

// TestTunedCloneAppliesToAllPaths pins that the idle-connection
// tuning reaches every transport this package hands out, not just
// the unset path: the explicit-proxy transport and the direct
// fallback used for a broken setting.
func TestTunedCloneAppliesToAllPaths(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("HOME", t.TempDir())

	tr, err := (Settings{URL: "http://proxy.test:8080"}).Transport()
	if err != nil {
		t.Fatal(err)
	}
	if tr.MaxIdleConnsPerHost != maxIdleConnsPerHost {
		t.Errorf("proxy Transport: MaxIdleConnsPerHost = %d, want %d", tr.MaxIdleConnsPerHost, maxIdleConnsPerHost)
	}

	t.Setenv(EnvVar, "gopher://invalid-scheme")
	got, ok := BaseTransport().(*http.Transport)
	if !ok {
		t.Fatalf("BaseTransport with a broken setting = %T, want *http.Transport", BaseTransport())
	}
	if got.MaxIdleConnsPerHost != maxIdleConnsPerHost {
		t.Errorf("direct fallback: MaxIdleConnsPerHost = %d, want %d", got.MaxIdleConnsPerHost, maxIdleConnsPerHost)
	}
	if got.Proxy != nil {
		t.Error("direct fallback: Proxy is set, want nil (direct connection)")
	}
}

// TestBaseTransportReusesIdleConnections pins the point of the
// tuning in TestBaseTransportUnset: a client built on BaseTransport
// fetches two parallel waves of subresources, and the second wave
// must reuse the first wave's connections instead of dialing fresh
// ones. With the standard library default of 2 idle connections
// per host the second wave opened about 6-8 new connections here.
func TestBaseTransportReusesIdleConnections(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("HOME", t.TempDir())

	var newConns atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(20 * time.Millisecond)
		io.WriteString(w, "ok")
	}))
	srv.EnableHTTP2 = false
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			newConns.Add(1)
		}
	}
	srv.StartTLS()
	defer srv.Close()

	tr, ok := BaseTransport().(*http.Transport)
	if !ok {
		t.Fatalf("BaseTransport = %T, want *http.Transport", BaseTransport())
	}
	serverTransport, ok := srv.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatalf("server client transport = %T, want *http.Transport", srv.Client().Transport)
	}
	tr.TLSClientConfig = serverTransport.TLSClientConfig
	client := &http.Client{Transport: tr}

	fetchWave := func() {
		t.Helper()
		errs := make(chan error, 16)
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				resp, err := client.Get(srv.URL)
				if err != nil {
					errs <- err
					return
				}
				_, err = io.Copy(io.Discard, resp.Body)
				if cerr := resp.Body.Close(); err == nil {
					err = cerr
				}
				if err != nil {
					errs <- err
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
	}

	fetchWave()
	afterFirst := newConns.Load()
	fetchWave()
	if grew := newConns.Load() - afterFirst; grew > 2 {
		t.Errorf("second wave opened %d new connections, want at most 2 (idle connections were not reused)", grew)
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
