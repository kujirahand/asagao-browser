//go:build browser

package viewer

import (
	"gioui.org/gesture"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// pageWidgets are the click targets, widgets and element boxes built
// from one layout of a document.
type pageWidgets struct {
	widgets    []*controlWidget
	checkables []*checkClick
	submits    []*submitClick
	buttons    []*btnClick
	summaries  []*summaryClick
	ranges     []*rangeWidget
	rangeDrags map[*dom.Node]*rangeDrag // ドラッグ状態。再レイアウトをまたいで残す
	labels     []*labelClick
	selects    []*selectWidget
	elemBoxes  []giobackend.ElementBox
}

// buildPageWidgets builds the widgets of page. The click targets keep the
// gesture.Click they have in prev (keyed by DOM node): a press/release
// pair straddling a rebuild must still complete as a click (Issue #727).
// It reads the DOM.
func buildPageWidgets(page *loadedPage, prev pageWidgets) pageWidgets {
	doc := page.doc
	out := pageWidgets{widgets: buildControlWidgets(doc), rangeDrags: prev.rangeDrags}
	if page.preview {
		// 完成したページに差し替わると入力が失われるので、受け付けない。
		for _, w := range out.widgets {
			w.ed.ReadOnly = true
		}
	}
	checkReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range prev.checkables {
		checkReuse[c.ctrl.Node] = c.click
	}
	submitReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range prev.submits {
		submitReuse[c.ctrl.Node] = c.click
	}
	buttonReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range prev.buttons {
		buttonReuse[c.ctrl.Node] = c.click
	}
	summaryReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range prev.summaries {
		summaryReuse[c.ctrl.Node] = c.click
	}
	labelReuse := map[*dom.Node]*gesture.Click{}
	for _, c := range prev.labels {
		labelReuse[c.label] = c.click
	}
	out.checkables = buildCheckClicks(doc, checkReuse)
	out.submits = buildSubmitClicks(doc, submitReuse)
	out.buttons = buildButtonClicks(doc, buttonReuse)
	out.summaries = buildSummaryClicks(doc, summaryReuse)
	if out.rangeDrags == nil {
		out.rangeDrags = map[*dom.Node]*rangeDrag{}
	}
	out.ranges = buildRangeWidgets(doc, out.rangeDrags)
	out.labels = buildLabelClicks(doc, labelReuse)
	out.selects = buildSelectWidgets(doc)
	out.elemBoxes = doc.ElementBoxes()
	return out
}

// preparedPage is what the first display of a page needs from its DOM.
type preparedPage struct {
	widgets pageWidgets
	checks  *form.State
	lazy    *lazyTracker // nil without a parsed document
}

// prepare fills in everything that apply would otherwise read from the
// DOM, which scripts may be editing by then (Issue #1003). It must run in
// the same Session.Sync as the layout, so that the job count it records
// matches it: a later job then causes a relayout.
func (lp *loadedPage) prepare() {
	p := &preparedPage{widgets: buildPageWidgets(lp, pageWidgets{}), checks: form.NewState(lp.doc.DOM)}
	if lp.parsed != nil {
		p.lazy = newLazyTracker(lp.parsed.Doc, lp.deferred, lp.fetchDeferred)
		lp.jobsAtLoad = lp.parsed.Session.DirtyJobs()
	}
	if lp.clicks == nil {
		lp.clicks = buildLinkClicks(lp.doc, nil)
	}
	lp.prepared = p
}
