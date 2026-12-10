package netload

import (
	"bytes"
	"context"
	"fmt"
	"image"
	imgpng "image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/html"
)

func TestLoadLocalizesResources(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head>
<link rel="stylesheet" href="/style.css">
<style>h1 { background: url(/bg.png) }</style>
</head><body><h1>hi</h1><img src="/img.png"></body></html>`)
	})
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, `p { background: url("img2.png") }`)
	})
	png := []byte{0x89, 'P', 'N', 'G'}
	for _, p := range []string{"/img.png", "/bg.png", "/img2.png"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			w.Write(png)
		})
	}
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if doc.Base.String() != srv.URL+"/page" {
		t.Errorf("base = %v", doc.Base)
	}
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	// The linked stylesheet is inlined and remote references are
	// rewritten to hashed local file names.
	if strings.Contains(html, "<link") {
		t.Errorf("stylesheet link not inlined: %s", html)
	}
	for _, want := range []string{"background: url(", ".png)"} {
		if !strings.Contains(html, want) {
			t.Errorf("localized html missing %q: %s", want, html)
		}
	}
	if strings.Contains(html, "/img.png") || strings.Contains(html, "/bg.png") {
		t.Errorf("remote image reference left in place: %s", html)
	}
	if strings.Contains(html, "img2.png") {
		t.Errorf("linked stylesheet url() not rewritten: %s", html)
	}
	// Three downloaded resources sit next to index.html.
	entries, err := os.ReadDir(filepath.Dir(doc.Path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("temp dir = %v, want index.html + 3 resources", names)
	}
}

// A stylesheet that redirects must have its url() references resolved
// against the final URL, not the pre-redirect href.
func TestLoadCSSRedirectBase(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<link rel="stylesheet" href="/style.css">`)
	})
	mux.HandleFunc("/style.css", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/assets/v2/style.css", http.StatusFound)
	})
	mux.HandleFunc("/assets/v2/style.css", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `p { background: url("img2.png") }`)
	})
	mux.HandleFunc("/assets/v2/img2.png", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
	b, _ := os.ReadFile(doc.Path)
	if strings.Contains(string(b), "img2.png") {
		t.Errorf("url() from redirected stylesheet not rewritten: %s", b)
	}
}

// A missing subresource is recorded in Failed and its reference is
// left in place; the load itself succeeds.
func TestLoadFailedResource(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<img src="/missing.png"><img src="data:,">`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 1 || !strings.HasSuffix(doc.Failed[0], "/missing.png") {
		t.Errorf("failed = %v, want the missing image", doc.Failed)
	}
	b, _ := os.ReadFile(doc.Path)
	if !strings.Contains(string(b), "/missing.png") {
		t.Errorf("failed reference should stay: %s", b)
	}
	if !strings.Contains(string(b), "data:,") {
		t.Errorf("data: URI should stay untouched: %s", b)
	}
}

func TestLoadLocalizesScripts(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<script src="/app.js"></script><script src="/gone.js"></script><script>inline()</script>`)
	})
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `console.log("hi")`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	b, _ := os.ReadFile(doc.Path)
	html := string(b)
	if strings.Contains(html, `src="/app.js"`) || !strings.Contains(html, `.js"></script>`) {
		t.Errorf("script src not rewritten: %s", html)
	}
	if !strings.Contains(html, `src="/gone.js"`) {
		t.Errorf("failed script src should stay: %s", html)
	}
	if len(doc.Failed) != 1 || !strings.HasSuffix(doc.Failed[0], "/gone.js") {
		t.Errorf("failed = %v, want gone.js", doc.Failed)
	}
	entries, _ := os.ReadDir(filepath.Dir(doc.Path))
	if len(entries) != 2 {
		t.Errorf("temp dir has %d entries, want index.html + the script", len(entries))
	}
}

// Non-UTF-8 documents are converted by the charset reader.
func TestLoadShiftJIS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=Shift_JIS")
		// "あい" in Shift_JIS.
		w.Write([]byte{0x82, 0xA0, 0x82, 0xA2})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	b, _ := os.ReadFile(doc.Path)
	if !strings.Contains(string(b), "あい") {
		t.Errorf("Shift_JIS not decoded to UTF-8: %q", b)
	}
}

// Cleanup removes the temporary directory.
func TestCleanupRemovesDir(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<p>hi</p>`)
	}))
	defer srv.Close()
	doc, err := Load(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(doc.Path)
	doc.Cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("temp dir still exists after Cleanup: %v", err)
	}
}

func TestLoaderPost(t *testing.T) {
	var gotMethod, gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		io.WriteString(w, `<p>ok</p>`)
	}))
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{
		Method:      http.MethodPost,
		URL:         srv.URL,
		Body:        []byte("a=1&b=2"),
		ContentType: "application/x-www-form-urlencoded",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if gotMethod != http.MethodPost || gotBody != "a=1&b=2" || gotCT != "application/x-www-form-urlencoded" {
		t.Errorf("server saw method=%q body=%q content-type=%q", gotMethod, gotBody, gotCT)
	}
}

func TestLoaderCharset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=Shift_JIS")
		w.Write([]byte{0x82, 0xA0, 0x82, 0xA2})
	}))
	defer srv.Close()

	doc, err := (&Loader{}).Load(context.Background(), Request{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if !strings.Contains(doc.Charset, "shift") {
		t.Errorf("Charset = %q, want shift-jis", doc.Charset)
	}
}

type recordingTransport struct {
	urls []string
}

func (rt *recordingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.urls = append(rt.urls, r.URL.String())
	return http.DefaultTransport.RoundTrip(r)
}

func TestLoaderInjectedClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/img.png" {
			w.Write([]byte{0x89, 'P', 'N', 'G'})
			return
		}
		io.WriteString(w, `<img src="/img.png">`)
	}))
	defer srv.Close()

	rt := &recordingTransport{}
	doc, err := (&Loader{Client: &http.Client{Transport: rt}}).Load(context.Background(), Request{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(rt.urls) != 2 {
		t.Errorf("transport saw %v, want page and image", rt.urls)
	}
}

func TestLoaderCanceledContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<p>hi</p>`)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&Loader{}).Load(ctx, Request{URL: srv.URL}); err == nil {
		t.Error("want error for canceled context")
	}
}

// TestLoadHTTPErrorRendersBody: a 404 whose response carries a body
// is rendered, not failed (Issue #304). http.NotFoundHandler answers
// with the plain-text body "404 page not found".
func TestLoadHTTPErrorRendersBody(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	doc, err := Load(srv.URL)
	if err != nil {
		t.Fatalf("Load(404 with body): %v", err)
	}
	defer doc.Cleanup()
	if doc.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d, want 404", doc.StatusCode)
	}
	if !strings.Contains(doc.Source, "404 page not found") {
		t.Errorf("Source = %q, want the 404 body", doc.Source)
	}
}

// TestLoadForbiddenWithBodyRenders: a login-required 403 page is
// rendered with its own content (Issue #304).
func TestLoadForbiddenWithBodyRenders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `<html><body><h1>Please log in</h1></body></html>`)
	}))
	defer srv.Close()
	doc, err := Load(srv.URL)
	if err != nil {
		t.Fatalf("Load(403 with body): %v", err)
	}
	defer doc.Cleanup()
	if doc.StatusCode != http.StatusForbidden {
		t.Errorf("StatusCode = %d, want 403", doc.StatusCode)
	}
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Please log in") {
		t.Errorf("rendered document = %q, want the 403 page body", b)
	}
}

// TestLoadEmptyErrorShowsStatusPage: an error response with no body
// becomes a generated page naming the status code (Issue #304).
func TestLoadEmptyErrorShowsStatusPage(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		doc, err := Load(srv.URL)
		srv.Close()
		if err != nil {
			t.Fatalf("Load(empty %d): %v", status, err)
		}
		defer doc.Cleanup()
		if doc.StatusCode != status {
			t.Errorf("StatusCode = %d, want %d", doc.StatusCode, status)
		}
		b, err := os.ReadFile(doc.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), http.StatusText(status)) || !strings.Contains(doc.Source, "error") {
			t.Errorf("status page for %d = %q (Source %q), want it to name the status and the error", status, b, doc.Source)
		}
	}
}

// TestLoadServerErrorWithBodyStillFails: a 5xx response with a body
// stays a load error; only 4xx bodies are rendered (Issue #304).
func TestLoadServerErrorWithBodyStillFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `<html><body>boom</body></html>`)
	}))
	defer srv.Close()
	if _, err := Load(srv.URL); err == nil {
		t.Error("want error for 500 with body")
	}
}

// TestLoadEmptyNonstandardStatusStillFails: the generated status
// page covers 4xx/5xx only; a nonstandard empty 600 stays an error.
func TestLoadEmptyNonstandardStatusStillFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(600)
	}))
	defer srv.Close()
	if _, err := Load(srv.URL); err == nil {
		t.Error("want error for empty 600")
	}
}

type trackingBody struct {
	read *bool
}

func (b trackingBody) Read([]byte) (int, error) {
	*b.read = true
	return 0, io.EOF
}
func (b trackingBody) Close() error { return nil }

// TestFetchRejectsStatusWithoutReadingBody: the strict subresource
// fetch rejects a non-2xx status from the headers alone, so a huge
// or slow error body cannot delay the page.
func TestFetchRejectsStatusWithoutReadingBody(t *testing.T) {
	read := false
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			Status:        "404 Not Found",
			StatusCode:    http.StatusNotFound,
			Header:        make(http.Header),
			Body:          trackingBody{read: &read},
			Request:       r,
			ContentLength: -1,
		}, nil
	})}
	_, _, _, err := fetch(context.Background(), client, Request{URL: "http://example.com/x.css"}, 1024, true)
	if err == nil || !strings.Contains(err.Error(), "http status 404") {
		t.Fatalf("fetch error = %v, want http status 404", err)
	}
	if read {
		t.Error("fetch read the body of a rejected subresource response")
	}
}

// TestLoadErrorPageSubresourceStillFails: subresources of a rendered
// 4xx page keep the strict rule; a 404 stylesheet is recorded in
// Failed, not rendered into the page (Issue #304).
func TestLoadErrorPageSubresourceStillFails(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `<html><head><link rel="stylesheet" href="/missing.css"></head><body>login</body></html>`)
	})
	mux.HandleFunc("/missing.css", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `this is not css`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defer doc.Cleanup()
	found := false
	for _, f := range doc.Failed {
		if strings.HasSuffix(f, "/missing.css") {
			found = true
		}
	}
	if !found {
		t.Errorf("Failed = %v, want the 404 stylesheet recorded", doc.Failed)
	}
	b, _ := os.ReadFile(doc.Path)
	if strings.Contains(string(b), "this is not css") {
		t.Errorf("rendered document contains the 404 subresource body: %q", b)
	}
}

func TestCookieAcrossRedirects(t *testing.T) {
	var mu sync.Mutex
	var homeCookie string
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
		http.Redirect(w, r, "/home", http.StatusFound)
	})
	mux.HandleFunc("/home", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		homeCookie = r.Header.Get("Cookie")
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>home</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ld := &Loader{Client: NewClient()}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/login"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(homeCookie, "sid=abc") {
		t.Errorf("/home Cookie = %q, want sid=abc", homeCookie)
	}
}

func TestCookieSentToSubresource(t *testing.T) {
	var mu sync.Mutex
	var imgCookie string
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "xyz", Path: "/"})
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body><img src="/img.png"></body></html>`)
	})
	mux.HandleFunc("/img.png", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		imgCookie = r.Header.Get("Cookie")
		mu.Unlock()
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ld := &Loader{Client: NewClient()}
	doc, err := ld.Load(context.Background(), Request{URL: srv.URL + "/page"})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(imgCookie, "sid=xyz") {
		t.Errorf("/img.png Cookie = %q, want sid=xyz", imgCookie)
	}
}

func TestSecureCookieNotSentOverHTTP(t *testing.T) {
	var mu sync.Mutex
	var second string
	mux := http.NewServeMux()
	mux.HandleFunc("/set", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "sec=1; Secure; Path=/")
		w.Header().Add("Set-Cookie", "plain=1; Path=/")
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>set</body></html>`)
	})
	mux.HandleFunc("/other", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		second = r.Header.Get("Cookie")
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>other</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// The standard jar treats loopback as a secure context (as
	// browsers do), so it would send a Secure cookie to 127.0.0.1
	// even over http. Use a non-loopback host name, dialed to the
	// test server, to observe the plain-http exclusion.
	client := NewClient()
	client.Transport = &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}
	ld := &Loader{Client: client}
	for _, p := range []string{"/set", "/other"} {
		doc, err := ld.Load(context.Background(), Request{URL: "http://asagao.test" + p})
		if err != nil {
			t.Fatal(err)
		}
		doc.Cleanup()
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(second, "plain=1") {
		t.Errorf("Cookie = %q, want plain=1", second)
	}
	if strings.Contains(second, "sec=") {
		t.Errorf("Cookie = %q, Secure cookie must not be sent over http", second)
	}
}

func TestPackageLoadKeepsCookies(t *testing.T) {
	var mu sync.Mutex
	var second string
	mux := http.NewServeMux()
	mux.HandleFunc("/first", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "pkgloadkeeps", Value: "1", Path: "/"})
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>first</body></html>`)
	})
	mux.HandleFunc("/second", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		second = r.Header.Get("Cookie")
		mu.Unlock()
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<html><body>second</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	for _, p := range []string{"/first", "/second"} {
		doc, err := Load(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		doc.Cleanup()
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(second, "pkgloadkeeps=1") {
		t.Errorf("/second Cookie = %q, want pkgloadkeeps=1", second)
	}
}

func TestLoadSkipsNonJavaScriptScripts(t *testing.T) {
	var dataHits, moduleHits int32
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<script type="application/json" src="/data.js"></script><script type="module" src="/mod.js"></script>`)
	})
	mux.HandleFunc("/data.js", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&dataHits, 1)
		io.WriteString(w, `{}`)
	})
	mux.HandleFunc("/mod.js", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&moduleHits, 1)
		io.WriteString(w, `export {}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if dataHits != 0 || moduleHits != 1 {
		t.Errorf("script requests: data=%d module=%d, want 0 and 1", dataHits, moduleHits)
	}
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none (skipped scripts are not failures)", doc.Failed)
	}
}

// An empty stylesheet (200 with no body) is a valid sheet, not a
// failure (issue #67: google.com serves one).
func TestLoadEmptyStylesheet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<link rel="stylesheet" href="/empty.css"><p>x</p>`)
	})
	mux.HandleFunc("/empty.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=UTF-8")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
	b, _ := os.ReadFile(doc.Path)
	if strings.Contains(string(b), "<link") {
		t.Errorf("empty stylesheet link not inlined: %s", b)
	}
}

// A stylesheet that cannot be fetched keeps its link, rewritten to the
// absolute URL so the engine ignores it instead of reading a local file
// (issue #67).
func TestLoadFailedStylesheetAbsolute(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<link rel="stylesheet" href="/gone.css"><p>x</p>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 1 || !strings.HasSuffix(doc.Failed[0], "/gone.css") {
		t.Errorf("failed = %v, want gone.css", doc.Failed)
	}
	b, _ := os.ReadFile(doc.Path)
	if !strings.Contains(string(b), `href="`+srv.URL+`/gone.css"`) {
		t.Errorf("failed stylesheet href not made absolute: %s", b)
	}
}

// Issue #77: url(%23a) inside an SVG data: URI is a fragment, not a resource.
func TestIsFragmentRef(t *testing.T) {
	for _, ref := range []string{"", "#a", "%23a", "%23clip0_3_131", "data:image/png;base64,AA"} {
		if !isFragmentRef(ref) {
			t.Errorf("isFragmentRef(%q) = false, want true", ref)
		}
	}
	for _, ref := range []string{"a.png", "/img/b.svg#x", "https://e.com/c.png"} {
		if isFragmentRef(ref) {
			t.Errorf("isFragmentRef(%q) = true, want false", ref)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestLoadStandaloneSVG(t *testing.T) {
	const svgBody = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><title>画像</title><rect width="10" height="10"/></svg>`
	ld := &Loader{Client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"image/svg+xml"}},
			Body:       io.NopCloser(strings.NewReader(svgBody)),
			Request:    req,
		}, nil
	})}}
	doc, err := ld.Load(context.Background(), Request{URL: "https://example.com/kujira.svg"})
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	defer doc.Cleanup()
	if !strings.HasSuffix(doc.Path, ".svg") {
		t.Errorf("Path = %q, want .svg suffix", doc.Path)
	}
	got, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != svgBody {
		t.Errorf("saved SVG mismatch: got %q, want %q", string(got), svgBody)
	}
}

func TestLoadStandalonePNG(t *testing.T) {
	var buf bytes.Buffer
	if err := imgpng.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 12, 8))); err != nil {
		t.Fatal(err)
	}
	want := buf.Bytes()
	ld := &Loader{Client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"image/png"}},
			Body:       io.NopCloser(bytes.NewReader(want)),
			Request:    req,
		}, nil
	})}}
	doc, err := ld.Load(context.Background(), Request{URL: "https://example.com/photo.png"})
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	defer doc.Cleanup()
	if !strings.HasSuffix(doc.Path, ".png") {
		t.Errorf("Path = %q, want .png suffix", doc.Path)
	}
	got, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("saved PNG bytes differ from original (%d vs %d bytes)", len(got), len(want))
	}
}

func TestLoadMarkdown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Write([]byte("# Hello\n\n[Next](next.md)"))
	}))
	defer srv.Close()
	doc, err := Load(srv.URL + "/readme.md")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	b, err := os.ReadFile(doc.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "<h1") || !strings.Contains(string(b), "Hello</h1>") {
		t.Fatalf("Markdown was not rendered: %s", b)
	}
}

func TestLoadBaseHref(t *testing.T) {
	var hits []string
	var mu sync.Mutex
	record := func(p string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits = append(hits, p)
			mu.Unlock()
			w.Write([]byte{0x89, 'P', 'N', 'G'})
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/dir/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html><head><base href="/static/"></head>`+
			`<body><img src="pic.png"></body></html>`)
	})
	mux.HandleFunc("/static/pic.png", record("/static/pic.png"))
	mux.HandleFunc("/dir/pic.png", record("/dir/pic.png"))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/dir/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if doc.DocBase == nil || doc.DocBase.String() != srv.URL+"/static/" {
		t.Fatalf("DocBase: %v", doc.DocBase)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(hits) != 1 || hits[0] != "/static/pic.png" {
		t.Fatalf("image fetched from %v, want /static/pic.png only", hits)
	}
	if len(doc.Failed) != 0 {
		t.Fatalf("Failed: %v", doc.Failed)
	}
}

func TestLoadPreservesSource(t *testing.T) {
	rawHTML := `<!doctype html><html><body><img src="pic.png"><p>Hello</p></body></html>`
	ld := &Loader{Client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/pic.png" {
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader([]byte{0x89, 'P', 'N', 'G'})),
				Request:    req,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
			Body:       io.NopCloser(strings.NewReader(rawHTML)),
			Request:    req,
		}, nil
	})}}
	doc, err := ld.Load(context.Background(), Request{URL: "https://example.com/"})
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	defer doc.Cleanup()
	if doc.Source != rawHTML {
		t.Errorf("Source = %q, want %q", doc.Source, rawHTML)
	}
}

// Issue #351: a long Wikipedia article references more subresources
// than the old cap of 200. They must all be downloaded; the cap cut
// must not drop them.
func TestLoadManyResourcesOverOldCap(t *testing.T) {
	const resourceCount = 250
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString("<!doctype html><html><body>")
		for i := 0; i < resourceCount; i++ {
			fmt.Fprintf(&b, `<img src="/img%03d.png">`, i)
		}
		b.WriteString("</body></html>")
		io.WriteString(w, b.String())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ".png") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Errorf("failed = %v, want none", doc.Failed)
	}
	entries, err := os.ReadDir(filepath.Dir(doc.Path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != resourceCount+1 {
		t.Errorf("files in doc dir = %d, want %d (page + resources)", len(entries), resourceCount+1)
	}
}

// Issue #351: registration keeps document order and dedupes, so the
// resource cap drops the last resources of the document rather than
// an alphabetical tail.
func TestLocalizerRegisterKeepsDocumentOrder(t *testing.T) {
	l := &localizer{names: map[string]string{}}
	for _, u := range []string{"https://x/z.png", "https://x/a.png", "https://x/z.png", "https://x/m.png"} {
		l.register(u)
	}
	want := []string{"https://x/z.png", "https://x/a.png", "https://x/m.png"}
	if len(l.order) != len(want) {
		t.Fatalf("order = %v, want %v", l.order, want)
	}
	for i := range want {
		if l.order[i] != want[i] {
			t.Fatalf("order = %v, want %v", l.order, want)
		}
	}
}

// Issue #351: when a page exceeds maxResources, the resources cut
// are the last ones in document order. The page below lists images
// in reverse alphabetical order, so an alphabetical cut (the old
// behaviour) would drop img1000..img1004 instead. Since Issue #386 the
// resources cut are reported in Skipped, not Failed.
func TestLoadResourceCapSkipsDocumentTail(t *testing.T) {
	const total = maxResources + 5
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString("<!doctype html><html><body>")
		for i := total - 1; i >= 0; i-- {
			fmt.Fprintf(&b, `<img src="/img%04d.png">`, i)
		}
		b.WriteString("</body></html>")
		io.WriteString(w, b.String())
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, ".png") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	if len(doc.Failed) != 0 {
		t.Fatalf("failed = %d (%v), want 0", len(doc.Failed), doc.Failed)
	}
	if len(doc.Skipped) != 5 {
		t.Fatalf("skipped = %d (%v), want 5", len(doc.Skipped), doc.Skipped)
	}
	for i := 0; i < 5; i++ {
		want := fmt.Sprintf("%s/img%04d.png", srv.URL, i)
		found := false
		for _, f := range doc.Skipped {
			if f == want {
				found = true
			}
		}
		if !found {
			t.Errorf("skipped %v does not contain document-tail resource %s", doc.Skipped, want)
		}
	}
}

// Issue #351 (review follow-up): url() targets of linked stylesheets
// are registered in stylesheet document order even when a later
// stylesheet finishes fetching first, so the resource order never
// depends on network timing.
func TestDownloadAllRegistersCSSURLsInDocumentOrder(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/slow.css", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		io.WriteString(w, `a { background: url(/a-bg.png) }`)
	})
	mux.HandleFunc("/fast.css", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `b { background: url(/b-bg.png) }`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	base, err := url.Parse(srv.URL + "/page")
	if err != nil {
		t.Fatal(err)
	}
	root, err := html.Parse(strings.NewReader(`<!doctype html><html><head>
<link rel="stylesheet" href="/slow.css">
<link rel="stylesheet" href="/fast.css">
</head><body></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	l := &localizer{
		client: srv.Client(),
		ctx:    context.Background(),
		base:   base,
		dir:    t.TempDir(),
		names:  map[string]string{},
	}
	l.collect(root)
	l.downloadAll()
	if len(l.failed) != 0 {
		t.Fatalf("failed = %v, want none", l.failed)
	}
	ia, ib := -1, -1
	for i, u := range l.order {
		switch u {
		case srv.URL + "/a-bg.png":
			ia = i
		case srv.URL + "/b-bg.png":
			ib = i
		}
	}
	if ia < 0 || ib < 0 {
		t.Fatalf("order = %v, want both stylesheet backgrounds registered", l.order)
	}
	if ia > ib {
		t.Errorf("order = %v, want slow.css target (a-bg) before fast.css target (b-bg)", l.order)
	}
}

// A relative iframe src must resolve against the page URL, not stay a
// relative path that layout would open next to the saved local file.
func TestLoadResolvesRelativeIframe(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/bbs/post.php", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<p>hello</p><iframe src="play.php?id=1"></iframe>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	doc, err := Load(srv.URL + "/bbs/post.php?id=1")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Cleanup()
	b, _ := os.ReadFile(doc.Path)
	want := srv.URL + "/bbs/play.php?id=1"
	if !strings.Contains(string(b), want) {
		t.Errorf("iframe src not resolved to %s: %s", want, b)
	}
}

func TestDynamicMaskFetchIsCachedAndSameOrigin(t *testing.T) {
	var requests atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("mask request reached another origin")
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mask":
			requests.Add(1)
			io.WriteString(w, "mask bytes")
		case "/redirect":
			http.Redirect(w, r, other.URL, http.StatusFound)
		}
	}))
	defer srv.Close()
	base, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	resolve := dynamicMaskFetcher(context.Background(), srv.Client(), Request{}, base, dir)
	name := resolve(srv.URL + "/mask")
	if name == "" || resolve(srv.URL+"/mask") != name || requests.Load() != 1 {
		t.Fatalf("mask was not cached: name=%q requests=%d", name, requests.Load())
	}
	got, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(got) != "mask bytes" {
		t.Fatalf("mask bytes = %q, %v", got, err)
	}
	if resolve(other.URL) != "" || resolve(srv.URL+"/redirect") != "" {
		t.Fatal("cross-origin mask was accepted")
	}
}
