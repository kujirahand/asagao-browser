package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// The tab tracks each document's referrer (Issue #372): a fresh
// navigation names the page it came from, a refresh keeps it, and a
// history traversal restores the referrer the entry was created with.
func TestTabReferrerTracking(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<html><body>%s</body></html>", r.URL.Path)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a, b := srv.URL+"/a", srv.URL+"/b"

	tab := NewTab(nil)
	defer tab.Close()
	if err := tab.Get(a); err != nil {
		t.Fatal(err)
	}
	if tab.referrer != "" {
		t.Errorf("first load referrer = %q, want \"\"", tab.referrer)
	}
	if err := tab.Navigate(netload.Request{URL: b}); err != nil {
		t.Fatal(err)
	}
	if tab.referrer != a {
		t.Errorf("after navigation referrer = %q, want %q", tab.referrer, a)
	}
	if err := tab.Refresh(); err != nil {
		t.Fatal(err)
	}
	if tab.referrer != a {
		t.Errorf("after refresh referrer = %q, want %q (kept)", tab.referrer, a)
	}
	if err := tab.Back(); err != nil {
		t.Fatal(err)
	}
	if tab.referrer != "" {
		t.Errorf("after Back referrer = %q, want \"\" (the first entry's own)", tab.referrer)
	}
	if err := tab.Forward(); err != nil {
		t.Fatal(err)
	}
	if tab.referrer != a {
		t.Errorf("after Forward referrer = %q, want %q", tab.referrer, a)
	}
}

// referrerFor applies the default policy (strict-origin-when-cross-
// origin) to the current page's URL.
func TestReferrerForPolicy(t *testing.T) {
	tab := NewTab(nil)
	defer func() { tab.parsed = nil; tab.Close() }()
	tab.parsed = &giobackend.Parsed{} // only the non-nil check matters here
	cases := []struct{ cur, target, want string }{
		{"https://a.example/dir/page?x=1#frag", "https://a.example/other", "https://a.example/dir/page?x=1"},
		{"https://a.example/dir/page", "https://b.example/", "https://a.example/"},
		{"https://a.example/dir/page", "http://a.example/other", ""},
		{"http://a.example/p", "https://a.example/q", "http://a.example/"},
		{"https://user:pass@a.example/p", "https://a.example/q", "https://a.example/p"},
		{"https://a.example:8443/p", "https://a.example:8443/q", "https://a.example:8443/p"},
		{"https://a.example/p", "https://a.example:443/q", "https://a.example/p"},
		{"http://a.example/p", "http://a.example:80/q", "http://a.example/p"},
		{"https://a.example/p", "https://a.example:8443/q", "https://a.example/"},
		{"https://a.example/p", "file:///tmp/x.html", ""},
	}
	for _, c := range cases {
		tab.setCurURL(c.cur)
		if got := tab.referrerFor(c.target); got != c.want {
			t.Errorf("referrerFor(cur=%q, target=%q) = %q, want %q", c.cur, c.target, got, c.want)
		}
	}
}
