package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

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
