package layout

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"slices"
	"strings"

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
		keys := make([]string, 0, len(n.Attr))
		for key := range n.Attr {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			value := n.Attr[key]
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
					value = fmt.Sprintf("#%02x%02x%02x", int(c.R*255+0.5), int(c.G*255+0.5), int(c.B*255+0.5))
				}
			}
			element.Attr = append(element.Attr, xml.Attr{Name: xml.Name{Local: key}, Value: value})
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
