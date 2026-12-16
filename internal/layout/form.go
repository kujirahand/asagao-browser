package layout

import (
	"math"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

// ctrlKind classifies a form control for sizing and drawing.
type ctrlKind int

const (
	ctrlText ctrlKind = iota
	ctrlCheckbox
	ctrlRadio
	ctrlButton // submit-like inputs and <button>
	ctrlSelect
	ctrlTextarea
	ctrlProgress
	ctrlMeter
	ctrlRange
)

// ctrlBox is a form control laid out as an inline replaced element. It is
// drawn statically from existing primitives; it cannot be operated.
type ctrlBox struct {
	kind           ctrlKind
	st             *css.Style
	w, h           float64
	ml, mr, mt, mb float64
	base           float64 // baseline offset from the box top, for text-bearing kinds
	icon           *imgBox
	iconNode       *dom.Node
	iconGap        float64  // gap between a button's icon and label; 0 means ctrlIconGap
	label          string   // text shown in a text field, button or select
	lines          []string // textarea content lines
	checked        bool
	hint           bool // label or lines hold a placeholder, drawn in gray
	node           *dom.Node
	frac           float64 // progress/meter: filled fraction, 0..1
	determ         bool    // progress: has a value (determinate)
	level          int     // meter: 0 optimal, 1 suboptimal, 2 sub-suboptimal
	// kindName is the Control.Kind reported for the control.
	kindName string
	// bgOwned is set when a box layout path (the flex/grid item
	// layout, or the positioned layout through the block path)
	// already reserved and paints the element's background color
	// and image in slots before the control's own prims (Issue
	// #827). The control painter must not repaint its background
	// color over that image.
	bgOwned bool
	// flowKids marks a button whose block-level children are flowed
	// inside it (Issue #593). w and h then include the padding and
	// border (extraW, extraH); insL and insT are the offsets of the
	// content box from the border box.
	flowKids       bool
	insL, insT     float64
	extraW, extraH float64

	// maskSt is the style of a button's mask-painted icon child (Issue
	// #637), drawn through maskPrim at maskW x maskH; iconNode is that
	// child. nil when the button has no mask icon.
	maskSt       *css.Style
	maskW, maskH float64
}

var (
	ctrlBorderColor = css.Color{R: 0.45, G: 0.45, B: 0.45, A: 1, HasAlpha: true}
	ctrlDarkColor   = css.Color{R: 0.25, G: 0.25, B: 0.25, A: 1, HasAlpha: true}
	ctrlWhite       = css.Color{R: 1, G: 1, B: 1, A: 1, HasAlpha: true}
	ctrlHintColor   = css.Color{R: 0.55, G: 0.55, B: 0.55, A: 1, HasAlpha: true}

	gaugeTrackColor = css.Color{R: 0.88, G: 0.88, B: 0.88, A: 1, HasAlpha: true}
	progressColor   = css.Color{R: 0.1, G: 0.45, B: 0.85, A: 1, HasAlpha: true}
	meterColors     = [3]css.Color{
		{R: 0.15, G: 0.65, B: 0.3, A: 1, HasAlpha: true},
		{R: 0.85, G: 0.65, B: 0.1, A: 1, HasAlpha: true},
		{R: 0.85, G: 0.25, B: 0.2, A: 1, HasAlpha: true},
	}
)

const (
	ctrlBorderWidth = 0.75
	ctrlPadX        = 4 // left padding of the label inside a field
	// ctrlIconGap separates a button's mask icon from its text label.
	ctrlIconGap = 4
	// ctrlMaskIconSize is the size of a mask icon whose element has no
	// usable width or height and whose mask image has no intrinsic size
	// (20px, the size of the Codex icons).
	ctrlMaskIconSize = 15
)

// attrInt reads a positive integer attribute, or def.
func attrInt(n *dom.Node, name string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(n.Attr[name])); err == nil && v > 0 {
		return v
	}
	return def
}

// attrFloatOK parses the float attribute name of n.
func attrFloatOK(n *dom.Node, name string) (float64, bool) {
	s, ok := n.Attr[name]
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// attrFloat reads a float attribute, or def.
func attrFloat(n *dom.Node, name string, def float64) float64 {
	if v, ok := attrFloatOK(n, name); ok {
		return v
	}
	return def
}

// meterLevel classifies value against the low/high/optimum regions (HTML
// spec): 0 optimal, 1 suboptimal, 2 sub-suboptimal.
func meterLevel(value, low, high, optimum float64) int {
	switch {
	case optimum < low:
		if value < low {
			return 0
		}
		if value <= high {
			return 1
		}
		return 2
	case optimum > high:
		if value > high {
			return 0
		}
		if value >= low {
			return 1
		}
		return 2
	}
	if value >= low && value <= high {
		return 0
	}
	return 1
}

// controlBox sizes the form control n, or returns nil for one that is not
// drawn (input type=hidden). A CSS width or height overrides the default.
func (l *layouter) controlBox(n *dom.Node, st *css.Style, cw float64) *ctrlBox {
	face, fs := l.face(st), st.FontSize.Value
	zero := face.Advance('0', fs)
	fieldH := face.LineAscent(fs) + face.LineDescent(fs) + 6
	bm := l.boxMetrics(st, cw)
	c := &ctrlBox{
		st: st, node: n,
		ml: bm.m[css.Left], mr: bm.m[css.Right],
		mt: bm.m[css.Top], mb: bm.m[css.Bottom],
	}
	switch n.Tag {
	case "input":
		typ := strings.ToLower(strings.TrimSpace(n.Attr["type"]))
		c.kindName = typ
		if typ == "" {
			c.kindName = "text"
		}
		checked := form.Checked(n)
		switch typ {
		case "hidden":
			return nil
		case "checkbox", "radio":
			c.kind, c.checked = ctrlCheckbox, checked
			if typ == "radio" {
				c.kind = ctrlRadio
			}
			c.w, c.h = 10, 10
		case "submit", "reset", "button", "image":
			c.kind = ctrlButton
			switch typ {
			case "submit":
				c.label = "Submit"
			case "reset":
				c.label = "Reset"
			case "image":
				c.label = n.Attr["alt"]
			}
			if v, ok := n.Attr["value"]; ok && typ != "image" {
				c.label = v
			}
			c.w, c.h = l.measureString(st, c.label)+16, fieldH
		case "range":
			c.kind = ctrlRange
			sp := form.RangeSpecOf(n)
			if sp.Max > sp.Min {
				c.frac = (form.RangeValue(n) - sp.Min) / (sp.Max - sp.Min)
			}
			c.w, c.h = 160, 16
		default:
			c.kind = ctrlText
			c.label = form.ControlValue(n)
			if typ == "password" {
				c.label = strings.Repeat("•", len([]rune(c.label)))
			}
			if ph := n.Attr["placeholder"]; c.label == "" && ph != "" {
				c.label, c.hint = ph, true
			}
			c.w, c.h = float64(attrInt(n, "size", 20))*zero+8, fieldH
		}
	case "button":
		c.kindName = "button"
		c.kind = ctrlButton
		if l.buttonFlows(n) {
			l.buttonFlowBox(c, n, st, cw)
			return c
		}
		// An svg/canvas icon child is adopted with or without a label;
		// with a label it sits beside the text (Issue #825). An <img>
		// child is not adopted: it keeps its alt-text semantics in
		// visibleButtonText. A column flex button stacks its contents,
		// so its icon is not adopted as a side-by-side pair.
		if !isFlexDisplay(st.Display) || isRowFlex(st) {
			for _, child := range l.styles.LayoutChildren(n) {
				if child.Tag != "svg" && child.Tag != "canvas" {
					continue
				}
				iconStyle := l.styles.Style(child)
				if iconStyle == nil || iconStyle.Display == "none" || outOfFlow(child, iconStyle) {
					continue
				}
				if icon := l.nodeImageBox(iconStyle, child, "", cw); icon != nil {
					c.icon, c.iconNode = icon, child
					break
				}
			}
		}
		// The label is the button's text outside the adopted icon: an
		// <svg> or <canvas> child's own text (a <desc>, fallback text)
		// belongs to the icon, not to the label.
		c.label = l.visibleButtonTextSkip(n, c.iconNode)
		c.w, c.h = l.measureString(st, c.label)+16, fieldH
		if c.icon != nil {
			c.iconGap = ctrlIconGap
			if isFlexDisplay(st.Display) {
				switch {
				case st.ColumnGap.HasPercent():
					// A percentage gap resolves against the button's
					// own content width (CSS Box Alignment), which is
					// definite only for a CSS width outside intrinsic
					// measurement; otherwise the default gap stays.
					if l.measureDepth == 0 {
						if bw, ok := usedLength(l.vp, st.Width, fs, st.RemBase(), cw, true); ok {
							if g := st.ColumnGap.ResolveVP(l.vp, fs, st.RemBase(), max(0, bw-bm.hExtra())); g > 0 {
								c.iconGap = g
							}
						}
					}
				default:
					if g := l.resolveLen(st, &st.ColumnGap, cw); g > 0 {
						c.iconGap = g
					}
				}
			}
			if strings.TrimSpace(c.label) == "" {
				c.w, c.h = c.icon.w+16, max(fieldH, c.icon.h)
			} else {
				c.w = c.icon.w + c.iconGap + l.measureString(st, c.label) + 16
				c.h = max(fieldH, c.icon.h)
			}
		}
		// A mask-painted icon child is looked for only when no SVG icon
		// was adopted: an SVG icon keeps priority, as before.
		if c.icon == nil {
			l.buttonMaskIcon(c, n, st, cw)
		}
	case "select":
		c.kindName = "select"
		c.kind = ctrlSelect
		c.label = selectedOption(n)
		c.w, c.h = l.measureString(st, c.label)+24, fieldH
	case "progress":
		c.kindName = "progress"
		c.kind = ctrlProgress
		maxV := attrFloat(n, "max", 1)
		if maxV <= 0 {
			maxV = 1
		}
		if v, ok := attrFloatOK(n, "value"); ok {
			c.determ = true
			c.frac = math.Min(1, math.Max(0, v/maxV))
		}
		c.w, c.h = 120, 12
	case "meter":
		c.kindName = "meter"
		c.kind = ctrlMeter
		lo := attrFloat(n, "min", 0)
		hi := attrFloat(n, "max", 1)
		if hi < lo {
			hi = lo
		}
		clamp := func(v float64) float64 { return math.Min(hi, math.Max(lo, v)) }
		value := clamp(attrFloat(n, "value", 0))
		switch {
		case hi > lo:
			c.frac = (value - lo) / (hi - lo)
		case value >= hi:
			c.frac = 1
		}
		low := clamp(attrFloat(n, "low", lo))
		high := clamp(attrFloat(n, "high", hi))
		if low > high {
			low = high
		}
		optimum := clamp(attrFloat(n, "optimum", (lo+hi)/2))
		c.level = meterLevel(value, low, high, optimum)
		c.w, c.h = 120, 12
	case "textarea":
		c.kindName = "textarea"
		c.kind = ctrlTextarea
		v := form.ControlValue(n)
		c.lines = strings.Split(v, "\n")
		if ph := n.Attr["placeholder"]; ph != "" && v == "" {
			c.lines, c.hint = []string{ph}, true
		}
		rows := attrInt(n, "rows", 2)
		c.w = float64(attrInt(n, "cols", 20))*zero + 8
		asc, desc := l.metrics(st)
		c.h = float64(rows)*(asc+desc) + 6
		if len(c.lines) > rows {
			c.lines = c.lines[:rows]
		}
	}
	if w, ok := usedLength(l.vp, st.Width, fs, st.RemBase(), cw, true); ok {
		c.w = w
	}
	cbH, cbOK := l.cbDefHeight()
	if h, ok := usedLength(l.vp, st.Height, fs, st.RemBase(), cbH, cbOK); ok {
		c.h = h
	}
	// min-width / max-width / min-height / max-height (Issue #637).
	// c.w and c.h are the control's total drawn size, and the CSS width
	// and height above are assigned to them as they are, whatever
	// box-sizing says. The limits are applied the same way, as limits
	// on the total size, so that a width and a min-width written
	// together compare like with like. As in clampWidth/clampHeight the
	// max is applied first and the min wins. A percentage width limit
	// is ignored during intrinsic measurement (the percentage is cyclic
	// there, as in sizeImage), and a percentage height limit while the
	// containing block's height is indefinite.
	pctW := l.measureDepth == 0
	limit := func(v *css.Length, base float64, pctOK bool) (float64, bool) {
		if v == nil || (v.HasPercent() && !pctOK) {
			return 0, false
		}
		return max(0, l.resolveLen(st, v, base)), true
	}
	if v, ok := limit(st.MaxWidth, cw, pctW); ok {
		c.w = min(c.w, v)
	}
	if v, ok := limit(st.MinWidth, cw, pctW); ok {
		c.w = max(c.w, v)
	}
	if v, ok := limit(st.MaxHeight, cbH, cbOK); ok {
		c.h = min(c.h, v)
	}
	if v, ok := limit(st.MinHeight, cbH, cbOK); ok {
		c.h = max(c.h, v)
	}
	// Record where the static drawing puts the first line's baseline, so
	// the viewer can align its live editor to the same position
	// (emitControl's middle for text fields, its first-line offset for
	// textareas).
	switch c.kind {
	case ctrlText:
		asc, desc := face.LineAscent(fs), face.LineDescent(fs)
		c.base = c.h/2 + (asc-desc)/2
	case ctrlTextarea:
		a, _ := l.metrics(st)
		c.base = 3 + a
	}
	return c
}

// selectedOption returns the label of the first currently selected option.
func selectedOption(n *dom.Node) string {
	if opts := form.SelectedOptions(n); len(opts) > 0 {
		return nodeText(opts[0])
	}
	return ""
}

// emitDisclosureMarker draws the <summary> marker of details in the left
// padding zone: a downward arrow when it is open, a right-pointing one when
// closed. (cx, cy) is the left edge and vertical center of the first line.
func (l *layouter) emitDisclosureMarker(details *dom.Node, st *css.Style, cx, cy float64) {
	if _, open := details.Attr["open"]; open {
		for i, aw := range []float64{8, 6, 4} {
			l.emit(prim{kind: pHLine, x: cx + 4 - aw/2, y: cy - 2 + float64(i)*1.5, w: aw, lw: 1, color: st.Color})
		}
		return
	}
	for i, ah := range []float64{4, 6, 8} {
		l.emit(prim{kind: pVLine, x: cx + 1 + float64(i)*1.5, y: cy - ah/2, h: ah, lw: 1, color: st.Color})
	}
}

// emitControl draws c with its top-left corner at (x, y).
func (l *layouter) emitControl(c *ctrlBox, x, y float64) {
	st := c.st
	face, fs := l.face(st), st.FontSize.Value
	w, h := c.w, c.h
	frame := func(fill *css.Color) {
		if fill != nil {
			l.emit(prim{kind: pFill, x: x, y: y, w: w, h: h, color: *fill, from: c.node})
		}
		bw, bc := l.ctrlFrameSides(st)
		if b := bw[css.Top]; b > 0 {
			l.emit(prim{kind: pHLine, x: x, y: y + b/2, w: w, lw: b, color: bc[css.Top], from: c.node})
		}
		if b := bw[css.Bottom]; b > 0 {
			l.emit(prim{kind: pHLine, x: x, y: y + h - b/2, w: w, lw: b, color: bc[css.Bottom], from: c.node})
		}
		if b := bw[css.Left]; b > 0 {
			l.emit(prim{kind: pVLine, x: x + b/2, y: y, h: h, lw: b, color: bc[css.Left], from: c.node})
		}
		if b := bw[css.Right]; b > 0 {
			l.emit(prim{kind: pVLine, x: x + w - b/2, y: y, h: h, lw: b, color: bc[css.Right], from: c.node})
		}
	}
	textColor := st.Color
	if c.hint {
		textColor = ctrlHintColor
	}
	label := func(s string, tx, baseline, maxW float64) {
		var runes []rune
		var width float64
		for _, r := range s {
			advance := l.faceForRune(st, r).Measure(string(r), fs)
			if width+advance > maxW {
				break
			}
			runes = append(runes, r)
			width += advance
		}
		for i := 0; i < len(runes); {
			runFace := l.faceForRune(st, runes[i])
			j := i
			var runWidth float64
			for j < len(runes) && l.faceForRune(st, runes[j]) == runFace {
				runWidth += runFace.Measure(string(runes[j]), fs)
				j++
			}
			run := string(runes[i:j])
			if strings.TrimSpace(run) != "" {
				l.emit(prim{kind: pText, x: tx, y: baseline, text: run, size: fs, bold: st.Bold(), italic: st.Italic(),
					face: runFace, color: textColor, node: c.node})
			}
			tx += runWidth
			i = j
		}
	}
	asc, desc := face.LineAscent(fs), face.LineDescent(fs)
	middle := y + h/2 + (asc-desc)/2

	switch c.kind {
	case ctrlProgress, ctrlMeter:
		frame(&gaugeTrackColor)
		bar, fw := progressColor, (w-2)*c.frac
		if c.kind == ctrlMeter {
			bar = meterColors[c.level]
		} else if !c.determ {
			fw = (w - 2) * 0.4
		}
		if fw > 0 && h > 2 {
			l.emit(prim{kind: pFill, x: x + 1, y: y + 1, w: fw, h: h - 2, color: bar, from: c.node})
		}
	case ctrlRange:
		// No frame, so the element's own background shows through.
		if h < 4 {
			break
		}
		d := math.Min(h, 14)
		cx := x + d/2 + c.frac*math.Max(0, w-d)
		r := [4]float64{2, 2, 2, 2}
		ty := y + h/2 - 2
		l.emit(prim{kind: pFill, x: x, y: ty, w: w, h: 4, color: gaugeTrackColor, rx: r, ry: r, from: c.node})
		if fw := math.Min(w, cx-x); fw > 0 {
			l.emit(prim{kind: pFill, x: x, y: ty, w: fw, h: 4, color: progressColor, rx: r, ry: r, from: c.node})
		}
		for i, col := range []css.Color{ctrlBorderColor, ctrlWhite} {
			dd := d - 2*float64(i)
			rr := dd / 2
			rad := [4]float64{rr, rr, rr, rr}
			l.emit(prim{kind: pFill, x: cx - rr, y: y + h/2 - rr, w: dd, h: dd, color: col, rx: rad, ry: rad, from: c.node})
		}
	case ctrlText:
		frame(&ctrlWhite)
		label(c.label, x+ctrlPadX, middle, max(0, w-2*ctrlPadX))
	case ctrlSelect:
		frame(&ctrlWhite)
		const arrowW = 20.0
		label(c.label, x+ctrlPadX, middle, max(0, w-arrowW-ctrlPadX))
		// Three shortening bars stand in for a downward arrow; skipped
		// when the control is too small to hold them.
		if w >= arrowW && h >= 6 {
			for i, aw := range []float64{8, 6, 4} {
				ay := y + h/2 - 2 + float64(i)*1.5
				l.emit(prim{kind: pHLine, x: x + w - 10 - aw/2, y: ay, w: aw, lw: 1, color: ctrlDarkColor, from: c.node})
			}
		}
	case ctrlTextarea:
		frame(&ctrlWhite)
		a, d := l.metrics(st)
		for i, line := range c.lines {
			label(line, x+ctrlPadX, y+3+float64(i)*(a+d)+a, max(0, w-2*ctrlPadX))
		}
	case ctrlButton:
		if c.bgOwned {
			// The box path paints the background color under the
			// background image; repainting it here would cover the
			// image (Issue #827). The frame lines still draw.
			frame(nil)
		} else {
			frame(st.BackgroundColor)
		}
		if c.flowKids {
			l.flowKids(c.node, st, x+c.insL, y+c.insT, max(0, w-c.extraW))
			break
		}
		if icon := c.icon; icon != nil {
			if strings.TrimSpace(c.label) == "" {
				// An icon larger than the button (a percent size or a
				// CSS-sized button) is scaled down to fit, keeping its
				// aspect ratio, like the pair and mask icons.
				ic := *icon
				if ic.w > 0 && ic.h > 0 && (ic.w > w || ic.h > h) {
					if s := min(w/ic.w, h/ic.h); s < 1 {
						ic.w, ic.h = ic.w*s, ic.h*s
					}
				}
				l.emit(ic.primAt(x+(w-ic.w)/2, y+(h-ic.h)/2, c.iconNode))
				break
			}
			// Icon and label are drawn as a centered pair (Issue #825).
			gap := c.iconGap
			if gap <= 0 {
				gap = ctrlIconGap
			}
			// Like the mask icon below, an icon larger than the button
			// (a CSS size or limit shrank the button) is scaled down
			// to fit, keeping its aspect ratio.
			ic := *icon
			if ic.w > 0 && ic.h > 0 && (ic.w > w || ic.h > h) {
				if s := min(w/ic.w, h/ic.h); s < 1 {
					ic.w, ic.h = ic.w*s, ic.h*s
				}
			}
			contentW := ic.w + gap + l.measureString(st, c.label)
			ix := x + max(0, (w-contentW)/2)
			maxW := max(0, x+w-(ix+ic.w+gap))
			if contentW > w {
				// The pair does not fit: it starts at the left padding,
				// like an overlong text label, and the label is cut at
				// the right padding.
				// An icon wider than the padded inside is scaled down to it.
				if inner := w - 2*ctrlPadX; inner > 0 && ic.w > inner {
					s := inner / ic.w
					ic.w, ic.h = ic.w*s, ic.h*s
				}
				ix = x + ctrlPadX
				maxW = max(0, x+w-ctrlPadX-(ix+ic.w+gap))
			}
			l.emit(ic.primAt(ix, y+(h-ic.h)/2, c.iconNode))
			label(c.label, ix+ic.w+gap, middle, maxW)
			break
		}
		if c.maskSt != nil {
			// The mask icon is centered, or leads a text label with the
			// pair centered; it is shrunk to fit inside the button by a
			// single scale factor, keeping its aspect ratio.
			iw, ih := c.maskW, c.maskH
			if iw > 0 && ih > 0 && (iw > w || ih > h) {
				if s := min(w/iw, h/ih); s < 1 {
					iw, ih = iw*s, ih*s
				}
			}
			contentW := iw
			if c.label != "" {
				contentW += ctrlIconGap + l.measureString(st, c.label)
			}
			ix := x + max(0, (w-contentW)/2)
			if p, ok := l.maskPrim(c.maskSt, ix, y+(h-ih)/2, iw, ih, [4]float64{}, [4]float64{}); ok {
				p.from = c.iconNode
				l.emit(p)
			}
			if c.label != "" {
				tx := ix + iw + ctrlIconGap
				label(c.label, tx, middle, max(0, x+w-ctrlPadX-tx))
			}
			break
		}
		tw := l.measureString(st, c.label)
		maxW := max(0, w-2*ctrlPadX)
		if tw > maxW {
			label(c.label, x+ctrlPadX, middle, maxW)
		} else {
			label(c.label, x+(w-tw)/2, middle, maxW)
		}
	case ctrlCheckbox:
		if st.Appearance == "none" {
			l.paintUnstyledControl(c, x, y)
			break
		}
		frame(&ctrlWhite)
		if iw, ih := max(0, w-4), max(0, h-4); c.checked && iw > 0 && ih > 0 {
			l.emit(prim{kind: pFill, x: x + 2, y: y + 2, w: iw, h: ih, color: ctrlDarkColor, node: c.node})
		}
	case ctrlRadio:
		if st.Appearance == "none" {
			l.paintUnstyledControl(c, x, y)
			break
		}
		r := w / 2
		l.emit(prim{kind: pRoundStroke, x: x + ctrlBorderWidth/2, y: y + ctrlBorderWidth/2,
			w: max(0, w-ctrlBorderWidth), h: max(0, h-ctrlBorderWidth), lw: ctrlBorderWidth, color: ctrlBorderColor,
			rx: [4]float64{r, r, r, r}, ry: [4]float64{r, r, r, r}, from: c.node})
		if ir := r / 2; c.checked && ir > 0 && h >= 2*ir {
			l.emit(prim{kind: pFill, x: x + r - ir, y: y + h/2 - ir, w: 2 * ir, h: 2 * ir, color: ctrlDarkColor,
				rx: [4]float64{ir, ir, ir, ir}, ry: [4]float64{ir, ir, ir, ir}, node: c.node})
		}
	}
}

// paintUnstyledControl paints a checkbox or radio with
// appearance:none (Issue #827): no native chrome at all — only the
// element's own background color and the borders the author set
// explicitly, like a plain box. In the inline layout path no box
// background pass runs for a control, so both are emitted here;
// when a box layout path owns the background (c.bgOwned) it has
// already painted them, and nothing is added. The checked state is
// left to author styling (e.g. a :checked rule or a wrapping label),
// as in a browser.
func (l *layouter) paintUnstyledControl(c *ctrlBox, x, y float64) {
	if c.bgOwned {
		return
	}
	st := c.st
	w, h := c.w, c.h
	if st.BackgroundColor != nil && st.BackgroundColor.Alpha() > 0 {
		rx, ry := boxRadii(l.vp, st, w, h)
		l.emit(prim{kind: pFill, x: x, y: y, w: w, h: h, color: *st.BackgroundColor, rx: rx, ry: ry, from: c.node})
	}
	set := false
	for i := 0; i < 4; i++ {
		if st.BorderStyleSet(i) || st.BorderColorSet(i) {
			set = true
		}
	}
	if !set {
		return
	}
	// With at least one side set, ctrlFrameSides is in its author
	// mode: unset or none sides draw nothing.
	bw, bc := l.ctrlFrameSides(st)
	if b := bw[css.Top]; b > 0 {
		l.emit(prim{kind: pHLine, x: x, y: y + b/2, w: w, lw: b, color: bc[css.Top], from: c.node})
	}
	if b := bw[css.Bottom]; b > 0 {
		l.emit(prim{kind: pHLine, x: x, y: y + h - b/2, w: w, lw: b, color: bc[css.Bottom], from: c.node})
	}
	if b := bw[css.Left]; b > 0 {
		l.emit(prim{kind: pVLine, x: x + b/2, y: y, h: h, lw: b, color: bc[css.Left], from: c.node})
	}
	if b := bw[css.Right]; b > 0 {
		l.emit(prim{kind: pVLine, x: x + w - b/2, y: y, h: h, lw: b, color: bc[css.Right], from: c.node})
	}
}

// ctrlFrameSides returns the widths and colors of the four edges of a
// control's frame, indexed css.Top..css.Left; a 0 width draws no line.
// Without an author border (no side has an explicit border style or
// border color, the UA default for controls) each side is the fixed
// frame of ctrlBorderWidth in ctrlBorderColor, as before. Once any side
// has an explicit border style or color, the element's border takes
// over (Issue #637): a side draws only when its style was given
// explicitly and is neither none nor hidden — an explicit `border:
// none` removes the frame, and a color or width on its own draws
// nothing, as in CSS. A drawn side uses its CSS width and, when given,
// its CSS color; an unspecified color stays ctrlBorderColor rather
// than currentColor. A 0 width or a fully transparent color draws
// nothing.
func (l *layouter) ctrlFrameSides(st *css.Style) (ws [4]float64, cols [4]css.Color) {
	author := false
	for i := 0; i < 4; i++ {
		if st.BorderStyleSet(i) || st.BorderColorSet(i) {
			author = true
		}
	}
	for i := 0; i < 4; i++ {
		ws[i], cols[i] = ctrlBorderWidth, ctrlBorderColor
		if !author {
			continue
		}
		if !st.BorderStyleSet(i) {
			ws[i] = 0
			continue
		}
		switch st.BorderStyle[i] {
		case "", "none", "hidden":
			ws[i] = 0
			continue
		default:
			ws[i] = max(0, l.resolveLen(st, &st.BorderWidth[i], 0))
		}
		if st.BorderColorSet(i) {
			cols[i] = st.BorderColor[i]
		}
		if cols[i].Alpha() <= 0 {
			ws[i] = 0
		}
	}
	return ws, cols
}

// buttonMaskIcon adopts the first in-flow child of the <button> n that
// paints through a mask image (maskApplies), such as a Codex icon span,
// as the button's icon (Issue #637). The icon is sized by maskIconSize.
// Without a text label the button wraps the icon in its own CSS padding
// and border (an icon-only button usually sets padding: 0 and a
// min-width); with a label it holds the icon, a gap and the label plus
// the usual 16pt of label padding. The size only ever grows the label
// size computed before; min/max limits apply afterwards in controlBox.
func (l *layouter) buttonMaskIcon(c *ctrlBox, n *dom.Node, st *css.Style, cw float64) {
	for _, child := range n.Children {
		if child.IsText() {
			continue
		}
		ist := l.styles.Style(child)
		if ist == nil || ist.Display == "none" || ist.Position == "absolute" || ist.Position == "fixed" || !maskApplies(ist) {
			continue
		}
		iw, ih := l.maskIconSize(ist, cw)
		c.maskSt, c.iconNode, c.maskW, c.maskH = ist, child, iw, ih
		bm := l.boxMetrics(st, cw)
		w := iw + bm.hExtra()
		if c.label != "" {
			w = iw + ctrlIconGap + l.measureString(st, c.label) + 16
		}
		c.w = max(c.w, w)
		c.h = max(c.h, ih+bm.vExtra())
		return
	}
}

// maskIconSize returns the size of a mask icon element: its own used
// width and height (a percentage width against cw; a percentage height
// is not resolved), a missing one following the mask image's aspect
// ratio; else the mask image's intrinsic size; else ctrlMaskIconSize.
func (l *layouter) maskIconSize(st *css.Style, cw float64) (float64, float64) {
	fs := st.FontSize.Value
	w, haveW := usedLength(l.vp, st.Width, fs, st.RemBase(), cw, true)
	h, haveH := usedLength(l.vp, st.Height, fs, st.RemBase(), 0, false)
	if !haveW || !haveH {
		if _, info := l.loadImage(st.MaskImage); info != nil && info.ok && info.w > 0 && info.h > 0 {
			iw, ih := float64(info.w)*0.75, float64(info.h)*0.75
			switch {
			case haveW:
				h, haveH = w*ih/iw, true
			case haveH:
				w, haveW = h*iw/ih, true
			default:
				w, h, haveW, haveH = iw, ih, true, true
			}
		}
	}
	if !haveW {
		w = ctrlMaskIconSize
	}
	if !haveH {
		h = ctrlMaskIconSize
	}
	return w, h
}

// buttonFlowBox sizes c, the control of a <button> that has in-flow
// block-level children (buttonFlows), from the layout of those children
// rather than from a text label (Issue #593). The width is the children's
// intrinsic width (or the CSS width) plus the button's padding and border;
// the height is the children's height at that width, measured by flowing
// them in a scratch pass, plus padding and border, unless a CSS height
// overrides it. The button stays a control: it keeps its frame and is
// registered in Page.Controls, and emitControl flows the children inside
// its content box. Content is not vertically centered.
func (l *layouter) buttonFlowBox(c *ctrlBox, n *dom.Node, st *css.Style, cw float64) {
	bm := l.boxMetrics(st, cw)
	fs := st.FontSize.Value
	c.flowKids = true
	c.insL, c.insT = bm.b[css.Left]+bm.p[css.Left], bm.b[css.Top]+bm.p[css.Top]
	c.extraW = bm.hExtra()
	c.extraH = bm.b[css.Top] + bm.p[css.Top] + bm.p[css.Bottom] + bm.b[css.Bottom]
	// A CSS width sizes the whole control box, as for every other
	// control (see the overrides at the end of controlBox); without
	// one, the box shrink-wraps the children's intrinsic width.
	kidW, totalW := 0.0, 0.0
	if w, ok := usedLength(l.vp, st.Width, fs, st.RemBase(), cw, true); ok {
		totalW = w
		kidW = max(0, w-c.extraW)
	} else {
		// A control box always measures as an atomic control box.
		mn, mx := l.contentWidths(n, st, cw)
		kidW = mx
		if avail := cw - bm.m[css.Left] - bm.m[css.Right] - c.extraW; cw > 0 && kidW > avail {
			kidW = max(mn, avail)
		}
		kidW = l.clampWidth(st, kidW, bm, cw)
		totalW = kidW + c.extraW
	}
	c.w = totalW
	var kidH float64
	l.scratch(func() { kidH = l.flowKids(n, st, 0, 0, kidW) })
	c.h = kidH + c.extraH
	cbH, cbOK := l.cbDefHeight()
	if h, ok := usedLength(l.vp, st.Height, fs, st.RemBase(), cbH, cbOK); ok {
		c.h = h
	}
}

// flowKids lays out the children of n as block content in a box whose
// content area starts at (x, y) and is w wide, and returns the end y.
// Floats are contained, as for a flex item.
func (l *layouter) flowKids(n *dom.Node, st *css.Style, x, y, w float64) float64 {
	savedFloats := l.floats
	l.floats = nil
	end, _ := l.flow(n, st, x, y, w)
	l.floats = savedFloats
	return end
}

// visibleButtonText is nodeText for a <button> label, minus the
// subtrees that take no part in its intrinsic size: display:none and
// out-of-flow (absolute/fixed) descendants such as the visually-hidden
// label next to an icon. Unavailable <img> elements with no definite
// width contribute their alt text in document order (Issue #438).
func (l *layouter) visibleButtonText(n *dom.Node) string {
	return l.visibleButtonTextSkip(n, nil)
}

// visibleButtonTextSkip is visibleButtonText with the subtree rooted
// at skip (the button's adopted icon, Issue #825) left out: the icon's
// own text is part of the picture, not of the label.
func (l *layouter) visibleButtonTextSkip(n, skip *dom.Node) string {
	var b strings.Builder
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if n == skip {
			return
		}
		if n.IsText() {
			b.WriteString(n.Text)
			return
		}
		if n.Tag == "img" {
			if alt := strings.TrimSpace(n.Attr["alt"]); alt != "" {
				if st := l.styles.Style(n); st == nil || st.Width == nil {
					src := strings.TrimSpace(n.Attr["src"])
					if src == "" {
						b.WriteString(alt)
					} else if _, info := l.loadImage(src); !info.ok {
						b.WriteString(alt)
					}
				}
			}
			return
		}
		for _, c := range n.Children {
			if !c.IsText() {
				if st := l.styles.Style(c); st != nil &&
					(st.Display == "none" || st.Position == "absolute" || st.Position == "fixed") {
					continue
				}
			}
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
