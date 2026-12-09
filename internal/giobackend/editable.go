package giobackend

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// addPlaintextEditors leaves layout in charge of an editable box's size and
// decoration. The viewer draws its text through a native editor.
func (d *Document) addPlaintextEditors() {
	if len(d.Pages) != 1 {
		return
	}
	page := d.Pages[0]
	editors := make(map[string]int)
	var visit func(*dom.Node)
	visit = func(n *dom.Node) {
		st := d.styles.Style(n)
		if box, ok := d.boxes[n]; ok && box.Width > 0 && box.Height > 0 &&
			st.Visibility == "visible" && dom.PlaintextEditor(n) {
			width := box.Width
			if parent, ok := d.boxes[n.Parent]; ok {
				width = parent.ClientWidth
			}
			pad := func(side int) float64 {
				return st.Padding[side].ResolveVP(d.styles.Viewport(), st.FontSize.Value, css.RootFontSize, width)
			}
			// The box origin is the border box, while the editor covers the
			// content box: skip the effective border (none/hidden styles
			// have no width, as in layout's boxMetrics) as well as padding.
			border := func(side int) float64 {
				if s := st.BorderStyle[side]; s == "none" || s == "hidden" || s == "" {
					return 0
				}
				return max(0, st.BorderWidth[side].ResolveVP(d.styles.Viewport(), st.FontSize.Value, css.RootFontSize, width))
			}
			top, right, bottom, left := pad(css.Top), pad(css.Right), pad(css.Bottom), pad(css.Left)
			if w, h := box.ClientWidth-left-right, box.ClientHeight-top-bottom; w > 0 && h > 0 {
				editors[dom.NodePath(n)] = len(page.Controls)
				page.Controls = append(page.Controls, layout.Control{
					Node: n, Kind: "contenteditable", X: box.X + border(css.Left) + left, Y: box.Y + border(css.Top) + top,
					W: w, H: h, FontSize: st.FontSize.Value, TextColor: st.Color,
				})
			}
		}
		for _, child := range n.Children {
			if !child.IsText() {
				visit(child)
			}
		}
	}
	if d.DOM.Body != nil {
		visit(d.DOM.Body)
	}
	if len(editors) == 0 {
		return
	}
	items := page.items[:0]
	for _, item := range page.items {
		if text, ok := item.(layout.TextItem); ok {
			if idx, ok := editors[text.Source.Path]; ok {
				c := &page.Controls[idx]
				if c.Baseline == 0 {
					c.Baseline = text.Y - c.Y
					c.Pin = text.Pin
				}
				continue
			}
		}
		items = append(items, item)
	}
	page.items = items
	// items を書き換えたので、帯キャッシュと索引は作り直す。
	page.bands = map[int]*pageBand{}
	page.bandIdx = nil
	page.pinnedIdx = nil
}
