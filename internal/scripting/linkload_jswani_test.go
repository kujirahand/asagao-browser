//go:build asagao_js

package scripting

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// linkSession starts a session whose HTTP client answers with status
// (or a transport error when status is 0) and counts the requests.
func linkSession(t *testing.T, status int, count *int32) (*jswaniSession, *syncLog) {
	t.Helper()
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		atomic.AddInt32(count, 1)
		if status == 0 {
			return nil, errors.New("boom")
		}
		return makeResponse(req, status, http.StatusText(status), "body{color:red}",
			http.Header{"Content-Type": {"text/css"}}), nil
	})}
	pageURL, _ := url.Parse("https://example.com/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	s.setHTTPClient(client)
	return s, logs
}

func TestLinkLoadStylesheet(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "a.css";
		l.addEventListener("load", function(e) { console.log("L", e.type, e.target === l); });
		l.addEventListener("error", function() { console.log("ERR"); });
		document.head.appendChild(l);
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "L load true") })
	if strings.Contains(logs.String(), "ERR") {
		t.Errorf("unexpected error: %s", logs.String())
	}
}

func TestLinkLoadPreloadStyle(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "preload"; l.as = "style"; l.href = "a.css";
		l.addEventListener("load", function(e) { console.log("L", e.type); });
		document.head.appendChild(l);
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "L load") })
}

func TestLinkErrorStatusAndTransport(t *testing.T) {
	for _, status := range []int{404, 0} {
		var n int32
		s, logs := linkSession(t, status, &n)
		s.run([]Script{{Name: "inline", Source: `
			var l = document.createElement("link");
			l.rel = "stylesheet"; l.href = "a.css";
			l.addEventListener("load", function() { console.log("LOAD"); });
			l.addEventListener("error", function(e) { console.log("ERR", e.type); });
			document.head.appendChild(l);
		`}})
		waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "ERR error") })
		s.sync(func() {})
		if strings.Contains(logs.String(), "LOAD") {
			t.Errorf("status %d: load fired: %s", status, logs.String())
		}
		s.close()
	}
}

func TestLinkSameURLSharedFetch(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		for (var i = 0; i < 2; i++) {
			var l = document.createElement("link");
			l.rel = "stylesheet"; l.href = "same.css";
			l.addEventListener("load", function() { console.log("LOAD"); });
			document.head.appendChild(l);
		}
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Count(logs.String(), "LOAD") == 2 })
	s.sync(func() {})
	if got := atomic.LoadInt32(&n); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestLinkReinsertLoadsOnce(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "a.css";
		l.addEventListener("load", function() { console.log("LOAD"); });
		document.head.appendChild(l);
		document.head.appendChild(l);
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "LOAD") })
	s.sync(func() {})
	s.sync(func() {})
	if c := strings.Count(logs.String(), "LOAD"); c != 1 {
		t.Errorf("load count = %d, want 1", c)
	}
	if got := atomic.LoadInt32(&n); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestLinkIgnoredRels(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var rels = [["icon", ""], ["preload", "image"], ["alternate stylesheet", ""]];
		rels.forEach(function(r) {
			var l = document.createElement("link");
			l.rel = r[0]; if (r[1]) l.as = r[1]; l.href = "x.png";
			l.addEventListener("load", function() { console.log("LOAD"); });
			l.addEventListener("error", function() { console.log("ERR"); });
			document.head.appendChild(l);
		});
	`}})
	s.sync(func() {})
	time.Sleep(100 * time.Millisecond)
	s.sync(func() {})
	if strings.Contains(logs.String(), "LOAD") || strings.Contains(logs.String(), "ERR") {
		t.Errorf("events fired: %s", logs.String())
	}
	if got := atomic.LoadInt32(&n); got != 0 {
		t.Errorf("requests = %d, want 0", got)
	}
}

func TestLinkDetachedSubtree(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var holder = document.createElement("div");
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "a.css";
		l.addEventListener("load", function() { console.log("LOAD"); });
		holder.appendChild(l);
	`}})
	s.sync(func() {})
	time.Sleep(50 * time.Millisecond)
	s.sync(func() {})
	if got := atomic.LoadInt32(&n); got != 0 {
		t.Fatalf("requests before connect = %d, want 0", got)
	}
	if _, _, err := s.eval(`document.body.appendChild(holder); 1`, "later"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "LOAD") })
}

func TestLinkDataURL(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "data:text/css,p%7Bcolor:red%7D";
		l.addEventListener("load", function() { console.log("LOAD"); });
		document.head.appendChild(l);
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "LOAD") })
	if got := atomic.LoadInt32(&n); got != 0 {
		t.Errorf("requests = %d, want 0", got)
	}
}

func TestLoadWaitsForDynamicLink(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		window.addEventListener("load", function() { console.log("load-after"); });
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "a.css";
		l.addEventListener("load", function() { console.log("link-first"); });
		document.head.appendChild(l);
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "load-after") })
	got := logs.String()
	if !strings.Contains(got, "link-first") || strings.Index(got, "link-first") > strings.Index(got, "load-after") {
		t.Errorf("window load did not wait for the link: %s", got)
	}
}

func TestLinkFailedURLShared(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 404, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		function mk(tag) {
			var l = document.createElement("link");
			l.rel = "stylesheet"; l.href = "gone.css";
			l.addEventListener("load", function() { console.log("LOAD", tag); });
			l.addEventListener("error", function() { console.log("ERR", tag); });
			return l;
		}
		window.mk = mk;
		document.head.appendChild(mk("A"));
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "ERR A") })
	if _, _, err := s.eval(`document.head.appendChild(mk("B")); 1`, "later"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "ERR B") })
	s.sync(func() {})
	if strings.Contains(logs.String(), "LOAD") {
		t.Errorf("load fired: %s", logs.String())
	}
	if got := atomic.LoadInt32(&n); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

// errAfterReader returns a few bytes and then fails.
type errAfterReader struct{ sent bool }

func (r *errAfterReader) Read(p []byte) (int, error) {
	if !r.sent {
		r.sent = true
		return copy(p, "body{"), nil
	}
	return 0, errors.New("connection reset")
}

func (r *errAfterReader) Close() error { return nil }

func TestLinkBodyReadError(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		resp := makeResponse(req, 200, "OK", "", http.Header{"Content-Type": {"text/css"}})
		resp.Body = &errAfterReader{}
		return resp, nil
	})}
	pageURL, _ := url.Parse("https://example.com/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "a.css";
		l.addEventListener("load", function() { console.log("LOAD"); });
		l.addEventListener("error", function() { console.log("ERR"); });
		document.head.appendChild(l);
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "ERR") })
	s.sync(func() {})
	if strings.Contains(logs.String(), "LOAD") {
		t.Errorf("load fired: %s", logs.String())
	}
}

func TestLinkHrefChangeDuringFetch(t *testing.T) {
	release := make(chan struct{})
	var reqA, reqB int32
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "a.css") {
			atomic.AddInt32(&reqA, 1)
			<-release
		} else {
			atomic.AddInt32(&reqB, 1)
		}
		return makeResponse(req, 200, "OK", "body{color:red}",
			http.Header{"Content-Type": {"text/css"}}), nil
	})}
	pageURL, _ := url.Parse("https://example.com/page.html")
	logs := &syncLog{}
	s := startSession(parseDoc(t, `<p>x</p>`), pageURL, nil, logs.add,
		newFakeClock(), 5*time.Second, defaultMemLimit)
	defer s.close()
	s.setHTTPClient(client)
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "stylesheet"; l.href = "a.css";
		l.addEventListener("load", function(e) { console.log("LOADED", e.target.href); });
		l.addEventListener("error", function() { console.log("ERR"); });
		document.head.appendChild(l);
	`}})
	if _, _, err := s.eval(`l.href = "b.css"; document.head.appendChild(l); 1`, "change"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "LOADED") })
	close(release)
	waitUntil(t, 5*time.Second, func() bool { return atomic.LoadInt32(&reqA) == 1 })
	s.sync(func() {})
	time.Sleep(100 * time.Millisecond)
	s.sync(func() {})
	got := logs.String()
	if c := strings.Count(got, "LOADED"); c != 1 {
		t.Errorf("load count = %d, want 1: %s", c, got)
	}
	if !strings.Contains(got, "b.css") || strings.Contains(got, "a.css") || strings.Contains(got, "ERR") {
		t.Errorf("unexpected events: %s", got)
	}
	if a, b := atomic.LoadInt32(&reqA), atomic.LoadInt32(&reqB); a != 1 || b != 1 {
		t.Errorf("requests a=%d b=%d, want 1 each", a, b)
	}
}

func TestLinkIDLReflection(t *testing.T) {
	var n int32
	s, logs := linkSession(t, 200, &n)
	defer s.close()
	s.run([]Script{{Name: "inline", Source: `
		var l = document.createElement("link");
		l.rel = "preload"; l.as = "style"; l.media = "print"; l.type = "text/css";
		console.log("ATTR", l.getAttribute("rel"), l.getAttribute("as"), l.getAttribute("media"), l.getAttribute("type"));
		l.setAttribute("rel", "stylesheet"); l.setAttribute("as", "script");
		l.setAttribute("media", "screen"); l.setAttribute("type", "text/x");
		console.log("PROP", l.rel, l.as, l.media, l.type);
	`}})
	waitUntil(t, 5*time.Second, func() bool { return strings.Contains(logs.String(), "PROP") })
	got := logs.String()
	if !strings.Contains(got, "ATTR preload style print text/css") {
		t.Errorf("property -> attribute: %s", got)
	}
	if !strings.Contains(got, "PROP stylesheet script screen text/x") {
		t.Errorf("attribute -> property: %s", got)
	}
}
