package css

import "strings"

// fontDecl is the result of parsing a `font` shorthand value.
type fontDecl struct {
	style      string
	weight     int
	size       Length // unresolved (as written)
	lineHeight *Length
	lhNormal   bool
	lhNumber   bool // lineHeight is a unitless multiplier
	family     []string
}

// fontStretchWords and fontVariantWords are accepted before the size and
// ignored: Style has no fields for them.
var fontStretchWords = map[string]bool{
	"ultra-condensed": true, "extra-condensed": true, "condensed": true, "semi-condensed": true,
	"semi-expanded": true, "expanded": true, "extra-expanded": true, "ultra-expanded": true,
}

var fontVariantWords = map[string]bool{
	"small-caps": true, "all-small-caps": true, "petite-caps": true, "all-petite-caps": true,
	"unicase": true, "titling-caps": true,
}

// fontTokens splits v on whitespace outside quotes and parentheses.
func fontTokens(v string) []string {
	var out []string
	var quote byte
	depth, start := 0, -1
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case quote != 0:
			if c == '\\' && i+1 < len(v) {
				i++ // an escaped character cannot close the quote
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		}
		space := quote == 0 && depth == 0 && (c == ' ' || c == '\t' || c == '\n' || c == '\r')
		if space {
			if start >= 0 {
				out = append(out, v[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, v[start:])
	}
	return out
}

// unescapeString resolves backslash escapes inside a quoted string:
// an escaped character stands for itself (\" is a literal quote).
func unescapeString(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// quotesBalanced reports whether every quote in s is closed, honoring
// backslash escapes. An unterminated string makes a declaration invalid.
func quotesBalanced(s string) bool {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && i+1 < len(s) {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		}
	}
	return quote == 0
}

// hasBareSlash reports whether s contains a "/" outside quotes and
// parentheses: in a family list that is never valid (a quoted family
// name may contain one).
func hasBareSlash(s string) bool {
	var quote byte
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' && i+1 < len(s) {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case c == '/' && depth == 0:
			return true
		}
	}
	return false
}

// splitFamilyList splits a font-family list on commas outside quotes, so
// a quoted family name may itself contain a comma ("A,B").
func splitFamilyList(v string) []string {
	var out []string
	var quote byte
	start := 0
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case quote != 0:
			if c == '\\' && i+1 < len(v) {
				i++ // an escaped character cannot close the quote
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ',':
			out = append(out, v[start:i])
			start = i + 1
		}
	}
	return append(out, v[start:])
}

// topSlash returns the index of the first "/" outside parentheses in t,
// or -1: a slash inside calc() is division, not the line-height separator.
func topSlash(t string) int {
	depth := 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case '/':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// fontSizeValue parses a font-size the same way the font-size property does.
func fontSizeValue(t string) (Length, bool) {
	if l, ok := fontSizeKeywords[strings.ToLower(t)]; ok {
		return l, true
	}
	l, ok := ParseLength(t)
	if !ok || !validFontSizeLength(l) {
		return Length{}, false
	}
	return l, true
}

// validFontSizeLength reports whether l is an acceptable font-size length:
// non-negative, with a unit (a unitless number is valid only when it is 0).
func validFontSizeLength(l Length) bool {
	if l.Unit == UnitNone && l.Value != 0 {
		return false
	}
	return !l.DefinitelyNegative()
}

// parseFont parses `font: [style|weight|variant|stretch]* size[/line-height] family`.
// It reports false for an invalid declaration (including system font names).
func parseFont(val string) (fontDecl, bool) {
	d := fontDecl{style: "normal", weight: 400, lhNormal: true}
	toks := fontTokens(strings.TrimSpace(val))
	// Each optional sub-property may appear at most once before the
	// size (normal is exempt: it is a value of several of them, and the
	// ignored variant / stretch words are exempt as well).
	seenStyle, seenWeight := false, false
	i := 0
	var sizeTok, lhTok string
	hasLH := false
	for ; i < len(toks); i++ {
		t := toks[i]
		lt := strings.ToLower(t)
		switch {
		case lt == "normal" || fontVariantWords[lt] || fontStretchWords[lt]:
			continue
		case lt == "italic" || lt == "oblique":
			if seenStyle {
				return fontDecl{}, false
			}
			seenStyle, d.style = true, lt
			continue
		case lt == "bold" || lt == "bolder":
			if seenWeight {
				return fontDecl{}, false
			}
			seenWeight, d.weight = true, 700
			continue
		case lt == "lighter":
			if seenWeight {
				return fontDecl{}, false
			}
			seenWeight, d.weight = true, 400
			continue
		}
		if l, ok := ParseLength(t); ok && l.Unit == UnitNone && !strings.Contains(t, "/") {
			// Bare number before the size: a numeric font-weight.
			if seenWeight || l.Value < 1 || l.Value > 1000 {
				return fontDecl{}, false
			}
			seenWeight, d.weight = true, int(l.Value)
			continue
		}
		// This token must be the size, optionally with /line-height attached.
		sizeTok = t
		if k := topSlash(t); k >= 0 {
			sizeTok, lhTok, hasLH = t[:k], t[k+1:], true
		}
		i++
		break
	}
	if sizeTok == "" {
		return fontDecl{}, false
	}
	if p := strings.ToLower(sizeTok); p == "caption" || p == "icon" || p == "menu" ||
		p == "message-box" || p == "small-caption" || p == "status-bar" {
		return fontDecl{}, false
	}
	size, ok := fontSizeValue(sizeTok)
	if !ok {
		return fontDecl{}, false
	}
	d.size = size
	// Line-height: attached ("12px/1.5"), or a "/" token, or "/1.5" token.
	if !hasLH && i < len(toks) && strings.HasPrefix(toks[i], "/") {
		hasLH = true
		lhTok = toks[i][1:]
		i++
	}
	if hasLH && lhTok == "" {
		if i >= len(toks) {
			return fontDecl{}, false
		}
		lhTok = toks[i]
		i++
	}
	if hasLH {
		if strings.ToLower(lhTok) != "normal" {
			l, ok := ParseLength(lhTok)
			if !ok || l.DefinitelyNegative() {
				return fontDecl{}, false
			}
			d.lhNormal = false
			d.lhNumber = l.Unit == UnitNone
			d.lineHeight = &l
		}
	}
	if i >= len(toks) {
		return fontDecl{}, false
	}
	fam := strings.Join(toks[i:], " ")
	if !quotesBalanced(fam) || hasBareSlash(fam) {
		// An unterminated string, or a "/" outside the size/line-height
		// separator (a quoted family name may contain one), is invalid.
		return fontDecl{}, false
	}
	for _, item := range splitFamilyList(fam) {
		if strings.TrimSpace(item) == "" {
			return fontDecl{}, false // empty item: leading, trailing or doubled comma
		}
	}
	d.family = parseFontFamily(fam)
	if len(d.family) == 0 {
		return fontDecl{}, false
	}
	return d, true
}

// applyFont applies a valid `font` shorthand, resetting omitted
// sub-properties to their initial values. Invalid values change nothing.
func (s *Style) applyFont(val string, parentFontSize float64) {
	d, ok := parseFont(val)
	if !ok {
		return
	}
	s.FontStyle = d.style
	s.FontWeight = d.weight
	s.FontSize = Length{Value: d.size.ResolveVP(s.viewport(), parentFontSize, RootFontSize, parentFontSize), Unit: UnitPT}
	s.FontFamily = d.family
	s.LineHeight, s.LineHeightPt, s.lhLen = 0, 0, nil
	if d.lineHeight != nil {
		if d.lhNumber {
			s.LineHeight = d.lineHeight.Value
		} else {
			l := *d.lineHeight
			s.lhLen = &l
		}
	}
}

// fontValue reports whether v is a valid `font` shorthand value.
func fontValue(v string) bool {
	_, ok := parseFont(v)
	return ok
}
