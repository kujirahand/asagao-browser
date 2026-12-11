package css

import "strings"

// Media is the environment a stylesheet is evaluated against: the
// output type and the viewport (for screen) or page content box (for
// print) size in CSS pixels. A zero Height means the height is not
// known unless HeightKnown is true; orientation then reads as portrait
// unless Width is also zero.
type Media struct {
	Type   string // "screen" or "print"
	Width  float64
	Height float64
	// HeightKnown reports whether Height is a definite height, including
	// zero. When false, a zero Height keeps its existing meaning: the
	// height is not known and height conditions never match. Only
	// container-query evaluation sets it; @media evaluation never does,
	// so media query semantics are unchanged.
	HeightKnown bool
	// ColorScheme is the user's preferred color scheme: "dark" or
	// "light" (the only values of prefers-color-scheme in Media
	// Queries 5). The empty string reads as "light".
	ColorScheme string
	// ReducedMotion is true when the user asks for reduced motion;
	// false reads as no-preference.
	ReducedMotion bool
}

// DefaultMedia is the environment used when the caller does not provide
// one: print on A4 with no margins, in CSS pixels.
func DefaultMedia() Media {
	return Media{Type: "print", Width: 595.28 / 0.75, Height: 841.89 / 0.75}
}

// mediaCond is one media feature condition, such as (min-width: 600px)
// or the range form (400px <= width <= 800px). Width conditions are
// normalized to an interval [lo, hi] in CSS px with inclusivity flags.
// A condition whose feature is unknown or whose value does not parse
// never matches, as CSS requires (the query becomes "not all").
type mediaCond struct {
	name   string
	lo, hi float64
	loInc  bool
	hiInc  bool
	ori    string // portrait or landscape, for orientation
	val    string // keyword value of prefers-*; "" for the bare form
	bad    bool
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
			// Find the matching close paren: a condition may nest
			// parentheses, as in (max-width: calc(1120px - 1px)).
			depth, end := 0, -1
			for i := 0; i < len(s); i++ {
				switch s[i] {
				case '(':
					depth++
				case ')':
					depth--
					if depth == 0 {
						end = i
					}
				}
				if end >= 0 {
					break
				}
			}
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

// mediaPx converts a media query length to CSS pixels. em and rem use
// the initial font size, 16px (12pt); Resolve returns points, so the
// result is converted back. Conditions are parsed before they are
// matched against an environment, so viewport units here resolve
// against the default viewport.
func mediaPx(l Length) float64 {
	return l.Resolve(12, 12, 0) / 0.75
}

func parseMediaCond(s string) mediaCond {
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "<>") {
		return parseRangeCond(s)
	}
	name, val, found := strings.Cut(s, ":")
	c := mediaCond{name: strings.ToLower(strings.TrimSpace(name)), loInc: true, hiInc: true}
	c.hi = 1e30
	if !found {
		// A bare feature like (width) tests for a non-zero value.
		switch c.name {
		case "inline-size":
			c.name = "width"
		case "block-size":
			c.name = "height"
		}
		if c.name == "width" || c.name == "height" {
			c.lo = 0
			c.loInc = false
		} else if c.name == "prefers-color-scheme" || c.name == "prefers-reduced-motion" {
			// Boolean context: val == "" is the sentinel.
		} else {
			c.bad = true
		}
		return c
	}
	val = strings.TrimSpace(val)
	// inline-size and block-size (used by @container) read as width and
	// height; the writing mode is always horizontal.
	switch c.name {
	case "min-inline-size":
		c.name = "min-width"
	case "max-inline-size":
		c.name = "max-width"
	case "inline-size":
		c.name = "width"
	case "min-block-size":
		c.name = "min-height"
	case "max-block-size":
		c.name = "max-height"
	case "block-size":
		c.name = "height"
	}
	switch c.name {
	case "min-width", "min-height":
		c.name = strings.TrimPrefix(c.name, "min-")
		l, ok := mediaLength(val)
		if !ok {
			c.bad = true
			return c
		}
		c.lo = mediaPx(l)
	case "max-width", "max-height":
		c.name = strings.TrimPrefix(c.name, "max-")
		l, ok := mediaLength(val)
		if !ok {
			c.bad = true
			return c
		}
		c.hi = mediaPx(l)
	case "width", "height":
		l, ok := mediaLength(val)
		if !ok {
			c.bad = true
			return c
		}
		c.lo, c.hi = mediaPx(l), mediaPx(l)
	case "orientation":
		c.ori = strings.ToLower(val)
		if c.ori != "portrait" && c.ori != "landscape" {
			c.bad = true
		}
	case "prefers-color-scheme":
		// Media Queries 5 defines only light and dark here;
		// no-preference (an old draft value) is invalid and makes
		// the condition never match, like any unknown value.
		c.val = strings.ToLower(val)
		if c.val != "dark" && c.val != "light" {
			c.bad = true
		}
	case "prefers-reduced-motion":
		c.val = strings.ToLower(val)
		if c.val != "reduce" && c.val != "no-preference" {
			c.bad = true
		}
	default:
		c.bad = true
	}
	return c
}

// parseRangeCond parses the Media Queries 4 range form:
// (width >= 600px), (600px < width), or (400px <= width <= 800px).
// Range forms of width and height features are supported, with
// inline-size and block-size as aliases.
func parseRangeCond(s string) mediaCond {
	c := mediaCond{name: "width", loInc: true, hiInc: true}
	c.hi = 1e30
	// Split into [operand, op, operand] or [operand, op, operand, op, operand].
	var parts []string
	for len(s) > 0 {
		s = strings.TrimSpace(s)
		if s == "" {
			break
		}
		if strings.HasPrefix(s, "<=") || strings.HasPrefix(s, ">=") {
			parts = append(parts, s[:2])
			s = s[2:]
			continue
		}
		if s[0] == '<' || s[0] == '>' {
			parts = append(parts, s[:1])
			s = s[1:]
			continue
		}
		i := strings.IndexAny(s, "<>")
		if i < 0 {
			parts = append(parts, strings.TrimSpace(s))
			break
		}
		parts = append(parts, strings.TrimSpace(s[:i]))
		s = s[i:]
	}
	isOp := func(p string) bool { return p == "<" || p == "<=" || p == ">" || p == ">=" }
	// bound applies "feature op value" (flip=false) or "value op feature"
	// (flip=true) to the interval.
	bound := func(op, valStr string, flip bool) bool {
		l, ok := mediaLength(valStr)
		if !ok {
			return false
		}
		v := mediaPx(l)
		if flip {
			op = map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<="}[op]
		}
		switch op {
		case ">":
			c.lo, c.loInc = v, false
		case ">=":
			c.lo, c.loInc = v, true
		case "<":
			c.hi, c.hiInc = v, false
		case "<=":
			c.hi, c.hiInc = v, true
		}
		return true
	}
	// Feature names are ASCII case-insensitive, as in CSS. axis
	// returns the name of the axis a feature operand reads.
	axis := func(p string) (string, bool) {
		switch {
		case strings.EqualFold(p, "width"), strings.EqualFold(p, "inline-size"):
			return "width", true
		case strings.EqualFold(p, "height"), strings.EqualFold(p, "block-size"):
			return "height", true
		default:
			return "", false
		}
	}
	switch {
	case len(parts) == 3 && isOp(parts[1]):
		if name, ok := axis(parts[0]); ok {
			c.name = name
			if !bound(parts[1], parts[2], false) {
				c.bad = true
			}
		} else if name, ok := axis(parts[2]); ok {
			c.name = name
			if !bound(parts[1], parts[0], true) {
				c.bad = true
			}
		} else {
			c.bad = true
		}
	case len(parts) == 5 && isOp(parts[1]) && isOp(parts[3]):
		if name, ok := axis(parts[2]); ok {
			c.name = name
			if !bound(parts[1], parts[0], true) || !bound(parts[3], parts[4], false) {
				c.bad = true
			}
		} else {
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
	case "width", "height":
		size := m.Width
		if c.name == "height" {
			size = m.Height
			if !m.HeightKnown && !(size > 0) {
				return false // the height is not known
			}
		}
		if c.loInc {
			if size < c.lo {
				return false
			}
		} else if size <= c.lo {
			return false
		}
		if c.hiInc {
			if size > c.hi {
				return false
			}
		} else if size >= c.hi {
			return false
		}
		return true
	case "orientation":
		landscape := m.Width > m.Height && m.Height > 0
		if c.ori == "landscape" {
			return landscape
		}
		return !landscape
	case "prefers-color-scheme":
		scheme := m.ColorScheme
		if scheme == "" {
			scheme = "light"
		}
		if c.val == "" {
			return scheme != "no-preference"
		}
		return scheme == c.val
	case "prefers-reduced-motion":
		if c.val == "" || c.val == "reduce" {
			return m.ReducedMotion
		}
		return !m.ReducedMotion
	}
	return false
}

// mediaLength parses a media feature length. calc() and the math
// functions are accepted as long as they carry no percentage term:
// a media feature has no percentage base to resolve one against.
// (MediaWiki's standard breakpoints are written in this form, e.g.
// max-width: calc(1120px - 1px); Issue #353.)
func mediaLength(val string) (Length, bool) {
	l, ok := ParseLength(val)
	if !ok || lengthHasPercent(l) {
		return Length{}, false
	}
	return l, true
}

// lengthHasPercent reports whether l depends on a percentage,
// looking into calc() terms and math function arguments.
func lengthHasPercent(l Length) bool {
	switch l.Unit {
	case UnitPercent:
		return true
	case UnitCalc:
		return l.Calc != nil && (l.Calc.Pct != 0 || l.Calc.HasPct)
	case UnitMath:
		if l.Fn == nil {
			return false
		}
		for _, a := range l.Fn.Args {
			if lengthHasPercent(a) {
				return true
			}
		}
	}
	return false
}
