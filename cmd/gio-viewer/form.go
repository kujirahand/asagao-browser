//go:build browser

package main

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"gioui.org/font"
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
	return e
}
