package layout

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
)

// inlineSVGSource adapts the SVG subtree to the image pipeline while keeping
// the original DOM node for selectors, hit testing, and layout source data.
// The serialization is memoized per layouter (Issue #658): measuring passes
// size the same <svg> again and again, and the output depends only on the
// subtree and the computed styles, both fixed while a layouter lives.
func (l *layouter) inlineSVGSource(root *dom.Node) string {
	if src, ok := l.svgMemo[root]; ok {
		loadprofile.Count("layout.inlineSVGHit")
		return src
	}
	loadprofile.Count("layout.inlineSVG")
	src := l.inlineSVGSourceBuild(root)
	if l.svgMemo == nil {
		l.svgMemo = make(map[*dom.Node]string)
	}
	// A failed build returns "" and is memoized too: the failure is just
	// as deterministic (same subtree, same styles) as a success.
	l.svgMemo[root] = src
	return src
}

// svgColorHex formats a computed color the way the existing currentColor
// attribute handling did: an opaque #rrggbb value.
func svgColorHex(c css.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", int(c.R*255+0.5), int(c.G*255+0.5), int(c.B*255+0.5))
}

// svgPaintAttr renders a computed fill or stroke paint as an SVG
// attribute value, resolving currentColor against the element's own
// color. It also returns the paint color's alpha (1 when the paint
// has no color or is opaque), so the caller can fold it into the
// matching opacity attribute.
func svgPaintAttr(p *css.SVGPaint, st *css.Style) (string, float64, bool) {
	if p == nil {
		return "", 1, false
	}
	if p.None {
		return "none", 1, true
	}
	if p.URL != "" {
		if p.Color != nil {
			return p.URL + " " + svgPaintColorHex(*p.Color, st), p.Color.Alpha(), true
		}
		return p.URL, 1, true
	}
	if p.Color != nil {
		return svgPaintColorHex(*p.Color, st), p.Color.Alpha(), true
	}
	return "", 1, false
}

// svgPaintColorHex resolves a paint color (currentColor takes the
// element's computed color) and formats it as #rrggbb.
func svgPaintColorHex(c css.Color, st *css.Style) string {
	if c.IsCurrentColor() {
		c = st.Color
	}
	return svgColorHex(c)
}

// svgOpacity formats an opacity value for an SVG attribute.
func svgOpacity(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// svgPresentationAttrs returns the SVG presentation attributes implied
// by the element's computed style (Issue #823): the fill / stroke
// family of properties. Stylesheet and style-attribute declarations
// reach the serialized SVG only through here, because the rasterizer
// behind the image pipeline never sees the page's stylesheets. In SVG
// these properties inherit, and the computed style already carries the
// inherited values, so every element gets its own effective values.
func (l *layouter) svgPresentationAttrs(n *dom.Node) map[string]string {
	st := l.styles.Style(n)
	if st == nil {
		return nil
	}
	out := map[string]string{}
	if v, alpha, ok := svgPaintAttr(st.Fill, st); ok {
		out["fill"] = v
		if st.FillOpacity == nil && alpha < 1 {
			out["fill-opacity"] = svgOpacity(alpha)
		}
	}
	if v, alpha, ok := svgPaintAttr(st.Stroke, st); ok {
		out["stroke"] = v
		if st.StrokeOpacity == nil && alpha < 1 {
			out["stroke-opacity"] = svgOpacity(alpha)
		}
	}
	if st.FillOpacity != nil {
		out["fill-opacity"] = svgOpacity(*st.FillOpacity)
	}
	if st.StrokeOpacity != nil {
		out["stroke-opacity"] = svgOpacity(*st.StrokeOpacity)
	}
	if st.StrokeWidth != nil {
		lw := *st.StrokeWidth
		if lw.Unit == css.UnitPercent {
			out["stroke-width"] = svgOpacity(lw.Value) + "%"
		} else {
			// Lengths resolve to points; SVG user units here are
			// pixels (1px = 0.75pt in this engine), so convert back.
			pt := lw.ResolveVP(l.vp, st.FontSize.Value, st.RemBase(), 0)
			out["stroke-width"] = svgOpacity(pt / 0.75)
		}
	}
	if st.StrokeLinecap != "" {
		out["stroke-linecap"] = st.StrokeLinecap
	}
	if st.StrokeLinejoin != "" {
		out["stroke-linejoin"] = st.StrokeLinejoin
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (l *layouter) inlineSVGSourceBuild(root *dom.Node) string {
	var svg bytes.Buffer
	enc := xml.NewEncoder(&svg)
	var write func(*dom.Node) error
	write = func(n *dom.Node) error {
		if n.IsText() {
			return enc.EncodeToken(xml.CharData(n.Text))
		}
		element := xml.StartElement{Name: xml.Name{Local: n.Tag}}
		if n == root {
			element.Attr = append(element.Attr, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: "http://www.w3.org/2000/svg"})
		}
		attrs := make(map[string]string, len(n.Attr))
		for key, value := range n.Attr {
			switch key {
			case "xmlns":
				continue
			case "viewbox":
				key = "viewBox"
			case "preserveaspectratio":
				key = "preserveAspectRatio"
			case "gradientunits":
				key = "gradientUnits"
			case "gradienttransform":
				key = "gradientTransform"
			case "fill", "stroke", "stop-color":
				if strings.EqualFold(strings.TrimSpace(value), "currentColor") {
					c := l.styles.Style(n).Color
					value = svgColorHex(c)
				}
			}
			attrs[key] = value
		}
		// CSS wins over presentation attributes: the computed style
		// (stylesheets, then the style attribute, in cascade order)
		// overrides the attributes written above (Issue #823).
		for key, value := range l.svgPresentationAttrs(n) {
			attrs[key] = value
		}
		keys := make([]string, 0, len(attrs))
		for key := range attrs {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			element.Attr = append(element.Attr, xml.Attr{Name: xml.Name{Local: key}, Value: attrs[key]})
		}
		if err := enc.EncodeToken(element); err != nil {
			return err
		}
		for _, child := range n.Children {
			if err := write(child); err != nil {
				return err
			}
		}
		return enc.EncodeToken(element.End())
	}
	if err := write(root); err != nil {
		return ""
	}
	if err := enc.Flush(); err != nil {
		return ""
	}
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg.Bytes())
}
