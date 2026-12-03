package css

import (
	"strconv"
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// This file holds the selector engine shared by the cascade and
// CompileSelector (querySelector and friends): tag, class and id selectors,
// attribute selectors, the descendant, child and sibling combinators, and a
// few structural pseudo-classes. A stylesheet selector that fails to parse
// (dynamic pseudo-classes such as :hover, pseudo-elements, and so on) becomes
// a selector that never matches.

type attrSel struct {
	name string
	op   string // "", "=", "~=", "|=", "^=", "$=", "*="
	val  string
	ci   bool
}

type pseudoSel struct {
	name string
	not  []extCompound // arguments of :not()
	a, b int64         // coefficients for the :nth-*() family
}

type extCompound struct {
	tag     string
	id      string
	classes []string
	attrs   []attrSel
	pseudos []pseudoSel
}

// extSelector is a chain of compounds. combs[i] joins parts[i-1] and
// parts[i]: ' ' (descendant), '>', '+' or '~'. combs[0] is unused.
type extSelector struct {
	parts []extCompound
	combs []byte
	never bool // unparseable in a stylesheet: matches nothing
}

// parseSelectorList parses a comma-separated selector list; ok is false
// when any selector is empty or uses unsupported syntax.
func parseSelectorList(s string) ([]extSelector, bool) {
	var out []extSelector
	for _, part := range splitTop(s, ',') {
		sel, ok := parseExtSelector(part)
		if !ok {
			return nil, false
		}
		out = append(out, sel)
	}
	return out, len(out) > 0
}

// splitTop splits s on sep outside quotes, brackets and parentheses.
func splitTop(s string, sep byte) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[' || c == '(':
			depth++
		case c == ']' || c == ')':
			depth--
		case c == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func parseExtSelector(s string) (extSelector, bool) {
	var sel extSelector
	s = strings.TrimSpace(s)
	if s == "" {
		return sel, false
	}
	comb := byte(0)
	i := 0
	for i < len(s) {
		sawSpace := false
		for i < len(s) && isSpace(s[i]) {
			i++
			sawSpace = true
		}
		if i >= len(s) {
			return sel, false // trailing combinator
		}
		if c := s[i]; c == '>' || c == '+' || c == '~' {
			if len(sel.parts) == 0 || comb != 0 {
				return sel, false
			}
			comb = c
			i++
			continue
		}
		if len(sel.parts) > 0 && comb == 0 {
			if !sawSpace {
				return sel, false
			}
			comb = ' '
		}
		// Find the end of this compound.
		start, depth := i, 0
		var quote byte
		for ; i < len(s); i++ {
			c := s[i]
			if quote != 0 {
				if c == '\\' {
					i++
				} else if c == quote {
					quote = 0
				}
				continue
			}
			if c == '"' || c == '\'' {
				quote = c
			} else if c == '[' || c == '(' {
				depth++
			} else if c == ']' || c == ')' {
				depth--
			} else if depth == 0 && (isSpace(c) || c == '>' || c == '+' || c == '~') {
				break
			}
		}
		c, ok := parseExtCompound(s[start:i])
		if !ok {
			return sel, false
		}
		sel.parts = append(sel.parts, c)
		sel.combs = append(sel.combs, comb)
		comb = 0
	}
	if comb != 0 || len(sel.parts) == 0 {
		return sel, false
	}
	return sel, true
}

func isIdentByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c >= 0x80
}

func readIdent(s string, i int) (string, int) {
	j := i
	for j < len(s) && isIdentByte(s[j]) {
		j++
	}
	return s[i:j], j
}

func parseExtCompound(s string) (extCompound, bool) {
	var c extCompound
	if s == "" {
		return c, false
	}
	i := 0
	if s[0] == '*' {
		c.tag = "*"
		i = 1
	} else if isIdentByte(s[0]) {
		var id string
		id, i = readIdent(s, 0)
		c.tag = strings.ToLower(id)
	}
	for i < len(s) {
		switch s[i] {
		case '.', '#':
			kind := s[i]
			id, j := readIdent(s, i+1)
			if id == "" {
				return c, false
			}
			if kind == '.' {
				c.classes = append(c.classes, id)
			} else {
				if c.id != "" {
					return c, false
				}
				c.id = id
			}
			i = j
		case '[':
			end := matchClose(s, i, '[', ']')
			if end < 0 {
				return c, false
			}
			a, ok := parseAttrSel(s[i+1 : end])
			if !ok {
				return c, false
			}
			c.attrs = append(c.attrs, a)
			i = end + 1
		case ':':
			if i+1 < len(s) && s[i+1] == ':' {
				return c, false // pseudo-element
			}
			name, j := readIdent(s, i+1)
			name = strings.ToLower(name)
			p := pseudoSel{name: name}
			if j < len(s) && s[j] == '(' {
				end := matchClose(s, j, '(', ')')
				if end < 0 {
					return c, false
				}
				args := s[j+1 : end]
				switch name {
				case "not":
					for _, arg := range splitTop(args, ',') {
						ac, ok := parseExtCompound(strings.TrimSpace(arg))
						if !ok {
							return c, false
						}
						p.not = append(p.not, ac)
					}
				case "nth-child", "nth-last-child", "nth-of-type", "nth-last-of-type":
					var ok bool
					p.a, p.b, ok = parseAnPlusB(args)
					if !ok {
						return c, false
					}
				default:
					return c, false
				}
				j = end + 1
			} else {
				switch name {
				case "first-child", "last-child", "only-child", "root",
					"first-of-type", "last-of-type", "only-of-type", "empty":
				default:
					return c, false
				}
			}
			c.pseudos = append(c.pseudos, p)
			i = j
		default:
			return c, false
		}
	}
	return c, true
}

// matchClose returns the index of the bracket closing the one at s[i], or
// -1. Quoted text is skipped.
func matchClose(s string, i int, open, closeB byte) int {
	depth := 0
	var quote byte
	for ; i < len(s); i++ {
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
		case '"', '\'':
			quote = c
		case open:
			depth++
		case closeB:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseAttrSel(s string) (attrSel, bool) {
	var a attrSel
	s = strings.TrimSpace(s)
	name, i := readIdent(s, 0)
	if name == "" {
		return a, false
	}
	a.name = strings.ToLower(name)
	rest := strings.TrimSpace(s[i:])
	if rest == "" {
		return a, true
	}
	switch {
	case strings.HasPrefix(rest, "="):
		a.op, rest = "=", rest[1:]
	case len(rest) >= 2 && rest[1] == '=' && strings.IndexByte("~|^$*", rest[0]) >= 0:
		a.op, rest = rest[:2], rest[2:]
	default:
		return a, false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return a, false
	}
	if q := rest[0]; q == '"' || q == '\'' {
		end := strings.IndexByte(rest[1:], q)
		if end < 0 {
			return a, false
		}
		a.val = rest[1 : 1+end]
		rest = strings.TrimSpace(rest[end+2:])
	} else {
		v, j := readIdent(rest, 0)
		if v == "" {
			return a, false
		}
		a.val = v
		rest = strings.TrimSpace(rest[j:])
	}
	switch strings.ToLower(rest) {
	case "":
	case "i":
		a.ci = true
	case "s":
	default:
		return a, false
	}
	return a, true
}

func (a attrSel) matches(n *dom.Node) bool {
	v, has := n.Attr[a.name]
	if !has {
		return false
	}
	want := a.val
	if a.ci {
		v, want = strings.ToLower(v), strings.ToLower(want)
	}
	switch a.op {
	case "":
		return true
	case "=":
		return v == want
	case "~=":
		if want == "" || strings.ContainsAny(want, " \t\n\r\f") {
			return false
		}
		for _, f := range strings.Fields(v) {
			if f == want {
				return true
			}
		}
		return false
	case "|=":
		return v == want || strings.HasPrefix(v, want+"-")
	case "^=":
		return want != "" && strings.HasPrefix(v, want)
	case "$=":
		return want != "" && strings.HasSuffix(v, want)
	case "*=":
		return want != "" && strings.Contains(v, want)
	}
	return false
}

// parseAnPlusB parses the CSS <An+B> microsyntax, without the optional
// "of <selector-list>" clause. Inside the coefficient, whitespace is invalid.
func parseAnPlusB(s string) (a, b int64, ok bool) {
	const whitespace = " \t\n\r\f"
	s = strings.ToLower(strings.Trim(s, whitespace))
	switch s {
	case "odd":
		return 2, 1, true
	case "even":
		return 2, 0, true
	}
	i := strings.IndexByte(s, 'n')
	if i < 0 {
		b, err := strconv.ParseInt(s, 10, 64)
		return 0, b, err == nil
	}
	switch coef := s[:i]; coef {
	case "", "+":
		a = 1
	case "-":
		a = -1
	default:
		var err error
		a, err = strconv.ParseInt(coef, 10, 64)
		if err != nil {
			return 0, 0, false
		}
	}
	rest := strings.TrimLeft(s[i+1:], whitespace)
	if rest == "" {
		return a, 0, true
	}
	sign := rest[0]
	if sign != '+' && sign != '-' {
		return 0, 0, false
	}
	digits := strings.TrimLeft(rest[1:], whitespace)
	if digits == "" || digits[0] < '0' || digits[0] > '9' {
		return 0, 0, false
	}
	b, err := strconv.ParseInt(string(sign)+digits, 10, 64)
	return a, b, err == nil
}

// matchesNth reports whether the 1-based index is a*n+b for an integer n >= 0.
func matchesNth(index int, a, b int64) bool {
	i := int64(index)
	if i <= 0 {
		return false
	}
	switch {
	case a == 0:
		return i == b
	case a > 0:
		// Subtract as unsigned after checking order: the difference can
		// exceed MaxInt64 even though both operands fit in int64.
		return i >= b && (uint64(i)-uint64(b))%uint64(a) == 0
	default:
		return i <= b && (uint64(b)-uint64(i))%(0-uint64(a)) == 0
	}
}

// elementIndex returns n's zero-based sibling index and count, optionally
// considering only elements with the same tag.
func elementIndex(n *dom.Node, ofType bool) (idx, count int) {
	if n.Parent == nil {
		return 0, 1
	}
	idx = -1
	for _, c := range n.Parent.Children {
		if c.IsText() || ofType && c.Tag != n.Tag {
			continue
		}
		if c == n {
			idx = count
		}
		count++
	}
	return idx, count
}

func (p pseudoSel) matches(n *dom.Node) bool {
	switch p.name {
	case "root":
		return n.Parent == nil
	case "first-child", "first-of-type":
		i, _ := elementIndex(n, p.name == "first-of-type")
		return i == 0
	case "last-child", "last-of-type":
		i, count := elementIndex(n, p.name == "last-of-type")
		return i >= 0 && i == count-1
	case "only-child", "only-of-type":
		i, count := elementIndex(n, p.name == "only-of-type")
		return i == 0 && count == 1
	case "nth-child", "nth-of-type":
		i, _ := elementIndex(n, p.name == "nth-of-type")
		return matchesNth(i+1, p.a, p.b)
	case "nth-last-child", "nth-last-of-type":
		i, count := elementIndex(n, p.name == "nth-last-of-type")
		return i >= 0 && matchesNth(count-i, p.a, p.b)
	case "empty":
		for _, c := range n.Children {
			if !c.IsText() || strings.Trim(c.Text, " \t\n\r\f") != "" {
				return false
			}
		}
		return true
	case "not":
		for _, a := range p.not {
			if a.matches(n) {
				return false
			}
		}
		return true
	}
	return false
}

func (c extCompound) matches(n *dom.Node) bool {
	if n.IsText() {
		return false
	}
	if c.tag != "" && c.tag != "*" && c.tag != n.Tag {
		return false
	}
	if c.id != "" && c.id != n.Attr["id"] {
		return false
	}
	if len(c.classes) > 0 {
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
	}
	for _, a := range c.attrs {
		if !a.matches(n) {
			return false
		}
	}
	for _, p := range c.pseudos {
		if !p.matches(n) {
			return false
		}
	}
	return true
}

func (s extSelector) matches(n *dom.Node) bool {
	if s.never || len(s.parts) == 0 {
		return false
	}
	return s.matchAt(len(s.parts)-1, n)
}

// specificity returns (id count, class/attribute/pseudo-class count,
// element count) for the whole selector.
func (s extSelector) specificity() (int, int, int) {
	var a, b, c int
	for _, p := range s.parts {
		pa, pb, pc := p.specificity()
		a, b, c = a+pa, b+pb, c+pc
	}
	return a, b, c
}

// specificity of one compound. :not() counts as its most specific argument
// rather than as a pseudo-class itself.
func (c extCompound) specificity() (int, int, int) {
	var a, b, e int
	if c.id != "" {
		a++
	}
	b += len(c.classes) + len(c.attrs)
	if c.tag != "" && c.tag != "*" {
		e++
	}
	for _, p := range c.pseudos {
		if p.name != "not" {
			b++
			continue
		}
		var ma, mb, me int
		for _, arg := range p.not {
			xa, xb, xe := arg.specificity()
			if xa > ma || xa == ma && (xb > mb || xb == mb && xe > me) {
				ma, mb, me = xa, xb, xe
			}
		}
		a, b, e = a+ma, b+mb, e+me
	}
	return a, b, e
}

func (s extSelector) matchAt(i int, n *dom.Node) bool {
	if !s.parts[i].matches(n) {
		return false
	}
	if i == 0 {
		return true
	}
	switch s.combs[i] {
	case '>':
		return n.Parent != nil && s.matchAt(i-1, n.Parent)
	case '+', '~':
		if n.Parent == nil {
			return false
		}
		var prev []*dom.Node
		for _, c := range n.Parent.Children {
			if c == n {
				break
			}
			if !c.IsText() {
				prev = append(prev, c)
			}
		}
		if s.combs[i] == '+' {
			return len(prev) > 0 && s.matchAt(i-1, prev[len(prev)-1])
		}
		for _, p := range prev {
			if s.matchAt(i-1, p) {
				return true
			}
		}
		return false
	default:
		for a := n.Parent; a != nil; a = a.Parent {
			if s.matchAt(i-1, a) {
				return true
			}
		}
		return false
	}
}
