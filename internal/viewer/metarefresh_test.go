//go:build browser

package viewer

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/nav"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

func TestMetaRefreshFromLoadedPage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/folder/first.html", http.StatusFound)
	})
	mux.HandleFunc("/folder/first.html", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<title>Start</title><META http-equiv=\"refresh\" content=\"0;URL=index.php\">")
	})
	mux.HandleFunc("/folder/index.php", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<title>Destination</title><p>Arrived</p>")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	first := loadLocation(srv.URL+"/start", "", -1)
	if first.err != nil {
		t.Fatal(first.err)
	}
	st := &browserState{hist: nav.NewHistory()}
	st.apply(first)
	t.Cleanup(func() {
		st.page.parsed.Session.Close()
		if st.page.cleanup != nil {
			st.page.cleanup()
		}
	})
	req := st.takeMetaRefresh(time.Now())
	if req == nil || req.loc != srv.URL+"/folder/index.php" || req.reload || req.frag != "" {
		t.Fatalf("incorrect refresh following an HTTP redirect: %+v", req)
	}
	if st.takeMetaRefresh(time.Now()) != nil {
		t.Fatal("refresh was dispatched twice")
	}

	target := loadRequest(req.loc, nil, netload.CacheDefault, req.frag, -1)
	if target.err != nil {
		t.Fatal(target.err)
	}
	target.replace = true
	st.apply(target)
	if got := pageTitle(st.page); got != "Destination" {
		t.Errorf("destination title = %q", got)
	}
	if st.hist.Len() != 1 || st.displayURL != req.loc || st.refresh != nil {
		t.Errorf("history length = %d, URL = %q, refresh = %+v", st.hist.Len(), st.displayURL, st.refresh)
	}
}

func TestMetaRefreshDelayAndURLPolicy(t *testing.T) {
	base, err := url.Parse("https://example.test/docs/")
	if err != nil {
		t.Fatal(err)
	}
	page := loadedPage{loc: "https://example.test/root/page.html", frag: "old", docBase: base}
	now := time.Unix(100, 0)
	d := &dom.Document{MetaRefreshes: []dom.MetaRefresh{
		{URL: "javascript:alert(1)"},
		{URL: "file:///tmp/ignored"},
		{URL: "first.html", InNoscript: true},
		{URL: "next.html?x=1#some%20text", Delay: 3 * time.Second},
		{URL: "later.html"},
	}}
	got := page.scheduleMetaRefresh(d, now, true)
	if got == nil || got.at != now.Add(3*time.Second) || got.loc != "https://example.test/docs/next.html?x=1" || got.frag != "some%20text" || got.reload {
		t.Fatalf("unexpected scheduled refresh: %+v", got)
	}
	st := &browserState{refresh: got}
	if req := st.takeMetaRefresh(now.Add(2 * time.Second)); req != nil {
		t.Fatalf("fired early: %+v", req)
	}
	st.loading = true
	if req := st.takeMetaRefresh(got.at); req != nil {
		t.Fatalf("fired over an active navigation: %+v", req)
	}
	st.loading = false
	if req := st.takeMetaRefresh(got.at); req != got {
		t.Fatalf("did not fire at deadline: %+v", req)
	}
	if fallback := page.scheduleMetaRefresh(d, now, false); fallback == nil || fallback.loc != "https://example.test/docs/first.html" {
		t.Errorf("incorrect noscript fallback: %+v", fallback)
	}

	d.MetaRefreshes = []dom.MetaRefresh{{Delay: time.Second}}
	if reload := page.scheduleMetaRefresh(d, now, true); reload == nil || !reload.reload || reload.loc != page.loc || reload.frag != page.frag {
		t.Errorf("incorrect reload: %+v", reload)
	}
}

func TestMetaRefreshLocalTarget(t *testing.T) {
	dir := t.TempDir()
	page := loadedPage{loc: filepath.Join(dir, "start.html"), fileDir: dir}
	loc, frag, ok := page.metaRefreshTarget("index%20file.html#part")
	if !ok || loc != filepath.Join(dir, "index file.html") || frag != "part" {
		t.Errorf("local target = %q, %q, %v", loc, frag, ok)
	}
	for _, href := range []string{"file:///tmp/ignored", "data:text/html,ignored", "javascript:alert(1)", "//remote.test/path"} {
		if _, _, ok := page.metaRefreshTarget(href); ok {
			t.Errorf("accepted unsupported target %q", href)
		}
	}
}
