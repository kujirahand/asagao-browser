//go:build browser

package viewer

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/netload"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// controlWidget は、エンジンの静的描画の代わりに Gio の Editor で置き換える
// 入力部品です。page は部品が載っているページの番号です。
type controlWidget struct {
	page   int
	ctrl   hlayout.Control
	ed     *widget.Editor
	logged string // エディターに反映済みの値。プログラムからの SetText が出す変更イベントを抑える
	// フォーカス同期 (Issue #286): Gio Editor のフォーカス状態と
	// スクリプトの focus / blur を対応させるための前回状態と、
	// フォーカスを得た時点の値（blur 時の change 判定に使う）。
	wasFocused bool
	focusValue string
	// 枠の上部などでクリックが Editor に届かない場合の受け皿。Editor は
	// 静的描画とのベースライン合わせで (hitPadX, hitDY) ずらして置くため、
	// 枠の上端と左端に Editor のヒットエリア外の帯ができる。枠全体で
	// クリックを受け、その帯のクリックではフォーカスとキャレットを移す。
	focusClick  *gesture.Click
	hitRect     image.Rectangle // 直近の layoutControls で描いた枠（ページ座標 pt）
	hitPadX     int             // 直近の Editor の横オフセット
	hitDY       int             // 直近の Editor の縦オフセット
	hitShaper   *text.Shaper
	hitFontSize unit.Sp
}

// buildControlWidgets は全ページの Controls から、EditorBacked な部品の
// Editor を作ります。
func buildControlWidgets(doc *giobackend.Document) []*controlWidget {
	var out []*controlWidget
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if !giobackend.EditorBacked(c.Kind) {
				continue
			}
			ed := new(widget.Editor)
			ed.SingleLine = c.Kind != "textarea" && c.Kind != "contenteditable"
			// A single-line field reports Enter as SubmitEvent (implicit
			// submission) instead of turning it into a space (Issue #522).
			ed.Submit = ed.SingleLine
			if c.Kind == "textarea" {
				_, ed.ReadOnly = c.Node.Attr["readonly"]
			}
			if c.Kind == "password" {
				ed.Mask = '•'
			}
			init := form.ControlValue(c.Node)
			if c.Kind == "contenteditable" {
				init = nodeText(c.Node)
			}
			ed.SetText(init)
			out = append(out, &controlWidget{page: pi, ctrl: c, ed: ed, logged: init, focusClick: new(gesture.Click)})
		}
	}
	return out
}

func nodeText(n *dom.Node) string {
	var sb strings.Builder
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		for _, c := range n.Children {
			if c.IsText() {
				sb.WriteString(c.Text)
			} else {
				walk(c)
			}
		}
	}
	walk(n)
	return sb.String()
}

// pollEdits は各 Editor のイベントを処理し、内容が変わったら DOM へ反映して
// input イベントを配送します。あわせて Editor のフォーカスの出入りを
// スクリプトの focus / blur（と、値が変わっていれば change）に同期します
// (Issue #286)。
func (st *browserState) pollEdits(gtx layout.Context) {
	for _, w := range st.widgets {
		for {
			ev, ok := w.ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				// Navigation happens in the frame loop, not here.
				st.pendingImplicitSubmit = w.ctrl.Node
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				if v := w.ed.Text(); v != w.logged {
					w.logged = v
					st.syncControlValue(w, v)
				}
			}
		}
		for {
			ev, ok := w.focusClick.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindClick {
				st.handleFocusClick(gtx, w, ev)
			}
		}
		st.syncEditorFocus(gtx, w)
	}
}

// handleFocusClick は枠のクリックキャッチャーが受けたクリックを処理します。
// Editor のヒットエリア内のクリックは Editor 自身が処理済みなので何もしません。
// 枠の上部などで Editor に届かなかったクリックでは、フォーカスを与え、
// クリック位置に近い文字境界へキャレットを移します。
func (st *browserState) handleFocusClick(gtx layout.Context, w *controlWidget, ev gesture.ClickEvent) {
	if w.hitShaper == nil {
		return
	}
	if pointInEditorArea(ev.Position, w.hitRect, w.hitPadX, w.hitDY) {
		// Editor 自身が処理するクリック。
		return
	}
	gtx.Execute(key.FocusCmd{Tag: w.ed})
	// 計測は描画時 (layoutControls) と同じ 1pt = 1px の座標系で行う。
	// pollEdits の gtx はウィンドウの Metric のままなので、HiDPI では
	// 送り幅がスケールしてキャレットがずれてしまう。
	gtx.Metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
	area := w.hitRect.Add(image.Pt(w.hitPadX, w.hitDY))
	val := w.ed.Text()
	lineStart, line := 0, val
	if !w.ed.SingleLine {
		// 対象行はクリックの Y から行高で推定する。上部の帯は先頭行、
		// 枠の下端は最終行になる。Editor のスクロール量と折り返しは
		// 取得できないため、スクロール中や折り返し時は近似になる。
		lines := strings.Split(val, "\n")
		_, lh := gioLineMetrics(w.hitShaper, gtx, w.hitFontSize, editorSample(val))
		row := 0
		if lh > 0 {
			row = (ev.Position.Y - area.Min.Y) / int(lh)
		}
		if row < 0 {
			row = 0
		}
		if row >= len(lines) {
			row = len(lines) - 1
		}
		line = lines[row]
		for _, l := range lines[:row] {
			lineStart += len([]rune(l)) + 1 // +1 は改行ぶん
		}
	}
	shown := line
	if w.ed.Mask != 0 {
		shown = strings.Repeat(string(w.ed.Mask), len([]rune(line)))
	}
	adv := lineRuneAdvances(w.hitShaper, gtx, w.hitFontSize, shown)
	// 横スクロールしている 1 行入力では、Editor のスクロール量が
	// 取得できないため X がその分ずれる（既知の制限）。
	idx := lineStart + caretFromAdvances(adv, float64(ev.Position.X-area.Min.X))
	w.ed.SetCaret(idx, idx)
}

// pointInEditorArea は、枠 rect の中で Editor が実際にヒットを受ける範囲
// （枠を (padX, dy) ずらした同じ大きさの矩形と枠の共通部分）に pos が
// 入っているかを返します。
func pointInEditorArea(pos image.Point, rect image.Rectangle, padX, dy int) bool {
	return pos.In(rect.Add(image.Pt(padX, dy)).Intersect(rect))
}

// caretFromAdvances は、ルーンごとの送り幅 adv から、x（行の先頭から
// の距離）に最も近いルーン境界の番号を返します。各ルーンの中央までが
// そのルーンの手前の境界で、中央を過ぎたら次の境界とします。x が 0 以下
// なら 0、行末より右なら行末です。
func caretFromAdvances(adv []float64, x float64) int {
	pos := 0.0
	for i, a := range adv {
		if x <= pos+a/2 {
			return i
		}
		pos += a
	}
	return len(adv)
}

// lineRuneAdvances は Gio のシェイパーで line を実測し、ルーンごとの送り幅を
// 返します。複数のルーンにまたがるグリフの幅は均等に割ります。
func lineRuneAdvances(sh *text.Shaper, gtx layout.Context, size unit.Sp, line string) []float64 {
	sh.LayoutString(text.Parameters{
		Font:     font.Font{},
		PxPerEm:  fixed.I(gtx.Sp(size)),
		MaxWidth: 1 << 20,
	}, line)
	var out []float64
	acc := 0.0
	for {
		g, ok := sh.NextGlyph()
		if !ok {
			break
		}
		acc += float64(g.Advance) / 64
		if n := int(g.Runes); n > 0 {
			for i := 0; i < n; i++ {
				out = append(out, acc/float64(n))
			}
			acc = 0
		}
	}
	if acc > 0 && len(out) > 0 {
		out[len(out)-1] += acc
	}
	return out
}

// syncEditorFocus は Editor のフォーカス遷移をスクリプト側へ伝えます。
// フォーカスを得たら focus / focusin を、失ったら blur / focusout を
// 配送し、フォーカス中に値が変わっていれば change も配送します。
func (st *browserState) syncEditorFocus(gtx layout.Context, w *controlWidget) {
	focused := gtx.Focused(w.ed)
	if focused == w.wasFocused {
		return
	}
	w.wasFocused = focused
	if st.page.parsed == nil {
		return
	}
	sess := st.page.parsed.Session
	if focused {
		w.focusValue = w.ed.Text()
		sess.FocusElement(w.ctrl.Node)
		st.focusNode = w.ctrl.Node
		return
	}
	if st.focusNode == w.ctrl.Node {
		st.focusNode = nil
	}
	// A text control fires change when it loses focus, before the
	// blur itself (the order browsers use: handlers that validate
	// on blur see the change already announced).
	if v := w.ed.Text(); w.ctrl.Kind != "contenteditable" && v != w.focusValue {
		sess.DispatchEvent("change", w.ctrl.Node)
	}
	sess.BlurElement(w.ctrl.Node)
}

func (st *browserState) syncControlValue(w *controlWidget, v string) {
	if w.ctrl.Kind == "contenteditable" {
		if st.page.parsed == nil {
			dom.SetTextContent(w.ctrl.Node, v)
			return
		}
		st.page.parsed.Session.SetEditableText(w.ctrl.Node, v)
		return
	}
	if st.page.parsed != nil {
		// SetControlValue records the edit on the session's loop
		// and fires input there, in one job.
		st.page.parsed.Session.SetControlValue(w.ctrl.Node, v, true, false)
		return
	}
	w.ctrl.Node.FormValue = &v
}

// layoutControls は page 番号のページの入力部品を描きます。ページ座標系（pt）に
// 拡大をかけた中で呼ぶこと。
func (st *browserState) layoutControls(gtx layout.Context, sh *text.Shaper, page int, textM, selectM op.CallOp) {
	// 拡大はアフィン変換が行うので、Editor にはページ座標の 1pt = 1px として測らせる。
	gtx.Metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
	hintM := colorMaterial(gtx.Ops, editorHintColor)
	var focused *dom.Node
	if st.page.parsed != nil {
		focused = st.page.parsed.Session.FocusedElement()
	}
	for _, w := range st.widgets {
		if w.page != page {
			continue
		}
		c := st.pinShiftedControl(page, w.ctrl)
		r := image.Rect(round(c.X), round(c.Y), round(c.X+c.W), round(c.Y+c.H))
		// エンジンが描画に使ったフォントサイズをそのまま使う。
		size := unit.Sp(c.FontSize)
		val := w.ed.Text()
		ph := controlPlaceholder(c.Node, w.ed.SingleLine)
		padX := editorPadX
		if c.Kind == "contenteditable" {
			ph = c.Node.Attr["data-placeholder"]
			padX = 0
		}
		sample := val
		if sample == "" {
			sample = ph
		}
		// 静的描画とベースラインが一致するよう、Editor を縦にずらす。
		// Gio の行メトリクス（hhea 系）はエンジンの typo メトリクスと
		// 一致しないため、無補正だとフォントサイズに比例してずれる
		// （Issue #256）。横は静的描画の左パディングに合わせる。
		dy := 0
		if c.Baseline != 0 && c.FontSize > 0 {
			baseline, _ := gioLineMetrics(sh, gtx, size, editorSample(sample))
			dy = round(c.Baseline - baseline)
		}
		// Editor の領域自体は枠と同じ大きさにしてずらす。はみ出しは
		// 枠のクリップで切れる。領域を補正量ぶん縮めると、textarea の
		// スクロール範囲やキャレットの可視判定が枠とずれるため。
		cs := clip.Rect(r).Push(gtx.Ops)
		// Editor より背面で枠全体のクリックを受ける。Editor をずらして
		// 置くため、枠の上部などのクリックは Editor に届かない。
		w.focusClick.Add(gtx.Ops)
		pointer.CursorText.Add(gtx.Ops)
		w.hitRect, w.hitPadX, w.hitDY = r, padX, dy
		w.hitShaper, w.hitFontSize = sh, size
		tr := op.Offset(r.Min.Add(image.Pt(padX, dy))).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		if val == "" && ph != "" {
			layoutPlaceholder(g, sh, size, ph, w.ed.SingleLine, hintM)
		}
		foreground := textM
		if c.TextColor.R != 0 || c.TextColor.G != 0 || c.TextColor.B != 0 || c.TextColor.Alpha() != 1 {
			foreground = colorMaterial(gtx.Ops, color.NRGBA{
				R: uint8(c.TextColor.R*255 + 0.5),
				G: uint8(c.TextColor.G*255 + 0.5),
				B: uint8(c.TextColor.B*255 + 0.5),
				A: uint8(c.TextColor.Alpha()*255 + 0.5),
			})
		}
		w.ed.Layout(g, sh, font.Font{}, size, foreground, selectM)
		if c.Kind == "contenteditable" && focused == c.Node && !w.wasFocused && !gtx.Focused(w.ed) {
			gtx.Execute(key.FocusCmd{Tag: w.ed})
		}
		tr.Pop()
		cs.Pop()
	}
}

// editorHintColor は空のテキスト欄・textarea に表示する placeholder の文字色です。
// 静的描画（internal/layout の ctrlHintColor: RGB 0.55）と同じ明るさに揃えます。
var editorHintColor = color.NRGBA{R: 0x8c, G: 0x8c, B: 0x8c, A: 0xff}

// controlPlaceholder は部品 n に表示すべき placeholder 文字列を返します。
// 1行入力（singleLine）では HTML 仕様に合わせて改行を除きます。
func controlPlaceholder(n *dom.Node, singleLine bool) string {
	if n == nil {
		return ""
	}
	ph := n.Attr["placeholder"]
	if ph == "" {
		return ""
	}
	if singleLine {
		ph = strings.NewReplacer("\r", "", "\n", "").Replace(ph)
	}
	return ph
}

// layoutPlaceholder は空の Editor の背面に placeholder を灰色で描きます。
// 呼び出し側でクリップと原点オフセット（editorPadX, dy）を積んだ gtx を渡します。
func layoutPlaceholder(gtx layout.Context, sh *text.Shaper, size unit.Sp, ph string, singleLine bool, hintM op.CallOp) layout.Dimensions {
	if size <= 0 || ph == "" {
		return layout.Dimensions{}
	}
	lg := gtx
	lg.Constraints.Min = image.Point{}
	lbl := widget.Label{}
	if singleLine {
		lbl.MaxLines = 1
		// 1行入力は折り返さず、外側の clip.Rect(r) で右端を切り捨てる。
		lg.Constraints.Max.X = 1 << 20
	} else {
		// textarea は左右パディングを除いた幅で折り返す。
		w := gtx.Constraints.Max.X - 2*editorPadX
		if w <= 0 {
			return layout.Dimensions{}
		}
		lg.Constraints.Max.X = w
	}
	return lbl.Layout(lg, sh, font.Font{}, size, ph, hintM)
}

// editorPadX は、静的描画がテキスト部品のラベルに付ける左パディング
// （internal/layout の ctrlPadX）と同じ値です。Editor のテキストの
// 開始位置を静的描画と揃えるために使います。
const editorPadX = 4

// editorSample は、行メトリクスの実測に使うサンプル文字列を返します。
// 先頭行の先頭16文字までを使い、空なら "Ag" を使います（フォントの
// フォールバックは文字列の内容で変わるため、なるべく実際のテキストで
// 測ります）。
func editorSample(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 16 {
		s = string(r[:16])
	}
	if s == "" {
		return "Ag"
	}
	return s
}

// gioLineMetrics は Gio のシェイパーで sample を実測し、先頭行の
// ベースラインの上端からの距離と、行の高さ（ascent + descent）を
// ピクセル単位で返します。gtx の Metric で測るので、呼び出し側の
// 座標系とそのまま比べられます。
func gioLineMetrics(sh *text.Shaper, gtx layout.Context, size unit.Sp, sample string) (baseline, lineHeight float64) {
	sh.LayoutString(text.Parameters{
		Font:     font.Font{},
		PxPerEm:  fixed.I(gtx.Sp(size)),
		MaxWidth: 1 << 20,
	}, sample)
	g, ok := sh.NextGlyph()
	if !ok {
		return 0, 0
	}
	return float64(g.Y), float64(g.Ascent+g.Descent) / 64
}

// checkClick は checkbox / radio のクリック対象です。リンクの linkClick と同じく
// gesture.Click でクリックを受けます。
type checkClick struct {
	click *gesture.Click
	page  int
	ctrl  hlayout.Control
}

// buildCheckClicks は全ページの Controls から checkbox / radio の部品を集めます。
// reuse は前回の対象の gesture.Click をノード引きで引き継ぐためのものです
// （nil 可。reusedClick 参照）。
func buildCheckClicks(doc *giobackend.Document, reuse map[*dom.Node]*gesture.Click) []*checkClick {
	reuse = clickMemo(reuse)
	var out []*checkClick
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if c.Kind == "checkbox" || c.Kind == "radio" {
				out = append(out, &checkClick{click: reusedClick(reuse, c.Node), page: pi, ctrl: c})
			}
		}
	}
	return out
}

// pollChecks はクリックされた checkbox / radio の状態を切り替えます。
// disabled な部品はクリックを受けないので、ここには届きません。
func (st *browserState) pollChecks(gtx layout.Context) {
	for _, c := range st.checkables {
		for {
			ev, ok := c.click.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind != gesture.KindClick {
				continue
			}
			// preventDefault されても部品へのクリック自体は起きて
			// いるので、先に記録する（summary 内の部品で開閉して
			// しまわないように）。
			st.markActivated(c.ctrl.Node)
			// JS の click を先に配送する。preventDefault されたら
			// 既定動作（状態の切り替え）をしない。
			if st.page.parsed != nil {
				if _, prevented := st.page.parsed.Session.DispatchClick(c.ctrl.Node); prevented {
					fmt.Printf("JS: check click prevented name=%q\n", c.ctrl.Node.Attr["name"])
					continue
				}
			}
			st.toggleCheck(c.ctrl.Node)
			fmt.Printf("CHECK name=%q value=%q checked=%v\n", c.ctrl.Node.Attr["name"], c.ctrl.Node.Attr["value"], st.checks.Checked(c.ctrl.Node))
		}
	}
}

// toggleCheck publishes the live checkedness before notifying the script.
// When the state changed, the page is re-laid out so that styles depending
// on :checked (the control's own display, a box-shadow ring on a sibling,
// and the like) take effect immediately (Issue #484).
func (st *browserState) toggleCheck(n *dom.Node) {
	update := func() {
		st.checks = form.NewState(st.page.doc.DOM)
		st.checks.Click(n)
	}
	if st.page.parsed == nil {
		before := form.Checked(n)
		update()
		if st.checks.Checked(n) != before {
			st.relayout()
		}
		return
	}
	sess := st.page.parsed.Session
	changed := false
	sess.Sync(func() {
		before := form.Checked(n)
		update()
		if st.checks.Checked(n) != before {
			changed = true
			sess.DispatchEvent("input", n)
			sess.DispatchEvent("change", n)
		}
	})
	if changed {
		st.relayout()
	}
}

// ctrlDark はエンジンの ctrlDarkColor（rgb 0.25）と同じ色です。
var ctrlDark = color.NRGBA{R: 0x40, G: 0x40, B: 0x40, A: 0xff}

// layoutChecks は page 番号のページの checkbox / radio について、チェック済みなら
// 印を描き、disabled でなければクリック対象を置きます。ページ座標系（pt）に
// 拡大をかけた中で呼ぶこと。
func (st *browserState) layoutChecks(gtx layout.Context, page int) {
	for _, c := range st.checkables {
		if c.page != page {
			continue
		}
		ct := st.pinShiftedControl(page, c.ctrl)
		r := image.Rect(round(ct.X), round(ct.Y), round(ct.X+ct.W), round(ct.Y+ct.H))
		if st.checks.Checked(ct.Node) {
			if ct.Kind == "checkbox" {
				m := image.Rect(round(ct.X+2), round(ct.Y+2), round(ct.X+ct.W-2), round(ct.Y+ct.H-2))
				if !m.Empty() {
					paint.FillShape(gtx.Ops, ctrlDark, clip.Rect(m).Op())
				}
			} else {
				cx, cy, rad := ct.X+ct.W/2, ct.Y+ct.H/2, ct.W/4
				e := clip.Ellipse{
					Min: image.Pt(round(cx-rad), round(cy-rad)),
					Max: image.Pt(round(cx+rad), round(cy+rad)),
				}
				paint.FillShape(gtx.Ops, ctrlDark, e.Op(gtx.Ops))
			}
		}
		if form.Disabled(ct.Node) {
			continue
		}
		cs := clip.Rect(r).Push(gtx.Ops)
		c.click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
	}
}

// drawButtonFeedback darkens a pressed button, then fades the feedback after release.
func (st *browserState) drawButtonFeedback(gtx layout.Context, n *dom.Node, r clip.Rect, pressed bool) {
	const duration = 220 * time.Millisecond
	alpha := uint8(0)
	if pressed {
		alpha = 64
	} else if st.buttonFlashNode == n {
		elapsed := gtx.Now.Sub(st.buttonFlashAt)
		if elapsed >= 0 && elapsed < duration {
			alpha = uint8(64 * (duration - elapsed) / duration)
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(16 * time.Millisecond)})
		} else {
			st.buttonFlashNode = nil
		}
	}
	if alpha != 0 {
		paint.FillShape(gtx.Ops, color.NRGBA{A: alpha}, r.Op())
	}
}

func round(v float64) int { return int(math.Round(v)) }

// editorMaterials は Editor の文字色（黒）と選択範囲の色（半透明の青）を作ります。
func editorMaterials(ops *op.Ops) (textM, selectM op.CallOp) {
	m := op.Record(ops)
	paint.ColorOp{Color: color.NRGBA{A: 0xff}}.Add(ops)
	textM = m.Stop()
	m = op.Record(ops)
	paint.ColorOp{Color: color.NRGBA{R: 0x33, G: 0x66, B: 0xff, A: 0x55}}.Add(ops)
	selectM = m.Stop()
	return
}

// collectEdits は、DOM にまだ同期していないテキスト部品を form.Edits にまとめます。
// 送信時（F-5）に使います。
func (st *browserState) collectEdits() *form.Edits {
	e := &form.Edits{Value: map[*dom.Node]string{}}
	for _, w := range st.widgets {
		if v := w.ed.Text(); v != w.logged {
			e.Value[w.ctrl.Node] = v
		}
	}
	if st.checks != nil {
		ce := st.checks.Edits()
		e.Checked = ce.Checked
		e.Selected = ce.Selected
	}
	return e
}

// btnClick は、送信でもチェックでもないボタン（type=button / reset）の
// クリック対象です。クリックは JS の click イベントとして配送されます。
type btnClick struct {
	click *gesture.Click
	page  int
	ctrl  hlayout.Control
}

// buildButtonClicks は全ページの Controls から type=button / reset の部品を集めます。
// reuse は前回の対象の gesture.Click をノード引きで引き継ぐためのものです
// （nil 可。reusedClick 参照）。
func buildButtonClicks(doc *giobackend.Document, reuse map[*dom.Node]*gesture.Click) []*btnClick {
	reuse = clickMemo(reuse)
	var out []*btnClick
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if (c.Kind == "button" || c.Kind == "reset") && !form.Disabled(c.Node) {
				out = append(out, &btnClick{click: reusedClick(reuse, c.Node), page: pi, ctrl: c})
			}
		}
	}
	return out
}

// pollButtons はクリックされたボタンへ JS の click イベントを配送します。
func (st *browserState) pollButtons(gtx layout.Context) {
	for _, c := range st.buttons {
		for {
			ev, ok := c.click.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind != gesture.KindClick {
				continue
			}
			st.buttonFlashNode, st.buttonFlashAt = c.ctrl.Node, gtx.Now
			if st.page.parsed != nil {
				if ran, _ := st.page.parsed.Session.DispatchClick(c.ctrl.Node); ran {
					fmt.Printf("JS CLICK button name=%q\n", c.ctrl.Node.Attr["name"])
				}
			}
			st.markActivated(c.ctrl.Node)
		}
	}
}

// layoutButtons は page 番号のページのボタンにクリック対象を置きます。
func (st *browserState) layoutButtons(gtx layout.Context, page int) {
	for _, c := range st.buttons {
		if c.page != page {
			continue
		}
		ct := st.pinShiftedControl(page, c.ctrl)
		r := clip.Rect{
			Min: image.Pt(round(ct.X), round(ct.Y)),
			Max: image.Pt(round(ct.X+ct.W), round(ct.Y+ct.H)),
		}
		cs := r.Push(gtx.Ops)
		c.click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
		st.drawButtonFeedback(gtx, c.ctrl.Node, r, c.click.Pressed())
	}
}

// summaryClick は <details> の先頭の <summary> のクリック対象です。クリックで
// 親の details の open 属性が切り替わります。
type summaryClick struct {
	click *gesture.Click
	page  int
	ctrl  hlayout.Control
}

// buildSummaryClicks は全ページの Controls から details を開閉できる summary を
// 集めます。details の最初の summary 子要素と、summary 子要素のない details に
// 合成された既定の summary が対象です。
// reuse は前回の対象の gesture.Click をノード引きで引き継ぐためのものです
// （nil 可。reusedClick 参照）。
func buildSummaryClicks(doc *giobackend.Document, reuse map[*dom.Node]*gesture.Click) []*summaryClick {
	reuse = clickMemo(reuse)
	var out []*summaryClick
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if c.Kind == "summary" && summaryControlToggles(c.Node) {
				out = append(out, &summaryClick{click: reusedClick(reuse, c.Node), page: pi, ctrl: c})
			}
		}
	}
	return out
}

// summaryControlToggles は summary ノードのクリックで親 details を開閉できるかを
// 返します。親 details の最初の summary か、親に実 summary が無いとき（合成された
// 既定の summary）に true です。
func summaryControlToggles(node *dom.Node) bool {
	if node == nil || node.Tag != "summary" || node.Parent == nil || node.Parent.Tag != "details" {
		return false
	}
	first := firstSummary(node.Parent)
	return first == nil || first == node
}

// firstSummary は details の最初の summary 子要素を返します。無ければ nil です。
func firstSummary(details *dom.Node) *dom.Node {
	if details == nil || details.Tag != "details" {
		return nil
	}
	for _, c := range details.Children {
		if !c.IsText() && c.Tag == "summary" {
			return c
		}
	}
	return nil
}

// toggleDetailsOpen は summary の親 details の open 属性を切り替え、その details と
// 切り替え後の開閉状態を返します。親が details でなければ nil を返します。
func toggleDetailsOpen(summary *dom.Node) (details *dom.Node, open bool) {
	details = summary.Parent
	if details == nil || details.Tag != "details" {
		return nil, false
	}
	if _, wasOpen := details.Attr["open"]; wasOpen {
		delete(details.Attr, "open")
		return details, false
	}
	if details.Attr == nil {
		details.Attr = map[string]string{}
	}
	details.Attr["open"] = ""
	return details, true
}

// markActivated はこのフレームでクリック操作を受けた要素を記録します。
// summary のような大きなクリック対象が、内側の要素へのクリックに
// 反応してしまうのを防ぐために使います。
func (st *browserState) markActivated(n *dom.Node) {
	if n == nil {
		return
	}
	if st.frameActivated == nil {
		st.frameActivated = map[*dom.Node]bool{}
	}
	st.frameActivated[n] = true
}

// activatedInside は、このフレームで操作を受けた要素が n の内側に
// あるかを返します。
func (st *browserState) activatedInside(n *dom.Node) bool {
	for a := range st.frameActivated {
		for p := a; p != nil; p = p.Parent {
			if p == n {
				return true
			}
		}
	}
	return false
}

// pollSummaries はクリックされた summary の details を開閉し、再レイアウトします。
func (st *browserState) pollSummaries(gtx layout.Context) {
	for _, c := range st.summaries {
		for {
			ev, ok := c.click.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind != gesture.KindClick {
				continue
			}
			if st.page.parsed != nil {
				if _, prevented := st.page.parsed.Session.DispatchClick(c.ctrl.Node); prevented {
					fmt.Printf("JS: summary click prevented\n")
					continue
				}
			}
			// summary の中にある label やリンク、部品そのものが
			// クリックされた場合は、そちらの操作が優先し開閉しない。
			if st.activatedInside(c.ctrl.Node) {
				continue
			}
			if d, open := toggleDetailsOpen(c.ctrl.Node); d != nil {
				fmt.Printf("DETAILS open=%v\n", open)
				if st.page.parsed != nil {
					st.page.parsed.Session.DispatchToggle(d, !open)
				}
				st.relayout()
				return // 再レイアウトでクリック対象が作り直された
			}
		}
	}
}

// layoutSummaries は page 番号のページの summary にクリック対象を置きます。
// ページ座標系（pt）に拡大をかけた中で呼ぶこと。
func (st *browserState) layoutSummaries(gtx layout.Context, page int) {
	for _, c := range st.summaries {
		if c.page != page {
			continue
		}
		ct := st.pinShiftedControl(page, c.ctrl)
		r := image.Rect(round(ct.X), round(ct.Y), round(ct.X+ct.W), round(ct.Y+ct.H))
		cs := clip.Rect(r).Push(gtx.Ops)
		c.click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
	}
}

// labelClick は <label> のテキスト部分のクリック対象です。label は対象の
// label 要素です。
type labelClick struct {
	click *gesture.Click
	page  int
	area  hlayout.Link
	label *dom.Node
}

// buildLabelClicks は全ページの Labels から、操作できる部品を持つ label の
// クリック対象を集めます。
// reuse は前回の対象の gesture.Click をノード引きで引き継ぐためのものです
// （nil 可。reusedClick 参照）。
func buildLabelClicks(doc *giobackend.Document, reuse map[*dom.Node]*gesture.Click) []*labelClick {
	reuse = clickMemo(reuse)
	var out []*labelClick
	if doc.DOM == nil || doc.DOM.Body == nil {
		return nil
	}
	for pi, p := range doc.Pages {
		for _, a := range p.Labels {
			if a.Node != nil && labelTarget(doc.DOM.Body, a.Node) != nil {
				out = append(out, &labelClick{click: reusedClick(reuse, a.Node), page: pi, area: a, label: a.Node})
			}
		}
	}
	return out
}

// labelable は n が label の対象になれる要素（input / select / textarea / button）か
// を返します。type=hidden の input は対象外です。
func labelable(n *dom.Node) bool {
	switch n.Tag {
	case "select", "textarea", "button":
		return true
	case "input":
		return strings.ToLower(strings.TrimSpace(n.Attr["type"])) != "hidden"
	}
	return false
}

// labelTarget は label が操作する部品を返します。for 属性があれば（空でも）
// root の下で id が一致する要素だけが対象で、内包方式には切り替わりません
// （HTML の仕様どおり）。for 属性が無ければ label の子孫で文書順に最初の
// 操作できる要素です。無ければ nil を返します。
func labelTarget(root, label *dom.Node) *dom.Node {
	if id, hasFor := label.Attr["for"]; hasFor {
		var found *dom.Node
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			for _, c := range n.Children {
				if found != nil {
					return
				}
				if c.IsText() {
					continue
				}
				if v, ok := c.Attr["id"]; ok && v == id && id != "" {
					found = c
					return
				}
				walk(c)
			}
		}
		walk(root)
		if found != nil && labelable(found) {
			return found
		}
		return nil
	}
	var first *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		for _, c := range n.Children {
			if first != nil {
				return
			}
			if c.IsText() {
				continue
			}
			if labelable(c) {
				first = c
				return
			}
			walk(c)
		}
	}
	walk(label)
	return first
}

// pollLabels はクリックされた label の部品を操作します。送信ボタンを押したことに
// なるときは、その Request を返します。
func (st *browserState) pollLabels(gtx layout.Context) (netload.Request, bool) {
	var out netload.Request
	var found bool
	for _, c := range st.labels {
		for {
			ev, ok := c.click.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind != gesture.KindClick || found {
				continue
			}
			// 対象がない・disabled な label でも、クリック自体は
			// label へのものなので先に記録する（summary 内の label で
			// 開閉してしまわないように）。
			st.markActivated(c.label)
			target := labelTarget(st.page.doc.DOM.Body, c.label)
			if target == nil || form.Disabled(target) {
				continue
			}
			if req, ok := st.activateLabeled(gtx, target); ok {
				out, found = req, true
			}
		}
	}
	return out, found
}

// activateLabeled は label のクリックで部品 target を操作します。送信になるときは
// その Request を返します。
func (st *browserState) activateLabeled(gtx layout.Context, target *dom.Node) (netload.Request, bool) {
	// A label activation also focuses the labeled control (Issue #286).
	if scripting.IsFocusable(target) {
		st.moveScriptFocus(target)
	}
	typ := strings.ToLower(strings.TrimSpace(target.Attr["type"]))
	switch {
	case target.Tag == "input" && (typ == "checkbox" || typ == "radio"):
		if st.page.parsed != nil {
			if _, prevented := st.page.parsed.Session.DispatchClick(target); prevented {
				fmt.Printf("JS: label click prevented name=%q\n", target.Attr["name"])
				return netload.Request{}, false
			}
		}
		st.toggleCheck(target)
		fmt.Printf("CHECK name=%q value=%q checked=%v\n", target.Attr["name"], target.Attr["value"], st.checks.Checked(target))
	case form.IsSubmitButton(target):
		return st.trySubmit(target, image.Point{})
	case target.Tag == "button" || typ == "button" || typ == "reset":
		if st.page.parsed != nil {
			if ran, _ := st.page.parsed.Session.DispatchClick(target); ran {
				fmt.Printf("JS CLICK button name=%q\n", target.Attr["name"])
			}
		}
	case target.Tag == "select":
		for _, sw := range st.selects {
			if sw.ctrl.Node == target {
				st.openSelect(sw)
				break
			}
		}
	default:
		for _, w := range st.widgets {
			if w.ctrl.Node == target {
				gtx.Execute(key.FocusCmd{Tag: w.ed})
				break
			}
		}
	}
	return netload.Request{}, false
}

// layoutLabels は page 番号のページの label のテキストにクリック対象を置きます。
// ページ座標系（pt）に拡大をかけた中で呼ぶこと。
func (st *browserState) layoutLabels(gtx layout.Context, page int) {
	for _, c := range st.labels {
		if c.page != page {
			continue
		}
		a := st.pinShiftedLink(page, c.area)
		r := image.Rect(round(a.X), round(a.Y), round(a.X+a.W), round(a.Y+a.H))
		cs := clip.Rect(r).Push(gtx.Ops)
		c.click.Add(gtx.Ops)
		cs.Pop()
	}
}
