package css

import "strings"

// Page is the page box taken from unnamed @page rules.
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
	vp Viewport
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
	var pg Page
	for _, t := range stylesheetText {
		_, p := parseSheetW(t, nil)
		pg.merge(p)
	}
	return pg
}

func (p *Page) merge(o Page) {
	if o.vp != (Viewport{}) {
		p.vp = o.vp
	}
	if o.HasSize {
		p.HasSize = true
		p.Name = o.Name
		p.SizeW, p.SizeH = o.SizeW, o.SizeH
		p.Orientation = o.Orientation
	}
	for i := 0; i < 4; i++ {
		if o.MarginSet[i] {
			p.Margin[i] = o.Margin[i]
			p.MarginSet[i] = true
		}
	}
}

// parsePageBody reads the declarations of one @page block. Nested
// at-rules, including margin boxes such as @top-center, are skipped.
// env is the media environment the sheet is parsed against; @page
// lengths resolve against its viewport.
func parsePageBody(body string, env *Media) Page {
	var p Page
	if env != nil {
		p.vp = ViewportFromMedia(*env)
	}
	s := body
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			return p
		}
		semi := strings.IndexByte(s, ';')
		open := strings.IndexByte(s, '{')
		if open >= 0 && (semi < 0 || open < semi) {
			end := skipBraceBlock(s, open)
			if end < 0 {
				return p
			}
			s = s[end+1:]
			continue
		}
		chunk := s
		if semi >= 0 {
			chunk = s[:semi]
			s = s[semi+1:]
		} else {
			s = ""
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
