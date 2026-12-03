package css

import "strings"

// Supported list-style-type keywords (CSS Lists 3 / Counter Styles 3).
func isListStyleTypeKeyword(lv string) bool {
	switch lv {
	case "none",
		"disc", "circle", "square",
		"decimal", "decimal-leading-zero",
		"lower-alpha", "lower-latin",
		"upper-alpha", "upper-latin",
		"lower-roman", "upper-roman",
		"lower-greek",
		"cjk-decimal",
		"hiragana", "katakana",
		"hiragana-iroha", "katakana-iroha",
		"japanese-informal", "japanese-formal":
		return true
	}
	return false
}

// parseListStyleString parses a single CSS string literal ("..." or '...').
func parseListStyleString(val string) (string, bool) {
	s := strings.TrimSpace(val)
	if len(s) < 2 {
		return "", false
	}
	q := s[0]
	if (q != '"' && q != '\'') || s[len(s)-1] != q {
		return "", false
	}
	// Ensure no unescaped closing quote appears before the end.
	for i := 1; i < len(s)-1; i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == q {
			return "", false
		}
	}
	return unescapeString(s[1 : len(s)-1]), true
}

func parseListStyleType(val string) (string, bool, bool) {
	t := strings.TrimSpace(val)
	if s, ok := parseListStyleString(t); ok {
		return s, true, true
	}
	lv := strings.ToLower(t)
	if isListStyleTypeKeyword(lv) {
		return lv, false, true
	}
	return "", false, false
}

func listStyleTypeValue(v string) bool {
	_, _, ok := parseListStyleType(v)
	return ok
}

func listStylePositionValue(v string) bool {
	return v == "outside" || v == "inside"
}

func listStyleImageValue(v string) bool {
	if v == "none" {
		return true
	}
	_, ok := parseCSSURL(v)
	return ok
}

// splitListStyleTokens splits a list-style shorthand value on whitespace
// outside quoted strings and parentheses. Returns ok=false on unclosed
// quotes or parentheses.
func splitListStyleTokens(v string) ([]string, bool) {
	var out []string
	depth := 0
	var quote byte
	start := -1
	for i := 0; i < len(v); i++ {
		c := v[i]
		if quote != 0 {
			if c == '\\' && i+1 < len(v) {
				i++
				continue
			}
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			if start < 0 {
				start = i
			}
			quote = c
			continue
		}
		switch c {
		case '(':
			if start < 0 {
				start = i
			}
			depth++
			continue
		case ')':
			if depth == 0 {
				return nil, false
			}
			depth--
			continue
		}
		if depth == 0 && (c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f') {
			if start >= 0 {
				out = append(out, v[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if quote != 0 || depth != 0 {
		return nil, false
	}
	if start >= 0 {
		out = append(out, v[start:])
	}
	return out, true
}

// parseListStyleShorthand parses the list-style shorthand:
//
//	none | [ <list-style-type> || <list-style-position> || <list-style-image> ]
//
// Omitted components take their initial values (disc, outside, none).
// A lone "none" sets both list-style-type and list-style-image to none;
// "none" paired with a type or image applies to the other component.
func parseListStyleShorthand(val string) (typ string, isStr bool, pos string, img string, ok bool) {
	tokens, valid := splitListStyleTokens(val)
	if !valid || len(tokens) == 0 || len(tokens) > 3 {
		return "", false, "", "", false
	}
	typ, pos = "disc", "outside"
	var gotType, gotPos, gotImg bool
	nones := 0
	for _, tok := range tokens {
		lt := strings.ToLower(tok)
		if lt == "none" {
			nones++
			continue
		}
		if lt == "outside" || lt == "inside" {
			if gotPos {
				return "", false, "", "", false
			}
			pos, gotPos = lt, true
			continue
		}
		if u, ok := parseCSSURL(tok); ok {
			if gotImg {
				return "", false, "", "", false
			}
			img, gotImg = u, true
			continue
		}
		if t, s, ok := parseListStyleType(tok); ok {
			if gotType {
				return "", false, "", "", false
			}
			typ, isStr, gotType = t, s, true
			continue
		}
		return "", false, "", "", false
	}
	// Resolve any "none" tokens against type and image.
	switch nones {
	case 0:
	case 1:
		if gotType && gotImg {
			return "", false, "", "", false
		}
		if !gotType {
			typ, isStr = "none", false
		}
		// If !gotImg, img is already "" (none).
	case 2:
		if gotType || gotImg {
			return "", false, "", "", false
		}
		typ, isStr, img = "none", false, ""
	default:
		return "", false, "", "", false
	}
	return typ, isStr, pos, img, true
}

func listStyleValue(v string) bool {
	_, _, _, _, ok := parseListStyleShorthand(v)
	return ok
}

func (s *Style) setListStyleType(val string) {
	if typ, isStr, ok := parseListStyleType(val); ok {
		s.ListStyleType = typ
		s.ListStyleString = isStr
	}
}

func (s *Style) setListStylePosition(lv string) {
	if lv == "outside" || lv == "inside" {
		s.ListStylePosition = lv
	}
}

func (s *Style) setListStyleImage(val string) {
	if strings.EqualFold(strings.TrimSpace(val), "none") {
		s.ListStyleImage = ""
		return
	}
	if u, ok := parseCSSURL(val); ok {
		s.ListStyleImage = u
	}
}

func (s *Style) setListStyle(val string) {
	if typ, isStr, pos, img, ok := parseListStyleShorthand(val); ok {
		s.ListStyleType = typ
		s.ListStyleString = isStr
		s.ListStylePosition = pos
		s.ListStyleImage = img
	}
}

// htmlListTypeHint maps the HTML type attribute on <ol>, <ul>, and <li>
// to a CSS list-style-type keyword (HTML Living Standard rendering rules).
func htmlListTypeHint(tag, attr string) (string, bool) {
	if tag == "ol" || tag == "li" {
		switch attr {
		case "1":
			return "decimal", true
		case "a":
			return "lower-alpha", true
		case "A":
			return "upper-alpha", true
		case "i":
			return "lower-roman", true
		case "I":
			return "upper-roman", true
		}
	}
	if tag == "ul" || tag == "li" {
		switch strings.ToLower(attr) {
		case "disc", "circle", "square", "none":
			return strings.ToLower(attr), true
		}
	}
	return "", false
}
