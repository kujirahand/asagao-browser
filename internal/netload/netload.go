// Package netload fetches an http/https document and localizes it:
// the HTML and its subresources (stylesheets, images, CSS url()
// targets) are downloaded into a temporary directory and references
// are rewritten to the local files, so the layout engine can render
// the page entirely from local files.
package netload

import (
	"bytes"

	"context"
	"crypto/sha1"
	"fmt"
	html2pdf "github.com/kujirahand/asagao-browser"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kujirahand/asagao-browser/internal/reqguard"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/net/publicsuffix"
)

const (
	userAgent      = scripting.DefaultUserAgent
	maxHTMLBytes   = 16 << 20
	maxResBytes    = 32 << 20
	maxResources   = 200
	maxStylesheets = 64
)

// Document is a localized web page.
type Document struct {
	// Path is the local HTML file to render.
	Path string
	// Base is the final page URL after redirects; relative links in
	// the page resolve against it.
	Base *url.URL
	// DocBase is the document base URL set by the page's first
	// <base href>, resolved against Base; nil when the page has no
	// usable <base>. Subresources were localized against it, and
	// relative links and form actions resolve against it too.
	DocBase *url.URL
	// Charset is the main document's character encoding name as
	// determined by charset.DetermineEncoding (e.g. "shift-jis").
	Charset string
	// Failed lists subresource URLs that could not be downloaded.
	// Their references are left as-is, so they render as missing.
	Failed []string
	// Cleanup removes the temporary directory.
	Cleanup func()
}

// CacheMode says how a load treats the HTTP cache. It applies to every
// request the load issues, the page and its subresources alike.
type CacheMode int

const (
	// CacheDefault follows the normal HTTP caching rules.
	CacheDefault CacheMode = iota
	// CacheReload revalidates everything (Cache-Control: no-cache).
	CacheReload
	// CacheHistory prefers stored responses however stale
	// (Cache-Control: max-stale), for back navigation.
	CacheHistory
)

// setHeader sets the Cache-Control request header for the mode.
func (m CacheMode) setHeader(h http.Header) {
	switch m {
	case CacheReload:
		h.Set("Cache-Control", "no-cache")
	case CacheHistory:
		h.Set("Cache-Control", "max-stale")
	}
}

// Request describes the main document request. Method defaults to GET.
type Request struct {
	Method      string
	URL         string
	Body        []byte
	ContentType string
	// Cache is the cache mode of the load; the zero value is CacheDefault.
	Cache CacheMode
	// ErrorBody makes a 4xx response with a non-empty body load as
	// content instead of failing: browsers render the login forms
	// and error pages servers send with those statuses (Issue #304).
	// The browser-facing loaders (the viewer, asagao render) set it;
	// converters leave it off so a missing page stays an error.
	ErrorBody bool
}

// Loader loads pages with an injectable HTTP client.
type Loader struct {
	// Client is used for the page and its subresources. A nil Client
	// means the shared default client (see NewClient): a 30s timeout and
	// an in-memory cookie jar, so cookies persist across loads.
	Client *http.Client
}

// NewClient returns an http.Client with a 30s timeout and a cookie
// jar that applies publicsuffix domain rules.
func NewClient() *http.Client {
	c := &http.Client{
		Timeout:   30 * time.Second,
		Transport: reqguard.NewTransport(http.DefaultTransport),
	}
	if jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List}); err == nil {
		c.Jar = jar
	}
	return c
}

var defaultClient = NewClient()

func (ld *Loader) client() *http.Client {
	if ld != nil && ld.Client != nil {
		return ld.Client
	}
	return defaultClient
}

// StatusError reports an HTTP response whose status is not a
// success and whose body could not be used as content: an error
// status with an empty body, a 5xx response, or any error status on
// a subresource load. Callers can show the status on an error page.
type StatusError struct {
	Status     string // e.g. "403 Forbidden"
	StatusCode int
	URL        string // final URL after redirects
}

func (e *StatusError) Error() string { return "http status " + e.Status }

func statusError(resp *http.Response) *StatusError {
	u := ""
	if resp.Request != nil && resp.Request.URL != nil {
		u = resp.Request.URL.String()
	}
	return &StatusError{Status: resp.Status, StatusCode: resp.StatusCode, URL: u}
}

// fetchText GETs rawurl and returns the body charset-decoded to
// UTF-8, the final URL after redirects, and the content type.
// fetchRaw is the same without charset decoding, for binary files.
func fetchText(ctx context.Context, c *http.Client, rawurl string, mode CacheMode, limit int64) ([]byte, *url.URL, string, error) {
	return fetch(ctx, c, Request{URL: rawurl, Cache: mode}, limit, true, false)
}

func fetchRaw(ctx context.Context, c *http.Client, rawurl string, mode CacheMode, limit int64) ([]byte, *url.URL, string, error) {
	return fetch(ctx, c, Request{URL: rawurl, Cache: mode}, limit, false, false)
}

// fetch performs r and returns the response body. When errorBody is
// true (a browser-facing main document load, Request.ErrorBody), a
// 4xx response with a non-empty body is returned as content —
// servers send real pages (login forms, error pages) with those
// statuses. Any other non-success outcome is a *StatusError.
func fetch(ctx context.Context, c *http.Client, r Request, limit int64, decode, errorBody bool) ([]byte, *url.URL, string, error) {
	method := r.Method
	if method == "" {
		method = http.MethodGet
	}
	var bodyReader io.Reader
	if r.Body != nil {
		bodyReader = bytes.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.URL, bodyReader)
	if err != nil {
		return nil, nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/css,image/*,*/*;q=0.8")
	if r.ContentType != "" {
		req.Header.Set("Content-Type", r.ContentType)
	}
	r.Cache.setHeader(req.Header)
	resp, err := c.Do(req)
	if err != nil {
		return nil, nil, "", err
	}
	defer resp.Body.Close()
	errStatus := resp.StatusCode < 200 || resp.StatusCode >= 300
	ct := resp.Header.Get("Content-Type")
	var br io.Reader = resp.Body
	if decode {
		br, err = charset.NewReader(resp.Body, ct)
		if err == io.EOF {
			// charset.NewReader reports an empty body as io.EOF; an empty
			// stylesheet is valid, not a failure — but an empty body on
			// an error status is an error with nothing to show.
			if errStatus {
				return nil, nil, "", statusError(resp)
			}
			return []byte{}, resp.Request.URL, ct, nil
		}
		if err != nil {
			return nil, nil, "", err
		}
	}
	body, err := io.ReadAll(io.LimitReader(br, limit+1))
	if err != nil {
		if errStatus {
			// The body of an error response could not be read; the
			// status is still the useful fact for an error page.
			return nil, nil, "", statusError(resp)
		}
		return nil, nil, "", err
	}
	if int64(len(body)) > limit {
		if errStatus {
			return nil, nil, "", statusError(resp)
		}
		return nil, nil, "", fmt.Errorf("body exceeds %d bytes", limit)
	}
	if errStatus {
		// With ErrorBody, a 4xx status with a body is a real page
		// (a login form, a "not found" page): use the body. Everything
		// else — 5xx, an empty error body, a subresource — is an error.
		if !errorBody || resp.StatusCode < 400 || resp.StatusCode >= 500 || len(body) == 0 {
			return nil, nil, "", statusError(resp)
		}
	}
	return body, resp.Request.URL, ct, nil
}

func saveStandaloneImage(body []byte, base *url.URL, format, charsetName string) (*Document, error) {
	dir, err := os.MkdirTemp("", "asagao-netload-")
	if err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "image."+format)
	if err := os.WriteFile(out, body, 0o600); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return &Document{
		Path:    out,
		Base:    base,
		Charset: charsetName,
		Cleanup: func() { os.RemoveAll(dir) },
	}, nil
}

// Load fetches rawurl and localizes it as described in the package
// documentation.
func Load(rawurl string) (*Document, error) {
	return (&Loader{}).Load(context.Background(), Request{URL: rawurl})
}

// Load performs req and localizes the response. Subresources are
// always fetched with GET through the same client.
func (ld *Loader) Load(ctx context.Context, req Request) (*Document, error) {
	c := ld.client()
	raw, base, ct, err := fetch(ctx, c, req, maxHTMLBytes, false, req.ErrorBody)
	if err != nil {
		return nil, err
	}
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return saveStandaloneImage(raw, base, format, "")
	}
	if svgimg.IsSVG(raw) && utf8.Valid(raw) {
		return saveStandaloneImage(raw, base, "svg", "utf-8")
	}
	enc, charsetName, _ := charset.DetermineEncoding(raw, ct)
	body, err := enc.NewDecoder().Bytes(raw)
	if err != nil {
		return nil, err
	}
	if svgimg.IsSVG(body) {
		return saveStandaloneImage(body, base, "svg", charsetName)
	}
	if strings.EqualFold(path.Ext(base.Path), ".md") || strings.EqualFold(path.Ext(base.Path), ".markdown") || strings.HasPrefix(strings.ToLower(ct), "text/markdown") {
		body, err = html2pdf.MarkdownToHTML(body)
		if err != nil {
			return nil, err
		}
	}
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "asagao-netload-")
	if err != nil {
		return nil, err
	}
	l := &localizer{client: c, ctx: ctx, mode: req.Cache, base: base, dir: dir, names: map[string]string{}}
	l.docBase = findDocBase(root, base)
	l.collect(root)
	l.downloadAll()
	l.rewrite(root)

	index := filepath.Join(dir, "index.html")
	f, err := os.Create(index)
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := html.Render(f, root); err != nil {
		f.Close()
		os.RemoveAll(dir)
		return nil, err
	}
	if err := f.Close(); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return &Document{
		Path:    index,
		Base:    base,
		DocBase: l.docBase,
		Charset: charsetName,
		Failed:  l.failed,
		Cleanup: func() { os.RemoveAll(dir) },
	}, nil
}

// localizer gathers subresource URLs, downloads them in parallel and
// rewrites the tree to point at the local copies.
type localizer struct {
	client *http.Client
	ctx    context.Context
	mode   CacheMode // applied to every subresource request
	base   *url.URL
	// docBase is the <base href> document base URL, or nil.
	docBase *url.URL
	dir     string
	names   map[string]string // absolute URL -> local file name
	failed  []string

	cssNodes []*html.Node // <style> elements whose text needs url() rewriting
	cssLinks []*html.Node // <link rel=stylesheet> elements to inline
	imgNodes []*html.Node // <img> elements with a remote src
	jsNodes  []*html.Node // <script src> elements with a remote src
	cssText  map[*html.Node]fetchedCSS
}

// fetchedCSS is a downloaded stylesheet plus the final URL it came
// from (after redirects); url() references resolve against that URL,
// not the pre-redirect href.
type fetchedCSS struct {
	text string
	base *url.URL
}

// effBase is the base URL relative references in the document
// resolve against: the <base href> URL when the page sets one, else
// the page URL.
func (l *localizer) effBase() *url.URL {
	if l.docBase != nil {
		return l.docBase
	}
	return l.base
}

// findDocBase returns the document base URL set by the first
// <base href> in the tree, resolved against the page URL, or nil
// when there is none or it does not resolve to http/https.
func findDocBase(root *html.Node, page *url.URL) *url.URL {
	var href string
	var walk func(*html.Node) bool
	walk = func(n *html.Node) bool {
		if n.Type == html.ElementNode && n.Data == "base" {
			if v, ok := attr(n, "href"); ok && strings.TrimSpace(v) != "" {
				href = v
				return false
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if !walk(c) {
				return false
			}
		}
		return true
	}
	walk(root)
	if href == "" {
		return nil
	}
	u, err := page.Parse(strings.TrimSpace(href))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	return u
}

func (l *localizer) resolve(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "blob:") ||
		strings.HasPrefix(ref, "javascript:") || strings.HasPrefix(ref, "#") {
		return "", false
	}
	u, err := l.effBase().Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	return u.String(), true
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

func setAttr(n *html.Node, key, val string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: val})
}

func (l *localizer) collect(root *html.Node) {
	l.cssText = map[*html.Node]fetchedCSS{}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "img":
				if src, ok := attr(n, "src"); ok {
					if abs, ok := l.resolve(src); ok {
						l.names[abs] = ""
						l.imgNodes = append(l.imgNodes, n)
					}
				}
			case "script":
				// Fetch only scripts that would run: a non-JavaScript
				// type (data blocks, modules) is never executed, so
				// downloading it would waste traffic and could record
				// a spurious failure.
				if typ, has := attr(n, "type"); has && !scripting.IsJavaScriptType(typ) {
					break
				}
				if src, ok := attr(n, "src"); ok {
					if abs, ok := l.resolve(src); ok {
						l.names[abs] = ""
						l.jsNodes = append(l.jsNodes, n)
					}
				}
			case "link":
				rel, _ := attr(n, "rel")
				href, ok := attr(n, "href")
				if ok && strings.Contains(strings.ToLower(rel), "stylesheet") {
					if _, ok := l.resolve(href); ok {
						l.cssLinks = append(l.cssLinks, n)
					}
				}
			case "style":
				if n.FirstChild != nil && n.FirstChild.Type == html.TextNode {
					l.cssNodes = append(l.cssNodes, n)
					l.registerCSSURLs(n.FirstChild.Data, l.effBase())
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
}

// cssURLRe matches a CSS url() reference; group 1 is the URL without
// quotes. (RE2 has no backreferences, so the quotes are matched loosely.)
var cssURLRe = regexp.MustCompile(`url\(\s*['"]?([^)'"\s]+)['"]?\s*\)`)

// isFragmentRef reports whether a url() target is not a downloadable
// resource: empty, a data: URI, or a fragment-only reference. "%23a" is
// "#a" percent-encoded; it appears when an SVG with fill="url(#a)" is
// embedded in a data: URI, where the regexp below finds the inner url().
func isFragmentRef(ref string) bool {
	return ref == "" || strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "#") ||
		strings.HasPrefix(strings.ToLower(ref), "%23")
}

// registerCSSURLs records every downloadable url() target in css,
// resolved against base (the stylesheet's own URL for linked CSS,
// the page URL for inline styles).
func (l *localizer) registerCSSURLs(css string, base *url.URL) {
	for _, m := range cssURLRe.FindAllStringSubmatch(css, -1) {
		ref := strings.TrimSpace(m[1])
		if isFragmentRef(ref) {
			continue
		}
		u, err := base.Parse(ref)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		l.names[u.String()] = ""
	}
}

// rewriteCSSURLs replaces url() targets that were downloaded with
// their local file names.
func (l *localizer) rewriteCSSURLs(css string, base *url.URL) string {
	return cssURLRe.ReplaceAllStringFunc(css, func(s string) string {
		m := cssURLRe.FindStringSubmatch(s)
		if isFragmentRef(strings.TrimSpace(m[1])) {
			return s
		}
		u, err := base.Parse(strings.TrimSpace(m[1]))
		if err != nil {
			return s
		}
		if name, ok := l.names[u.String()]; ok && name != "" {
			return "url(" + name + ")"
		}
		return s
	})
}

func fileName(absURL string) string {
	sum := sha1.Sum([]byte(absURL))
	ext := ""
	if u, err := url.Parse(absURL); err == nil {
		ext = path.Ext(u.Path)
	}
	if len(ext) > 6 || strings.ContainsAny(ext, "/\\") {
		ext = ".bin"
	}
	if ext == "" {
		ext = ".bin"
	}
	return fmt.Sprintf("%x%s", sum[:10], ext)
}

// downloadAll downloads every registered URL (and the linked
// stylesheets, whose url() targets join the queue) with a small
// worker pool.
func (l *localizer) downloadAll() {
	// Fetch the stylesheets first: their url() targets extend the
	// download set before the pool runs.
	type cssJob struct {
		node *html.Node
		abs  string
	}
	var jobs []cssJob
	for _, n := range l.cssLinks {
		href, _ := attr(n, "href")
		abs, _ := l.resolve(href)
		jobs = append(jobs, cssJob{n, abs})
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	if len(jobs) > maxStylesheets {
		for _, job := range jobs[maxStylesheets:] {
			l.failed = append(l.failed, job.abs)
		}
		jobs = jobs[:maxStylesheets]
	}
	for _, job := range jobs {
		wg.Add(1)
		go func(job cssJob) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			body, final, _, err := fetchText(l.ctx, l.client, job.abs, l.mode, maxResBytes)
			if err != nil {
				mu.Lock()
				l.failed = append(l.failed, job.abs)
				mu.Unlock()
				return
			}
			css := string(body)
			mu.Lock()
			l.cssText[job.node] = fetchedCSS{text: css, base: final}
			l.registerCSSURLs(css, final)
			mu.Unlock()
		}(job)
	}
	wg.Wait()

	urls := make([]string, 0, len(l.names))
	for abs := range l.names {
		urls = append(urls, abs)
	}
	sort.Strings(urls)
	if len(urls) > maxResources {
		l.failed = append(l.failed, urls[maxResources:]...)
		urls = urls[:maxResources]
	}
	for _, abs := range urls {
		wg.Add(1)
		go func(abs string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			body, _, _, err := fetchRaw(l.ctx, l.client, abs, l.mode, maxResBytes)
			if err != nil {
				mu.Lock()
				l.failed = append(l.failed, abs)
				mu.Unlock()
				return
			}
			name := fileName(abs)
			if err := os.WriteFile(filepath.Join(l.dir, name), body, 0o644); err != nil {
				mu.Lock()
				l.failed = append(l.failed, abs)
				mu.Unlock()
				return
			}
			mu.Lock()
			l.names[abs] = name
			mu.Unlock()
		}(abs)
	}
	wg.Wait()
}

// rewrite applies the localization to the tree: img and script src
// attributes point at local files, linked stylesheets become inline <style>
// elements, and CSS url() targets are rewritten.
func (l *localizer) rewrite(root *html.Node) {
	for _, n := range append(append([]*html.Node{}, l.imgNodes...), l.jsNodes...) {
		src, _ := attr(n, "src")
		abs, ok := l.resolve(src)
		if !ok {
			continue
		}
		if name := l.names[abs]; name != "" {
			setAttr(n, "src", name)
			// Scripts read their own URL (document.currentScript.src)
			// for query parameters, so keep the original.
			if n.Data == "script" {
				setAttr(n, "data-asagao-src", abs)
			}
		}
	}
	for _, n := range l.cssLinks {
		css, ok := l.cssText[n]
		if !ok {
			// Fetch failed: point the link at its absolute URL, which the
			// engine ignores. Left as-is, a root-relative href such as
			// "/a.css" would be read as a local file and fail the load.
			href, _ := attr(n, "href")
			if abs, ok := l.resolve(href); ok {
				setAttr(n, "href", abs)
			}
			continue
		}
		style := &html.Node{Type: html.ElementNode, Data: "style"}
		style.AppendChild(&html.Node{Type: html.TextNode, Data: l.rewriteCSSURLs(css.text, css.base)})
		n.Parent.InsertBefore(style, n)
		n.Parent.RemoveChild(n)
	}
	for _, n := range l.cssNodes {
		if n.FirstChild != nil {
			n.FirstChild.Data = l.rewriteCSSURLs(n.FirstChild.Data, l.effBase())
		}
	}
}
