package netload

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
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
