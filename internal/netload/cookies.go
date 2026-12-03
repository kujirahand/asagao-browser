package netload

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kujirahand/asagao-browser/internal/reqguard"
)

// cookieSaveDelay is the debounce interval: records arriving within it
// are written together.
const cookieSaveDelay = 200 * time.Millisecond

// DefaultCookiePath returns the default cookie file path: the value of
// ASAGAO_COOKIE_FILE if set, otherwise
// os.UserConfigDir()/asagao-browser/cookies.json.
func DefaultCookiePath() (string, error) {
	if p := os.Getenv("ASAGAO_COOKIE_FILE"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "asagao-browser", "cookies.json"), nil
}

// cookieRecord is one persisted Set-Cookie response header.
type cookieRecord struct {
	URL       string    `json:"url"`
	SetCookie string    `json:"set_cookie"`
	Expires   time.Time `json:"expires"`
}

// cookieStore remembers persistent cookies seen in responses and writes
// them to a file. The standard cookiejar cannot be enumerated, so the
// Set-Cookie headers are recorded and replayed into the jar at startup.
type cookieStore struct {
	path string

	mu      sync.Mutex
	records map[string]cookieRecord
	timer   *time.Timer

	writeMu sync.Mutex // serializes file writes so snapshots land in order
}

// NewPersistentClient returns a client (see NewClient) whose cookies are
// persisted to path. Saved cookies are replayed into its jar. A corrupt
// file is ignored with a warning on standard error; an unusable
// directory is an error.
func NewPersistentClient(path string) (*http.Client, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	c := NewClient()
	if c.Jar == nil {
		return nil, errors.New("netload: cookie jar unavailable")
	}
	s := &cookieStore{path: path, records: map[string]cookieRecord{}}
	s.load(c)
	// c.Transport is the guarded transport from NewClient; WithCache later
	// layers the cache between the cookie transport and it.
	c.Transport = &cookieTransport{base: c.Transport, store: s}
	return c, nil
}

// FlushPending writes any recorded but not yet saved cookies of a
// client created by NewPersistentClient. Call it before exit so a
// cookie received just before shutdown is not lost to the save
// debounce. Other clients are ignored.
func FlushPending(c *http.Client) {
	if c == nil {
		return
	}
	t, ok := c.Transport.(*cookieTransport)
	if !ok {
		return
	}
	t.store.mu.Lock()
	if t.store.timer != nil {
		t.store.timer.Stop()
		t.store.timer = nil
	}
	t.store.mu.Unlock()
	t.store.flush()
}

// load reads the file, drops expired records and replays the rest into
// the client's jar.
func (s *cookieStore) load(c *http.Client) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "asagao-browser: cannot read cookie file %s: %v\n", s.path, err)
		}
		return
	}
	var recs []cookieRecord
	if err := json.Unmarshal(data, &recs); err != nil {
		fmt.Fprintf(os.Stderr, "asagao-browser: ignoring corrupt cookie file %s: %v\n", s.path, err)
		return
	}
	now := time.Now()
	for _, r := range recs {
		if !r.Expires.After(now) {
			continue
		}
		u, err := url.Parse(r.URL)
		if err != nil {
			continue
		}
		ck, err := http.ParseSetCookie(r.SetCookie)
		if err != nil {
			continue
		}
		key := recordKey(ck, u)
		s.records[key] = r
		// Max-Age is relative to the original response; the recorded
		// absolute expiry is authoritative.
		ck.MaxAge = 0
		ck.Expires = r.Expires
		c.Jar.SetCookies(u, []*http.Cookie{ck})
	}
}

// recordKey identifies a cookie by name, domain and path, matching
// the jar's own replacement identity: a host-only cookie uses the
// request host as its domain, so it shares a key with an explicit
// Domain=<host> cookie for the same name and path. Cookies without
// an explicit Path get the request URL's default path.
func recordKey(ck *http.Cookie, u *url.URL) string {
	domain := strings.ToLower(strings.TrimPrefix(ck.Domain, "."))
	if domain == "" {
		domain = strings.ToLower(u.Hostname())
	}
	p := ck.Path
	if p == "" || p[0] != '/' {
		p = defaultCookiePath(u)
	}
	return ck.Name + "\x00" + domain + "\x00" + p
}

// defaultCookiePath is the RFC 6265 default-path of the request URL:
// the path up to but not including its last '/'. It is not cleaned;
// "//foo/bar" has the default path "//foo".
func defaultCookiePath(u *url.URL) string {
	p := u.Path
	if p == "" || p[0] != '/' {
		return "/"
	}
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return "/"
}

// record applies one response Set-Cookie header to the store.
func (s *cookieStore) record(u *url.URL, header string) {
	ck, err := http.ParseSetCookie(header)
	if err != nil {
		return
	}
	key := recordKey(ck, u)
	now := time.Now()

	var expires time.Time
	switch {
	case ck.MaxAge < 0:
		// Max-Age=0 or negative: deletion; expires stays zero.
	case ck.MaxAge > 0:
		expires = now.Add(time.Duration(ck.MaxAge) * time.Second)
	case !ck.Expires.IsZero():
		expires = ck.Expires
	}
	persist := expires.After(now)

	s.mu.Lock()
	defer s.mu.Unlock()
	_, had := s.records[key]
	if persist {
		s.records[key] = cookieRecord{URL: u.String(), SetCookie: header, Expires: expires}
	} else if had {
		// Session cookie or deletion: the latest instruction wins.
		delete(s.records, key)
	} else {
		return
	}
	s.scheduleSaveLocked()
}

func (s *cookieStore) scheduleSaveLocked() {
	if s.timer != nil {
		return
	}
	s.timer = time.AfterFunc(cookieSaveDelay, s.flush)
}

// flush snapshots the live records and writes them out.
func (s *cookieStore) flush() {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.mu.Lock()
	s.timer = nil
	now := time.Now()
	recs := make([]cookieRecord, 0, len(s.records))
	for k, r := range s.records {
		if !r.Expires.After(now) {
			delete(s.records, k)
			continue
		}
		recs = append(recs, r)
	}
	s.mu.Unlock()

	sort.Slice(recs, func(i, j int) bool {
		if recs[i].URL != recs[j].URL {
			return recs[i].URL < recs[j].URL
		}
		return recs[i].SetCookie < recs[j].SetCookie
	})
	if err := writeFileAtomic(s.path, recs); err != nil {
		fmt.Fprintf(os.Stderr, "asagao-browser: cannot save cookies to %s: %v\n", s.path, err)
	}
}

// writeFileAtomic writes recs as JSON via a temporary file in the same
// directory followed by a rename.
func writeFileAtomic(p string, recs []cookieRecord) error {
	data, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".cookies-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	ok = true
	return nil
}

// cookieTransport delegates to base and records every Set-Cookie
// header of each response (including each redirect hop).
type cookieTransport struct {
	base  http.RoundTripper
	store *cookieStore
}

func (t *cookieTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	// A request whose credentials mode forbids cookies must not have
	// its response's cookies persisted either (Issue #245); the
	// caller marks such requests through reqguard.SuppressCookieStore.
	if !reqguard.CookieStoreSuppressed(req.Context()) {
		for _, h := range resp.Header.Values("Set-Cookie") {
			t.store.record(req.URL, h)
		}
	}
	return resp, nil
}
