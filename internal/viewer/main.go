//go:build browser

// viewer は html2pdf-go のレイアウト結果を Gio のベクター描画で表示する
// ブラウザ本体です（asagao browser）。ローカルファイルと http/https のページを開けます。
// リンクはクリックでき、外部リンクへは実際に遷移します（履歴は Alt+Left で戻る）。
// 文書内リンク（#id）はその位置へスクロールします。
//
// browser タグ付きでのみビルドします。Gio のプラットフォーム依存コード
// （Vulkan ヘッダー等）を、通常の go test ./... から切り離すためです。
// タグなしでは run_stub.go の Run がエラーを返すだけです。
package viewer

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/asagao-browser/internal/appconfig"
	"github.com/kujirahand/asagao-browser/internal/clog"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/fontfetch"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/nav"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/syslocale"
	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// loader は全ページ読み込みで共有する Loader です。クッキーの永続化と HTTP
// キャッシュを使い、どちらかの保存先を用意できなければ、その機能だけ無効にして続けます。
var loader = newLoader()

// renderer is shared by all loads and JS-triggered re-layouts, so the
// font set is built once for the whole viewer session.
var renderer = newViewerRenderer()

// newViewerRenderer opts the browser in to the embedded-font rescue
// (Issue #339); gao and the library keep failing fast without fonts.
func newViewerRenderer() *giobackend.Renderer {
	r := giobackend.NewRenderer()
	r.SetFontFallback(embeddedFontSet)
	return r
}

// jsCh receives the Parsed whose scripts ran a job (timer or event) and
// may have changed the DOM; the frame loop re-lays it out.
var jsCh = make(chan *giobackend.Parsed, 1)

// winRef is the window, for invalidating from the JS job callback.
var winRef *app.Window

// reusedClick returns the gesture.Click a previous click target used
// for node n, or a fresh one when reuse has none. A press and a
// release can straddle the relayout a script job causes (a mousedown
// handler, a timer): if the rebuilt target got a new gesture.Click,
// the release would land on an object that never saw the press and
// the click would be silently lost (Issue #727). The generic element
// path already keeps its press state across rebuilds for the same
// reason (see the st.press note in rebuild).
func reusedClick(reuse map[*dom.Node]*gesture.Click, n *dom.Node) *gesture.Click {
	if c, ok := reuse[n]; ok && c != nil {
		return c
	}
	c := new(gesture.Click)
	if reuse != nil {
		reuse[n] = c
	}
	return c
}

// clickMemo returns a working map for one build*Clicks pass, seeded
// from the previous targets' clicks. Memoizing into it (reusedClick)
// makes every area of the same node in a single build share one
// gesture.Click: a link split into several line or page fragments
// would otherwise get one Click per fragment on the first build and
// silently drop all but the last on the next rebuild.
func clickMemo(reuse map[*dom.Node]*gesture.Click) map[*dom.Node]*gesture.Click {
	m := make(map[*dom.Node]*gesture.Click, len(reuse))
	for n, c := range reuse {
		m[n] = c
	}
	return m
}

// buildLinkClicks collects the clickable links of a laid-out document.
// reuse carries the previous targets' gesture.Click objects by node
// (nil on a fresh load); see reusedClick.
func buildLinkClicks(doc *giobackend.Document, reuse map[*dom.Node]*gesture.Click) []*linkClick {
	memo := clickMemo(reuse)
	var out []*linkClick
	for pi, p := range doc.Pages {
		for _, l := range p.Links {
			out = append(out, &linkClick{click: reusedClick(memo, l.Node), page: pi, link: l})
		}
	}
	return out
}

func newLoader() *netload.Loader {
	var c *http.Client
	p, err := netload.DefaultCookiePath()
	if err == nil {
		c, err = netload.NewPersistentClient(p)
	}
	if err != nil {
		clog.NewAuto(os.Stderr).Warnf("cookie persistence disabled: %v\n", err)
		c = netload.NewClient()
	}
	dir, err := netload.DefaultCacheDir()
	if err == nil {
		err = netload.WithCache(c, dir)
	}
	if err != nil {
		clog.NewAuto(os.Stderr).Warnf("http cache disabled: %v\n", err)
	}
	giobackend.SetHTTPClient(c)
	dlDir, err := appconfig.ResolveDownloadDir()
	if err != nil {
		clog.NewAuto(os.Stderr).Warnf("download directory configuration: %v\n", err)
		dlDir = ""
	}
	blocking, err := appconfig.ResolveScriptBlocking()
	if err != nil {
		clog.NewAuto(os.Stderr).Warnf("script blocking configuration: %v\n", err)
		blocking = appconfig.ScriptBlocking{}
	}
	return &netload.Loader{Client: c, DownloadDir: dlDir, AllowDownloads: true, ScriptBlocker: netload.NewScriptBlocker(blocking.BlockTracking, blocking.Domains)}
}

type linkClick struct {
	click *gesture.Click
	page  int
	link  hlayout.Link
	// mods は直近のクリックの修飾キー。Cmd/Ctrl 付きなら新しいタブで開く。
	mods key.Modifiers
}

// loadedPage is one fully loaded document, ready to display.
type loadedPage struct {
	doc        *giobackend.Document
	parsed     *giobackend.Parsed
	jobsAtLoad int64
	clicks     []*linkClick
	base       *url.URL // page URL for web pages, nil for local files
	docBase    *url.URL // <base href> document base URL, nil when the page has none
	fileDir    string   // directory of the file for local pages
	localPath  string   // file the engine parsed: the page itself, or netload's localized copy
	linkDir    string   // directory a local page's <base href> points at, "" for fileDir
	cleanup    func()
	loc        string // canonical location (URL or absolute file path)
	source     string // raw text source of the page (empty for binary responses)
	hasSource  bool   // whether source holds text for this page
	frag       string // fragment to jump to after loading, "" for none
	goIndex    int    // history index to adopt on success; -1 pushes a new entry
	replace    bool   // script-driven replace navigation (location.replace / reload): swap the current entry
	err        error
	// anchors describes the elements for keeping the reading position
	// across a swap; nil for a page that had no previews.
	anchors anchorIndex
	preview bool // a preview of a page still loading (Issue #989): no scripts, forms do nothing

	consoleLogs *consoleLog
	jsEnabled   bool // whether this page's session can run JavaScript

	// Deferred images (Issue #358): fetchDeferred downloads one
	// deferred <img loading=lazy> on demand; nil for non-web pages.
	deferred      []string
	fetchDeferred func(string) (string, error)
}

// loadLocation loads loc (an http/https URL or a file path) into a
// renderable document. Web pages are localized by netload first.
func loadLocation(loc, frag string, goIndex int) loadedPage {
	return loadRequest(loc, nil, netload.CacheDefault, frag, goIndex)
}

type loadOptions struct {
	req             *netload.Request
	mode            netload.CacheMode
	frag            string
	goIndex         int
	preloadedSource *string
	historyEntries  []nav.Entry
	historyIndex    int
	// storage is the Web Storage of the tab the page loads in (Issue
	// #399): local areas are shared, session areas belong to the tab.
	// nil means the shared default store.
	storage *webstorage.Store
	// onPartial receives the page while it is still loading; nil for
	// none. See netload.Request.OnPartial.
	onPartial func(netload.Partial)
}

// loadRequest is loadLocation with an optional request for http(s) pages
// (a form submission). A nil req means a plain GET of loc. mode applies to
// every request of the load, the page and its subresources.
func loadRequest(loc string, req *netload.Request, mode netload.CacheMode, frag string, goIndex int) loadedPage {
	return loadWithOptions(loc, loadOptions{req: req, mode: mode, frag: frag, goIndex: goIndex, historyIndex: -1})
}

func loadRequestWithSource(loc string, req *netload.Request, mode netload.CacheMode, frag string, goIndex int, preloadedSource *string) loadedPage {
	return loadWithOptions(loc, loadOptions{req: req, mode: mode, frag: frag, goIndex: goIndex, preloadedSource: preloadedSource, historyIndex: -1})
}

// noteResourceIssues records subresource load problems in the page's
// console log, so the debug dialog shows them next to the script output
// (they also go to standard output in loadWithOptions).
func noteResourceIssues(lp *loadedPage, failed, skipped []string) {
	if lp.consoleLogs == nil {
		return
	}
	for _, f := range failed {
		lp.consoleLogs.add("error", "resource failed: "+f)
	}
	for _, s := range skipped {
		lp.consoleLogs.add("warn", "resource skipped: "+s)
	}
}

func loadWithOptions(loc string, opt loadOptions) loadedPage {
	lp := loadedPage{loc: loc, frag: opt.frag, goIndex: opt.goIndex}
	// The console log exists on every page so the debug dialog's menu
	// (lint, page info, clear) also works on pages where JavaScript
	// cannot run; it is created up front so resource load failures
	// during this load can already be recorded. jsEnabled records
	// whether the JS input may be used.
	lp.consoleLogs = new(consoleLog)
	if lp.frag == "" && (strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://")) {
		if i := strings.Index(loc, "#"); i >= 0 {
			lp.frag = loc[i+1:]
			loc = loc[:i]
			lp.loc = loc
		}
	}
	var dynamicMask func(string) string
	var path string
	var internalPageURL *url.URL
	runJS := true
	if isViewSourceLoc(loc) {
		target := viewSourceTarget(loc)
		p, pageURL, cleanup, err := prepareSourcePage(target, opt.preloadedSource, opt.mode)
		if err != nil {
			lp.err = err
			return lp
		}
		path = p
		internalPageURL = pageURL
		lp.loc = viewSourcePrefix + target
		lp.cleanup = cleanup
		runJS = false
	} else if isBlankLoc(loc) {
		p, cleanup, err := prepareBlankPage()
		if err != nil {
			lp.err = err
			return lp
		}
		path = p
		internalPageURL = &url.URL{Scheme: "about", Opaque: "blank"}
		lp.loc = blankPageLoc
		lp.cleanup = cleanup
		runJS = false
	} else if isStartLoc(loc) {
		p, cleanup, err := prepareStartPage()
		if err != nil {
			lp.err = err
			return lp
		}
		path = p
		internalPageURL = &url.URL{Scheme: "asagao", Opaque: "start"}
		lp.loc = startPageLoc
		lp.cleanup = cleanup
		runJS = false
		if src, ok, err := readLocalSource(p); err == nil && ok {
			lp.source = src
			lp.hasSource = true
		}
	} else if isHistoryLoc(loc) {
		p, pageURL, cleanup, err := prepareHistoryPage(opt.historyEntries, opt.historyIndex)
		if err != nil {
			lp.err = err
			return lp
		}
		path = p
		internalPageURL = pageURL
		lp.loc = historyPageLoc
		lp.cleanup = cleanup
		runJS = false
		if src, ok, err := readLocalSource(p); err == nil && ok {
			lp.source = src
			lp.hasSource = true
		}
	} else if isBookmarksLoc(loc) {
		p, pageURL, cleanup, err := prepareBookmarksPage(loc, opt.req != nil)
		if err != nil {
			lp.err = err
			return lp
		}
		path = p
		internalPageURL = pageURL
		lp.loc = bookmarksPageLoc
		lp.cleanup = cleanup
		if src, ok, err := readLocalSource(p); err == nil && ok {
			lp.source = src
			lp.hasSource = true
		}
	} else if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		r := netload.Request{URL: loc}
		if opt.req != nil {
			r = *opt.req
		}
		r.Cache = opt.mode
		// The viewer defers <img loading=lazy> and fetches each one
		// when scrolling nears it (Issue #358). The render/PDF paths
		// keep the eager default, so their output is unchanged.
		r.LazyImages = true
		r.OnPartial = opt.onPartial
		nd, err := loader.Load(context.Background(), r)
		if err != nil {
			lp.err = err
			return lp
		}
		path = nd.Path
		dynamicMask = nd.DynamicMask
		if nd.StatusCode >= 400 {
			// An error page rendered anyway (Issue #304): say so in
			// the log, the page itself is shown as delivered (or as
			// the generated status page for an empty body).
			fmt.Printf("HTTP STATUS %d %s\n", nd.StatusCode, nd.Base)
		}
		if nd.Downloaded != nil {
			fmt.Printf("DOWNLOADED %s -> %s\n", nd.Downloaded.Filename, nd.Downloaded.Path)
		}
		lp.base = nd.Base
		lp.docBase = nd.DocBase
		lp.loc = nd.Base.String()
		lp.source = nd.Source
		lp.hasSource = nd.Source != ""
		lp.cleanup = nd.Cleanup
		lp.deferred = nd.Deferred
		lp.fetchDeferred = nd.FetchDeferred
		for _, f := range nd.Failed {
			clog.NewAuto(os.Stdout).Errorf("RESOURCE FAILED %s\n", f)
		}
		for _, s := range nd.Skipped {
			clog.NewAuto(os.Stdout).Warnf("RESOURCE SKIPPED %s\n", s)
		}
		noteResourceIssues(&lp, nd.Failed, nd.Skipped)
	} else {
		abs, err := filepath.Abs(loc)
		if err != nil {
			lp.err = err
			return lp
		}
		path = abs
		lp.loc = abs
		lp.fileDir = filepath.Dir(abs)
		if src, ok, err := readLocalSource(abs); err == nil && ok {
			lp.source = src
			lp.hasSource = true
		}
	}
	// Scripts see the page's real URL (with the fragment) as location,
	// not the local file netload rewrote it to. Local files get nil,
	// which ParseFileAt turns into the file: URL.
	pageURL := internalPageURL
	if lp.base != nil {
		u := *lp.base
		u.Fragment, u.RawFragment = lp.frag, ""
		pageURL = &u
	}
	var onLog func(string, string)
	if runJS && scripting.New().Enabled() {
		lp.jsEnabled = true
		add := lp.consoleLogs.add
		lg := clog.NewAuto(os.Stderr)
		onLog = func(level, text string) {
			add(level, text)
			if level == "error" {
				lg.Errorf("console.error: %s\n", text)
			}
		}
	}
	lp.localPath = path
	parsed, err := giobackend.ParseFileAtWithStorage(path, pageURL, runJS, onLog, opt.storage)
	if err != nil {
		if lp.cleanup != nil {
			lp.cleanup()
		}
		lp.err = err
		return lp
	}
	parsed.Session.Sync(func() { parsed.Doc.DynamicMask = dynamicMask })
	// Lay out on the session's loop goroutine, so a timer callback
	// cannot mutate the DOM in the middle of the layout.
	var doc *giobackend.Document
	parsed.Session.Sync(func() {
		doc, err = renderer.LayoutRecordingBoxes(parsed)
		if opt.onPartial != nil && lp.base != nil {
			lp.anchors = newAnchorIndex(parsed.Doc)
		}
	})
	if err != nil {
		parsed.Session.Close()
		if lp.cleanup != nil {
			lp.cleanup()
		}
		lp.err = err
		return lp
	}
	lp.parsed = parsed
	lp.jobsAtLoad = parsed.Session.DirtyJobs()
	lp.doc = doc
	lp.clicks = buildLinkClicks(doc, nil)
	lp.applyLocalBase(parsed.Doc)
	return lp
}

// applyLocalBase records what a local file's <base href> points at:
// an http(s) URL becomes the document base URL, a file path becomes
// the directory relative links resolve against. Web pages get their
// document base from netload instead.
func (lp *loadedPage) applyLocalBase(doc *dom.Document) {
	if lp.base != nil || lp.docBase != nil || doc == nil {
		return
	}
	href := doc.BaseHref()
	if href == "" {
		return
	}
	u, err := url.Parse(href)
	if err != nil {
		return
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		lp.docBase = u
		return
	}
	if u.Scheme != "" && u.Scheme != "file" {
		return
	}
	// Interpret the path exactly as localBaseDir in giobackend
	// does for subresources: the parsed path, so a query or
	// fragment is not mistaken for file name characters and
	// percent-escapes are decoded; a value not ending in "/"
	// names a file, and its directory is the base.
	p := u.Path
	// Decide before joining: Join cleans the trailing slash away.
	isDir := strings.HasSuffix(p, "/")
	if !filepath.IsAbs(p) {
		p = filepath.Join(lp.fileDir, p)
	}
	if !isDir {
		p = filepath.Dir(p)
	}
	lp.linkDir = filepath.Clean(p)
}

// linkTarget returns the base URL and directory that relative links
// on this page resolve against, honoring a <base href>.
func (lp *loadedPage) linkTarget() (*url.URL, string) {
	if lp.docBase != nil {
		return lp.docBase, ""
	}
	if lp.base != nil {
		return lp.base, ""
	}
	if lp.linkDir != "" {
		return nil, lp.linkDir
	}
	return nil, lp.fileDir
}

// Run opens the browser window on the first element of args (a file or an
// http/https URL; with no argument it opens the start page, Issue #405).
// It must be called on the main goroutine (Gio's app.Main), and the
// process exits when the window closes.
func Run(args []string, kiosk bool) error {
	// viewerMetrics はプロセス全体で共有されるため、セッションの開始時に
	// 前回分の値が終了時レポートへ混ざらないようリセットする（Issue #495 段階D）。
	resetViewerMetrics()
	configPath, err := defaultFontConfigPath()
	if !kiosk && err == nil {
		configured, modeErr := readKioskMode(configPath)
		if modeErr != nil {
			fmt.Fprintf(os.Stderr, "browser mode configuration: %v\n", modeErr)
		}
		kiosk = configured
	}
	if err == nil {
		var families map[string]string
		var localeLanguage string
		families, err = readFontConfig(configPath)
		if err == nil {
			localeLanguage, err = readLocaleLanguage(configPath)
		}
		if err == nil {
			lang := syslocale.Detect(localeLanguage)
			table, tableErr := fontdefaults.Embedded()
			if tableErr != nil {
				fmt.Fprintf(os.Stderr, "font configuration: %v\n", tableErr)
			} else {
				renderer.SetFontDefaults(table, lang, localeLanguage != "")
				// Downloaded fallback fonts are searched last (Issue #340).
				var fetcher fontfetch.Fetcher
				renderer.SetExtraFontDirs(fetcher.InstalledDirs(table))
			}
			renderer.SetFontFamilies(families)
			if table != nil {
				// An invalid [fallback-fonts] value is reported and treated
				// as "off" (safe side). The download runs in the background
				// and applies from the next start.
				mode, modeErr := readFallbackFontDownload(configPath)
				if modeErr != nil {
					fmt.Fprintf(os.Stderr, "font configuration: %v; automatic font download is off\n", modeErr)
					mode = "off"
				}
				startFallbackFontFetch(table, lang, mode)
			}
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "font configuration: %v\n", err)
	}

	// Decode images asynchronously off the frame loop (Issue #495 stage B).
	// When a decode finishes, invalidating the window schedules a frame so
	// pollDecodedImages / RefreshDecodedImages can re-record affected bands.
	renderer.SetAsyncImages(true)
	renderer.SetImageDecodeNotify(func() {
		if winRef != nil {
			winRef.Invalidate()
		}
	})

	// The configured User-Agent (Issue #393) applies to page loads and
	// to script sessions. A broken configuration is reported and the
	// default User-Agent is used. Both targets are set even when the
	// resolved value is "" so no earlier value can survive.
	{
		var ua string
		var uaErr error
		if configPath != "" {
			ua, uaErr = appconfig.ResolveUserAgentAt(configPath)
		} else {
			ua, uaErr = appconfig.ResolveUserAgent()
		}
		if uaErr != nil {
			fmt.Fprintf(os.Stderr, "user agent configuration: %v\n", uaErr)
			ua = ""
		}
		loader.UserAgent = ua
		giobackend.SetUserAgent(ua)
	}

	// [locale] language drives Accept-Language and navigator.language(s)
	// (Issue #458). An unreadable configuration was already reported
	// above for the font settings; fall back to environment detection.
	{
		var localeLanguage string
		if configPath != "" {
			localeLanguage, _ = readLocaleLanguage(configPath)
		}
		langs := scripting.ResolveLanguages(localeLanguage)
		loader.AcceptLanguage = scripting.AcceptLanguageHeader(langs)
		giobackend.SetLanguages(langs)
	}

	if scripting.New().Enabled() {
		fmt.Fprintln(os.Stderr, "JS: enabled")
	} else {
		fmt.Fprintln(os.Stderr, "JS: disabled (build with -tags 'novulkan browser asagao_js' to enable)")
	}
	loc := startPageLoc
	if len(args) > 0 {
		loc = args[0]
	}
	visits = openVisits(configPath)
	storage := giobackend.DefaultStorage().SessionScope()
	// A web page loads in the open window, which shows its progress
	// (Issue #989). Anything else is local and quick.
	first := loadedPage{loc: loc}
	if !isWebLoc(loc) {
		first = loadWithOptions(loc, loadOptions{mode: netload.CacheDefault, goIndex: -1, historyEntries: visitEntries(), historyIndex: -1, storage: storage})
		if first.err != nil {
			fmt.Fprintln(os.Stderr, "load:", first.err)
			os.Exit(1)
		}
	}
	go func() {
		w := new(app.Window)
		w.Option(app.Title(first.loc), app.Size(unit.Dp(900), unit.Dp(700)))
		if kiosk {
			w.Option(kioskWindowMode().Option())
		}
		runErr := run(w, first, storage, kiosk)
		reportMissingGlyphs(os.Stderr, renderer.MissingGlyphRunes())
		reportSessionMetrics(os.Stderr, renderer)
		if runErr != nil {
			fmt.Fprintln(os.Stderr, runErr)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
	return nil
}

// isWebLoc reports whether loc is an http(s) URL.
func isWebLoc(loc string) bool {
	return strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://")
}

// reportMissingGlyphs prints one notice to w when the session showed
// characters the fonts could not draw (missing glyphs, shown as
// tofu), naming the distinct characters involved. It runs once,
// after the window has closed, so it never disturbs browsing, and
// it does not change the exit code (Issue #434, #491).
func reportMissingGlyphs(w io.Writer, runes []rune) {
	if len(runes) == 0 {
		return
	}
	const maxListed = 10
	shown := runes
	if len(shown) > maxListed {
		shown = shown[:maxListed]
	}
	parts := make([]string, len(shown))
	for i, r := range shown {
		parts[i] = fmt.Sprintf("U+%04X %q", r, r)
	}
	notice := "asagao: some characters could not be displayed and were shown as tofu (the font has no glyph for them): " + strings.Join(parts, ", ")
	if rest := len(runes) - len(shown); rest > 0 {
		notice += fmt.Sprintf(", ... and %d more", rest)
	}
	fmt.Fprintln(w, notice)
}

// scriptNavReq is a navigation requested by a page script.
type scriptNavReq struct {
	url     string
	replace bool
	reload  bool   // location.reload(): 読み込みはキャッシュを再検証する
	gen     uint64 // 要求を出したページの世代（browserState.navGen）
}

// scriptSubmitReq is a form submission requested by a page script with
// form.submit() or form.requestSubmit(). submitter is non-nil only for
// requestSubmit(submitter).
type scriptSubmitReq struct {
	form      *dom.Node
	submitter *dom.Node
	gen       uint64 // 要求を出したページの世代（browserState.navGen）
}

type sameDocReq struct {
	ev  scripting.SameDocNavigation
	gen uint64
	doc int
}

const (
	// navLoopMax is how many automatic navigations are allowed within
	// navLoopWindow before the guard trips.
	navLoopMax    = 5
	navLoopWindow = 10 * time.Second
	// navLoopCooldown is how long automatic navigations are suppressed once
	// the guard has tripped.
	navLoopCooldown = 5 * time.Second
)

// navLoopGuard stops automatic navigation in a tight loop (for
// example a reload on every load): more than navLoopMax automatic navigations
// within navLoopWindow suppress further ones for navLoopCooldown. It is used
// only from the frame loop, so it needs no locking. The zero value is ready.
type navLoopGuard struct {
	times           []time.Time
	suppressedUntil time.Time
}

// reset clears the recorded navigations and any suppression. User-initiated
// navigations call it so a tripped guard does not outlive the user's action.
func (g *navLoopGuard) reset() {
	g.times = nil
	g.suppressedUntil = time.Time{}
}

// allow reports whether an automatic navigation at now may proceed, and records
// it if so.
func (g *navLoopGuard) allow(now time.Time) bool {
	if now.Before(g.suppressedUntil) {
		return false
	}
	kept := g.times[:0]
	for _, t := range g.times {
		if now.Sub(t) < navLoopWindow {
			kept = append(kept, t)
		}
	}
	g.times = kept
	if len(g.times) >= navLoopMax {
		g.times = nil
		g.suppressedUntil = now.Add(navLoopCooldown)
		return false
	}
	g.times = append(g.times, now)
	return true
}

// browserState is the mutable display state: the current page plus
// navigation history.
type browserState struct {
	clipboard       pageClipboard
	page            loadedPage
	byPage          map[int][]*linkClick
	pinViews        []pinView
	pinDoc          *giobackend.Document
	pinMaps         []map[*dom.Node]*hlayout.Pin
	hist            *nav.History
	loading         bool
	widgets         []*controlWidget
	checks          *form.State
	checkables      []*checkClick
	submits         []*submitClick
	buttons         []*btnClick
	buttonFlashNode *dom.Node
	// pendingSubmitTarget is the effective target of the submission
	// trySubmit last built (Issue #176); the frame loop reads it
	// right after pollSubmits / pollLabels returns the request.
	pendingSubmitTarget string
	// pendingImplicitSubmit is the text field in which Enter was pressed
	// (Issue #522). pollEdits records it; the frame loop consumes it via
	// pollImplicitSubmit.
	pendingImplicitSubmit *dom.Node
	buttonFlashAt         time.Time
	summaries             []*summaryClick
	// frameActivated holds the elements a click already acted on in
	// the current frame (links, labels, controls), reset before the
	// click polls of every frame.
	frameActivated map[*dom.Node]bool
	ranges         []*rangeWidget
	rangeDrags     map[*dom.Node]*rangeDrag // ドラッグ状態。再レイアウトをまたいで残す
	labels         []*labelClick
	// Generic element pointer input (Issue #286): one pass-through
	// pointer area per page, the element boxes to hit-test against,
	// the press in progress, and the element keyboard input goes to.
	selection         textSelection
	ctxMenu           contextMenuState // 右クリックメニューと情報パネル (Issue #784)。rebuild では閉じない
	selectionReleases []selectionRelease
	selectionClick    selectionClick
	elemAreas         []*elemArea
	elemBoxes         []giobackend.ElementBox
	press             *pressState
	focusNode         *dom.Node
	jobsLaidOut       int64
	viewport          viewportTracker // ウィンドウ幅の変化のデバウンス (Issue #347)
	selects           []*selectWidget
	open              *selectWidget // ドロップダウンが開いている select。無ければ nil
	rows              []*optionRow  // 開いているドロップダウンの行
	dismiss           *gesture.Click
	toolbar           *toolbarState
	scriptNavMu       sync.Mutex
	// scriptNavReq is the latest navigation requested by a page script.
	// A newer request supersedes an older one that has not run yet, as
	// in a browser; it is consumed by the frame loop when no load is in
	// flight.
	scriptNavReq *scriptNavReq
	// userNavReq is the latest navigation a user action (a link
	// click, a form submission, the address bar) requested while a
	// load was in flight (Issue #727). It is kept instead of dropped
	// and run by pollNavigation as soon as the load finishes; only
	// the latest request is kept, as with scriptNavReq. User actions
	// and pollNavigation all run on the frame loop, so no mutex is
	// needed here.
	userNavReq *queuedNav
	// scriptSubmitReq is the latest form submission requested by a page
	// script, guarded by scriptNavMu and tagged with navGen like
	// scriptNavReq. The frame loop consumes it when no load is in flight.
	scriptSubmitReq *scriptSubmitReq
	// navGen is the generation of the current page, incremented on every
	// apply; requests tagged with an older generation are stale and
	// discarded.
	navGen uint64
	docSeq int
	curDoc int

	sameDocMu    sync.Mutex
	sameDocQueue []sameDocReq

	// 表示中の JavaScript ダイアログ (Issue #308)。JS スレッドが
	// showDialog で登録し、フレーム側が layoutDialog で応答する。
	dialogMu       sync.Mutex
	dialog         *dialogState
	dialogAnswered bool // 直近のフレームでダイアログに応答したか

	fragScroll    string
	hasFragScroll bool
	displayURL    string

	// Automatic navigation is owned by the frame loop.
	navGuard navLoopGuard
	refresh  *scheduledRefresh

	// lazy は、このページの遅延画像の追跡状態 (Issue #358)。
	lazy *lazyTracker

	// タブ単位の表示状態 (Issue #399)。
	// storage は、このタブのページが使う Web Storage。sessionStorage は
	// タブごと、localStorage はオリジンごとに共有する。
	storage *webstorage.Store
	// loadErr は、最初のページの読み込みに失敗したときのエラー。
	// ページが無いタブのページ領域に表示する。
	loadErr error
	// navCh は、このタブの読み込み結果を受け取る。
	navCh chan loadedPage
	// previews は読み込み中のページのプレビューを受け取る (Issue #989)。
	previews *previewSink
	// swapDeferred は、ポインターが離されるのを待っているページがあること。
	swapDeferred bool
	// fragPos はフラグメントへ移動した直後のスクロール位置。fragJump は
	// その記録待ち。プレビューから差し替えるときに、利用者が動かした
	// かどうかの判定に使う。
	fragPos  layout.Position
	fragJump bool
	// scroll はページ一覧のスクロール位置、sb はそのスクロールバー。
	scroll widget.List
	wheel  wheelScroll // ホイール1ノッチの換算 (Issue #469)
	sb     *smartScrollbar
	// pending は次のフレームでスクロールする文書内の位置。
	pending *giobackend.Target
	lastK   float32
	// active は、このタブが前面のタブかどうか。ツールバーの URL 欄と
	// ウィンドウタイトルは前面のタブだけが書き換える。
	active bool
	// tabClick / tabClose はタブバー上のこのタブの見出しと × ボタン。
	tabClick, tabClose gesture.Click
}

// newTabState returns the state of a new, empty tab sharing toolbar.
func newTabState(toolbar *toolbarState) *browserState {
	st := &browserState{
		hist:    nav.NewHistory(),
		toolbar: toolbar,
		storage: giobackend.DefaultStorage().SessionScope(),
		navCh:   make(chan loadedPage, 1),
		sb:      new(smartScrollbar),
		lastK:   1,
	}
	st.scroll.Axis = layout.Vertical
	return st
}

// beginNavGeneration starts a new page generation: it drops any pending
// script navigation request (it came from the page being replaced) and
// returns the generation the new page's session must tag its requests with.
func (st *browserState) beginNavGeneration() uint64 {
	st.scriptNavMu.Lock()
	defer st.scriptNavMu.Unlock()
	st.navGen++
	st.scriptNavReq = nil
	st.scriptSubmitReq = nil
	return st.navGen
}

// offerScriptSubmit stores req as the pending script form submission; the
// latest request wins, and one from a replaced page is rejected.
func (st *browserState) offerScriptSubmit(req scriptSubmitReq) {
	st.scriptNavMu.Lock()
	defer st.scriptNavMu.Unlock()
	if req.gen != st.navGen {
		return
	}
	st.scriptSubmitReq = &req
}

// takeScriptSubmit removes and returns the pending script form
// submission, or nil if there is none or it was made by a replaced page.
func (st *browserState) takeScriptSubmit() *scriptSubmitReq {
	st.scriptNavMu.Lock()
	defer st.scriptNavMu.Unlock()
	req := st.scriptSubmitReq
	st.scriptSubmitReq = nil
	if req == nil || req.gen != st.navGen {
		return nil
	}
	return req
}

// offerScriptNav stores req as the pending script navigation; the latest
// request wins. A request from a replaced page (an older generation) is
// rejected here, not just when taken, so it cannot overwrite a valid
// request the current page already stored.
func (st *browserState) offerScriptNav(req scriptNavReq) {
	st.scriptNavMu.Lock()
	defer st.scriptNavMu.Unlock()
	if req.gen != st.navGen {
		return
	}
	st.scriptNavReq = &req
}

// takeScriptNav removes and returns the pending script navigation request,
// or nil if there is none or it was made by a replaced page.
func (st *browserState) takeScriptNav() *scriptNavReq {
	st.scriptNavMu.Lock()
	defer st.scriptNavMu.Unlock()
	req := st.scriptNavReq
	st.scriptNavReq = nil
	if req == nil || req.gen != st.navGen {
		return nil
	}
	return req
}

func splitFragLoc(raw string) (loc, frag string) {
	u, err := url.Parse(raw)
	if err != nil {
		return raw, ""
	}
	switch u.Scheme {
	case "file":
		return u.Path, u.Fragment
	case "http", "https":
		frag = u.Fragment
		u.Fragment = ""
		return u.String(), frag
	default:
		return raw, ""
	}
}

// displayLoc is the address-bar form of a location. A local file is
// kept as an absolute path internally; it is shown as a file:// URL so
// the bar says it is a local file (Issue #406). Display only.
func displayLoc(loc, frag string) string {
	if filepath.IsAbs(loc) {
		return historyFileURL(loc, frag)
	}
	if frag != "" {
		return loc + "#" + frag
	}
	return loc
}

func (st *browserState) offerSameDoc(req sameDocReq) {
	st.sameDocMu.Lock()
	st.sameDocQueue = append(st.sameDocQueue, req)
	st.sameDocMu.Unlock()
}

func (st *browserState) drainSameDoc() []sameDocReq {
	st.sameDocMu.Lock()
	defer st.sameDocMu.Unlock()
	q := st.sameDocQueue
	st.sameDocQueue = nil
	return q
}

// pageTitle is the window title for a loaded page: the document's
// <title> when it has one, else the location itself.
func pageTitle(lp loadedPage) string {
	if lp.doc != nil && lp.doc.DOM != nil {
		if t := strings.TrimSpace(lp.doc.DOM.Title); t != "" {
			return t
		}
	}
	return lp.loc
}

func (st *browserState) apply(lp loadedPage) {
	st.clipboard.resetPage()
	// Leaving a page discards its session: pending timers never fire.
	// A dialog still open on the old page is dismissed first, so the
	// script thread blocked in it can finish and let Close proceed.
	st.cancelDialog()
	st.closeContextMenu()
	if st.page.parsed != nil && st.page.parsed != lp.parsed {
		st.page.parsed.Session.Close()
	}
	if st.page.cleanup != nil {
		st.page.cleanup()
	}
	fromPreview := st.page.preview
	st.page = lp
	if lp.parsed != nil {
		st.lazy = newLazyTracker(lp.parsed.Doc, lp.deferred, lp.fetchDeferred)
		st.lazy.notify = func() {
			if winRef != nil {
				winRef.Invalidate()
			}
		}
	} else {
		st.lazy = nil
	}
	if lp.preview {
		st.refresh = nil
	} else {
		st.armMetaRefresh(time.Now())
	}
	st.buttonFlashNode = nil
	st.press = nil // a press never carries over to another document
	gen := st.beginNavGeneration()
	st.docSeq++
	seq := st.docSeq
	st.curDoc = seq
	if lp.parsed != nil {
		p := lp.parsed
		st.clipboard.bind(p.Session)
		p.Session.SetOnJobDone(func() {
			select {
			case jsCh <- p:
			default:
			}
			if winRef != nil {
				winRef.Invalidate()
			}
		})
		p.Session.SetOnNavigate(func(u string, replace, reload bool) {
			st.offerScriptNav(scriptNavReq{url: u, replace: replace, reload: reload, gen: gen})
			if winRef != nil {
				winRef.Invalidate()
			}
		})
		p.Session.SetOnSubmitForm(func(f, submitter *dom.Node) {
			st.offerScriptSubmit(scriptSubmitReq{form: f, submitter: submitter, gen: gen})
			if winRef != nil {
				winRef.Invalidate()
			}
		})
		p.Session.SetDialogHandler(scripting.DialogHandlerFunc(func(req scripting.DialogRequest) (string, bool) {
			return st.showDialog(req, gen)
		}))
		p.Session.SetOnSameDocNavigate(func(ev scripting.SameDocNavigation) {
			st.offerSameDoc(sameDocReq{ev: ev, gen: gen, doc: seq})
			if winRef != nil {
				winRef.Invalidate()
			}
		})
	}
	st.jobsLaidOut = lp.jobsAtLoad
	st.rebuild()
	st.checks = form.NewState(lp.doc.DOM)
	// 履歴は、読み込みが成功したここで初めて確定する。
	// 失敗したら表示中のページとインデックスはそのまま残る。
	shownURL := st.displayURL
	st.displayURL = displayLoc(lp.loc, lp.frag)
	title := pageTitle(lp)
	if lp.goIndex < 0 && !lp.preview {
		// 戻る・進む・再読み込みは新しい訪問として数えない。
		visits.Add(lp.loc, lp.frag, title, time.Now())
	}
	st.commitHistory(lp, title, fromPreview)
	if !fromPreview || st.displayURL != shownURL {
		// Otherwise keep what the user may have typed since the preview.
		st.syncURLBar()
	}
	if st.active && winRef != nil {
		winRef.Option(app.Title(pageTitle(lp)))
	}
	kind := "LOADED"
	if lp.preview {
		kind = "PREVIEW"
	}
	fmt.Printf("%s %q pages=%d\n", kind, lp.loc, len(lp.doc.Pages))
}

func (st *browserState) applySameDoc(req sameDocReq) {
	if req.gen != st.navGen || req.doc != st.curDoc {
		return
	}
	loc, frag := splitFragLoc(req.ev.URL)
	switch {
	case req.ev.Delta != 0:
		target := st.hist.Index() + req.ev.Delta
		if _, ok := st.hist.At(target); ok {
			st.hist.Commit(nav.Entry{}, target)
		} else {
			return
		}
	case req.ev.Replace:
		st.hist.CommitReplace(nav.Entry{URL: loc, Title: pageTitle(st.page), Frag: frag, Doc: st.curDoc})
	default:
		visits.Add(loc, frag, pageTitle(st.page), time.Now())
		st.hist.Commit(nav.Entry{URL: loc, Title: pageTitle(st.page), Frag: frag, Doc: st.curDoc}, -1)
	}
	st.displayURL = displayLoc(loc, frag)
	st.syncURLBar()
	if frag != "" {
		st.fragScroll = frag
		st.hasFragScroll = true
	}
}

// thisPageLoc returns the location a new tab for the current page
// itself should open: the current history entry, which pushState
// may have moved to a different URL than the loaded page's
// original location (page.loc), falling back to page.loc.
func (st *browserState) thisPageLoc() string {
	if loc, _, _, ok := st.reloadTarget(); ok && loc != "" {
		return loc
	}
	return st.page.loc
}

// reloadTarget returns the location to reload: the current history
// entry (which pushState may have moved to a different path than the
// loaded page) and its index.
func (st *browserState) reloadTarget() (loc, frag string, idx int, ok bool) {
	e, ok := st.hist.Current()
	if !ok {
		return "", "", -1, false
	}
	return e.URL, e.Frag, st.hist.Index(), true
}

// rebuild recreates the per-document click targets and widgets from the
// current document. Form state (st.checks) is keyed by DOM node and is
// not touched, so it survives a re-layout.
func (st *browserState) rebuild() {
	st.selectionClick = selectionClick{}
	st.selection = textSelection{}
	st.byPage = map[int][]*linkClick{}
	for _, c := range st.page.clicks {
		st.byPage[c.page] = append(st.byPage[c.page], c)
	}
	st.widgets = buildControlWidgets(st.page.doc)
	if st.page.preview {
		// 完成したページに差し替わると入力が失われるので、受け付けない。
		for _, w := range st.widgets {
			w.ed.ReadOnly = true
		}
	}
	// The click targets keep their gesture.Click across a rebuild
	// (keyed by DOM node): a press/release pair straddling this
	// rebuild must still complete as a click (Issue #727).
	checkReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range st.checkables {
		checkReuse[c.ctrl.Node] = c.click
	}
	submitReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range st.submits {
		submitReuse[c.ctrl.Node] = c.click
	}
	buttonReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range st.buttons {
		buttonReuse[c.ctrl.Node] = c.click
	}
	summaryReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range st.summaries {
		summaryReuse[c.ctrl.Node] = c.click
	}
	st.checkables = buildCheckClicks(st.page.doc, checkReuse)
	st.submits = buildSubmitClicks(st.page.doc, submitReuse)
	st.buttons = buildButtonClicks(st.page.doc, buttonReuse)
	st.summaries = buildSummaryClicks(st.page.doc, summaryReuse)
	if st.rangeDrags == nil {
		st.rangeDrags = map[*dom.Node]*rangeDrag{}
	}
	st.ranges = buildRangeWidgets(st.page.doc, st.rangeDrags)
	labelReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range st.labels {
		labelReuse[c.label] = c.click
	}
	st.labels = buildLabelClicks(st.page.doc, labelReuse)
	st.selects = buildSelectWidgets(st.page.doc)
	st.elemAreas = st.buildElemAreas(st.page.doc)
	st.elemBoxes = st.page.doc.ElementBoxes()
	if st.lazy != nil {
		// The new boxes may place lazy images differently even at
		// the same scroll range; do not let due() reuse its memo.
		st.lazy.invalidateDue()
	}
	// st.press survives a rebuild on purpose: a press / release
	// pair can straddle the relayout a mousedown handler causes,
	// and the release still belongs to the press's element. It is
	// cleared on navigation (apply) instead.
	st.closeSelect()
}

// relayout re-lays the current parsed document after its scripts changed
// the DOM, keeping the scroll position, the form state and the text in
// the editors.
func (st *browserState) relayout() {
	if st.page.parsed == nil {
		return
	}
	start := time.Now()
	defer func() {
		viewerMetrics.relayouts.Add(1)
		viewerMetrics.relayoutNanos.Add(time.Since(start).Nanoseconds())
	}()
	var openSelect *dom.Node
	if st.open != nil {
		openSelect = st.open.ctrl.Node
	}
	prev := map[*dom.Node]*controlWidget{}
	for _, cw := range st.widgets {
		prev[cw.ctrl.Node] = cw
	}
	var doc *giobackend.Document
	var err error
	st.page.parsed.Session.Sync(func() {
		doc, err = renderer.LayoutRecordingBoxes(st.page.parsed)
		if err == nil {
			st.page.doc = doc
			linkReuse := map[*dom.Node]*gesture.Click{}
			for _, c := range st.page.clicks {
				linkReuse[c.link.Node] = c.click
			}
			st.page.clicks = buildLinkClicks(doc, linkReuse)
			st.checks = form.NewState(doc.DOM)
			st.rebuild()
			for _, sw := range st.selects {
				if sw.ctrl.Node == openSelect {
					st.openSelect(sw)
					break
				}
			}
		}
		st.jobsLaidOut = st.page.parsed.Session.DirtyJobs()
	})
	if err != nil {
		fmt.Printf("RELAYOUT FAILED: %v\n", err)
		return
	}
	for _, cw := range st.widgets {
		old, ok := prev[cw.ctrl.Node]
		if !ok || old.ctrl.Kind != cw.ctrl.Kind {
			continue
		}
		domVal := cw.logged
		old.ed.ReadOnly = cw.ed.ReadOnly
		cw.ed = old.ed
		cw.wasFocused = old.wasFocused
		cw.focusValue = old.focusValue
		if domVal != old.logged {
			cw.ed.SetText(domVal)
			cw.logged = domVal
		} else {
			cw.logged = old.logged
		}
	}
	// No success log here: on pages whose scripts keep mutating the
	// DOM (timers, ads) a relayout runs on many frames and the line
	// flooded the terminal (Issue #793). Failures still print above.
}

// updatePage processes editor input before a script-triggered relayout can
// replace the values shown in those editors.
func (st *browserState) updatePage(gtx layout.Context) {
	st.pollEdits(gtx)
	// While a pointer press is in flight, defer the relayout: a
	// rebuild replaces the click widgets, and a gesture that loses
	// its widget between press and release never reports the
	// click. A generic mousedown dispatch (Issue #286) is itself a
	// session job, so without this guard every press on a link or
	// control would rebuild the page mid-gesture and eat the
	// click. The relayout happens on the first frame after the
	// release instead.
	if st.press != nil || st.selection.held {
		return
	}
	if st.page.parsed != nil && st.page.parsed.Session.DirtyJobs() != st.jobsLaidOut {
		st.relayout()
	}
}

// kioskWindowMode は kiosk 時のウィンドウモードを返す。最大化ではなく本物のフルスクリーンにする。
func kioskWindowMode() app.WindowMode { return app.Fullscreen }

// safeTopInsetPx は上端のセーフエリアの高さ（dp）をピクセルに直す。
// ウィンドウの高さを食い尽くさないよう、高さの半分を上限にする。
func safeTopInsetPx(insetDp, pxPerDp float32, height int) int {
	if insetDp <= 0 || pxPerDp <= 0 || height <= 0 {
		return 0
	}
	px := int(insetDp*pxPerDp + 0.5)
	return min(px, height/2)
}

func run(w *app.Window, first loadedPage, firstStorage *webstorage.Store, kiosk bool) error {
	winRef = w
	contextMenuNoChrome = kiosk
	toolbar := newToolbar()
	tabs := &tabSet{}
	firstTab := newTabState(toolbar)
	firstTab.storage = firstStorage
	tabs.add(firstTab)
	if first.doc != nil {
		firstTab.apply(first)
	} else {
		firstTab.displayURL = first.loc
		firstTab.syncURLBar()
		firstTab.navigate(first.loc, "", -1)
	}
	console := newConsole()
	textSize := newTextSizePanel()
	defer func() {
		// ダイアログ表示中にウィンドウが閉じられた場合に、応答待ちの
		// JS スレッドを先に解放する (Session.Close が完了を待つため)。
		// 終了時に一時フォルダを残さない（表示中＋読み込み完了済みの分）。
		for _, t := range tabs.tabs {
			t.closeNow()
		}
		// 終了直前に受け取ったクッキーも保存する（保存のデバウンス待ちをしない）。
		netload.FlushPending(loader.Client)
		// localStorage の未保存分も書き出す。
		giobackend.FlushStorage()
		// 閲覧履歴の未保存分も書き出す (Issue #999)。
		if err := visits.Flush(); err != nil {
			reportVisitsError(err)
		}
	}()
	var ops op.Ops
	shaper := text.NewShaper()
	if fonts, err := renderer.Fonts(); err == nil {
		shaper = uiShaper(fonts)
	}
	// showTab brings the tab now in front onto the toolbar, the window
	// title and the console.
	showTab := func(prev *browserState) {
		if prev != nil {
			prev.deactivate()
		}
		st := tabs.cur()
		toolbar.closeMenu()
		st.syncURLBar()
		if st.page.doc != nil {
			w.Option(app.Title(pageTitle(st.page)))
		}
		console.resetPage()
		w.Invalidate()
	}
	newTab := func() {
		prev := tabs.cur()
		t := newTabState(toolbar)
		tabs.activate(tabs.add(t))
		t.navigate(blankPageLoc, "", -1)
		toolbar.focusURL = true
		showTab(prev)
	}
	// openInBackground opens loc in a new tab behind the front one.
	openInBackground := func(loc, frag string) {
		t := newTabState(toolbar)
		tabs.add(t)
		t.navigate(loc, frag, -1)
		w.Invalidate()
	}
	// openNewTab opens loc in a new tab and brings it to the front
	// (a link or form with target=_blank or a named target, Issue
	// #176).
	openNewTab := func(loc, frag string) {
		prev := tabs.cur()
		t := newTabState(toolbar)
		tabs.activate(tabs.add(t))
		t.navigate(loc, frag, -1)
		showTab(prev)
	}
	// openNewTabReq is openNewTab for a form submission request.
	openNewTabReq := func(req netload.Request) {
		prev := tabs.cur()
		t := newTabState(toolbar)
		tabs.activate(tabs.add(t))
		t.navigateReq(req.URL, &req, netload.CacheDefault, "", -1)
		showTab(prev)
	}
	// followSubmit carries out a built form submission according to its
	// target: a name that points at an iframe/frame of this document is
	// dropped (frame loading is Issue #787 stage 2; the submission must not
	// reach the top page or a new tab, Issue #806), _blank and other names
	// open a new tab, anything else navigates the current tab.
	followSubmit := func(st *browserState, req netload.Request) {
		if st.page.preview {
			// The page's submit handlers are not running yet.
			fmt.Println("SUBMIT ignored: the page is still loading")
			return
		}
		switch st.submitDisposition(st.pendingSubmitTarget) {
		case submitSkipFrame:
			fmt.Printf("SUBMIT to in-page frame %q skipped\n", st.pendingSubmitTarget)
		case submitNewTab:
			openNewTabReq(req)
		default:
			st.navigateReq(req.URL, &req, netload.CacheDefault, "", -1)
		}
	}
	closeTab := func(i int) {
		wasFront := i == tabs.active
		t := tabs.remove(i)
		if t == nil {
			return
		}
		t.deactivate()
		t.close()
		if len(tabs.tabs) == 0 {
			// 最後のタブを閉じたらウィンドウも閉じる。
			w.Perform(system.ActionClose)
			return
		}
		if wasFront {
			showTab(nil)
		}
		w.Invalidate()
	}
	switchTab := func(i int) {
		prev := tabs.cur()
		if tabs.activate(i) {
			showTab(prev)
		}
	}
	fullscreenOnFirstFrame := kiosk
	// フルスクリーン時に上端のセーフエリア（ノッチ帯）を避けるための値。
	var nativeView app.ViewEvent
	var topInsetDp float32
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.ViewEvent:
			nativeView = e
		case app.ConfigEvent:
			topInsetDp = 0
			if e.Config.Mode == app.Fullscreen {
				topInsetDp = topSafeInsetDp(nativeView)
			}
		case app.FrameEvent:
			// ノッチ付きの Mac のフルスクリーンでは画面上端がノッチ帯に
			// 隠れるので、その分だけ全体を下へずらして描く (Issue #316)。
			insetPx := safeTopInsetPx(topInsetDp, e.Metric.PxPerDp, e.Size.Y)
			e.Size.Y -= insetPx
			gtx := app.NewContext(&ops, e)
			if insetPx > 0 {
				op.Offset(image.Pt(0, insetPx)).Push(gtx.Ops)
			}
			if fullscreenOnFirstFrame {
				w.Option(kioskWindowMode().Option())
				fullscreenOnFirstFrame = false
			}
			if kiosk && kioskEscape(gtx) {
				return nil
			}
			if len(tabs.tabs) == 0 {
				// 最後のタブを閉じ、ウィンドウが閉じるのを待っている。
				e.Frame(gtx.Ops)
				continue
			}
			st := tabs.cur()
			// Evaluation may wait for a dialog on the JavaScript loop.
			console.pollResult()
			if console.pending != nil || (console.open && st.currentDialog() != nil) {
				console.layout(gtx, shaper, st, w)
				st.layoutDialog(gtx, shaper)
				e.Frame(gtx.Ops)
				continue
			}
			// JS のジョブで DOM が変わっていたら再レイアウトする。
			// 通知は合体して失われることがあるため、終わったジョブの
			// 数で判定する（通知は起床のきっかけにすぎない）。
			// 裏のタブは前面に来たときに組み直す。
			select {
			case <-jsCh:
			default:
			}
			if !console.open {
				st.updatePage(gtx)
			}
			// 遷移要求と読み込み結果は、裏のタブの分も処理する。
			for _, t := range tabs.tabs {
				if t.pollNavigation() && t == st {
					console.resetPage()
				}
				if t != st {
					t.pollMetaRefresh(gtx)
				}
			}
			if console.open {
				st.pollMetaRefresh(gtx)
				console.layout(gtx, shaper, st, w)
				st.layoutDialog(gtx, shaper)
				e.Frame(gtx.Ops)
				continue
			}
			// タブの操作（Issue #399）。切り替えたら次のフレームで描き直す。
			if !kiosk && handleTabInput(gtx, tabs, newTab, closeTab, switchTab) {
				w.Invalidate()
				e.Frame(gtx.Ops)
				continue
			}
			// Alt+Left で履歴を戻る
			for {
				ev, ok := gtx.Event(key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					st.goHistory(-1)
				}
			}
			// Alt+Right で履歴を進む
			for {
				ev, ok := gtx.Event(key.Filter{Name: key.NameRightArrow, Required: key.ModAlt})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					st.goHistory(1)
				}
			}
			// Command+R / Ctrl+R / F5 で現在のページを読み直す（キャッシュを再検証し、履歴の位置は維持）
			for _, f := range []key.Filter{
				{Name: "R", Required: key.ModCtrl},
				{Name: "R", Required: key.ModCommand},
				{Name: key.NameF5},
			} {
				for {
					ev, ok := gtx.Event(f)
					if !ok {
						break
					}
					if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
						st.reloadCurrent()
					}
				}
			}
			// Esc でドロップダウン・メニューを閉じる
			for {
				ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					if st.dialogEscape() {
						continue
					}
					// ビューア自身の alert 等が優先。その次にページの
					// モーダル dialog を閉じる。
					if st.closeTopModalDialog() {
						continue
					}
					textSize.open = false
					st.closeSelect()
					st.closeContextMenu()
					st.clipboard.cancelRead()
					st.toolbar.closeMenu()
					st.selection = textSelection{}
				}
			}
			// 通常要素へのマウス配送と、スクリプトへのキー配送
			// (Issue #286)。専用クリック経路（リンク・部品）より
			// 先に処理する: mouseup が click より先に届くブラウザ
			// の順序を保つため。frameActivated のリセットもここで
			// 行い、汎用経路の記録が summary の判定に間に合うように
			// する。
			st.frameActivated = map[*dom.Node]bool{}
			st.pollElements(gtx)
			// リンククリック処理
			for _, c := range st.page.clicks {
				for st.nextLinkClick(gtx, c) {
					// preventDefault されてもリンクへのクリック自体は
					// 起きているので、先に記録する（summary 内のリンクで
					// 開閉してしまわないように）。
					st.markActivated(c.link.Node)
					if st.page.parsed != nil {
						if _, prevented := st.page.parsed.Session.DispatchClick(c.link.Node); prevented {
							fmt.Printf("JS: click on %q prevented\n", c.link.Href)
							continue
						}
					}
					href := strings.TrimSpace(c.link.Href)
					newTab := targetOpensNewTab(st.linkTargetName(c.link.Node))
					if strings.HasPrefix(href, "#") && !newTab && st.page.docBase == nil {
						if id, err := url.PathUnescape(href[1:]); err == nil {
							if t, ok := st.page.doc.Targets[id]; ok {
								tt := t
								st.pending = &tt
							}
						}
						continue
					}
					if strings.HasPrefix(href, "#") && newTab && st.page.docBase == nil {
						// A fragment link with a new-tab target opens
						// this page itself in a new tab (a web page
						// with a <base href> goes through resolveLink
						// below instead: its fragment resolves
						// against the base URL).
						openNewTab(st.thisPageLoc(), strings.TrimPrefix(href, "#"))
						continue
					}
					if loc, frag, ok := st.page.resolveLink(href); ok {
						if newTab {
							openNewTab(loc, frag)
						} else if c.mods.Contain(key.ModShortcut) || c.mods.Contain(key.ModCommand) {
							openInBackground(loc, frag)
						} else if dl, hasDL := c.link.Node.Attr["download"]; hasDL && (strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://")) {
							// <a download>: save the target instead of
							// rendering it (Issue #586).
							req := netload.Request{URL: loc, ForceDownload: true, DownloadFilename: dl}
							st.navigateReq(loc, &req, netload.CacheDefault, frag, -1)
						} else {
							st.navigate(loc, frag, -1)
						}
					}
				}
			}
			// checkbox / radio のクリック処理
			st.pollChecks(gtx)
			st.pollButtons(gtx)
			// 送信で遷移するのは1フレームに1回まで。label が submit
			// ボタンを包んでいる場合など、両方が同じクリックに
			// 反応しても二重に遷移しない。
			if req, ok := st.pollSubmits(gtx); ok {
				// A click submission wins over an Enter recorded in the
				// same frame; drop the record so it does not fire on a
				// later frame (Issue #522).
				st.pendingImplicitSubmit = nil
				followSubmit(st, req)
			} else if req, ok := st.pollLabels(gtx); ok {
				st.pendingImplicitSubmit = nil
				followSubmit(st, req)
			} else if req, ok := st.pollImplicitSubmit(); ok {
				followSubmit(st, req)
			} else if req, ok := st.pollScriptSubmit(); ok {
				followSubmit(st, req)
			}
			st.pollSummaries(gtx)
			st.pollRanges(gtx)
			if st.takeDeferredSwap() {
				w.Invalidate()
			}
			// ツールバーの操作（戻る・再読み込み・URL 入力で移動）
			if !kiosk {
				if it, ok := st.toolbar.poll(gtx); ok {
					switch it.kind {
					case intentBack:
						st.goHistory(-1)
					case intentForward:
						st.goHistory(1)
					case intentReload:
						st.reloadCurrent()
					case intentGo:
						// While loading, the navigation is queued
						// and runs when the load finishes (#727).
						st.navigate(it.loc, "", -1)
					case intentHistory:
						st.navigate(historyPageLoc, "", -1)
					case intentSettings:
						dir, err := openConfigFolder()
						if err != nil {
							fmt.Printf("OPEN CONFIG DIR ERROR %v\n", err)
						} else {
							fmt.Printf("OPEN CONFIG DIR %s\n", dir)
						}
					case intentSavePDF, intentSavePNG, intentSaveText:
						format := "pdf"
						switch it.kind {
						case intentSavePNG:
							format = "png"
						case intentSaveText:
							format = "txt"
						}
						if st.page.parsed == nil {
							break
						}
						if st.page.preview {
							fmt.Println("SAVE ignored: the page is still loading")
							break
						}
						// Exports show the whole page, so fetch every
						// deferred image first (Issue #358).
						if format != "txt" {
							st.fetchAllLazy()
						}
						dir, err := savePage(st.page.parsed, format)
						if err != nil {
							fmt.Printf("SAVE ERROR %v\n", err)
							w.Option(app.Title(uiText.SaveFailed + " — " + err.Error()))
						} else {
							fmt.Printf("SAVED %s\n", dir)
							w.Option(app.Title(uiText.Saved + " — " + dir))
						}
					case intentToggleBookmark:
						st.toggleBookmark()
					case intentBookmarks:
						st.navigate(bookmarksPageLoc, "", -1)
					case intentNewTab:
						newTab()
					case intentCloseTab:
						closeTab(tabs.active)
					case intentConsole:
						st.closeSelect()
						st.press = nil
						st.selection.held = false
						console.open, console.focus = true, true
						w.Invalidate()
					case intentTextSize:
						st.closeSelect()
						textSize.open = true
						w.Invalidate()
					case intentViewSource:
						// Unlike the navigations above, this one is
						// not queued while loading: it means "the
						// source of the page I am looking at", and
						// the page on screen is replaced when the
						// load lands, so a queued request would
						// show the previous page's source after the
						// new page already appeared (Issue #727).
						st.viewCurrentSource()
					}
				}
			}
			textSize.poll(gtx)
			// 右クリックメニュー (Issue #784)
			if act, ok := st.pollContextMenu(gtx); ok {
				switch act.kind {
				case ctxCopy:
					gtx.Execute(clipboard.WriteCmd{Type: clipboardMIME, Data: io.NopCloser(strings.NewReader(act.text))})
				case ctxOpenNewTab:
					openNewTab(act.loc, act.frag)
				case ctxViewSource:
					st.viewCurrentSource()
				}
			}
			st.pollSelects(gtx)
			st.clipboard.poll(gtx, st.loading)
			for _, sw := range st.selects {
				sw.vis = false
			}
			textM, selectM := editorMaterials(gtx.Ops)
			// 背景（ページの外側の余白）はページの背景色で塗り、余白が
			// ページの一部に見えるようにする。文書が無い間だけグレー。
			bg := color.NRGBA{R: 0x66, G: 0x66, B: 0x66, A: 0xff}
			if st.page.doc != nil {
				bg = st.page.doc.Background
			}
			paint.FillShape(gtx.Ops, bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
			if st.hasFragScroll && st.page.doc != nil {
				st.hasFragScroll = false
				id := st.fragScroll
				if u, err := url.PathUnescape(id); err == nil {
					id = u
				}
				if t, ok := st.page.doc.Targets[id]; ok {
					tt := t
					st.pending = &tt
				}
			}
			if st.pending != nil {
				st.scroll.Position.First = st.pending.Page
				st.scroll.Position.Offset = max(int(st.pending.Y*float64(st.lastK))-10, 0)
				st.pending = nil
			}
			// Give user input priority over a refresh due in the same frame.
			st.pollMetaRefresh(gtx)
			// 上部にツールバー、その下にページ一覧をずらして描く。
			// ページ領域の四方には windowPadding の余白を空け、内容が
			// ウィンドウの端にくっつかないようにする (Issue #58)。
			// タブバーを最上段に、その下にツールバーを描く (Issue #399)。
			fullSize := gtx.Constraints.Max
			var barPx, padPx int
			if !kiosk {
				tabs.layout(gtx, shaper)
				tbOff := op.Offset(image.Pt(0, gtx.Dp(unit.Dp(tabBarHeight)))).Push(gtx.Ops)
				st.toolbar.layout(gtx, shaper, textM, selectM, st.hist.Index() > 0, st.bookmarked(), st.loading)
				tbOff.Pop()
				barPx = gtx.Dp(unit.Dp(chromeHeight))
				padPx = gtx.Dp(unit.Dp(windowPadding))
			}
			// フォントダウンロード通知バー (Issue #796) はツールバーの
			// 下に自分の帯を確保し、ページ領域をその分下げる。メニューや
			// ダイアログはこの帯の上から描かれる。
			noticeTop := barPx
			noticeH := fontNoticeBarHeight(gtx)
			barPx += noticeH
			winW := fullSize.X - 2*padPx
			viewH := fullSize.Y - barPx - padPx
			// ウィンドウの大きさでページを組み直す (Issue #347)。
			// 文字サイズ・行間の変更も同じ経路で反映する (Issue #997)。
			vp := viewportFor(winW, viewH, gtx.Metric.PxPerDp)
			vp.Zoom = textSize.zoom()
			st.syncViewport(gtx, vp, &st.scroll.Position)
			// 遅延画像: 着いた分を反映し、表示範囲に近づいた分を取得する (Issue #358)。
			st.pollLazyResults()
			st.startDueLazy(st.scroll.Position, winW, viewH)
			// 非同期デコード済み画像の反映と先読み (Issue #495 段階B)。
			st.pollDecodedImages(winW, viewH)
			doc := st.page.doc
			if doc == nil {
				// 最初のページがまだ無いタブ（読み込み中か、読み込みに
				// 失敗した）。タブバーとツールバーは操作でき、ページ領域
				// には状態だけを表示する (Issue #399)。
				layoutTabStatus(gtx, shaper, st, image.Rect(padPx, barPx+padPx, fullSize.X-padPx, fullSize.Y-padPx))
				layoutFontNoticeAt(gtx, shaper, fullSize.X, noticeTop, noticeH)
				textSize.layout(gtx, shaper, barPx)
				if !kiosk {
					st.toolbar.layoutMenu(gtx, shaper)
				}
				st.layoutDialog(gtx, shaper)
				e.Frame(gtx.Ops)
				continue
			}
			// スクロールバーのドラッグ・クリックを list.Layout より先に反映する (Issue #139)。
			if !kiosk {
				st.sb.poll(gtx, doc, &st.scroll.Position, winW, viewH, barPx, fullSize)
			}
			st.selection.followPointer(gtx, &st.scroll.Position, winW, viewH)
			st.pollSelectionKeys(gtx)
			st.wheel.poll(gtx, doc, &st.scroll.Position, winW, viewH, st.editorFocused(gtx))
			st.pollKeys(gtx, winW, viewH)
			off := op.Offset(image.Pt(padPx, barPx+padPx)).Push(gtx.Ops)
			gtx.Constraints = pageAreaConstraints(winW, viewH)
			st.updatePinViews(doc, st.scroll.Position.First, st.scroll.Position.Offset, winW, viewH)
			controls := op.Record(gtx.Ops)
			dims := st.scroll.Layout(gtx, len(doc.Pages), func(gtx layout.Context, i int) layout.Dimensions {
				page := doc.Pages[i]
				winW := gtx.Constraints.Max.X
				k := float32(winW) / float32(page.Width)
				st.lastK = k
				pageH := int(page.Height * float64(k))
				gtx.Constraints = layout.Exact(image.Pt(winW, pageH+pageGap))
				s := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(k, k))).Push(gtx.Ops)
				listOriginY := pageOriginY(doc, st.scroll.Position.First, st.scroll.Position.Offset, i, winW)
				for _, c := range st.byPage[i] {
					l := st.pinShiftedLink(i, c.link)
					r := clip.Rect{
						Min: image.Pt(int(l.X), int(l.Y)),
						Max: image.Pt(int(l.X+l.W+0.5), int(l.Y+l.H+0.5)),
					}
					cs := r.Push(gtx.Ops)
					c.click.Add(gtx.Ops)
					pointer.CursorPointer.Add(gtx.Ops)
					cs.Pop()
				}
				st.layoutLabels(gtx, i)
				st.layoutSummaries(gtx, i)
				st.layoutRanges(gtx, i)
				st.layoutChecks(gtx, i)
				st.layoutButtons(gtx, i)
				st.layoutSubmits(gtx, i)
				st.layoutControls(gtx, shaper, i, textM, selectM)
				originY := listOriginY + barPx + padPx
				st.layoutSelects(gtx, shaper, i, k, padPx, originY, textM)
				// 汎用要素エリアは最後に登録する（最前面）。PassOp で
				// 下の専用ターゲットにもイベントが届く。
				st.layoutElemAreas(gtx, i, k)
				s.Pop()
				return layout.Dimensions{Size: image.Pt(winW, pageH+pageGap)}
			})
			controlOps := controls.Stop()
			st.noteFragJump()
			for i := st.scroll.Position.First; i < st.scroll.Position.First+st.scroll.Position.Count; i++ {
				st.elemAreas[i].origin = pageOriginY(doc, st.scroll.Position.First, st.scroll.Position.Offset, i, winW)
			}
			drawVisiblePages(gtx.Ops, doc, st.scroll.Position, dims.Size, st.selection)
			controlOps.Add(gtx.Ops)
			st.keepSelectionTarget(gtx, st.scroll.Position, winW)
			// ホイールは List の後・スクロールバーの前に登録する (Issue #469)。
			// ハンドラ自体は pass-through なので、ページ内のクリックは妨げない (Issue #480)。
			st.wheel.layout(gtx, dims.Size)
			off.Pop()
			if !kiosk {
				st.sb.layout(gtx, doc, st.scroll.Position, winW, viewH, barPx, fullSize, bg)
			}
			st.layoutDropdown(gtx, shaper, st.lastK)
			// メニューより先に描く: 開いたままメニューを出しても隠さない。
			textSize.layout(gtx, shaper, barPx)
			if !kiosk {
				st.toolbar.layoutMenu(gtx, shaper)
			}
			st.layoutContextMenu(gtx, shaper)
			st.layoutContextInfo(gtx, shaper)
			st.clipboard.layout(gtx, fullSize, shaper, st.page.clipboardOrigin())
			layoutFontNoticeAt(gtx, shaper, fullSize.X, noticeTop, noticeH)
			st.layoutDialog(gtx, shaper)
			e.Frame(gtx.Ops)
		}
	}
}

// Draw the page content beneath the interactive controls, using the final
// position after Gio has clamped scrolling and determined the visible pages.
// pageAreaConstraints はページ一覧の制約を返します。Min も余白を引いた
// 大きさにする必要があります。Min がウィンドウ全体のままだと list.Layout の
// 返す寸法がそこまで広げられ、ページ本体（drawVisiblePages）と入力部品が
// 別の倍率になって、下へ行くほど部品がずれます (Issue #256)。
func pageAreaConstraints(winW, viewH int) layout.Constraints {
	return layout.Exact(image.Pt(max(winW, 0), max(viewH, 0)))
}

func drawVisiblePages(ops *op.Ops, doc *giobackend.Document, pos layout.Position, viewport image.Point, selection textSelection) {
	if viewport.X <= 0 || viewport.Y <= 0 {
		return
	}
	defer clip.Rect{Max: viewport}.Push(ops).Pop()
	originY := -pos.Offset
	for i := pos.First; i < pos.First+pos.Count; i++ {
		page := doc.Pages[i]
		k := float32(viewport.X) / float32(page.Width)
		offset := op.Offset(image.Pt(0, originY)).Push(ops)
		scale := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(k, k))).Push(ops)
		minY, maxY := visibleYRange(originY, viewport.Y, k)
		// Pinned subtrees (Issue #284): negative z-index pins paint
		// below the band content, the rest above it. Both passes use
		// the page transform; DrawPinned positions them from the
		// scroll state (minY is the viewport top in page points).
		page.DrawPinned(ops, minY, maxY-minY, true)
		page.DrawScaled(ops, minY, maxY, float64(k))
		selection.draw(ops, i, minY, maxY)
		page.DrawPinned(ops, minY, maxY-minY, false)
		scale.Pop()
		offset.Pop()
		originY += int(page.Height*float64(k)) + pageGap
	}
}

// visibleYRange は、リスト領域の上端を 0 としたページの開始位置 originY（px）、
// リスト領域の高さ viewH（px）、拡大率 k（px/pt）から、ページ座標（pt）での
// 表示範囲 [minY, maxY] を返します。
func visibleYRange(originY, viewH int, k float32) (minY, maxY float64) {
	if k <= 0 || viewH <= 0 {
		return 0, 0
	}
	return float64(-originY) / float64(k), float64(-originY+viewH) / float64(k)
}
