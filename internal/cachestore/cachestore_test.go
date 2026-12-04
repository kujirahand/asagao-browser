package cachestore

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"
)

func open(t *testing.T, max int64) *Store {
	t.Helper()
	s, err := Open(t.TempDir(), max)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func entry(body string) *Entry {
	return &Entry{
		Status:   200,
		Header:   http.Header{"Content-Type": {"text/html"}, "Etag": {`"x"`}},
		StoredAt: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC),
		Body:     []byte(body),
	}
}

func TestRoundTrip(t *testing.T) {
	s := open(t, 0)
	u := "https://example.com/a?b=c"
	in := entry("hello")
	if err := s.Put(u, in); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Get(u)
	if !ok {
		t.Fatal("miss")
	}
	if got.URL != u || got.Status != 200 || string(got.Body) != "hello" ||
		!got.StoredAt.Equal(in.StoredAt) || !reflect.DeepEqual(got.Header, in.Header) {
		t.Errorf("got %+v", got)
	}
	s.Delete(u)
	if _, ok := s.Get(u); ok {
		t.Error("hit after Delete")
	}
	if _, ok := s.Get("https://example.com/none"); ok {
		t.Error("hit for unknown URL")
	}
}

func TestEmptyBody(t *testing.T) {
	s := open(t, 0)
	if err := s.Put("u", entry("")); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Get("u"); !ok || len(got.Body) != 0 {
		t.Errorf("got %+v, %v", got, ok)
	}
}

func TestCorruptIsMiss(t *testing.T) {
	u := "https://example.com/"
	for name, mutate := range map[string]func([]byte) []byte{
		"truncated":  func(b []byte) []byte { return b[:len(b)-3] },
		"extra":      func(b []byte) []byte { return append(b, 'x') },
		"bad magic":  func(b []byte) []byte { b[0] ^= 0xff; return b },
		"empty":      func([]byte) []byte { return nil },
		"bad length": func(b []byte) []byte { b[len(b)-1]++; return b },
	} {
		t.Run(name, func(t *testing.T) {
			s := open(t, 0)
			if err := s.Put(u, entry("body")); err != nil {
				t.Fatal(err)
			}
			p := s.path(u)
			b, _ := os.ReadFile(p)
			if err := os.WriteFile(p, mutate(b), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, ok := s.Get(u); ok {
				t.Error("corrupt entry was a hit")
			}
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Error("corrupt file not discarded")
			}
		})
	}
}

func TestURLMismatchIsMiss(t *testing.T) {
	s := open(t, 0)
	if err := s.Put("https://a.example/", entry("a")); err != nil {
		t.Fatal(err)
	}
	// Pretend https://b.example/ hashes to the same file.
	src, dst := s.path("https://a.example/"), s.path("https://b.example/")
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("https://b.example/"); ok {
		t.Error("entry for another URL was a hit")
	}
}

func TestStripsHeaders(t *testing.T) {
	s := open(t, 0)
	e := entry("x")
	e.Header = http.Header{
		"Content-Type":        {"text/plain"},
		"Set-Cookie":          {"a=b"},
		"Connection":          {"close, X-Custom"},
		"X-Custom":            {"1"},
		"Keep-Alive":          {"timeout=5"},
		"Proxy-Authenticate":  {"Basic"},
		"Proxy-Authorization": {"Basic x"},
		"Te":                  {"trailers"},
		"Trailer":             {"Expires"},
		"Transfer-Encoding":   {"chunked"},
		"Upgrade":             {"h2c"},
		"Cache-Control":       {"max-age=60"},
	}
	if err := s.Put("u", e); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get("u")
	want := http.Header{"Content-Type": {"text/plain"}, "Cache-Control": {"max-age=60"}}
	if !reflect.DeepEqual(got.Header, want) {
		t.Errorf("header = %v, want %v", got.Header, want)
	}
	if e.Header.Get("Set-Cookie") == "" {
		t.Error("Put modified the caller's header")
	}
}

func TestEvictsOldestFirst(t *testing.T) {
	body := string(bytes.Repeat([]byte("x"), 1000))
	s := open(t, 3500) // room for about three entries
	base := time.Now().Add(-time.Hour)
	for i := 0; i < 3; i++ {
		u := fmt.Sprintf("u%d", i)
		if err := s.Put(u, entry(body)); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(s.path(u), mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	// A hit on u0 makes it the most recently used of the three.
	if _, ok := s.Get("u0"); !ok {
		t.Fatal("u0 missing before eviction")
	}
	if err := s.Put("u3", entry(body)); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("u1"); ok {
		t.Error("oldest entry u1 survived")
	}
	for _, u := range []string{"u0", "u3"} {
		if _, ok := s.Get(u); !ok {
			t.Errorf("%s was evicted", u)
		}
	}
	_, total := s.scan()
	if total > 3500*9/10 {
		t.Errorf("store is %d bytes after eviction, want <= 90%% of limit", total)
	}
}

func TestOpenEvictsExisting(t *testing.T) {
	dir := t.TempDir()
	big, _ := Open(dir, 0)
	for i := 0; i < 5; i++ {
		if err := big.Put(fmt.Sprintf("u%d", i), entry(string(make([]byte, 1000)))); err != nil {
			t.Fatal(err)
		}
	}
	small, err := Open(dir, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if _, total := small.scan(); total > 1800 {
		t.Errorf("total %d after reopen with smaller limit", total)
	}
}

func TestPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows file modes do not report ACLs")
	}
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "cache"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("u", entry("x")); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{s.root, filepath.Dir(s.path("u"))} {
		fi, err := os.Stat(d)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o700 {
			t.Errorf("%s mode %v, want 0700", d, fi.Mode().Perm())
		}
	}
}

func TestConcurrent(t *testing.T) {
	s := open(t, 20000)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				u := fmt.Sprintf("https://example.com/%d", i%10) // shared keys
				want := fmt.Sprintf("body-%d", i%10)
				if err := s.Put(u, entry(want)); err != nil {
					t.Error(err)
					return
				}
				if e, ok := s.Get(u); ok && string(e.Body) != want {
					t.Errorf("body %q for %s, want %q", e.Body, u, want)
					return
				}
				if i%25 == 0 {
					s.Delete(u)
				}
			}
		}(g)
	}
	wg.Wait()
}
