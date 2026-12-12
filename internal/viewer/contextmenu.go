//go:build browser

package viewer

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// Right-click context menu on the page (Issue #784).
//
// A secondary press on the page opens a small popup menu at the
// pointer: Copy, Open in New Tab (links only), View Source and Show
// Info. Show Info opens a panel with the page title, URL, the CSS
// selector of the element under the pointer, and the errors and
// warnings the page has logged.
//
// Everything the menu acts on (the text to copy, the resolved link
// target) is fixed when the menu opens, because a script-triggered
// relayout while it is open replaces the DOM nodes it was opened on.

// ctxKind is what a context menu entry does.
type ctxKind int

const (
	ctxCopy ctxKind = iota
	ctxOpenNewTab
	ctxViewSource
	ctxShowInfo
)

// ctxItem is one context menu entry.
type ctxItem struct {
	kind  ctxKind
	label string
	click *gesture.Click
}

// contextAction is what the frame loop must carry out for a chosen
// entry. Entries that finish inside the menu (Show Info, dismissing)
// never produce one.
type contextAction struct {
	kind ctxKind
	text string // ctxCopy: the string to put on the clipboard
	loc  string // ctxOpenNewTab: the resolved link target
	frag string
}

// contextMenuState is the menu (and its info panel) of one tab.
type contextMenuState struct {
	open bool // the popup menu is showing
	info bool // the info panel is showing

	// Anchor is the pointer position in window pixels.
	x, y int

	node     *dom.Node
	box      giobackend.ElementBox
	hasBox   bool
	rawHref  string
	linkLoc  string
	linkFrag string
	linkOK   bool
	copyText string

	items    []*ctxItem
	dismiss  *gesture.Click
	blocker  *gesture.Click
	closeBtn *gesture.Click
	data     contextInfo
	// infoRows is built once when the info panel opens, so the
	// per-value click handlers keep their identity across frames
	// (rebuilding them per frame would drop clicks, cf. Issue #727).
	infoRows   []infoRow
	lastCopied string // the value most recently copied from the panel
}

// contextInfo is what the info panel shows.
type contextInfo struct {
	Title    string
	URL      string
	Selector string
	Tag      string
	Link     string
	Errors   int
	Warnings int
	Recent   []string // the latest error / warning entries, oldest first
}

// contextRecentMax is how many recent log entries the info panel lists.
const contextRecentMax = 5

// nearestLinkHref returns the raw href of n or its closest <a href>
// ancestor.
func nearestLinkHref(n *dom.Node) (string, bool) {
	for a := n; a != nil; a = a.Parent {
		if a.Tag != "a" {
			continue
		}
		if href := strings.TrimSpace(a.Attr["href"]); href != "" {
			return href, true
		}
	}
	return "", false
}

// linkURLString joins a resolved link target back into one URL.
func linkURLString(loc, frag string) string {
	if frag == "" {
		return loc
	}
	return loc + "#" + frag
}

// chooseCopyText picks what Copy puts on the clipboard: the selected
// text if there is any, else the link URL, else the page URL.
func chooseCopyText(selected, link, pageURL string) string {
	if selected != "" {
		return selected
	}
	if link != "" {
		return link
	}
	return pageURL
}

// buildContextItems returns the menu entries: Copy (only when there is
// something to copy), Open in New Tab (links only), View Source and
// Show Info.
func buildContextItems(isLink bool, copyText string) []*ctxItem {
	var items []*ctxItem
	add := func(kind ctxKind, label string) {
		items = append(items, &ctxItem{kind: kind, label: label, click: new(gesture.Click)})
	}
	if copyText != "" {
		add(ctxCopy, uiText.Copy)
	}
	if isLink {
		add(ctxOpenNewTab, uiText.OpenInNewTab)
	}
	add(ctxViewSource, uiText.ViewSource)
	add(ctxShowInfo, uiText.ShowInfo)
	return items
}

// cssSelectorForNode returns a selector that identifies n: the path
// from the root element, each step the tag name plus #id and .class
// parts, with :nth-of-type(k) on steps that have same-tag siblings.
// A text node stands for its parent element; nil gives "".
func cssSelectorForNode(n *dom.Node) string {
	for n != nil && !isElementNode(n) {
		n = n.Parent
	}
	var steps []string
	for ; n != nil && isElementNode(n); n = n.Parent {
		step := n.Tag
		if id := strings.TrimSpace(n.Attr["id"]); id != "" {
			step += "#" + cssEscapeIdent(id)
		}
		for _, c := range strings.Fields(n.Attr["class"]) {
			step += "." + cssEscapeIdent(c)
		}
		if p := n.Parent; p != nil {
			same, index := 0, 0
			for _, s := range p.Children {
				if s.Tag != n.Tag {
					continue
				}
				same++
				if s == n {
					index = same
				}
			}
			if same > 1 {
				step += fmt.Sprintf(":nth-of-type(%d)", index)
			}
		}
		steps = append(steps, step)
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	return strings.Join(steps, " > ")
}

// cssEscapeIdent escapes s as a CSS identifier (the CSSOM
// "serialize an identifier" rules): ASCII letters, digits, '-' and
// '_' and non-ASCII pass through, a digit in first place (or right
// after a leading '-') is written as a hex escape, and every other
// character gets a backslash. Without this, an id like "a:b" would
// read as a pseudo-class in the selector.
func cssEscapeIdent(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= 0x80, r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			if i == 0 || i == 1 && s[0] == '-' {
				fmt.Fprintf(&b, "\\%x ", r)
			} else {
				b.WriteRune(r)
			}
		case r == '-':
			if s == "-" {
				b.WriteString("\\-")
			} else {
				b.WriteRune(r)
			}
		default:
			b.WriteRune('\\')
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isElementNode reports whether n is an element (not text, comment or
// the document node).
func isElementNode(n *dom.Node) bool {
	return n.Tag != "" && !strings.HasPrefix(n.Tag, "#")
}

// buildContextInfo assembles the info panel data for the element node
// of page. linkURL is the link target under the pointer, "" for none.
func buildContextInfo(page loadedPage, node *dom.Node, linkURL string) contextInfo {
	info := contextInfo{
		Title:    pageTitle(page),
		URL:      page.loc,
		Selector: cssSelectorForNode(node),
		Link:     linkURL,
	}
	for n := node; n != nil; n = n.Parent {
		if isElementNode(n) {
			info.Tag = n.Tag
			break
		}
	}
	info.Errors, info.Warnings, info.Recent = page.consoleLogs.issueSummary(contextRecentMax)
	return info
}

// infoLine is one value of an info row, shown on up to lines lines.
// Clicking a value copies it to the clipboard, so every line carries
// its own click handler.
type infoLine struct {
	text  string
	lines int
	click *gesture.Click
}

func newInfoLine(text string, lines int) infoLine {
	return infoLine{text: text, lines: lines, click: new(gesture.Click)}
}

// infoRow is a labelled group of values in the info panel.
type infoRow struct {
	label  string
	values []infoLine
}

// rows lays the info out for display.
func (ci contextInfo) rows() []infoRow {
	var rows []infoRow
	add := func(label string, values ...infoLine) {
		rows = append(rows, infoRow{label: label, values: values})
	}
	add(uiText.InfoPageTitle, newInfoLine(ci.Title, 2))
	add(uiText.InfoURL, newInfoLine(ci.URL, 2))
	if ci.Tag != "" {
		add(uiText.InfoElement, newInfoLine("<"+ci.Tag+">", 1))
	}
	if ci.Selector != "" {
		add(uiText.InfoSelector, newInfoLine(ci.Selector, 3))
	}
	if ci.Link != "" {
		add(uiText.InfoLink, newInfoLine(ci.Link, 2))
	}
	if ci.Errors == 0 && ci.Warnings == 0 {
		add(uiText.InfoErrors, newInfoLine(uiText.InfoNone, 1))
	} else {
		values := []infoLine{newInfoLine(fmt.Sprintf(uiText.ConsoleCounts, ci.Errors, ci.Warnings), 1)}
		for _, r := range ci.Recent {
			values = append(values, newInfoLine(r, 2))
		}
		add(uiText.InfoErrors, values...)
	}
	return rows
}

// clampMenuOrigin places a w×h popup whose anchor is (x, y) inside a
// win-sized window: it opens down-right of the anchor, flips to the
// other side of the anchor on an edge it would cross, and is finally
// clamped so it never leaves the window.
func clampMenuOrigin(x, y, w, h int, win image.Point) image.Point {
	if x+w > win.X {
		x -= w
	}
	if y+h > win.Y {
		y -= h
	}
	x = max(min(x, win.X-w), 0)
	y = max(min(y, win.Y-h), 0)
	return image.Pt(x, y)
}

// placeInfoPanel puts a w×h info panel at the anchor when it fits
// there, else in the middle of the window.
func placeInfoPanel(x, y, w, h int, win image.Point) image.Point {
	if x >= 0 && y >= 0 && x+w <= win.X && y+h <= win.Y {
		return image.Pt(x, y)
	}
	return image.Pt(max((win.X-w)/2, 0), max((win.Y-h)/2, 0))
}

// contextMenuNoChrome is set by run(): in kiosk mode the window has
// no tab bar, toolbar or page padding, so the menu anchor must not
// add them.
var contextMenuNoChrome bool

// contextMenuTarget returns the node a contextmenu event on page
// goes to: the element under the pointer, or the document body on
// bare page margin (the event then bubbles to the document, as in a
// browser, so a page can still preventDefault the menu there).
func contextMenuTarget(box *giobackend.ElementBox, doc *giobackend.Document) *dom.Node {
	if box != nil {
		return box.Node
	}
	if doc != nil && doc.DOM != nil {
		return doc.DOM.Body
	}
	return nil
}

// openContextMenu opens the menu at the pointer event pe on page area
// a. pos is the pointer in page points; box is the element under it,
// nil on bare page margin.
func (st *browserState) openContextMenu(gtx layout.Context, a *elemArea, pos f32.Point, box *giobackend.ElementBox) {
	c := contextMenuState{open: true}
	// Page points to window pixels: scale, then the page's offset in
	// the list and the chrome above / padding around it.
	pad, chrome := gtx.Dp(unit.Dp(windowPadding)), gtx.Dp(unit.Dp(chromeHeight))
	if contextMenuNoChrome {
		pad, chrome = 0, 0
	}
	c.x = int(pos.X*a.scale) + pad
	c.y = int(pos.Y*a.scale) + a.origin + chrome + pad
	if box != nil {
		c.node, c.box, c.hasBox = box.Node, *box, true
	}
	c.rawHref, _ = nearestLinkHref(c.node)
	link := ""
	if c.rawHref != "" {
		c.linkLoc, c.linkFrag, c.linkOK = st.page.resolveLink(c.rawHref)
		if c.linkOK {
			link = linkURLString(c.linkLoc, c.linkFrag)
		}
	}
	selected := ""
	if st.selection.hasRange() {
		selected = st.selection.copy()
	}
	c.copyText = chooseCopyText(selected, link, st.page.loc)
	c.items = buildContextItems(c.linkOK, c.copyText)
	c.dismiss = new(gesture.Click)
	c.data = buildContextInfo(st.page, c.node, link)
	st.ctxMenu = c
}

// viewCurrentSource opens the source of the page on screen (the
// toolbar's View Source and the context menu's). It is not queued
// while loading: it means "the source of the page I am looking at",
// and the page on screen is replaced when the load lands (Issue #727).
func (st *browserState) viewCurrentSource() {
	if st.loading || st.page.loc == "" || isViewSourceLoc(st.page.loc) {
		return
	}
	src := ""
	if st.page.hasSource {
		src = st.page.source
	}
	st.navigateSource(viewSourcePrefix+st.page.loc, &src)
}

// closeContextMenu closes the menu and the info panel.
func (st *browserState) closeContextMenu() {
	st.ctxMenu = contextMenuState{}
}

// contextMenuActive reports whether the menu or the info panel is up.
func (st *browserState) contextMenuActive() bool {
	return st.ctxMenu.open || st.ctxMenu.info
}

// pollContextMenu consumes the menu's clicks. A chosen entry that the
// frame loop must carry out is returned; the others finish here.
func (st *browserState) pollContextMenu(gtx layout.Context) (contextAction, bool) {
	c := &st.ctxMenu
	switch {
	case c.info:
		// A click on a value copies it; the panel stays open so
		// several values can be copied one after another.
		for _, r := range c.infoRows {
			for _, v := range r.values {
				if v.click == nil {
					continue
				}
				for {
					ev, ok := v.click.Update(gtx.Source)
					if !ok {
						break
					}
					if ev.Kind == gesture.KindClick {
						c.lastCopied = v.text
						return contextAction{kind: ctxCopy, text: v.text}, true
					}
				}
			}
		}
		closed := false
		for _, g := range []*gesture.Click{c.closeBtn, c.dismiss} {
			for g != nil {
				ev, ok := g.Update(gtx.Source)
				if !ok {
					break
				}
				if ev.Kind == gesture.KindClick {
					closed = true
				}
			}
		}
		for c.blocker != nil {
			if _, ok := c.blocker.Update(gtx.Source); !ok {
				break
			}
		}
		if closed {
			st.closeContextMenu()
		}
	case c.open:
		for _, it := range c.items {
			for {
				ev, ok := it.click.Update(gtx.Source)
				if !ok {
					break
				}
				if ev.Kind != gesture.KindClick {
					continue
				}
				act := contextAction{kind: it.kind}
				switch it.kind {
				case ctxCopy:
					act.text = c.copyText
				case ctxOpenNewTab:
					act.loc, act.frag = c.linkLoc, c.linkFrag
				case ctxShowInfo:
					c.open, c.info = false, true
					c.items = nil
					c.dismiss, c.blocker, c.closeBtn = new(gesture.Click), new(gesture.Click), new(gesture.Click)
					c.infoRows = c.data.rows()
					c.lastCopied = ""
					return contextAction{}, false
				}
				st.closeContextMenu()
				return act, true
			}
		}
		for {
			ev, ok := c.dismiss.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindClick {
				st.closeContextMenu()
				break
			}
		}
	}
	return contextAction{}, false
}

var (
	ctxHoverBG  = color.NRGBA{R: 0xec, G: 0xf0, B: 0xf6, A: 0xff}
	ctxLabelCol = color.NRGBA{R: 0x64, G: 0x74, B: 0x8b, A: 0xff}
	ctxTextCol  = color.NRGBA{R: 0x1e, G: 0x29, B: 0x3b, A: 0xff}
	ctxShade    = color.NRGBA{A: 0x33}
)

// layoutContextMenu draws the popup menu at its anchor, over the page.
func (st *browserState) layoutContextMenu(gtx layout.Context, sh *text.Shaper) {
	c := &st.ctxMenu
	if !c.open {
		return
	}
	win := gtx.Constraints.Max
	// Block the page and dismiss on a click outside the menu.
	cs := clip.Rect{Max: win}.Push(gtx.Ops)
	c.dismiss.Add(gtx.Ops)
	cs.Pop()

	rowH := gtx.Dp(unit.Dp(32))
	w := gtx.Dp(unit.Dp(200))
	padX := gtx.Dp(unit.Dp(12))
	h := rowH*len(c.items) + 2
	at := clampMenuOrigin(c.x, c.y, w, h, win)
	panel := image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
	paint.FillShape(gtx.Ops, dropBorder, clip.Rect(panel).Op())
	paint.FillShape(gtx.Ops, dropBG, clip.Rect(panel.Inset(1)).Op())
	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	textH := gtx.Dp(unit.Dp(20))
	for i, it := range c.items {
		row := image.Rect(panel.Min.X+1, panel.Min.Y+1+i*rowH, panel.Max.X-1, panel.Min.Y+1+(i+1)*rowH)
		if it.click.Hovered() {
			paint.FillShape(gtx.Ops, ctxHoverBG, clip.Rect(row).Op())
		}
		rc := clip.Rect(row).Push(gtx.Ops)
		it.click.Add(gtx.Ops)
		rc.Pop()
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(row.Dx()-padX, row.Dy())}
		off := op.Offset(image.Pt(row.Min.X+padX, row.Min.Y+(rowH-textH)/2)).Push(gtx.Ops)
		widget.Label{MaxLines: 1, Truncator: "…"}.Layout(g, sh, font.Font{}, unit.Sp(14), it.label, black)
		off.Pop()
	}
}

// layoutContextInfo draws the info panel near the anchor (centered when
// it does not fit there), with a Close button.
func (st *browserState) layoutContextInfo(gtx layout.Context, sh *text.Shaper) {
	c := &st.ctxMenu
	if !c.info {
		return
	}
	win := gtx.Constraints.Max
	// Dim the page and dismiss on a click outside the panel.
	paint.FillShape(gtx.Ops, ctxShade, clip.Rect{Max: win}.Op())
	cs := clip.Rect{Max: win}.Push(gtx.Ops)
	c.dismiss.Add(gtx.Ops)
	cs.Pop()

	margin := gtx.Dp(unit.Dp(12))
	pad := gtx.Dp(unit.Dp(14))
	w := max(min(gtx.Dp(unit.Dp(460)), win.X-2*margin), 1)
	labelH := gtx.Dp(unit.Dp(16))
	lineH := gtx.Dp(unit.Dp(18))
	gap := gtx.Dp(unit.Dp(8))
	titleH := gtx.Dp(unit.Dp(26))
	btnH := gtx.Dp(unit.Dp(32))
	btnW := gtx.Dp(unit.Dp(96))
	rows := c.infoRows
	if rows == nil {
		rows = c.data.rows()
	}
	h := pad + titleH + gap
	for _, r := range rows {
		h += labelH
		for _, v := range r.values {
			h += v.lines * lineH
		}
		h += gap
	}
	h += lineH + gap // the copy hint / copied notice line
	h += btnH + pad
	h = max(min(h, win.Y-2*margin), 1)
	at := placeInfoPanel(c.x, c.y, w, h, win)
	panel := image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}

	// Clicks inside the panel must not reach the dismiss area below.
	pc := clip.Rect(panel).Push(gtx.Ops)
	c.blocker.Add(gtx.Ops)
	pc.Pop()
	radius := gtx.Dp(unit.Dp(8))
	fillDialogRoundedRect(gtx, panel, radius, dropBorder)
	fillDialogRoundedRect(gtx, panel.Inset(1), radius, dropBG)

	body := panel.Inset(pad)
	clipBody := clip.Rect(image.Rectangle{Min: panel.Min, Max: image.Pt(panel.Max.X, panel.Max.Y-btnH-pad)}).Push(gtx.Ops)
	label := func(x, y, wd, ht, lines int, s string, sp float32, weight font.Weight, col color.NRGBA) {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(wd, ht)}
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		widget.Label{MaxLines: lines, Truncator: "…"}.Layout(g, sh, font.Font{Weight: weight}, unit.Sp(sp), s, colorMaterial(gtx.Ops, col))
		off.Pop()
	}
	y := body.Min.Y
	label(body.Min.X, y, body.Dx(), titleH, 1, uiText.InfoTitle, 16, font.SemiBold, ctxTextCol)
	y += titleH + gap
	for _, r := range rows {
		label(body.Min.X, y, body.Dx(), labelH, 1, r.label, 11, font.Medium, ctxLabelCol)
		y += labelH
		for _, v := range r.values {
			vh := v.lines * lineH
			if v.click != nil {
				rect := image.Rect(body.Min.X, y, body.Max.X, y+vh)
				if v.click.Hovered() {
					paint.FillShape(gtx.Ops, ctxHoverBG, clip.Rect(rect).Op())
				}
				rc := clip.Rect(rect).Push(gtx.Ops)
				v.click.Add(gtx.Ops)
				rc.Pop()
			}
			label(body.Min.X, y, body.Dx(), vh, v.lines, v.text, 13, font.Normal, ctxTextCol)
			y += vh
		}
		y += gap
	}
	// Footer: the copy hint, replaced by a notice once a value has
	// been copied from this panel.
	foot, footCol := uiText.InfoCopyHint, ctxLabelCol
	if c.lastCopied != "" {
		foot, footCol = "✓ "+uiText.Copied, ctxTextCol
	}
	label(body.Min.X, y, body.Dx(), lineH, 1, foot, 11, font.Normal, footCol)
	clipBody.Pop()
	btn := image.Rect(panel.Max.X-pad-btnW, panel.Max.Y-pad-btnH, panel.Max.X-pad, panel.Max.Y-pad)
	layoutDialogButton(gtx, sh, btn, uiText.Close, c.closeBtn, true)
}
