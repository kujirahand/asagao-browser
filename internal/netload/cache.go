package netload

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/cachestore"
	"github.com/kujirahand/asagao-browser/internal/httpcache"
)

const (
	// reqAcceptEncodingKey is an internal header kept in a stored entry
	// to remember the Accept-Encoding of the request that produced it
	// (the only Vary field the cache keys on). It is removed on replay.
	reqAcceptEncodingKey = "X-Asagao-Req-Accept-Encoding"
	// maxCachedBody is the largest body the cache will record; larger
	// responses are passed through unstored.
	maxCachedBody = 32 << 20
)

// cacheTransport is an http.RoundTripper that answers GET requests from the
// disk cache when the policy in internal/httpcache allows it, revalidates
// stale entries with conditional requests, and stores cacheable responses.
// Any other method goes straight to base and, on success, invalidates the
// affected entries.
type cacheTransport struct {
	base  http.RoundTripper
	store *cachestore.Store
	mem   *memCache
	now   func() time.Time
}

// getEntry reads an entry from the memory layer, falling back to the
// disk store and admitting a disk hit into memory.
func (t *cacheTransport) getEntry(key string) (*cachestore.Entry, bool) {
	if e, ok := t.mem.get(key); ok {
		return e, true
	}
	e, ok := t.store.Get(key)
	if ok {
		t.mem.put(key, e)
	}
	return e, ok
}

// putEntry stores an entry in both layers. The memory layer holds
// the stored form (Set-Cookie and hop-by-hop headers stripped), so a
// replay from memory is identical to one from disk.
func (t *cacheTransport) putEntry(key string, e *cachestore.Entry) {
	if err := t.store.Put(key, e); err != nil {
		return
	}
	t.mem.put(key, cachestore.StoredForm(e))
}

// deleteEntry drops an entry from both layers.
func (t *cacheTransport) deleteEntry(key string) {
	t.store.Delete(key)
	t.mem.delete(key)
}

// DefaultCacheDir returns the default cache directory: the value of
// ASAGAO_CACHE_DIR if set, otherwise os.UserCacheDir()/asagao-browser/http.
func DefaultCacheDir() (string, error) {
	if p := os.Getenv("ASAGAO_CACHE_DIR"); p != "" {
		return p, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "asagao-browser", "http"), nil
}

// WithCache opens the disk cache in dir and layers it onto c's transport.
// Over a client from NewPersistentClient the cache goes inside the cookie
// layer (Client -> cookies -> cache -> network), so cached responses still
// pass through cookie recording. If the store cannot be opened, c is left
// unchanged and the error is returned.
func WithCache(c *http.Client, dir string) error {
	store, err := cachestore.Open(dir, 0)
	if err != nil {
		return err
	}
	if ct, ok := c.Transport.(*cookieTransport); ok {
		ct.base = newCacheTransport(ct.base, store)
		return nil
	}
	c.Transport = newCacheTransport(c.Transport, store)
	return nil
}

// NewCachedPersistentClient is NewPersistentClient with the HTTP cache in
// cacheDir layered on. An unusable cache directory is an error.
func NewCachedPersistentClient(cookiePath, cacheDir string) (*http.Client, error) {
	c, err := NewPersistentClient(cookiePath)
	if err != nil {
		return nil, err
	}
	if err := WithCache(c, cacheDir); err != nil {
		return nil, err
	}
	return c, nil
}

func newCacheTransport(base http.RoundTripper, store *cachestore.Store) *cacheTransport {
	if base == nil {
		base = http.DefaultTransport
	}
	return &cacheTransport{base: base, store: store, mem: newMemCache(), now: time.Now}
}

func cacheKey(u *url.URL) string {
	c := *u
	c.Fragment = ""
	return c.String()
}

func (t *cacheTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		return t.roundTripOther(req)
	}
	rc := httpcache.ParseRequestControl(req.Header)
	if rc.NoStore || req.Header.Get("Authorization") != "" {
		// Authorized requests never read the cache: a stored response was
		// fetched without credentials and must not answer for one that has
		// them. (Storing is already refused by httpcache.Storable.)
		return t.base.RoundTrip(req)
	}
	key := cacheKey(req.URL)
	ae := req.Header.Get("Accept-Encoding")

	cached, ok := t.getEntry(key)
	if ok && !t.varyMatches(cached, ae) {
		cached, ok = nil, false
	}
	if !ok {
		resp, err := t.base.RoundTrip(req)
		if err != nil {
			return resp, err
		}
		return t.maybeStore(req, resp, key, ae), nil
	}

	if !rc.Revalidate && httpcache.Fresh(cached.Header, cached.StoredAt, t.now()) {
		return replay(req, cached, cached.Status, cached.Header), nil
	}
	// max-stale (the history mode): a stored response that is stale by no
	// more than the accepted amount is served without using the network.
	// A stored no-cache or must-revalidate forbids this: the origin
	// required revalidation, so the entry falls through to it.
	if !rc.Revalidate && !httpcache.RequiresRevalidation(cached.Header) &&
		(rc.MaxStaleAny || (rc.MaxStale > 0 &&
			httpcache.Staleness(cached.Header, cached.StoredAt, t.now()) <= rc.MaxStale)) {
		return replay(req, cached, cached.Status, cached.Header), nil
	}

	// Stale, or the request asks for revalidation. A reload (no-cache) is
	// also sent as a conditional request, as the issue specifies: the
	// origin still answers with a full response if the content changed,
	// and a 304 saves the transfer when it did not.
	out := req
	conditional := false
	if req.Header.Get("If-None-Match") == "" && req.Header.Get("If-Modified-Since") == "" {
		etag := cached.Header.Get("Etag")
		lm := cached.Header.Get("Last-Modified")
		if etag != "" || lm != "" {
			out = req.Clone(req.Context())
			if etag != "" {
				out.Header.Set("If-None-Match", etag)
			}
			if lm != "" {
				out.Header.Set("If-Modified-Since", lm)
			}
			conditional = true
		}
	}
	resp, err := t.base.RoundTrip(out)
	if err != nil {
		return resp, err
	}
	if conditional && resp.StatusCode == http.StatusNotModified {
		resp.Body.Close()
		merged := httpcache.MergeNotModified(cached.Header, resp.Header)
		// The stored status (normally 200) is replayed, so a revalidated
		// 301 stays a redirect.
		if httpcache.Storable(http.MethodGet, req.Header, merged, cached.Status) && httpcache.VaryStorable(merged) {
			t.putEntry(key, &cachestore.Entry{
				URL: key, Status: cached.Status, Header: merged, StoredAt: t.now(), Body: cached.Body,
			})
		} else {
			t.deleteEntry(key)
		}
		return replay(req, cached, cached.Status, merged), nil
	}
	return t.maybeStore(req, resp, key, ae), nil
}

// varyMatches reports whether a stored entry may answer a request with the
// given Accept-Encoding. A stored Content-Encoding (a gzip body passed
// through as received) always requires the same value, since the caller
// would otherwise get a body it did not ask for.
func (t *cacheTransport) varyMatches(e *cachestore.Entry, ae string) bool {
	if len(e.Header.Values("Vary")) == 0 && e.Header.Get("Content-Encoding") == "" {
		return true
	}
	return e.Header.Get(reqAcceptEncodingKey) == ae
}

// roundTripOther handles non-GET requests: pass through, and on a 2xx/3xx
// result drop the entries the RFC 9111 invalidation rules name. HEAD,
// OPTIONS and TRACE are safe methods and do not invalidate.
func (t *cacheTransport) roundTripOther(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	switch req.Method {
	case http.MethodHead, http.MethodOptions, http.MethodTrace:
		return resp, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return resp, nil
	}
	t.deleteEntry(cacheKey(req.URL))
	for _, name := range []string{"Location", "Content-Location"} {
		v := resp.Header.Get(name)
		if v == "" {
			continue
		}
		u, err := req.URL.Parse(v)
		if err != nil || u.Scheme != req.URL.Scheme || u.Host != req.URL.Host {
			continue
		}
		t.deleteEntry(cacheKey(u))
	}
	return resp, nil
}

// storableStatus applies the per-hop redirect policy: 301 and 308 need an
// explicit lifetime, 302/303/307 are never stored, and other statuses are
// stored only when successful.
func storableStatus(status int, h http.Header) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusPermanentRedirect:
		_, ok := httpcache.Lifetime(h)
		return ok
	}
	return status >= 200 && status < 300
}

// maybeStore returns resp, with its body wrapped so that the response is
// stored once the body has been read to the end, if it is storable.
func (t *cacheTransport) maybeStore(req *http.Request, resp *http.Response, key, ae string) *http.Response {
	if !httpcache.Storable(req.Method, req.Header, resp.Header, resp.StatusCode) ||
		!httpcache.VaryStorable(resp.Header) || !storableStatus(resp.StatusCode, resp.Header) {
		return resp
	}
	h := resp.Header.Clone()
	if resp.Uncompressed {
		// The transport already inflated the body; what we store is the
		// inflated body, so the encoding and length headers would lie.
		h.Del("Content-Encoding")
		h.Del("Content-Length")
	} else if ce := strings.ToLower(strings.TrimSpace(h.Get("Content-Encoding"))); ce != "" && ce != "identity" && ce != "gzip" {
		return resp
	}
	h.Set(reqAcceptEncodingKey, ae)
	entry := &cachestore.Entry{URL: key, Status: resp.StatusCode, Header: h, StoredAt: t.now()}
	resp.Body = &recordingBody{
		rc:   resp.Body,
		want: resp.ContentLength,
		commit: func(body []byte) {
			entry.Body = body
			t.putEntry(key, entry)
		},
	}
	return resp
}

// recordingBody copies what is read from rc and calls commit with the whole
// body when, and only when, the body is read to EOF intact: within the size
// limit, without a read error, and matching Content-Length when known.
type recordingBody struct {
	rc     io.ReadCloser
	want   int64 // Content-Length, or -1 when unknown
	commit func([]byte)
	buf    bytes.Buffer
	failed bool
	done   bool
}

func (b *recordingBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if !b.failed {
		b.buf.Write(p[:n])
		if b.buf.Len() > maxCachedBody {
			b.failed = true
			b.buf = bytes.Buffer{}
		}
	}
	switch {
	case err == io.EOF:
		if !b.failed && !b.done && (b.want < 0 || int64(b.buf.Len()) == b.want) {
			b.done = true
			b.commit(b.buf.Bytes())
		}
	case err != nil:
		b.failed = true
		b.buf = bytes.Buffer{}
	}
	return n, err
}

func (b *recordingBody) Close() error { return b.rc.Close() }

// replay builds a response from a stored entry.
func replay(req *http.Request, e *cachestore.Entry, status int, header http.Header) *http.Response {
	h := header.Clone()
	if h == nil {
		h = http.Header{}
	}
	h.Del(reqAcceptEncodingKey)
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        h,
		Body:          io.NopCloser(bytes.NewReader(e.Body)),
		ContentLength: int64(len(e.Body)),
		Request:       req,
	}
}
