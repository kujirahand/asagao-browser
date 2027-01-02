//go:build browser

package viewer

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

type dialogAnswer struct {
	text string
	ok   bool
}

// dialogState は表示中の JavaScript ダイアログを表す。
type dialogState struct {
	req  scripting.DialogRequest
	resp chan dialogAnswer

	ed widget.Editor

	okClick     *gesture.Click
	cancelClick *gesture.Click
	blocker     gesture.Click
	focused     bool
	answered    bool
}

func (st *browserState) showDialog(req scripting.DialogRequest, gen uint64) (string, bool) {
	// 世代の確認から登録までを dialogMu の中で行い、dismissDialogs の
	// 後に古いページのダイアログが残らないようにする。
	// navGen は scriptNavMu が守る (beginNavGeneration 参照)。
	st.dialogMu.Lock()
	st.scriptNavMu.Lock()
	curGen := st.navGen
	st.scriptNavMu.Unlock()
	if gen != curGen {
		st.dialogMu.Unlock()
		if req.Kind == scripting.DialogAlert {
			return "", true
		}
		return "", false
	}

	// 通常は同時に複数表示されないが、古い要求はキャンセルする。
	if old := st.dialog; old != nil && !old.answered {
		old.answered = true
		st.dialog = nil
		old.resp <- dialogAnswer{}
	}

	d := &dialogState{
		req:         req,
		resp:        make(chan dialogAnswer, 1),
		okClick:     new(gesture.Click),
		cancelClick: new(gesture.Click),
	}
	if req.Kind == scripting.DialogPrompt {
		d.ed.SingleLine = true
		d.ed.Submit = true
		d.ed.SetText(req.Default)
	}
	st.dialog = d
	select {
	case st.dialogArrived <- struct{}{}:
	default: // 通知済みか、UI がセッションを待つ窓口を持たない（テスト）
	}
	st.dialogMu.Unlock()

	if winRef != nil {
		winRef.Invalidate()
	}

	ans := <-d.resp
	return ans.text, ans.ok
}

// currentDialog は表示待ちのダイアログを返す。
func (st *browserState) currentDialog() *dialogState {
	st.dialogMu.Lock()
	defer st.dialogMu.Unlock()
	return st.dialog
}

// answerDialog は一度だけ応答し、表示中のダイアログを閉じる。
func (st *browserState) answerDialog(d *dialogState, value string, ok bool) {
	st.dialogMu.Lock()
	defer st.dialogMu.Unlock()

	if d == nil || d.answered {
		return
	}
	d.answered = true
	st.dialogAnswered = true
	if st.dialog == d {
		st.dialog = nil
	}
	d.resp <- dialogAnswer{text: value, ok: ok}
}

func (st *browserState) cancelDialog() {
	d := st.currentDialog()
	if d != nil {
		st.answerDialog(d, "", false)
	}
}

// dismissDialogs はページを離れるときに呼ぶ。表示中のダイアログを
// 取り消し、以後このページが求めるダイアログも表示せずに既定応答を返す。
// 新しいページの世代を返す。
func (st *browserState) dismissDialogs() uint64 {
	gen := st.beginNavGeneration()
	st.cancelDialog()
	return gen
}

func (st *browserState) dialogEscape() bool {
	d := st.currentDialog()
	if d == nil {
		return false
	}
	// alert にキャンセルは無いので、Escape も確認として扱う。
	st.answerDialog(d, "", d.req.Kind == scripting.DialogAlert)
	return true
}

// consumeDialogAnswered は、応答済みフラグを読んで下ろす。
func (st *browserState) consumeDialogAnswered() bool {
	st.dialogMu.Lock()
	defer st.dialogMu.Unlock()
	b := st.dialogAnswered
	st.dialogAnswered = false
	return b
}

// layoutDialog はモーダルダイアログを描画し、入力を処理する。
func (st *browserState) layoutDialog(gtx layout.Context, sh *text.Shaper) {
	d := st.currentDialog()
	if d == nil {
		// 応答した直後のフレームでは、スクリプトが続けて次の
		// ダイアログを登録している可能性がある。showDialog の
		// Invalidate がフレーム処理中に届くと失われることがある
		// ため、少し後のフレームを予約して取りこぼしを防ぐ。
		if st.consumeDialogAnswered() {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(50 * time.Millisecond)})
		}
		return
	}
	// ダイアログ表示中も定期的にフレームを予約し、登録直後の
	// Invalidate が失われても必ず描画されるようにする。
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})

	for {
		ev, ok := d.okClick.Update(gtx.Source)
		if !ok {
			break
		}
		if ev.Kind == gesture.KindClick {
			value := ""
			if d.req.Kind == scripting.DialogPrompt {
				value = d.ed.Text()
			}
			st.answerDialog(d, value, true)
			return
		}
	}
	for {
		ev, ok := d.cancelClick.Update(gtx.Source)
		if !ok {
			break
		}
		if ev.Kind == gesture.KindClick {
			st.answerDialog(d, "", false)
			return
		}
	}

	if d.req.Kind == scripting.DialogPrompt {
		for {
			ev, ok := d.ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				st.answerDialog(d, d.ed.Text(), true)
				return
			}
		}
	}

	// Escape はフォーカスの位置によらずダイアログを閉じる。
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if kev, ok := ev.(key.Event); ok && kev.State == key.Press {
			st.dialogEscape()
			return
		}
	}

	if d.req.Kind != scripting.DialogPrompt {
		// フォーカスを受け取れるタグとして登録する。これがないと
		// Gio は下の FocusCmd を無視し、Return が届かない。
		for {
			if _, ok := gtx.Event(key.FocusFilter{Target: d}); !ok {
				break
			}
		}
	}
	if !d.focused {
		d.focused = true
		if d.req.Kind == scripting.DialogPrompt {
			gtx.Execute(key.FocusCmd{Tag: &d.ed})
		} else {
			gtx.Execute(key.FocusCmd{Tag: d})
		}
	}
	if d.req.Kind != scripting.DialogPrompt {
		event.Op(gtx.Ops, d)
		for {
			ev, ok := gtx.Event(key.Filter{Focus: d, Name: key.NameReturn})
			if !ok {
				break
			}
			if kev, ok := ev.(key.Event); ok && kev.State == key.Press {
				st.answerDialog(d, "", true)
				return
			}
		}
	}

	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{R: 15, G: 23, B: 42, A: 0x66}, clip.Rect{Max: win}.Op())

	block := clip.Rect{Max: win}.Push(gtx.Ops)
	d.blocker.Add(gtx.Ops)
	pointer.CursorDefault.Add(gtx.Ops)
	block.Pop()
	for {
		if _, ok := d.blocker.Update(gtx.Source); !ok {
			break
		}
	}

	margin := gtx.Dp(unit.Dp(16))
	panelW := max(1, min(gtx.Dp(unit.Dp(420)), win.X-2*margin))
	pad := min(gtx.Dp(unit.Dp(20)), (panelW-1)/4)
	innerW := panelW - 2*pad

	lines := 1 + strings.Count(d.req.Message, "\n")
	lines += len([]rune(d.req.Message)) / 48
	if lines > 6 {
		lines = 6
	}
	msgH := lines * gtx.Dp(unit.Dp(20))
	buttonH := gtx.Dp(unit.Dp(36))
	buttonGap := gtx.Dp(unit.Dp(16))
	editorGap := gtx.Dp(unit.Dp(10))
	editorH := gtx.Dp(unit.Dp(34))

	panelH := pad + msgH + buttonGap + buttonH + pad
	if d.req.Kind == scripting.DialogPrompt {
		panelH += editorGap + editorH
	}
	if avail := win.Y - 2*margin; panelH > avail {
		// A window shorter than the panel would push the buttons
		// off-screen and leave the dialog undismissable. Shrink the
		// message area (the label clips to it) so the panel fits.
		msgH = max(gtx.Dp(unit.Dp(20)), msgH-(panelH-avail))
		panelH = pad + msgH + buttonGap + buttonH + pad
		if d.req.Kind == scripting.DialogPrompt {
			panelH += editorGap + editorH
		}
	}
	panelX := (win.X - panelW) / 2
	panelY := max(0, (win.Y-panelH)/2)
	panel := image.Rect(panelX, panelY, panelX+panelW, panelY+panelH)

	panelRadius := gtx.Dp(unit.Dp(14))
	shadow := panel.Add(image.Pt(0, gtx.Dp(unit.Dp(4))))
	fillDialogRoundedRect(gtx, shadow, panelRadius, color.NRGBA{A: 0x30})
	fillDialogRoundedRect(gtx, panel, panelRadius, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	messageColor := colorMaterial(gtx.Ops, color.NRGBA{R: 15, G: 23, B: 42, A: 255})
	msgPos := image.Pt(panel.Min.X+pad, panel.Min.Y+pad)
	msgStack := op.Offset(msgPos).Push(gtx.Ops)
	msgClip := clip.Rect{Max: image.Pt(innerW, msgH)}.Push(gtx.Ops)
	msgGtx := gtx
	msgGtx.Constraints = layout.Constraints{Max: image.Pt(innerW, msgH)}
	widget.Label{MaxLines: 6}.Layout(msgGtx, sh, font.Font{}, unit.Sp(14), d.req.Message, messageColor)
	msgClip.Pop()
	msgStack.Pop()

	nextY := msgPos.Y + msgH
	if d.req.Kind == scripting.DialogPrompt {
		nextY += editorGap
		editorRect := image.Rect(panel.Min.X+pad, nextY, panel.Max.X-pad, nextY+editorH)
		editorRadius := gtx.Dp(unit.Dp(7))
		fillDialogRoundedRect(gtx, editorRect, editorRadius, color.NRGBA{R: 148, G: 163, B: 184, A: 255})
		fillDialogRoundedRect(gtx, editorRect.Inset(1), editorRadius-1, color.NRGBA{R: 248, G: 250, B: 252, A: 255})

		textM, selectM := editorMaterials(gtx.Ops)
		inset := image.Pt(min(gtx.Dp(unit.Dp(8)), editorRect.Dx()/2), gtx.Dp(unit.Dp(6)))
		editorStack := op.Offset(editorRect.Min.Add(inset)).Push(gtx.Ops)
		editorGtx := gtx
		editorGtx.Constraints = layout.Exact(editorRect.Size().Sub(inset.Mul(2)))
		d.ed.Layout(editorGtx, sh, font.Font{}, unit.Sp(14), textM, selectM)
		editorStack.Pop()
	}

	buttonCount := 1
	if d.req.Kind != scripting.DialogAlert {
		buttonCount = 2
	}
	buttonGapX := min(gtx.Dp(unit.Dp(8)), innerW/4)
	buttonW := max(1, min(gtx.Dp(unit.Dp(96)), (innerW-(buttonCount-1)*buttonGapX)/buttonCount))
	buttonsW := buttonCount*buttonW + (buttonCount-1)*buttonGapX
	buttonY := panel.Max.Y - pad - buttonH
	buttonX := panel.Max.X - pad - buttonsW

	if d.req.Kind != scripting.DialogAlert {
		cancelRect := image.Rect(buttonX, buttonY, buttonX+buttonW, buttonY+buttonH)
		layoutDialogButton(gtx, sh, cancelRect, uiText.Cancel, d.cancelClick, false)
		buttonX += buttonW + buttonGapX
	}
	okRect := image.Rect(buttonX, buttonY, buttonX+buttonW, buttonY+buttonH)
	layoutDialogButton(gtx, sh, okRect, uiText.OK, d.okClick, true)
}

func fillDialogRoundedRect(gtx layout.Context, rect image.Rectangle, radius int, col color.NRGBA) {
	if rect.Empty() {
		return
	}
	radius = max(0, min(radius, rect.Dx()/2, rect.Dy()/2))
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(rect, radius).Op(gtx.Ops))
}

func layoutDialogButton(gtx layout.Context, sh *text.Shaper, rect image.Rectangle, label string, click *gesture.Click, primary bool) {
	bg := color.NRGBA{R: 241, G: 245, B: 249, A: 255}
	fg := color.NRGBA{R: 30, G: 41, B: 59, A: 255}
	weight := font.Medium
	if primary {
		bg = color.NRGBA{R: 37, G: 99, B: 235, A: 255}
		fg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		weight = font.SemiBold
	}
	switch {
	case click.Pressed():
		bg = darkenDialogButton(bg, 87)
	case click.Hovered():
		bg = darkenDialogButton(bg, 96)
	}
	fillDialogRoundedRect(gtx, rect, gtx.Dp(unit.Dp(8)), bg)
	stack := op.Offset(rect.Min).Push(gtx.Ops)
	hit := clip.Rect{Max: rect.Size()}.Push(gtx.Ops)
	click.Add(gtx.Ops)
	pointer.CursorPointer.Add(gtx.Ops)
	hit.Pop()

	gtx.Constraints = layout.Exact(rect.Size())
	labelMaterial := colorMaterial(gtx.Ops, fg)
	// Center the visible letters, accounting for the descent in the line box.
	layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return widget.Label{MaxLines: 1}.Layout(gtx, sh, font.Font{Weight: weight}, unit.Sp(14), label, labelMaterial)
		})
	})
	stack.Pop()
}

func darkenDialogButton(col color.NRGBA, percent int) color.NRGBA {
	col.R = uint8(int(col.R) * percent / 100)
	col.G = uint8(int(col.G) * percent / 100)
	col.B = uint8(int(col.B) * percent / 100)
	return col
}
