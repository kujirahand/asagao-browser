//go:build browser

package viewer

import (
	"fmt"
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	hlayout "github.com/kujirahand/asagao-browser/internal/layout"
)

// rangeThumbMax はスライダーのつまみの最大直径（pt）です。layout の描画と同じ値です。
const rangeThumbMax = 14.0

// rangeDrag は range 1 つ分のドラッグ状態です。ポインタのタグを兼ねるので、
// 再レイアウトで部品が作り直されても同じものを使い回します。
type rangeDrag struct {
	active bool
	id     pointer.ID // 操作中のポインタ。他のポインタのイベントは無視する
	start  string     // ドラッグ開始時の値。終了時に change を出すかの判定に使う
}

// rangeWidget は <input type=range> のポインタ対象です。
type rangeWidget struct {
	page int
	ctrl hlayout.Control
	drag *rangeDrag
}

// buildRangeWidgets は全ページの Controls から range を集めます。drags は
// ノードごとのドラッグ状態で、文書に残っているノードの分だけを残します。
func buildRangeWidgets(doc *giobackend.Document, drags map[*dom.Node]*rangeDrag) []*rangeWidget {
	var out []*rangeWidget
	seen := map[*dom.Node]bool{}
	for pi, p := range doc.Pages {
		for _, c := range p.Controls {
			if c.Kind != "range" || c.Node == nil || form.Disabled(c.Node) {
				continue
			}
			d := drags[c.Node]
			if d == nil {
				d = new(rangeDrag)
				drags[c.Node] = d
			}
			seen[c.Node] = true
			out = append(out, &rangeWidget{page: pi, ctrl: c, drag: d})
		}
	}
	for n := range drags {
		if !seen[n] {
			delete(drags, n)
		}
	}
	return out
}

// rangeValueAt はコントロール内の水平位置 x（pt。左端が 0）に対応する値を返します。
// w と h はコントロールの幅と高さで、つまみの直径は layout と同じ min(h, 14) です。
// つまみの中心が動ける範囲 [d/2, w-d/2] を 0..1 に対応させます。
func rangeValueAt(spec form.RangeSpec, x, w, h float64) float64 {
	d := math.Min(h, rangeThumbMax)
	frac := 0.0
	if span := w - d; span > 0 {
		frac = math.Min(1, math.Max(0, (x-d/2)/span))
	}
	return spec.Sanitize(spec.Min + frac*(spec.Max-spec.Min))
}

// setRangeValue は x の位置に対応する値を n に書き込み、変わったかを返します。
func setRangeValue(n *dom.Node, x, w, h float64) bool {
	before := form.FormatRangeValue(form.RangeValue(n))
	v := form.FormatRangeValue(rangeValueAt(form.RangeSpecOf(n), x, w, h))
	if n.Attr == nil {
		n.Attr = map[string]string{}
	}
	n.Attr["value"] = v
	return v != before
}

// pollRanges は range のポインタ操作（押下・ドラッグ・解放）を処理します。
// 値が変わるたびに input を、操作の終わりに値が変わっていれば change を送り、
// 変更があれば最後に 1 回だけ再レイアウトします。
func (st *browserState) pollRanges(gtx layout.Context) {
	changed := false
	dispatch := func(typ string, n *dom.Node) {
		if st.page.parsed != nil {
			st.page.parsed.Session.DispatchEvent(typ, n)
		}
	}
	for _, w := range st.ranges {
		n := w.ctrl.Node
		for {
			ev, ok := gtx.Event(pointer.Filter{
				Target: w.drag,
				Kinds:  pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
			})
			if !ok {
				break
			}
			pe, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			x := float64(pe.Position.X) - w.ctrl.X
			switch pe.Kind {
			case pointer.Press:
				if pe.Source == pointer.Mouse && !pe.Buttons.Contain(pointer.ButtonPrimary) {
					continue
				}
				if w.drag.active {
					continue // 別のポインタが操作中
				}
				w.drag.active = true
				w.drag.id = pe.PointerID
				w.drag.start = form.FormatRangeValue(form.RangeValue(n))
				// 領域の外へ出ても Drag / Release が届くようポインタを掴む。
				gtx.Execute(pointer.GrabCmd{Tag: w.drag, ID: pe.PointerID})
				fallthrough
			case pointer.Drag:
				if !w.drag.active || pe.PointerID != w.drag.id {
					continue
				}
				if setRangeValue(n, x, w.ctrl.W, w.ctrl.H) {
					fmt.Printf("RANGE name=%q value=%s\n", n.Attr["name"], n.Attr["value"])
					changed = true
					dispatch("input", n)
				}
			case pointer.Release:
				if !w.drag.active || pe.PointerID != w.drag.id {
					continue
				}
				w.drag.active = false
				if form.FormatRangeValue(form.RangeValue(n)) != w.drag.start {
					dispatch("change", n)
				}
			case pointer.Cancel:
				// 中断時は change を送らず、ドラッグ状態だけを解く。
				if w.drag.active && pe.PointerID == w.drag.id {
					w.drag.active = false
				}
			}
		}
	}
	if changed {
		st.relayout()
	}
}

// layoutRanges は page 番号のページの range にポインタ対象を置きます。
// ページ座標系（pt）に拡大をかけた中で呼ぶこと。このため、イベントの位置も
// ページ座標（pt）で届きます。
func (st *browserState) layoutRanges(gtx layout.Context, page int) {
	for _, w := range st.ranges {
		if w.page != page {
			continue
		}
		ct := st.pinShiftedControl(page, w.ctrl)
		r := image.Rect(round(ct.X), round(ct.Y), round(ct.X+ct.W), round(ct.Y+ct.H))
		cs := clip.Rect(r).Push(gtx.Ops)
		event.Op(gtx.Ops, w.drag)
		pointer.CursorPointer.Add(gtx.Ops)
		cs.Pop()
	}
}
