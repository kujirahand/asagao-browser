package netload

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

// pngBytes is a 1x1 PNG, enough for the loader to treat as an image.
var pngBytes = []byte{
	0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R',
	0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89,
	0, 0, 0, 0x0d, 'I', 'D', 'A', 'T', 0x78, 0x9c, 0x63, 0xf8, 0xff, 0xff, 0x3f, 0,
	5, 0xfe, 2, 0xfe, 0xa7, 0x35, 0x81, 0x84, 0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82,
}

// pageEnv is a cacheEnv serving a page, a stylesheet and an image, all with
// max-age=60, and counting the requests that reach each path.
type pageEnv struct {
	*cacheEnv
	mu   sync.Mutex
	hits map[string]int
}

func newPageEnv(t *testing.T) *pageEnv {
	t.Helper()
	p := &pageEnv{hits: map[string]int{}}
	p.cacheEnv = newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.hits[r.URL.Path]++
		p.mu.Unlock()
		w.Header().Set("Cache-Control", "max-age=60")
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<html><head><link rel="stylesheet" href="/s.css"></head>` +
				`<body><img src="/i.png"></body></html>`))
		case "/s.css":
			w.Header().Set("Content-Type", "text/css")
			w.Write([]byte(`body { color: red }`))
		case "/i.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	})
	return p
}

func (p *pageEnv) snapshot() map[string]int {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]int, len(p.hits))
	for k, v := range p.hits {
		out[k] = v
	}
	return out
}

func (p *pageEnv) load(mode CacheMode) {
	p.t.Helper()
	ld := &Loader{Client: p.client}
	doc, err := ld.Load(context.Background(), Request{URL: p.srv.URL + "/", Cache: mode})
	if err != nil {
		p.t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		p.t.Fatalf("subresources failed: %v", doc.Failed)
	}
}

// wantAll checks that every path has been reached exactly n times so far.
func (p *pageEnv) wantAll(n int) {
	p.t.Helper()
	got := p.snapshot()
	for _, path := range []string{"/", "/s.css", "/i.png"} {
		if got[path] != n {
			p.t.Errorf("%s reached %d times, want %d (all: %v)", path, got[path], n, got)
		}
	}
}

func TestLoadSecondLoadServedFromCache(t *testing.T) {
	p := newPageEnv(t)
	p.load(CacheDefault)
	p.wantAll(1)
	p.load(CacheDefault)
	p.wantAll(1)
}

func TestLoadReloadReachesNetwork(t *testing.T) {
	p := newPageEnv(t)
	p.load(CacheDefault)
	p.load(CacheReload)
	p.wantAll(2)
}

func TestLoadHistoryServesStale(t *testing.T) {
	p := newPageEnv(t)
	p.load(CacheDefault)
	p.clock = p.clock.Add(time.Hour) // well past max-age=60
	p.load(CacheDefault)
	p.wantAll(2) // a default load revalidates the stale entries
	p.clock = p.clock.Add(time.Hour)
	p.load(CacheHistory)
	p.wantAll(2) // history does not touch the network
}

func TestCacheMaxStaleSeconds(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		w.Write([]byte("body"))
	})
	e.do("GET", "/")
	e.clock = e.clock.Add(90 * time.Second) // stale by 30s
	e.do("GET", "/", "Cache-Control", "max-stale=60")
	e.wantHits(1)
	e.do("GET", "/", "Cache-Control", "max-stale=10")
	e.wantHits(2)
}

func TestCacheMaxStaleWithoutEntryFetches(t *testing.T) {
	e := newCacheEnv(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=60")
		w.Write([]byte("body"))
	})
	_, body := e.do("GET", "/", "Cache-Control", "max-stale")
	if body != "body" {
		t.Fatalf("body = %q", body)
	}
	e.wantHits(1)
}
