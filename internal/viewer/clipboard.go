//go:build browser

package viewer

import (
	"errors"
	"image"
	"image/color"
	"io"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/asagao-browser/internal/scripting"
)

const (
	clipboardMIME          = "application/text" // Gio's platform clipboard text type
	clipboardPromptTimeout = 20 * time.Second
	clipboardReadTimeout   = 5 * time.Second
)

var errClipboardCanceled = errors.New("Clipboard request canceled")

// pageClipboard is owned by the UI loop. Only the buffered queue is
// shared with the script session, and a new document gets a new queue.
type pageClipboard struct {
	queue chan scripting.ClipboardRequest
	read  *clipboardRead
	// Keep an abandoned native read registered until Gio returns its data.
	// Gio fans the next OS response out to all registered readers, so do
	// not let a later page receive a response requested by an older one.
	inFlight *clipboardRead
}

type clipboardRead struct {
	req         scripting.ClipboardRequest
	expires     time.Time
	approved    bool
	allow, deny gesture.Click
	block       int
}

func (c *pageClipboard) bind(s *scripting.Session) {
	q := make(chan scripting.ClipboardRequest, 1)
	c.queue = q
	s.SetClipboard(func(req scripting.ClipboardRequest) bool {
		select {
		case q <- req:
			return true
		default:
			return false
		}
	})
}

func (c *pageClipboard) resetPage() {
	c.cancelRead()
	// A request accepted into the queue but not yet polled must still
	// be completed, or its promise never settles.
	if c.queue != nil {
		select {
		case req := <-c.queue:
			req.Complete("", errClipboardCanceled)
		default:
		}
	}
	c.queue = nil
}

func (c *pageClipboard) cancelRead() {
	if r := c.read; r != nil {
		c.read = nil
		complete := r.req.Complete
		r.req = scripting.ClipboardRequest{}
		complete("", errClipboardCanceled)
	}
}

func (c *pageClipboard) poll(gtx layout.Context, loading bool) {
	now := gtx.Now
	if r := c.read; r != nil && (loading || !now.Before(r.expires)) {
		c.cancelRead()
	}
	if r := c.inFlight; r != nil && c.read == nil && !now.Before(r.expires.Add(clipboardPromptTimeout)) {
		// The native read was abandoned (timeout or navigation) and
		// the platform never answered within a generous grace period.
		// Stop waiting for it so later pages can read again; a
		// response arriving after this is no longer polled for.
		c.inFlight = nil
	}
	if r := c.inFlight; r != nil {
		for {
			e, ok := gtx.Event(transfer.TargetFilter{Target: r, Type: clipboardMIME})
			if !ok {
				break
			}
			if data, ok := e.(transfer.DataEvent); ok && data.Type == clipboardMIME {
				c.inFlight = nil
				if c.read == r {
					c.read = nil
					reader := data.Open()
					b, err := io.ReadAll(io.LimitReader(reader, scripting.ClipboardTextLimit+1))
					reader.Close()
					r.req.Complete(strings.ToValidUTF8(string(b), "\ufffd"), err)
				}
				break
			}
		}
	}
	if r := c.read; r != nil && !r.approved {
		for {
			if _, ok := gtx.Event(pointer.Filter{Target: &r.block, Kinds: pointer.Press | pointer.Release}); !ok {
				break
			}
		}
		// New request objects have new gesture tags: a click from an
		// older prompt (or a page click) cannot approve this request.
		if clipboardClicked(gtx, &r.deny) {
			c.cancelRead()
		} else if clipboardClicked(gtx, &r.allow) {
			r.approved = true
			r.expires = now.Add(clipboardReadTimeout)
			c.inFlight = r
			gtx.Execute(clipboard.ReadCmd{Tag: r})
		}
	}

	select {
	case req := <-c.queue:
		switch {
		case loading || c.read != nil || (req.Read && c.inFlight != nil):
			req.Complete("", errClipboardCanceled)
		case req.Read:
			c.read = &clipboardRead{req: req, expires: now.Add(clipboardPromptTimeout)}
		default:
			gtx.Execute(clipboard.WriteCmd{Type: clipboardMIME, Data: io.NopCloser(strings.NewReader(req.Text))})
			req.Complete("", nil)
		}
	default:
	}
	if c.read != nil {
		gtx.Execute(op.InvalidateCmd{At: c.read.expires})
	}
}

func clipboardClicked(gtx layout.Context, click *gesture.Click) bool {
	for {
		e, ok := click.Update(gtx.Source)
		if !ok {
			return false
		}
		if e.Kind == gesture.KindClick {
			return true
		}
	}
}

// layout overlays only the browser's own toolbar, not the webpage. Native
// clipboard data is not requested until the user presses the Allow button.
func (c *pageClipboard) layout(gtx layout.Context, size image.Point, sh *text.Shaper, origin string) {
	if c.inFlight != nil {
		// Register only for the OS response, without a drop/pointer region.
		cs := clip.Rect(image.Rectangle{}).Push(gtx.Ops)
		event.Op(gtx.Ops, c.inFlight)
		cs.Pop()
	}
	r := c.read
	if r == nil || r.approved {
		return
	}
	h := min(size.Y, gtx.Dp(unit.Dp(toolbarHeight)))
	btn := min(size.X/3, gtx.Dp(unit.Dp(78)))
	if h <= 0 || btn <= 0 {
		return
	}
	bar := clip.Rect(image.Rect(0, 0, size.X, h)).Push(gtx.Ops)
	event.Op(gtx.Ops, &r.block)
	paint.Fill(gtx.Ops, color.NRGBA{R: 0xff, G: 0xee, B: 0xb5, A: 0xff})
	bar.Pop()
	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	draw := func(box image.Rectangle, label string, click *gesture.Click) {
		cs := clip.Rect(box).Push(gtx.Ops)
		defer cs.Pop()
		if click != nil {
			paint.FillShape(gtx.Ops, barField, clip.Rect(box.Inset(2)).Op())
			click.Add(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
		}
		o := op.Offset(box.Min).Push(gtx.Ops)
		defer o.Pop()
		g := gtx
		g.Constraints = layout.Exact(box.Size())
		layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
			return widget.Label{MaxLines: 2}.Layout(g, sh, font.Font{}, unit.Sp(13), label, black)
		})
	}
	draw(image.Rect(0, 0, size.X-2*btn, h), uiText.ClipboardRead+"\n"+origin, nil)
	draw(image.Rect(size.X-2*btn, 0, size.X-btn, h), uiText.ClipboardDeny, &r.deny)
	draw(image.Rect(size.X-btn, 0, size.X, h), uiText.ClipboardAllow, &r.allow)
}

func (lp *loadedPage) clipboardOrigin() string {
	if lp.base != nil {
		return lp.base.Scheme + "://" + lp.base.Host
	}
	return uiText.ClipboardLocal
}
