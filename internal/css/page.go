package css

import (
	"strconv"
	"strings"
)

// Page is the page box taken from @page rules.
// Later rules override earlier ones, one property at a time.
type Page struct {
	// HasSize reports that a size value was accepted.
	HasSize bool
	// Name is a named page size such as "A4", in upper case.
	// It is empty when SizeW and SizeH are set, or when only an
	// orientation keyword was given.
	Name string
	// SizeW and SizeH are explicit dimensions in points. Both are
	// positive when size was given as lengths.
	SizeW, SizeH float64
	// Orientation is "", "portrait", or "landscape".
	Orientation string
	// Margin is the page margin in points. MarginSet reports which
	// sides a rule set, so a margin of 0 still counts as specified.
	Margin    [4]float64
	MarginSet [4]bool
	// vp is the viewport of the media environment the rule was
	// parsed against; its lengths resolve against it.
	vp    Viewport
	boxes map[string]map[string]decl
}

// PageRule returns the unnamed rule with the matching named rule overlaid.
// A page without a matching rule still inherits the unnamed settings.
func (c *Computed) PageRule(name string) Page {
	if name == "" {
		return c.Page
	}
	var p Page
	p.merge(c.Page)
	p.merge(c.NamedPages[name])
	return p
}

// MarginBox is a generated, single-line piece of page-margin text.
type MarginBox struct {
	Position, Text string
	Style          *Style
}

var marginBoxProps = []string{"content", "font-family", "font-size", "font-style", "font-weight", "color", "text-align"}

var marginBoxNames = []string{
	"top-left-corner", "top-left", "top-center", "top-right", "top-right-corner",
	"right-top", "right-middle", "right-bottom",
	"bottom-right-corner", "bottom-right", "bottom-center", "bottom-left", "bottom-left-corner",
	"left-bottom", "left-middle", "left-top",
}

// MarginBoxWork estimates the recurring CSS work per physical page.
// Count source bytes (not just output text) to bound parsing and shaping
// even when large declarations produce short text after substitution.
func (p Page) MarginBoxWork() int {
	work := 0
	for _, props := range p.boxes {
		for _, d := range props {
			work += 1 + len(d.val)
		}
	}
	return work
}

// MarginBoxes resolves margin box text and font styling for one page.
// Counters use 1-based positions across the complete output.
func (p Page) MarginBoxes(number, total int) []MarginBox {
	var out []MarginBox
	for _, pos := range marginBoxNames {
		var content string
		st := defaultStyle()
		st.vp = p.viewport()
		st.TextAlign = ""
		for _, prop := range marginBoxProps {
			d, ok := p.boxes[pos][prop]
			if !ok {
				continue
			}
			switch d.prop {
			case "content":
				if value, ok := pageContent(d.val, number, total); ok {
					content = value
				}
			case "color", "font-size", "font-family", "font-style", "font-weight", "text-align":
				st.apply(d.prop, d.val, RootFontSize)
			}
		}
		st.finish()
		if content != "" {
			out = append(out, MarginBox{Position: pos, Text: content, Style: st})
		}
	}
	return out
}

// pageContent accepts adjacent CSS strings and the two page counters.
func pageContent(v string, number, total int) (string, bool) {
	if strings.EqualFold(v, "normal") || strings.EqualFold(v, "none") {
		return "", true
	}
	var b strings.Builder
	for len(v) != 0 {
		v = strings.TrimSpace(v)
		if v == "" {
			break
		}
		if q := v[0]; q == '\'' || q == '"' {
			i := 1
			for i < len(v) && v[i] != q {
				if v[i] == '\\' {
					i++
				}
				i++
			}
			if i >= len(v) {
				return "", false
			}
			value, ok := parseListStyleString(v[:i+1])
			if !ok {
				return "", false
			}
			b.WriteString(value)
			v = v[i+1:]
			continue
		}
		if !strings.HasPrefix(strings.ToLower(v), "counter(") {
			return "", false
		}
		i := strings.IndexByte(v, ')')
		if i < 0 {
			return "", false
		}
		switch strings.TrimSpace(v[len("counter("):i]) {
		case "page":
			b.WriteString(strconv.Itoa(number))
		case "pages":
			b.WriteString(strconv.Itoa(total))
		default:
			return "", false
		}
		v = v[i+1:]
	}
	return b.String(), true
}

// pageIdentifier accepts the case-sensitive CSS custom identifiers supported
// by this parser; backslash escapes are decoded before the reserved-word
// check, so an escaped spelling of a reserved word is still rejected.
func pageIdentifier(v string) bool {
	if v == "" || v == "-" {
		return false
	}
	start := 0
	if v[0] == '-' {
		start = 1
	}
	if v[start] >= '0' && v[start] <= '9' {
		return false
	}
	id, end := readIdent(v, 0)
	if end != len(v) {
		return false
	}
	switch strings.ToLower(id) {
	case "auto", "initial", "inherit", "unset", "revert", "revert-layer", "default":
		return false
	}
	return true
}

// viewport returns the page rule's viewport, defaulting to
// DefaultViewport for rules parsed without an environment
// (ParsePage, which runs before the environment is fixed).
func (p *Page) viewport() Viewport {
	if p.vp == (Viewport{}) {
		return DefaultViewport()
	}
	return p.vp
}

// merge applies o on top of p. A size in o replaces p's size entirely.
// Margin sides in o replace those sides only.
// ParsePage extracts the top-level @page settings from stylesheet
// texts, without computing any styles. Callers that need the page size
// before they can fix the media environment (see ComputeStylesOpts)
// use it to break the dependency cycle.
func ParsePage(stylesheetText []string) Page {
	pg, _ := ParsePages(stylesheetText)
	return pg
}

// ParsePages extracts the unnamed and named top-level print page rules.
func ParsePages(stylesheetText []string) (Page, map[string]Page) {
	var pg Page
	st := newSheetState()
	for _, t := range stylesheetText {
		_, p := parseSheetState(stripComments(t), nil, nil, 1, st, parseCtx{})
		pg.merge(p)
	}
	return pg, st.namedPages
}

func (p *Page) merge(o Page) {
	if o.vp != (Viewport{}) {
		p.vp = o.vp
	}
	if o.HasSize {
		p.HasSize, p.Name, p.SizeW, p.SizeH, p.Orientation = true, o.Name, o.SizeW, o.SizeH, o.Orientation
	}
	for i := 0; i < 4; i++ {
		if o.MarginSet[i] {
			p.Margin[i], p.MarginSet[i] = o.Margin[i], true
		}
	}
	for pos, ds := range o.boxes {
		for _, d := range ds {
			p.addBoxDecl(pos, d)
		}
	}
}

func (p *Page) addBoxDecl(pos string, d decl) {
	if p.boxes == nil {
		p.boxes = make(map[string]map[string]decl)
	}
	props := p.boxes[pos]
	if props == nil {
		props = make(map[string]decl)
		p.boxes[pos] = props
	}
	if prev := props[d.prop]; !prev.important || d.important {
		props[d.prop] = d
	}
}

func validMarginBoxDecl(d decl) bool {
	switch d.prop {
	case "content":
		_, ok := pageContent(d.val, 1, 1)
		return ok
	case "font-family", "font-size", "font-style", "font-weight", "color", "text-align":
		return supported[d.prop](strings.ToLower(d.val))
	}
	return false
}

// parsePageBody reads the declarations and page-margin at-rules in one
// @page block. Delimiters inside CSS strings/functions do not split it.
func parsePageBody(s string, env *Media) Page {
	var p Page
	if env != nil {
		p.vp = ViewportFromMedia(*env)
	}
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		i := pageDelimiter(s)
		if i >= 0 && s[i] == '{' {
			j := skipBraceBlock(s, i)
			if j < 0 {
				break
			}
			pos := strings.ToLower(strings.TrimSpace(s[:i]))
			for _, name := range marginBoxNames {
				if pos == "@"+name {
					for _, d := range parseDecls(s[i+1 : j]) {
						if validMarginBoxDecl(d) {
							p.addBoxDecl(name, d)
						}
					}
					break
				}
			}
			s = s[j+1:]
			continue
		}
		chunk := s
		if i < 0 {
			s = ""
		} else {
			chunk, s = s[:i], s[i+1:]
		}
		for _, d := range parseDecls(chunk) {
			switch d.prop {
			case "size":
				p.setSize(d.val)
			case "margin":
				p.setMargin(d.val)
			case "margin-top":
				p.setMarginSide(Top, d.val)
			case "margin-right":
				p.setMarginSide(Right, d.val)
			case "margin-bottom":
				p.setMarginSide(Bottom, d.val)
			case "margin-left":
				p.setMarginSide(Left, d.val)
			}
		}
	}
	return p
}

func pageDelimiter(s string) int {
	var q byte
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' {
			i++
			continue
		}
		if q != 0 {
			if c == q {
				q = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			q = c
		case '(':
			depth++
		case ')':
			depth = max(0, depth-1)
		case ';', '{':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// skipBraceBlock returns the index of the closing brace that matches the
// opening brace at open. Braces inside quoted strings are not counted, and a
// backslash escapes the next byte. It returns -1 when the block is unclosed.
func skipBraceBlock(s string, open int) int {
	depth := 0
	var quote byte
	for i := open; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (p *Page) setSize(val string) {
	toks := splitTokens(val)
	if len(toks) == 0 || len(toks) > 2 {
		return
	}
	var name, orient string
	var lengths []Length
	for _, t := range toks {
		switch strings.ToLower(t) {
		case "portrait", "landscape":
			if orient != "" {
				return
			}
			orient = strings.ToLower(t)
			continue
		case "auto":
			return
		}
		if l, ok := ParseLength(t); ok {
			if l.Value <= 0 || l.Unit == UnitPercent || l.Unit == UnitCalc { // calc() in @page is not supported
				return
			}
			lengths = append(lengths, l)
			continue
		}
		if name != "" || !isPageName(t) {
			return
		}
		name = strings.ToUpper(t)
	}
	if len(lengths) > 0 && name != "" {
		return
	}
	p.HasSize = true
	p.Name = name
	p.Orientation = orient
	p.SizeW, p.SizeH = 0, 0
	switch len(lengths) {
	case 1:
		d := lengths[0].ResolveVP(p.viewport(), RootFontSize, RootFontSize, 0)
		p.SizeW, p.SizeH = d, d
	case 2:
		p.SizeW = lengths[0].ResolveVP(p.viewport(), RootFontSize, RootFontSize, 0)
		p.SizeH = lengths[1].ResolveVP(p.viewport(), RootFontSize, RootFontSize, 0)
	}
}

func isPageName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' {
			continue
		}
		return false
	}
	return true
}

func (p *Page) setMargin(val string) {
	b, ok := parseBoxLengths(val)
	if !ok {
		return
	}
	var pt [4]float64
	for i, l := range b {
		if l.Unit == UnitPercent || l.Unit == UnitCalc { // calc() in @page is not supported
			return
		}
		pt[i] = l.ResolveVP(p.viewport(), RootFontSize, RootFontSize, 0)
	}
	for i := range pt {
		p.Margin[i] = pt[i]
		p.MarginSet[i] = true
	}
}

func (p *Page) setMarginSide(side int, val string) {
	val = strings.TrimSpace(val)
	if strings.EqualFold(val, "auto") {
		p.Margin[side] = 0
		p.MarginSet[side] = true
		return
	}
	l, ok := ParseLength(val)
	if !ok || l.Unit == UnitPercent || l.Unit == UnitCalc { // calc() in @page is not supported
		return
	}
	p.Margin[side] = l.ResolveVP(p.viewport(), RootFontSize, RootFontSize, 0)
	p.MarginSet[side] = true
}
