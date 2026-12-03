package rendercmd

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/layout"
)

// f2 formats a coordinate with at most 2 decimals and no trailing zeros.
func f2(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// colorHex formats c as #rrggbb, with @alpha added when it is translucent.
func colorHex(c css.Color) string {
	u := func(v float64) int {
		if math.IsNaN(v) {
			return 0
		}
		return int(math.Round(min(max(v, 0), 1) * 255))
	}
	s := fmt.Sprintf("#%02x%02x%02x", u(c.R), u(c.G), u(c.B))
	if a := c.Alpha(); a < 1 {
		s += "@" + f2(a)
	}
	return s
}

// controlLabel names a form control node as tag#id (or just tag).
func controlLabel(n *dom.Node) string {
	if n == nil {
		return ""
	}
	s := n.Tag
	if id := n.Attr["id"]; id != "" {
		s += "#" + id
	}
	return s
}

// sourceOf returns where in the HTML an item came from; the zero value
// (empty Tag) means unknown.
func sourceOf(it layout.Item) layout.ItemSource {
	switch it := it.(type) {
	case layout.TextItem:
		return it.Source
	case layout.RectItem:
		return it.Source
	case layout.LineItem:
		return it.Source
	case layout.ImageItem:
		return it.Source
	case layout.BackgroundImageItem:
		return it.Source
	case layout.GradientItem:
		return it.Source
	case layout.ClipItem:
		return it.Source
	}
	return layout.ItemSource{}
}

func hasRadius(rx, ry [4]float64) bool { return rx != [4]float64{} && ry != [4]float64{} }

// dumpText lists the drawing items, one line each, as
//
//	[item 0] text x=10 y=20 size=16 color=#000000 "Hello"
//
// With several pages each list starts with a "# page N WxH" line. debug adds
// the form control an item belongs to and, for items with a known origin,
// the source line and element path as " @L<line> <path>" (@L- if the line is
// unknown), followed by " (css: ...)" when a winning CSS declaration is known.
func dumpText(pages []*layout.Page, debug bool) string {
	var sb strings.Builder
	for pi, p := range pages {
		if len(pages) > 1 {
			fmt.Fprintf(&sb, "# page %d %sx%s\n", pi+1, f2(p.Width), f2(p.Height))
		}
		for i, it := range p.Items {
			line := textLine(it, debug)
			if s := sourceOf(it); debug && s.Tag != "" {
				if s.Line > 0 {
					line += fmt.Sprintf(" @L%d %s", s.Line, s.Path)
				} else {
					line += " @L- " + s.Path
				}
				if s.CSS != "" {
					line += " (css: " + s.CSS + ")"
				}
			}
			fmt.Fprintf(&sb, "[item %d] %s\n", i, line)
		}
	}
	return sb.String()
}

func textLine(it layout.Item, debug bool) string {
	box := func(x, y, w, h float64) string {
		return fmt.Sprintf("x=%s y=%s w=%s h=%s", f2(x), f2(y), f2(w), f2(h))
	}
	switch it := it.(type) {
	case layout.TextItem:
		s := fmt.Sprintf("text x=%s y=%s size=%s color=%s", f2(it.X), f2(it.Y), f2(it.Size), colorHex(it.Color))
		if it.Bold {
			s += " bold"
		}
		if it.Italic {
			s += " italic"
		}
		if it.Underline {
			s += " underline"
		}
		if it.LineThrough {
			s += " line-through"
		}
		if debug && it.Control != nil {
			s += " control=" + controlLabel(it.Control)
		}
		return s + " " + strconv.Quote(it.Text)
	case layout.RectItem:
		s := "rect " + box(it.X, it.Y, it.W, it.H)
		if it.Fill != nil {
			s += " fill=" + colorHex(*it.Fill)
		}
		if it.Stroke != nil {
			s += " stroke=" + colorHex(*it.Stroke) + " lw=" + f2(it.LineWidth)
		}
		if hasRadius(it.RadiusX, it.RadiusY) {
			s += fmt.Sprintf(" radius=%s,%s,%s,%s", f2(it.RadiusX[0]), f2(it.RadiusX[1]), f2(it.RadiusX[2]), f2(it.RadiusX[3]))
		}
		if debug && it.Control != nil {
			s += " control=" + controlLabel(it.Control)
		}
		return s
	case layout.LineItem:
		s := fmt.Sprintf("line x1=%s y1=%s x2=%s y2=%s width=%s color=%s", f2(it.X1), f2(it.Y1), f2(it.X2), f2(it.Y2), f2(it.LineWidth), colorHex(it.Color))
		if it.Style != "" && it.Style != "solid" {
			s += " style=" + it.Style
		}
		return s
	case layout.ImageItem:
		return "image " + box(it.X, it.Y, it.W, it.H) + " src=" + strconv.Quote(shortSrc(it.Src))
	case layout.BackgroundImageItem:
		return "background " + box(it.X, it.Y, it.W, it.H) + " src=" + strconv.Quote(shortSrc(it.Src))
	case layout.GradientItem:
		return fmt.Sprintf("gradient %s stops=%d", box(it.X, it.Y, it.W, it.H), len(it.Stops))
	case layout.ClipItem:
		if it.End {
			return "clip-end"
		}
		return "clip " + box(it.X, it.Y, it.W, it.H)
	}
	return fmt.Sprintf("unknown %T", it)
}

// shortSrc cuts a long data: URI so a dump stays readable.
func shortSrc(src string) string {
	if len(src) > 5 && strings.EqualFold(src[:5], "data:") {
		if i := strings.IndexByte(src, ','); i >= 0 && i < 64 {
			return src[:i+1] + "..."
		}
		return "data:..."
	}
	return src
}

// jsonItem is one drawing item in the JSON dump. Geometry fields are
// pointers so a legitimate 0 is written rather than dropped.
type jsonItem struct {
	Index       int          `json:"index"`
	Type        string       `json:"type"`
	X           *float64     `json:"x,omitempty"`
	Y           *float64     `json:"y,omitempty"`
	W           *float64     `json:"w,omitempty"`
	H           *float64     `json:"h,omitempty"`
	X2          *float64     `json:"x2,omitempty"`
	Y2          *float64     `json:"y2,omitempty"`
	Text        string       `json:"text,omitempty"`
	Src         string       `json:"src,omitempty"`
	Size        *float64     `json:"size,omitempty"`
	Color       string       `json:"color,omitempty"`
	Fill        string       `json:"fill,omitempty"`
	Stroke      string       `json:"stroke,omitempty"`
	LineWidth   *float64     `json:"line_width,omitempty"`
	Style       string       `json:"style,omitempty"`
	Bold        bool         `json:"bold,omitempty"`
	Italic      bool         `json:"italic,omitempty"`
	Underline   bool         `json:"underline,omitempty"`
	LineThrough bool         `json:"lineThrough,omitempty"`
	ClipEnd     bool         `json:"clip_end,omitempty"`
	Stops       int          `json:"stops,omitempty"`
	Control     *jsonControl `json:"control,omitempty"`
	Font        string       `json:"font,omitempty"`
	Source      *jsonSource  `json:"source,omitempty"`
}

// jsonSource is the HTML element an item was generated from.
type jsonSource struct {
	Line int    `json:"line,omitempty"`
	Tag  string `json:"tag"`
	ID   string `json:"id,omitempty"`
	Path string `json:"path"`
	CSS  string `json:"css,omitempty"`
}

// jsonControl identifies the form control an item belongs to (debug only).
type jsonControl struct {
	Tag  string `json:"tag"`
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	Type string `json:"type,omitempty"`
}

type jsonPage struct {
	Index  int        `json:"index"`
	Width  float64    `json:"width"`
	Height float64    `json:"height"`
	Items  []jsonItem `json:"items"`
}

func fp(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	v = math.Round(v*100) / 100
	return &v
}

func controlInfo(n *dom.Node) *jsonControl {
	if n == nil {
		return nil
	}
	return &jsonControl{Tag: n.Tag, ID: n.Attr["id"], Name: n.Attr["name"], Type: n.Attr["type"]}
}

// dumpJSON lists the drawing items as {"pages":[{"index","width","height",
// "items":[...]}]}. debug adds the form control and the font family of
// items.
func dumpJSON(pages []*layout.Page, debug bool) ([]byte, error) {
	out := struct {
		Pages []jsonPage `json:"pages"`
	}{Pages: []jsonPage{}}
	for pi, p := range pages {
		jp := jsonPage{Index: pi, Width: p.Width, Height: p.Height, Items: []jsonItem{}}
		for i, it := range p.Items {
			jp.Items = append(jp.Items, jsonOf(i, it, debug))
		}
		out.Pages = append(out.Pages, jp)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func jsonOf(i int, it layout.Item, debug bool) jsonItem {
	j := jsonItem{Index: i}
	switch it := it.(type) {
	case layout.TextItem:
		j.Type = "text"
		j.X, j.Y, j.Size = fp(it.X), fp(it.Y), fp(it.Size)
		j.Text = it.Text
		j.Color = colorHex(it.Color)
		j.Bold, j.Italic, j.Underline, j.LineThrough = it.Bold, it.Italic, it.Underline, it.LineThrough
		if debug {
			j.Control = controlInfo(it.Control)
			if it.Face != nil {
				j.Font = it.Face.FamilyName()
			}
		}
	case layout.RectItem:
		j.Type = "rect"
		j.X, j.Y, j.W, j.H = fp(it.X), fp(it.Y), fp(it.W), fp(it.H)
		if it.Fill != nil {
			j.Fill = colorHex(*it.Fill)
		}
		if it.Stroke != nil {
			j.Stroke = colorHex(*it.Stroke)
			j.LineWidth = fp(it.LineWidth)
		}
		if debug {
			j.Control = controlInfo(it.Control)
		}
	case layout.LineItem:
		j.Type = "line"
		j.X, j.Y, j.X2, j.Y2 = fp(it.X1), fp(it.Y1), fp(it.X2), fp(it.Y2)
		j.LineWidth = fp(it.LineWidth)
		j.Color = colorHex(it.Color)
		if it.Style != "solid" {
			j.Style = it.Style
		}
	case layout.ImageItem:
		j.Type = "image"
		j.X, j.Y, j.W, j.H = fp(it.X), fp(it.Y), fp(it.W), fp(it.H)
		j.Src = shortSrc(it.Src)
	case layout.BackgroundImageItem:
		j.Type = "background"
		j.X, j.Y, j.W, j.H = fp(it.X), fp(it.Y), fp(it.W), fp(it.H)
		j.Src = shortSrc(it.Src)
	case layout.GradientItem:
		j.Type = "gradient"
		j.X, j.Y, j.W, j.H = fp(it.X), fp(it.Y), fp(it.W), fp(it.H)
		j.Stops = len(it.Stops)
	case layout.ClipItem:
		j.Type = "clip"
		if it.End {
			j.ClipEnd = true
		} else {
			j.X, j.Y, j.W, j.H = fp(it.X), fp(it.Y), fp(it.W), fp(it.H)
		}
	default:
		j.Type = "unknown"
	}
	if s := sourceOf(it); s.Tag != "" {
		j.Source = &jsonSource{Line: s.Line, Tag: s.Tag, ID: s.ID, Path: s.Path, CSS: s.CSS}
	}
	return j
}
