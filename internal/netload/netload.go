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
	"image/png"
	"io"
	"math"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kujirahand/asagao-browser/internal/download"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/privnet"
	"github.com/kujirahand/asagao-browser/internal/proxycfg"
	"github.com/kujirahand/asagao-browser/internal/reqguard"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/encoding/unicode"
)

const (
	maxHTMLBytes   = 16 << 20
	maxResBytes    = 32 << 20
	maxResources   = 1000
	maxStylesheets = 64

	// maxFrameDepth is how deep remote frame documents nest. It matches
	// layout's maxFrameDepth; layout cannot be imported from here
	// (import cycle), so keep the two in step.
	maxFrameDepth = 8
	// maxFrames caps the frame documents fetched per document; frames
	// past the cap keep their absolute src, an empty frame.
	maxFrames = 16
	// maxFrameDocuments caps the frame documents fetched by one whole
	// load, across every nesting level, so a page cannot fan the loader
	// out into an unbounded tree of distinct frame URLs.
	maxFrameDocuments = 16
)

// DownloadedFile describes a response that Load saved to disk.
type DownloadedFile struct {
	// Filename is the name the file was saved under.
	Filename string
	// Path is the full path of the saved file.
	Path string
	// ContentType is the response's Content-Type header value.
	ContentType string
	// Size is the number of bytes written.
	Size int64
}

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
	// Source is the charset-decoded text source of the main document
	// before localization or Markdown conversion. Empty for binary
	// responses such as raster images.
	Source string
	// Failed lists subresource URLs that could not be downloaded.
	// Their references are left as-is, so they render as missing.
	Failed []string
	// Skipped lists subresource URLs that were not fetched because the
	// load reached its resource or stylesheet limit (Issue #386).
	// Stylesheet-limit cuts come first, then resource-limit cuts, each
	// in document order. A download that was attempted and failed is
	// in Failed instead.
	Skipped []string
	// Blocked lists the absolute URLs of the scripts that were not
	// fetched because the load's script blocker matched their host
	// (Issue #627 item 6), in document order, without duplicates.
	// It is empty unless the user opted in to script blocking.
	Blocked []string
	// Origins maps a localized subresource file name back to the
	// absolute URL it was downloaded from (Issue #649). Consumers that
	// present references from the parsed page (the Markdown output,
	// for one) use it to show the original URL instead of the local
	// name. It is nil for non-HTTP loads.
	Origins map[string]string
	// StatusCode is the HTTP status code of the main document
	// response (200 for a normal load, 4xx for an error page that was
	// rendered anyway; see Load). It is 0 for non-HTTP loads.
	StatusCode int
	// Downloaded is non-nil when the response was saved to the download
	// directory instead of rendered (Issue #586). Path then points at a
	// generated notice page about the saved file.
	Downloaded *DownloadedFile
	// Deferred lists the absolute URLs of the images whose download
	// was deferred because the load used Request.LazyImages, in
	// document order, without duplicates.
	Deferred []string
	// fetchDeferred performs an on-demand deferred download; set by
	// Load for loads that deferred at least one image.
	fetchDeferred func(abs string) (string, error)
	// Cleanup removes the temporary directory.
	Cleanup func()
	// DynamicMask resolves a same-origin external CSS mask to a local file.
	DynamicMask func(string) string
}

// FetchDeferred downloads one deferred image (an absolute URL from
// Deferred) into the document's directory and returns its local file
// name. It is safe for concurrent use and idempotent: a URL already
// downloaded returns its name without another request. Downloads of
// different URLs proceed in parallel. A fetch after the document's
// Cleanup has run fails, because the directory is gone.
func (d *Document) FetchDeferred(abs string) (string, error) {
	if d.fetchDeferred == nil {
		return "", fmt.Errorf("netload: deferred image fetching is unavailable")
	}
	return d.fetchDeferred(abs)
}

// lazyPlaceholderName is the local file a deferred image's src points
// at until the viewer fetches the real image. The file is a
// transparent PNG at the default replaced-element size (300x150),
// so an image without width/height attributes still reserves a
// browser-like box instead of collapsing: with a 1x1 placeholder
// every image on the page would fall inside the viewer's preload
// margin at once and nothing would stay deferred. An <img> with
// width/height attributes gets its reserved box from those
// attributes, and any image is re-laid out at its real size once
// fetched (Issue #358).
const lazyPlaceholderName = "asagao-lazy.png"

// PlaceholderName is the local file name deferred images point at
// until they are fetched. The viewer compares an <img> src against
// it before overwriting the src with a fetched image, so a src a
// script replaced meanwhile is left alone.
const PlaceholderName = lazyPlaceholderName

var lazyPlaceholderPNG = func() []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 300, 150))); err != nil {
		return nil
	}
	return buf.Bytes()
}()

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
	// UserAgent is sent as the User-Agent header of the main document
	// request and of every subresource request of the load. An empty
	// string means the Loader's UserAgent, which itself falls back to
	// scripting.DefaultUserAgent (Issue #393).
	UserAgent string
	// AcceptLanguage is sent as the Accept-Language header of the main
	// document request and of every subresource request of the load. It
	// is a formatted header value (see scripting.AcceptLanguageHeader).
	// An empty string means the Loader's AcceptLanguage, which itself
	// falls back to the header resolved from the environment
	// (scripting.ResolveAcceptLanguage, Issue #458).
	AcceptLanguage string
	// LazyImages defers <img loading="lazy"> downloads (Issue #358):
	// they are not fetched during Load; the viewer fetches them on
	// demand through Document.FetchDeferred. The zero value keeps the
	// eager behaviour the render/PDF paths rely on.
	LazyImages bool
	// MaxResources caps the number of subresources fetched by the load
	// (Issue #386). 0 means the default (maxResources), a positive value
	// is the cap itself, and a negative value means no limit.
	MaxResources int
	// MaxStylesheets caps the number of linked stylesheets fetched by
	// the load (Issue #386), with the same 0 / positive / negative
	// meaning as MaxResources.
	MaxStylesheets int
	// ForceDownload saves the response to the download directory even
	// when its type could be rendered, as for <a download> (Issue #586).
	// Error statuses are never downloaded.
	ForceDownload bool
	// DownloadFilename is the suggested file name, such as the value of
	// an <a download> attribute. A Content-Disposition filename wins.
	DownloadFilename string
	// ScriptBlocker, when non-nil, skips the fetch of <script src>
	// resources whose host it matches (Issue #627 item 6). A nil
	// blocker — the default — blocks nothing. A nil field falls back
	// to the Loader's ScriptBlocker.
	ScriptBlocker *ScriptBlocker
	// DocCharset is the encoding label of the referencing document. A
	// decoded subresource (a stylesheet) with no BOM, Content-Type
	// charset or @charset falls back to it (Issue #722).
	DocCharset string
	// OnPartial, when non-nil, is told about the page before all of its
	// subresources have arrived (Issue #989): first when the stylesheets
	// are in, then as more resources land. It is called from another
	// goroutine, one call at a time, and the last call may come after
	// Load has returned. A page that loads quickly may get no call.
	OnPartial func(Partial)
}

// resolveLimit turns a Request limit into an effective cap: 0 selects
// def, a positive value is used as is, and a negative value is unlimited.
func resolveLimit(v, def int) int {
	switch {
	case v == 0:
		return def
	case v < 0:
		return math.MaxInt
	}
	return v
}

// Loader loads pages with an injectable HTTP client.
type Loader struct {
	// Client is used for the page and its subresources. A nil Client
	// means the shared default client (see NewClient): a 150s timeout and
	// an in-memory cookie jar, so cookies persist across loads.
	Client *http.Client
	// UserAgent is the default User-Agent of every load (see
	// Request.UserAgent). An empty string means
	// scripting.DefaultUserAgent.
	UserAgent string
	// AcceptLanguage is the default Accept-Language of every load (see
	// Request.AcceptLanguage). An empty string means the header
	// resolved from the environment.
	AcceptLanguage string
	// DownloadDir is the directory downloads are saved to (Issue #586).
	// An empty string means download.DefaultDir().
	DownloadDir string
	// AllowDownloads enables saving download responses to DownloadDir.
	// The zero value keeps the previous behaviour (nothing is saved),
	// so callers that are not the browser (query, lint, htmlcmd and so
	// on) cause no file-system side effects.
	AllowDownloads bool
	// ScriptBlocker is the default script blocker of every load (see
	// Request.ScriptBlocker). A nil blocker blocks nothing.
	ScriptBlocker *ScriptBlocker
	// DebugLog, when non-nil, is told about each fetch: the main
	// document (URL, status, size) and every subresource that was
	// downloaded or failed. It may be called from several goroutines
	// at once. nil (the default) reports nothing.
	DebugLog func(string)
}

// NewClient returns an http.Client with a 150s timeout and a cookie
// jar that applies publicsuffix domain rules. The timeout is long for
// an HTTP client because it bounds each request, including the page
// itself: some servers answer slowly on purpose (DuckDuckGo's
// anti-bot challenge took about 100s to accept a correct answer,
// Issue #473), and a shorter cap made such flows impossible to
// complete.
func NewClient() *http.Client {
	c := &http.Client{
		Timeout:   150 * time.Second,
		Transport: reqguard.NewTransport(proxycfg.BaseTransport()),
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

// fetchText GETs rawurl and returns the body charset-decoded to
// UTF-8, the final URL after redirects, and the content type.
// fetchRaw is the same without charset decoding, for binary files.
// Both are for subresources and reject any non-2xx status.
func fetchText(ctx context.Context, c *http.Client, rawurl string, mode CacheMode, userAgent, acceptLanguage, docCharset string, limit int64) ([]byte, *url.URL, string, error) {
	return fetch(ctx, c, Request{URL: rawurl, Cache: mode, UserAgent: userAgent, AcceptLanguage: acceptLanguage, DocCharset: docCharset}, limit, true)
}

func fetchRaw(ctx context.Context, c *http.Client, rawurl string, mode CacheMode, userAgent, acceptLanguage string, limit int64) ([]byte, *url.URL, string, error) {
	return fetch(ctx, c, Request{URL: rawurl, Cache: mode, UserAgent: userAgent, AcceptLanguage: acceptLanguage}, limit, false)
}

// fetch is the strict form used for subresources: a status outside
// 2xx is an error, rejected before the body is read.
func fetch(ctx context.Context, c *http.Client, r Request, limit int64, decode bool) ([]byte, *url.URL, string, error) {
	body, final, ct, _, err := fetchStatus(ctx, c, r, limit, decode, true)
	return body, final, ct, err
}

// statusText renders a status code the way http.Response.Status
// does, e.g. "403 Forbidden".
func statusText(status int) string {
	if text := http.StatusText(status); text != "" {
		return fmt.Sprintf("%d %s", status, text)
	}
	return fmt.Sprintf("%d", status)
}

// fetchStatus performs the request and reads the body (charset
// decoded when decode is set), returning the status code alongside.
// Only transport, decoding and size failures are errors here; the
// caller decides which statuses are acceptable. With rejectEarly a
// non-2xx status is an error before the body is read at all, which
// keeps a huge or slow error body for a subresource from delaying
// the page (the main document passes rejectEarly=false because it
// may need to render that body).
func fetchStatus(ctx context.Context, c *http.Client, r Request, limit int64, decode bool, rejectEarly bool) ([]byte, *url.URL, string, int, error) {
	resp, err := doRequest(ctx, c, r)
	if err != nil {
		return nil, nil, "", 0, err
	}
	defer resp.Body.Close()
	return readResponse(resp, limit, decode, rejectEarly, r.DocCharset)
}

// doRequest builds and performs the request described by r. The caller
// must close the returned response's Body.
func doRequest(ctx context.Context, c *http.Client, r Request) (*http.Response, error) {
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
		return nil, err
	}
	req.Header.Set("User-Agent", scripting.ResolveUserAgent(r.UserAgent))
	req.Header.Set("Accept-Language", scripting.ResolveAcceptLanguage(r.AcceptLanguage))
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/css,image/*,*/*;q=0.8")
	if r.ContentType != "" {
		req.Header.Set("Content-Type", r.ContentType)
	}
	r.Cache.setHeader(req.Header)
	return c.Do(req)
}

// readResponse reads resp's body as described for fetchStatus. It does
// not close the body.
func readResponse(resp *http.Response, limit int64, decode bool, rejectEarly bool, docCharset string) ([]byte, *url.URL, string, int, error) {
	if rejectEarly && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		return nil, nil, "", resp.StatusCode, fmt.Errorf("http status %s", statusText(resp.StatusCode))
	}
	ct := resp.Header.Get("Content-Type")
	if decode {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil {
			return nil, nil, "", resp.StatusCode, err
		}
		if int64(len(raw)) > limit {
			return nil, nil, "", resp.StatusCode, fmt.Errorf("body exceeds %d bytes", limit)
		}
		body := decodeCSS(raw, ct, docCharset)
		if int64(len(body)) > limit {
			return nil, nil, "", resp.StatusCode, fmt.Errorf("body exceeds %d bytes", limit)
		}
		return body, resp.Request.URL, ct, resp.StatusCode, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, "", resp.StatusCode, err
	}
	if int64(len(body)) > limit {
		return nil, nil, "", resp.StatusCode, fmt.Errorf("body exceeds %d bytes", limit)
	}
	return body, resp.Request.URL, ct, resp.StatusCode, nil
}

// transcodeScriptBody converts a classic script's bytes to UTF-8
// when they are not valid UTF-8 (Issue #381). A script carries no
// encoding of its own in the common legacy case — no BOM and no
// charset on its Content-Type — and browsers then decode it with
// the document's encoding. The JS engine accepts only UTF-8, so a
// Shift_JIS script on a Shift_JIS page (kakaku.com's own scripts)
// failed to parse at the first non-ASCII byte and never ran. The
// script's own charset, when present, wins over the document's;
// valid UTF-8 bodies pass through untouched, so UTF-8 scripts on
// legacy pages keep their strings intact. Bodies that fail to
// decode are left as they are.
func transcodeScriptBody(body []byte, contentType, docCharset string) []byte {
	// A byte-order mark is the script's own encoding signal and
	// outranks both charsets below. (A UTF-8 BOM is valid UTF-8
	// and passes through untouched.)
	if len(body) >= 2 {
		switch {
		case body[0] == 0xFF && body[1] == 0xFE:
			return decodeUTF16Body(body, unicode.LittleEndian)
		case body[0] == 0xFE && body[1] == 0xFF:
			return decodeUTF16Body(body, unicode.BigEndian)
		}
	}
	if utf8.Valid(body) {
		return body
	}
	label := docCharset
	if _, params, err := mime.ParseMediaType(contentType); err == nil && params["charset"] != "" {
		label = params["charset"]
	}
	if label == "" {
		return body
	}
	enc, _ := charset.Lookup(label)
	if enc == nil {
		return body
	}
	out, err := enc.NewDecoder().Bytes(body)
	if err != nil {
		return body
	}
	return out
}

func decodeUTF16Body(body []byte, endian unicode.Endianness) []byte {
	out, err := unicode.UTF16(endian, unicode.UseBOM).NewDecoder().Bytes(body)
	if err != nil {
		return body
	}
	return out
}

// errorPageHTML builds the document shown when an error response
// (4xx/5xx) carries no body at all: it names the status code and
// says an error occurred, so the user sees what happened instead of
// a blank page or a bare load failure (Issue #304).
func errorPageHTML(status int, pageURL string) []byte {
	st := statusText(status)
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(st))
	b.WriteString("</title></head><body><h1>")
	b.WriteString(html.EscapeString(st))
	b.WriteString("</h1><p>The server returned an error. (サーバーがエラーを返しました)</p>")
	if pageURL != "" {
		b.WriteString("<p>")
		b.WriteString(html.EscapeString(pageURL))
		b.WriteString("</p>")
	}
	b.WriteString("</body></html>\n")
	return []byte(b.String())
}

// downloadNoticeHTML builds the page shown after a response was saved
// to disk instead of rendered: it names the file, where it was saved
// and the URL it came from (Issue #586).
func downloadNoticeHTML(f *DownloadedFile, pageURL string) []byte {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>Downloaded: ")
	b.WriteString(html.EscapeString(f.Filename))
	b.WriteString("</title></head><body><h1>Downloaded (ダウンロードしました)</h1>")
	b.WriteString("<p>File (ファイル): ")
	b.WriteString(html.EscapeString(f.Filename))
	b.WriteString("</p><p>Saved to (保存先): ")
	b.WriteString(html.EscapeString(f.Path))
	b.WriteString("</p>")
	if pageURL != "" {
		b.WriteString("<p>From (取得元): ")
		b.WriteString(html.EscapeString(pageURL))
		b.WriteString("</p>")
	}
	b.WriteString("</body></html>\n")
	return []byte(b.String())
}

// saveDownload streams resp's body into the download directory and
// returns a Document whose page is a generated notice about the saved
// file. The caller closes resp.Body.
func (ld *Loader) saveDownload(req Request, resp *http.Response) (*Document, error) {
	base := resp.Request.URL
	ct := resp.Header.Get("Content-Type")
	dir := ""
	if ld != nil {
		dir = ld.DownloadDir
	}
	if dir == "" {
		dir = download.DefaultDir()
	}
	name := download.Filename(resp.Header.Get("Content-Disposition"), base, req.DownloadFilename, ct)
	if resp.ContentLength > download.MaxBytes {
		if ld != nil && ld.DebugLog != nil {
			ld.DebugLog(fmt.Sprintf("download %s rejected: %d bytes exceeds the limit", base, resp.ContentLength))
		}
		return nil, fmt.Errorf("download %s: size %d bytes exceeds the %d byte limit", name, resp.ContentLength, download.MaxBytes)
	}
	saved, size, err := download.Save(dir, name, resp.Body)
	if err != nil {
		if ld != nil && ld.DebugLog != nil {
			ld.DebugLog(fmt.Sprintf("download %s failed: %v", base, err))
		}
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	if ld != nil && ld.DebugLog != nil {
		ld.DebugLog(fmt.Sprintf("fetch %s: status %d, %d bytes", base, resp.StatusCode, size))
	}
	f := &DownloadedFile{Filename: filepath.Base(saved), Path: saved, ContentType: ct, Size: size}
	tmp, err := os.MkdirTemp("", "asagao-netload-")
	if err != nil {
		return nil, fmt.Errorf("saved download to %s, but creating notice page: %w", saved, err)
	}
	index := filepath.Join(tmp, "index.html")
	if err := os.WriteFile(index, downloadNoticeHTML(f, base.String()), 0o600); err != nil {
		os.RemoveAll(tmp)
		return nil, fmt.Errorf("saved download to %s, but writing notice page: %w", saved, err)
	}
	return &Document{
		Path:       index,
		Base:       base,
		StatusCode: resp.StatusCode,
		Downloaded: f,
		// Cleanup removes only the notice page's temporary directory;
		// the downloaded file stays in the download directory.
		Cleanup: func() { os.RemoveAll(tmp) },
	}, nil
}

func saveStandaloneImage(body []byte, base *url.URL, format, charsetName, source string) (*Document, error) {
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
		Source:  source,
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
//
// Error statuses follow the browser rule (Issue #304): a 4xx
// response that carries a body (a login-required page, a custom
// not-found page) is rendered like a normal page, and a 4xx/5xx
// response with an empty body is replaced by a generated page that
// shows the status code. A 5xx response with a body and any other
// non-2xx status (such as a final 3xx) remain load errors.
func (ld *Loader) Load(ctx context.Context, req Request) (*Document, error) {
	if req.UserAgent == "" && ld != nil {
		req.UserAgent = ld.UserAgent
	}
	if req.AcceptLanguage == "" && ld != nil {
		req.AcceptLanguage = ld.AcceptLanguage
	}
	if req.ScriptBlocker == nil && ld != nil {
		req.ScriptBlocker = ld.ScriptBlocker
	}
	// Resolve the effective header once for the whole load: resolving
	// the default can shell out to the OS on macOS, so subresources
	// must not each redo it in fetchStatus (Issue #458).
	req.AcceptLanguage = scripting.ResolveAcceptLanguage(req.AcceptLanguage)
	c := ld.client()
	resp, err := doRequest(ctx, c, req)
	if err != nil {
		if ld != nil && ld.DebugLog != nil {
			ld.DebugLog(fmt.Sprintf("fetch %s failed: %v", req.URL, err))
		}
		return nil, err
	}
	defer resp.Body.Close()
	// Only a successful response can be a download: an error status
	// is never saved to disk.
	if ld != nil && ld.AllowDownloads && resp.StatusCode >= 200 && resp.StatusCode < 300 &&
		download.IsDownload(resp.Header.Get("Content-Type"), resp.Header.Get("Content-Disposition"), req.ForceDownload) {
		return ld.saveDownload(req, resp)
	}
	raw, base, ct, status, err := readResponse(resp, maxHTMLBytes, false, false, "")
	if err != nil {
		if ld != nil && ld.DebugLog != nil {
			ld.DebugLog(fmt.Sprintf("fetch %s failed: %v", req.URL, err))
		}
		return nil, err
	}
	if ld != nil && ld.DebugLog != nil {
		ld.DebugLog(fmt.Sprintf("fetch %s: status %d, %d bytes", base, status, len(raw)))
	}
	switch {
	case status >= 200 && status < 300:
		// Normal response.
	case status >= 400 && status < 500 && len(bytes.TrimSpace(raw)) > 0:
		// Error page with content: render the body as delivered.
	case status >= 400 && status < 600 && len(bytes.TrimSpace(raw)) == 0:
		// Error response without content: show a generated page
		// naming the status instead of failing the load.
		raw = errorPageHTML(status, base.String())
		ct = "text/html; charset=utf-8"
	default:
		return nil, fmt.Errorf("http status %s", statusText(status))
	}
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		doc, err := saveStandaloneImage(raw, base, format, "", "")
		if doc != nil {
			doc.StatusCode = status
		}
		return doc, err
	}
	if svgimg.IsSVG(raw) && utf8.Valid(raw) {
		doc, err := saveStandaloneImage(raw, base, "svg", "utf-8", string(raw))
		if doc != nil {
			doc.StatusCode = status
		}
		return doc, err
	}
	enc, charsetName, _ := charset.DetermineEncoding(raw, ct)
	body, err := enc.NewDecoder().Bytes(raw)
	if err != nil {
		return nil, err
	}
	if svgimg.IsSVG(body) {
		return saveStandaloneImage(body, base, "svg", charsetName, string(body))
	}
	rawSource := string(body)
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
	l := &localizer{client: c, ctx: ctx, mode: req.Cache, userAgent: req.UserAgent, acceptLanguage: req.AcceptLanguage, base: base, dir: dir, names: map[string]string{}, lazy: req.LazyImages, deferredSet: map[string]bool{}, docCharset: charsetName, debug: debugHook(ld), maxResources: resolveLimit(req.MaxResources, maxResources), maxStylesheets: resolveLimit(req.MaxStylesheets, maxStylesheets), blocker: req.ScriptBlocker, blockedSeen: map[string]bool{}, frameBudget: new(int)}
	l.docBase = findDocBase(root, base)
	l.collect(root)
	ldir := &loadDir{path: dir}
	if req.OnPartial != nil {
		l.progress = newProgress()
		docBase := l.docBase
		reporter := &partialReporter{
			report:  Partial{Base: base, DocBase: docBase, Source: rawSource, StatusCode: status},
			emit:    req.OnPartial,
			body:    body,
			dir:     ldir,
			prog:    l.progress,
			scripts: hasPageScript(root),
			newLocalizer: func() *localizer {
				return &localizer{base: base, docBase: docBase, lazy: req.LazyImages, deferredSet: map[string]bool{}, blocker: req.ScriptBlocker, blockedSeen: map[string]bool{}}
			},
		}
		stop := make(chan struct{})
		defer close(stop)
		go reporter.run(stop)
	}
	l.downloadAll()
	l.loadFrames(root)
	// A deferred URL that another element already downloaded
	// eagerly needs no on-demand fetch: rewrite points those
	// <img> elements at the downloaded file instead.
	deferred := make([]string, 0, len(l.deferred))
	for _, u := range l.deferred {
		if l.names[u] == "" {
			deferred = append(deferred, u)
		}
	}
	if len(deferred) > 0 {
		if err := os.WriteFile(filepath.Join(dir, lazyPlaceholderName), lazyPlaceholderPNG, 0o644); err != nil {
			ldir.remove()
			return nil, err
		}
	}
	l.rewrite(root)

	index := filepath.Join(dir, "index.html")
	f, err := os.Create(index)
	if err != nil {
		ldir.remove()
		return nil, err
	}
	if err := html.Render(f, root); err != nil {
		f.Close()
		ldir.remove()
		return nil, err
	}
	if err := f.Close(); err != nil {
		ldir.remove()
		return nil, err
	}
	origins := map[string]string{}
	for abs, name := range l.names {
		if name != "" {
			origins[name] = abs
		}
	}
	doc := &Document{
		Origins:    origins,
		Path:       index,
		Base:       base,
		DocBase:    l.docBase,
		Charset:    charsetName,
		Source:     rawSource,
		Failed:     l.failed,
		Skipped:    l.skipped,
		Blocked:    l.blocked,
		StatusCode: status,
		Deferred:   deferred,
		Cleanup:    func() { ldir.remove() },
	}
	if len(deferred) > 0 {
		// Deferred downloads happen long after Load returns, so they
		// must not die with the load's context; keep its values but
		// drop its cancellation. A per-URL lock keeps downloads of
		// different images parallel while a repeated fetch of the
		// same URL still downloads only once.
		fetchCtx := context.WithoutCancel(ctx)
		var mu sync.Mutex
		done := map[string]string{}
		locks := map[string]*sync.Mutex{}
		doc.fetchDeferred = func(abs string) (string, error) {
			mu.Lock()
			ul, ok := locks[abs]
			if !ok {
				ul = &sync.Mutex{}
				locks[abs] = ul
			}
			mu.Unlock()
			ul.Lock()
			defer ul.Unlock()
			mu.Lock()
			name := done[abs]
			mu.Unlock()
			if name != "" {
				return name, nil
			}
			body, _, _, err := fetchRaw(fetchCtx, c, abs, req.Cache, req.UserAgent, req.AcceptLanguage, maxResBytes)
			if err != nil {
				return "", err
			}
			name = fileName(abs)
			if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
				return "", err
			}
			mu.Lock()
			done[abs] = name
			mu.Unlock()
			return name, nil
		}
	}
	doc.DynamicMask = dynamicMaskFetcher(ctx, c, req, base, dir)

	return doc, nil
}

// dynamicMaskFetcher fetches same-origin masks added by scripts. The
// per-document cache bounds requests across repeated layout passes.
func dynamicMaskFetcher(ctx context.Context, c *http.Client, req Request, base *url.URL, dir string) func(string) string {
	client := *c
	sameOrigin := func(u *url.URL) bool {
		return u.User == nil && u.Scheme == base.Scheme && strings.EqualFold(u.Host, base.Host)
	}
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if !sameOrigin(r.URL) || len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		if c.CheckRedirect != nil {
			return c.CheckRedirect(r, via)
		}
		return nil
	}
	var mu sync.Mutex
	names := map[string]string{}
	remaining := 2 * time.Second
	ctx = context.WithoutCancel(ctx)
	return func(src string) string {
		u, err := url.Parse(src)
		if err != nil || !sameOrigin(u) {
			return ""
		}
		u.Fragment = ""
		key := u.String()
		mu.Lock()
		defer mu.Unlock()
		if name, ok := names[key]; ok {
			return name
		}
		if len(names) >= 64 || remaining <= 0 {
			return ""
		}
		names[key] = ""
		started := time.Now()
		defer func() { remaining -= time.Since(started) }()
		fetchCtx, cancel := context.WithTimeout(ctx, remaining)
		defer cancel()
		body, _, _, err := fetchRaw(fetchCtx, &client, key, req.Cache, req.UserAgent, req.AcceptLanguage, 1<<20)
		if err != nil {
			return ""
		}
		name := "mask-" + fileName(key)
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			return ""
		}
		names[key] = name
		return name
	}
}

// localizer gathers subresource URLs, downloads them in parallel and
// rewrites the tree to point at the local copies.
type localizer struct {
	client *http.Client
	ctx    context.Context
	mode   CacheMode // applied to every subresource request
	// userAgent is sent with every subresource request; "" resolves
	// to scripting.DefaultUserAgent at send time (Issue #393).
	userAgent string
	// acceptLanguage is the formatted Accept-Language sent with every
	// subresource request; "" resolves to the environment's default at
	// send time (Issue #458).
	acceptLanguage string
	base           *url.URL
	// docBase is the <base href> document base URL, or nil.
	docBase *url.URL
	dir     string
	names   map[string]string // absolute URL -> local file name
	order   []string          // registered URLs in document order
	failed  []string
	// skipped holds subresource URLs not fetched because a limit was
	// reached (Issue #386); maxResources and maxStylesheets are the
	// resolved limits (see resolveLimit).
	skipped        []string
	maxResources   int
	maxStylesheets int

	cssNodes  []*html.Node // <style> elements whose text needs url() rewriting
	cssLinks  []*html.Node // <link rel=stylesheet> elements to inline
	imgNodes  []*html.Node // <img> elements with a remote src
	lazyNodes []*html.Node // <img loading=lazy> elements deferred (lazy mode only)
	jsNodes   []*html.Node // <script src> elements with a remote src
	// frameBudget counts the frame documents fetched by one whole load,
	// shared with every child localizer (see maxFrameDocuments).
	frameBudget *int
	// frameNodes holds <iframe>/<frame> elements (without srcdoc) whose
	// src resolves to an http(s) URL; loadFrames fetches their documents.
	frameNodes []*html.Node
	// depth is the frame nesting level: 0 for the main document.
	depth   int
	cssText map[*html.Node]fetchedCSS

	lazy        bool // defer <img loading=lazy> instead of downloading (Issue #358)
	deferred    []string
	deferredSet map[string]bool
	// imgDataSrc maps an <img> to its resolved data-src URL, and
	// lazySrc maps a deferred <img> to the URL it defers (data-src
	// when present, else src; Issue #830).
	imgDataSrc map[*html.Node]string
	lazySrc    map[*html.Node]string

	// docCharset is the main document's encoding label (e.g.
	// "shift-jis"), inherited by classic scripts that carry no
	// encoding of their own (Issue #381).
	docCharset string

	// progress feeds the snapshots of Request.OnPartial; nil for a
	// frame document and for a load without them.
	progress *progress

	// debug reports fetch results (Loader.DebugLog); nil reports nothing.
	debug func(string)

	// blocker, when non-nil, skips the fetch of matched <script src>
	// resources (Issue #627 item 6). blocked holds their absolute
	// URLs in document order; blockedSeen deduplicates them.
	blocker     *ScriptBlocker
	blocked     []string
	blockedSeen map[string]bool
}

// recordBlocked notes one script URL whose fetch the blocker
// skipped, keeping document order and dropping repeats, and tells
// the debug hook so the blocked set is visible in verbose logs.
func (l *localizer) recordBlocked(abs string) {
	if l.blockedSeen[abs] {
		return
	}
	l.blockedSeen[abs] = true
	l.blocked = append(l.blocked, abs)
	if l.debug != nil {
		l.debug(fmt.Sprintf("subresource %s blocked: script block list", abs))
	}
}

// debugHook returns the loader's DebugLog hook, or nil.
func debugHook(ld *Loader) func(string) {
	if ld == nil {
		return nil
	}
	return ld.DebugLog
}

// logFetch reports one subresource fetch to the debug hook.
func (l *localizer) logFetch(abs string, size int, elapsed time.Duration, err error) {
	if l.debug == nil {
		return
	}
	if err != nil {
		l.debug(fmt.Sprintf("subresource %s failed after %s: %v", abs, elapsed, err))
		return
	}
	l.debug(fmt.Sprintf("subresource %s: %d bytes in %s", abs, size, elapsed))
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
	if l.imgDataSrc == nil {
		l.imgDataSrc = map[*html.Node]string{}
	}
	if l.lazySrc == nil {
		l.lazySrc = map[*html.Node]string{}
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "img":
				var srcAbs, dataAbs string
				if src, ok := attr(n, "src"); ok {
					srcAbs, _ = l.resolve(src)
				}
				// Lazy-load libraries (lazysizes) keep the real image in
				// data-src and a placeholder in src (Issue #830).
				if ds, ok := attr(n, "data-src"); ok {
					dataAbs, _ = l.resolve(ds)
				}
				if srcAbs == "" && dataAbs == "" {
					break
				}
				if dataAbs != "" {
					l.imgDataSrc[n] = dataAbs
				}
				if loading, _ := attr(n, "loading"); l.lazy && strings.EqualFold(strings.TrimSpace(loading), "lazy") {
					abs := dataAbs
					if abs == "" {
						abs = srcAbs
					}
					l.lazyNodes = append(l.lazyNodes, n)
					l.lazySrc[n] = abs
					if !l.deferredSet[abs] {
						l.deferredSet[abs] = true
						l.deferred = append(l.deferred, abs)
					}
					break
				}
				// Register both so a failed data-src download can fall
				// back to src.
				if dataAbs != "" {
					l.register(dataAbs)
				}
				if srcAbs != "" {
					l.register(srcAbs)
				}
				l.imgNodes = append(l.imgNodes, n)
			case "script":
				typ, _ := attr(n, "type")
				if _, fallback := attr(n, "nomodule"); !scripting.IsPageScript(typ, fallback) {
					break
				}
				if src, ok := attr(n, "src"); ok {
					if abs, ok := l.resolve(src); ok {
						// A blocked script is not registered, so
						// it is never fetched; the element stays
						// in jsNodes and its src is left as-is,
						// exactly like a failed download.
						if l.blocker.Blocks(abs) {
							l.recordBlocked(abs)
						} else {
							l.register(abs)
						}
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
			case "iframe", "frame":
				// A srcdoc frame carries its own document.
				if _, ok := attr(n, "srcdoc"); ok {
					break
				}
				// Remote frame documents are fetched by loadFrames,
				// which runs after the subresource downloads.
				if src, ok := attr(n, "src"); ok && strings.TrimSpace(src) != "" {
					if _, ok := l.resolve(src); ok {
						l.frameNodes = append(l.frameNodes, n)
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

// hasPageScript reports whether the tree has a <script> the page runs.
func hasPageScript(n *html.Node) bool {
	if n.Type == html.ElementNode && n.Data == "script" {
		typ, _ := attr(n, "type")
		_, fallback := attr(n, "nomodule")
		if scripting.IsPageScript(typ, fallback) {
			return true
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if hasPageScript(c) {
			return true
		}
	}
	return false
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
		l.register(u.String())
	}
}

// register records abs as a downloadable subresource, keeping the
// order it was first seen in so downloadAll can prefer resources
// that appear earlier in the document. All callers run on a single
// goroutine at a time (collect, and downloadAll after its fetch
// pool has finished), so register takes no lock.
func (l *localizer) register(abs string) {
	if _, ok := l.names[abs]; ok {
		return
	}
	l.names[abs] = ""
	l.order = append(l.order, abs)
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
	// The stylesheets and the resources registered by collect are
	// fetched concurrently; url() targets found in the stylesheets
	// are fetched in a final wave.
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
	// The stylesheet pool and the resource pool use separate
	// semaphores: with one shared semaphore, a page whose
	// stylesheets all block (e.g. on a slow server) could occupy
	// every slot and starve the document resources indefinitely.
	// The stylesheet pool also stays below reqguard's per-host
	// concurrency cap (8), so document resources always have
	// headroom on a saturated host.
	cssSem := make(chan struct{}, 6)
	resSem := make(chan struct{}, 8)
	// A zero limit means the localizer was built without resolved
	// limits (Load always resolves them); fall back to the defaults.
	maxCSS := l.maxStylesheets
	if maxCSS <= 0 {
		maxCSS = maxStylesheets
	}
	if len(jobs) > maxCSS {
		for _, job := range jobs[maxCSS:] {
			l.skipped = append(l.skipped, job.abs)
		}
		jobs = jobs[:maxCSS]
	}
	// Scripts are transcoded to UTF-8 at download time (see
	// transcodeScriptBody), so remember which URLs are classic
	// scripts. Module scripts are always UTF-8 and stay raw.
	scriptSet := map[string]bool{}
	for _, n := range l.jsNodes {
		if typ, _ := attr(n, "type"); strings.EqualFold(strings.TrimSpace(typ), "module") {
			continue
		}
		src, _ := attr(n, "src")
		if abs, ok := l.resolve(src); ok {
			scriptSet[abs] = true
		}
	}
	// One file serves every reference to a URL, so a URL shared
	// with a non-script resource keeps its raw bytes: transcoding
	// would corrupt the image (or other binary) sharing it, and a
	// legacy script is the lesser loss.
	for _, nodes := range [][]*html.Node{l.imgNodes, l.cssLinks, l.lazyNodes} {
		for _, n := range nodes {
			for _, key := range []string{"src", "href", "data-src"} {
				if ref, ok := attr(n, key); ok {
					if abs, ok := l.resolve(ref); ok {
						delete(scriptSet, abs)
					}
				}
			}
		}
	}

	// Fetch in document order: when the cap cuts the list, the
	// resources dropped are the last ones in the document, not an
	// alphabetical tail (which dropped most thumbnails of long
	// Wikipedia articles, Issue #351).
	docURLs := make([]string, 0, len(l.order))
	known := make(map[string]bool, len(l.order))
	for _, abs := range l.order {
		known[abs] = true
		if _, ok := l.names[abs]; ok {
			docURLs = append(docURLs, abs)
		}
	}
	maxRes := l.maxResources
	if maxRes <= 0 {
		maxRes = maxResources
	}
	if len(docURLs) > maxRes {
		l.skipped = append(l.skipped, docURLs[maxRes:]...)
		docURLs = docURLs[:maxRes]
	}

	fetchOne := func(abs string) {
		resSem <- struct{}{}
		defer func() { <-resSem }()
		start := time.Now()
		body, _, ct, err := fetchRaw(l.ctx, l.client, abs, l.mode, l.userAgent, l.acceptLanguage, maxResBytes)
		l.logFetch(abs, len(body), time.Since(start), err)
		if err != nil {
			mu.Lock()
			l.failed = append(l.failed, abs)
			mu.Unlock()
			return
		}
		if scriptSet[abs] {
			body = transcodeScriptBody(body, ct, l.docCharset)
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
		l.progress.addResource(abs, name)
	}

	// Fetches run in parallel, but the stylesheets' url() targets are
	// registered afterwards in stylesheet (document) order, so the
	// resource order does not depend on fetch completion timing.
	// register is unlocked: it only runs once both pools are done.
	fetched := make([]fetchedCSS, len(jobs))
	fetchOK := make([]bool, len(jobs))
	var cssWG, resWG sync.WaitGroup
	var cssMs, resMs int64 // each written by one timing goroutine, read after its Wait
	cssDone := make(chan struct{})
	resDone := make(chan struct{})
	waveStart := time.Now()
	for i, job := range jobs {
		cssWG.Add(1)
		go func(i int, job cssJob) {
			defer cssWG.Done()
			cssSem <- struct{}{}
			defer func() { <-cssSem }()
			start := time.Now()
			body, final, _, err := fetchText(l.ctx, l.client, job.abs, l.mode, l.userAgent, l.acceptLanguage, l.docCharset, maxResBytes)
			l.logFetch(job.abs, len(body), time.Since(start), err)
			if err != nil {
				mu.Lock()
				l.failed = append(l.failed, job.abs)
				mu.Unlock()
				return
			}
			fetched[i] = fetchedCSS{text: string(body), base: final}
			fetchOK[i] = true
			l.progress.addCSS(i, fetched[i])
		}(i, job)
	}
	for _, abs := range docURLs {
		resWG.Add(1)
		go func(abs string) {
			defer resWG.Done()
			fetchOne(abs)
		}(abs)
	}
	go func() {
		cssWG.Wait()
		cssMs = time.Since(waveStart).Milliseconds()
		l.progress.stylesheetsDone()
		close(cssDone)
	}()
	go func() {
		resWG.Wait()
		resMs = time.Since(waveStart).Milliseconds()
		close(resDone)
	}()
	<-cssDone
	<-resDone
	loadprofile.AddCount("netload.cssWaveMs", cssMs)
	loadprofile.AddCount("netload.resWaveMs", resMs)

	for i, job := range jobs {
		if !fetchOK[i] {
			continue
		}
		l.cssText[job.node] = fetched[i]
		l.registerCSSURLs(fetched[i].text, fetched[i].base)
	}

	// Final wave: url() targets found in the stylesheets, within
	// what is left of the resource budget.
	var late []string
	for _, abs := range l.order {
		if known[abs] {
			continue
		}
		if _, ok := l.names[abs]; ok {
			late = append(late, abs)
		}
	}
	if len(late) == 0 {
		return
	}
	budget := maxRes - len(docURLs)
	if budget < 0 {
		budget = 0
	}
	if len(late) > budget {
		l.skipped = append(l.skipped, late[budget:]...)
		late = late[:budget]
	}
	lateStart := time.Now()
	for _, abs := range late {
		resWG.Add(1)
		go func(abs string) {
			defer resWG.Done()
			fetchOne(abs)
		}(abs)
	}
	resWG.Wait()
	loadprofile.AddCount("netload.cssResWaveMs", time.Since(lateStart).Milliseconds())
}

// rewrite applies the localization to the tree: img and script src
// attributes point at local files, linked stylesheets become inline <style>
// elements, and CSS url() targets are rewritten.
func (l *localizer) rewrite(root *html.Node) {
	for _, n := range l.lazyNodes {
		abs, ok := l.lazySrc[n]
		if !ok {
			src, _ := attr(n, "src")
			abs, ok = l.resolve(src)
		}
		if !ok || !l.deferredSet[abs] {
			continue
		}
		if name := l.names[abs]; name != "" {
			setAttr(n, "src", name)
			if _, has := attr(n, "data-src"); has {
				setAttr(n, "data-src", name)
			}
			continue
		}
		setAttr(n, "src", lazyPlaceholderName)
		setAttr(n, "data-asagao-lazy-src", abs)
		if _, has := attr(n, "data-src"); has {
			setAttr(n, "data-src", lazyPlaceholderName)
		}
	}
	for _, n := range append(append([]*html.Node{}, l.imgNodes...), l.jsNodes...) {
		if dabs := l.imgDataSrc[n]; dabs != "" {
			if name := l.names[dabs]; name != "" {
				setAttr(n, "src", name)
				setAttr(n, "data-src", name)
				continue
			}
		}
		src, has := attr(n, "src")
		if !has {
			continue
		}
		abs, ok := l.resolve(src)
		if !ok {
			continue
		}
		if name := l.names[abs]; name != "" {
			setAttr(n, "src", name)
			// A failed data-src falls back to src; keep a page script
			// from swapping the dead URL back in.
			if _, failed := l.imgDataSrc[n]; failed && n.Data == "img" {
				setAttr(n, "data-src", name)
			}
			// Scripts read their own URL (document.currentScript.src)
			// for query parameters, so keep the original.
			if n.Data == "script" {
				setAttr(n, "data-asagao-src", abs)
			}
		}
	}
	for _, n := range l.frameNodes {
		src, _ := attr(n, "src")
		abs, ok := l.resolve(src)
		if !ok {
			continue
		}
		if name := l.names[abs]; name != "" {
			setAttr(n, "src", name)
			// Scripts in the frame read its URL (location), so keep
			// the original.
			setAttr(n, "data-asagao-src", abs)
			continue
		}
		// Not fetched: an absolute URL makes layout treat the frame as
		// remote (empty) instead of a local file next to the saved page.
		setAttr(n, "src", abs)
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

// frameFileName is the local file name of a fetched frame document.
func frameFileName(absURL string) string {
	sum := sha1.Sum([]byte(absURL))
	return fmt.Sprintf("frame-%x.html", sum[:5])
}

// isHTMLContentType reports whether a Content-Type value names an HTML
// document. An empty value is accepted: the body is parsed as HTML anyway.
func isHTMLContentType(ct string) bool {
	if strings.TrimSpace(ct) == "" {
		return true
	}
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		mt = strings.TrimSpace(strings.SplitN(ct, ";", 2)[0])
	}
	mt = strings.ToLower(mt)
	return mt == "text/html" || mt == "application/xhtml+xml"
}

// loadFrames fetches the documents of the collected frames, localizes
// them like the main document and stores them in the output directory
// as frame-*.html. It runs serially after downloadAll, so the names map
// shared with the child localizers is never accessed concurrently. A
// frame that cannot be loaded is left untouched (rewrite points it at
// its absolute URL) and its URL is recorded in failed.
func (l *localizer) loadFrames(root *html.Node) {
	if l.depth >= maxFrameDepth {
		return
	}
	for i, n := range l.frameNodes {
		if i >= maxFrames {
			break
		}
		src, _ := attr(n, "src")
		abs, ok := l.resolve(src)
		if !ok {
			continue
		}
		if _, known := l.names[abs]; known {
			// Already fetched (the same URL as a resource or as an
			// earlier frame), or being fetched by an enclosing frame
			// (a cycle): never fetch it again.
			continue
		}
		if l.frameBudget == nil {
			l.frameBudget = new(int)
		}
		if *l.frameBudget >= maxFrameDocuments {
			// The load-wide budget is spent; leave the frame at its
			// absolute src, an empty frame.
			continue
		}
		*l.frameBudget++
		l.names[abs] = ""
		switch l.loadFrame(abs) {
		case frameLoaded, frameNotHTML:
			// Stored, or not an HTML document at all: either way the
			// frame is not a load failure.
		default:
			l.failed = append(l.failed, abs)
		}
	}
}

// frameStatus is the outcome of loadFrame.
type frameStatus int

const (
	frameFailed frameStatus = iota
	frameLoaded
	// frameNotHTML means the fetch succeeded but the response is not
	// an HTML document (an image or a PDF in an iframe): not an error,
	// the frame just stays empty.
	frameNotHTML
)

// loadFrame fetches and localizes one frame document; on frameLoaded
// it is stored under l.names[abs].
func (l *localizer) loadFrame(abs string) frameStatus {
	if u, err := url.Parse(abs); err == nil {
		if err := privnet.Check(l.base, u); err != nil {
			// A public page may not pull a private-network document
			// into a frame, where its scripts would also run as a
			// local document.
			if l.debug != nil {
				l.debug(fmt.Sprintf("frame %s blocked: %v", abs, err))
			}
			return frameFailed
		}
	}
	start := time.Now()
	raw, final, ct, _, err := fetchStatus(l.ctx, l.client, Request{URL: abs, Cache: l.mode, UserAgent: l.userAgent, AcceptLanguage: l.acceptLanguage}, maxHTMLBytes, false, true)
	l.logFetch(abs, len(raw), time.Since(start), err)
	if err != nil {
		return frameFailed
	}
	if !isHTMLContentType(ct) {
		return frameNotHTML
	}
	enc, charsetName, _ := charset.DetermineEncoding(raw, ct)
	body, err := enc.NewDecoder().Bytes(raw)
	if err != nil {
		return frameFailed
	}
	froot, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return frameFailed
	}
	childCharset := l.docCharset
	if charsetName != "" {
		childCharset = charsetName
	}
	child := &localizer{
		client: l.client, ctx: l.ctx, mode: l.mode, userAgent: l.userAgent, acceptLanguage: l.acceptLanguage,
		base: final, dir: l.dir, names: l.names, deferredSet: map[string]bool{},
		docCharset: childCharset, debug: l.debug, lazy: l.lazy,
		maxResources: l.maxResources, maxStylesheets: l.maxStylesheets,
		blocker: l.blocker, blockedSeen: map[string]bool{}, depth: l.depth + 1,
		frameBudget: l.frameBudget,
	}
	child.docBase = findDocBase(froot, final)
	child.collect(froot)
	child.downloadAll()
	child.loadFrames(froot)
	child.rewrite(froot)
	l.failed = append(l.failed, child.failed...)
	l.skipped = append(l.skipped, child.skipped...)
	for _, u := range child.blocked {
		l.recordBlocked(u)
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, froot); err != nil {
		return frameFailed
	}
	name := frameFileName(abs)
	if err := os.WriteFile(filepath.Join(l.dir, name), buf.Bytes(), 0o644); err != nil {
		return frameFailed
	}
	l.names[abs] = name
	l.progress.addResource(abs, name)
	return frameLoaded
}
