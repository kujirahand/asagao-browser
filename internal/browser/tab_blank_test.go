package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/netload"
)

func TestTabGetAboutBlank(t *testing.T) {
	tab := NewTab(&netload.Loader{Client: netload.NewClient()})
	tab.Timeout = 5 * time.Second
	tab.Settle = 100 * time.Millisecond

	if err := tab.Get("about:blank"); err != nil {
		t.Fatalf("Get(about:blank): %v", err)
	}
	if got := tab.CurrentURL(); got != "about:blank" {
		t.Errorf("CurrentURL() = %q, want about:blank", got)
	}
	if tab.Doc() == nil {
		t.Error("Doc() = nil, want the parsed blank document")
	}
	if got := tab.Title(); got != "" {
		t.Errorf("Title() = %q, want empty", got)
	}

	// A real page can follow, and blank can be revisited.
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<!DOCTYPE html><html><head><title>Page A</title></head><body><p>hello</p></body></html>")
	}))
	defer site.Close()
	if err := tab.Get(site.URL + "/a.html"); err != nil {
		t.Fatalf("Get(page after blank): %v", err)
	}
	if got := tab.Title(); got != "Page A" {
		t.Errorf("Title() after page = %q, want Page A", got)
	}
	if err := tab.Get("about:blank"); err != nil {
		t.Fatalf("Get(about:blank again): %v", err)
	}
	if got := tab.CurrentURL(); got != "about:blank" {
		t.Errorf("CurrentURL() = %q, want about:blank", got)
	}
}
