package css

import "strings"

// Media is the environment a stylesheet is evaluated against: the
// output type and the viewport (for screen) or page content box (for
// print) size in CSS pixels. A zero Height means the height is not
// known; orientation then reads as portrait unless Width is also zero.
type Media struct {
	Type   string // "screen" or "print"
	Width  float64
	Height float64
}

// DefaultMedia is the environment used when the caller does not provide
// one: print on A4 with no margins, in CSS pixels.
func DefaultMedia() Media {
	return Media{Type: "print", Width: 595.28 / 0.75, Height: 841.89 / 0.75}
}

// mediaCond is one media feature condition, such as (min-width: 600px).
// A condition whose feature is unknown or whose value does not parse
// never matches, as CSS requires (the query becomes "not all").
type mediaCond struct {
	name string
	val  float64 // length in CSS px, for width features
	ori  string  // portrait or landscape, for orientation
	bad  bool
}

type mediaQuery struct {
	not   bool
	typ   string // "", all, screen, print, or an unknown type
	conds []mediaCond
}

// parseMediaQueryList parses a media query list (the part after @media,
// or a media attribute value). An empty string is an empty list, which
// matches everything.
func parseMediaQueryList(s string) []mediaQuery {
	var out []mediaQuery
	for _, part := range splitTopLevel(s, ',') {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, parseMediaQuery(part))
	}
	return out
}

// splitTopLevel splits s on sep outside parentheses.
func splitTopLevel(s string, sep byte) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

func parseMediaQuery(s string) mediaQuery {
	var q mediaQuery
	// Split into words and parenthesized conditions.
	var words []string
	for len(s) > 0 {
		s = strings.TrimSpace(s)
		if s == "" {
			break
		}
		if s[0] == '(' {
			end := strings.IndexByte(s, ')')
			if end < 0 {
				q.conds = append(q.conds, mediaCond{bad: true})
				break
			}
			q.conds = append(q.conds, parseMediaCond(s[1:end]))
			s = s[end+1:]
			continue
		}
		i := strings.IndexFunc(s, func(r rune) bool { return r == ' ' || r == '\t' || r == '(' })
		if i < 0 {
			words = append(words, strings.ToLower(s))
			break
		}
		words = append(words, strings.ToLower(s[:i]))
		s = s[i:]
	}
	for _, w := range words {
		switch w {
		case "not":
			q.not = true
		case "only", "and":
		default:
			if q.typ == "" {
				q.typ = w
			} else {
				// A second type word makes the query invalid.
				q.conds = append(q.conds, mediaCond{bad: true})
			}
		}
	}
	return q
}

func parseMediaCond(s string) mediaCond {
	name, val, found := strings.Cut(s, ":")
	c := mediaCond{name: strings.ToLower(strings.TrimSpace(name))}
	if !found {
		// A bare feature like (width) tests for a non-zero value.
		switch c.name {
		case "width":
			c.val = -1 // marker: bare width
		default:
			c.bad = true
		}
		return c
	}
	val = strings.TrimSpace(val)
	switch c.name {
	case "min-width", "max-width", "width":
		l, ok := ParseLength(val)
		if !ok || l.Unit == UnitPercent {
			c.bad = true
			return c
		}
		// em and rem in media queries use the initial font size, 16px
		// (12pt); Resolve returns points, so convert back to pixels.
		c.val = l.Resolve(12, 12, 0) / 0.75
	case "orientation":
		c.ori = strings.ToLower(val)
		if c.ori != "portrait" && c.ori != "landscape" {
			c.bad = true
		}
	default:
		c.bad = true
	}
	return c
}

// matches reports whether the environment satisfies any query in the
// list. An empty list matches, as in CSS.
// MatchesAttr reports whether a media attribute value (a media query
// list, as on <style media> or <link media>) matches this environment.
// An empty attribute matches every environment.
func (m Media) MatchesAttr(attr string) bool {
	return m.matches(parseMediaQueryList(attr))
}

func (m Media) matches(list []mediaQuery) bool {
	if len(list) == 0 {
		return true
	}
	for _, q := range list {
		if m.matchOne(q) {
			return true
		}
	}
	return false
}

func (m Media) matchOne(q mediaQuery) bool {
	ok := true
	switch q.typ {
	case "", "all":
	case "screen", "print":
		ok = m.Type == q.typ
	default:
		ok = false // an unknown media type never matches
	}
	if ok {
		for _, c := range q.conds {
			if !m.matchCond(c) {
				ok = false
				break
			}
		}
	}
	if q.not {
		return !ok
	}
	return ok
}

func (m Media) matchCond(c mediaCond) bool {
	if c.bad {
		return false
	}
	switch c.name {
	case "min-width":
		return m.Width >= c.val
	case "max-width":
		return m.Width <= c.val
	case "width":
		if c.val < 0 {
			return m.Width > 0
		}
		return m.Width == c.val
	case "orientation":
		landscape := m.Width > m.Height && m.Height > 0
		if c.ori == "landscape" {
			return landscape
		}
		return !landscape
	}
	return false
}
