//go:build browser

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/form"
	"github.com/kujirahand/html2pdf-go/internal/giobackend"
	hlayout "github.com/kujirahand/html2pdf-go/internal/layout"
)

// controlWidget は、エンジンの静的描画の代わりに Gio の Editor で置き換える
// 入力部品です。page は部品が載っているページの番号です。
type controlWidget struct {
	page   int
	ctrl   hlayout.Control
	ed     *widget.Editor
	init   string // 文書が持っていた初期値。変更の検出に使う
	logged string // 最後に EDIT として出力した内容。初期値の SetText が出す変更イベントを抑える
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
			ed.SingleLine = c.Kind != "textarea"
			if c.Kind == "password" {
				ed.Mask = '•'
			}
			var init string
			if c.Kind == "textarea" {
				// 開始タグ直後の改行1つは HTML パーサーが取り除き済み
				// （internal/form の送信側と同じ値になる）。
				init = nodeText(c.Node)
			} else {
				init = c.Node.Attr["value"]
			}
			ed.SetText(init)
			out = append(out, &controlWidget{page: pi, ctrl: c, ed: ed, init: init, logged: init})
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

// pollEdits は各 Editor のイベントを処理し、内容が変わったら1行出力します。
func (st *browserState) pollEdits(gtx layout.Context) {
	for _, w := range st.widgets {
		for {
			ev, ok := w.ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.ChangeEvent); ok {
				if v := w.ed.Text(); v != w.logged {
					w.logged = v
					fmt.Printf("EDIT name=%q value=%q\n", w.ctrl.Node.Attr["name"], v)
				}
			}
		}
	}
}

// layoutControls は page 番号のページの入力部品を描きます。ページ座標系（pt）に
// 拡大をかけた中で呼ぶこと。
func (st *browserState) layoutControls(gtx layout.Context, sh *text.Shaper, page int, textM, selectM op.CallOp) {
	// 拡大はアフィン変換が行うので、Editor にはページ座標の 1pt = 1px として測らせる。
	gtx.Metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
	for _, w := range st.widgets {
		if w.page != page {
			continue
		}
		c := w.ctrl
		r := image.Rect(round(c.X), round(c.Y), round(c.X+c.W), round(c.Y+c.H))
		cs := clip.Rect(r).Push(gtx.Ops)
		tr := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		// エンジンが描画に使ったフォントサイズをそのまま使う。
		size := unit.Sp(c.FontSize)
		w.ed.Layout(g, sh, font.Font{}, size, textM, selectM)
		tr.Pop()
		cs.Pop()
	}
}

// checkClick は checkbox / radio のクリック対象です。リンクの linkClick と同じく
// gesture.Click でクリックを受けます。
type checkClick struct {
	click *gesture.Click
	page  int
	ctrl  hlayout.Control
}

// buildCheckClicks は全ページの Controls から checkbox / radio の部品を集めます。
func buildCheckClicks(doc *giobackend.Document) []*checkClick {
	var out []*checkClick
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if c.Kind == "checkbox" || c.Kind == "radio" {
				out = append(out, &checkClick{click: new(gesture.Click), page: pi, ctrl: c})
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
			// JS の click を先に配送する。preventDefault されたら
			// 既定動作（状態の切り替え）をしない。
			if st.page.parsed != nil {
				if _, prevented := st.page.parsed.Session.DispatchClick(c.ctrl.Node); prevented {
					fmt.Printf("JS: check click prevented name=%q\n", c.ctrl.Node.Attr["name"])
					continue
				}
			}
			st.checks.Click(c.ctrl.Node)
			fmt.Printf("CHECK name=%q value=%q checked=%v\n", c.ctrl.Node.Attr["name"], c.ctrl.Node.Attr["value"], st.checks.Checked(c.ctrl.Node))
		}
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
		ct := c.ctrl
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

// collectEdits は、内容が初期値から変わったテキスト部品を form.Edits にまとめます。
// 送信時（F-5）に使います。
func (st *browserState) collectEdits() *form.Edits {
	e := &form.Edits{Value: map[*dom.Node]string{}}
	for _, w := range st.widgets {
		if v := w.ed.Text(); v != w.init {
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
func buildButtonClicks(doc *giobackend.Document) []*btnClick {
	var out []*btnClick
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if (c.Kind == "button" || c.Kind == "reset") && !form.Disabled(c.Node) {
				out = append(out, &btnClick{click: new(gesture.Click), page: pi, ctrl: c})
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
			if st.page.parsed != nil {
				if ran, _ := st.page.parsed.Session.DispatchClick(c.ctrl.Node); ran {
					fmt.Printf("JS CLICK button name=%q\n", c.ctrl.Node.Attr["name"])
				}
			}
		}
	}
}

// layoutButtons は page 番号のページのボタンにクリック対象を置きます。
func (st *browserState) layoutButtons(gtx layout.Context, page int) {
	for _, c := range st.buttons {
		if c.page != page {
			continue
		}
		ct := c.ctrl
		r := clip.Rect{
			Min: image.Pt(round(ct.X), round(ct.Y)),
			Max: image.Pt(round(ct.X+ct.W), round(ct.Y+ct.H)),
		}
		cs := r.Push(gtx.Ops)
		c.click.Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
	}
}
