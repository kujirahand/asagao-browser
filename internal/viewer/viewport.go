//go:build browser

package viewer

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// relayoutDelay is how long the window size must stay unchanged before
// the page is laid out again for it, so a drag-resize does not lay the
// page out on every frame (Issue #347).
const relayoutDelay = 150 * time.Millisecond

// viewportFor converts the page area in pixels to a viewport in CSS
// pixels (one CSS px per dp).
func viewportFor(winW, viewH int, pxPerDp float32) giobackend.Viewport {
	if winW <= 0 || viewH <= 0 || pxPerDp <= 0 {
		return giobackend.Viewport{}
	}
	return giobackend.Viewport{
		Width:  float64(float32(winW) / pxPerDp),
		Height: float64(float32(viewH) / pxPerDp),
	}
}

// viewportTracker debounces window size changes before a relayout.
type viewportTracker struct {
	want  giobackend.Viewport
	since time.Time
}

// due reports whether the page laid out for cur should now be laid out
// again for vp. It returns the time to check again when a change is
// still settling (zero when nothing is pending). A page still at the
// A4 fallback (cur zero) is laid out for the window at once.
func (t *viewportTracker) due(cur, vp giobackend.Viewport, now time.Time) (bool, time.Time) {
	if vp.Width <= 0 || cur == vp {
		t.want = cur
		return false, time.Time{}
	}
	if t.want != vp {
		t.want, t.since = vp, now
	}
	if cur.Width <= 0 {
		return true, time.Time{}
	}
	at := t.since.Add(relayoutDelay)
	if !now.Before(at) {
		return true, time.Time{}
	}
	return false, at
}

// syncViewport lays the current page out again when the window size
// changed and has settled. It keeps the scroll position as the same
// fraction of the page height and reports whether it relaid the page.
func (st *browserState) syncViewport(gtx layout.Context, vp giobackend.Viewport, pos *layout.Position) bool {
	giobackend.SetDefaultViewport(vp)
	p := st.page.parsed
	if p == nil || st.page.doc == nil {
		return false
	}
	// Compare and apply the document's effective viewport (meta viewport
	// width, Issue #791), not the bare window size.
	eff := p.EffectiveViewport(vp)
	ok, at := st.viewport.due(p.Viewport(), eff, gtx.Now)
	if !at.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: at})
	}
	// Defer while a press or selection drag is in flight, as updatePage does.
	if !ok || st.press != nil || st.selection.held {
		return false
	}
	oldH := pageHeight(st.page.doc, pos.First)
	p.SetViewport(eff)
	st.relayout()
	if newH := pageHeight(st.page.doc, pos.First); oldH > 0 && newH > 0 {
		pos.Offset = int(float64(pos.Offset) * newH / oldH)
	}
	return true
}

func pageHeight(doc *giobackend.Document, i int) float64 {
	if doc == nil || i < 0 || i >= len(doc.Pages) || doc.Pages[i].Width <= 0 {
		return 0
	}
	// Height relative to width: the on-screen height at a fixed window width.
	return doc.Pages[i].Height / doc.Pages[i].Width
}
