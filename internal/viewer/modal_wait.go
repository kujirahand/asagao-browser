//go:build browser

package viewer

import (
	"image"
	"time"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// eventWindow is the part of app.Window the frame host uses.
type eventWindow interface {
	Event() event.Event
	Invalidate()
}

// frameHost owns the window's event loop and the frame being built. The
// UI goroutine often waits for a page's script (a click dispatch, a
// relayout), and that script may open a dialog only the UI goroutine can
// answer. wait then runs a small event loop of its own, inside the frame
// being built, that shows the dialog until the script is done (Issue
// #1004).
type frameHost struct {
	w      eventWindow
	shaper *text.Shaper

	// cur is the latest frame event; open is set until it is answered.
	cur  app.FrameEvent
	open bool

	// The frames alternate between two buffers, so the last one shown
	// stays intact as the dialog's backdrop while the next is built.
	bufs     [2]op.Ops
	buf      int
	rec      op.MacroOp
	last     op.CallOp
	hasLast  bool
	modalOps op.Ops

	// フルスクリーン時に上端のセーフエリア（ノッチ帯）を避けるための値。
	nativeView app.ViewEvent
	topInsetDp float32

	closed   bool // the window is gone; no more events or frames
	closeErr error
}

// uiHost is the running window's frame host (nil in tests).
var uiHost *frameHost

// bindHostWait lets this goroutine answer the dialogs of sess while it
// waits for it.
func (st *browserState) bindHostWait(sess *scripting.Session) {
	h := uiHost
	if h == nil {
		return
	}
	st.dialogMu.Lock()
	if st.dialogArrived == nil {
		st.dialogArrived = make(chan struct{}, 1)
	}
	arrived := st.dialogArrived
	st.dialogMu.Unlock()
	sess.SetHostWait(func(done <-chan struct{}) { h.wait(st, arrived, done) })
}

// next returns the next window event, after recording what the host keeps
// from it.
func (h *frameHost) next() event.Event {
	ev := h.w.Event()
	switch e := ev.(type) {
	case app.DestroyEvent:
		h.closed, h.closeErr, h.open = true, e.Err, false
	case app.ViewEvent:
		h.nativeView = e
	case app.ConfigEvent:
		h.topInsetDp = 0
		if e.Config.Mode == app.Fullscreen {
			h.topInsetDp = topSafeInsetDp(h.nativeView)
		}
	case app.FrameEvent:
		h.cur, h.open = e, true
	}
	return ev
}

// context resets ops and returns the context for drawing the current
// frame event into it.
func (h *frameHost) context(ops *op.Ops) layout.Context {
	e := h.cur
	// ノッチ付きの Mac のフルスクリーンでは画面上端がノッチ帯に
	// 隠れるので、その分だけ全体を下へずらして描く (Issue #316)。
	insetPx := safeTopInsetPx(h.topInsetDp, e.Metric.PxPerDp, e.Size.Y)
	e.Size.Y -= insetPx
	gtx := app.NewContext(ops, e)
	if insetPx > 0 {
		op.Offset(image.Pt(0, insetPx)).Add(ops)
	}
	return gtx
}

// begin starts building the frame for the current frame event.
func (h *frameHost) begin() layout.Context {
	ops := &h.bufs[h.buf]
	gtx := h.context(ops)
	h.rec = op.Record(ops)
	return gtx
}

// finish shows the frame begin started. If wait already answered its
// event with a dialog, a new frame is requested instead.
func (h *frameHost) finish() {
	ops := &h.bufs[h.buf]
	h.last, h.hasLast = h.rec.Stop(), true
	h.buf = 1 - h.buf
	if !h.open {
		if !h.closed {
			h.w.Invalidate()
		}
		return
	}
	h.last.Add(ops)
	h.open = false
	h.cur.Frame(ops)
}

// wait blocks the UI goroutine until done is closed, showing the dialogs
// of st that come up meanwhile. arrived signals a new dialog.
func (h *frameHost) wait(st *browserState, arrived <-chan struct{}, done <-chan struct{}) {
	for {
		if h.closed {
			st.dismissDialogs()
			<-done
			return
		}
		if st.currentDialog() != nil {
			h.runModal(st, done)
			continue
		}
		select {
		case <-done:
			return
		case <-arrived:
		}
	}
}

// runModal handles window events until done is closed or the window is.
// Only the dialog takes input: the page's state belongs to the code that
// is waiting, and to the script.
func (h *frameHost) runModal(st *browserState, done <-chan struct{}) {
	go func() {
		<-done
		h.w.Invalidate()
	}()
	for !h.closed {
		select {
		case <-done:
			return // an unanswered frame event is left to finish
		default:
		}
		if h.open {
			h.drawModal(st)
			continue
		}
		h.next()
	}
}

func (h *frameHost) drawModal(st *browserState) {
	gtx := h.context(&h.modalOps)
	if h.hasLast {
		h.last.Add(gtx.Ops)
	}
	// An Invalidate that arrives while events are being delivered is
	// lost; keep frames coming so neither a dialog nor done is missed.
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(50 * time.Millisecond)})
	st.layoutDialog(gtx, h.shaper)
	h.open = false
	h.cur.Frame(gtx.Ops)
}
