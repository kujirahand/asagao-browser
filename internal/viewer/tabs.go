//go:build browser

package viewer

import (
	"fmt"
	"image"
	"image/color"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/asagao-browser/internal/nav"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// Tabs (Issue #399).
//
// Each tab is a browserState of its own: page, history, scroll position,
// form state and script session. The window owns the tab list, the
// toolbar (shared; it shows the front tab) and the console. Background
// tabs keep their script sessions running and still receive their load
// results, script navigations and meta refreshes; a relayout caused by
// their scripts happens when they come to the front.

// blankPageLoc is the page a new tab opens.
const blankPageLoc = "about:blank"

// tabBarHeight is the height of the tab strip above the toolbar, in dp.
const tabBarHeight = 32

// chromeHeight is the height of everything above the page area, in dp.
const chromeHeight = tabBarHeight + toolbarHeight

var (
	tabBarBG       = color.NRGBA{R: 0xd4, G: 0xd4, B: 0xd4, A: 0xff}
	tabInactiveBG  = color.NRGBA{R: 0xde, G: 0xde, B: 0xde, A: 0xff}
	tabSeparator   = color.NRGBA{R: 0xb0, G: 0xb0, B: 0xb0, A: 0xff}
	tabMaxWidthDp  = 220
	tabCloseSizeDp = 22
	tabPlusWidthDp = 36
	// tabMinCloseWidthDp is the narrowest tab that still shows its close
	// button; the front tab keeps it while the button itself fits.
	tabMinCloseWidthDp = 64
)

// showTabClose reports whether a tab w pixels wide shows its close
// button of closeW pixels. Narrow tabs drop it so it never covers the
// neighboring tab; the front tab keeps it while the button fits.
func showTabClose(w, closeW, minW int, front bool) bool {
	if front {
		return w >= closeW+closeW/2
	}
	return w >= minW
}

func isBlankLoc(loc string) bool {
	return loc == blankPageLoc
}

// tabSet is the ordered list of tabs of a window and which one is in front.
type tabSet struct {
	tabs   []*browserState
	active int
	plus   gesture.Click
}

// cur returns the front tab.
func (ts *tabSet) cur() *browserState {
	return ts.tabs[ts.active]
}

// add inserts t right after the front tab and returns its index. The
// front tab does not change.
func (ts *tabSet) add(t *browserState) int {
	i := len(ts.tabs)
	if len(ts.tabs) > 0 {
		i = ts.active + 1
	}
	ts.tabs = append(ts.tabs, nil)
	copy(ts.tabs[i+1:], ts.tabs[i:])
	ts.tabs[i] = t
	if i <= ts.active && len(ts.tabs) > 1 {
		ts.active++
	}
	ts.markActive()
	return i
}

// activate brings tab i to the front. It reports whether the front tab changed.
func (ts *tabSet) activate(i int) bool {
	if i < 0 || i >= len(ts.tabs) || i == ts.active {
		return false
	}
	ts.active = i
	ts.markActive()
	return true
}

// remove takes tab i out of the list and returns it. When the front tab
// is removed, the tab to its right (or, at the end, to its left) comes
// to the front. remove does not close the tab's page.
func (ts *tabSet) remove(i int) *browserState {
	if i < 0 || i >= len(ts.tabs) {
		return nil
	}
	t := ts.tabs[i]
	ts.tabs = append(ts.tabs[:i], ts.tabs[i+1:]...)
	switch {
	case len(ts.tabs) == 0:
		ts.active = 0
	case i < ts.active:
		ts.active--
	case ts.active >= len(ts.tabs):
		ts.active = len(ts.tabs) - 1
	}
	t.active = false
	ts.markActive()
	return t
}

// cycleIndex returns the index delta tabs away from the front tab,
// wrapping around.
func (ts *tabSet) cycleIndex(delta int) int {
	n := len(ts.tabs)
	if n == 0 {
		return 0
	}
	return ((ts.active+delta)%n + n) % n
}

// shortcutIndex maps the digit of Cmd/Ctrl+1..9 to a tab index: 1..8
// pick that tab, 9 always picks the last one, as in other browsers.
func (ts *tabSet) shortcutIndex(digit int) int {
	if digit == 9 {
		return len(ts.tabs) - 1
	}
	return digit - 1
}

func (ts *tabSet) markActive() {
	for i, t := range ts.tabs {
		t.active = i == ts.active
	}
}

// tabIntent is one action the tab bar asks the frame loop to run.
type tabIntent struct {
	kind  int
	index int
}

const (
	tabIntentActivate = iota + 1
	tabIntentClose
	tabIntentNew
)

// poll reads the clicks on the tab bar for this frame.
func (ts *tabSet) poll(gtx layout.Context) []tabIntent {
	var out []tabIntent
	for i, t := range ts.tabs {
		for {
			ev, ok := t.tabClose.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindClick {
				out = append(out, tabIntent{kind: tabIntentClose, index: i})
			}
		}
		for {
			ev, ok := t.tabClick.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindPress {
				out = append(out, tabIntent{kind: tabIntentActivate, index: i})
			}
		}
	}
	for {
		ev, ok := ts.plus.Update(gtx.Source)
		if !ok {
			break
		}
		if ev.Kind == gesture.KindClick {
			out = append(out, tabIntent{kind: tabIntentNew})
		}
	}
	return out
}

// tabTitle is the label of a tab: the page title, or a placeholder for
// a blank page and for a tab that is still loading its first page.
func tabTitle(t *browserState) string {
	if t.page.doc == nil {
		if t.loadErr != nil && !t.loading {
			return uiText.LoadFailed
		}
		return uiText.Loading
	}
	if isBlankLoc(t.page.loc) {
		return uiText.NewTab
	}
	return pageTitle(t.page)
}

// tabWidths returns the width of each tab in pixels for a strip of
// width avail: as wide as tabMaxWidthDp allows, narrower when many tabs
// share the strip.
func tabWidth(avail, n, maxW int) int {
	if n <= 0 || avail <= 0 {
		return 0
	}
	return min(maxW, avail/n)
}

// layout draws the tab strip in the top tabBarHeight dp of the window.
func (ts *tabSet) layout(gtx layout.Context, sh *text.Shaper) {
	winW := gtx.Constraints.Max.X
	h := gtx.Dp(unit.Dp(tabBarHeight))
	paint.FillShape(gtx.Ops, tabBarBG, clip.Rect(image.Rect(0, 0, winW, h)).Op())
	plusW := gtx.Dp(unit.Dp(tabPlusWidthDp))
	pad := gtx.Dp(unit.Dp(6))
	w := tabWidth(winW-plusW-pad, len(ts.tabs), gtx.Dp(unit.Dp(tabMaxWidthDp)))
	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	dim := colorMaterial(gtx.Ops, barLoadingText)
	closeW := gtx.Dp(unit.Dp(tabCloseSizeDp))
	textPad := gtx.Dp(unit.Dp(10))
	top := gtx.Dp(unit.Dp(4))
	label := func(r image.Rectangle, s string, size unit.Sp, mat op.CallOp, center bool) {
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		off := op.Offset(r.Min).Push(gtx.Ops)
		cs := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
		dir := layout.W
		if center {
			dir = layout.Center
		}
		dir.Layout(g, func(g layout.Context) layout.Dimensions {
			g.Constraints.Min = image.Point{}
			return widget.Label{MaxLines: 1, Truncator: "…"}.Layout(g, sh, font.Font{}, size, s, mat)
		})
		cs.Pop()
		off.Pop()
	}
	x := pad
	for i, t := range ts.tabs {
		r := image.Rect(x, top, x+w, h)
		bg := tabInactiveBG
		if i == ts.active {
			bg = barBG
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect(r).Op())
		if i != ts.active && i+1 != ts.active {
			paint.FillShape(gtx.Ops, tabSeparator, clip.Rect(image.Rect(r.Max.X-1, r.Min.Y+pad, r.Max.X, r.Max.Y-pad)).Op())
		}
		// タブの中身（見出しのクリック領域・タイトル・×）は、すべてこの
		// タブの矩形に収める。狭すぎるタブでは × を省く。
		tabClip := clip.Rect(r).Push(gtx.Ops)
		cs := clip.Rect(r).Push(gtx.Ops)
		t.tabClick.Add(gtx.Ops)
		cs.Pop()
		textEnd := r.Max.X - pad/2
		if showTabClose(r.Dx(), closeW, gtx.Dp(unit.Dp(tabMinCloseWidthDp)), i == ts.active) {
			closeR := image.Rect(r.Max.X-closeW-pad/2, r.Min.Y+(r.Dy()-closeW)/2, r.Max.X-pad/2, r.Min.Y+(r.Dy()+closeW)/2).Intersect(r)
			ccs := clip.Rect(closeR).Push(gtx.Ops)
			t.tabClose.Add(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			ccs.Pop()
			label(closeR, "×", unit.Sp(14), black, true)
			textEnd = closeR.Min.X - pad/2
		}
		titleMat := black
		if t.loading {
			titleMat = dim
		}
		textStart := r.Min.X + min(textPad, r.Dx()/4)
		if textEnd > textStart {
			label(image.Rect(textStart, r.Min.Y, textEnd, r.Max.Y), tabTitle(t), unit.Sp(13), titleMat, false)
		}
		tabClip.Pop()
		x += w
	}
	plusR := image.Rect(x, top, x+plusW, h)
	cs := clip.Rect(plusR).Push(gtx.Ops)
	ts.plus.Add(gtx.Ops)
	pointer.CursorPointer.Add(gtx.Ops)
	cs.Pop()
	label(plusR, "+", unit.Sp(18), black, true)
}

// Navigation of one tab. These were closures of the frame loop before
// there were tabs; each now acts on its own tab.

// queuedNav is a navigation that was requested while a load was in
// flight (Issue #727). startNavigation and navigateSource keep the
// latest one in st.userNavReq instead of dropping it, and
// pollNavigation runs it once the load has finished (or failed).
type queuedNav struct {
	loc     string
	req     *netload.Request
	mode    netload.CacheMode
	frag    string
	goIndex int
	replace bool
	// source runs the request through navigateSource instead of
	// startNavigation, with preloaded as its preloaded source text.
	source    bool
	preloaded *string
}

// runQueuedNav runs the user navigation queued while loading, if
// any, and clears it. The caller must have st.loading == false.
func (st *browserState) runQueuedNav() {
	q := st.userNavReq
	st.userNavReq = nil
	if q == nil {
		return
	}
	fmt.Printf("NAVIGATE (queued) %q\n", q.loc)
	if q.source {
		st.navigateSource(q.loc, q.preloaded)
		return
	}
	st.startNavigation(q.loc, q.req, q.mode, q.frag, q.goIndex, q.replace)
}

func (st *browserState) startNavigation(loc string, req *netload.Request, mode netload.CacheMode, frag string, goIndex int, replace bool) {
	if st.loading {
		st.userNavReq = &queuedNav{loc: loc, req: req, mode: mode, frag: frag, goIndex: goIndex, replace: replace}
		fmt.Printf("NAVIGATE QUEUED (loading) %q\n", loc)
		return
	}
	st.loading = true
	st.refresh = nil
	fmt.Printf("NAVIGATE %q\n", loc)
	opt := loadOptions{req: req, mode: mode, frag: frag, goIndex: goIndex, historyIndex: -1, storage: st.storage}
	if isHistoryLoc(loc) {
		opt.historyEntries = visitEntries()
		if cur, ok := st.hist.Current(); ok {
			opt.historyIndex = visitIndex(opt.historyEntries, cur)
		}
	}
	ch := st.navCh
	previews := new(previewSink)
	st.previews = previews
	previewFrag := frag
	if previewFrag == "" {
		_, previewFrag, _ = strings.Cut(loc, "#") // as loadWithOptions does
	}
	opt.onPartial = previews.onPartial(previewFrag, goIndex, replace)
	go func() {
		lp := loadWithOptions(loc, opt)
		lp.replace = replace
		// 完成したページより後にプレビューが出ないよう、先に締め切る。
		previews.finish()
		ch <- lp
		// 静止したウィンドウでは FrameEvent が来ないため、
		// 読み込み完了をフレーム側へ知らせる。
		invalidateWindow()
	}()
}

func (st *browserState) navigateReq(loc string, req *netload.Request, mode netload.CacheMode, frag string, goIndex int) {
	st.startNavigation(loc, req, mode, frag, goIndex, false)
}

func (st *browserState) navigateScript(req scriptNavReq) {
	u, err := url.Parse(req.url)
	if err != nil {
		fmt.Printf("SCRIPT NAVIGATE BAD URL %q: %v\n", req.url, err)
		return
	}
	frag := u.Fragment
	u.Fragment = ""
	loc := u.String()
	if u.Scheme == "file" {
		loc = u.Path
	}
	if st.loading {
		fmt.Printf("NAVIGATE IGNORED (loading) %q\n", loc)
		return
	}
	mode := netload.CacheDefault
	if req.reload {
		mode = netload.CacheReload
	}
	fmt.Printf("NAVIGATE (script) %q replace=%v reload=%v\n", loc, req.replace, req.reload)
	st.startNavigation(loc, nil, mode, frag, -1, req.replace)
}

// navigate is a user-initiated navigation.
func (st *browserState) navigate(loc, frag string, goIndex int) {
	st.navGuard.reset() // user-initiated: start the loop guard afresh
	st.navigateReq(loc, nil, netload.CacheDefault, frag, goIndex)
}

func (st *browserState) navigateSource(loc string, preloaded *string) {
	if st.loading {
		st.userNavReq = &queuedNav{loc: loc, source: true, preloaded: preloaded}
		fmt.Printf("NAVIGATE QUEUED (loading) %q\n", loc)
		return
	}
	st.navGuard.reset()
	st.loading = true
	fmt.Printf("NAVIGATE %q\n", loc)
	ch := st.navCh
	go func() {
		ch <- loadRequestWithSource(loc, nil, netload.CacheDefault, "", -1, preloaded)
		invalidateWindow()
	}()
}

func (st *browserState) reloadCurrent() {
	if st.loading {
		return
	}
	loc, frag, idx, ok := st.reloadTarget()
	if !ok {
		return
	}
	st.navGuard.reset()
	st.navigateReq(loc, nil, netload.CacheReload, frag, idx)
}

func (st *browserState) goHistory(delta int) {
	if st.loading {
		return
	}
	st.navGuard.reset()
	var e nav.Entry
	var idx int
	var ok bool
	if delta < 0 {
		e, idx, ok = st.hist.Back()
	} else {
		e, idx, ok = st.hist.Forward()
	}
	if !ok {
		return
	}
	if e.Doc == st.curDoc && st.page.parsed != nil && st.page.parsed.Session.TraverseHistory(delta) {
		st.hist.Commit(nav.Entry{}, idx)
		st.displayURL = displayLoc(e.URL, e.Frag)
		st.syncURLBar()
		if e.Frag != "" {
			st.fragScroll = e.Frag
			st.hasFragScroll = true
		}
		return
	}
	st.navigateReq(e.URL, nil, netload.CacheHistory, e.Frag, idx)
}

func (st *browserState) pollMetaRefresh(gtx layout.Context) {
	if st.loading || st.refresh == nil {
		return
	}
	now := time.Now()
	if req := st.takeMetaRefresh(now); req != nil {
		if st.navGuard.allow(now) {
			mode := netload.CacheDefault
			if req.reload {
				mode = netload.CacheReload
			}
			st.startNavigation(req.loc, nil, mode, req.frag, -1, true)
		}
	} else {
		gtx.Execute(op.InvalidateCmd{At: st.refresh.at})
	}
}

// pollNavigation runs the tab's pending script navigation and same-document
// navigations, and applies a finished load or a preview of one in flight.
// It reports whether a new page was applied.
func (st *browserState) pollNavigation() bool {
	// スクリプトからの遷移要求を実行する。読み込み中は
	// 要求を保持し、終わってから実行する。
	if !st.loading {
		if sreq := st.takeScriptNav(); sreq != nil {
			if st.navGuard.allow(time.Now()) {
				st.navigateScript(*sreq)
			} else {
				fmt.Printf("NAVIGATE (script) SUPPRESSED (loop guard) %q\n", sreq.url)
			}
		}
	}
	for _, req := range st.drainSameDoc() {
		st.applySameDoc(req)
	}
	// 押下や選択の途中でページを差し替えると、クリックや選択が失われる。
	// 結果は受け取らずに残し、離されてから反映する。
	if st.loading && st.pointerHeld() {
		st.swapDeferred = true
		return false
	}
	// 読み込み途中のプレビューがあれば先に見せる (Issue #989)
	previewed := st.pollPreview()
	// 届いた遷移結果を反映する
	select {
	case lp := <-st.navCh:
		st.loading = false
		if lp.err != nil {
			fmt.Printf("LOAD ERROR %v\n", lp.err)
			st.loadErr = lp.err
			st.endPreview()
			// A user navigation queued during the failed load
			// still runs: the user asked for it after whatever
			// this load was doing (Issue #727).
			st.runQueuedNav()
			return false
		}
		st.loadErr = nil
		st.show(lp)
		// A user navigation queued while this load was in flight
		// runs now, superseding the page just applied (Issue #727).
		st.runQueuedNav()
		return true
	default:
		return previewed
	}
}

// syncURLBar shows this tab's location in the toolbar when it is the
// front tab. A blank page shows an empty field, ready for typing.
func (st *browserState) syncURLBar() {
	if !st.active || st.toolbar == nil {
		return
	}
	want := st.displayURL
	if isBlankLoc(want) {
		want = ""
	}
	if st.toolbar.urlEd.Text() != want {
		st.toolbar.urlEd.SetText(want)
	}
}

// deactivate drops the input state that must not survive a switch to
// another tab: an open dropdown, a press in progress, a selection drag.
func (st *browserState) deactivate() {
	st.closeSelect()
	st.press = nil
	st.selection.held = false
	st.clipboard.cancelRead()
}

// close discards the tab's page: its script session, its temporary
// files, and the result of a load still in flight.
func (st *browserState) close() {
	st.dismissDialogs()
	st.refresh = nil
	st.userNavReq = nil
	st.previews.finish()
	if st.page.parsed != nil {
		st.page.parsed.Session.Close()
	}
	if st.page.cleanup != nil {
		st.page.cleanup()
	}
	st.page = loadedPage{}
	if st.loading {
		ch := st.navCh
		go func() { discardLoad(<-ch) }()
	}
}

// closeNow is close for window shutdown: a load still in flight is
// discarded only if it has already finished.
func (st *browserState) closeNow() {
	st.loading = false
	st.close()
	select {
	case lp := <-st.navCh:
		discardLoad(lp)
	default:
	}
}

func discardLoad(lp loadedPage) {
	if lp.parsed != nil {
		lp.parsed.Session.Close()
	}
	if lp.cleanup != nil {
		lp.cleanup()
	}
}

func invalidateWindow() {
	if winRef != nil {
		winRef.Invalidate()
	}
}

// handleTabInput runs the tab bar clicks and the tab shortcuts of this
// frame: Cmd/Ctrl+T opens a tab, Cmd/Ctrl+W closes the front tab,
// Ctrl+Tab / Ctrl+Shift+Tab cycle and Cmd/Ctrl+1..9 pick a tab. It
// reports whether the tab list or the front tab changed, so the caller
// can skip the rest of a frame laid out for the old front tab.
func handleTabInput(gtx layout.Context, tabs *tabSet, newTab func(), closeTab, switchTab func(int)) bool {
	before, n := tabs.cur(), len(tabs.tabs)
	changed := func() bool {
		return len(tabs.tabs) != n || len(tabs.tabs) == 0 || tabs.cur() != before
	}
	for _, it := range tabs.poll(gtx) {
		switch it.kind {
		case tabIntentActivate:
			if it.index < len(tabs.tabs) {
				switchTab(it.index)
			}
		case tabIntentClose:
			// 同じフレームで前のタブが閉じられていたら位置がずれるので、
			// 1フレームに閉じるのは1つまで。
			if len(tabs.tabs) == n && it.index < len(tabs.tabs) {
				closeTab(it.index)
			}
		case tabIntentNew:
			newTab()
		}
		if len(tabs.tabs) == 0 {
			return true
		}
	}
	pressed := func(f key.Filter) (key.Event, bool) {
		for {
			ev, ok := gtx.Event(f)
			if !ok {
				return key.Event{}, false
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				return ke, true
			}
		}
	}
	for _, mod := range []key.Modifiers{key.ModCtrl, key.ModCommand} {
		if _, ok := pressed(key.Filter{Name: "T", Required: mod}); ok {
			newTab()
		}
		if _, ok := pressed(key.Filter{Name: "W", Required: mod}); ok && len(tabs.tabs) > 0 {
			closeTab(tabs.active)
			if len(tabs.tabs) == 0 {
				return true
			}
		}
		for d := 1; d <= 9; d++ {
			if _, ok := pressed(key.Filter{Name: key.Name(rune('0' + d)), Required: mod}); ok {
				if i := tabs.shortcutIndex(d); i >= 0 && i < len(tabs.tabs) {
					switchTab(i)
				}
			}
		}
	}
	if ke, ok := pressed(key.Filter{Name: key.NameTab, Required: key.ModCtrl, Optional: key.ModShift}); ok {
		delta := 1
		if ke.Modifiers.Contain(key.ModShift) {
			delta = -1
		}
		if len(tabs.tabs) > 1 {
			switchTab(tabs.cycleIndex(delta))
		}
	}
	return changed()
}

// prepareBlankPage writes the empty document of about:blank to a
// temporary folder and returns its path and the cleanup function.
func prepareBlankPage() (string, func(), error) {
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

// tabStatusText is what the page area of a tab without a page shows:
// that it is loading, or why its first load failed.
func tabStatusText(st *browserState) string {
	if st.loading || st.loadErr == nil {
		return uiText.Loading
	}
	return uiText.LoadFailed + ": " + st.loadErr.Error()
}

// layoutTabStatus draws tabStatusText in area.
func layoutTabStatus(gtx layout.Context, sh *text.Shaper, st *browserState, area image.Rectangle) {
	if area.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, clip.Rect(area).Op())
	g := gtx
	g.Constraints = layout.Exact(area.Size())
	off := op.Offset(area.Min).Push(gtx.Ops)
	cs := clip.Rect{Max: area.Size()}.Push(gtx.Ops)
	layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
		g.Constraints.Min = image.Point{}
		mat := colorMaterial(gtx.Ops, barLoadingText)
		return widget.Label{MaxLines: 3, Truncator: "…"}.Layout(g, sh, font.Font{}, unit.Sp(14), tabStatusText(st), mat)
	})
	cs.Pop()
	off.Pop()
	if st.loading {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(loadingFrameInterval)})
	}
}
