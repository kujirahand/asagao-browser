package css

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// LayoutChildren returns n's children in box-tree order, including
// generated ::before and ::after when they exist.
func (c *Computed) LayoutChildren(n *dom.Node) []*dom.Node {
	if c != nil {
		if p, ok := c.projected[n]; ok {
			// The host's own pseudo-elements sit outside its shadow tree.
			g := c.generated[n]
			var before, after *dom.Node
			if len(g) > 0 && g[0].Tag == "::before" && c.generatedOrigins[g[0]] == n {
				before = g[0]
			}
			if k := len(g) - 1; k >= 0 && g[k].Tag == "::after" && c.generatedOrigins[g[k]] == n {
				after = g[k]
			}
			if before == nil && after == nil {
				return withoutComments(p)
			}
			out := make([]*dom.Node, 0, len(p)+2)
			if before != nil {
				out = append(out, before)
			}
			out = append(out, p...)
			if after != nil {
				out = append(out, after)
			}
			return withoutComments(out)
		}
		if g, ok := c.generated[n]; ok {
			return withoutComments(g)
		}
	}
	return withoutComments(n.Children)
}

// withoutComments returns nodes without comment nodes, which build no box.
// The slice is returned as is when it holds none.
func withoutComments(nodes []*dom.Node) []*dom.Node {
	for i, c := range nodes {
		if !c.IsComment() {
			continue
		}
		out := append([]*dom.Node(nil), nodes[:i]...)
		for _, c := range nodes[i+1:] {
			if !c.IsComment() {
				out = append(out, c)
			}
		}
		return out
	}
	return nodes
}

// GeneratedOrigin maps a synthetic box to its originating element.
func (c *Computed) GeneratedOrigin(n *dom.Node) *dom.Node {
	if c != nil {
		return c.generatedOrigins[n]
	}
	return nil
}

func isGeneratedPseudo(name string) bool { return name == "before" || name == "after" }

// generatedRules strips the pseudo-element only from the compounds used
// for matching; the rule index counts it again for the cascade.
func generatedRules(author []rule, name string) []rule {
	var out []rule
	for _, r := range author {
		gr := r
		gr.sels, gr.selTexts = nil, nil
		for i, sel := range r.sels {
			if sel.pseudoElem != name {
				continue
			}
			sel.parts = slices.Clone(sel.parts)
			sel.parts[len(sel.parts)-1].pseudoElem = ""
			gr.sels = append(gr.sels, sel)
			gr.selTexts = append(gr.selTexts, r.selTexts[i])
		}
		if len(gr.sels) > 0 {
			out = append(out, gr)
		}
	}
	return out
}

func allowsGeneratedChildren(n *dom.Node) bool {
	switch n.Tag {
	case "html", "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "param", "source", "track", "wbr",
		"audio", "canvas", "frame", "iframe", "object", "video", "button", "select", "textarea", "meter", "progress", "svg":
		return false
	}
	return true
}

// validGeneratedContent checks the static syntax, treating an attribute
// reference as an empty string or selecting its explicit fallback.
func validGeneratedContent(v string) bool {
	if hasAttrEnv(v) {
		var ok bool
		v, ok = substituteAttrEnvMode(v, func(string) (string, bool) { return "", false }, 0, true)
		if !ok {
			return false
		}
	}
	_, ok := parseGeneratedContent(v)
	return ok
}

// parseGeneratedContent parses the supported subset: none, normal, or a
// concatenation of CSS string tokens (including the result of attr()).
func parseGeneratedContent(v string) (*string, bool) {
	if len(v) > maxVarLength {
		return nil, false
	}
	v = strings.Trim(v, " \t\r\n\f")
	if strings.EqualFold(v, "none") || strings.EqualFold(v, "normal") {
		return nil, true
	}
	var b strings.Builder
	n := 0
	for v != "" {
		if v[0] != '"' && v[0] != '\'' {
			return nil, false
		}
		quote := v[0]
		i := 1
		for ; i < len(v) && v[i] != quote; i++ {
			switch v[i] {
			case '\n', '\r', '\f':
				return nil, false
			case '\\':
				i++
				if i == len(v) {
					return nil, false
				}
				switch v[i] {
				case '\n', '\f':
					continue
				case '\r':
					if i+1 < len(v) && v[i+1] == '\n' {
						i++
					}
					continue
				}
				j := i
				for ; j < len(v) && j-i < 6 && strings.ContainsRune("0123456789abcdefABCDEF", rune(v[j])); j++ {
				}
				if j == i {
					// A non-hex escape stands for the character itself.
					b.WriteByte(v[i])
					continue
				}
				cp, _ := strconv.ParseUint(v[i:j], 16, 32)
				r := rune(cp)
				if r == 0 || !utf8.ValidRune(r) {
					r = unicode.ReplacementChar
				}
				b.WriteRune(r)
				// A CSS escape consumes one following whitespace token.
				if j < len(v) && strings.ContainsRune(" \t\r\n\f", rune(v[j])) {
					j++
					if v[j-1] == '\r' && j < len(v) && v[j] == '\n' {
						j++
					}
				}
				i = j - 1
			default:
				b.WriteByte(v[i])
			}
		}
		if i == len(v) {
			return nil, false
		}
		n++
		v = strings.TrimLeft(v[i+1:], " \t\r\n\f")
	}
	if n == 0 {
		return nil, false
	}
	s := b.String()
	return &s, true
}

// quoteContentAttr emits a string token, not arbitrary CSS syntax. In
// particular, quotes, escapes, and function syntax in an HTML attribute
// are rendered literally and never interpreted as CSS.
func quoteContentAttr(v string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range v {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n', '\r', '\f':
			b.WriteByte('\\')
			b.WriteString(strconv.FormatInt(int64(r), 16))
			b.WriteByte(' ')
		case 0:
			b.WriteRune(unicode.ReplacementChar)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
