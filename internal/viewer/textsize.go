//go:build browser

package viewer

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/asagao-browser/internal/css"
)

// Text size panel (Issue #997): two sliders, for the font size and the
// line spacing, opened from the popup menu. The page behind it stays
// visible and follows the sliders. The setting applies to every tab and
// lasts until the browser closes.

// The range of both settings, in percent of what the page asks for. The
// original size sits in the middle of the slider, so each half has its
// own scale.
const (
	textSizeMin  = 50
	textSizeMax  = 200
	textSizeStep = 10
)

// textSizeAt returns the percentage at slider position pos (0 is the left
// end), rounded to a step. The large end is on the left, where the [+]
// button is.
func textSizeAt(pos float32) int {
	p := min(max(float64(pos), 0), 1)
	v := 100 + (0.5-p)*2*(textSizeMax-100)
	if p > 0.5 {
		v = 100 - (p-0.5)*2*(100-textSizeMin)
	}
	return int(math.Round(v/textSizeStep)) * textSizeStep
}

// textSizePos is the slider position of a percentage.
func textSizePos(percent int) float32 {
	if percent >= 100 {
		return 0.5 - float32(percent-100)/(textSizeMax-100)/2
	}
	return 0.5 + float32(100-percent)/(100-textSizeMin)/2
}

// sizeSlider is one row of the panel.
type sizeSlider struct {
	percent            int
	slider             widget.Float
	plus, minus, reset gesture.Click
}

func (s *sizeSlider) set(percent int) {
	s.percent = min(max(percent, textSizeMin), textSizeMax)
}

func (s *sizeSlider) poll(gtx layout.Context) {
	if s.slider.Update(gtx) {
		s.set(textSizeAt(s.slider.Value))
	}
	for range clicks(gtx, &s.plus) {
		s.set(s.percent + textSizeStep)
	}
	for range clicks(gtx, &s.minus) {
		s.set(s.percent - textSizeStep)
	}
	for range clicks(gtx, &s.reset) {
		s.set(100)
	}
}

// clicks consumes c's events and returns how many clicks they held.
func clicks(gtx layout.Context, c *gesture.Click) int {
	n := 0
	for {
		ev, ok := c.Update(gtx.Source)
		if !ok {
			return n
		}
		if ev.Kind == gesture.KindClick {
			n++
		}
	}
}

// textSizePanel is the panel and the setting it edits.
type textSizePanel struct {
	open       bool
	text, line sizeSlider
	closeBtn   gesture.Click
	dismiss    gesture.Click // the window outside the panel
	blocker    gesture.Click // the panel itself
}

func newTextSizePanel() *textSizePanel {
	p := &textSizePanel{}
	p.text.set(100)
	p.line.set(100)
	return p
}

// zoom returns the setting as factors for the layout.
func (p *textSizePanel) zoom() css.TextZoom {
	return css.TextZoom{Text: float64(p.text.percent) / 100, Line: float64(p.line.percent) / 100}
}

func (p *textSizePanel) poll(gtx layout.Context) {
	if !p.open {
		return
	}
	p.text.poll(gtx)
	p.line.poll(gtx)
	clicks(gtx, &p.blocker)
	if clicks(gtx, &p.closeBtn)+clicks(gtx, &p.dismiss) > 0 {
		p.open = false
	}
}

// layout draws the panel below the toolbar (top, in px), at the right
// where the menu that opens it is.
func (p *textSizePanel) layout(gtx layout.Context, sh *text.Shaper, top int) {
	if !p.open {
		return
	}
	win := gtx.Constraints.Max
	cs := clip.Rect{Max: win}.Push(gtx.Ops)
	p.dismiss.Add(gtx.Ops)
	cs.Pop()

	dp := func(v float32) int { return gtx.Dp(unit.Dp(v)) }
	margin, pad, gap := dp(6), dp(14), dp(8)
	labelH, rowH := dp(22), dp(32)
	w := max(min(dp(400), win.X-2*margin), 1)
	h := 2*pad + 2*(labelH+rowH+gap) + rowH
	panel := image.Rect(win.X-margin-w, top+margin, win.X-margin, top+margin+h)
	radius := dp(8)
	fillDialogRoundedRect(gtx, panel, radius, dropBorder)
	fillDialogRoundedRect(gtx, panel.Inset(1), radius, dropBG)
	cs = clip.Rect(panel).Push(gtx.Ops)
	p.blocker.Add(gtx.Ops)
	cs.Pop()

	body := panel.Inset(pad)
	y := body.Min.Y
	row := func(s *sizeSlider, name string) {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(body.Dx(), labelH)}
		off := op.Offset(image.Pt(body.Min.X, y)).Push(gtx.Ops)
		widget.Label{MaxLines: 1}.Layout(g, sh, font.Font{}, unit.Sp(14), fmt.Sprintf("%s  %d%%", name, s.percent), colorMaterial(gtx.Ops, ctxTextCol))
		off.Pop()
		y += labelH
		s.layout(gtx, sh, image.Rect(body.Min.X, y, body.Max.X, y+rowH))
		y += rowH + gap
	}
	row(&p.text, uiText.TextSize)
	row(&p.line, uiText.LineSpacing)
	layoutDialogButton(gtx, sh, image.Rect(body.Max.X-dp(96), y, body.Max.X, y+rowH), uiText.Close, &p.closeBtn, true)
}

// layout draws one row: [+] slider [-] [original size].
func (s *sizeSlider) layout(gtx layout.Context, sh *text.Shaper, r image.Rectangle) {
	dp := func(v float32) int { return gtx.Dp(unit.Dp(v)) }
	btn, gap, resetW := dp(32), dp(14), dp(96)
	layoutDialogButton(gtx, sh, image.Rect(r.Min.X, r.Min.Y, r.Min.X+btn, r.Max.Y), "+", &s.plus, false)
	reset := image.Rect(r.Max.X-resetW, r.Min.Y, r.Max.X, r.Max.Y)
	layoutDialogButton(gtx, sh, reset, uiText.OriginalSize, &s.reset, false)
	minus := image.Rect(reset.Min.X-dp(8)-btn, r.Min.Y, reset.Min.X-dp(8), r.Max.Y)
	layoutDialogButton(gtx, sh, minus, "-", &s.minus, false)

	track := image.Rect(r.Min.X+btn+gap, r.Min.Y, minus.Min.X-gap, r.Max.Y)
	if track.Dx() <= 0 {
		return
	}
	midY := (track.Min.Y + track.Max.Y) / 2
	midX := (track.Min.X + track.Max.X) / 2
	line := color.NRGBA{R: 148, G: 163, B: 184, A: 255}
	paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(track.Min.X, midY-dp(1), track.Max.X, midY+dp(1))).Op())
	paint.FillShape(gtx.Ops, line, clip.Rect(image.Rect(midX-dp(1), midY-dp(8), midX+dp(1), midY+dp(8))).Op())
	x := track.Min.X + round(float64(textSizePos(s.percent))*float64(track.Dx()))
	knob := dp(8)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 37, G: 99, B: 235, A: 255}, clip.Ellipse(image.Rect(x-knob, midY-knob, x+knob, midY+knob)).Op(gtx.Ops))

	g := gtx
	g.Constraints = layout.Exact(track.Size())
	off := op.Offset(track.Min).Push(gtx.Ops)
	s.slider.Layout(g, layout.Horizontal, unit.Dp(8))
	off.Pop()
}
