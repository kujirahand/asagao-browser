package netload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// hostRewriteTransport sends every request to the test server,
// whatever host the URL names, and counts hits by path. It lets a
// test page reference scripts on several hosts (a blocked domain, a
// lookalike, an ordinary CDN) while a single httptest server
// answers all of them.
type hostRewriteTransport struct {
	target string // host of the test server
	base   http.RoundTripper

	mu   sync.Mutex
	hits map[string]int
}

func (t *hostRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	if t.hits == nil {
		t.hits = map[string]int{}
	}
	t.hits[req.URL.Path]++
	t.mu.Unlock()
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = t.target
	return t.base.RoundTrip(clone)
}

func (t *hostRewriteTransport) hitsFor(path string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.hits[path]
}

const scriptBlockPage = `<!doctype html>
<script src="https://www.google-analytics.com/ga.js"></script>
<script src="https://www.google-analytics.com/ga.js"></script>
<script src="https://cdn.example.com/lib.js"></script>
<script src="https://notgoogle-analytics.com/x.js"></script>
<img src="https://www.google-analytics.com/pixel.png">`

func scriptBlockServer(t *testing.T) (*httptest.Server, *hostRewriteTransport) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(scriptBlockPage))
	})
	mux.HandleFunc("/ga.js", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("var ga = 1;"))
	})
	mux.HandleFunc("/lib.js", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("var lib = 1;"))
	})
	mux.HandleFunc("/x.js", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("var x = 1;"))
	})
	mux.HandleFunc("/pixel.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(lazyTestPNG)
	})
	srv := httptest.NewServer(mux)
	rt := &hostRewriteTransport{target: strings.TrimPrefix(srv.URL, "http://"), base: http.DefaultTransport}
	return srv, rt
}

func TestScriptBlockingDisabledByDefault(t *testing.T) {
	srv, rt := scriptBlockServer(t)
	defer srv.Close()

	ld := &Loader{Client: &http.Client{Transport: rt}}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Blocked) != 0 {
		t.Errorf("Blocked = %v, want empty without a blocker", doc.Blocked)
	}
	if got := rt.hitsFor("/ga.js"); got != 1 {
		t.Errorf("ga.js fetched %d times, want 1 (nothing blocked by default)", got)
	}
}

func TestScriptBlockingBlocksOnlyListedScripts(t *testing.T) {
	srv, rt := scriptBlockServer(t)
	defer srv.Close()

	// DebugLog may be called from several goroutines at once (the
	// Loader contract), so the collected lines are mutex-guarded.
	var logsMu sync.Mutex
	var logs []string
	ld := &Loader{
		Client:        &http.Client{Transport: rt},
		ScriptBlocker: NewScriptBlocker(true, nil),
		DebugLog: func(s string) {
			logsMu.Lock()
			logs = append(logs, s)
			logsMu.Unlock()
		},
	}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()

	if got := rt.hitsFor("/ga.js"); got != 0 {
		t.Errorf("ga.js fetched %d times, want 0 (blocked domain)", got)
	}
	if got := rt.hitsFor("/lib.js"); got != 1 {
		t.Errorf("lib.js fetched %d times, want 1 (unlisted host)", got)
	}
	if got := rt.hitsFor("/x.js"); got != 1 {
		t.Errorf("x.js fetched %d times, want 1 (lookalike host is not a subdomain)", got)
	}
	if got := rt.hitsFor("/pixel.png"); got != 1 {
		t.Errorf("pixel.png fetched %d times, want 1 (only scripts are blocked)", got)
	}

	want := []string{"https://www.google-analytics.com/ga.js"}
	if len(doc.Blocked) != len(want) || doc.Blocked[0] != want[0] {
		t.Errorf("Blocked = %v, want %v (document order, deduplicated)", doc.Blocked, want)
	}

	found := false
	for _, line := range logs {
		if strings.Contains(line, "blocked") && strings.Contains(line, want[0]) {
			found = true
		}
	}
	if !found {
		t.Errorf("no debug log line reports the blocked script; logs: %v", logs)
	}

	// The blocked element keeps its original src, like a failed
	// download, while a fetched script points at a local file.
	raw, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `src="https://www.google-analytics.com/ga.js"`) {
		t.Errorf("localized page does not keep the blocked script src:\n%s", raw)
	}
	if strings.Contains(string(raw), ` src="https://cdn.example.com/lib.js"`) {
		t.Errorf("localized page still loads the fetched script by URL:\n%s", raw)
	}
}

func TestScriptBlockerMatching(t *testing.T) {
	b := NewScriptBlocker(true, []string{" Tracker.Example.com. "})
	if b == nil {
		t.Fatal("NewScriptBlocker returned nil with defaults enabled")
	}
	cases := []struct {
		url  string
		want bool
	}{
		{"https://google-analytics.com/ga.js", true},
		{"https://www.google-analytics.com/ga.js", true},
		{"https://a.b.google-analytics.com/ga.js", true},
		{"https://WWW.GOOGLE-ANALYTICS.COM/ga.js", true},
		{"https://google-analytics.com:8443/ga.js", true},
		{"https://tracker.example.com/t.js", true},
		{"https://sub.tracker.example.com/t.js", true},
		{"https://notgoogle-analytics.com/ga.js", false},
		{"https://google-analytics.com.evil.example/ga.js", false},
		{"https://example.com/ga.js", false},
		{"https://cdn.example.com/lib.js", false},
		{"file:///ga.js", false},
		{"data:text/javascript,var a=1", false},
		{"://broken", false},
	}
	for _, c := range cases {
		if got := b.Blocks(c.url); got != c.want {
			t.Errorf("Blocks(%q) = %v, want %v", c.url, got, c.want)
		}
	}

	var nilBlocker *ScriptBlocker
	if nilBlocker.Blocks("https://google-analytics.com/ga.js") {
		t.Error("nil blocker must not block")
	}
	if got := NewScriptBlocker(false, nil); got != nil {
		t.Errorf("NewScriptBlocker(false, nil) = %v, want nil", got)
	}
	if got := NewScriptBlocker(false, []string{"https://bad.example/x", ""}); got != nil {
		t.Errorf("NewScriptBlocker with only invalid domains = %v, want nil", got)
	}
	if got := NewScriptBlocker(false, []string{"example.org"}); got == nil || !got.Blocks("https://example.org/a.js") {
		t.Error("a user-listed domain alone must enable blocking for it")
	}
}
