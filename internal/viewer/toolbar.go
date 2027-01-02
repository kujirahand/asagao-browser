//go:build browser

package viewer

import (
	"image"
	"image/color"
	"math"
	"net/url"
	"os"
	"strings"
	"time"

	"gioui.org/f32"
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
)

// toolbarHeight is the height of the address bar strip, in dp.
const toolbarHeight = 44

// windowPadding is the margin between the window edge and the page
// area, in dp (Issue #58).
const windowPadding = 8

const (
	// loadingSpinPeriod is the duration of one full rotation of the reload
	// icon while a page is loading.
	loadingSpinPeriod = time.Second
	// loadingFrameInterval paces redraws (~30fps) while the reload icon spins.
	loadingFrameInterval = 33 * time.Millisecond
)

var (
	barBG           = color.NRGBA{R: 0xe8, G: 0xe8, B: 0xe8, A: 0xff}
	barBorder       = color.NRGBA{R: 0xb8, G: 0xb8, B: 0xb8, A: 0xff}
	barField        = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	barFieldLoading = color.NRGBA{R: 0xd8, G: 0xd8, B: 0xd8, A: 0xff}
	barDim          = color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xff}
	barLoadingText  = color.NRGBA{R: 0x55, G: 0x55, B: 0x55, A: 0xff}
	menuActiveBG    = color.NRGBA{R: 0xec, G: 0xf0, B: 0xf6, A: 0xff}
	menuSepColor    = color.NRGBA{R: 0xd8, G: 0xd8, B: 0xd8, A: 0xff}
)

// toolbarIntent is one action the toolbar asks the frame loop to run.
type toolbarIntent struct {
	kind int
	loc  string
}

type toolbarIntentKind = int

const (
	intentBack toolbarIntentKind = iota + 1
	intentForward
	intentReload
	intentGo
	intentHistory  // menu (History > Show History): open the browsing history page
	intentSettings // menu: open the configuration folder
	intentSavePDF
	intentSavePNG
	intentSaveText
	intentToggleBookmark // star button: bookmark or unbookmark the displayed page
	intentBookmarks      // menu: open the bookmarks management page
	intentConsole
	intentViewSource // menu (Debug > View Page Source): show the page's HTML source
	intentNewTab     // menu: open a new tab (Issue #399)
	intentCloseTab   // menu: close the front tab
	intentTextSize   // menu: open the text size panel (Issue #997)
)

// menuItem is one row of the popup menu. An item with separator set renders
// as a horizontal divider; an item with children opens a submenu instead of
// firing an intent directly.
type menuItem struct {
	click     *gesture.Click
	label     string
	act       toolbarIntentKind
	children  []*menuItem
	separator bool
}

// toolbarState is the address bar: a back button, a URL editor and a
// popup menu button, drawn in a strip above the pages.
type toolbarState struct {
	urlEd     *widget.Editor
	back      *gesture.Click
	reload    *gesture.Click
	star      *gesture.Click
	menu      *gesture.Click
	dismiss   *gesture.Click
	open      bool
	openSub   *menuItem // currently expanded submenu parent, or nil
	items     []*menuItem
	loadStart time.Time
	// focusURL asks the next layout to focus the URL field and select
	// its text (a new tab, Issue #399).
	focusURL bool
}

func newToolbar() *toolbarState {
	ed := new(widget.Editor)
	ed.SingleLine = true
	ed.Submit = true
	return &toolbarState{
		urlEd:  ed,
		back:   new(gesture.Click),
		reload: new(gesture.Click),
		star:   new(gesture.Click),
		menu:   new(gesture.Click),
		items: []*menuItem{
			{click: new(gesture.Click), label: uiText.NewTab, act: intentNewTab},
			{click: new(gesture.Click), label: uiText.CloseTab, act: intentCloseTab},
			{separator: true},
			{click: new(gesture.Click), label: uiText.Bookmarks, act: intentBookmarks},
			{separator: true},
			{
				click: new(gesture.Click),
				label: uiText.History,
				children: []*menuItem{
					{click: new(gesture.Click), label: uiText.HistoryList, act: intentHistory},
					{click: new(gesture.Click), label: uiText.Back, act: intentBack},
					{click: new(gesture.Click), label: uiText.Forward, act: intentForward},
					{click: new(gesture.Click), label: uiText.Reload, act: intentReload},
				},
			},
			{separator: true},
			{click: new(gesture.Click), label: uiText.TextSizeMenu, act: intentTextSize},
			{click: new(gesture.Click), label: uiText.Settings, act: intentSettings},
			{separator: true},
			{
				click: new(gesture.Click),
				label: uiText.Save,
				children: []*menuItem{
					{click: new(gesture.Click), label: uiText.SavePDF, act: intentSavePDF},
					{click: new(gesture.Click), label: uiText.SavePNG, act: intentSavePNG},
					{separator: true},
					{click: new(gesture.Click), label: uiText.SaveText, act: intentSaveText},
				},
			},
			{separator: true},
			{
				click: new(gesture.Click),
				label: uiText.Debug,
				children: []*menuItem{
					{click: new(gesture.Click), label: uiText.ViewSource, act: intentViewSource},
					{click: new(gesture.Click), label: uiText.Console, act: intentConsole},
				},
			},
		},
	}
}

// closeMenu closes the popup menu and any expanded submenu.
func (tb *toolbarState) closeMenu() {
	tb.open = false
	tb.openSub = nil
}

// normalizeLocation turns address-bar text into a location the loader
// understands: a URL as-is, a host name (or host/path) gets https://, a
// path or an existing file as-is, and any other text becomes a web search.
func normalizeLocation(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	if isBlankLoc(s) {
		return s, true
	}
	if strings.HasPrefix(s, "asagao:") || strings.HasPrefix(s, "about:") {
		return s, true
	}
	if strings.Contains(s, "://") || strings.HasPrefix(s, "/") ||
		strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || strings.HasPrefix(s, "~/") {
		return s, true
	}
	if i := strings.Index(s, "/"); i >= 0 {
		// host/path (example.com/a) is a URL; dir/file is a path, even
		// with spaces, so a relative path is never sent to a search.
		if strings.Contains(s[:i], ".") {
			return "https://" + s, true
		}
		return s, true
	}
	// A bare name ending in a document extension is a local file;
	// any other dotted bare name without spaces is a host.
	lower := strings.ToLower(s)
	for _, ext := range []string{".html", ".htm", ".md", ".txt", ".pdf", ".png", ".jpg", ".jpeg", ".gif", ".svg"} {
		if strings.HasSuffix(lower, ext) {
			return s, true
		}
	}
	if !strings.ContainsAny(s, " \t") && strings.Contains(s, ".") {
		return "https://" + s, true
	}
	if lower == "localhost" || strings.HasPrefix(lower, "localhost:") ||
		strings.HasPrefix(s, "[") || strings.Contains(s, ":") {
		return s, true
	}
	// Only now does an existing file or directory win over a search, so a
	// local file named like a host cannot shadow that host.
	if _, err := os.Stat(s); err == nil {
		return s, true
	}
	return searchLocation(s), true
}

// searchLocation builds the web-search URL for address-bar text that is
// not a location.
func searchLocation(q string) string {
	return "https://lite.duckduckgo.com/lite/?q=" + url.QueryEscape(q)
}

// poll reads the toolbar's input for this frame and returns the action
// to run, if any. Every action is returned as an intent: the caller
// owns the navigation state (and the displayed page's location, which
// is what "Copy URL" must copy — not the text being edited).
func (tb *toolbarState) poll(gtx layout.Context) (toolbarIntent, bool) {
	for {
		ev, ok := tb.urlEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			if loc, ok := normalizeLocation(tb.urlEd.Text()); ok {
				tb.closeMenu()
				return toolbarIntent{kind: intentGo, loc: loc}, true
			}
		}
	}
	if tb.dismiss != nil {
		for {
			ev, ok := tb.dismiss.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindClick {
				tb.closeMenu()
			}
		}
	}
	for {
		ev, ok := tb.back.Update(gtx.Source)
		if !ok {
			break
		}
		if ev.Kind == gesture.KindClick {
			return toolbarIntent{kind: intentBack}, true
		}
	}
	for {
		ev, ok := tb.reload.Update(gtx.Source)
		if !ok {
			break
		}
		if ev.Kind == gesture.KindClick {
			return toolbarIntent{kind: intentReload}, true
		}
	}
	for {
		ev, ok := tb.star.Update(gtx.Source)
		if !ok {
			break
		}
		if ev.Kind == gesture.KindClick {
			return toolbarIntent{kind: intentToggleBookmark}, true
		}
	}
	for {
		ev, ok := tb.menu.Update(gtx.Source)
		if !ok {
			break
		}
		if ev.Kind == gesture.KindClick {
			if tb.open {
				tb.closeMenu()
			} else {
				tb.open = true
				tb.openSub = nil
				tb.dismiss = new(gesture.Click)
			}
		}
	}
	if tb.open {
		for _, it := range tb.items {
			if it.separator || it.click == nil {
				continue
			}
			for {
				ev, ok := it.click.Update(gtx.Source)
				if !ok {
					break
				}
				if ev.Kind != gesture.KindClick {
					continue
				}
				if len(it.children) > 0 {
					if tb.openSub == it {
						tb.openSub = nil
					} else {
						tb.openSub = it
					}
					continue
				}
				tb.closeMenu()
				return toolbarIntent{kind: it.act}, true
			}
		}
		if tb.openSub != nil {
			for _, sub := range tb.openSub.children {
				if sub.separator || sub.click == nil {
					continue
				}
				for {
					ev, ok := sub.click.Update(gtx.Source)
					if !ok {
						break
					}
					if ev.Kind != gesture.KindClick {
						continue
					}
					tb.closeMenu()
					return toolbarIntent{kind: sub.act}, true
				}
			}
		}
	}
	return toolbarIntent{}, false
}

// loadingSpinAngle returns the clockwise rotation angle (in radians) for the
// reload icon given the time loading began and the current frame timestamp.
func loadingSpinAngle(start, now time.Time) float32 {
	if start.IsZero() || !now.After(start) {
		return 0
	}
	period := loadingSpinPeriod.Seconds()
	phase := math.Mod(now.Sub(start).Seconds(), period) / period
	return float32(phase * 2 * math.Pi)
}

// layout draws the bar in the top toolbarHeight dp of the window.
func (tb *toolbarState) layout(gtx layout.Context, sh *text.Shaper, textM, selectM op.CallOp, canBack, starred, loading bool) layout.Dimensions {
	winW := gtx.Constraints.Max.X
	h := gtx.Dp(unit.Dp(toolbarHeight))
	bar := image.Rect(0, 0, winW, h)
	paint.FillShape(gtx.Ops, barBG, clip.Rect(bar).Op())
	paint.FillShape(gtx.Ops, barBorder, clip.Rect(image.Rect(0, h-1, winW, h)).Op())

	var reloadAngle float32
	if loading {
		if tb.loadStart.IsZero() {
			tb.loadStart = gtx.Now
		}
		reloadAngle = loadingSpinAngle(tb.loadStart, gtx.Now)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(loadingFrameInterval)})
	} else {
		tb.loadStart = time.Time{}
	}

	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	dim := colorMaterial(gtx.Ops, barDim)
	btn := gtx.Dp(unit.Dp(40))
	pad := gtx.Dp(unit.Dp(6))
	fs := unit.Sp(18)

	drawButton := func(r image.Rectangle, label string, click *gesture.Click, mat op.CallOp, angle float32) {
		cs := clip.Rect(r).Push(gtx.Ops)
		click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		off := op.Offset(r.Min).Push(gtx.Ops)
		var rot op.TransformStack
		if angle != 0 {
			center := f32.Pt(float32(r.Dx())/2, float32(r.Dy())/2)
			rot = op.Affine(f32.Affine2D{}.Rotate(center, angle)).Push(gtx.Ops)
		}
		layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
			return widget.Label{MaxLines: 1}.Layout(g, sh, font.Font{}, fs, label, mat)
		})
		if angle != 0 {
			rot.Pop()
		}
		off.Pop()
	}

	backMat := black
	if !canBack {
		backMat = dim
	}
	drawButton(image.Rect(pad, 0, pad+btn, h), "←", tb.back, backMat, 0)
	drawButton(image.Rect(pad+btn, 0, pad+2*btn, h), "↻", tb.reload, black, reloadAngle)
	// The star sits at the right end of the address bar, just left of
	// the menu button: a filled star for a bookmarked page, an outline
	// star (dimmed) otherwise.
	starMat, starLabel := dim, "☆"
	if starred {
		starMat, starLabel = black, "★"
	}
	drawButton(image.Rect(winW-pad-2*btn, 0, winW-pad-btn, h), starLabel, tb.star, starMat, 0)
	drawButton(image.Rect(winW-pad-btn, 0, winW-pad, h), "≡", tb.menu, black, 0)

	// URL field: a white box (gray while loading) with the editor inside.
	fieldBG := barField
	urlTextM := textM
	if loading {
		fieldBG = barFieldLoading
		urlTextM = colorMaterial(gtx.Ops, barLoadingText)
	}
	field := image.Rect(pad+2*btn+pad, pad, winW-pad-2*btn-pad, h-pad)
	paint.FillShape(gtx.Ops, barBorder, clip.Rect(field).Op())
	paint.FillShape(gtx.Ops, fieldBG, clip.Rect(field.Inset(1)).Op())
	{
		inner := field.Inset(gtx.Dp(unit.Dp(6)))
		// Editor の行ボックスが欄の上下中央に来るようずらす。無補正だと
		// 行が上端に張り付き、フォーカス時に上寄りに見える（Issue #256）。
		_, lineHeight := gioLineMetrics(sh, gtx, unit.Sp(14), editorSample(tb.urlEd.Text()))
		dy := round((float64(inner.Dy()) - lineHeight) / 2)
		cs := clip.Rect(inner).Push(gtx.Ops)
		off := op.Offset(inner.Min.Add(image.Pt(0, dy))).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(inner.Size())
		if tb.focusURL {
			tb.focusURL = false
			gtx.Execute(key.FocusCmd{Tag: tb.urlEd})
			tb.urlEd.SetCaret(tb.urlEd.Len(), 0)
		}
		tb.urlEd.Layout(g, sh, font.Font{}, unit.Sp(14), urlTextM, selectM)
		off.Pop()
		cs.Pop()
	}
	return layout.Dimensions{Size: image.Pt(winW, h)}
}

func menuItemsHeight(items []*menuItem, rowH, sepH int) int {
	h := 0
	for _, it := range items {
		if it.separator {
			h += sepH
		} else {
			h += rowH
		}
	}
	return h
}

// layoutMenu draws the popup menu under the menu button while it is open.
func (tb *toolbarState) layoutMenu(gtx layout.Context, sh *text.Shaper) {
	if !tb.open {
		return
	}
	win := gtx.Constraints.Max
	cs := clip.Rect{Max: win}.Push(gtx.Ops)
	if tb.dismiss != nil {
		tb.dismiss.Add(gtx.Ops)
	}
	cs.Pop()

	barH := gtx.Dp(unit.Dp(chromeHeight))
	rowH := gtx.Dp(unit.Dp(36))
	sepH := gtx.Dp(unit.Dp(9))
	pad := gtx.Dp(unit.Dp(6))
	w := gtx.Dp(unit.Dp(180))
	textH := gtx.Dp(unit.Dp(20))
	padX := gtx.Dp(unit.Dp(10))
	panel := image.Rect(win.X-w-pad, barH, win.X-pad, barH+menuItemsHeight(tb.items, rowH, sepH)+2)
	paint.FillShape(gtx.Ops, dropBorder, clip.Rect(panel).Op())
	paint.FillShape(gtx.Ops, dropBG, clip.Rect(panel.Inset(1)).Op())
	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	drawSep := func(x0, x1, y int) {
		lineY := y + sepH/2
		paint.FillShape(gtx.Ops, menuSepColor, clip.Rect(image.Rect(x0+padX, lineY, x1-padX, lineY+1)).Op())
	}
	drawRow := func(row image.Rectangle, it *menuItem, active bool) {
		if active {
			paint.FillShape(gtx.Ops, menuActiveBG, clip.Rect(row).Op())
		}
		rc := clip.Rect(row).Push(gtx.Ops)
		it.click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		rc.Pop()
		g := gtx
		g.Constraints = layout.Exact(row.Size())
		g.Constraints.Min = image.Point{}
		off := op.Offset(image.Pt(row.Min.X+padX, row.Min.Y+(rowH-textH)/2)).Push(gtx.Ops)
		widget.Label{MaxLines: 1}.Layout(g, sh, font.Font{}, unit.Sp(14), it.label, black)
		off.Pop()
		if len(it.children) > 0 {
			arrowW := gtx.Dp(unit.Dp(16))
			aoff := op.Offset(image.Pt(row.Max.X-arrowW, row.Min.Y+(rowH-textH)/2)).Push(gtx.Ops)
			widget.Label{MaxLines: 1}.Layout(g, sh, font.Font{}, unit.Sp(14), "▸", black)
			aoff.Pop()
		}
	}
	openSubY := -1
	y := panel.Min.Y + 1
	for _, it := range tb.items {
		if it.separator {
			drawSep(panel.Min.X+1, panel.Max.X-1, y)
			y += sepH
			continue
		}
		row := image.Rect(panel.Min.X+1, y, panel.Max.X-1, y+rowH)
		active := tb.openSub == it
		if active {
			openSubY = y - 1
		}
		drawRow(row, it, active)
		y += rowH
	}
	if tb.openSub != nil && openSubY >= 0 && len(tb.openSub.children) > 0 {
		subH := menuItemsHeight(tb.openSub.children, rowH, sepH) + 2
		subY := openSubY
		if subY+subH > win.Y-pad {
			subY = max(barH, win.Y-pad-subH)
		}
		subMaxX := panel.Min.X + 1
		subMinX := max(subMaxX-w, pad)
		subPanel := image.Rect(subMinX, subY, subMinX+w, subY+subH)
		paint.FillShape(gtx.Ops, dropBorder, clip.Rect(subPanel).Op())
		paint.FillShape(gtx.Ops, dropBG, clip.Rect(subPanel.Inset(1)).Op())
		sy := subPanel.Min.Y + 1
		for _, sub := range tb.openSub.children {
			if sub.separator {
				drawSep(subPanel.Min.X+1, subPanel.Max.X-1, sy)
				sy += sepH
				continue
			}
			row := image.Rect(subPanel.Min.X+1, sy, subPanel.Max.X-1, sy+rowH)
			drawRow(row, sub, false)
			sy += rowH
		}
	}
}
