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
	// navGen は scriptNavMu が守る (beginNavGeneration 参照)。
	st.scriptNavMu.Lock()
	curGen := st.navGen
	st.scriptNavMu.Unlock()
	st.dialogMu.Lock()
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
		d.ed.SetText(req.Default)
	}
	st.dialog = d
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
		for {
			ev, ok := gtx.Event(key.Filter{Focus: d, Name: key.NameEscape})
			if !ok {
				break
			}
			if kev, ok := ev.(key.Event); ok && kev.State == key.Press {
				st.answerDialog(d, "", false)
				return
			}
		}
	}

	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, color.NRGBA{A: 0x66}, clip.Rect{Max: win}.Op())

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
	pad := gtx.Dp(unit.Dp(16))
	panelW := gtx.Dp(unit.Dp(420))
	if avail := win.X - 2*margin; panelW > avail {
		panelW = avail
	}
	if panelW < 1 {
		panelW = 1
	}
	innerW := panelW - 2*pad
	if innerW < 1 {
		innerW = 1
	}

	lines := 1 + strings.Count(d.req.Message, "\n")
	lines += len([]rune(d.req.Message)) / 48
	if lines > 6 {
		lines = 6
	}
	msgH := lines * gtx.Dp(unit.Dp(20))
	buttonH := gtx.Dp(unit.Dp(34))
	buttonGap := gtx.Dp(unit.Dp(16))
	editorGap := gtx.Dp(unit.Dp(10))
	editorH := gtx.Dp(unit.Dp(30))

	panelH := pad + msgH + buttonGap + buttonH + pad
	if d.req.Kind == scripting.DialogPrompt {
		panelH += editorGap + editorH
	}
	panelX := (win.X - panelW) / 2
	panelY := (win.Y - panelH) / 2
	panel := image.Rect(panelX, panelY, panelX+panelW, panelY+panelH)

	paint.FillShape(gtx.Ops, dropBorder, clip.Rect{Min: panel.Min, Max: panel.Max}.Op())
	inside := image.Rect(panel.Min.X+1, panel.Min.Y+1, panel.Max.X-1, panel.Max.Y-1)
	paint.FillShape(gtx.Ops, dropBG, clip.Rect{Min: inside.Min, Max: inside.Max}.Op())

	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	msgPos := image.Pt(panel.Min.X+pad, panel.Min.Y+pad)
	msgStack := op.Offset(msgPos).Push(gtx.Ops)
	msgClip := clip.Rect{Max: image.Pt(innerW, msgH)}.Push(gtx.Ops)
	msgGtx := gtx
	msgGtx.Constraints = layout.Constraints{Max: image.Pt(innerW, msgH)}
	widget.Label{MaxLines: 6}.Layout(msgGtx, sh, font.Font{}, unit.Sp(14), d.req.Message, black)
	msgClip.Pop()
	msgStack.Pop()

	nextY := msgPos.Y + msgH
	if d.req.Kind == scripting.DialogPrompt {
		nextY += editorGap
		editorRect := image.Rect(panel.Min.X+pad, nextY, panel.Max.X-pad, nextY+editorH)
		paint.FillShape(gtx.Ops, dropBorder, clip.Rect{Min: editorRect.Min, Max: editorRect.Max}.Op())
		editorBG := image.Rect(editorRect.Min.X+1, editorRect.Min.Y+1, editorRect.Max.X-1, editorRect.Max.Y-1)
		paint.FillShape(gtx.Ops, dropBG, clip.Rect{Min: editorBG.Min, Max: editorBG.Max}.Op())

		textM, selectM := editorMaterials(gtx.Ops)
		editorStack := op.Offset(editorRect.Min.Add(image.Pt(4, 4))).Push(gtx.Ops)
		editorGtx := gtx
		editorGtx.Constraints = layout.Exact(image.Pt(editorRect.Dx()-8, editorRect.Dy()-8))
		d.ed.Layout(editorGtx, sh, font.Font{}, unit.Sp(14), textM, selectM)
		editorStack.Pop()
	}

	buttonW := gtx.Dp(unit.Dp(84))
	buttonGapX := gtx.Dp(unit.Dp(8))
	buttonCount := 1
	if d.req.Kind != scripting.DialogAlert {
		buttonCount = 2
	}
	buttonsW := buttonCount*buttonW + (buttonCount-1)*buttonGapX
	buttonY := panel.Max.Y - pad - buttonH
	buttonX := panel.Max.X - pad - buttonsW

	if d.req.Kind != scripting.DialogAlert {
		cancelRect := image.Rect(buttonX, buttonY, buttonX+buttonW, buttonY+buttonH)
		layoutDialogButton(gtx, sh, cancelRect, uiText.Cancel, d.cancelClick, black)
		buttonX += buttonW + buttonGapX
	}
	okRect := image.Rect(buttonX, buttonY, buttonX+buttonW, buttonY+buttonH)
	layoutDialogButton(gtx, sh, okRect, uiText.OK, d.okClick, black)
}

func layoutDialogButton(gtx layout.Context, sh *text.Shaper, rect image.Rectangle, label string, click *gesture.Click, black op.CallOp) {
	paint.FillShape(gtx.Ops, dropBorder, clip.Rect{Min: rect.Min, Max: rect.Max}.Op())
	inside := image.Rect(rect.Min.X+1, rect.Min.Y+1, rect.Max.X-1, rect.Max.Y-1)
	paint.FillShape(gtx.Ops, menuActiveBG, clip.Rect{Min: inside.Min, Max: inside.Max}.Op())

	stack := op.Offset(rect.Min).Push(gtx.Ops)
	hit := clip.Rect{Max: rect.Size()}.Push(gtx.Ops)
	click.Add(gtx.Ops)
	pointer.CursorPointer.Add(gtx.Ops)
	hit.Pop()

	labelGtx := gtx
	labelGtx.Constraints = layout.Exact(rect.Size())
	widget.Label{MaxLines: 1, Alignment: text.Middle}.Layout(labelGtx, sh, font.Font{}, unit.Sp(14), label, black)
	stack.Pop()
}
