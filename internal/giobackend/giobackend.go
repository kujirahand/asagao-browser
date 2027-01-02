// Package giobackend は html2pdf-go のレイアウト結果（layout.Page の Item 列）を
// Gio のベクター描画オペレーションに翻訳する実験用バックエンドです。
//
// PNG ラスタ経路と違い、テキストはフォントのアウトライン（text.Face.GlyphOutline）を
// そのまま clip.Path に変換して描くため、拡大しても鮮明で、レイアウトが測った
// アドバンスと完全に一致します。座標系はページのポイント（pt）のまま記録し、
// 表示側で拡大率を掛けます。
package giobackend

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	html2pdf "github.com/kujirahand/asagao-browser"
	"html"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	urlpath "path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/kujirahand/asagao-browser/internal/bookmarks"
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/datauri"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/fontcfg"
	"github.com/kujirahand/asagao-browser/internal/fontdefaults"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/svgimg"
	"github.com/kujirahand/asagao-browser/internal/text"
	"github.com/kujirahand/asagao-browser/internal/warn"
	"github.com/kujirahand/asagao-browser/internal/webstorage"

	xdraw "golang.org/x/image/draw"
)

// Page は記録済み描画オペレーションを持つ1ページです。
// 長い連続ページの描画オペレーションを一度に GPU へ送ると、Metal のステージング
// バッファ上限（1 GiB）を超えることがあるため、縦方向に一定の高さ（bandHeight）の
// 帯へ分けて、表示範囲に入った帯だけを遅延で記録・キャッシュします。
type Page struct {
	Width, Height float64 // pt
	Links         []layout.Link
	Labels        []layout.Link // <label> のテキスト部分（Node が label）。クリックで部品を操作する
	Controls      []layout.Control
	// Pins はこのページのピン留めサブツリー（position:fixed / sticky）
	// のメタデータです（Issue #284）。ピン留めされた Item は帯キャッシュ
	// には入らず、DrawPinned がスクロール位置に応じて描きます。
	Pins []*layout.Pin
	// Text は、このページの文字列（TextItem の Text）を描画順に連結したものです。
	// テストや検索のためで、描画には使いません。
	Text string

	items     []layout.Item
	builder   *builder
	bands     map[int]*pageBand
	selection *PageText
	bandIdx   *bandIndex   // 帯ごとのアイテム索引（初回の recordBand で構築）
	pinnedIdx *pinnedIndex // ピン留めアイテムの層別索引（初回の DrawPinned で構築）
	// pendingImages は非同期デコード待ちの画像キーから、その画像を含む
	// 記録済み帯の番号集合への対応です（Issue #495 段階B）。
	pendingImages map[string]map[int]bool
	// bandScale は帯境界をスナップした表示倍率 k（device px / pt）、bandPx は
	// 帯 1 本分のデバイスピクセル数です（Issue #801）。0 は未設定で、
	// その場合は定数 bandHeight（pt）の帯になります。
	bandScale float64
	bandPx    int
}

// bandHeight は目標の帯高さ（pt）です。実際の帯境界は DrawScaled に渡される
// 表示倍率 k（device px / pt）にスナップされ、帯 1 本は round(bandHeight×k)
// デバイスピクセルになります。境界が端数のデバイスピクセル位置になると
// Gio のクリップが境界ピクセルで部分的なカバレッジになり、帯をまたぐ画像に
// 白っぽい横線が入るためです（Issue #461、#801）。258 は 3 の倍数なので、
// 倍率が PxPerDp × 4/3 の一般的な場合は従来どおり整数位置になります。
const bandHeight = 258.0 // pt

type pageBand struct {
	call op.CallOp
	ops  *op.Ops // call の参照先を生かし続けるため保持する
	// pending lists the image cache keys that were still decoding
	// when this band was recorded. Draw merges them into
	// Page.pendingImages when it stores the band: bands record in
	// parallel, so recordBand itself must not write that map.
	pending []string
}

// Target は文書内リンクの飛び先です。
type Target struct {
	Page int
	X, Y float64
}

// Document はレイアウト済み文書全体です。
type Document struct {
	Pages   []*Page
	Targets map[string]Target
	// Background は文書の canvas 背景色です（CSS の伝播規則どおり、
	// html 要素の背景色、無ければ body の背景色、どちらも無ければ白）。
	// ビューアはウィンドウの余白をこの色で塗ります。
	Background color.NRGBA
	// DOM は Pages.Controls のノードを持つ文書ツリーです。
	// ビューアがフォームの状態（form.State）を作るのに使います。
	DOM *dom.Document
	// Session は文書のスクリプト環境です（Parsed.Session と同じもの）。
	// ページの生存期間だけ生きるので、遷移で破棄するときに Close します。
	Session *scripting.Session
	// boxes は LayoutRecordingBoxes が記録した要素のボーダー
	// ボックス（連続レイアウト座標）です。ElementBoxes が使います。
	boxes map[*dom.Node]layout.BoxGeometry
	// styles は ElementBoxes が z-index / position に基づく描画順で
	// ボックスを並べるために保持する計算済みスタイルです。
	styles *css.Computed

	// prefetchLo / prefetchHi / prefetchSet は PrefetchImages で既に
	// 走査した Y 範囲（pt）を記憶します（Issue #495 段階B）。
	prefetchLo  float64
	prefetchHi  float64
	prefetchSet bool
}

// Parsed はパースとスクリプト実行を終えた文書です。Layout は DOM を変えないので、
// 同じ Parsed から繰り返しレイアウトできます。
type Parsed struct {
	Doc     *dom.Document
	BaseDir string
	// Session は初期スクリプトを実行したスクリプト環境です。タイマーとイベントは
	// これが生きている間だけ動きます。ページを捨てるときに Close してください。
	// スクリプトが無効なビルドでは何もしない Session が入ります。
	Session *scripting.Session

	// view is the viewport the browser lays this document out for
	// (Issue #347). nil means the A4 page, as for the conversions.
	view *viewState

	// hideFrameNoscript is set by HideNoscript for the viewer's previews.
	hideFrameNoscript bool
}

// Viewport is the browser viewport size in CSS pixels. The zero value
// means the A4 page width the conversions (PDF / PNG / SVG) use.
type Viewport struct {
	Width, Height float64
	// Zoom is the reader's text size and line spacing (Issue #997). It
	// travels with the size because it has to reach the same places: the
	// displayed layout, hit testing and the geometry scripts read.
	Zoom css.TextZoom
}

// MinViewportWidth is the narrowest viewport the browser lays out
// for, in CSS pixels; a narrower window shows that layout scaled down.
const MinViewportWidth = 320

// normalized returns v with its width raised to MinViewportWidth, so
// the layout, the media size and the size scripts see (innerWidth)
// always agree below the minimum.
func (v Viewport) normalized() Viewport {
	if v.Width > 0 && v.Width < MinViewportWidth {
		v.Width = MinViewportWidth
	}
	return v
}

// points returns the layout page width and height in points: the
// viewport converted from CSS px, or A4 for the zero viewport.
func (v Viewport) points() (w, h float64) {
	if v.Width <= 0 {
		return a4Width, a4Height
	}
	w = math.Max(v.Width, MinViewportWidth) * 0.75
	h = a4Height
	if v.Height > 0 {
		h = v.Height * 0.75
	}
	return w, h
}

type viewState struct {
	mu sync.Mutex
	v  Viewport
}

func (vs *viewState) get() Viewport {
	if vs == nil {
		return Viewport{}
	}
	vs.mu.Lock()
	defer vs.mu.Unlock()
	return vs.v
}

var (
	defaultViewMu sync.Mutex
	defaultView   Viewport
)

// SetDefaultViewport sets the viewport newly parsed documents start
// with. The browser sets it to its window size so that a page loading
// in the background is laid out (and its scripts see innerWidth) for
// the window it will be shown in. The zero value restores A4.
func SetDefaultViewport(v Viewport) {
	defaultViewMu.Lock()
	defaultView = v.normalized()
	defaultViewMu.Unlock()
}

func defaultViewport() Viewport {
	defaultViewMu.Lock()
	defer defaultViewMu.Unlock()
	return defaultView
}

// Viewport returns the viewport p is laid out for (zero: A4).
func (p *Parsed) Viewport() Viewport { return p.view.get() }

// SetViewport changes the viewport p is laid out for and tells its
// scripts (innerWidth, a "resize" event; only the observers when just the
// text zoom changed). It reports whether the
// viewport changed, in which case the caller should lay p out again.
func (p *Parsed) SetViewport(v Viewport) bool {
	v = effectiveViewport(p.Doc, v.normalized()) // meta viewport width (Issue #791)
	if p.view == nil {
		p.view = &viewState{}
	}
	p.view.mu.Lock()
	changed := p.view.v != v
	p.view.v = v
	p.view.mu.Unlock()
	if changed && p.Session != nil && v.Width > 0 {
		p.Session.SetViewport(v.Width, v.Height)
	}
	return changed
}

var (
	storageMu    sync.Mutex
	storage      *webstorage.Store
	httpClientMu sync.Mutex
	httpClient   *http.Client
)

// SetHTTPClient sets the HTTP client shared by script XMLHttpRequest calls
// in pages parsed via ParseFile / ParseFileAt.
func SetHTTPClient(c *http.Client) {
	httpClientMu.Lock()
	httpClient = c
	httpClientMu.Unlock()
}

func defaultHTTPClient() *http.Client {
	httpClientMu.Lock()
	c := httpClient
	httpClientMu.Unlock()
	return c
}

var (
	userAgentMu sync.Mutex
	userAgent   string
)

// SetUserAgent sets the User-Agent applied to script sessions of
// pages parsed via ParseFile / ParseFileAt (Issue #393), following
// the SetHTTPClient pattern. It applies to sessions created after the
// call; sessions that already exist keep their value. An empty string
// restores the scripting default. The value is process-wide by
// design: hosts resolve it from the single per-user configuration, so
// every loader in a process shares it. (A per-request
// netload.Request.UserAgent, in contrast, affects only that load's
// HTTP requests and never the script side.)
func SetUserAgent(ua string) {
	userAgentMu.Lock()
	userAgent = ua
	userAgentMu.Unlock()
}

var (
	languagesMu sync.Mutex
	languages   []string
)

// SetLanguages sets the language list applied to script sessions of
// pages parsed via ParseFile / ParseFileAt (Issue #458), following the
// SetUserAgent pattern: it becomes navigator.languages and the default
// Accept-Language of the session's own requests. It applies to sessions
// created after the call. An empty list restores the scripting default.
// The value is process-wide by design, resolved from the single
// per-user configuration. (A per-request netload.Request.AcceptLanguage
// affects only that load's HTTP requests and never the script side.)
func SetLanguages(langs []string) {
	languagesMu.Lock()
	languages = append([]string(nil), langs...)
	languagesMu.Unlock()
}

func defaultLanguages() []string {
	languagesMu.Lock()
	langs := append([]string(nil), languages...)
	languagesMu.Unlock()
	return langs
}

func defaultUserAgent() string {
	userAgentMu.Lock()
	ua := userAgent
	userAgentMu.Unlock()
	return ua
}

// DefaultStorage returns the process-wide store behind
// localStorage and sessionStorage. The local areas persist to
// os.UserConfigDir()/asagao-browser/localstorage.json; the
// ASAGAO_STORAGE_FILE environment variable overrides the path
// (empty keeps everything in memory). If the file cannot be used,
// storage silently falls back to memory only.
func DefaultStorage() *webstorage.Store {
	storageMu.Lock()
	defer storageMu.Unlock()
	if storage != nil {
		return storage
	}
	path, ok := os.LookupEnv("ASAGAO_STORAGE_FILE")
	if !ok {
		if dir, err := os.UserConfigDir(); err == nil {
			path = filepath.Join(dir, "asagao-browser", "localstorage.json")
		}
	}
	s, err := webstorage.Open(path)
	if err != nil {
		log.Printf("webstorage: %v (using memory only)", err)
		s = webstorage.Memory()
	}
	storage = s
	return storage
}

var (
	bookmarksMu    sync.Mutex
	bookmarksStore *bookmarks.Store
)

// DefaultBookmarks returns the process-wide bookmark store behind the
// viewer's star button and the window.asagao.bookmarks API. It persists
// to bookmarks.DefaultPath() (os.UserConfigDir()/asagao-browser/
// bookmarks.json, overridable with ASAGAO_BOOKMARKS_FILE); if the file
// cannot be used, the store silently falls back to memory only.
func DefaultBookmarks() *bookmarks.Store {
	bookmarksMu.Lock()
	defer bookmarksMu.Unlock()
	if bookmarksStore != nil {
		return bookmarksStore
	}
	path, err := bookmarks.DefaultPath()
	if err != nil {
		path = ""
	}
	s, err := bookmarks.Open(path)
	if err != nil {
		log.Printf("bookmarks: %v (using memory only)", err)
		s, _ = bookmarks.Open("")
	}
	bookmarksStore = s
	return bookmarksStore
}

// IsBookmarksPage reports whether pageURL is the internal bookmarks
// page (asagao:bookmarks). Only its session receives the privileged
// window.asagao API.
func IsBookmarksPage(pageURL *url.URL) bool {
	return pageURL != nil && pageURL.Scheme == "asagao" && pageURL.Opaque == "bookmarks"
}

// FlushStorage writes any pending localStorage data to disk. The
// viewer calls it on exit; the store also saves on its own debounce.
func FlushStorage() {
	storageMu.Lock()
	s := storage
	storageMu.Unlock()
	if s != nil {
		if err := s.Flush(); err != nil {
			log.Printf("webstorage flush: %v", err)
		}
	}
}

// ParseFile は HTML ファイルを読み、パースし、スクリプトを実行します
// （有効なビルドのみ）。スクリプトが有効なときも <noscript> は DOM に残りますが、描画されません。
// スクリプトから見える location はそのファイルの file: URL です。
func ParseFile(path string) (*Parsed, error) {
	return ParseFileAt(path, nil)
}

// ParseFileAt は ParseFile と同じですが、スクリプトから見える文書の URL
// （location・document.URL）を pageURL にします。Web ページをローカルファイルへ
// 書き換えて読むときに、元の URL を渡すために使います。nil ならファイルの
// file: URL を使います。
func ParseFileAt(path string, pageURL *url.URL) (*Parsed, error) {
	return ParseFileAtJS(path, pageURL, true)
}

// ParseFileAtJS は ParseFileAt と同じですが、runJS が false のときはスクリプトを
// 実行しません（<noscript> もそのまま残ります）。
func ParseFileAtJS(path string, pageURL *url.URL, runJS bool) (*Parsed, error) {
	return ParseFileAtWithJSLog(path, pageURL, runJS, nil)
}

// ParseFileAtWithJSLog forwards JavaScript messages, including initial script errors.
func ParseFileAtWithJSLog(path string, pageURL *url.URL, runJS bool, onLog func(level, text string)) (*Parsed, error) {
	return parseFile(context.Background(), path, pageURL, runJS, onLog, "", nil)
}

// ParseFileAtContext is ParseFileAtWithJSLog bounded by ctx for initial
// script execution (Issue #706).
func ParseFileAtContext(ctx context.Context, path string, pageURL *url.URL, runJS bool, onLog func(level, text string)) (*Parsed, error) {
	return parseFile(ctx, path, pageURL, runJS, onLog, "", nil)
}

// ParseFileAtWithStorage is ParseFileAtWithJSLog with the Web Storage
// the page's scripts use; nil means DefaultStorage. The viewer passes
// one session scope per tab so sessionStorage is not shared between
// tabs (Issue #399).
func ParseFileAtWithStorage(path string, pageURL *url.URL, runJS bool, onLog func(level, text string), store *webstorage.Store) (*Parsed, error) {
	return parseFile(context.Background(), path, pageURL, runJS, onLog, "", store)
}

// ParseFileAtWithReferrer is ParseFileAt with the referring
// document's URL, which scripts see as document.referrer (Issue
// #372). An empty referrer means a direct load.
func ParseFileAtWithReferrer(path string, pageURL *url.URL, referrer string) (*Parsed, error) {
	return parseFile(context.Background(), path, pageURL, true, nil, referrer, nil)
}

// localBaseDir returns the directory a local file's subresources
// (images, external stylesheets, CSS url() references) resolve
// against, honoring <base href> (Issue #176). Only a base that
// resolves to the file's own directory or a directory inside it
// moves the base: subresource loads are automatic, and the layout
// engine confines document reads to the base directory (internal/
// filex), so one declaration must not widen the read scope to a
// parent or sibling tree. An http(s) or other-scheme base never
// moves the local base (the engine does not fetch over the network
// while laying out); it still applies to links and to script URL
// resolution. href is interpreted exactly as applyLocalBase in the
// viewer interprets it for links: a value not ending in "/" names
// a file, and its directory is the base.
func localBaseDir(doc *dom.Document, fileDir string) string {
	href := doc.BaseHref()
	if href == "" {
		return fileDir
	}
	p := href
	if u, err := url.Parse(href); err == nil {
		switch {
		case u.Scheme == "file":
			p = u.Path
		case u.Scheme != "":
			return fileDir
		default:
			// A relative reference: use its path, so a query or
			// fragment in the href is not mistaken for file name
			// characters and percent-escapes are decoded.
			p = u.Path
		}
	}
	// A path ending in "/" names a directory; anything else names
	// a file, and its directory is the base. Decide before joining:
	// Join cleans the trailing slash away.
	isDir := strings.HasSuffix(p, "/")
	if !filepath.IsAbs(p) {
		p = filepath.Join(fileDir, p)
	}
	if !isDir {
		p = filepath.Dir(p)
	}
	p = filepath.Clean(p)
	rel, err := filepath.Rel(fileDir, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fileDir
	}
	// The lexical check does not see symlinks: a base naming a link
	// inside the tree that points outside it would move the filex
	// root to the link target, widening the read scope the lexical
	// check just confined. Compare symlink-resolved paths as well.
	rp := resolveExistingPath(p)
	rfd := resolveExistingPath(fileDir)
	if rrel, err := filepath.Rel(rfd, rp); err != nil || rrel == ".." || strings.HasPrefix(rrel, ".."+string(filepath.Separator)) {
		return fileDir
	}
	return p
}

// resolveExistingPath returns p with symlinks resolved in its
// longest existing prefix. A tail that does not exist is kept as
// is: nothing can be read through it yet, and every component
// that does exist — including any link — is judged by its target.
func resolveExistingPath(p string) string {
	cur := p
	var tail []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			out := resolved
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return out
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// HideNoscript makes a document parsed with runJS false hide its
// <noscript> content, as it will be once its scripts run. The viewer's
// previews of a page still loading use it (Issue #989).
// Its frame documents are treated the same way.
func (p *Parsed) HideNoscript() {
	hideNoscript(p.Doc, p.Session)
	p.hideFrameNoscript = true
}

// previewFrame lays out the saved document of a frame with <noscript>
// hidden. It returns nil to leave any other frame to layout.
func (p *Parsed) previewFrame(el *dom.Node, fonts *text.FontSet, opt layout.Options, scale, w, h float64) (*layout.Page, error) {
	src := el.Attr["src"]
	if _, ok := el.Attr["srcdoc"]; ok || src == "" || src != filepath.Base(src) {
		return nil, nil
	}
	data, err := filex.ReadUnder(p.BaseDir, filepath.Join(p.BaseDir, src), maxPreviewFrameBytes, false)
	if err != nil {
		return nil, nil
	}
	doc, err := dom.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	dropNoscript(doc)
	return layout.LayoutFrameTree(doc, p.BaseDir, fonts, opt, scale, w, h)
}

const maxPreviewFrameBytes = 16 << 20

// hideNoscript edits doc on the session's loop goroutine, which owns
// the tree.
func hideNoscript(doc *dom.Document, session *scripting.Session) {
	session.Sync(func() { dropNoscript(doc) })
}

func dropNoscript(doc *dom.Document) {
	doc.ScriptingEnabled = true
	kept := doc.Sheets[:0]
	for _, sh := range doc.Sheets {
		if !sh.InNoscript {
			kept = append(kept, sh)
		}
	}
	doc.Sheets = kept
}

func parseFile(ctx context.Context, path string, pageURL *url.URL, runJS bool, onLog func(level, text string), referrer string, store *webstorage.Store) (*Parsed, error) {
	if store == nil {
		store = DefaultStorage()
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	baseDir := filepath.Dir(abs)
	if pageURL == nil {
		pageURL = &url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
		if !strings.HasPrefix(pageURL.Path, "/") {
			pageURL.Path = "/" + pageURL.Path // Windows: C:/x → /C:/x
		}
	}
	if strings.EqualFold(filepath.Ext(abs), ".md") || strings.EqualFold(filepath.Ext(abs), ".markdown") {
		src, err = html2pdf.MarkdownToHTML(src)
		if err != nil {
			return nil, err
		}
	}
	if mime, w, ok := detectStandaloneImage(src); ok {
		title := filepath.Base(abs)
		if pageURL != nil && pageURL.Scheme != "file" {
			if b := urlpath.Base(pageURL.Path); b != "" && b != "/" && b != "." {
				title = b
			}
		}
		src = wrapImageHTML(src, mime, w, title)
	}
	prof := loadprofile.Active()
	var parseStart time.Time
	if prof != nil {
		parseStart = time.Now()
	}
	doc, err := dom.Parse(bytes.NewReader(src))
	if prof != nil {
		prof.AddExclusive(loadprofile.PhaseParse, time.Since(parseStart))
	}
	if err != nil {
		return nil, err
	}
	if pageURL.Scheme == "file" {
		// A local file's subresources resolve against its <base
		// href> when it points at the file's own directory tree
		// (Issue #176).
		baseDir = localBaseDir(doc, baseDir)
	}
	jsLog := func(level, text string) {
		// A caller that handles the log itself (the viewer's console,
		// the CLI's colored output) gets the message alone; without a
		// handler the message falls back to the standard log so it is
		// not lost (Issue #456).
		if onLog != nil {
			onLog(level, text)
			return
		}
		log.Printf("JS %s: %s", level, text)
	}
	var session *scripting.Session
	if IsBookmarksPage(pageURL) {
		session = scripting.NewSessionWithBookmarks(doc, pageURL, store, jsLog, DefaultBookmarks())
	} else {
		session = scripting.NewSession(doc, pageURL, store, jsLog)
	}
	if referrer != "" {
		session.SetReferrer(referrer)
	}
	if ua := defaultUserAgent(); ua != "" {
		session.SetUserAgent(ua)
	}
	if langs := defaultLanguages(); len(langs) > 0 {
		session.SetLanguages(langs)
	}
	if c := defaultHTTPClient(); c != nil {
		session.SetHTTPClient(c)
	}
	session.SetBaseDir(baseDir)
	view := &viewState{v: effectiveViewport(doc, defaultViewport())} // Issue #791
	if vw := view.v; vw.Width > 0 {
		session.SetViewport(vw.Width, vw.Height)
	}
	if runJS && scripting.New().Enabled() {
		var geometry geometryCache
		session.SetGeometry(func(n *dom.Node) scripting.Geometry {
			fonts, err := defaultRenderer.fontSet()
			if err != nil {
				return scripting.Geometry{}
			}
			vp := view.get()
			boxes, err := geometry.measure(doc, baseDir, fonts, vp, session.JobsDone())
			if err != nil {
				return scripting.Geometry{}
			}
			box, ok := boxes[n]
			if n.Tag == "html" {
				// The border box follows the content; the client box is
				// the viewport.
				body := boxes[doc.Body]
				pw, ph := vp.points()
				box = layout.BoxGeometry{
					Width: pw, Height: body.Y + body.Height,
					ClientWidth: pw, ClientHeight: ph,
				}
				ok = true
			}
			return scripting.Geometry{
				X: scriptPx(box.X), Y: scriptPx(box.Y), Width: scriptPx(box.Width), Height: scriptPx(box.Height),
				ClientWidth: scriptPx(box.ClientWidth), ClientHeight: scriptPx(box.ClientHeight),
				HasBox: ok,
			}
		})
		scripts := scripting.Collect(doc, localScript(baseDir))
		// With scripts on, <noscript> fallback content is not rendered. The
		// elements stay in the tree so that scripts see them (hydration
		// matches against them); style computation forces display:none on
		// them when ScriptingEnabled is set, so they never reach painting
		// or geometry measurement. Their stylesheets are dropped: a <link>
		// inside <noscript> would otherwise still be fetched, and fail the
		// whole load when it is a root-relative path that cannot be read
		// from disk.
		hideNoscript(doc, session)
		var scriptStart time.Time
		if prof != nil {
			scriptStart = time.Now()
		}
		session.RunContext(ctx, scripts)
		if prof != nil {
			prof.AddExclusive(loadprofile.PhaseScript, time.Since(scriptStart))
		}
	}
	return &Parsed{Doc: doc, BaseDir: baseDir, Session: session, view: view}, nil
}

// Renderer はフォントセットを遅延で一度だけ構築し、レイアウトのたびに使い回します。
// 構築に失敗した場合は固定せず、次の呼び出しで再試行します。
type Renderer struct {
	mu           sync.Mutex
	fonts        *text.FontSet
	fontFamilies map[string]string

	// missingGlyphs is set once any laid-out page contains a character
	// the fonts have no glyph for (drawn as tofu). The viewer reports
	// it when the window closes (Issue #434).
	missingGlyphs atomic.Bool

	// missingRunes holds the distinct missing-glyph runes in
	// first-appearance order across all pages laid out so far, so
	// the exit notice can name them (Issue #491).
	missingMu    sync.Mutex
	missingRunes []rune
	missingSet   map[rune]struct{}

	fontDefaults     *fontdefaults.Table
	fontLang         string
	fontLangExplicit bool

	// fontFallback, if set, builds a FontSet when no system font can be
	// loaded (Issue #339). Only the browser opts in.
	fontFallback func(dirs []string) (*text.FontSet, error)

	// extraFontDirs are searched after the OS font directories (Issue #340).
	extraFontDirs []string

	// usedFontFallback and resolveWantsFallback record how the last font
	// set was built, for NeedsFallbackFonts (Issue #340 §8.2).
	usedFontFallback     bool
	resolveWantsFallback bool

	// loadFontSet overrides text.LoadFontSet when non-nil. Tests use it to
	// simulate an environment without fonts.
	loadFontSet func(paths []string, a, b, c, d string) (*text.FontSet, error)

	images      *imageCache
	asyncImages atomic.Bool
}

// NewRenderer は Renderer を返します。フォントは最初の Layout まで読みません。
func NewRenderer() *Renderer { return &Renderer{} }

// SetFontFamilies sets the viewer's generic font mappings before first use.
func (r *Renderer) SetFontFamilies(families map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fontFamilies = make(map[string]string, len(families))
	for key, value := range families {
		r.fontFamilies[key] = value
	}
	r.fonts = nil
}

// SetFontFallback registers a builder used when loading system fonts fails
// (Issue #339). Without it, a font load failure is an error, as before; the
// browser alone registers one so that it can start without installed fonts.
//
// f is called while the Renderer's lock is held, so it must not call back into
// any method of the Renderer.
func (r *Renderer) SetFontFallback(f func(dirs []string) (*text.FontSet, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fontFallback = f
	r.fonts = nil
}

// SetFontDefaults sets the default font table and UI language used to pick
// generic font families before first use. A nil table keeps the plain
// SetFontFamilies behavior.
func (r *Renderer) SetFontDefaults(t *fontdefaults.Table, lang string, explicit bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fontDefaults = t
	r.fontLang = lang
	r.fontLangExplicit = explicit
	r.fonts = nil
}

// SetExtraFontDirs sets directories searched after the OS font directories,
// such as downloaded fallback font packages (Issue #340). It must be called
// before first use; it drops a cached font set.
func (r *Renderer) SetExtraFontDirs(dirs []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extraFontDirs = append([]string(nil), dirs...)
	r.fonts = nil
}

// NeedsFallbackFonts reports whether the current font resolution
// qualifies for an automatic fallback-font download (Issue #340 §8.2):
// the system font set failed to load, or sans-serif/default resolved
// only at the fallback stage or not at all. It loads the font set if
// needed (the result is cached, as for the first frame).
func (r *Renderer) NeedsFallbackFonts() bool {
	if _, err := r.fontSet(); err != nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.usedFontFallback || r.resolveWantsFallback
}

func (r *Renderer) imageCache() *imageCache {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.images == nil {
		r.images = newImageCache(maxCachedImagePixels)
	}
	return r.images
}

// SetAsyncImages controls whether Page.Draw decodes images asynchronously
// on background goroutines instead of blocking the frame (Issue #495 stage B).
// The default is false (synchronous decode) so headless and export paths
// never miss images.
func (r *Renderer) SetAsyncImages(on bool) {
	r.asyncImages.Store(on)
}

// SetImageDecodeNotify registers a callback invoked whenever an
// asynchronous image decode job completes (on both success and failure),
// so the caller can request a redraw.
func (r *Renderer) SetImageDecodeNotify(f func()) {
	r.imageCache().setNotify(f)
}

// genericFamilies returns the generic family assignments for fonts: the
// default table's resolution when one is set, else the configured mappings.
func (r *Renderer) genericFamilies(fonts *text.FontSet) map[string]string {
	r.resolveWantsFallback = false
	if r.fontDefaults == nil {
		return r.fontFamilies
	}
	families, choices, diags := r.fontDefaults.Resolve(fontdefaults.Source{
		GOOS:         runtime.GOOS,
		Lang:         r.fontLang,
		ExplicitLang: r.fontLangExplicit,
		User:         r.fontFamilies,
	}, fonts.HasFamily)
	for _, d := range diags {
		log.Printf("font configuration: %s", d)
	}
	for _, g := range []string{"sans-serif", "default"} {
		if families[g] == "" {
			r.resolveWantsFallback = true
		}
	}
	for _, c := range choices {
		if c.From == "fallback" && (c.Generic == "sans-serif" || c.Generic == "default") {
			r.resolveWantsFallback = true
		}
	}
	if os.Getenv("ASAGAO_FONT_DEBUG") == "1" {
		for _, c := range choices {
			log.Printf("font configuration: %s -> %s (%s)", c.Generic, c.Family, c.From)
		}
	}
	return families
}

func (r *Renderer) fontSet() (*text.FontSet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fonts != nil {
		return r.fonts, nil
	}
	// Load profiling (Issue #627): the first font-set load is charged
	// to the layout phase — layout cannot start without it, and on a
	// cold start it is often the largest single cost.
	prof := loadprofile.Active()
	var loadStart time.Time
	if prof != nil {
		loadStart = time.Now()
	}
	defer func() {
		if prof != nil {
			prof.AddExclusive(loadprofile.PhaseLayout, time.Since(loadStart))
		}
	}()
	dirs := fontcfg.Gather("")
	paths := fontcfg.Paths(dirs)
	paths = append(paths, r.extraFontDirs...)
	r.usedFontFallback = false
	load := r.loadFontSet
	if load == nil {
		load = text.LoadFontSet
	}
	fonts, err := load(paths, "", "", "", "")
	if err != nil {
		if r.fontFallback == nil {
			return nil, err
		}
		fb, ferr := r.fontFallback(paths)
		if ferr != nil || fb == nil {
			return nil, err
		}
		log.Printf("font configuration: %v; starting with the fallback font", err)
		fonts = fb
		r.usedFontFallback = true
	}
	for _, name := range fonts.SetGenericFamilies(r.genericFamilies(fonts)) {
		log.Printf("font configuration: font family %q is unavailable", name)
	}
	if r.fontDefaults != nil {
		fonts.SetDefaultFallback(true)
	}
	r.fonts = fonts
	return fonts, nil
}

var defaultRenderer = NewRenderer()

// LoadHTML は HTML ファイルを読み、レイアウトして Gio 描画用に記録します。
// ParseFile と、共有の既定 Renderer による Layout を続けて呼ぶ互換ラッパーです。
// ページサイズは A4 固定（@page の size 指定は未対応の実験仕様）です。
func LoadHTML(path string) (*Document, error) {
	// Keep the historical order: fonts load before the file is parsed
	// and its scripts run, so a font failure has no script side effects.
	if _, err := defaultRenderer.fontSet(); err != nil {
		return nil, err
	}
	p, err := ParseFile(path)
	if err != nil {
		return nil, err
	}
	// この一回きりの経路にはタイマーやイベントを受ける主体がいないので、
	// レイアウト後に Session を閉じてタイマーを破棄する。レイアウトは
	// Session のループ上で行い、タイマーの書き換えと競合させない。
	defer p.Session.Close()
	var doc *Document
	var lerr error
	p.Session.Sync(func() { doc, lerr = defaultRenderer.Layout(p) })
	return doc, lerr
}

// Layout は p のシート解決・スタイル計算・レイアウトを行い、描画用に記録します。
// framePage is the layout hook supplying an <iframe>'s live
// document (Issue #819): when the frame element has a running
// sub-session, the sub-session's document tree is laid out on the
// sub-session's own loop — inside the caller's Sync the sub-session
// is parked, so the layout runs through the park job — and layout
// draws the live tree (with its live form controls) instead of the
// srcdoc snapshot. Without a sub-session it returns nil and layout
// falls back to the static sources.
func (p *Parsed) framePage() layout.FramePageFunc {
	if p.Session == nil {
		return nil
	}
	return func(el *dom.Node, fonts *text.FontSet, opt layout.Options, w, h float64) (*layout.Page, error) {
		scale := opt.Scale
		if scale <= 0 {
			scale = 1
		}
		sub := p.Session.FrameSession(el)
		if sub == nil {
			if p.hideFrameNoscript {
				return p.previewFrame(el, fonts, opt, scale, w, h)
			}
			return nil, nil
		}
		doc := sub.Document()
		if doc == nil {
			return nil, nil
		}
		var fp *layout.Page
		var err error
		sub.Sync(func() {
			fp, err = layout.LayoutFrameTree(doc, p.BaseDir, fonts, opt, scale, w, h)
		})
		return fp, err
	}
}

func (r *Renderer) Layout(p *Parsed) (*Document, error) {
	fonts, err := r.fontSet()
	if err != nil {
		return nil, err
	}
	// Remote frame documents are drawn from their live trees
	// through the frame hook (see framePage); the srcdoc snapshot
	// remains only for layouts that run without one (Issue #819).
	doc, baseDir := p.Doc, p.BaseDir
	if rec := loadprofile.Active(); rec != nil {
		// Node count of the final document (Issue #658); the walk runs
		// only when profiling.
		var n int64
		var walk func(*dom.Node)
		walk = func(nd *dom.Node) {
			n++
			for _, c := range nd.Children {
				walk(c)
			}
		}
		if root := dom.RootOf(doc.Body); root != nil {
			walk(root)
		}
		rec.AddCount("dom.nodes", n)
	}
	pages, styles, err := layoutPageWithBoxes(doc, baseDir, fonts, true, p.Viewport(), nil, p.framePage())
	if err != nil {
		return nil, err
	}

	canvas := canvasColor(doc, styles)
	b := &builder{
		fonts:    fonts,
		rootDir:  baseDir,
		canvas:   canvas,
		glyphs:   map[glyphKey][]text.Segment{},
		emojiOps: map[*text.EmojiGlyph]paint.ImageOp{},
		cache:    r.imageCache(),
		async:    r.asyncImages.Load(),
	}
	out := &Document{Targets: map[string]Target{}, DOM: doc, Session: p.Session, Background: canvas, styles: styles}
	for i, p := range pages {
		gp, err := b.record(p)
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", i, err)
		}
		out.Pages = append(out.Pages, gp)
		for _, t := range p.Targets {
			if t.ID != "" {
				if _, ok := out.Targets[t.ID]; !ok {
					out.Targets[t.ID] = Target{Page: i, X: t.X, Y: t.Y}
				}
			}
		}
	}
	// Only a fully built Document counts: a page whose recording
	// failed above was never shown, so it must not set the flag.
	r.noteMissingGlyphs(pages, fonts)
	return out, nil
}

// MissingGlyphs reports whether any page laid out by this Renderer so
// far contained a character the fonts have no glyph for (drawn as
// tofu). The viewer reads it when the window closes (Issue #434).
func (r *Renderer) MissingGlyphs() bool { return r.missingGlyphs.Load() }

// MissingGlyphRunes returns a copy of the distinct characters that
// could not be displayed, in first-appearance order across all pages
// laid out so far (Issue #491).
func (r *Renderer) MissingGlyphRunes() []rune {
	r.missingMu.Lock()
	defer r.missingMu.Unlock()
	return append([]rune(nil), r.missingRunes...)
}

// noteMissingGlyphs records in the Renderer the characters in the
// final drawing items of pages that no face can draw. It runs on
// every layout (not only until the first hit), so characters first
// seen on later pages are recorded too.
func (r *Renderer) noteMissingGlyphs(pages []*layout.Page, fonts *text.FontSet) {
	runes := layout.MissingGlyphRunes(pages, fonts)
	if len(runes) == 0 {
		return
	}
	r.missingMu.Lock()
	defer r.missingMu.Unlock()
	if r.missingSet == nil {
		r.missingSet = map[rune]struct{}{}
	}
	for _, ru := range runes {
		if _, ok := r.missingSet[ru]; ok {
			continue
		}
		r.missingSet[ru] = struct{}{}
		r.missingRunes = append(r.missingRunes, ru)
	}
	r.missingGlyphs.Store(true)
}

// LayoutRecordingBoxes is Layout plus one extra layout pass that
// records every element's border box into the returned Document
// (see ElementBoxes). The viewer's hit testing needs real border
// boxes — including padding and border areas, which no drawing
// item traces back to the element — while the conversion paths do
// not, so the extra pass is opt-in here rather than in Layout.
func (r *Renderer) LayoutRecordingBoxes(p *Parsed) (*Document, error) {
	out, err := r.Layout(p)
	if err != nil {
		return nil, err
	}
	fonts, err := r.fontSet()
	if err != nil {
		return nil, err
	}
	boxes := make(map[*dom.Node]layout.BoxGeometry)
	if _, _, err := layoutPageWithBoxes(p.Doc, p.BaseDir, fonts, true, p.Viewport(), boxes, p.framePage()); err != nil {
		return nil, err
	}
	out.boxes = boxes
	out.addPlaintextEditors()
	return out, nil
}

type glyphKey struct {
	face *text.Face
	gid  uint16
}

type builder struct {
	fonts   *text.FontSet
	rootDir string
	canvas  color.NRGBA
	// mu guards the caches below: band recording runs in parallel
	// (see Page.Draw), so every map access goes through it. Loads and
	// rasterization happen outside the lock; only the map operations
	// are serialized. The clip stack is NOT shared state: each
	// recording keeps its own (recordBand, DrawPinned). Images and
	// SVG sources are not kept in these maps either: they live in
	// the shared imageCache (the cache field below), which has its
	// own locking and deduplication.
	mu     sync.Mutex
	glyphs map[glyphKey][]text.Segment
	// emojiOps caches the image op of each color emoji bitmap.
	emojiOps map[*text.EmojiGlyph]paint.ImageOp
	// gradOps caches each linear gradient's rasterized image op, so
	// redraws (scrolling, invalidation) do not rasterize it again.
	gradOps map[string]paint.ImageOp
	// cache is the image cache shared across layouts (owned by the
	// Renderer; a private one is created for builders built without
	// one, e.g. in tests). async enables the stage-B asynchronous
	// decode path for this builder's documents.
	cache *imageCache
	async bool
}

func (b *builder) imgCache() *imageCache {
	if b.cache == nil {
		b.cache = newImageCache(maxCachedImagePixels)
	}
	return b.cache
}

// pendingSink collects the cache keys of images that were still
// decoding during one band recording. Each recording owns its sink:
// bands record in parallel, so — like the clip stack — this must
// not be shared builder state. A nil sink collects nothing (pinned
// items are redrawn every frame, and prefetching only warms the
// cache; neither registers pending bands).
type pendingSink struct {
	keys []string
}

func (s *pendingSink) note(b *builder, key string) {
	if s != nil && b.async {
		s.keys = append(s.keys, key)
	}
}

// detectStandaloneImage reports whether data is a standalone image
// (SVG, PNG, JPEG, or GIF), returning its MIME type and intrinsic width.
func detectStandaloneImage(data []byte) (mime string, width int, ok bool) {
	if svgimg.IsSVG(data) {
		w, _, _ := svgimg.Config(data)
		return "image/svg+xml", w, true
	}
	if cfg, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return "image/" + format, cfg.Width, true
	}
	return "", 0, false
}

// wrapImageHTML wraps a standalone image in a minimal HTML page
// containing an <img> data URI so the existing layout, viewer and
// export pipelines display it like any other image.
func wrapImageHTML(data []byte, mime string, width int, title string) []byte {
	imgStyle := ""
	if width > 0 && float64(width)*0.75 > a4Width {
		imgStyle = "img{width:100%}"
	}
	src := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	return []byte(fmt.Sprintf(
		"<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>%s</title><style>body{margin:0}%s</style></head><body><img src=\"%s\"></body></html>",
		html.EscapeString(title), imgStyle, src,
	))
}

const (
	a4Width  = 595.28
	a4Height = 841.89
)

// canvasColor resolves the document's canvas background the way CSS
// prescribes: the root (html) element's background wins, then the
// body's, then white. A fully transparent background counts as
// unset; a translucent one is composited over white.
func canvasColor(doc *dom.Document, styles *css.Computed) color.NRGBA {
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	var root *dom.Node
	for n := doc.Body; n != nil; n = n.Parent {
		root = n
	}
	for _, n := range []*dom.Node{root, doc.Body} {
		if n == nil {
			continue
		}
		bg := styles.Style(n).BackgroundColor
		if bg == nil || bg.Alpha() <= 0 {
			continue
		}
		c := toNRGBA(*bg)
		if a := bg.Alpha(); a < 1 {
			blend := func(v uint8) uint8 {
				return uint8(math.Round(float64(v)*a + 255*(1-a)))
			}
			c = color.NRGBA{R: blend(c.R), G: blend(c.G), B: blend(c.B), A: 0xff}
		}
		return c
	}
	return white
}

func (b *builder) record(p *layout.Page) (*Page, error) {
	editors := editorNodes(p.Controls)
	items := make([]layout.Item, 0, len(p.Items))
	var txt strings.Builder
	for _, it := range p.Items {
		if ti, ok := it.(layout.TextItem); ok {
			txt.WriteString(ti.Text)
			if replacedByEditor(editors, ti) {
				continue // ビューアが Gio の Editor を重ねて描く
			}
		}
		if ri, ok := it.(layout.RectItem); ok && isCheckMark(ri) {
			continue // ビューアが状態に応じて印を描く
		}
		items = append(items, it)
	}
	return &Page{
		Width:    p.Width,
		Height:   p.Height,
		Links:    p.Links,
		Labels:   p.Labels,
		Controls: p.Controls,
		Pins:     p.Pins,
		Text:     txt.String(),
		items:    items,
		builder:  b,
		bands:    map[int]*pageBand{},
	}, nil
}

// Draw は、ページの縦方向 [minY, maxY]（pt）に重なる帯の描画オペレーションを
// ops に追加します。各帯は初回描画時に一度だけ記録してキャッシュするため、
// 長い連続ページでも画面外のパスを GPU へ送らず、スクロール中もパスキャッシュが効きます。
// Draw は同じ Page に対して並行に呼んではいけません（帯キャッシュは
// 呼び出し側の直列化を前提にしています）。1 回の Draw の中での帯記録
// 自体は並列化されます。
func (p *Page) Draw(ops *op.Ops, minY, maxY float64) {
	p.draw(ops, minY, maxY)
}

// DrawScaled は Draw と同じですが、帯境界を表示倍率 k（device px / pt）の
// デバイスピクセルへスナップします（Issue #801）。k が変わると記録済みの帯は
// 捨てて作り直します。
func (p *Page) DrawScaled(ops *op.Ops, minY, maxY float64, k float64) {
	if p == nil {
		return
	}
	p.setBandScale(k)
	p.draw(ops, minY, maxY)
}

// bandHeightPt は実際の帯高さ（pt）です。倍率が設定済みなら帯のデバイス
// ピクセル数を倍率で割った値、未設定なら bandHeight です。
func (p *Page) bandHeightPt() float64 {
	if p.bandScale > 0 && p.bandPx > 0 {
		return float64(p.bandPx) / p.bandScale
	}
	return bandHeight
}

// setBandScale は帯境界をスナップする表示倍率を設定します。帯番号の意味が
// 変わるので、変化したときは帯・索引・保留画像を捨てます。
func (p *Page) setBandScale(k float64) {
	if math.IsNaN(k) || math.IsInf(k, 0) || k <= 0 {
		return
	}
	px := max(1, int(math.Round(bandHeight*k)))
	if k == p.bandScale && px == p.bandPx {
		return
	}
	p.bandScale = k
	p.bandPx = px
	p.bands = map[int]*pageBand{}
	p.bandIdx = nil
	p.pendingImages = nil
}

func (p *Page) draw(ops *op.Ops, minY, maxY float64) {
	if p == nil || p.builder == nil || p.Height <= 0 {
		return
	}
	if minY < 0 {
		minY = 0
	}
	if maxY > p.Height {
		maxY = p.Height
	}
	if maxY <= minY {
		return
	}
	bh := p.bandHeightPt()
	first := int(math.Floor(minY / bh))
	last := int(math.Ceil(maxY/bh)) - 1
	maxBand := int(math.Ceil(p.Height/bh)) - 1
	if first < 0 {
		first = 0
	}
	if last > maxBand {
		last = maxBand
	}
	var missing []int
	for idx := first; idx <= last; idx++ {
		if p.bands[idx] == nil {
			missing = append(missing, idx)
		}
	}
	if len(missing) >= 4 && runtime.GOMAXPROCS(0) > 1 {
		// A full-page draw (export, first display of a long page):
		// record the missing bands in parallel. Each band records
		// into its own op.Ops; the shared builder caches are locked,
		// and the band index is built before the goroutines start.
		p.getBandIndex()
		recorded := make([]*pageBand, len(missing))
		workers := min(runtime.GOMAXPROCS(0), len(missing))
		jobs := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					recorded[i] = p.recordBand(missing[i])
				}
			}()
		}
		for i := range missing {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		for i, idx := range missing {
			p.bands[idx] = recorded[i]
			p.notePendingBand(idx, recorded[i])
		}
	} else {
		for _, idx := range missing {
			band := p.recordBand(idx)
			p.bands[idx] = band
			p.notePendingBand(idx, band)
		}
	}
	for idx := first; idx <= last; idx++ {
		p.bands[idx].call.Add(ops)
	}
}

// notePendingBand merges a freshly recorded band's pending image
// keys into Page.pendingImages. It runs on the Draw goroutine after
// the band has been stored, never inside recordBand, so parallel
// band recording does not race on the map.
func (p *Page) notePendingBand(idx int, band *pageBand) {
	if band == nil || len(band.pending) == 0 {
		return
	}
	if p.pendingImages == nil {
		p.pendingImages = map[string]map[int]bool{}
	}
	for _, key := range band.pending {
		bands := p.pendingImages[key]
		if bands == nil {
			bands = map[int]bool{}
			p.pendingImages[key] = bands
		}
		bands[idx] = true
	}
}

func (p *Page) recordBand(idx int) *pageBand {
	bandTop, bandBottom := p.bandTopBottom(idx)
	ops := new(op.Ops)
	rec := op.Record(ops)
	// 非同期デコード待ちの画像は、この記録専用の pendingSink に集める
	// （帯は並列に記録されるため、builder 共有の収集状態は持てない）。
	// ピン留め（DrawPinned）は毎フレーム描き直すので sink を渡さず、
	// 保留登録は行わない。
	pending := &pendingSink{}
	// 帯境界は pt では端数になり得る（デバイスピクセルへスナップ済み）ので、
	// int へ丸めず float のパスでクリップする（Issue #801）。
	var bandPath clip.Path
	bandPath.Begin(ops)
	bandPath.MoveTo(fpt(0, bandTop))
	bandPath.LineTo(fpt(p.Width, bandTop))
	bandPath.LineTo(fpt(p.Width, bandBottom))
	bandPath.LineTo(fpt(0, bandBottom))
	bandPath.Close()
	bandClip := clip.Outline{Path: bandPath.End()}.Op().Push(ops)
	// 帯のページ背景（文書の canvas 色）
	p.builder.fillRect(ops, 0, bandTop, p.Width, bandBottom-bandTop, p.builder.canvas)
	// ピン留めアイテムは DrawPinned が描くので索引に入らない。
	// The clip stack is local to this recording: bands record in
	// parallel, and the stack is balanced within one band.
	var clips []layerStack
	bi := p.getBandIndex()
	for _, i := range p.bandEmission(idx) {
		it := p.items[i]
		switch bi.entries[i].kind {
		case bandClipStart:
			clips = append(clips, pushLayer(ops, it.(layout.ClipItem)))
		case bandClipEnd:
			if n := len(clips); n > 0 {
				clips[n-1].Pop()
				clips = clips[:n-1]
			}
		case bandRegular:
			p.builder.itemInBand(ops, it, bandTop, bandBottom, &clips, pending)
		}
	}
	for len(clips) > 0 {
		s := clips[len(clips)-1]
		clips = clips[:len(clips)-1]
		s.Pop()
	}
	bandClip.Pop()
	return &pageBand{call: rec.Stop(), ops: ops, pending: pending.keys}
}

func itemYRange(it layout.Item) (minY, maxY float64, ok bool) {
	switch it := it.(type) {
	case layout.TextItem:
		ascent := max(it.Size*2.0, 16)
		descent := max(it.Size*1.0, 8)
		return it.Y - ascent, it.Y + descent, true
	case layout.RectItem:
		lw := it.LineWidth
		if it.Stroke != nil && lw <= 0 {
			lw = 0.5
		}
		pad := lw / 2
		return it.Y - pad, it.Y + it.H + pad, true
	case layout.LineItem:
		lw := it.LineWidth
		if lw <= 0 {
			lw = 0.5
		}
		pad := lw / 2
		return min(it.Y1, it.Y2) - pad, max(it.Y1, it.Y2) + pad, true
	case layout.ImageItem:
		return it.Y, it.Y + it.H, true
	case layout.BackgroundImageItem:
		return it.Y, it.Y + it.H, true
	case layout.GradientItem:
		return it.Y, it.Y + it.H, true
	default:
		return 0, 0, false
	}
}

// EditorBacked は、ビューアがエンジンの静的描画の代わりに Gio の Editor で
// 置き換える部品かどうかを返します。kind は layout.Control.Kind です。
// エンジンがテキストとして描く部品（テキスト系と未知の type）と textarea が対象です。
func EditorBacked(kind string) bool {
	if kind == "contenteditable" {
		return true
	}
	switch kind {
	case "checkbox", "radio", "submit", "reset", "button", "image", "select", "hidden",
		"file", "date", "month", "week", "time", "datetime-local", "range", "color",
		"progress", "meter", "summary":
		return false
	}
	return true
}

// editorNodes は、ビューアが現在の値を自前で描く部品（EditorBacked な部品と
// select）のノード集合を返します。select の静的ラベルは初期選択のままなので除きます。
// 矢印の線（LineItem）は残ります。
func editorNodes(cs []layout.Control) map[*dom.Node]bool {
	m := make(map[*dom.Node]bool, len(cs))
	for _, c := range cs {
		if EditorBacked(c.Kind) || c.Kind == "select" {
			m[c.Node] = true
		}
	}
	return m
}

// replacedByEditor は、その文字が Editor で置き換える部品自身のラベル
// かどうかを返します。判定は座標ではなく、文字がどのノードから描かれたか
// （layout.TextItem.Control）で行うので、部品に重なった通常テキストは
// 消えません。
func replacedByEditor(editors map[*dom.Node]bool, it layout.TextItem) bool {
	return it.Control != nil && editors[it.Control]
}

// isCheckMark は、その矩形が checkbox / radio のチェック印（layout.RectItem.Control）
// かどうかを返します。印はビューアが State に応じて描くので静的描画から除きます。
// 枠は Control を持たないので残ります。
func isCheckMark(it layout.RectItem) bool {
	n := it.Control
	if n == nil || n.Tag != "input" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(n.Attr["type"])) {
	case "checkbox", "radio":
		return true
	}
	return false
}

// clips is the recording's own clip stack, shared with the caller's
// band emission loop so ClipItems interleave with indexed clip
// boundaries in the same stack.
func (b *builder) itemInBand(ops *op.Ops, it layout.Item, bandTop, bandBottom float64, clips *[]layerStack, pending *pendingSink) {
	switch it := it.(type) {
	case layout.TextItem:
		b.textItem(ops, it)
	case layout.RectItem:
		b.rectItem(ops, it)
	case layout.LineItem:
		b.lineItem(ops, it, bandTop, bandBottom)
	case layout.ImageItem:
		if a := it.Alpha(); a < 1 {
			defer paint.PushOpacity(ops, float32(a)).Pop()
		}
		if it.ClipW > 0 && it.ClipH > 0 {
			cr := clip.Rect{Min: image.Pt(int(it.ClipX), int(it.ClipY)), Max: image.Pt(int(it.ClipX+it.ClipW+0.5), int(it.ClipY+it.ClipH+0.5))}
			st := cr.Push(ops)
			b.imageItem(ops, it.Src, it.Dir, it.X, it.Y, it.W, it.H, pending)
			st.Pop()
		} else {
			b.imageItem(ops, it.Src, it.Dir, it.X, it.Y, it.W, it.H, pending)
		}
	case layout.BackgroundImageItem:
		b.backgroundItem(ops, it, bandTop, bandBottom, pending)
	case layout.GradientItem:
		b.gradientItem(ops, it, bandTop, bandBottom)
	case layout.ClipItem:
		if it.End {
			if n := len(*clips); n > 0 {
				(*clips)[n-1].Pop()
				*clips = (*clips)[:n-1]
			}
		} else {
			*clips = append(*clips, pushLayer(ops, it))
		}
	}
}

// layerStack is one open ClipItem: a clip, or an opacity group drawn
// as a Gio opacity layer (composited once, Issue #695).
type layerStack struct {
	clip    clip.Stack
	opacity paint.OpacityStack
	group   bool
}

// pushLayer starts the clip or opacity group of a ClipItem start.
func pushLayer(ops *op.Ops, ci layout.ClipItem) layerStack {
	if a, ok := ci.Group(); ok {
		return layerStack{opacity: paint.PushOpacity(ops, float32(a)), group: true}
	}
	r := clip.Rect{Min: image.Pt(int(ci.X), int(ci.Y)), Max: image.Pt(int(ci.X+ci.W+0.5), int(ci.Y+ci.H+0.5))}
	return layerStack{clip: r.Push(ops)}
}

// Pop ends the layer.
func (l layerStack) Pop() {
	if l.group {
		l.opacity.Pop()
	} else {
		l.clip.Pop()
	}
}

func toNRGBA(c css.Color) color.NRGBA {
	u := func(v float64) uint8 {
		if math.IsNaN(v) {
			return 0
		}
		return uint8(math.Round(min(max(v, 0), 1) * 255))
	}
	return color.NRGBA{R: u(c.R), G: u(c.G), B: u(c.B), A: u(c.Alpha())}
}

func fpt(x, y float64) f32.Point { return f32.Pt(float32(x), float32(y)) }

const kappa = 0.5522847498307936

// roundedRectPath は角丸矩形のパスを作ります。rx/ry は [左上, 右上, 右下, 左下] です。
func roundedRectPath(p *clip.Path, x, y, w, h float64, rx, ry [4]float64) {
	var cx, cy [4]float64
	for i := range rx {
		cx[i] = min(max(rx[i], 0), w/2)
		cy[i] = min(max(ry[i], 0), h/2)
		if !(cx[i] > 0 && cy[i] > 0) {
			cx[i], cy[i] = 0, 0
		}
	}
	p.MoveTo(fpt(x+cx[0], y))
	// 上辺 → 右上角
	p.LineTo(fpt(x+w-cx[1], y))
	if cx[1] > 0 {
		p.CubeTo(fpt(x+w-cx[1]+kappa*cx[1], y), fpt(x+w, y+cy[1]-kappa*cy[1]), fpt(x+w, y+cy[1]))
	} else {
		p.LineTo(fpt(x+w, y))
	}
	// 右辺 → 右下角
	p.LineTo(fpt(x+w, y+h-cy[2]))
	if cx[2] > 0 {
		p.CubeTo(fpt(x+w, y+h-cy[2]+kappa*cy[2]), fpt(x+w-cx[2]+kappa*cx[2], y+h), fpt(x+w-cx[2], y+h))
	} else {
		p.LineTo(fpt(x+w, y+h))
	}
	// 下辺 → 左下角
	p.LineTo(fpt(x+cx[3], y+h))
	if cx[3] > 0 {
		p.CubeTo(fpt(x+cx[3]-kappa*cx[3], y+h), fpt(x, y+h-cy[3]+kappa*cy[3]), fpt(x, y+h-cy[3]))
	} else {
		p.LineTo(fpt(x, y+h))
	}
	// 左辺 → 左上角
	p.LineTo(fpt(x, y+cy[0]))
	if cx[0] > 0 {
		p.CubeTo(fpt(x, y+cy[0]-kappa*cy[0]), fpt(x+cx[0]-kappa*cx[0], y), fpt(x+cx[0], y))
	} else {
		p.LineTo(fpt(x, y))
	}
	p.Close()
}

func (b *builder) fillPath(ops *op.Ops, col color.NRGBA, build func(p *clip.Path)) {
	var p clip.Path
	p.Begin(ops)
	build(&p)
	paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
}

func (b *builder) fillRect(ops *op.Ops, x, y, w, h float64, col color.NRGBA) {
	b.fillPath(ops, col, func(p *clip.Path) {
		roundedRectPath(p, x, y, w, h, [4]float64{}, [4]float64{})
	})
}

func (b *builder) rectItem(ops *op.Ops, it layout.RectItem) {
	if it.W <= 0 || it.H <= 0 {
		return
	}
	if it.Fill != nil {
		col := toNRGBA(*it.Fill)
		b.fillPath(ops, col, func(p *clip.Path) {
			roundedRectPath(p, it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY)
		})
	}
	if it.Stroke != nil {
		lw := it.LineWidth
		if lw <= 0 {
			lw = 0.5
		}
		var p clip.Path
		p.Begin(ops)
		roundedRectPath(&p, it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY)
		paint.FillShape(ops, toNRGBA(*it.Stroke), clip.Stroke{Path: p.End(), Width: float32(lw)}.Op())
	}
}

func (b *builder) lineItem(ops *op.Ops, it layout.LineItem, bandTop, bandBottom float64) {
	lw := it.LineWidth
	if lw <= 0 {
		lw = 0.5
	}
	length := math.Hypot(it.X2-it.X1, it.Y2-it.Y1)
	if length == 0 {
		return
	}
	col := toNRGBA(it.Color)
	ux, uy := (it.X2-it.X1)/length, (it.Y2-it.Y1)/length
	switch it.Style {
	case "dashed":
		var p clip.Path
		started := false
		for t := 0.0; t < length; t += 5 * lw {
			e := min(t+3*lw, length)
			y1, y2 := it.Y1+uy*t, it.Y1+uy*e
			if max(y1, y2)+lw < bandTop || min(y1, y2)-lw > bandBottom {
				continue
			}
			if !started {
				p.Begin(ops)
				started = true
			}
			p.MoveTo(fpt(it.X1+ux*t, y1))
			p.LineTo(fpt(it.X1+ux*e, y2))
		}
		if started {
			paint.FillShape(ops, col, clip.Stroke{Path: p.End(), Width: float32(lw)}.Op())
		}
	case "dotted":
		r := lw / 2
		var p clip.Path
		started := false
		for t := 0.0; t <= length; t += 2 * lw {
			cx, cy := it.X1+ux*t, it.Y1+uy*t
			if cy+r < bandTop || cy-r > bandBottom {
				continue
			}
			if !started {
				p.Begin(ops)
				started = true
			}
			// 円を4つの四分弧で描く
			p.MoveTo(fpt(cx+r, cy))
			p.CubeTo(fpt(cx+r, cy+kappa*r), fpt(cx+kappa*r, cy+r), fpt(cx, cy+r))
			p.CubeTo(fpt(cx-kappa*r, cy+r), fpt(cx-r, cy+kappa*r), fpt(cx-r, cy))
			p.CubeTo(fpt(cx-r, cy-kappa*r), fpt(cx-kappa*r, cy-r), fpt(cx, cy-r))
			p.CubeTo(fpt(cx+kappa*r, cy-r), fpt(cx+r, cy-kappa*r), fpt(cx+r, cy))
			p.Close()
		}
		if started {
			paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
		}
	default:
		var p clip.Path
		p.Begin(ops)
		p.MoveTo(fpt(it.X1, it.Y1))
		p.LineTo(fpt(it.X2, it.Y2))
		paint.FillShape(ops, col, clip.Stroke{Path: p.End(), Width: float32(lw)}.Op())
	}
}

func (b *builder) textFace(it layout.TextItem) *text.Face {
	if it.Face != nil {
		return it.Face
	}
	return b.fonts.BaseFace(it.Bold, it.Italic)
}

func (b *builder) textItem(ops *op.Ops, it layout.TextItem) {
	face := b.textFace(it)
	if face == nil || !(it.Size > 0) {
		return
	}
	gs := it.Size / face.UnitsPerEm()
	penX := it.X
	col := toNRGBA(it.Color)
	var p clip.Path
	started := false
	flush := func() {
		if started {
			p.Close()
			paint.FillShape(ops, col, clip.Outline{Path: p.End()}.Op())
			started = false
		}
	}
	for _, ch := range it.Text {
		if ch < 0x20 {
			continue
		}
		if text.IsEmojiJoiner(ch) {
			continue
		}
		if em := b.fonts.EmojiFor(face, ch); em != nil {
			flush()
			b.emojiGlyph(ops, em.Glyph(ch), penX, it.Y, it.Size)
			penX += em.Advance(ch, it.Size)
			continue
		}
		gid := face.GlyphID(ch)
		key := glyphKey{face, gid}
		b.mu.Lock()
		segs, ok := b.glyphs[key]
		b.mu.Unlock()
		if !ok {
			segs = face.GlyphOutline(gid)
			b.mu.Lock()
			b.glyphs[key] = segs
			b.mu.Unlock()
		}
		bx := penX
		for _, s := range segs {
			tp := func(pt text.Point) f32.Point {
				return fpt(bx+pt.X*gs, it.Y-pt.Y*gs)
			}
			switch s.Type {
			case text.SegMoveTo:
				if started {
					p.Close()
				} else {
					p.Begin(ops)
					started = true
				}
				p.MoveTo(tp(s.Points[0]))
			case text.SegLineTo:
				if started {
					p.LineTo(tp(s.Points[0]))
				}
			case text.SegQuadTo:
				if started {
					p.QuadTo(tp(s.Points[0]), tp(s.Points[1]))
				}
			case text.SegCubeTo:
				if started {
					p.CubeTo(tp(s.Points[0]), tp(s.Points[1]), tp(s.Points[2]))
				}
			}
		}
		penX += face.Advance(ch, it.Size)
	}
	flush()
	if it.Underline {
		w := penX - it.X
		th := max(it.Size/18, 0.5)
		b.fillRect(ops, it.X, it.Y+it.Size*0.12, w, th, col)
	}
	if it.LineThrough {
		w := penX - it.X
		th := max(it.Size/18, 0.5)
		b.fillRect(ops, it.X, it.Y-it.Size*0.35, w, th, col)
	}
}

// emojiGlyph draws a color emoji bitmap with its pen position at (x, baseline)
// for text of the given size.
func (b *builder) emojiGlyph(ops *op.Ops, g *text.EmojiGlyph, x, baseline, size float64) {
	bd := g.Image.Bounds()
	iw, ih := bd.Dx(), bd.Dy()
	if iw == 0 || ih == 0 || g.PPEM <= 0 {
		return
	}
	b.mu.Lock()
	io, ok := b.emojiOps[g]
	b.mu.Unlock()
	if !ok {
		io = paint.NewImageOp(g.Image)
		io.Filter = paint.FilterLinear
		b.mu.Lock()
		b.emojiOps[g] = io
		b.mu.Unlock()
	}
	sc := size / g.PPEM
	left := x + g.OriginX*sc
	top := baseline - (g.OriginY+float64(ih))*sc
	off := op.Affine(f32.Affine2D{}.Offset(f32.Pt(float32(left), float32(top)))).Push(ops)
	scale := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(float32(sc), float32(sc)))).Push(ops)
	io.Add(ops)
	paint.PaintOp{}.Add(ops)
	scale.Pop()
	off.Pop()
}

// svgRasterSize picks the rasterization size for an SVG shown
// at hintW x hintH pt: at least the intrinsic size and at least
// twice the display size in px (1 pt = 1/72 in, 1 px = 1/96 in),
// at most 2048 px a side, so an enlarged SVG stays sharp without
// unbounded memory.
func svgRasterSize(cw, ch int, hintW, hintH float64) (int, int) {
	tw, th := cw, ch
	if hintW > 0 && hintH > 0 {
		if dw := int(hintW * 96 / 72 * 2); dw > tw {
			tw = dw
		}
		if dh := int(hintH * 96 / 72 * 2); dh > th {
			th = dh
		}
	}
	if tw > 2048 {
		th = th * 2048 / tw
		tw = 2048
	}
	if th > 2048 {
		tw = tw * 2048 / th
		th = 2048
	}
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	return tw, th
}

func resolveImagePath(src, dir string) string {
	if filepath.IsAbs(src) {
		return src
	}
	return filepath.Join(dir, src)
}

// imageKey は画像キャッシュのキーを返します。
// data URI は内容そのものがキーになるためスタンプを付けずに返します。
// ファイル参照はローカルファイルの更新や初回失敗後の復旧を反映できるよう、
// ベストエフォートで os.Stat の更新時刻（UnixNano）とサイズを末尾に付けます。
// rootDir の制限は読み込み側（filex.ReadUnder）が担保するため、
// Stat は通常の os.Stat で問題ありません。
func (b *builder) imageKey(src, dir string) string {
	if len(src) >= 5 && strings.EqualFold(src[:5], "data:") {
		return src
	}
	base := dir + "\x00" + src
	fi, err := os.Stat(resolveImagePath(src, dir))
	if err != nil {
		return base
	}
	return base + "\x00" + strconv.FormatInt(fi.ModTime().UnixNano(), 10) + ":" + strconv.FormatInt(fi.Size(), 10)
}

func svgRasterKey(base string, tw, th int) string {
	return base + "\x00svg" + strconv.Itoa(tw) + "x" + strconv.Itoa(th)
}

// rasterTargetSize はラスタ画像を表示サイズ hintW x hintH pt で出すときの
// 保持上限（px）を返します。換算は SVG の svgRasterSize と同じ
// hint * 96 / 72 * 2（表示 px の2倍の余裕）、1辺の上限は 2048 です。
// hint のどちらかが 0 以下なら (0, 0) を返し、呼び出し側は従来どおり
// 原寸でデコードします。ラスタは拡大しないので、原寸との比較は
// resizeRasterImage 側で行います。
func rasterTargetSize(hintW, hintH float64) (int, int) {
	if hintW <= 0 || hintH <= 0 {
		return 0, 0
	}
	tw := int(hintW * 96 / 72 * 2)
	th := int(hintH * 96 / 72 * 2)
	if tw > 2048 {
		tw = 2048
	}
	if th > 2048 {
		th = 2048
	}
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	return tw, th
}

// rasterImageKey は縮小済みラスタ画像のキャッシュキーです。
// ow x oh は縮小後の出力寸法で、同じ画像が異なる表示サイズで
// 使われたとき、小さい表示用に縮小した結果を大きい表示へ
// 使い回さないために、base キーとは分けます（SVG の svgRasterKey と同じ）。
func rasterImageKey(base string, ow, oh int) string {
	return base + "\x00img" + strconv.Itoa(ow) + "x" + strconv.Itoa(oh)
}

// rasterOutSize は原寸 iw x ih を目標上限 tw x th に収める出力寸法を
// 返します。アスペクト比は維持し、拡大はしません。目標以下なら
// 原寸をそのまま返します。
func rasterOutSize(iw, ih, tw, th int) (int, int) {
	if tw <= 0 || th <= 0 || (iw <= tw && ih <= th) {
		return iw, ih
	}
	scale := float64(tw) / float64(iw)
	if s := float64(th) / float64(ih); s < scale {
		scale = s
	}
	if scale >= 1 {
		return iw, ih
	}
	return max(int(float64(iw)*scale+0.5), 1), max(int(float64(ih)*scale+0.5), 1)
}

// resizeRasterImage は画像が目標寸法 tw x th を超える場合だけ、
// アスペクト比を保って縮小したコピーを返します。目標以下なら
// （拡大になる場合を含め）src をそのまま返します。
func resizeRasterImage(src image.Image, tw, th int) image.Image {
	bounds := src.Bounds()
	iw, ih := bounds.Dx(), bounds.Dy()
	ow, oh := rasterOutSize(iw, ih, tw, th)
	if ow == iw && oh == ih {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, ow, oh))
	// 縮小率が大きいと CatmullRom はカーネルの support が広がって
	// 極端に遅くなるため、PNG 経路（internal/raster）と同じ
	// ApproxBiLinear を使います。保持は表示 px の2倍の寸法なので、
	// サンプリングの粗さは表示では目立ちません。
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)
	return dst
}

func (b *builder) readImageData(src, dir string) ([]byte, error) {
	data, isData, err := datauri.Decode(src)
	if err != nil {
		return nil, err
	}
	if isData {
		return data, nil
	}
	return filex.ReadUnder(b.rootDir, resolveImagePath(src, dir), 64<<20, false)
}

func (b *builder) loadSVGRaster(cache *imageCache, base string, sv svgSource, hintW, hintH float64, pending *pendingSink) (paint.ImageOp, int, int, bool) {
	tw, th := svgRasterSize(sv.w, sv.h, hintW, hintH)
	skey := svgRasterKey(base, tw, th)
	if op, w, h, ok := cache.lookup(skey); ok {
		return op, w, h, true
	}
	job := func() (paint.ImageOp, int, int, error) {
		img, err := svgimg.Rasterize(sv.data, tw, th)
		if err != nil {
			return paint.ImageOp{}, 0, 0, err
		}
		op := paint.NewImageOp(img)
		sz := op.Size()
		return op, sz.X, sz.Y, nil
	}
	if b.async {
		op, w, h, ok := cache.ensureAsync(skey, job)
		if !ok {
			if st, exists := cache.jobState(skey); !exists || st != imageFailed {
				pending.note(b, skey)
			}
			return paint.ImageOp{}, 0, 0, false
		}
		return op, w, h, true
	}
	return cache.ensureSync(skey, job)
}

func (b *builder) loadImageOp(src, dir string, hintW, hintH float64, pending *pendingSink) (paint.ImageOp, int, int, bool) {
	cache := b.imgCache()
	base := b.imageKey(src, dir)
	if op, w, h, ok := cache.lookup(base); ok {
		return op, w, h, true
	}
	if sv, ok := cache.svgSource(base); ok {
		return b.loadSVGRaster(cache, base, sv, hintW, hintH, pending)
	}
	targetW, targetH := rasterTargetSize(hintW, hintH)

	// ジョブの登録キー（Issue #627 案3）。初回は base キーを使うのが
	// 既存の契約（ジョブ状態と pending は base キーで追う。Issue #495
	// 段階B）で、縮小したラスタは SVG と同じくサイズ別キーへ置く。
	// 原寸が判明していて、この表示サイズでは縮小版で足りる場合は、
	// 最初からサイズ別キーでジョブを登録します。
	regKey := base
	if targetW > 0 {
		if iw, ih, known := cache.imageInfo(base); known {
			ow, oh := rasterOutSize(iw, ih, targetW, targetH)
			if ow != iw || oh != ih {
				regKey = rasterImageKey(base, ow, oh)
			}
		}
	}
	if regKey == base {
		// 縮小版だけが保存されていて（base は noRaster 登録）、この
		// 呼び出しでは原寸が要るときは、登録を取り消して再デコード
		// できるようにします。hint 無しの呼び出しも原寸が要ります。
		// SVG の noRaster 登録は、この時点で svgSource が無いことが
		// 確定しているため、ここには来ません。
		if _, _, known := cache.imageInfo(base); known {
			cache.forgetNoRasterJob(base)
		}
	}

	job := func() (paint.ImageOp, int, int, error) {
		data, err := b.readImageData(src, dir)
		if err != nil {
			return paint.ImageOp{}, 0, 0, err
		}
		if svgimg.IsSVG(data) {
			cw, ch, ok := svgimg.Config(data)
			if !ok {
				return paint.ImageOp{}, 0, 0, fmt.Errorf("invalid svg")
			}
			cache.putSVGSource(base, svgSource{data: data, w: cw, h: ch})
			tw, th := svgRasterSize(cw, ch, hintW, hintH)
			img, err := svgimg.Rasterize(data, tw, th)
			if err != nil {
				return paint.ImageOp{}, 0, 0, err
			}
			op := paint.NewImageOp(img)
			sz := op.Size()
			if _, stored := cache.svgSource(base); stored {
				cache.putRaster(svgRasterKey(base, tw, th), op, sz.X, sz.Y)
				return paint.ImageOp{}, 0, 0, nil
			}
			return op, sz.X, sz.Y, nil
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return paint.ImageOp{}, 0, 0, err
		}
		sz := img.Bounds().Size()
		cache.setImageInfo(base, sz.X, sz.Y)
		if targetW > 0 {
			if ow, oh := rasterOutSize(sz.X, sz.Y, targetW, targetH); ow != sz.X || oh != sz.Y {
				// 縮小版はサイズ別キーへ置き、ジョブ自体はラスタを
				// 保持しない完了（noRaster）として終えます。
				op := paint.NewImageOp(resizeRasterImage(img, targetW, targetH))
				cache.putRaster(rasterImageKey(base, ow, oh), op, ow, oh)
				return paint.ImageOp{}, 0, 0, nil
			}
		}
		op := paint.NewImageOp(img)
		return op, sz.X, sz.Y, nil
	}
	var op paint.ImageOp
	var w, h int
	var ok bool
	if b.async {
		op, w, h, ok = cache.ensureAsync(regKey, job)
		if !ok {
			if st, exists := cache.jobState(regKey); !exists || st != imageFailed {
				pending.note(b, regKey)
			}
			return paint.ImageOp{}, 0, 0, false
		}
	} else {
		op, w, h, ok = cache.ensureSync(regKey, job)
		if !ok {
			return paint.ImageOp{}, 0, 0, false
		}
	}
	if !isZeroImageOp(op) {
		return op, w, h, true
	}
	if sv, ok := cache.svgSource(base); ok {
		return b.loadSVGRaster(cache, base, sv, hintW, hintH, pending)
	}
	if targetW > 0 {
		// ジョブが縮小版をサイズ別キーへ置いて noRaster で終えた
		// 場合は、そこから返します。
		if iw, ih, known := cache.imageInfo(base); known {
			ow, oh := rasterOutSize(iw, ih, targetW, targetH)
			if ow != iw || oh != ih {
				if op, w, h, ok := cache.lookup(rasterImageKey(base, ow, oh)); ok {
					return op, w, h, true
				}
			}
		}
	}
	return paint.ImageOp{}, 0, 0, false
}

func (b *builder) imageItem(ops *op.Ops, src, dir string, x, y, w, h float64, pending *pendingSink) {
	io, iw, ih, ok := b.loadImageOp(src, dir, w, h, pending)
	if !ok || iw == 0 || ih == 0 || w <= 0 || h <= 0 {
		return
	}
	off := op.Affine(f32.Affine2D{}.Offset(f32.Pt(float32(x), float32(y)))).Push(ops)
	sc := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(float32(w)/float32(iw), float32(h)/float32(ih)))).Push(ops)
	io.Add(ops)
	paint.PaintOp{}.Add(ops)
	sc.Pop()
	off.Pop()
}

func (b *builder) backgroundItem(ops *op.Ops, it layout.BackgroundImageItem, bandTop, bandBottom float64, pending *pendingSink) {
	if it.W <= 0 || it.H <= 0 || it.TileW <= 0 || it.TileH <= 0 {
		return
	}
	var p clip.Path
	p.Begin(ops)
	roundedRectPath(&p, it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY)
	st := clip.Outline{Path: p.End()}.Op().Push(ops)
	// The opacity stack is pushed inside the clip, so it pops first.
	partial := it.Alpha() < 1
	var opacity paint.OpacityStack
	if partial {
		opacity = paint.PushOpacity(ops, float32(it.Alpha()))
	}
	startX := it.OriginX
	if it.RepeatX {
		for startX > it.X {
			startX -= it.TileW
		}
	}
	startY := it.OriginY
	if it.RepeatY {
		for startY > it.Y {
			startY -= it.TileH
		}
	}
	for tx := startX; tx < it.X+it.W; tx += it.TileW {
		for ty := startY; ty < it.Y+it.H; ty += it.TileH {
			if ty+it.TileH >= bandTop && ty <= bandBottom {
				b.imageItem(ops, it.Src, it.Dir, tx, ty, it.TileW, it.TileH, pending)
			}
			if !it.RepeatY {
				break
			}
		}
		if !it.RepeatX {
			break
		}
	}
	if partial {
		opacity.Pop()
	}
	st.Pop()
}

// gradientItem paints a linear-gradient background. The gradient area is
// rasterized once into a bitmap (2px/pt, each side capped at 1024px) and
// painted under the border-box clip, so rounded corners match the color fill.
func (b *builder) gradientItem(ops *op.Ops, it layout.GradientItem, bandTop, bandBottom float64) {
	if it.W <= 0 || it.H <= 0 || it.GradW <= 0 || it.GradH <= 0 {
		return
	}
	if it.Y+it.H < bandTop || it.Y > bandBottom {
		return
	}
	key := fmt.Sprintf("%v|%v|%v|%v|%v|%v", it.GradW, it.GradH, it.VX, it.VY, it.LineLen, it.Stops)
	b.mu.Lock()
	iop, ok := b.gradOps[key]
	b.mu.Unlock()
	if !ok {
		img := it.Bitmap(2, 1024)
		if img == nil {
			return
		}
		iop = paint.NewImageOp(img)
		// The cache is bounded: past the cap a gradient is simply
		// rasterized again on each draw instead of kept.
		b.mu.Lock()
		if len(b.gradOps) < 32 {
			if b.gradOps == nil {
				b.gradOps = map[string]paint.ImageOp{}
			}
			b.gradOps[key] = iop
		}
		b.mu.Unlock()
	}
	var p clip.Path
	p.Begin(ops)
	roundedRectPath(&p, it.X, it.Y, it.W, it.H, it.RadiusX, it.RadiusY)
	st := clip.Outline{Path: p.End()}.Op().Push(ops)
	sz := iop.Size()
	off := op.Affine(f32.Affine2D{}.Offset(f32.Pt(float32(it.GradX), float32(it.GradY)))).Push(ops)
	sc := op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(float32(it.GradW)/float32(sz.X), float32(it.GradH)/float32(sz.Y)))).Push(ops)
	iop.Add(ops)
	paint.PaintOp{}.Add(ops)
	sc.Pop()
	off.Pop()
	st.Pop()
}

// maxScriptFileSize bounds a script file read from disk.
const maxScriptFileSize = 8 << 20

// localScript returns a resolver for script src values: files under baseDir
// only. Absolute paths, URLs and paths that leave baseDir are refused.
func localScript(baseDir string) func(src string) (string, bool) {
	return func(src string) (string, bool) {
		// src is a URL reference: drop any query and fragment and
		// percent-decode the path before treating it as a file path,
		// so "app.js?v=1" finds app.js.
		u, err := url.Parse(src)
		if err != nil || u.Scheme != "" || u.Host != "" {
			log.Printf("JS error: cannot load script %q: external or invalid URL", src)
			return "", false
		}
		p := u.Path
		if css.IsURL(src) || filepath.IsAbs(p) || filex.IsNetworkPath(p) {
			log.Printf("JS error: cannot load script %q: path outside document directory", src)
			return "", false
		}
		data, err := filex.ReadUnder(baseDir, filepath.Join(baseDir, p), maxScriptFileSize, false)
		if err != nil {
			log.Printf("JS error: cannot read script %q: %v", src, err)
			return "", false
		}
		return string(data), true
	}
}

// ComputeStyles runs the cascade for p against the same screen media as
// its layout, without laying the page out.
func ComputeStyles(p *Parsed) (*css.Computed, error) {
	sheets, err := css.ResolveSheets(p.Doc, p.BaseDir, p.BaseDir, false)
	if err != nil {
		return nil, err
	}
	pw, ph := p.Viewport().points()
	return css.ComputeStylesOpts(p.Doc, sheets, nil, css.ComputeOptions{Scripting: p.Doc.ScriptingEnabled, Media: css.Media{
		Type: "screen", Width: pw / 0.75, Height: ph / 0.75,
	}}), nil
}

func layoutPage(doc *dom.Document, baseDir string, fonts *text.FontSet, continuous bool) ([]*layout.Page, *css.Computed, error) {
	return layoutPageWithBoxes(doc, baseDir, fonts, continuous, Viewport{}, nil, nil)
}

// layoutPageWithBoxes lays doc out for vp (the zero Viewport: A4).
func layoutPageWithBoxes(doc *dom.Document, baseDir string, fonts *text.FontSet, continuous bool, vp Viewport, boxes map[*dom.Node]layout.BoxGeometry, framePage layout.FramePageFunc) ([]*layout.Page, *css.Computed, error) {
	return layoutPageBanded(doc, baseDir, fonts, continuous, vp, boxes, 0, framePage)
}

// layoutPageBanded is layoutPageWithBoxes with a continuous band
// height (maxHeight points, zero for a single page): the layout is
// split into bands so a raster backend can hold each band's bitmap
// (Issue #356).
func layoutPageBanded(doc *dom.Document, baseDir string, fonts *text.FontSet, continuous bool, vp Viewport, boxes map[*dom.Node]layout.BoxGeometry, maxHeight float64, framePage layout.FramePageFunc) ([]*layout.Page, *css.Computed, error) {
	if vp.Width <= 0 && continuous {
		// Issue #756: with no caller viewport, a continuous layout honours
		// <meta name="viewport" content="width=N">. Print layouts stay A4.
		if w := metaViewportWidth(doc); w > 0 {
			vp.Width = w
		}
	}
	pw, ph := vp.points()
	prof := loadprofile.Active()
	// A non-nil boxes map is a geometry pass for JS; nil is the final
	// layout. The geometry passes run inside the script phase, so their
	// time is also inside it (counted only, not de-duplicated; Issue #658).
	if boxes != nil {
		prof.AddCount("layout.geometryPasses", 1)
	} else {
		prof.AddCount("layout.finalPasses", 1)
	}
	var cssStart time.Time
	if prof != nil {
		cssStart = time.Now()
	}
	sheets, err := css.ResolveSheets(doc, baseDir, baseDir, false)
	if err != nil {
		return nil, nil, err
	}
	var wc *warn.Collector
	if boxes == nil {
		wc = &warn.Collector{}
	}
	styles := css.ComputeStylesOpts(doc, sheets, wc, css.ComputeOptions{Scripting: doc.ScriptingEnabled, Zoom: vp.Zoom, Media: css.Media{
		Type: "screen", Width: pw / 0.75, Height: ph / 0.75,
	}})
	if prof != nil {
		prof.AddExclusive(loadprofile.PhaseCSS, time.Since(cssStart))
	}
	lay := layout.Options{
		DynamicMask:   doc.DynamicMask,
		FramePage:     framePage,
		Zoom:          vp.Zoom,
		Boxes:         boxes,
		Warn:          wc,
		PageWidth:     pw, // A4, or the browser viewport
		PageHeight:    ph, // fallback for empty documents and framesets
		Continuous:    continuous,
		MaxPageHeight: maxHeight,
		ColorEmoji:    true,
		BaseDir:       baseDir,
		RootDir:       baseDir,
	}
	// The layout phase is recorded gross: the text and image sub
	// phases that run inside it are its breakdown, not a deduction,
	// so the exclusive phases still partition the total (Issue #627).
	var layoutStart time.Time
	if prof != nil {
		layoutStart = time.Now()
	}
	pages, err := layout.Layout(doc, styles, fonts, lay)
	if prof != nil {
		prof.AddExclusive(loadprofile.PhaseLayout, time.Since(layoutStart))
	}
	if err != nil {
		return nil, nil, err
	}

	return pages, styles, nil
}
