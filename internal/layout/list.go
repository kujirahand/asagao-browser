package layout

import (
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

type markerKind int

const (
	markerText markerKind = iota
	markerShape
	markerImage
)

type marker struct {
	kind  markerKind
	shape string // "disc", "circle", "square"
	text  string
	img   *imgBox
	st    *css.Style
	node  *dom.Node // the list item the marker belongs to
	x, w  float64
}

func markerShapeSize(fs float64) float64 {
	return max(fs*0.36, 2.5)
}

func markerShapeGap(fs float64) float64 {
	return max(fs*0.45, 3.0)
}

func (l *layouter) newMarker(n *dom.Node, st *css.Style, x float64) *marker {
	fs := st.FontSize.Value
	if st.ListStyleImage != "" {
		if path, info := l.loadImage(st.ListStyleImage); info.ok && info.w > 0 && info.h > 0 {
			iw, ih := float64(info.w)*0.75, float64(info.h)*0.75
			gap := markerShapeGap(fs)
			return &marker{
				node: n,
				kind: markerImage,
				img:  &imgBox{path: path, dir: l.opt.BaseDir, w: iw, h: ih},
				st:   st,
				x:    x,
				w:    iw + gap,
			}
		}
		// Image failed to load: fall back to list-style-type.
	}
	if !st.ListStyleString {
		switch st.ListStyleType {
		case "none":
			return nil
		case "disc", "circle", "square":
			d := markerShapeSize(fs)
			gap := markerShapeGap(fs)
			return &marker{
				node:  n,
				kind:  markerShape,
				shape: st.ListStyleType,
				st:    st,
				x:     x,
				w:     d + gap,
			}
		}
	}
	var s string
	if st.ListStyleString {
		s = st.ListStyleType
	} else {
		s = formatListCounter(st.ListStyleType, l.listItemValue(n))
	}
	if s == "" {
		return nil
	}
	return &marker{
		node: n,
		kind: markerText,
		text: s,
		st:   st,
		x:    x,
		w:    l.measureString(st, s),
	}
}

// measureString measures s using per-rune font fallback, matching how
// emitMarkerText draws it.
func (l *layouter) measureString(st *css.Style, s string) float64 {
	fs := st.FontSize.Value
	var w float64
	for _, r := range s {
		w += l.faceForRune(st, r).Measure(string(r), fs)
	}
	return w
}

// stampMarker records the list item as the source of the marker's
// primitives from start on, so that hiding the item hides them too.
func (l *layouter) stampMarker(m *marker, start int) {
	for i := start; i < len(l.prims); i++ {
		l.prims[i].from = m.node
	}
}

// emitOutsideMarker draws an outside list marker aligned with baseline.
func (l *layouter) emitOutsideMarker(m *marker, baseline float64) {
	defer l.stampMarker(m, len(l.prims))
	switch m.kind {
	case markerShape:
		l.emitMarkerShape(m, m.x-m.w, baseline)
	case markerImage:
		l.emit(m.img.primAt(m.x-m.w, baseline-m.img.h, nil))
	case markerText:
		l.emitMarkerText(m, m.x-m.w, baseline)
	}
}

// emitInsideMarker draws an inside shape or image marker at (x, baseline).
func (l *layouter) emitInsideMarker(m *marker, x, baseline float64) {
	defer l.stampMarker(m, len(l.prims))
	switch m.kind {
	case markerShape:
		l.emitMarkerShape(m, x, baseline)
	case markerImage:
		l.emit(m.img.primAt(x, baseline-m.img.h, nil))
	}
}

func (l *layouter) emitMarkerShape(m *marker, x, baseline float64) {
	fs := m.st.FontSize.Value
	d := markerShapeSize(fs)
	asc := l.face(m.st).LineAscent(fs)
	cy := baseline - asc*0.38
	top := cy - d/2
	switch m.shape {
	case "disc":
		r := d / 2
		l.emit(prim{
			kind: pFill, x: x, y: top, w: d, h: d, color: m.st.Color,
			rx: [4]float64{r, r, r, r}, ry: [4]float64{r, r, r, r},
		})
	case "circle":
		lw := max(fs*0.075, 0.75)
		inner := max(d-lw, 0.5)
		r := inner / 2
		l.emit(prim{
			kind: pRoundStroke, x: x + lw/2, y: top + lw/2, w: inner, h: inner,
			lw: lw, color: m.st.Color,
			rx: [4]float64{r, r, r, r}, ry: [4]float64{r, r, r, r},
		})
	case "square":
		l.emit(prim{kind: pFill, x: x, y: top, w: d, h: d, color: m.st.Color})
	}
}

func (l *layouter) emitMarkerText(m *marker, x, baseline float64) {
	runes := []rune(m.text)
	fs := m.st.FontSize.Value
	cx := x
	for i := 0; i < len(runes); {
		face := l.faceForRune(m.st, runes[i])
		var sb strings.Builder
		var w float64
		j := i
		for j < len(runes) && l.faceForRune(m.st, runes[j]) == face {
			sb.WriteRune(runes[j])
			w += face.Measure(string(runes[j]), fs)
			j++
		}
		s := sb.String()
		if strings.TrimSpace(s) != "" {
			l.emit(prim{
				kind: pText, x: cx, y: baseline, text: s, size: fs,
				bold: m.st.Bold(), italic: m.st.Italic(), face: face, color: m.st.Color,
			})
		}
		cx += w
		i = j
	}
}

// insideMarkerSegs converts an inside marker into inline segments to prepend
// to the list item's first inline run.
func insideMarkerSegs(m *marker) []seg {
	if m == nil {
		return nil
	}
	if m.kind == markerText {
		return []seg{{kind: segText, text: m.text, st: m.st}}
	}
	return []seg{{kind: segMarker, marker: m, st: m.st}}
}

// listItemValue returns the ordinal value of list item n within its parent.
// Supports <ol start>, <ol reversed>, and <li value>.
func (l *layouter) listItemValue(n *dom.Node) int {
	p := n.Parent
	if p == nil {
		if v, ok := parseHTMLInt(n.Attr["value"]); ok {
			return v
		}
		return 1
	}
	isOL := p.Tag == "ol"
	_, rev := p.Attr["reversed"]
	rev = isOL && rev

	// Count list-item children when reversed without an explicit start.
	start := 1
	hasStart := false
	if isOL {
		if v, ok := parseHTMLInt(p.Attr["start"]); ok {
			start = v
			hasStart = true
		}
	}
	if rev && !hasStart {
		count := 0
		for _, c := range p.Children {
			if !c.IsText() && l.styles.Style(c).Display == "list-item" {
				count++
			}
		}
		start = count
	}

	step := 1
	if rev {
		step = -1
	}
	cur := start - step
	for _, c := range p.Children {
		if c.IsText() {
			continue
		}
		if l.styles.Style(c).Display != "list-item" {
			continue
		}
		if v, ok := parseHTMLInt(c.Attr["value"]); ok {
			cur = v
		} else {
			cur += step
		}
		if c == n {
			return cur
		}
	}
	return 1
}

// parseHTMLInt parses an HTML signed integer attribute (such as ol[start] or
// li[value]): leading ASCII whitespace, optional '+' or '-', and decimal digits.
func parseHTMLInt(s string) (int, bool) {
	s = strings.TrimLeft(s, " \t\n\r\f")
	if s == "" {
		return 0, false
	}
	neg := false
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		neg = true
		s = s[1:]
	}
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	v, err := strconv.Atoi(s[:end])
	if err != nil {
		return 0, false
	}
	if neg {
		v = -v
	}
	return v, true
}

// formatListCounter formats ordinal n according to a CSS list-style-type
// counter style keyword, including its standard suffix.
func formatListCounter(style string, n int) string {
	switch style {
	case "decimal":
		return strconv.Itoa(n) + ". "
	case "decimal-leading-zero":
		if n >= 0 && n <= 9 {
			return "0" + strconv.Itoa(n) + ". "
		}
		if n >= -9 && n <= -1 {
			return "-0" + strconv.Itoa(-n) + ". "
		}
		return strconv.Itoa(n) + ". "
	case "lower-alpha", "lower-latin":
		if n >= 1 {
			return formatBijective(n, lowerAlpha) + ". "
		}
		return strconv.Itoa(n) + ". "
	case "upper-alpha", "upper-latin":
		if n >= 1 {
			return formatBijective(n, upperAlpha) + ". "
		}
		return strconv.Itoa(n) + ". "
	case "lower-roman":
		if n >= 1 && n <= 3999 {
			return strings.ToLower(formatRoman(n)) + ". "
		}
		return strconv.Itoa(n) + ". "
	case "upper-roman":
		if n >= 1 && n <= 3999 {
			return formatRoman(n) + ". "
		}
		return strconv.Itoa(n) + ". "
	case "lower-greek":
		if n >= 1 {
			return formatBijective(n, lowerGreek) + ". "
		}
		return strconv.Itoa(n) + ". "
	case "cjk-decimal":
		return formatCJKDecimal(n) + "、"
	case "hiragana":
		if n >= 1 {
			return formatBijective(n, hiraganaSymbols) + "、"
		}
		return strconv.Itoa(n) + "、"
	case "katakana":
		if n >= 1 {
			return formatBijective(n, katakanaSymbols) + "、"
		}
		return strconv.Itoa(n) + "、"
	case "hiragana-iroha":
		if n >= 1 {
			return formatBijective(n, hiraganaIroha) + "、"
		}
		return strconv.Itoa(n) + "、"
	case "katakana-iroha":
		if n >= 1 {
			return formatBijective(n, katakanaIroha) + "、"
		}
		return strconv.Itoa(n) + "、"
	case "japanese-informal":
		return formatJapanese(n, false) + "、"
	case "japanese-formal":
		return formatJapanese(n, true) + "、"
	default:
		return strconv.Itoa(n) + ". "
	}
}

var (
	lowerAlpha      = []rune("abcdefghijklmnopqrstuvwxyz")
	upperAlpha      = []rune("ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	lowerGreek      = []rune("αβγδεζηθικλμνξοπρστυφχψω")
	cjkDigits       = []rune("〇一二三四五六七八九")
	hiraganaSymbols = []rune("あいうえおかきくけこさしすせそたちつてとなにぬねのはひふへほまみむめもやゆよらりるれろわゐゑをん")
	katakanaSymbols = []rune("アイウエオカキクケコサシスセソタチツテトナニヌネノハヒフヘホマミムメモヤユヨラリルレロワヰヱヲン")
	hiraganaIroha   = []rune("いろはにほへとちりぬるをわかよたれそつねならむうゐのおくやまけふこえてあさきゆめみしゑひもせす")
	katakanaIroha   = []rune("イロハニホヘトチリヌルヲワカヨタレソツネナラムウヰノオクヤマケフコエテアサキユメミシヱヒモセス")
)

// formatBijective formats positive integer n in CSS alphabetic counter system
// (bijective base-len(syms)).
func formatBijective(n int, syms []rune) string {
	base := len(syms)
	var rev []rune
	for n > 0 {
		n--
		rev = append(rev, syms[n%base])
		n /= base
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return string(rev)
}

func formatRoman(n int) string {
	vals := [...]int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := [...]string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var sb strings.Builder
	for i, v := range vals {
		for n >= v {
			sb.WriteString(syms[i])
			n -= v
		}
	}
	return sb.String()
}

func formatCJKDecimal(n int) string {
	if n == 0 {
		return string(cjkDigits[0])
	}
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.Itoa(n)
	var sb strings.Builder
	if neg {
		sb.WriteRune('-')
	}
	for i := 0; i < len(s); i++ {
		sb.WriteRune(cjkDigits[s[i]-'0'])
	}
	return sb.String()
}

// formatJapanese formats n in CSS japanese-informal or japanese-formal
// (-9999..9999), falling back to cjk-decimal outside that range.
func formatJapanese(n int, formal bool) string {
	if n < -9999 || n > 9999 {
		return formatCJKDecimal(n)
	}
	digits := []rune("〇一二三四五六七八九")
	units := []rune{0, '十', '百', '千'}
	if formal {
		digits = []rune("零壱弐参四伍六七八九")
		units = []rune{0, '拾', '百', '阡'}
	}
	if n == 0 {
		return string(digits[0])
	}
	var sb strings.Builder
	if n < 0 {
		sb.WriteString("マイナス")
		n = -n
	}
	places := [4]int{n / 1000, (n / 100) % 10, (n / 10) % 10, n % 10}
	for i, d := range places {
		if d == 0 {
			continue
		}
		unit := units[3-i]
		if unit == 0 || formal || d != 1 {
			sb.WriteRune(digits[d])
		}
		if unit != 0 {
			sb.WriteRune(unit)
		}
	}
	return sb.String()
}
