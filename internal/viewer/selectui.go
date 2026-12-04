//go:build browser

package viewer

import (
	"fmt"
	"image"
	"image/color"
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

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
)

// selectWidget は select 部品のクリック対象です。win は直近のフレームでの
// ウィンドウ座標（px）の矩形で、スクロールで画面外のときは vis が false です。
type selectWidget struct {
	click *gesture.Click
	page  int
	ctrl  hlayout.Control
	win   image.Rectangle
	vis   bool
}

// optionRow はドロップダウンの1行です。
type optionRow struct {
	click *gesture.Click
	opt   *dom.Node
}

// buildSelectWidgets は全ページの Controls から select の部品を集めます。
func buildSelectWidgets(doc *giobackend.Document) []*selectWidget {
	var out []*selectWidget
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if c.Kind == "select" {
				out = append(out, &selectWidget{click: new(gesture.Click), page: pi, ctrl: c})
			}
		}
	}
	return out
}

// openSelect は sw のドロップダウンを開きます（開いていた別のものは閉じます）。
// disabled な select や option の無い select は開きません。
func (st *browserState) openSelect(sw *selectWidget) bool {
	st.closeSelect()
	if st.checks == nil || form.Disabled(sw.ctrl.Node) {
		return false
	}
	opts := st.checks.Options(sw.ctrl.Node)
	if len(opts) == 0 {
		return false
	}
	st.open = sw
	for _, o := range opts {
		st.rows = append(st.rows, &optionRow{click: new(gesture.Click), opt: o})
	}
	st.dismiss = new(gesture.Click)
	return true
}

// closeSelect はドロップダウンを閉じます。
func (st *browserState) closeSelect() {
	st.open = nil
	st.rows = nil
	st.dismiss = nil
}

// chooseOption は開いているドロップダウンで opt を選びます。単一選択では選んで
// 閉じ、multiple では反転して開いたままにします。disabled な option は選べません。
func (st *browserState) chooseOption(opt *dom.Node) {
	if st.open == nil || form.OptionDisabled(opt) {
		return
	}
	sel := st.open.ctrl.Node
	update := func() {
		st.checks.Choose(sel, opt)
	}
	if st.page.parsed == nil {
		update()
	} else {
		sess := st.page.parsed.Session
		sess.Sync(func() {
			before := form.OptionSelected(opt)
			st.checks = form.NewState(st.page.doc.DOM)
			update()
			if form.OptionSelected(opt) != before {
				sess.DispatchEvent("input", sel)
				sess.DispatchEvent("change", sel)
			}
		})
	}
	fmt.Printf("SELECT name=%q selected=%q\n", sel.Attr["name"], selectedValues(st.checks.Selected(sel)))
	if _, multiple := sel.Attr["multiple"]; !multiple {
		st.closeSelect()
	}
}

// selectedValues は選択中の option の値（value 属性、無ければ本文）を返します。
func selectedValues(opts []*dom.Node) []string {
	vals := make([]string, 0, len(opts))
	for _, o := range opts {
		vals = append(vals, form.OptionValue(o))
	}
	return vals
}

// optionText は option の表示テキストです（空白は詰めます）。
func optionText(o *dom.Node) string {
	return strings.Join(strings.Fields(nodeText(o)), " ")
}

// pollSelects は select のクリックと、開いているドロップダウンの行・外側の
// クリックを処理します。
func (st *browserState) pollSelects(gtx layout.Context) {
	for _, sw := range st.selects {
		for {
			ev, ok := sw.click.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindClick {
				st.openSelect(sw)
			}
		}
	}
	// 行を先に見る。行を選ぶとドロップダウンが閉じ、行は捨てられる。
	rows, dismiss := st.rows, st.dismiss
	for _, r := range rows {
		for {
			ev, ok := r.click.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindClick {
				st.chooseOption(r.opt)
			}
		}
	}
	if dismiss != nil && st.dismiss == dismiss {
		for {
			ev, ok := dismiss.Update(gtx.Source)
			if !ok {
				break
			}
			if ev.Kind == gesture.KindClick {
				st.closeSelect()
			}
		}
	}
}

const pageGap = 16

// pageOriginY は、縦リストでページ i の上端がウィンドウ上のどこにあるか（px）を
// 返します。first / offset は list.Position です。
func pageOriginY(doc *giobackend.Document, first, offset, i, winW int) int {
	y := -offset
	for j := first; j < i && j < len(doc.Pages); j++ {
		k := float32(winW) / float32(doc.Pages[j].Width)
		y += int(doc.Pages[j].Height*float64(k)) + pageGap
	}
	return y
}

// layoutSelects は page 番号のページの select に、現在選択中の option のテキストを
// 描き、クリック対象を置きます。ページ座標系（pt）に拡大 k をかけた中で呼ぶこと。
// originX / originY はそのページの左上のウィンドウ座標（px）です。
func (st *browserState) layoutSelects(gtx layout.Context, sh *text.Shaper, page int, k float32, originX, originY int, textM op.CallOp) {
	gtx.Metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
	for _, sw := range st.selects {
		if sw.page != page {
			continue
		}
		c := st.pinShiftedControl(page, sw.ctrl)
		sw.win = image.Rect(
			originX+round(c.X*float64(k)), originY+round(c.Y*float64(k)),
			originX+round((c.X+c.W)*float64(k)), originY+round((c.Y+c.H)*float64(k)))
		sw.vis = true
		r := image.Rect(round(c.X), round(c.Y), round(c.X+c.W), round(c.Y+c.H))
		cs := clip.Rect(r).Push(gtx.Ops)
		tr := op.Offset(r.Min).Push(gtx.Ops)
		// 左の余白（ctrlPadX）と右の矢印の幅は、エンジンの描画と同じ。
		const padX, arrowW = 4, 20
		inner := image.Pt(max(r.Dx()-padX-arrowW, 0), r.Dy())
		label := ""
		if sel := st.checks.Selected(c.Node); len(sel) > 0 {
			label = optionText(sel[0])
		}
		g := gtx
		g.Constraints = layout.Exact(inner)
		o := op.Offset(image.Pt(padX, 0)).Push(gtx.Ops)
		layout.W.Layout(g, func(g layout.Context) layout.Dimensions {
			g.Constraints.Min = image.Point{}
			return widget.Label{MaxLines: 1}.Layout(g, sh, font.Font{}, unit.Sp(c.FontSize), label, textM)
		})
		o.Pop()
		tr.Pop()
		if !form.Disabled(c.Node) {
			sw.click.Add(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
		}
		cs.Pop()
	}
}

var (
	dropBorder = color.NRGBA{R: 0x80, G: 0x80, B: 0x80, A: 0xff}
	dropBG     = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	dropSel    = color.NRGBA{R: 0xcc, G: 0xdd, B: 0xff, A: 0xff}
	dropGray   = color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xff}
)

func colorMaterial(ops *op.Ops, c color.NRGBA) op.CallOp {
	m := op.Record(ops)
	paint.ColorOp{Color: c}.Add(ops)
	return m.Stop()
}

// layoutDropdown は開いている select の option 一覧を、select の下にウィンドウ座標で
// 重ねて描きます。ページの拡大・スクロールの外側（list.Layout の後）で呼ぶこと。
// 下に収まらないときは select の上に出します。
func (st *browserState) layoutDropdown(gtx layout.Context, sh *text.Shaper, k float32) {
	sw := st.open
	if sw == nil || !sw.vis {
		return
	}
	win := gtx.Constraints.Max
	// ページや他の部品へのクリックを止め、外側のクリックで閉じる。
	cs := clip.Rect{Max: win}.Push(gtx.Ops)
	st.dismiss.Add(gtx.Ops)
	cs.Pop()

	g := gtx
	g.Metric = unit.Metric{PxPerDp: 1, PxPerSp: 1}
	fs := sw.ctrl.FontSize * float64(k)
	const pad = 4
	rowH := int(fs*1.5) + 2
	w := max(sw.win.Dx(), 80)
	h := rowH*len(st.rows) + 2
	x, y := sw.win.Min.X, sw.win.Max.Y
	if y+h > win.Y && sw.win.Min.Y-h >= 0 {
		y = sw.win.Min.Y - h
	}
	panel := image.Rect(x, y, x+w, y+h)
	paint.FillShape(gtx.Ops, dropBorder, clip.Rect(panel).Op())
	paint.FillShape(gtx.Ops, dropBG, clip.Rect(panel.Inset(1)).Op())
	black := colorMaterial(gtx.Ops, color.NRGBA{A: 0xff})
	gray := colorMaterial(gtx.Ops, dropGray)
	chosen := map[*dom.Node]bool{}
	for _, o := range st.checks.Selected(sw.ctrl.Node) {
		chosen[o] = true
	}
	for i, r := range st.rows {
		row := image.Rect(x+1, y+1+i*rowH, x+w-1, y+1+(i+1)*rowH)
		disabled := form.OptionDisabled(r.opt)
		if chosen[r.opt] {
			paint.FillShape(gtx.Ops, dropSel, clip.Rect(row).Op())
		}
		m := black
		if disabled {
			m = gray
		}
		rc := clip.Rect(row).Push(gtx.Ops)
		tr := op.Offset(row.Min).Push(gtx.Ops)
		rg := g
		rg.Constraints = layout.Exact(image.Pt(max(row.Dx()-2*pad, 0), row.Dy()))
		o := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
		layout.W.Layout(rg, func(rg layout.Context) layout.Dimensions {
			rg.Constraints.Min = image.Point{}
			return widget.Label{MaxLines: 1}.Layout(rg, sh, font.Font{}, unit.Sp(fs), optionText(r.opt), m)
		})
		o.Pop()
		tr.Pop()
		if !disabled {
			r.click.Add(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
		}
		rc.Pop()
	}
}
