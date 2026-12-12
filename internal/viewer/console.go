//go:build browser

package viewer

import (
	"fmt"
	"image"
	"io"
	"strings"
	"sync"
	"unicode/utf8"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"
)

const (
	consoleLogLimit     = 300
	consoleMessageLimit = 4096
)

// consoleEntry is one log line: the level it was added with and the
// full rendered text ("level message").
type consoleEntry struct {
	level, text string
}

// consoleFilter selects which entries the console output shows.
type consoleFilter int

const (
	filterAll consoleFilter = iota
	filterErrors
	filterWarnings // warnings and errors
)

// isErrorEntry reports whether e counts as an error for filtering and
// the header counts. Lint findings carry their severity inside the
// message text, so a lint line counts when it reports one.
func isErrorEntry(e consoleEntry) bool {
	if e.level == "error" || e.level == "[error]" {
		return true
	}
	return e.level == "[lint]" && strings.Contains(e.text, ": error ")
}

func isWarnEntry(e consoleEntry) bool {
	if e.level == "warn" {
		return true
	}
	return e.level == "[lint]" && strings.Contains(e.text, ": warning ")
}

func entryVisible(e consoleEntry, f consoleFilter) bool {
	switch f {
	case filterErrors:
		return isErrorEntry(e)
	case filterWarnings:
		return isErrorEntry(e) || isWarnEntry(e)
	}
	return true
}

// consoleLog belongs to a single document and is populated even when the
// console is closed. The script loop and UI can both append messages.
type consoleLog struct {
	mu       sync.Mutex
	entries  []consoleEntry
	revision uint64
}

func (l *consoleLog) add(level, message string) {
	if len(message) > consoleMessageLimit {
		end := consoleMessageLimit
		for !utf8.RuneStart(message[end]) {
			end--
		}
		message = strings.Clone(message[:end]) + "…"
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) == consoleLogLimit {
		copy(l.entries, l.entries[1:])
		l.entries = l.entries[:consoleLogLimit-1]
	}
	l.entries = append(l.entries, consoleEntry{level, level + " " + message})
	l.revision++
}

// issueSummary counts the error and warning entries and returns the
// text of the last max of them, oldest first (the context menu's info
// dialog, Issue #784). A nil log has none.
func (l *consoleLog) issueSummary(max int) (errs, warns int, recent []string) {
	if l == nil {
		return 0, 0, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries {
		switch {
		case isErrorEntry(e):
			errs++
		case isWarnEntry(e):
			warns++
		default:
			continue
		}
		recent = append(recent, e.text)
		if len(recent) > max {
			recent = recent[1:]
		}
	}
	return errs, warns, recent
}

func (l *consoleLog) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = nil
	l.revision++
}

func (l *consoleLog) snapshot(since uint64) (string, uint64, bool) {
	return l.snapshotFiltered(since, filterAll)
}

// snapshotFiltered is snapshot restricted to the entries visible under f.
func (l *consoleLog) snapshotFiltered(since uint64, f consoleFilter) (string, uint64, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if since == l.revision {
		return "", since, false
	}
	return l.joinLocked(f), l.revision, true
}

// visibleText returns the joined text of the entries visible under f,
// regardless of revision (for copy / save).
func (l *consoleLog) visibleText(f consoleFilter) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.joinLocked(f)
}

func (l *consoleLog) joinLocked(f consoleFilter) string {
	parts := make([]string, 0, len(l.entries))
	for _, e := range l.entries {
		if entryVisible(e, f) {
			parts = append(parts, e.text)
		}
	}
	return strings.Join(parts, "\n")
}

// counts returns how many entries count as errors and as warnings
// (an entry counts in at most one bucket; errors first).
func (l *consoleLog) counts() (errs, warns int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries {
		switch {
		case isErrorEntry(e):
			errs++
		case isWarnEntry(e):
			warns++
		}
	}
	return errs, warns
}

type consoleState struct {
	open, focus   bool
	input, output widget.Editor
	run, close    widget.Clickable
	menu          widget.Clickable
	lintHTML      widget.Clickable
	lintCSS       widget.Clickable
	pageInfo      widget.Clickable
	filterAllBtn  widget.Clickable
	filterErrBtn  widget.Clickable
	filterWarnBtn widget.Clickable
	copyLogBtn    widget.Clickable
	saveLogBtn    widget.Clickable
	clearLog      widget.Clickable
	menuOpen      bool
	filter        consoleFilter
	shownFilter   consoleFilter
	pending       <-chan struct{}
	revision      uint64
	theme         *material.Theme
}

func newConsole() *consoleState {
	return &consoleState{
		input:  widget.Editor{SingleLine: true, Submit: true},
		output: widget.Editor{ReadOnly: true},
		theme:  material.NewTheme(),
	}
}

func (c *consoleState) resetPage() {
	c.input.SetText("")
	c.output.SetText("")
	c.revision = 0
	c.menuOpen = false
	c.filter, c.shownFilter = filterAll, filterAll
	c.focus = c.open
}

func (c *consoleState) pollResult() {
	select {
	case <-c.pending:
		c.pending = nil
		c.focus = true
	default:
	}
}

func (c *consoleState) execute(st *browserState, w *app.Window) {
	source := strings.TrimSpace(c.input.Text())
	if source == "" {
		return
	}
	session := st.page.parsed.Session
	logs := st.page.consoleLogs
	logs.add(">", source)
	c.input.SetText("")
	done := make(chan struct{})
	c.pending = done
	go func() {
		value, has, err := session.Eval(source, "console")
		switch {
		case err != nil:
			logs.add("[error]", err.Error())
		case has:
			logs.add("<", value)
		default:
			logs.add("<", "undefined")
		}
		close(done)
		w.Invalidate()
	}()
}

// runLint runs build off the UI goroutine and appends its lines to the log.
// While it runs, c.pending keeps the frame loop on the console alone —
// the same trade-off as a JS eval — so lint stays a short, on-demand check.
func (c *consoleState) runLint(st *browserState, w *app.Window, build func(loadedPage) []string) {
	logs := st.page.consoleLogs
	page := st.page
	done := make(chan struct{})
	c.pending = done
	go func() {
		for _, line := range build(page) {
			logs.add("[lint]", line)
		}
		close(done)
		w.Invalidate()
	}()
}

// menuAction handles the hamburger menu. Items need the page's log, so they
// are ignored while a job is running or the page is loading.
func (c *consoleState) menuAction(gtx layout.Context, st *browserState, w *app.Window) {
	if c.menu.Clicked(gtx) {
		c.menuOpen = !c.menuOpen
	}
	htmlClick := c.lintHTML.Clicked(gtx)
	cssClick := c.lintCSS.Clicked(gtx)
	infoClick := c.pageInfo.Clicked(gtx)
	fAllClick := c.filterAllBtn.Clicked(gtx)
	fErrClick := c.filterErrBtn.Clicked(gtx)
	fWarnClick := c.filterWarnBtn.Clicked(gtx)
	copyClick := c.copyLogBtn.Clicked(gtx)
	saveClick := c.saveLogBtn.Clicked(gtx)
	clearClick := c.clearLog.Clicked(gtx)
	if !(htmlClick || cssClick || infoClick || fAllClick || fErrClick || fWarnClick || copyClick || saveClick || clearClick) {
		return
	}
	c.menuOpen = false
	logs := st.page.consoleLogs
	if logs == nil || c.pending != nil || st.loading {
		return
	}
	switch {
	case htmlClick:
		c.runLint(st, w, lintHTMLLines)
	case cssClick:
		c.runLint(st, w, lintCSSLines)
	case infoClick:
		for _, line := range pageInfoLines(st.page) {
			logs.add("[info]", line)
		}
	case fAllClick:
		c.filter = filterAll
	case fErrClick:
		c.filter = filterErrors
	case fWarnClick:
		c.filter = filterWarnings
	case copyClick:
		text := logs.visibleText(c.filter)
		gtx.Execute(clipboard.WriteCmd{Type: clipboardMIME, Data: io.NopCloser(strings.NewReader(text))})
		logs.add("[info]", "Log copied to clipboard")
	case saveClick:
		if path, err := saveConsoleLog(logs.visibleText(c.filter)); err != nil {
			logs.add("[error]", "Log save failed: "+err.Error())
		} else {
			logs.add("[info]", "Log saved to "+path)
		}
	case clearClick:
		logs.clear()
	}
}

// widestMenuWidth returns the uniform width for the menu items: the
// widest label plus horizontal padding on both sides, at least floor.
func widestMenuWidth(textWidths []int, padding, floor int) int {
	w := floor
	for _, tw := range textWidths {
		if tw+2*padding > w {
			w = tw + 2*padding
		}
	}
	return w
}

// menuWidth measures the menu labels with the theme shaper and returns
// the width every menu item is drawn at, so the column lines up instead
// of each button hugging its own label (Issue #708).
func (c *consoleState) menuWidth(gtx layout.Context) int {
	labels := []string{
		uiText.LintHTML, uiText.LintCSS, uiText.PageInfo,
		uiText.FilterAll, uiText.FilterErrors, uiText.FilterWarnings,
		uiText.CopyLog, uiText.SaveLog, uiText.ClearLog,
	}
	widths := make([]int, len(labels))
	if sh := c.theme.Shaper; sh != nil {
		// material.Button renders its label at TextSize*14/16.
		size := c.theme.TextSize * 14.0 / 16.0
		for i, s := range labels {
			sh.LayoutString(text.Parameters{
				Font:     font.Font{Typeface: c.theme.Face},
				PxPerEm:  fixed.I(gtx.Sp(size)),
				MaxWidth: 1 << 20,
			}, s)
			var adv fixed.Int26_6
			for {
				g, ok := sh.NextGlyph()
				if !ok {
					break
				}
				adv += g.Advance
			}
			widths[i] = int((adv + 63) / 64)
		}
	}
	return widestMenuWidth(widths, gtx.Dp(unit.Dp(20)), gtx.Dp(unit.Dp(170)))
}

// layoutMenu draws the menu panel: a column of buttons all forced to
// the same width. It is laid out as an overlay (see layout), so opening
// it does not push the console output down (Issue #708).
func (c *consoleState) layoutMenu(gtx layout.Context) layout.Dimensions {
	w := c.menuWidth(gtx)
	if max := gtx.Constraints.Max.X; max > 0 && w > max {
		// A window narrower than the menu: never force a width the
		// constraints cannot hold (Min.X must not exceed Max.X).
		w = max
	}
	item := func(btn *widget.Clickable, label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return material.Button(c.theme, btn, label).Layout(gtx)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		item(&c.lintHTML, uiText.LintHTML),
		item(&c.lintCSS, uiText.LintCSS),
		item(&c.pageInfo, uiText.PageInfo),
		item(&c.filterAllBtn, uiText.FilterAll),
		item(&c.filterErrBtn, uiText.FilterErrors),
		item(&c.filterWarnBtn, uiText.FilterWarnings),
		item(&c.copyLogBtn, uiText.CopyLog),
		item(&c.saveLogBtn, uiText.SaveLog),
		item(&c.clearLog, uiText.ClearLog),
	)
}

func (c *consoleState) layout(gtx layout.Context, sh *text.Shaper, st *browserState, w *app.Window) {
	c.theme.Shaper = sh
	dialog := st.currentDialog() != nil
	st.clipboard.poll(gtx, st.loading)
	modal := dialog || st.clipboard.read != nil
	ready := st.page.jsEnabled && !st.loading && c.pending == nil && !modal
	if !dialog && c.pending == nil {
		event, _ := gtx.Event(key.Filter{Name: key.NameEscape})
		ke, isKey := event.(key.Event)
		escape := isKey && ke.State == key.Press
		if modal && escape {
			st.clipboard.cancelRead()
			c.focus = true
		} else if !modal && (c.close.Clicked(gtx) || escape) {
			c.open = false
			w.Invalidate()
		}
	}
	if !modal {
		c.menuAction(gtx, st, w)
	}
	// A lint started by the menu this frame owns c.pending now; the
	// JS input must not start a second job on top of it.
	ready = ready && c.pending == nil
	submit := c.run.Clicked(gtx)
	for {
		event, ok := c.input.Update(gtx)
		if !ok {
			break
		}
		if _, ok := event.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	if ready && c.open && submit {
		c.execute(st, w)
		ready = c.pending == nil
	}
	if ready && c.focus {
		gtx.Execute(key.FocusCmd{Tag: &c.input})
		c.focus = false
	}
	if logs := st.page.consoleLogs; logs != nil {
		since := c.revision
		if c.filter != c.shownFilter {
			// The filter changed: force a re-render even when the
			// log itself has not grown since the last frame.
			since = ^uint64(0)
		}
		if output, revision, changed := logs.snapshotFiltered(since, c.filter); changed {
			c.revision = revision
			c.shownFilter = c.filter
			c.output.SetText(output)
			c.output.SetCaret(c.output.Len(), c.output.Len())
		}
	}
	paint.FillShape(gtx.Ops, c.theme.Bg, clip.Rect{Max: gtx.Constraints.Max}.Op())
	body := gtx
	if modal {
		body.Source = input.Source{}
	}
	layout.Stack{Alignment: layout.NE}.Layout(body,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Point{}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(material.H6(c.theme, uiText.Console).Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if logs := st.page.consoleLogs; logs != nil {
											if errs, warns := logs.counts(); errs+warns > 0 {
												return material.Body1(c.theme, fmt.Sprintf(uiText.ConsoleCounts, errs, warns)).Layout(gtx)
											}
										}
										return layout.Dimensions{}
									}),
								)
							}),
							layout.Rigid(material.Button(c.theme, &c.menu, "≡").Layout),
							layout.Rigid(layout.Spacer{Width: unit.Dp(8)}.Layout),
							layout.Rigid(material.Button(c.theme, &c.close, uiText.Close).Layout),
						)
					}),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Flexed(1, material.Editor(c.theme, &c.output, "").Layout),
					layout.Rigid(layout.Spacer{Height: unit.Dp(12)}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case !st.page.jsEnabled:
							return material.Body1(c.theme, uiText.ConsoleDisabled).Layout(gtx)
						case c.pending != nil || st.loading:
							return material.Body1(c.theme, uiText.ConsoleBusy).Layout(gtx)
						}
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, material.Editor(c.theme, &c.input, uiText.ConsoleInput).Layout),
							layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
							layout.Rigid(material.Button(c.theme, &c.run, uiText.Run).Layout),
						)
					}),
				)
			})
		}),
		// The menu overlays the console from the top right, below the
		// header, instead of taking part in the vertical layout
		// (Issue #708).
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !c.menuOpen {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: unit.Dp(64), Right: unit.Dp(16)}.Layout(gtx, c.layoutMenu)
		}),
	)
	st.clipboard.layout(gtx, gtx.Constraints.Max, sh, st.page.clipboardOrigin())
}
