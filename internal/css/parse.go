package css

import (
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/dom"
	"github.com/kujirahand/html2pdf-go/internal/warn"
)

type decl struct{ prop, val string }

// compound is one simple-selector sequence: an optional tag, classes and
// at most one id.
type compound struct {
	tag     string // "" or "*" matches any element
	classes []string
	id      string
	root    bool // :root, matching the document element
	invalid bool // uses unsupported syntax (attribute, pseudo, ...)
}

// selector is a chain of compounds joined by descendant combinators.
type selector struct {
	parts   []compound
	invalid bool
}

type rule struct {
	sels  []selector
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
		for _, sel := range strings.Split(prelude, ",") {
			r.sels = append(r.sels, parseSelector(sel))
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

func parseSelector(s string) selector {
	var sel selector
	for _, f := range strings.Fields(s) {
		c := parseCompound(f)
		if c.invalid {
			sel.invalid = true
		}
		sel.parts = append(sel.parts, c)
	}
	if len(sel.parts) == 0 {
		sel.invalid = true
	}
	return sel
}

func parseCompound(s string) compound {
	var c compound
	if s == ":root" {
		// The one pseudo-class this engine understands.
		return compound{root: true}
	}
	if strings.ContainsAny(s, "[]:>+~()") {
		c.invalid = true
		return c
	}
	// Split into the leading tag and ".class" / "#id" fragments.
	start, kind := 0, byte(0)
	flush := func(end int) bool {
		frag := s[start:end]
		switch kind {
		case 0:
			c.tag = strings.ToLower(frag)
		case '.':
			if frag == "" {
				return false
			}
			c.classes = append(c.classes, frag)
		case '#':
			if frag == "" || c.id != "" {
				return false
			}
			c.id = frag
		}
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] != '.' && s[i] != '#' {
			continue
		}
		if !flush(i) {
			return compound{invalid: true}
		}
		start, kind = i+1, s[i]
	}
	if !flush(len(s)) {
		return compound{invalid: true}
	}
	return c
}

func (c compound) matches(n *dom.Node) bool {
	if c.invalid || n.IsText() {
		return false
	}
	if c.root {
		return n.Tag == "html"
	}
	if c.tag != "" && c.tag != "*" && c.tag != n.Tag {
		return false
	}
	if c.id != "" && c.id != n.Attr["id"] {
		return false
	}
	if len(c.classes) == 0 {
		return true
	}
	have := strings.Fields(n.Attr["class"])
	for _, want := range c.classes {
		found := false
		for _, h := range have {
			if h == want {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (s selector) matches(n *dom.Node) bool {
	if s.invalid || len(s.parts) == 0 {
		return false
	}
	last := len(s.parts) - 1
	if !s.parts[last].matches(n) {
		return false
	}
	anc := n.Parent
	for i := last - 1; i >= 0; i-- {
		for anc != nil && !s.parts[i].matches(anc) {
			anc = anc.Parent
		}
		if anc == nil {
			return false
		}
		anc = anc.Parent
	}
	return true
}

// specificity returns (id count, class count, element count).
func (s selector) specificity() (int, int, int) {
	var a, b, e int
	for _, c := range s.parts {
		if c.id != "" {
			a++
		}
		b += len(c.classes)
		if c.root {
			b++ // a pseudo-class counts as a class
		}
		if c.tag != "" && c.tag != "*" {
			e++
		}
	}
	return a, b, e
}
