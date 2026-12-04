package netload

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

// cookieServer sets the Set-Cookie header given in the "sc" query of
// /set, and echoes the request's Cookie header from /echo.
func cookieServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		for _, sc := range r.URL.Query()["sc"] {
			w.Header().Add("Set-Cookie", sc)
		}
		io.WriteString(w, "ok")
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.Header.Get("Cookie"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, c *http.Client, rawurl string) string {
	t.Helper()
	resp, err := c.Get(rawurl)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func setCookie(t *testing.T, c *http.Client, srv *httptest.Server, sc string) {
	t.Helper()
	get(t, c, srv.URL+"/set?sc="+url.QueryEscape(sc))
}

// waitFor polls cond for up to 2 seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func readRecords(path string) ([]cookieRecord, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var recs []cookieRecord
	if json.Unmarshal(data, &recs) != nil {
		return nil, false
	}
	return recs, true
}

func waitRecords(t *testing.T, path string, n int) []cookieRecord {
	t.Helper()
	var recs []cookieRecord
	waitFor(t, "cookie file with expected records", func() bool {
		var ok bool
		recs, ok = readRecords(path)
		return ok && len(recs) == n
	})
	return recs
}

func newClient(t *testing.T, path string) *http.Client {
	t.Helper()
	c, err := NewPersistentClient(path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPersistentClientRoundTrip(t *testing.T) {
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "sub", "cookies.json")

	a := newClient(t, path)
	setCookie(t, a, srv, "sid=abc; Max-Age=3600; Path=/")
	waitRecords(t, path, 1)

	b := newClient(t, path)
	if got := get(t, b, srv.URL+"/echo"); got != "sid=abc" {
		t.Fatalf("Cookie header = %q, want sid=abc", got)
	}
}

func TestPersistentClientSkipsSessionCookie(t *testing.T) {
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "cookies.json")

	a := newClient(t, path)
	setCookie(t, a, srv, "sess=1; Path=/")
	setCookie(t, a, srv, "keep=2; Max-Age=3600; Path=/")
	recs := waitRecords(t, path, 1)
	if recs[0].SetCookie != "keep=2; Max-Age=3600; Path=/" {
		t.Fatalf("recorded %q", recs[0].SetCookie)
	}
	// The in-memory jar still has the session cookie.
	if got := get(t, a, srv.URL+"/echo"); got != "sess=1; keep=2" && got != "keep=2; sess=1" {
		t.Fatalf("client A Cookie = %q", got)
	}

	b := newClient(t, path)
	if got := get(t, b, srv.URL+"/echo"); got != "keep=2" {
		t.Fatalf("client B Cookie = %q, want keep=2 only", got)
	}
}

func TestPersistentClientSessionOverridesPersistent(t *testing.T) {
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "cookies.json")

	a := newClient(t, path)
	setCookie(t, a, srv, "sid=1; Max-Age=3600; Path=/")
	waitRecords(t, path, 1)
	setCookie(t, a, srv, "sid=2; Path=/")
	waitRecords(t, path, 0)

	b := newClient(t, path)
	if got := get(t, b, srv.URL+"/echo"); got != "" {
		t.Fatalf("Cookie = %q, want none", got)
	}
}

func TestPersistentClientExpiredNotRestored(t *testing.T) {
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "cookies.json")

	recs := []cookieRecord{{
		URL:       srv.URL + "/set",
		SetCookie: "old=1; Path=/",
		Expires:   time.Now().Add(-time.Hour),
	}}
	data, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	c := newClient(t, path)
	if got := get(t, c, srv.URL+"/echo"); got != "" {
		t.Fatalf("Cookie = %q, want none", got)
	}
}

func TestPersistentClientDeletion(t *testing.T) {
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "cookies.json")

	a := newClient(t, path)
	setCookie(t, a, srv, "sid=abc; Max-Age=3600; Path=/")
	waitRecords(t, path, 1)
	setCookie(t, a, srv, "sid=; Max-Age=0; Path=/")
	waitRecords(t, path, 0)

	b := newClient(t, path)
	if got := get(t, b, srv.URL+"/echo"); got != "" {
		t.Fatalf("Cookie = %q, want none", got)
	}
}

func TestPersistentClientCorruptFile(t *testing.T) {
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "cookies.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := newClient(t, path)
	if got := get(t, a, srv.URL+"/echo"); got != "" {
		t.Fatalf("Cookie = %q, want none", got)
	}
	setCookie(t, a, srv, "sid=abc; Max-Age=3600; Path=/")
	waitRecords(t, path, 1)

	b := newClient(t, path)
	if got := get(t, b, srv.URL+"/echo"); got != "sid=abc" {
		t.Fatalf("Cookie = %q, want sid=abc", got)
	}
}

func TestPersistentClientFilePermission(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows file modes do not report ACLs")
	}
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "cookies.json")

	a := newClient(t, path)
	setCookie(t, a, srv, "sid=abc; Max-Age=3600; Path=/")
	waitRecords(t, path, 1)

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("permission = %o, want 600", perm)
	}
}

func TestPersistentClientUnusableDir(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPersistentClient(filepath.Join(file, "sub", "cookies.json")); err == nil {
		t.Fatal("expected an error when the directory cannot be created")
	}
}

// Regression tests for the PR #26 review (Codex Terra): the record
// key must treat a host-only cookie and a Domain=<host> cookie as
// the same slot, the RFC default path must not be cleaned, and
// pending records must be flushable before exit.

func TestRecordKeyHostOnlyMatchesDomain(t *testing.T) {
	u, _ := url.Parse("http://example.com/dir/page")
	hostOnly, err := http.ParseSetCookie("k=1; Path=/; Max-Age=3600")
	if err != nil {
		t.Fatal(err)
	}
	withDomain, err := http.ParseSetCookie("k=2; Domain=example.com; Path=/; Max-Age=3600")
	if err != nil {
		t.Fatal(err)
	}
	if recordKey(hostOnly, u) != recordKey(withDomain, u) {
		t.Errorf("host-only and Domain= keys differ: %q vs %q",
			recordKey(hostOnly, u), recordKey(withDomain, u))
	}
	// Recording both must leave one record holding the latest value.
	s := &cookieStore{path: filepath.Join(t.TempDir(), "c.json"), records: map[string]cookieRecord{}}
	s.record(u, "k=1; Path=/; Max-Age=3600")
	s.record(u, "k=2; Domain=example.com; Path=/; Max-Age=3600")
	if len(s.records) != 1 {
		t.Fatalf("records = %d, want 1", len(s.records))
	}
	for _, r := range s.records {
		if !strings.Contains(r.SetCookie, "k=2") {
			t.Errorf("stored record = %q, want the latest k=2", r.SetCookie)
		}
	}
}

func TestDefaultCookiePath(t *testing.T) {
	for raw, want := range map[string]string{
		"http://h/foo/bar":  "/foo",
		"http://h/foo":      "/",
		"http://h/":         "/",
		"http://h":          "/",
		"http://h//foo/bar": "//foo",
		"http://h/foo/":     "/foo",
		"http://h/foo//bar": "/foo/",
	} {
		u, _ := url.Parse(raw)
		if got := defaultCookiePath(u); got != want {
			t.Errorf("defaultCookiePath(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestFlushPendingWritesImmediately(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.json")
	mux := http.NewServeMux()
	mux.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "fp=1; Max-Age=3600; Path=/")
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>set</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c, err := NewPersistentClient(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := (&Loader{Client: c}).Load(context.Background(), Request{URL: srv.URL + "/set"})
	if err != nil {
		t.Fatal(err)
	}
	doc.Cleanup()
	FlushPending(c)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cookie file not written by FlushPending: %v", err)
	}
	if !strings.Contains(string(data), "fp=1") {
		t.Errorf("cookie file = %s, want fp=1 recorded", data)
	}
	// A client without persistence is ignored without panicking.
	FlushPending(NewClient())
	FlushPending(nil)
}

func TestPersistentClientSuppressedSkipsRecord(t *testing.T) {
	srv := cookieServer(t)
	path := filepath.Join(t.TempDir(), "cookies.json")
	c := newClient(t, path)

	// A request whose context suppresses the cookie store (a
	// credentials-forbidden request, Issue #245) must not persist
	// its response's Set-Cookie, even a persistent one.
	req, err := http.NewRequestWithContext(
		reqguard.SuppressCookieStore(context.Background()),
		"GET", srv.URL+"/set?sc="+url.QueryEscape("sid=abc; Max-Age=3600; Path=/"), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	FlushPending(c)
	if recs, ok := readRecords(path); ok && len(recs) > 0 {
		t.Fatalf("suppressed request persisted %v", recs)
	}

	// Control: the same response without suppression is recorded.
	setCookie(t, c, srv, "keep=2; Max-Age=3600; Path=/")
	waitRecords(t, path, 1)
}
