package pagesetup

import (
	"fmt"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/layout"
	"github.com/kujirahand/asagao-browser/internal/text"
)

// CSS margin box work is replicated every time a physical page is
// emitted. Bound that amplification separately from document flow.
const maxPrintMarginWork = 4 << 20

// AddPrintBands paints author margin boxes and the explicit conversion
// header/footer. The explicit title bands win on their corresponding edge.
func AddPrintBands(pages []*layout.Page, fonts *text.FontSet, opts *Spec, defaultMargins [4]float64, styles *css.Computed, title string) error {
	type setup struct {
		rule    css.Page
		spec    *Spec
		margins [4]float64
		work    int
	}
	byName := make(map[string]setup)
	for _, p := range pages {
		if _, ok := byName[p.Name]; ok {
			continue
		}
		r := styles.PageRule(p.Name)
		m := defaultMargins
		if _, ok := styles.NamedPages[p.Name]; ok {
			m = ResolveMargins(opts, r)
		}
		byName[p.Name] = setup{rule: r, margins: m, spec: opts.WithMargins(m), work: r.MarginBoxWork()}
	}
	budget := maxPrintMarginWork
	for _, p := range pages {
		w := byName[p.Name].work
		if w > budget {
			return fmt.Errorf("html2pdf: print margin box work exceeds %d bytes", maxPrintMarginWork)
		}
		budget -= w
	}
	addBands(pages, fonts, opts, title, func(p *layout.Page) *Spec { return byName[p.Name].spec })
	for i, p := range pages {
		s := byName[p.Name]
		addCSSMarginBoxes(p, fonts, opts, s.rule.MarginBoxes(i+1, len(pages)), s.margins)
	}
	return nil
}

type marginRect struct {
	x, y, w, h           float64
	horizontal, vertical int // 0 start, 1 middle, 2 end
}

func addCSSMarginBoxes(p *layout.Page, fonts *text.FontSet, opts *Spec, boxes []css.MarginBox, m [4]float64) {
	if len(boxes) == 0 {
		return
	}
	m[css.Top] = BandMargin(m[css.Top], opts.Header)
	m[css.Bottom] = BandMargin(m[css.Bottom], opts.Footer)
	scale := p.Scale
	if scale <= 0 {
		scale = 1
	}
	for i := range m {
		m[i] /= scale
	}
	pw, ph := p.Width/scale, p.Height/scale
	active := map[string]bool{}
	for _, b := range boxes {
		active[b.Position] = true
	}
	for _, b := range boxes {
		if opts.Header != "" && strings.HasPrefix(b.Position, "top-") || opts.Footer != "" && strings.HasPrefix(b.Position, "bottom-") {
			continue
		}
		r := marginSlot(b.Position, pw, ph, m, active)
		if r.w <= 0 || r.h <= 0 || b.Style.FontSize.Value <= 0 {
			continue
		}
		appendMarginText(p, fonts, b, r)
	}
}

// marginSlot approximates flexible margin-box sizing by sharing a strip
// among occupied neighbors, preserving the center slot's page alignment.
func marginSlot(pos string, w, h float64, m [4]float64, active map[string]bool) marginRect {
	t, r, b, l := m[css.Top], m[css.Right], m[css.Bottom], m[css.Left]
	cw, ch := w-l-r, h-t-b
	switch pos {
	case "top-left-corner":
		return marginRect{0, 0, l, t, 1, 1}
	case "top-right-corner":
		return marginRect{w - r, 0, r, t, 1, 1}
	case "bottom-left-corner":
		return marginRect{0, h - b, l, b, 1, 1}
	case "bottom-right-corner":
		return marginRect{w - r, h - b, r, b, 1, 1}
	}
	side, along, _ := strings.Cut(pos, "-")
	switch side {
	case "top", "bottom":
		start, width, align := stripSlot(side+"-left", side+"-center", side+"-right", pos, cw, active)
		if side == "top" {
			return marginRect{l + start, 0, width, t, align, 1}
		}
		return marginRect{l + start, h - b, width, b, align, 1}
	case "left", "right":
		start, height, align := stripSlot(side+"-top", side+"-middle", side+"-bottom", pos, ch, active)
		if along == "middle" {
			align = 1
		}
		if side == "left" {
			return marginRect{0, t + start, l, height, 1, align}
		}
		return marginRect{w - r, t + start, r, height, 1, align}
	}
	return marginRect{}
}

func stripSlot(left, center, right, pos string, available float64, active map[string]bool) (start, size float64, align int) {
	if active[center] && (active[left] || active[right]) {
		third := available / 3
		switch pos {
		case left:
			return 0, third, 0
		case center:
			return third, third, 1
		default:
			return 2 * third, third, 2
		}
	}
	if active[left] && active[right] {
		if pos == left {
			return 0, available / 2, 0
		}
		return available / 2, available / 2, 2
	}
	switch pos {
	case left:
		return 0, available, 0
	case center:
		return 0, available, 1
	default:
		return 0, available, 2
	}
}

func appendMarginText(p *layout.Page, fonts *text.FontSet, box css.MarginBox, r marginRect) {
	st := box.Style
	fs := st.FontSize.Value
	bold, italic := st.Bold(), st.Italic()
	base := p.MarginFace(fonts, st)
	type run struct {
		face *text.Face
		text strings.Builder
	}
	var runs []*run
	var width float64
	ascent, descent := base.Ascent(fs), base.Descent(fs)
	for _, ch := range strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(box.Text) {
		f := base
		if fb := fonts.FallbackFor(base, ch, bold); fb != nil {
			f = fb
		}
		if len(runs) == 0 || runs[len(runs)-1].face != f {
			runs = append(runs, &run{face: f})
		}
		runs[len(runs)-1].text.WriteRune(ch)
		ascent, descent = max(ascent, f.Ascent(fs)), max(descent, f.Descent(fs))
	}
	for _, run := range runs {
		width += run.face.Measure(run.text.String(), fs)
	}
	// The supported style's initial text-align is left. The named margin
	// boxes have their own defaults, so MarginBoxes leaves an unspecified
	// text-align empty.
	switch st.TextAlign {
	case "left":
		r.horizontal = 0
	case "center":
		r.horizontal = 1
	case "right":
		r.horizontal = 2
	}
	x := r.x + float64(r.horizontal)*max(0, r.w-width)/2
	y := r.y + ascent + float64(r.vertical)*max(0, r.h-ascent-descent)/2
	p.Items = append(p.Items, layout.ClipItem{X: r.x, Y: r.y, W: r.w, H: r.h})
	for _, run := range runs {
		value := run.text.String()
		p.Items = append(p.Items, layout.TextItem{Text: value, X: x, Y: y, Size: fs, Face: run.face, Color: st.Color, Bold: bold, Italic: italic, Unselectable: true})
		x += run.face.Measure(value, fs)
	}
	p.Items = append(p.Items, layout.ClipItem{End: true})
}
