//go:build browser

package viewer

import (
	"net/url"
	"sync"

	"gioui.org/layout"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/nav"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// Progressive rendering (Issue #989): while a web page is still being
// downloaded or its scripts run, the tab shows previews of it, laid out
// without scripts from what has arrived. The finished page, loaded as
// before, then takes the preview's place.

// previewSink carries the previews of one navigation from the load to
// the frame loop. Only the latest preview is kept, and none is accepted
// once the load has delivered its result or the tab is closed. A nil
// sink accepts nothing.
type previewSink struct {
	mu       sync.Mutex
	finished bool
	page     *loadedPage
}

func (s *previewSink) isFinished() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finished
}

// offer stores lp for the frame loop, or discards it when it is late.
func (s *previewSink) offer(lp loadedPage) {
	s.mu.Lock()
	drop := &lp
	if !s.finished {
		drop, s.page = s.page, &lp
	}
	s.mu.Unlock()
	if drop != nil {
		discardLoad(*drop)
	}
	invalidateWindow()
}

// take removes and returns the waiting preview, or nil.
func (s *previewSink) take() *loadedPage {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lp := s.page
	s.page = nil
	return lp
}

// finish ends the previews of the navigation.
func (s *previewSink) finish() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.finished = true
	s.mu.Unlock()
	if lp := s.take(); lp != nil {
		discardLoad(*lp)
	}
}

// onPartial returns the netload callback that lays previews out and
// offers them to the sink.
func (s *previewSink) onPartial(frag string, goIndex int, replace bool) func(netload.Partial) {
	return func(p netload.Partial) {
		if s.isFinished() {
			return
		}
		lp, err := loadPreview(p, frag, goIndex)
		if err != nil {
			// The page itself is still loading and reports its own errors.
			return
		}
		lp.replace = replace
		s.offer(lp)
	}
}

// loadPreview lays out a partially loaded page without running scripts.
func loadPreview(p netload.Partial, frag string, goIndex int) (loadedPage, error) {
	lp := loadedPage{
		preview: true, loc: p.Base.String(), base: p.Base, docBase: p.DocBase,
		source: p.Source, hasSource: p.Source != "", localPath: p.Path,
		frag: frag, goIndex: goIndex, consoleLogs: new(consoleLog),
	}
	u := *p.Base
	u.Fragment, u.RawFragment = frag, ""
	parsed, err := giobackend.ParseFileAtJS(p.Path, &u, false)
	if err != nil {
		return loadedPage{}, err
	}
	if scripting.New().Enabled() {
		// The finished page hides <noscript>; so must its preview.
		parsed.HideNoscript()
	}
	var doc *giobackend.Document
	parsed.Session.Sync(func() {
		doc, err = renderer.LayoutRecordingBoxes(parsed)
		lp.anchors = newAnchorIndex(parsed.Doc)
	})
	if err != nil {
		parsed.Session.Close()
		return loadedPage{}, err
	}
	lp.parsed, lp.doc = parsed, doc
	lp.jobsAtLoad = parsed.Session.DirtyJobs()
	lp.clicks = buildLinkClicks(doc, nil)
	return lp, nil
}

// pollPreview shows the preview that arrived, if any, and reports
// whether it did.
func (st *browserState) pollPreview() bool {
	if !st.loading {
		return false
	}
	lp := st.previews.take()
	if lp == nil {
		return false
	}
	st.loadErr = nil
	st.show(*lp)
	return true
}

// pointerHeld reports whether a press or a drag selection is in
// progress. Replacing the page then would lose the click or selection,
// so previews and finished pages alike wait for the release.
func (st *browserState) pointerHeld() bool {
	return st.press != nil || st.selection.held
}

// takeDeferredSwap reports, once, that the pointer a page was waiting
// for has been released, so another frame is needed to show it.
func (st *browserState) takeDeferredSwap() bool {
	if !st.swapDeferred || st.pointerHeld() {
		return false
	}
	st.swapDeferred = false
	return true
}

// show applies a loaded page or a preview and places the scroll
// position: at the top (or the fragment) for a new page, at the content
// the user was reading when the page takes over from its own preview.
func (st *browserState) show(lp loadedPage) {
	sameLoad := st.page.preview
	old := anchoredPage{st.elemBoxes, st.page.anchors}
	st.apply(lp)
	if sameLoad {
		// The user has scrolled the preview: leave the page there.
		moved := st.scroll.Position.First != st.fragPos.First || st.scroll.Position.Offset != st.fragPos.Offset
		if lp.frag == "" || moved {
			st.keepReadingPosition(old)
			return
		}
	} else {
		st.scroll.Position = layout.Position{}
		st.fragPos = layout.Position{}
		st.sb.resetDrag()
	}
	st.pending = nil
	id := lp.frag
	if id == "" {
		return
	}
	if u, err := url.PathUnescape(id); err == nil {
		id = u
	}
	if t, ok := lp.doc.Targets[id]; ok {
		st.pending = &t
		st.fragJump = true
	}
}

// noteFragJump records where the jump to the page's fragment ended up
// after the list clamped it, so show can tell whether the user has
// scrolled since.
func (st *browserState) noteFragJump() {
	if st.fragJump && st.pending == nil {
		st.fragJump = false
		st.fragPos = st.scroll.Position
	}
}

// commitHistory records the page in the tab's history. A page that takes
// over from its own preview updates the entry the preview committed.
func (st *browserState) commitHistory(lp loadedPage, title string, fromPreview bool) {
	e := nav.Entry{URL: lp.loc, Title: title, Frag: lp.frag, Doc: st.curDoc}
	switch {
	case lp.goIndex >= 0 && !lp.replace:
		if !fromPreview {
			st.hist.Commit(e, lp.goIndex)
		}
		st.hist.Retag(lp.goIndex, st.curDoc)
	case lp.replace || fromPreview:
		st.hist.CommitReplace(e)
	default:
		st.hist.Commit(e, -1)
	}
}

// endPreview turns a preview whose load failed into an ordinary page: it
// stays on screen, and the next navigation must not take it for its own.
func (st *browserState) endPreview() {
	if st.page.preview {
		st.page.preview = false
		st.rebuild()
	}
}
