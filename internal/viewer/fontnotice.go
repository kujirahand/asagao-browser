//go:build browser

package viewer

import (
	"image"
	"image/color"
	"sync/atomic"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

// fontNoticeState is the progress of the fallback-font download (Issue #796).
type fontNoticeState int32

const (
	fontNoticeNone fontNoticeState = iota
	fontNoticeDownloading
	fontNoticeDownloaded
	fontNoticeFailed
)

// fontNotice is shared between the download goroutine and the UI loop.
var fontNotice atomic.Int32

func setFontNotice(s fontNoticeState) { fontNotice.Store(int32(s)) }

func fontNoticeCurrent() fontNoticeState { return fontNoticeState(fontNotice.Load()) }

// fontNoticeText returns the message for s, or "" when nothing is shown.
func fontNoticeText(s fontNoticeState, ui uiStrings) string {
	switch s {
	case fontNoticeDownloading:
		return ui.FontDownloading
	case fontNoticeDownloaded:
		return ui.FontDownloaded
	case fontNoticeFailed:
		return ui.FontDownloadFailed
	}
	return ""
}

// fontNoticeBarHeight is the height in pixels of the notice bar for the
// current state, or 0 when no notice is shown. The frame loop adds it to
// the chrome height so the bar gets a strip of its own below the toolbar
// instead of covering the tab bar or the page.
func fontNoticeBarHeight(gtx layout.Context) int {
	if fontNoticeText(fontNoticeCurrent(), uiText) == "" {
		return 0
	}
	return gtx.Dp(unit.Dp(toolbarHeight))
}

// layoutFontNoticeAt draws the notice bar in the strip
// [top, top+height) across the window width and reports whether it drew.
// The caller reserves the strip (see fontNoticeBarHeight), so the bar
// covers nothing interactive.
func layoutFontNoticeAt(gtx layout.Context, sh *text.Shaper, width, top, height int) bool {
	msg := fontNoticeText(fontNoticeCurrent(), uiText)
	if msg == "" || height <= 0 || width <= 0 {
		return false
	}
	off := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	bar := clip.Rect(image.Rect(0, 0, width, height)).Push(gtx.Ops)
	paint.Fill(gtx.Ops, color.NRGBA{R: 0xff, G: 0xee, B: 0xb5, A: 0xff})
	bar.Pop()
	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	g := gtx
	g.Constraints = layout.Exact(image.Pt(width, height))
	layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
		return widget.Label{MaxLines: 2}.Layout(g, sh, font.Font{}, unit.Sp(13), msg, black)
	})
	off.Pop()
	return true
}
