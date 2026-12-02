package css

import (
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/warn"
)

type decl struct{ prop, val string }

type rule struct {
	sels  []extSelector
	decls []decl
}

func stripComments(s string) string {
	var sb strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			sb.WriteString(s)
			return sb.String()
		}
		sb.WriteString(s[:i])
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return sb.String()
		}
		s = s[i+2+j+2:]
	}
}

// splitSemicolons splits on semicolons outside quotes and parentheses, so a
// data: URI inside url() is not cut at its own semicolon.
func splitSemicolons(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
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
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ';':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// parseDecls parses "prop: value; ..." declarations.
func parseDecls(s string) []decl {
	var out []decl
	for _, part := range splitSemicolons(s) {
		i := strings.IndexByte(part, ':')
		if i < 0 {
			continue
		}
		prop := strings.TrimSpace(part[:i])
		if !strings.HasPrefix(prop, "--") {
			// Custom property names are case-sensitive; others are not.
			prop = strings.ToLower(prop)
		}
		val := strings.TrimSpace(part[i+1:])
		if k := strings.Index(strings.ToLower(val), "!important"); k >= 0 {
			val = strings.TrimSpace(val[:k])
		}
		if prop != "" && val != "" {
			out = append(out, decl{prop, val})
		}
	}
	return out
}

func parseSheet(src string) []rule {
	rules, _ := parseSheetW(src, nil)
	return rules
}

func parseSheetW(src string, w *warn.Collector) ([]rule, Page) {
	return parseSheetEnv(src, w, nil)
}

// parseSheetEnv parses one stylesheet. When env is non-nil, @media
// blocks are evaluated against it and matching blocks contribute their
// rules in source order (a @page inside @media is not read, as
// documented); with a nil env, @media is skipped with a warning, as
// before.
func parseSheetEnv(src string, w *warn.Collector, env *Media) ([]rule, Page) {
	s := stripComments(src)
	var rules []rule
	var page Page
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			return rules, page
		}
		open := strings.IndexByte(s, '{')
		if s[0] == '@' {
			key := atKeyword(s)
			semi := strings.IndexByte(s, ';')
			if semi >= 0 && (open < 0 || semi < open) {
				warnAtRule(w, key)
				s = s[semi+1:]
				continue
			}
			if open < 0 {
				warnAtRule(w, key)
				return rules, page
			}
		}
		if open < 0 {
			return rules, page
		}
		end := skipBraceBlock(s, open)
		if end < 0 {
			end = len(s)
		}
		prelude := strings.TrimSpace(s[:open])
		body := ""
		if end > open {
			body = s[open+1 : end]
		}
		if end < len(s) {
			s = s[end+1:]
		} else {
			s = ""
		}
		if strings.HasPrefix(prelude, "@") {
			// An unnamed @page rule contributes its size and margin.
			// Named pages and selectors such as :left are ignored.
			// Nested margin boxes are skipped inside parsePageBody.
			if isPlainPage(prelude) {
				page.merge(parsePageBody(body))
			} else if env != nil && atKeyword(prelude) == "@media" {
				if env.matches(parseMediaQueryList(prelude[len("@media"):])) {
					inner, _ := parseSheetEnv(body, w, env)
					rules = append(rules, inner...)
				}
			} else {
				warnAtRule(w, atKeyword(prelude))
			}
			continue
		}
		r := rule{decls: parseDecls(body)}
		if w != nil {
			for _, d := range r.decls {
				checkDecl(d, w)
			}
		}
		for _, part := range splitTop(prelude, ',') {
			sel, ok := parseExtSelector(part)
			if !ok && strings.Contains(part, ",") {
				// An unclosed bracket or quote hid the commas from
				// splitTop; retry with a plain split so a valid
				// selector later in the list still applies.
				for _, piece := range strings.Split(part, ",") {
					s2, ok2 := parseExtSelector(piece)
					if !ok2 {
						s2 = extSelector{never: true}
					}
					r.sels = append(r.sels, s2)
				}
				continue
			}
			if !ok {
				// Unsupported or malformed: keep a selector that never
				// matches so the rest of the list still applies.
				sel = extSelector{never: true}
			}
			r.sels = append(r.sels, sel)
		}
		rules = append(rules, r)
	}
}

// atKeyword returns the leading at-rule name, such as "@media", in lower case.
func atKeyword(s string) string {
	end := strings.IndexFunc(s, func(r rune) bool {
		return !(r == '@' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	})
	if end < 0 {
		end = len(s)
	}
	return strings.ToLower(s[:end])
}

func warnAtRule(w *warn.Collector, key string) {
	if w == nil || key == "@charset" || key == "@namespace" {
		return
	}
	w.Add("css-at-rule", key, "unsupported CSS at-rule: "+key)
}

// isPlainPage reports an unnamed @page prelude with no page selector.
func isPlainPage(prelude string) bool {
	return strings.EqualFold(strings.TrimSpace(prelude), "@page")
}
