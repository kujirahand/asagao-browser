package browser

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/nav"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/raster"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/svgout"
)

// DefaultTimeout and DefaultSettle mirror the render command's
// -timeout / -settle defaults.
const (
	DefaultTimeout = 10 * time.Second
	DefaultSettle  = 300 * time.Millisecond
)

// submitFormRequest is a form submission a page script asked for with
// form.submit() or form.requestSubmit(). submitter is non-nil only for
// requestSubmit(submitter).
type submitFormRequest struct {
	form      *dom.Node
	submitter *dom.Node
	// parsed is the page that made the request; a request outliving
	// its page is dropped.
	parsed *giobackend.Parsed
}

// navRequest is a full-document navigation a page script asked for
// through location (assign / replace / href / reload).
type navRequest struct {
	url     string
	replace bool
	reload  bool
}

// Tab is one headless browser tab: the current document, its script
// session, and the navigation history. It is the shared machinery the
// Selenium-style driver (internal/driver) operates; the GUI viewer has
// its own equivalent state and does not use Tab.
//
// Form values have a single source of truth: the DOM nodes themselves.
// Page scripts write input values to the node's live form value, the
// driver writes there too, and form.Build reads it back through
// form.ControlValue when no Edits override is given (Issue #287, the
// PR2 investigation: the GUI's widget-held values do not exist here).
type Tab struct {
	// Loader loads web pages. A nil Loader uses netload's default.
	Loader *netload.Loader
	// Timeout and Settle bound the script settle wait after each load.
	Timeout time.Duration
	Settle  time.Duration
	// Warn receives settle timeout warnings; nil drops them.
	Warn func(string)

	// mu serializes the public methods: the visible automation
	// window (Issue #305) reads the tab from the UI goroutine while
	// the driver's script goroutine navigates and acts. Public
	// methods lock and then call unexported ones; a public method
	// must never call another public method.
	mu sync.Mutex
	// curMu guards curURL on its own: the session's same-document
	// navigation callback writes it from the session goroutine while
	// a settle wait holds mu, so the callback must never take mu.
	curMu sync.RWMutex

	parsed   *giobackend.Parsed
	renderer *giobackend.Renderer // lazily initialized, reused across layouts (t.mu held)
	loc      string               // canonical location: final URL, or absolute file path
	base     *url.URL
	docBase  *url.URL
	origins  map[string]string
	fileDir  string
	cleanup  func()
	hist     *nav.History
	gen      uint64
	docSeq   int
	curURL   string // current URL including fragment and same-document changes
	// referrer is the current document's referrer (the URL that
	// navigated to it), mirrored from its history entry (Issue #372).
	referrer string
	lastReq  netload.Request
	navCh    chan navRequest
	submitCh chan submitFormRequest
	closed   bool
	// files holds the file data chosen for file inputs through the
	// driver (Element.SendKeys with a path). It is passed to form
	// submissions as form.Edits.Files and cleared on every full
	// document load, like the rest of the document's live state.
	files map[*dom.Node]form.FileData
	// settleTimedOut records whether the most recent settle waits
	// (since the last ResetSettleTimedOut) hit the timeout instead
	// of the page going quiet. The driver reads it to turn a page
	// load timeout into a TimeoutError (Issue #305); the viewer
	// never looks at it.
	settleTimedOut bool
}

// waitSettle waits for the current page's scripts to settle and
// records a timeout in settleTimedOut.
func (t *Tab) waitSettle() {
	if WaitSettleSession(context.Background(), t.parsed.Session, t.timeout(), t.settle(), t.Warn) {
		t.settleTimedOut = true
	}
}

// SettleTimedOut reports whether any settle wait since the last
// ResetSettleTimedOut hit the timeout.
func (t *Tab) SettleTimedOut() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.settleTimedOut
}

// ResetSettleTimedOut clears the record SettleTimedOut reports.
func (t *Tab) ResetSettleTimedOut() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.settleTimedOut = false
}

// SetFileData records the file chosen for the file input n, to be
// sent with the next submission of n's form.
func (t *Tab) SetFileData(n *dom.Node, fd form.FileData) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.files == nil {
		t.files = map[*dom.Node]form.FileData{}
	}
	t.files[n] = fd
}

// edits returns the form.Edits carrying the tab's out-of-DOM control
// state (currently only chosen files); the document's own live
// values cover everything else.
func (t *Tab) edits() *form.Edits {
	return &form.Edits{Files: t.files}
}

// HTTPClient returns the HTTP client the tab's loader uses for page
// loads, or nil when the loader falls back to netload's shared
// default client (whose cookie jar is not reachable). Cookie
// operations need the explicit client.
func (t *Tab) HTTPClient() *http.Client {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Loader != nil {
		return t.Loader.Client
	}
	return nil
}

// NewTab returns an empty tab (no page loaded).
func NewTab(loader *netload.Loader) *Tab {
	return &Tab{
		Loader:   loader,
		Timeout:  DefaultTimeout,
		Settle:   DefaultSettle,
		hist:     nav.NewHistory(),
		navCh:    make(chan navRequest, 1),
		submitCh: make(chan submitFormRequest, 1),
	}
}

func (t *Tab) timeout() time.Duration {
	if t.Timeout > 0 {
		return t.Timeout
	}
	return DefaultTimeout
}

func (t *Tab) settle() time.Duration {
	if t.Settle > 0 {
		return t.Settle
	}
	return DefaultSettle
}

func (t *Tab) loader() *netload.Loader {
	if t.Loader != nil {
		return t.Loader
	}
	return &netload.Loader{}
}

// Gen returns the document generation: it increases on every full
// document load (including reloads and history traversals that reload)
// and stays put for same-document changes (pushState, fragment jumps).
// Element handles capture it to detect staleness.
func (t *Tab) Gen() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.gen
}

// Parsed returns the current parsed page, or nil before the first load.
func (t *Tab) Parsed() *giobackend.Parsed {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.parsed
}

// Session returns the current page's script session, or nil.
func (t *Tab) Session() *scripting.Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil
	}
	return t.parsed.Session
}

// Doc returns the current document, or nil.
func (t *Tab) Doc() *dom.Document {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil
	}
	return t.parsed.Doc
}

// Location returns the canonical location of the current page.
func (t *Tab) Location() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.loc
}

// CurrentURL returns the current URL as the page sees it, including
// the fragment and same-document history changes.
func (t *Tab) CurrentURL() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if u := t.curURLValue(); u != "" {
		return u
	}
	return t.loc
}

// curURLValue reads curURL under curMu.
func (t *Tab) curURLValue() string {
	t.curMu.RLock()
	defer t.curMu.RUnlock()
	return t.curURL
}

// setCurURL writes curURL under curMu.
func (t *Tab) setCurURL(u string) {
	t.curMu.Lock()
	t.curURL = u
	t.curMu.Unlock()
}

// Title returns the current document title.
func (t *Tab) Title() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return ""
	}
	var title string
	t.parsed.Session.Sync(func() { title = t.parsed.Doc.Title })
	return title
}

// PageSource returns the current DOM serialized as HTML, the same
// dump the render command's -format dom produces.
func (t *Tab) PageSource() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return ""
	}
	var out string
	t.parsed.Session.Sync(func() {
		out = "<!DOCTYPE html>\n" + dom.Serialize(dom.RootOf(t.parsed.Doc.Body)) + "\n"
	})
	return out
}

// History returns the tab's history model.
func (t *Tab) History() *nav.History {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.hist
}

// writeBlankPage writes the empty document of about:blank to a
// temporary folder and returns its path and the cleanup function.
// The viewer's prepareBlankPage does the same for GUI tabs.
func writeBlankPage() (string, func(), error) {
	dir, err := os.MkdirTemp("", "asagao-blank-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "blank.html")
	if err := os.WriteFile(path, []byte("<!DOCTYPE html><html><head></head><body></body></html>"), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

// Get loads rawurl: an http(s) URL, a file: URL, a local file path,
// or about:blank.
func (t *Tab) Get(rawurl string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	l := strings.ToLower(rawurl)
	switch {
	case l == "about:blank":
		return t.navigate(netload.Request{URL: "about:blank"}, histPush, -1, "")
	case strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://"):
		return t.navigate(netload.Request{URL: rawurl}, histPush, -1, "")
	case strings.HasPrefix(l, "file://"):
		u, err := url.Parse(rawurl)
		if err != nil {
			return err
		}
		return t.navigate(netload.Request{URL: "file://" + u.Path}, histPush, -1, "")
	default:
		abs, err := filepath.Abs(rawurl)
		if err != nil {
			return err
		}
		return t.navigate(netload.Request{URL: "file://" + filepath.ToSlash(abs)}, histPush, -1, "")
	}
}

// Navigate loads req (a GET of a web page, a form submission, or a
// file: URL) as a new history entry.
func (t *Tab) Navigate(req netload.Request) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.navigate(req, histPush, -1, t.referrerFor(req.URL))
}

type histMode int

const (
	histPush histMode = iota
	histReplace
	histAdopt
)

// navigate is the one load path. On success the history is committed
// according to mode and the generation increases.
func (t *Tab) navigate(req netload.Request, mode histMode, adopt int, referrer string) error {
	if t.closed {
		return fmt.Errorf("browser: tab is closed")
	}
	raw := req.URL
	frag := ""
	if req.Method == "" || strings.EqualFold(req.Method, "GET") {
		if i := strings.Index(raw, "#"); i >= 0 {
			frag, raw = raw[i+1:], raw[:i]
			req.URL = raw
		}
	}
	var dynamicMask func(string) string
	var (
		path    string
		pageURL *url.URL
		base    *url.URL
		docBase *url.URL
		origins map[string]string
		fileDir string
		cleanup func()
		loc     string
	)
	l := strings.ToLower(raw)
	switch {
	case l == "about:blank":
		p, cl, err := writeBlankPage()
		if err != nil {
			return err
		}
		path, cleanup = p, cl
		loc = "about:blank"
		fileDir = filepath.Dir(p)
	case strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://"):
		nd, err := t.loader().Load(context.Background(), req)
		if err != nil {
			return err
		}
		path = nd.Path
		dynamicMask = nd.DynamicMask
		base = nd.Base
		docBase = nd.DocBase
		origins = nd.Origins
		cleanup = nd.Cleanup
		loc = nd.Base.String()
		pageURL = nd.Base
		if frag != "" {
			u := *nd.Base
			u.Fragment = frag
			pageURL = &u
		}
	case strings.HasPrefix(l, "file://"):
		u, err := url.Parse(raw)
		if err != nil {
			return err
		}
		abs := filepath.FromSlash(u.Path)
		if _, err := os.Stat(abs); err != nil {
			return err
		}
		path, loc = abs, abs
		fileDir = filepath.Dir(abs)
	default:
		return fmt.Errorf("browser: unsupported URL %q", raw)
	}
	parsed, err := giobackend.ParseFileAtWithReferrer(path, pageURL, referrer)
	if err != nil {
		if cleanup != nil {
			cleanup()
		}
		return err
	}
	parsed.Session.Sync(func() { parsed.Doc.DynamicMask = dynamicMask })
	// Swap in the new page, then close the old one.
	oldParsed, oldCleanup := t.parsed, t.cleanup
	t.files = nil // chosen files belong to the outgoing document
	t.parsed, t.loc, t.base, t.docBase, t.origins, t.fileDir, t.cleanup = parsed, loc, base, docBase, origins, fileDir, cleanup
	t.lastReq = req
	t.docSeq++
	t.gen++
	if frag != "" {
		t.setCurURL(loc + "#" + frag)
	} else {
		t.setCurURL(loc)
	}
	t.hookSession()
	if oldParsed != nil {
		oldParsed.Session.Close()
	}
	if oldCleanup != nil {
		oldCleanup()
	}
	// Record history.
	t.referrer = referrer
	entry := nav.Entry{URL: t.curURLValue(), Method: req.Method, Body: req.Body, Doc: t.docSeq, Referrer: referrer}
	switch mode {
	case histReplace:
		t.hist.CommitReplace(entry)
	case histAdopt:
		t.hist.Commit(entry, adopt)
	default:
		t.hist.Commit(entry, -1)
	}
	t.waitSettle()
	return nil
}

// hookSession registers the navigation callbacks on the current
// session. Script-requested full navigations are queued (the latest
// one wins) for AfterAction; same-document changes only update the
// current URL.
func (t *Tab) hookSession() {
	parsed := t.parsed
	sess := parsed.Session
	sess.SetOnNavigate(func(u string, replace, reload bool) {
		select {
		case t.navCh <- navRequest{url: u, replace: replace, reload: reload}:
		default:
			// A request is already queued; replace it with the latest.
			select {
			case <-t.navCh:
			default:
			}
			select {
			case t.navCh <- navRequest{url: u, replace: replace, reload: reload}:
			default:
			}
		}
	})
	sess.SetOnSubmitForm(func(f, submitter *dom.Node) {
		r := submitFormRequest{form: f, submitter: submitter, parsed: parsed}
		select {
		case t.submitCh <- r:
		default:
			// A request is already queued; replace it with the latest.
			select {
			case <-t.submitCh:
			default:
			}
			select {
			case t.submitCh <- r:
			default:
			}
		}
	})
	sess.SetOnSameDocNavigate(func(sd scripting.SameDocNavigation) {
		t.setCurURL(sd.URL)
		// Keep the tab's history model in step with the page's own
		// history changes, so Back/Forward see the same entries.
		switch {
		case sd.Delta != 0:
			// The page itself traversed (history.back/forward/go):
			// only the index moves.
			if idx := t.hist.Index() + sd.Delta; idx >= 0 && idx < t.hist.Len() {
				if e, ok := t.hist.At(idx); ok {
					t.hist.Commit(e, idx)
				}
			}
		case sd.Replace:
			t.hist.CommitReplace(nav.Entry{URL: sd.URL, Doc: t.docSeq, Referrer: t.referrer})
		default:
			t.hist.Commit(nav.Entry{URL: sd.URL, Doc: t.docSeq, Referrer: t.referrer}, -1)
		}
	})
}

// AfterAction waits for the page to settle and follows any
// script-requested navigation (location.href and friends) that the
// settle produced, repeating until the page is quiet and no
// navigation is pending. Driver actions call it after dispatching
// events.
func (t *Tab) AfterAction() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil
	}
	for i := 0; i < 16; i++ {
		t.waitSettle()
		select {
		case nr := <-t.navCh:
			req := netload.Request{URL: nr.url}
			if nr.reload {
				req.Cache = netload.CacheReload
			}
			mode := histPush
			if nr.replace || nr.reload {
				mode = histReplace
			}
			// A reload keeps the current document's referrer; a
			// script navigation (assign, href, replace) is initiated
			// by the current document, so it names that document.
			ref := t.referrerFor(nr.url)
			if nr.reload {
				ref = t.referrer
			}
			if err := t.navigate(req, mode, -1, ref); err != nil {
				return err
			}
		case sr := <-t.submitCh:
			if err := t.submitScriptForm(sr); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

// submitScriptForm follows a form.submit() / form.requestSubmit() the
// page script made. The submit event is not dispatched here: requestSubmit
// delivered it in the session and submit() has none. Callers hold t.mu.
func (t *Tab) submitScriptForm(sr submitFormRequest) error {
	if sr.parsed != t.parsed {
		return nil
	}
	// A submission aimed at an iframe/frame of this document belongs to
	// that frame. Frame loading is Issue #787 stage 2, so drop it instead
	// of navigating the tab (Issue #806: tag-manager beacon forms post
	// into a hidden iframe).
	var req netload.Request
	var err error
	skip := false
	t.parsed.Session.Sync(func() {
		skip = t.parsed.Doc.InPageFrameTarget(scriptSubmitTarget(t.parsed.Doc, sr))
		if skip {
			return
		}
		if sr.submitter != nil {
			req, err = SubmitRequest(t.parsed.Doc, t.loc, sr.submitter, t.edits(), image.Point{})
		} else {
			req, err = submitForm(t.parsed.Doc, t.loc, sr.form, t.edits())
		}
	})
	if skip || err != nil {
		return err
	}
	return t.navigate(req, histPush, -1, t.referrerFor(req.URL))
}

// scriptSubmitTarget returns the effective target of a script-requested
// submission: the submitter's formtarget, then the form's target, then
// <base target>.
func scriptSubmitTarget(doc *dom.Document, sr submitFormRequest) string {
	if sr.submitter != nil {
		if v, ok := sr.submitter.Attr["formtarget"]; ok {
			return v
		}
	}
	f := sr.form
	if f == nil && sr.submitter != nil {
		f = form.Owner(doc, sr.submitter)
	}
	if f != nil {
		if v, ok := f.Attr["target"]; ok {
			return v
		}
	}
	return doc.BaseTarget()
}

// DrainNav discards a queued script navigation without following it.
func (t *Tab) DrainNav() {
	t.mu.Lock()
	defer t.mu.Unlock()
	select {
	case <-t.navCh:
	default:
	}
	select {
	case <-t.submitCh:
	default:
	}
}

// Back goes to the previous history entry.
func (t *Tab) Back() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.traverse(-1)
}

// Forward goes to the next history entry.
func (t *Tab) Forward() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.traverse(1)
}

func (t *Tab) traverse(delta int) error {
	var (
		e   nav.Entry
		idx int
		ok  bool
	)
	if delta < 0 {
		e, idx, ok = t.hist.Back()
	} else {
		e, idx, ok = t.hist.Forward()
	}
	if !ok {
		return fmt.Errorf("browser: no history entry to traverse to")
	}
	// A fragment-only move within the same document needs no reload:
	// the script session traverses its own history and the generation
	// stays put.
	cur := t.curURLValue()
	if stripFrag(e.URL) == stripFrag(cur) && e.URL != cur {
		if t.parsed != nil && t.parsed.Session.TraverseHistory(delta) {
			t.hist.Commit(e, idx)
			t.setCurURL(e.URL)
			t.waitSettle()
			return nil
		}
	}
	rawURL := e.URL
	if l := strings.ToLower(rawURL); !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") && !strings.HasPrefix(l, "file://") {
		rawURL = "file://" + filepath.ToSlash(rawURL)
	}
	req := netload.Request{Method: e.Method, URL: rawURL, Body: e.Body, Cache: netload.CacheHistory}
	return t.navigate(req, histAdopt, idx, e.Referrer)
}

// sameOrigin reports whether two URLs share an origin: scheme, host
// and effective port, where an omitted port means the scheme's
// default (so https://a.example and https://a.example:443 match).
func sameOrigin(a, b *url.URL) bool {
	if a.Scheme != b.Scheme || !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	effectivePort := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return effectivePort(a) == effectivePort(b)
}

// referrerFor computes document.referrer for a document the current
// page navigates to, under the default referrer policy
// (strict-origin-when-cross-origin): a same-origin target gets the
// current URL without its fragment or userinfo, a cross-origin
// target gets only the origin, an HTTPS-to-HTTP downgrade gets "",
// and a non-web current page has no referrer. The source page's own
// referrer policy (a meta element or a Referrer-Policy header) is
// not tracked, so the default always applies (Issue #372).
func (t *Tab) referrerFor(target string) string {
	if t.parsed == nil {
		return ""
	}
	src, err := url.Parse(t.curURLValue())
	if err != nil || (src.Scheme != "http" && src.Scheme != "https") {
		return ""
	}
	dst, err := url.Parse(target)
	if err != nil || (dst.Scheme != "http" && dst.Scheme != "https") {
		return ""
	}
	if src.Scheme == "https" && dst.Scheme == "http" {
		return "" // downgrade: no referrer
	}
	if sameOrigin(src, dst) {
		full := *src
		full.Fragment = ""
		full.RawFragment = ""
		full.User = nil
		return full.String()
	}
	origin := url.URL{Scheme: src.Scheme, Host: src.Host}
	return origin.String() + "/"
}

func stripFrag(u string) string {
	if i := strings.Index(u, "#"); i >= 0 {
		return u[:i]
	}
	return u
}

// Refresh reloads the current page, bypassing the HTTP cache.
func (t *Tab) Refresh() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return fmt.Errorf("browser: no page loaded")
	}
	req := t.lastReq
	if req.URL == "" {
		req = netload.Request{URL: t.loc}
	}
	req.Cache = netload.CacheReload
	return t.navigate(req, histReplace, -1, t.referrer)
}

// getRenderer returns the tab's shared renderer, creating it on first use.
// Callers must hold t.mu.
func (t *Tab) getRenderer() *giobackend.Renderer {
	if t.renderer == nil {
		t.renderer = giobackend.NewRenderer()
	}
	return t.renderer
}

// ElementBox returns n's layout rectangle; ok is false when n is not
// rendered. It runs the layout inside the session's Sync.
func (t *Tab) ElementBox(n *dom.Node) (Rect, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return Rect{}, false
	}
	r := t.getRenderer()
	var (
		rect Rect
		ok   bool
	)
	t.parsed.Session.Sync(func() { rect, ok = elementBox(r, t.parsed, n) })
	return rect, ok
}

// ScreenshotPNG renders the current page the way the render command's
// PNG output does (continuous layout, scale 2) and returns the first
// page's PNG bytes.
func (t *Tab) ScreenshotPNG() ([]byte, error) {
	return t.ScreenshotPNGScale(2)
}

// ScreenshotPNGScale renders the current page as PNG at the given scale
// relative to 72-dpi points (scale <= 0 defaults to 2) and returns the
// first page (or first band for very tall pages).
func (t *Tab) ScreenshotPNGScale(scale float64) ([]byte, error) {
	if scale <= 0 {
		scale = 2
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil, fmt.Errorf("browser: no page loaded")
	}
	r := t.getRenderer()
	var pagesErr error
	var buf []byte
	var renderErr error
	t.parsed.Session.Sync(func() {
		ps, err := r.LayoutPages(t.parsed)
		if err != nil {
			pagesErr = err
			return
		}
		for _, pg := range ps {
			if band := raster.BandHeight(pg.Width, scale); band > 0 && pg.Height > band {
				ps, err = r.LayoutPagesBanded(t.parsed, band)
				if err != nil {
					pagesErr = err
					return
				}
				break
			}
		}
		fonts, err := r.Fonts()
		if err != nil {
			pagesErr = err
			return
		}
		renderErr = raster.RenderEach(ps, fonts, t.parsed.BaseDir, false, scale, func(img *image.NRGBA) error {
			if buf != nil {
				return nil // first page only
			}
			var b bytes.Buffer
			if err := png.Encode(&b, img); err != nil {
				return err
			}
			buf = b.Bytes()
			return nil
		})
	})
	if pagesErr != nil {
		return nil, pagesErr
	}
	if renderErr != nil {
		return nil, renderErr
	}
	if buf == nil {
		return nil, fmt.Errorf("browser: page produced no image")
	}
	return buf, nil
}

// ScreenshotSVG renders the current page as an SVG document and returns
// the first page's SVG bytes.
func (t *Tab) ScreenshotSVG(opts svgout.Options) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil, fmt.Errorf("browser: no page loaded")
	}
	r := t.getRenderer()
	var (
		svgs [][]byte
		err  error
	)
	t.parsed.Session.Sync(func() {
		ps, layoutErr := r.LayoutPages(t.parsed)
		if layoutErr != nil {
			err = layoutErr
			return
		}
		fonts, fontErr := r.Fonts()
		if fontErr != nil {
			err = fontErr
			return
		}
		svgs, err = svgout.Render(ps, fonts, t.parsed.BaseDir, false, opts)
	})
	if err != nil {
		return nil, err
	}
	if len(svgs) == 0 {
		return nil, fmt.Errorf("browser: page produced no SVG")
	}
	return svgs[0], nil
}

// Activate performs the default action of clicking n, after the click
// event itself has been dispatched by the caller: a submit button
// submits its form, a link navigates, a reset button resets its form.
// It reports whether a navigation (or submission attempt) happened.
// A submission that cannot be sent returns an error wrapping
// ErrUnsupportedSubmit.
func (t *Tab) Activate(n *dom.Node) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.activate(n, false)
}

// activate is Activate with t.mu held. viaLabel is set on the single
// recursion a label activation may make, so it never re-enters label lookup.
func (t *Tab) activate(n *dom.Node, viaLabel bool) (bool, error) {
	if t.parsed == nil {
		return false, fmt.Errorf("browser: no page loaded")
	}
	doc := t.parsed.Doc
	sess := t.parsed.Session
	// Classify the node inside Sync: the tree must not be read while
	// a script job may be running.
	var (
		isSubmit bool
		isReset  bool
		owner    *dom.Node
	)
	sess.Sync(func() {
		isSubmit = form.IsSubmitButton(n) && !form.Disabled(n)
		if isSubmit {
			owner = form.Owner(doc, n)
		}
		isReset = isResetButton(n)
		if isReset {
			owner = form.Owner(doc, n)
		}
	})
	// Submit button. A submit button without a form owner (a bare
	// <button> defaults to type=submit) has no submission to make:
	// browsers do nothing for it, and neither do we.
	if isSubmit {
		if owner == nil {
			return false, nil
		}
		if sess.DispatchSubmit(owner) {
			return false, nil // prevented by a submit handler
		}
		var req netload.Request
		var err error
		sess.Sync(func() {
			req, err = SubmitRequest(doc, t.loc, n, t.edits(), image.Point{})
		})
		if err != nil {
			return false, err
		}
		return true, t.navigate(req, histPush, -1, t.referrerFor(req.URL))
	}
	// Reset button: restore the form's controls to their defaults.
	if isReset {
		if owner != nil {
			sess.Sync(func() {
				resetForm(owner)
				for n := range t.files {
					if isDescendantOf(n, owner) {
						delete(t.files, n)
					}
				}
			})
		}
		return false, nil
	}
	// Link (the node itself or an ancestor anchor).
	var href, downloadName string
	var isLink, hasDownload bool
	sess.Sync(func() {
		if a := LinkTarget(n); a != nil {
			href, isLink = a.Attr["href"], true
			downloadName, hasDownload = a.Attr["download"]
		}
	})
	if isLink {
		return t.followLink(href, downloadName, hasDownload)
	}
	if viaLabel {
		return false, nil
	}
	// Label activation. This comes after the link check on purpose: an
	// <a href> inside a <label> is interactive content, which the HTML
	// spec excludes from label activation, so the link wins. A labelable
	// control clicked directly is skipped too: it has its own path, and
	// toggling here would double-toggle.
	var target *dom.Node
	var kind string
	var disabled bool
	sess.Sync(func() {
		if form.Labelable(n) {
			return
		}
		for p := n; p != nil; p = p.Parent {
			if p.Tag == "label" {
				target = form.LabeledControl(doc.Body, p)
				break
			}
		}
		if target == nil {
			return
		}
		disabled = form.Disabled(target)
		if target.Tag == "input" {
			kind = strings.ToLower(strings.TrimSpace(target.Attr["type"]))
		}
	})
	if target == nil || disabled {
		return false, nil
	}
	switch {
	case kind == "checkbox" || kind == "radio":
		// Mirror the viewer (activateLabeled in internal/viewer): the
		// labeled control receives the click event first, and a
		// preventDefault leaves its state unchanged. A state change
		// then fires input and change, as a direct click does.
		if _, prevented := sess.DispatchClick(target); prevented {
			return false, nil
		}
		sess.Sync(func() {
			before := form.Checked(target)
			form.NewState(doc).Click(target)
			if form.Checked(target) != before {
				sess.DispatchEvent("input", target)
				sess.DispatchEvent("change", target)
			}
		})
		return false, nil
	case form.IsSubmitButton(target):
		return t.activate(target, true)
	}
	// Other controls need focus, which the headless tab does not have.
	return false, nil
}

func isResetButton(n *dom.Node) bool {
	switch n.Tag {
	case "input":
		return strings.EqualFold(strings.TrimSpace(n.Attr["type"]), "reset")
	case "button":
		return strings.EqualFold(strings.TrimSpace(n.Attr["type"]), "reset")
	}
	return false
}

// isDescendantOf reports whether n is f or one of its descendants.
func isDescendantOf(n, f *dom.Node) bool {
	for p := n; p != nil; p = p.Parent {
		if p == f {
			return true
		}
	}
	return false
}

// resetForm clears the live values of every control under f, back to
// the markup defaults.
func resetForm(f *dom.Node) {
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		n.FormValue = nil
		n.FormChecked = nil
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(f)
}

// LinkTarget returns the nearest anchor element at or above n, or nil.
func LinkTarget(n *dom.Node) *dom.Node {
	for p := n; p != nil; p = p.Parent {
		if p.Tag == "a" {
			if _, ok := p.Attr["href"]; ok {
				return p
			}
		}
	}
	return nil
}

// followLink navigates to href resolved against the current page.
// hasDownload says the anchor carries a download attribute, whose value
// is downloadName: an http(s) target is then saved to disk instead of
// rendered (Issue #586).
func (t *Tab) followLink(href, downloadName string, hasDownload bool) (bool, error) {
	href = strings.TrimSpace(href)
	if href == "" {
		return false, nil
	}
	if strings.HasPrefix(href, "#") {
		// Same-document fragment jump: URL and history change, the
		// document (and its generation) does not.
		newURL := stripFrag(t.curURLValue()) + href
		t.hist.Commit(nav.Entry{URL: newURL, Doc: t.docSeq, Referrer: t.referrer}, -1)
		t.setCurURL(newURL)
		return false, nil
	}
	base := t.docBase
	if base == nil {
		base = t.base
	}
	if base != nil {
		u, err := base.Parse(href)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return false, nil
		}
		req := netload.Request{URL: u.String()}
		if hasDownload {
			req.ForceDownload = true
			req.DownloadFilename = downloadName
		}
		return true, t.navigate(req, histPush, -1, t.referrerFor(u.String()))
	}
	// Local file page.
	loc, frag, ok := nav.ResolveLink(nil, t.fileDir, href)
	if !ok {
		return false, nil
	}
	req := netload.Request{URL: "file://" + filepath.ToSlash(loc)}
	if frag != "" {
		req.URL += "#" + frag
	}
	return true, t.navigate(req, histPush, -1, t.referrerFor(req.URL))
}

// Close closes the tab: the script session stops, pending cookie
// writes flush, and the loaded page's temporary files are removed.
func (t *Tab) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	if t.parsed != nil {
		t.parsed.Session.Close()
	}
	if t.Loader != nil {
		netload.FlushPending(t.Loader.Client)
	}
	giobackend.FlushStorage()
	if t.cleanup != nil {
		t.cleanup()
	}
}

// SubmitForm submits the form f with no submitter, dispatching the
// submit event first. A prevented submit does nothing and reports
// false. It is the shared path of element.submit() and implicit
// submission (Enter in a text field with no default button).
func (t *Tab) SubmitForm(f *dom.Node) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return false, fmt.Errorf("browser: no page loaded")
	}
	if t.parsed.Session.DispatchSubmit(f) {
		return false, nil
	}
	var req netload.Request
	var err error
	t.parsed.Session.Sync(func() {
		req, err = submitForm(t.parsed.Doc, t.loc, f, t.edits())
	})
	if err != nil {
		return false, err
	}
	return true, t.navigate(req, histPush, -1, t.referrerFor(req.URL))
}

// LayoutForDisplay lays out the current document for the visible
// automation window. It runs the layout inside the page session's
// Sync so it cannot race page scripts, and reports false when no
// page is loaded (or the layout fails).
func (t *Tab) LayoutForDisplay(r *giobackend.Renderer) (*giobackend.Document, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil, false
	}
	var (
		doc *giobackend.Document
		err error
	)
	t.parsed.Session.Sync(func() { doc, err = r.Layout(t.parsed) })
	if err != nil || doc == nil {
		return nil, false
	}
	return doc, true
}
