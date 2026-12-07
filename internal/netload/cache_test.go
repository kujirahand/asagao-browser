package netload

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/cachestore"
)

type cacheEnv struct {
	t      *testing.T
	srv    *httptest.Server
	client *http.Client
	store  *cachestore.Store
	hits   atomic.Int32
	clock  time.Time
}

// newCacheEnv starts a server running handler and a client that goes through
// a cacheTransport with a controllable clock. hits counts requests that
// reached the server.
func newCacheEnv(t *testing.T, handler http.HandlerFunc) *cacheEnv {
	t.Helper()
	e := &cacheEnv{t: t, clock: time.Now()}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.hits.Add(1)
		// The server's clock is the test's clock: the Date header must
		// advance with e.clock, or age calculations mix two clocks.
		w.Header().Set("Date", e.clock.UTC().Format(http.TimeFormat))
		handler(w, r)
	}))
	t.Cleanup(e.srv.Close)
	store, err := cachestore.Open(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	e.store = store
	base := &http.Transport{}
	t.Cleanup(base.CloseIdleConnections)
	ct := newCacheTransport(base, store)
	ct.now = func() time.Time { return e.clock }
	e.client = &http.Client{
		Transport:     ct,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return e
}

func (e *cacheEnv) do(method, path string, hdr ...string) (*http.Response, string) {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		e.t.Fatal(err)
	}
	return resp, string(body)
}

func (e *cacheEnv) wantHits(n int32) {
	e.t.Helper()
	if got := e.hits.Load(); got != n {
		e.t.Fatalf("server hits = %d, want %d", got, n)
	}
}

func TestCacheFreshServedWithoutNetwork(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "hello")
	})
	_, b1 := e.do("GET", "/p")
	e.clock = e.clock.Add(30 * time.Second)
	resp, b2 := e.do("GET", "/p")
	e.wantHits(1)
	if b1 != "hello" || b2 != "hello" || resp.StatusCode != 200 {
		t.Fatalf("bodies %q %q status %d", b1, b2, resp.StatusCode)
	}
	if resp.Header.Get(reqAcceptEncodingKey) != "" {
		t.Error("internal header leaked into replayed response")
	}
	// A request asking for revalidation goes to the network (no validators
	// stored, so unconditional), as does one after the lifetime passes.
	e.do("GET", "/p", "Cache-Control", "no-cache")
	e.wantHits(2)
	e.clock = e.clock.Add(2 * time.Minute)
	e.do("GET", "/p")
	e.wantHits(3)
}

func TestCacheRequestNoStoreBypasses(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "x")
	})
	e.do("GET", "/p", "Cache-Control", "no-store")
	if _, ok := e.store.Get(e.srv.URL + "/p"); ok {
		t.Error("response stored despite request no-store")
	}
	e.do("GET", "/p")
	e.do("GET", "/p")
	e.wantHits(2) // the second plain GET is a cache hit
}

func TestCacheRevalidate304(t *testing.T) {
	var sawINM, sawIMS atomic.Value
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			sawINM.Store(r.Header.Get("If-None-Match"))
			sawIMS.Store(r.Header.Get("If-Modified-Since"))
			w.Header().Set("Etag", `"ignored"`)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Etag", `"v1"`)
		w.Header().Set("Last-Modified", "Wed, 01 Jan 2025 00:00:00 GMT")
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "one")
	})
	e.do("GET", "/p")
	e.clock = e.clock.Add(61 * time.Second)
	resp, body := e.do("GET", "/p")
	e.wantHits(2)
	if sawINM.Load() != `"v1"` || sawIMS.Load() != "Wed, 01 Jan 2025 00:00:00 GMT" {
		t.Errorf("conditional headers: %v / %v", sawINM.Load(), sawIMS.Load())
	}
	if resp.StatusCode != 200 || body != "one" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
	if resp.Header.Get("Etag") != `"v1"` {
		t.Errorf("Etag taken from 304: %q", resp.Header.Get("Etag"))
	}
	// The 304 refreshed the stored time, so the entry is fresh again.
	_, body = e.do("GET", "/p")
	e.wantHits(2)
	if body != "one" {
		t.Errorf("body %q", body)
	}
}

func TestCacheRevalidate200ReplacesBody(t *testing.T) {
	var version atomic.Int32
	version.Store(1)
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		v := version.Load()
		if v == 1 {
			w.Header().Set("Etag", `"v1"`)
			w.Header().Set("Cache-Control", "max-age=60")
			io.WriteString(w, "one")
			return
		}
		if r.Header.Get("If-None-Match") == "" {
			t := "conditional request expected"
			http.Error(w, t, 400)
			return
		}
		w.Header().Set("Etag", `"v2"`)
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "two")
	})
	e.do("GET", "/p")
	version.Store(2)
	e.clock = e.clock.Add(61 * time.Second)
	_, body := e.do("GET", "/p")
	if body != "two" {
		t.Fatalf("body %q, want two", body)
	}
	_, body = e.do("GET", "/p")
	e.wantHits(2)
	if body != "two" {
		t.Errorf("replayed body %q, want two", body)
	}
}

func TestCacheReloadSendsConditionalRequest(t *testing.T) {
	var conditional atomic.Int32
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "" {
			conditional.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Etag", `"v1"`)
		w.Header().Set("Cache-Control", "max-age=600")
		io.WriteString(w, "body")
	})
	e.do("GET", "/p")
	_, body := e.do("GET", "/p", "Cache-Control", "no-cache")
	if conditional.Load() != 1 || body != "body" {
		t.Errorf("conditional=%d body=%q", conditional.Load(), body)
	}
}

func TestCachePostInvalidates(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/other":
			w.Header().Set("Location", "/p")
			w.WriteHeader(http.StatusSeeOther)
		case r.Method == "POST":
			io.WriteString(w, "posted")
		default:
			w.Header().Set("Cache-Control", "max-age=600")
			io.WriteString(w, "page")
		}
	})
	e.do("GET", "/p")
	e.do("GET", "/p")
	e.wantHits(1)
	e.do("POST", "/p")
	e.do("GET", "/p")
	e.wantHits(3)

	// Same-origin Location of a successful POST is invalidated too.
	e.do("GET", "/p")
	e.wantHits(3)
	e.do("POST", "/other")
	e.do("GET", "/p")
	e.wantHits(5)
}

func TestCacheSetCookieNotStoredOrReplayed(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "sid=secret")
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "x")
	})
	resp, _ := e.do("GET", "/p")
	if resp.Header.Get("Set-Cookie") == "" {
		t.Fatal("network response lost Set-Cookie")
	}
	entry, ok := e.store.Get(e.srv.URL + "/p")
	if !ok {
		t.Fatal("response not stored")
	}
	if entry.Header.Get("Set-Cookie") != "" {
		t.Error("Set-Cookie stored")
	}
	resp, _ = e.do("GET", "/p")
	e.wantHits(1)
	if resp.Header.Get("Set-Cookie") != "" {
		t.Error("Set-Cookie replayed from cache")
	}
}

func TestCacheVary(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", r.URL.Query().Get("v"))
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "x")
	})
	e.do("GET", "/p?v=Accept-Language")
	if _, ok := e.store.Get(e.srv.URL + "/p?v=Accept-Language"); ok {
		t.Error("Vary: Accept-Language response stored")
	}
	e.do("GET", "/p?v=Accept-Language")
	e.wantHits(2)

	e.do("GET", "/p?v=Accept-Encoding", "Accept-Encoding", "identity")
	if _, ok := e.store.Get(e.srv.URL + "/p?v=Accept-Encoding"); !ok {
		t.Fatal("Vary: Accept-Encoding response not stored")
	}
	e.do("GET", "/p?v=Accept-Encoding", "Accept-Encoding", "identity")
	e.wantHits(3)
	e.do("GET", "/p?v=Accept-Encoding", "Accept-Encoding", "deflate")
	e.wantHits(4)
}

func TestCacheRedirects(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/301":
			w.Header().Set("Cache-Control", "max-age=60")
			http.Redirect(w, r, "/t", http.StatusMovedPermanently)
		case "/301-nolife":
			http.Redirect(w, r, "/t", http.StatusMovedPermanently)
		case "/308":
			w.Header().Set("Cache-Control", "max-age=60")
			http.Redirect(w, r, "/t", http.StatusPermanentRedirect)
		default:
			w.Header().Set("Cache-Control", "max-age=60")
			http.Redirect(w, r, "/t", http.StatusFound)
		}
	})
	for _, tc := range []struct {
		path string
		hits int32
	}{{"/301", 1}, {"/308", 2}} {
		resp, _ := e.do("GET", tc.path)
		resp, _ = e.do("GET", tc.path)
		e.wantHits(tc.hits)
		if resp.StatusCode == 200 || resp.Header.Get("Location") != "/t" {
			t.Errorf("%s replay: status %d Location %q", tc.path, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	e.do("GET", "/301-nolife")
	e.do("GET", "/301-nolife")
	e.wantHits(4)
	e.do("GET", "/302")
	e.do("GET", "/302")
	e.wantHits(6)
}

func TestCacheGzipStoredInflated(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte("compressed text"))
	zw.Close()
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(gz.Bytes())
	})
	_, body := e.do("GET", "/p") // no explicit Accept-Encoding: transport inflates
	if body != "compressed text" {
		t.Fatalf("body %q", body)
	}
	entry, ok := e.store.Get(e.srv.URL + "/p")
	if !ok {
		t.Fatal("not stored")
	}
	if string(entry.Body) != "compressed text" {
		t.Errorf("stored body %q", entry.Body)
	}
	if entry.Header.Get("Content-Encoding") != "" || entry.Header.Get("Content-Length") != "" {
		t.Errorf("stale encoding headers stored: %v", entry.Header)
	}
	resp, body := e.do("GET", "/p")
	e.wantHits(1)
	if body != "compressed text" || resp.Header.Get("Content-Encoding") != "" {
		t.Errorf("replay body %q headers %v", body, resp.Header)
	}
}

func TestCacheGzipPassthroughStoredAsIs(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte("compressed text"))
	zw.Close()
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(gz.Bytes())
	})
	_, body := e.do("GET", "/p", "Accept-Encoding", "gzip")
	if body != gz.String() {
		t.Fatal("transport should not inflate when the caller sets Accept-Encoding")
	}
	resp, body := e.do("GET", "/p", "Accept-Encoding", "gzip")
	e.wantHits(1)
	if body != gz.String() || resp.Header.Get("Content-Encoding") != "gzip" {
		t.Errorf("replay mismatch: %q %v", body, resp.Header)
	}
	// A caller that did not ask for gzip must not get the gzip bytes.
	e.do("GET", "/p")
	e.wantHits(2)
}

func TestCacheUnknownEncodingNotStored(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		w.Header().Set("Content-Encoding", "br")
		io.WriteString(w, "not really brotli")
	})
	e.do("GET", "/p", "Accept-Encoding", "br")
	if _, ok := e.store.Get(e.srv.URL + "/p"); ok {
		t.Error("br response stored")
	}
}

func TestCacheUnreadBodyNotStored(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, strings.Repeat("x", 200000))
	})
	req, _ := http.NewRequest("GET", e.srv.URL+"/p", nil)
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.ReadFull(resp.Body, make([]byte, 10))
	resp.Body.Close()
	if _, ok := e.store.Get(e.srv.URL + "/p"); ok {
		t.Error("partially read response was stored")
	}
	e.do("GET", "/p")
	if _, ok := e.store.Get(e.srv.URL + "/p"); !ok {
		t.Error("fully read response not stored")
	}
}

func TestCacheAuthorizationBypassesLookup(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=300")
		io.WriteString(w, "data")
	})
	e.do("GET", "/p")
	e.do("GET", "/p")
	e.wantHits(1) // second GET served from cache
	// An authorized request must not be answered from the stored entry.
	e.do("GET", "/p", "Authorization", "Bearer secret")
	e.wantHits(2)
}

func TestCacheMaxStaleRespectsNoCache(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60, no-cache")
		io.WriteString(w, "data")
	})
	e.do("GET", "/p")
	// max-stale must not override the stored no-cache: revalidate.
	e.do("GET", "/p", "Cache-Control", "max-stale")
	e.wantHits(2)
}

func TestCacheMaxStaleRespectsMustRevalidate(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60, must-revalidate")
		io.WriteString(w, "data")
	})
	e.do("GET", "/p")
	e.clock = e.clock.Add(61 * time.Second) // now stale
	// max-stale must not override must-revalidate once stale.
	e.do("GET", "/p", "Cache-Control", "max-stale")
	e.wantHits(2)
}

// The memory layer serves a fresh entry even after the disk copy is
// gone, without touching the network.
func TestCacheMemoryLayerServesAfterDiskDelete(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "mem")
	})
	_, body := e.do("GET", "/p")
	if body != "mem" {
		t.Fatalf("body = %q, want mem", body)
	}
	e.wantHits(1)
	e.store.Delete(e.srv.URL + "/p")
	_, body = e.do("GET", "/p")
	if body != "mem" {
		t.Fatalf("body = %q, want mem (memory layer)", body)
	}
	e.wantHits(1)
}

// A POST invalidation drops the memory copy as well as the disk copy.
func TestCacheMemoryLayerInvalidatedByPost(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "v")
	})
	e.do("GET", "/p")
	e.wantHits(1)
	e.do("POST", "/p")
	e.do("GET", "/p")
	e.wantHits(3) // POST + refetch
}

// BenchmarkCacheFreshHit measures repeated GETs of a fresh cached
// entry (the memory layer's home ground: same-session repeat loads).
func BenchmarkCacheFreshHit(b *testing.B) {
	e := &cacheEnv{t: &testing.T{}, clock: time.Now()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", e.clock.UTC().Format(http.TimeFormat))
		w.Header().Set("Cache-Control", "max-age=60")
		io.WriteString(w, "bench body")
	}))
	b.Cleanup(srv.Close)
	store, err := cachestore.Open(b.TempDir(), 0)
	if err != nil {
		b.Fatal(err)
	}
	ct := newCacheTransport(&http.Transport{}, store)
	ct.now = func() time.Time { return e.clock }
	e.srv = srv
	e.store = store
	e.client = &http.Client{Transport: ct}
	if _, body := e.do("GET", "/p"); body != "bench body" {
		b.Fatalf("warmup body = %q", body)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, body := e.do("GET", "/p")
		if resp.StatusCode != 200 || body != "bench body" {
			b.Fatalf("status %d body %q", resp.StatusCode, body)
		}
	}
}
