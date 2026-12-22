package css

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// This file holds the selector engine shared by the cascade and
// CompileSelector (querySelector and friends): tag, class and id selectors,
// attribute selectors, the descendant, child and sibling combinators, and a
// few structural pseudo-classes. A stylesheet selector that fails to parse
// becomes a selector that never matches. Dynamic pseudo-classes such as
// :hover and :target parse, and match only when a MatchEnv reports the
// state. Pseudo-elements are kept separately from DOM matching.

type attrSel struct {
	ns   string // namespace qualifier: "", "*" (any) or "|" (none)
	name string // lower-cased attribute name
	// nameOrig is the attribute name as written; on foreign
	// (non-HTML-namespace) elements the comparison is
	// case-sensitive and uses this form (Issue #866).
	nameOrig string
	op       string // "", "=", "~=", "|=", "^=", "$=", "*="
	val      string
	ci       bool
}

type pseudoSel struct {
	name string
	not  []extSelector // arguments of :not()
	// langs are the language ranges of :lang(), lowercased.
	langs []string
	a, b  int64 // coefficients for the :nth-*() family
	// sels are the arguments of :is() and :where(); of is the "of S" list
	// of :nth-child() and :nth-last-child(); rel are the relative selectors
	// of :has().
	sels []extSelector
	of   []extSelector
	rel  []relSel
	// state marks a dynamic pseudo-class (statePseudoClasses), answered
	// by MatchEnv.State.
	state bool
}

// relSel is a relative selector of :has(): a selector matched against
// elements related to the subject by comb (' ' descendant, '>' child,
// '+' next sibling, '~' following sibling).
type relSel struct {
	comb byte
	sel  extSelector
}

type extCompound struct {
	tag string
	// tagOrig is the type selector as written (tag is lowercased);
	// XML documents match case-sensitively against it.
	tagOrig string
	// tagNS is the namespace qualifier of the type selector:
	// "", "*" (any namespace) or "|" (no namespace). A specific
	// prefix (cp|name) does not parse at all: this engine has no
	// namespace resolver, and the DOM spec makes such selectors
	// invalid for querySelector (Issue #866).
	tagNS   string
	id      string
	classes []string
	attrs   []attrSel
	pseudos []pseudoSel
	// pseudoElem is a trailing ::before, ::after, ::placeholder and so
	// on. A compound with a pseudo-element never matches an element: the
	// cascade can separately match its originating element for layout.
	pseudoElem string
}

// extSelector is a chain of compounds. combs[i] joins parts[i-1] and
// parts[i]: ' ' (descendant), '>', '+' or '~'. combs[0] is unused.
type extSelector struct {
	parts []extCompound
	combs []byte
	never bool // unparseable in a stylesheet: matches nothing
	// pseudoElem is the pseudo-element of the last compound, if any.
	pseudoElem string
}

// knownPseudoElems are the pseudo-elements a selector may name in
// the query grammar (querySelector, :is() and friends): the standard
// names. A known pseudo-element is a valid selector that simply
// matches no element; an unknown one (::example) makes the
// selector invalid, as the DOM spec requires.
var knownPseudoElems = map[string]bool{
	"before": true, "after": true, "first-line": true,
	"first-letter": true, "placeholder": true, "selection": true,
	"marker": true, "backdrop": true, "slotted": true, "part": true,
	"file-selector-button": true, "grammar-error": true,
	"spelling-error": true, "highlight": true, "cue": true,
	"cue-region": true, "target-text": true, "view-transition": true,
	"view-transition-group": true, "view-transition-image-pair": true,
	"view-transition-old": true, "view-transition-new": true,
}

// parseSelectorList parses a comma-separated selector list; ok is false
// when any selector is empty or uses unsupported syntax. Pseudo-elements
// are rejected here (the "of S" list of :nth-child(), :host() and
// friends); the query entry points accept a trailing known
// pseudo-element instead (see CompileSelectorEnv in match.go), and
// stylesheet rules keep them, via parseExtSelector.
func parseSelectorList(s string) ([]extSelector, bool) {
	var out []extSelector
	for _, part := range splitTop(s, ',') {
		sel, ok := parseExtSelector(part)
		if !ok || sel.pseudoElem != "" {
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
		case c == '\\':
			i = skipEscape(s, i)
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
	// Input preprocessing (CSS Syntax): a NUL in the input is
	// replaced with U+FFFD before tokenization, so a bare NUL in
	// an identifier matches an element whose id has U+FFFD there
	// (Issue #866).
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "�")
	}
	// Only ASCII whitespace is trimmed: a non-ASCII space (e.g.
	// U+2003) is an identifier character in CSS, not a separator
	// (Issue #866).
	s = strings.Trim(s, " \t\n\r\f")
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
			if c == '\\' {
				if _, _, ok := readEscape(s, i); !ok && i+1 < len(s) {
					// An invalid escape (a backslash before a
					// newline) belongs to this compound — the
					// compound parser rejects it there — so
					// step over the newline instead of
					// mistaking it for a combinator.
					i++
				} else {
					i = skipEscape(s, i)
				}
			} else if c == '"' || c == '\'' {
				quote = c
			} else if c == '[' || c == '(' {
				depth++
			} else if c == ']' || c == ')' {
				depth--
			} else if depth == 0 && (isSpace(c) || c == '>' || c == '+' || c == '~') {
				break
			}
		}
		if quote != 0 {
			return sel, false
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
	// A pseudo-element can only end the selector.
	for _, p := range sel.parts[:len(sel.parts)-1] {
		if p.pseudoElem != "" {
			return sel, false
		}
	}
	sel.pseudoElem = sel.parts[len(sel.parts)-1].pseudoElem
	return sel, true
}

func isIdentByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c >= 0x80
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// readEscape decodes the CSS escape whose backslash is at s[i]. size is the
// number of raw bytes consumed, including the backslash and, for a hex
// escape, the one whitespace byte (or CRLF pair) that may terminate it. ok is
// false for an invalid escape: a backslash at the end of the input or before
// a newline. (readIdent handles the end-of-input case itself: an escape
// there is valid in an identifier and yields U+FFFD, while a string drops
// it — see decodeStringEscapes.) An escaped NUL yields U+FFFD, as the
// input preprocessing prescribes (Issue #866).
func readEscape(s string, i int) (r rune, size int, ok bool) {
	j := i + 1
	if j >= len(s) {
		return 0, 0, false
	}
	if isHexDigit(s[j]) {
		v, n := 0, 0
		for j < len(s) && n < 6 && isHexDigit(s[j]) {
			d := s[j]
			switch {
			case d >= 'a':
				d = d - 'a' + 10
			case d >= 'A':
				d = d - 'A' + 10
			default:
				d -= '0'
			}
			v = v<<4 | int(d)
			j++
			n++
		}
		if j < len(s) {
			if s[j] == '\r' && j+1 < len(s) && s[j+1] == '\n' {
				j += 2
			} else if isSpace(s[j]) {
				j++
			}
		}
		if v == 0 || v >= 0xD800 && v <= 0xDFFF || v > 0x10FFFF {
			v = 0xFFFD
		}
		return rune(v), j - i, true
	}
	if c := s[j]; c == '\n' || c == '\r' || c == '\f' {
		return 0, 0, false
	}
	r, n := utf8.DecodeRuneInString(s[j:])
	if r == 0 {
		// An escaped NUL becomes U+FFFD (the input stream
		// replaces NUL with U+FFFD before tokenization).
		return 0xFFFD, 1 + n, true
	}
	if r == utf8.RuneError && n <= 1 {
		// Invalid UTF-8: keep the byte as it is.
		return rune(s[j]), 2, true
	}
	return r, 1 + n, true
}

// validIdentStart reports whether an identifier can start at s[i]
// under the CSS identifier grammar: an optional '-' must be
// followed by a letter, '_', a non-ASCII byte, another '-' or an
// escape — never by a digit — and the first byte itself must be a
// letter, '_', a non-ASCII byte or an escape. So "-123" and "123"
// are not identifiers, and "#-123" / ".-123" are invalid selectors
// (Issue #866).
func validIdentStart(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	c := s[i]
	switch {
	case c == '\\':
		return true
	case c == '-':
		if i+1 >= len(s) {
			return false
		}
		d := s[i+1]
		return d == '-' || d == '\\' || d == '_' || d >= 0x80 ||
			(d >= 'a' && d <= 'z') || (d >= 'A' && d <= 'Z')
	default:
		return c == '_' || c >= 0x80 || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
}

// readIdent reads a CSS identifier at s[i:] and returns it with CSS escapes
// decoded, and the raw index just after it. A start that cannot begin
// an identifier (validIdentStart) yields "" without consuming.
func readIdent(s string, i int) (string, int) {
	if !validIdentStart(s, i) {
		return "", i
	}
	j := i
	for j < len(s) && isIdentByte(s[j]) {
		j++
	}
	if j >= len(s) || s[j] != '\\' {
		return s[i:j], j
	}
	var b strings.Builder
	b.WriteString(s[i:j])
	for j < len(s) {
		if isIdentByte(s[j]) {
			b.WriteByte(s[j])
			j++
			continue
		}
		if s[j] != '\\' {
			break
		}
		r, size, ok := readEscape(s, j)
		if !ok {
			if j == len(s)-1 {
				// A backslash at the end of the input is a
				// valid escape in an identifier and yields
				// U+FFFD ("consume an escaped code point"),
				// so "#eof\" selects the id "eof\uFFFD"
				// (Issue #866).
				b.WriteRune(0xFFFD)
				j++
			}
			break
		}
		b.WriteRune(r)
		j += size
	}
	return b.String(), j
}

// decodeStringEscapes decodes the escapes inside a quoted CSS string: hex and
// literal escapes as in an identifier, and a backslash before a newline (a
// line continuation) or at the end is dropped.
func decodeStringEscapes(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if r, size, ok := readEscape(s, i); ok {
			b.WriteRune(r)
			i += size - 1
		} else if i+1 < len(s) {
			// Line continuation: skip the newline (CRLF is one).
			if s[i+1] == '\r' && i+2 < len(s) && s[i+2] == '\n' {
				i++
			}
			i++
		}
	}
	return b.String()
}

// skipEscape returns the index of the last byte of the escape starting at
// the backslash s[i]; an invalid escape is just the backslash itself.
func skipEscape(s string, i int) int {
	if _, size, ok := readEscape(s, i); ok {
		return i + size - 1
	}
	return i
}

func parseExtCompound(s string) (extCompound, bool) {
	var c extCompound
	if s == "" {
		return c, false
	}
	i := 0
	if strings.HasPrefix(s, "*|") || s[0] == '|' {
		// A namespace-qualified type selector: *|name matches any
		// namespace, |name only the null namespace. A specific
		// prefix (cp|name) is not handled here and fails to parse
		// below, as the DOM spec requires (Issue #866).
		if s[0] == '*' {
			c.tagNS = "*"
			i = 2
		} else {
			c.tagNS = "|"
			i = 1
		}
		if i < len(s) && s[i] == '*' {
			c.tag = "*"
			i++
		} else {
			id, j := readIdent(s, i)
			if id == "" {
				return c, false
			}
			c.tag = strings.ToLower(id)
			c.tagOrig = id
			i = j
		}
	} else if s[0] == '*' {
		c.tag = "*"
		i = 1
	} else if isIdentByte(s[0]) || s[0] == '\\' {
		var id string
		id, i = readIdent(s, 0)
		c.tag = strings.ToLower(id)
		c.tagOrig = id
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
				// EOF closes the block (CSS Syntax): an
				// attribute selector missing its ']' at the
				// end of the string is still a selector.
				end = len(s)
			}
			a, ok := parseAttrSel(s[i+1 : end])
			if !ok {
				return c, false
			}
			c.attrs = append(c.attrs, a)
			i = end + 1
		case ':':
			if i+1 < len(s) && s[i+1] == ':' {
				// Pseudo-element: it must end the compound. A
				// functional one (::slotted(), ::part(),
				// ::highlight()) has its argument consumed;
				// the argument is not interpreted, as the
				// pseudo-element matches no element here.
				name, j := readIdent(s, i+2)
				if name == "" {
					return c, false
				}
				if j < len(s) && s[j] == '(' {
					end := matchClose(s, j, '(', ')')
					if end < 0 {
						// EOF closes the block (CSS Syntax).
						j = len(s)
					} else {
						j = end + 1
					}
				}
				if j != len(s) {
					return c, false
				}
				c.pseudoElem = normalizePseudoElem(strings.ToLower(name))
				i = j
				continue
			}
			name, j := readIdent(s, i+1)
			name = strings.ToLower(name)
			p := pseudoSel{name: name}
			if j < len(s) && s[j] == '(' {
				end := matchClose(s, j, '(', ')')
				if end < 0 {
					// EOF closes the block (CSS Syntax).
					end = len(s)
				}
				args := s[j+1 : end]
				switch name {
				case "lang":
					// :lang(<language-range>#): each range
					// is an identifier or a string.
					for _, part := range splitTop(args, ',') {
						r, ok := parseLangRange(part)
						if !ok {
							return c, false
						}
						p.langs = append(p.langs, r)
					}
					if len(p.langs) == 0 {
						return c, false
					}
				case "not":
					for _, arg := range splitTop(args, ',') {
						as, ok := parseExtSelector(strings.TrimSpace(arg))
						if !ok || as.pseudoElem != "" {
							return c, false
						}
						p.not = append(p.not, as)
					}
				case "is", "where":
					// Forgiving list: invalid branches are
					// dropped, and a list whose branches all
					// dropped is still valid — it simply
					// matches nothing (Issue #866). An empty
					// argument list, or a branch carrying a
					// pseudo-element, stays invalid.
					if strings.TrimSpace(args) == "" {
						return c, false
					}
					for _, part := range splitTop(args, ',') {
						if sel, ok := parseExtSelector(part); ok {
							if sel.pseudoElem != "" {
								return c, false
							}
							p.sels = append(p.sels, sel)
						}
					}
				case "has":
					// Forgiving list: invalid branches are dropped.
					for _, arg := range splitTop(args, ',') {
						if rs, ok := parseRelSel(arg); ok {
							p.rel = append(p.rel, rs)
						}
					}
					if len(p.rel) == 0 {
						return c, false
					}
				case "nth-child", "nth-last-child":
					an, of := splitNthOf(args)
					var ok bool
					if p.a, p.b, ok = parseAnPlusB(an); !ok {
						return c, false
					}
					if of != "" {
						if p.of, ok = parseSelectorList(of); !ok {
							return c, false
						}
					}
				case "nth-of-type", "nth-last-of-type":
					var ok bool
					p.a, p.b, ok = parseAnPlusB(args)
					if !ok {
						return c, false
					}
				case "host":
					// :host(<selector-list>): the argument is a
					// full selector list matched against the
					// host element.
					var ok bool
					if p.sels, ok = parseSelectorList(args); !ok {
						return c, false
					}
				default:
					return c, false
				}
				j = end + 1
			} else {
				switch name {
				case "first-child", "last-child", "only-child", "root", "scope",
					"first-of-type", "last-of-type", "only-of-type", "empty", "checked", "defined",
					"enabled", "disabled",
					"valid", "invalid", "required", "optional",
					"read-only", "read-write", "in-range", "out-of-range", "host":
				case "before", "after", "first-line", "first-letter":
					// Legacy single-colon pseudo-elements.
					if j != len(s) {
						return c, false
					}
					c.pseudoElem = normalizePseudoElem(name)
					i = j
					continue
				case "any-link", "link":
				default:
					if !statePseudoClasses[name] {
						// Other unsupported pseudo-classes make the
						// selector invalid.
						return c, false
					}
					// Dynamic pseudo-classes (:target, :hover,
					// :focus, ...) are valid; whether they hold is
					// asked of the matching environment.
					p.state = true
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
		case '\\':
			i = skipEscape(s, i)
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
	// A namespace qualifier: *|name matches the local name in
	// any namespace, |name only in the null namespace. A specific
	// prefix (xml|lang) fails to parse, as the DOM spec requires
	// for querySelector (Issue #866).
	if strings.HasPrefix(s, "*|") {
		a.ns = "*"
		s = strings.TrimSpace(s[2:])
	} else if strings.HasPrefix(s, "|") {
		a.ns = "|"
		s = strings.TrimSpace(s[1:])
	}
	name, i := readIdent(s, 0)
	if name == "" {
		return a, false
	}
	a.name = strings.ToLower(name)
	a.nameOrig = name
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
		// Find the closing quote; a backslash escapes the next byte, so
		// [a="x\"y"] holds the value x"y.
		end := -1
		for j := 1; j < len(rest); j++ {
			if rest[j] == '\\' {
				j++
			} else if rest[j] == q {
				end = j
				break
			}
		}
		if end < 0 {
			return a, false
		}
		a.val = decodeStringEscapes(rest[1:end])
		rest = strings.TrimSpace(rest[end+1:])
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

// lookup finds the attribute value the selector refers to. With
// no qualifier (or |), the attribute must be in the null
// namespace, which is exactly a plain storage key — a namespaced
// attribute lives under an encoded key and never leaks into the
// plain lookup. With *, any attribute whose local name matches
// counts, whatever its namespace (Issue #866).
func (a attrSel) lookup(n *dom.Node) (string, bool) {
	if a.ns == "*" {
		if v, ok := n.Attr[a.name]; ok {
			return v, true
		}
		for _, e := range n.AttrEntries() {
			if e.Local == a.name {
				return e.Value, true
			}
		}
		return "", false
	}
	if n.NS != "" && n.NS != "http://www.w3.org/1999/xhtml" {
		// A foreign element (SVG, MathML, ...): attribute names
		// are case-sensitive, so the selector's name as written
		// must equal the attribute's qualified name — [viewBox]
		// matches an SVG element's viewBox but not a viewbox
		// (Issue #866).
		for _, e := range n.AttrEntries() {
			if e.Name == a.nameOrig {
				return e.Value, true
			}
		}
		return "", false
	}
	v, has := n.Attr[a.name]
	return v, has
}

func (a attrSel) matches(n *dom.Node) bool {
	v, has := a.lookup(n)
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
		return hasWord(v, want)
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
		if notElem(c) || ofType && c.Tag != n.Tag {
			continue
		}
		if c == n {
			idx = count
		}
		count++
	}
	return idx, count
}

// isChecked reports the :checked state of n: a checked checkbox or radio
// input, or a selected option. Script-set state (FormChecked/FormSelected)
// overrides the markup attribute, as in internal/form.
func isChecked(n *dom.Node) bool {
	switch n.Tag {
	case "input":
		t := strings.ToLower(n.Attr["type"])
		if t != "checkbox" && t != "radio" {
			return false
		}
		if n.FormChecked != nil {
			return *n.FormChecked
		}
		_, has := n.Attr["checked"]
		return has
	case "option":
		return optionChecked(n)
	}
	return false
}

// optionChecked reports an option's selectedness with the same rules as
// internal/form (selectedOptions): a live FormSelected wins over the
// selected attribute; in a single select the last marked option wins,
// and when none is marked (and no option carries a live override) the
// first non-disabled option is selected.
func optionChecked(n *dom.Node) bool {
	sel := n.Parent
	if sel != nil && sel.Tag == "optgroup" {
		sel = sel.Parent
	}
	if sel == nil || sel.Tag != "select" {
		if n.FormSelected != nil {
			return *n.FormSelected
		}
		_, has := n.Attr["selected"]
		return has
	}
	var opts []*dom.Node
	var find func(m *dom.Node)
	find = func(m *dom.Node) {
		for _, c := range m.Children {
			switch c.Tag {
			case "option":
				opts = append(opts, c)
			case "optgroup":
				find(c)
			}
		}
	}
	find(sel)
	on := func(o *dom.Node) bool {
		if o.FormSelected != nil {
			return *o.FormSelected
		}
		_, has := o.Attr["selected"]
		return has
	}
	if _, multiple := sel.Attr["multiple"]; multiple {
		return on(n)
	}
	var last *dom.Node
	explicit := false
	for _, o := range opts {
		if o.FormSelected != nil {
			explicit = true
		}
		if on(o) {
			last = o
		}
	}
	if last != nil {
		return n == last
	}
	if explicit {
		return false
	}
	for _, o := range opts {
		if !optionDisabledCSS(o) {
			return n == o
		}
	}
	return false
}

// optionDisabledCSS mirrors form's optionDisabled: the option itself or
// its optgroup carries a disabled attribute.
func optionDisabledCSS(o *dom.Node) bool {
	if _, ok := o.Attr["disabled"]; ok {
		return true
	}
	if g := o.Parent; g != nil && g.Tag == "optgroup" {
		_, ok := g.Attr["disabled"]
		return ok
	}
	return false
}

// disableableElement reports whether n can be :enabled or :disabled. Per
// HTML "Pseudo-classes", only button, input, select, textarea, optgroup,
// option and fieldset take part; input is not distinguished by type.
func disableableElement(n *dom.Node) bool {
	switch n.Tag {
	case "button", "input", "select", "textarea", "optgroup", "option", "fieldset":
		return true
	}
	return false
}

// isEnabledState reports :enabled: a disableable element that is not
// actually disabled.
func isEnabledState(n *dom.Node) bool {
	return disableableElement(n) && !isDisabledState(n)
}

// isDisabledState reports :disabled following the HTML "actually disabled"
// rules: the element's own disabled attribute, an option in a disabled
// optgroup (as optionDisabledCSS), an option or optgroup inside a disabled
// select, or any disableable element inside a disabled fieldset, except
// within that fieldset's first legend element child.
func isDisabledState(n *dom.Node) bool {
	if !disableableElement(n) {
		return false
	}
	if _, ok := n.Attr["disabled"]; ok {
		return true
	}
	if n.Tag == "option" && optionDisabledCSS(n) {
		return true
	}
	child := n
	for a := n.Parent; a != nil; child, a = a, a.Parent {
		switch a.Tag {
		case "select":
			if n.Tag == "option" || n.Tag == "optgroup" {
				if _, ok := a.Attr["disabled"]; ok {
					return true
				}
			}
		case "fieldset":
			if _, ok := a.Attr["disabled"]; ok && child != firstLegendChild(a) {
				return true
			}
		}
	}
	return false
}

// firstLegendChild returns fs's first legend element child, or nil.
func firstLegendChild(fs *dom.Node) *dom.Node {
	for _, c := range fs.Children {
		if !notElem(c) && c.Tag == "legend" {
			return c
		}
	}
	return nil
}

// --- Form validity pseudo-classes (Issue #866) -------------------
//
// :valid / :invalid and their companions are answered from a
// deliberately small slice of constraint validation: the
// value-missing state of required controls (the case the WPT
// suites exercise). Type, pattern and length constraints are not
// evaluated here, matching the engine's lack of a full validity
// implementation.

// validityCandidate reports whether n is a candidate for
// constraint validation: a submittable element that is not barred
// (disabled, or an input of type hidden).
func validityCandidate(n *dom.Node) bool {
	switch n.Tag {
	case "input":
		if strings.ToLower(strings.TrimSpace(n.Attr["type"])) == "hidden" {
			return false
		}
	case "select", "textarea", "button":
	default:
		return false
	}
	_, disabled := n.Attr["disabled"]
	return !disabled
}

// controlValue is the live value of a control: the script-set
// FormValue when present, else the value attribute (for a
// textarea, its text).
func controlValue(n *dom.Node) string {
	if n.FormValue != nil {
		return *n.FormValue
	}
	if n.Tag == "textarea" {
		var sb strings.Builder
		var walk func(m *dom.Node)
		walk = func(m *dom.Node) {
			for _, c := range m.Children {
				if c.IsText() {
					sb.WriteString(c.Text)
				} else {
					walk(c)
				}
			}
		}
		walk(n)
		return sb.String()
	}
	return n.Attr["value"]
}

// optionValueCSS is an option's value: its value attribute, else
// its text.
func optionValueCSS(o *dom.Node) string {
	if v, ok := o.Attr["value"]; ok {
		return v
	}
	var sb strings.Builder
	var walk func(m *dom.Node)
	walk = func(m *dom.Node) {
		for _, c := range m.Children {
			if c.IsText() {
				sb.WriteString(c.Text)
			} else {
				walk(c)
			}
		}
	}
	walk(o)
	return sb.String()
}

// selectOptions lists a select's option descendants in tree order.
func selectOptions(sel *dom.Node) []*dom.Node {
	var opts []*dom.Node
	var walk func(m *dom.Node)
	walk = func(m *dom.Node) {
		for _, c := range m.Children {
			switch c.Tag {
			case "option":
				opts = append(opts, c)
			case "optgroup":
				walk(c)
			}
		}
	}
	walk(sel)
	return opts
}

// valueMissing reports the value-missing validity state of a
// candidate control: a required control with no value (for a
// radio, no checked button in its group; for a select, no
// selection or only the placeholder label option selected).
func valueMissing(n *dom.Node) bool {
	if _, required := n.Attr["required"]; !required {
		return false
	}
	switch n.Tag {
	case "input":
		switch strings.ToLower(strings.TrimSpace(n.Attr["type"])) {
		case "checkbox":
			return !isChecked(n)
		case "radio":
			// The group is every radio with the same name in
			// the same tree; if any is checked, none suffer.
			name := n.Attr["name"]
			root := n
			for root.Parent != nil {
				root = root.Parent
			}
			anyChecked, anyRequired := false, false
			var walk func(m *dom.Node)
			walk = func(m *dom.Node) {
				if m.Tag == "input" && strings.ToLower(strings.TrimSpace(m.Attr["type"])) == "radio" && m.Attr["name"] == name {
					if isChecked(m) {
						anyChecked = true
					}
					if _, req := m.Attr["required"]; req {
						anyRequired = true
					}
				}
				for _, c := range m.Children {
					walk(c)
				}
			}
			walk(root)
			return anyRequired && !anyChecked
		default:
			return controlValue(n) == ""
		}
	case "textarea":
		return controlValue(n) == ""
	case "select":
		opts := selectOptions(n)
		var selected []*dom.Node
		for _, o := range opts {
			if optionChecked(o) {
				selected = append(selected, o)
			}
		}
		if len(selected) == 0 {
			return true
		}
		// The placeholder label option is the first option
		// child whose value is the empty string.
		if len(opts) > 0 && selected[0] == opts[0] && optionValueCSS(opts[0]) == "" {
			return true
		}
		return false
	}
	return false
}

// suffersInvalidity is the (partial) validity state: only the
// value-missing constraint is evaluated.
func suffersInvalidity(n *dom.Node) bool {
	return validityCandidate(n) && valueMissing(n)
}

// anyInvalidDescendant reports whether some descendant of n is a
// candidate control suffering from a validity error — the state
// that makes a form or fieldset :invalid.
func anyInvalidDescendant(n *dom.Node) bool {
	found := false
	var walk func(m *dom.Node)
	walk = func(m *dom.Node) {
		for _, c := range m.Children {
			if suffersInvalidity(c) {
				found = true
				return
			}
			walk(c)
			if found {
				return
			}
		}
	}
	walk(n)
	return found
}

// isInvalidPseudo reports :invalid: a candidate control that
// suffers, or a form / fieldset with an invalid descendant.
func isInvalidPseudo(n *dom.Node) bool {
	if suffersInvalidity(n) {
		return true
	}
	if n.Tag == "form" || n.Tag == "fieldset" {
		return anyInvalidDescendant(n)
	}
	return false
}

// isValidPseudo reports :valid: a candidate control that does not
// suffer, or a form / fieldset with no invalid descendant.
func isValidPseudo(n *dom.Node) bool {
	if validityCandidate(n) {
		return !valueMissing(n)
	}
	if n.Tag == "form" || n.Tag == "fieldset" {
		return !anyInvalidDescendant(n)
	}
	return false
}

// isRequiredPseudo reports :required (required=true) or
// :optional: an input, select or textarea carrying — or not
// carrying — the required attribute.
func isRequiredPseudo(n *dom.Node, required bool) bool {
	switch n.Tag {
	case "input", "select", "textarea":
	default:
		return false
	}
	_, has := n.Attr["required"]
	return has == required
}

// isReadWrite reports :read-write: an editable input or textarea
// (not read-only, not disabled), or a contenteditable element.
// Everything else is :read-only.
func isReadWrite(n *dom.Node) bool {
	switch n.Tag {
	case "input":
		if strings.ToLower(strings.TrimSpace(n.Attr["type"])) == "hidden" {
			return false
		}
	case "textarea":
	default:
		if ce, ok := n.Attr["contenteditable"]; ok {
			return !strings.EqualFold(ce, "false")
		}
		return false
	}
	if _, ro := n.Attr["readonly"]; ro {
		return false
	}
	_, dis := n.Attr["disabled"]
	return !dis
}

// rangePseudoState answers :in-range (1), :out-of-range (-1) or
// neither (0) for a number-like input with a min or max: only a
// value that parses is compared; an empty value is in range.
func rangePseudoState(n *dom.Node) int {
	if n.Tag != "input" {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(n.Attr["type"])) {
	case "number", "range", "date", "month", "week", "time", "datetime-local":
	default:
		return 0
	}
	minS, hasMin := n.Attr["min"]
	maxS, hasMax := n.Attr["max"]
	if !hasMin && !hasMax {
		return 0
	}
	v := controlValue(n)
	if v == "" {
		return 1
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0
	}
	if hasMin {
		if lo, err := strconv.ParseFloat(minS, 64); err == nil && f < lo {
			return -1
		}
	}
	if hasMax {
		if hi, err := strconv.ParseFloat(maxS, 64); err == nil && f > hi {
			return -1
		}
	}
	return 1
}

func (p pseudoSel) matches(n, scope *dom.Node, def definedFn) bool {
	if p.state {
		return def != nil && def.State != nil && def.State(p.name, n)
	}
	switch p.name {
	case "root":
		return n.Parent == nil
	case "scope":
		return n == scope || (scope == nil && n.Parent == nil)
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
		if len(p.of) > 0 {
			return p.nthOf(n, scope, def)
		}
		i, _ := elementIndex(n, p.name == "nth-of-type")
		return matchesNth(i+1, p.a, p.b)
	case "nth-last-child", "nth-last-of-type":
		if len(p.of) > 0 {
			return p.nthOf(n, scope, def)
		}
		i, count := elementIndex(n, p.name == "nth-last-of-type")
		return i >= 0 && matchesNth(count-i, p.a, p.b)
	case "is", "where":
		return matchesAny(p.sels, n, scope, def)
	case "has":
		for _, rs := range p.rel {
			if hasRelated(n, rs, scope, def) {
				return true
			}
		}
		return false
	case "checked":
		return isChecked(n)
	case "enabled":
		return isEnabledState(n)
	case "disabled":
		return isDisabledState(n)
	case "host":
		// :host matches the host element of the shadow tree the
		// selector is evaluated in (the scope's shadow root);
		// :host(sel) also requires the host to match sel. In a
		// document context it matches nothing (Issue #866).
		if scope == nil || scope.ShadowHost == nil || n != scope.ShadowHost {
			return false
		}
		if len(p.sels) > 0 {
			return matchesAny(p.sels, n, scope, def)
		}
		return true
	case "valid":
		return isValidPseudo(n)
	case "invalid":
		return isInvalidPseudo(n)
	case "required":
		return isRequiredPseudo(n, true)
	case "optional":
		return isRequiredPseudo(n, false)
	case "read-only":
		return !isReadWrite(n)
	case "read-write":
		return isReadWrite(n)
	case "in-range":
		return rangePseudoState(n) > 0
	case "out-of-range":
		return rangePseudoState(n) < 0
	case "any-link", "link":
		// No visited history is kept, so every link is unvisited.
		return isLink(n)
	case "defined":
		// Approximation: an element is defined unless its tag contains a
		// hyphen (a custom element name) and the registry does not know
		// it. Customized built-ins (is=) and reserved names such as
		// annotation-xml are not considered. Without a checker, every
		// hyphenated tag counts as undefined.
		if !strings.Contains(n.Tag, "-") {
			return true
		}
		return def != nil && def.Defined != nil && def.Defined(n.Tag)
	case "empty":
		// :empty counts element and content children: even a
		// whitespace-only text node disqualifies, while comments
		// and processing instructions do not count (Selectors 4).
		for _, c := range n.Children {
			if c.IsComment() || c.Tag == "#processing-instruction" {
				continue
			}
			if !c.IsText() || c.Text != "" {
				return false
			}
		}
		return true
	case "not":
		for _, a := range p.not {
			if a.matchesScoped(n, scope, def) {
				return false
			}
		}
		return true
	case "lang":
		return matchesLang(n, p.langs)
	}
	return false
}

// parseLangRange parses one :lang() argument: an identifier or a
// quoted string, returned lowercased.
func parseLangRange(part string) (string, bool) {
	part = strings.TrimSpace(part)
	if part == "" {
		return "", false
	}
	if q := part[0]; q == '"' || q == '\'' {
		end := -1
		for j := 1; j < len(part); j++ {
			if part[j] == '\\' {
				j++
			} else if part[j] == q {
				end = j
				break
			}
		}
		if end < 0 || strings.TrimSpace(part[end+1:]) != "" {
			return "", false
		}
		return strings.ToLower(unescapeString(part[1:end])), true
	}
	id, j := readIdent(part, 0)
	if id == "" || j != len(part) {
		return "", false
	}
	return strings.ToLower(id), true
}

// matchesLang reports whether the element's language — the value of
// the nearest lang (or xml:lang) attribute on the element or an
// ancestor — matches one of the :lang() ranges: equal to the range,
// or the range followed by a "-" (Selectors 4 language-range
// matching). An element with no language matches nothing.
func matchesLang(n *dom.Node, ranges []string) bool {
	lang := ""
	for e := n; e != nil; e = e.Parent {
		if e.Tag == "" || e.Tag[0] == '#' {
			continue // not an element
		}
		if v, ok := e.Attr["lang"]; ok {
			lang = v
			break
		}
		if v, ok := e.Attr["xml:lang"]; ok {
			lang = v
			break
		}
	}
	if lang == "" {
		return false
	}
	lang = strings.ToLower(lang)
	for _, r := range ranges {
		if r == "*" || lang == r || strings.HasPrefix(lang, r+"-") {
			return true
		}
	}
	return false
}

// parseRelSel parses one relative selector of :has(): an optional leading
// combinator (> + ~) followed by a selector; no combinator means descendant.
func parseRelSel(arg string) (relSel, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return relSel{}, false
	}
	comb := byte(' ')
	if c := arg[0]; c == '>' || c == '+' || c == '~' {
		comb = c
		arg = strings.TrimSpace(arg[1:])
	}
	sel, ok := parseExtSelector(arg)
	if !ok || sel.pseudoElem != "" || selectorContainsHas(sel) {
		return relSel{}, false
	}
	return relSel{comb: comb, sel: sel}, true
}

// selectorContainsHas reports whether sel contains a :has() at any
// nesting depth, including inside :is(), :where(), :not() and the "of"
// list of :nth-child(). Selectors Level 4 forbids :has() inside :has(),
// so a relative selector containing one is invalid.
func selectorContainsHas(sel extSelector) bool {
	for _, part := range sel.parts {
		if compoundContainsHas(part) {
			return true
		}
	}
	return false
}

func compoundContainsHas(c extCompound) bool {
	for _, p := range c.pseudos {
		if p.name == "has" {
			return true
		}
		for _, sel := range p.sels {
			if selectorContainsHas(sel) {
				return true
			}
		}
		for _, sel := range p.of {
			if selectorContainsHas(sel) {
				return true
			}
		}
		for _, rel := range p.rel {
			if selectorContainsHas(rel.sel) {
				return true
			}
		}
		for _, sel := range p.not {
			if selectorContainsHas(sel) {
				return true
			}
		}
	}
	return false
}

// splitNthOf splits the argument of :nth-child() into the An+B part and
// the selector list after the keyword "of" (empty when there is none).
func splitNthOf(args string) (an, of string) {
	l := strings.ToLower(args)
	for i := 1; i+2 < len(l); i++ {
		if l[i] == 'o' && l[i+1] == 'f' && isSpace(l[i-1]) && isSpace(l[i+2]) {
			return strings.TrimSpace(args[:i]), strings.TrimSpace(args[i+2:])
		}
	}
	return args, ""
}

func matchesAny(sels []extSelector, n, scope *dom.Node, def definedFn) bool {
	for _, s := range sels {
		if s.matchesScoped(n, scope, def) {
			return true
		}
	}
	return false
}

// nthOf matches :nth-child(an+b of S) and :nth-last-child(an+b of S): n
// must itself match S, and is counted among the siblings that match S.
func (p pseudoSel) nthOf(n, scope *dom.Node, def definedFn) bool {
	if !matchesAny(p.of, n, scope, def) {
		return false
	}
	if n.Parent == nil {
		return matchesNth(1, p.a, p.b)
	}
	found, count := -1, 0
	for _, c := range n.Parent.Children {
		if notElem(c) || !matchesAny(p.of, c, scope, def) {
			continue
		}
		if c == n {
			found = count
		}
		count++
	}
	if found < 0 {
		return false
	}
	if p.name == "nth-last-child" {
		return matchesNth(count-found, p.a, p.b)
	}
	return matchesNth(found+1, p.a, p.b)
}

// related returns the elements related to n by comb, in document order.
func related(n *dom.Node, comb byte) []*dom.Node {
	var out []*dom.Node
	switch comb {
	case '>':
		for _, c := range n.Children {
			if !notElem(c) {
				out = append(out, c)
			}
		}
	case '+', '~':
		if n.Parent == nil {
			return nil
		}
		after := false
		for _, c := range n.Parent.Children {
			if c == n {
				after = true
				continue
			}
			if !after || notElem(c) {
				continue
			}
			out = append(out, c)
			if comb == '+' {
				break
			}
		}
	default:
		var walk func(p *dom.Node)
		walk = func(p *dom.Node) {
			for _, c := range p.Children {
				if notElem(c) {
					continue
				}
				out = append(out, c)
				walk(c)
			}
		}
		walk(n)
	}
	return out
}

// hasRelated reports whether some element related to n by rs.comb matches
// the relative selector, reading its compounds left to right from there.
func hasRelated(n *dom.Node, rs relSel, scope *dom.Node, def definedFn) bool {
	if len(rs.sel.parts) == 0 {
		return false
	}
	for _, cand := range related(n, rs.comb) {
		if rs.sel.parts[0].matches(cand, scope, def) && matchForward(rs.sel, 0, cand, scope, def) {
			return true
		}
	}
	return false
}

// matchForward continues a relative selector from the element cur that
// matched sel.parts[i].
func matchForward(sel extSelector, i int, cur, scope *dom.Node, def definedFn) bool {
	if i == len(sel.parts)-1 {
		return true
	}
	for _, cand := range related(cur, sel.combs[i+1]) {
		if sel.parts[i+1].matches(cand, scope, def) && matchForward(sel, i+1, cand, scope, def) {
			return true
		}
	}
	return false
}

// scanWords calls visit for each whitespace-separated word of s, with
// the same splitting semantics as strings.Fields (unicode.IsSpace), until
// visit returns false. ASCII text takes a byte-wise fast path. Nothing is
// allocated: selector matching scans class attributes for every candidate
// rule (millions of times on a large page, Issue #658).
func scanWords(s string, visit func(string) bool) {
	start := -1
	i := 0
	for i < len(s) {
		c := s[i]
		var sp bool
		size := 1
		if c < 0x80 {
			sp = c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
		} else {
			r, sz := utf8.DecodeRuneInString(s[i:])
			sp = unicode.IsSpace(r)
			size = sz
		}
		if sp {
			if start >= 0 {
				if !visit(s[start:i]) {
					return
				}
				start = -1
			}
		} else if start < 0 {
			start = i
		}
		i += size
	}
	if start >= 0 {
		visit(s[start:])
	}
}

// hasWord reports whether the whitespace-separated list s contains want.
func hasWord(s, want string) bool {
	found := false
	scanWords(s, func(w string) bool {
		if w == want {
			found = true
			return false
		}
		return true
	})
	return found
}

// classesMatch reports whether every class in wants appears in the class
// attribute have. The tokens of have come from classTokens, so a class
// attribute tested against many candidate selectors is split only once
// (Issue #739); a have the cache refuses falls back to a scan.
func classesMatch(have string, wants []string) bool {
	if set, ok := classTokens.get(have); ok {
		for _, want := range wants {
			if _, hit := set[want]; !hit {
				return false
			}
		}
		return true
	}
	return classesMatchScan(have, wants)
}

// classesMatchScan is classesMatch without the cache, in one pass over have.
func classesMatchScan(have string, wants []string) bool {
	if len(wants) == 1 {
		return hasWord(have, wants[0])
	}
	if len(wants) > 64 {
		for _, want := range wants {
			if !hasWord(have, want) {
				return false
			}
		}
		return true
	}
	var found uint64
	need := uint64(1)<<uint(len(wants)) - 1
	scanWords(have, func(w string) bool {
		for i, want := range wants {
			if w == want {
				found |= 1 << uint(i)
			}
		}
		return found != need
	})
	return found == need
}

// localNameMatches reports whether a type selector matches a
// namespaced element by its local name: a type selector without
// a namespace component matches on the local name, so in an XML
// document "entries" finds <ns2:entries>. Only elements with a
// prefix take this path; HTML-parsed elements never have one.
// tagMatches reports whether the compound's type selector
// matches n (Issue #866). The comparison is against the
// element's local name, so an unprefixed selector matches a
// prefixed element (cp:coreProperties) as the DOM spec requires
// for querySelector. Elements in the HTML-document namespaces
// (XHTML, SVG, MathML) compare ASCII case-insensitively;
// elements in any other namespace (XML documents) compare
// case-sensitively against the selector as written. The *|
// qualifier matches any namespace, | only the null namespace.
func (c extCompound) tagMatches(n *dom.Node) bool {
	if c.tag == "*" {
		return c.tagNS != "|" || n.NS == ""
	}
	if c.tagNS == "|" && n.NS != "" {
		return false
	}
	local := n.Tag
	if n.Prefix != "" {
		local = n.Tag[len(n.Prefix)+1:]
	}
	switch n.NS {
	case "http://www.w3.org/1999/xhtml", "http://www.w3.org/2000/svg", "http://www.w3.org/1998/Math/MathML":
		return c.tag == strings.ToLower(local) || c.tag == strings.ToLower(n.Tag)
	}
	return c.tagOrig == local || c.tagOrig == n.Tag
}

func (c extCompound) matches(n, scope *dom.Node, def definedFn) bool {
	if notElem(n) || c.pseudoElem != "" {
		return false
	}
	if c.tag != "" && !c.tagMatches(n) {
		return false
	}
	if c.id != "" && c.id != n.Attr["id"] {
		return false
	}
	if len(c.classes) > 0 && !classesMatch(n.Attr["class"], c.classes) {
		return false
	}
	for _, a := range c.attrs {
		if !a.matches(n) {
			return false
		}
	}
	for _, p := range c.pseudos {
		if !p.matches(n, scope, def) {
			return false
		}
	}
	return true
}

func (s extSelector) matches(n *dom.Node) bool {
	return s.matchesScoped(n, nil, nil)
}

// matchesDefined is matches with a :defined checker (Issue #571).
func (s extSelector) matchesDefined(n *dom.Node, def definedFn) bool {
	return s.matchesScoped(n, nil, def)
}

// notElem reports whether n is a text or comment node, i.e. not an element.
func notElem(n *dom.Node) bool { return n.IsText() || n.IsComment() }

func (s extSelector) matchesScoped(n, scope *dom.Node, def definedFn) bool {
	if s.never || len(s.parts) == 0 || n.IsComment() {
		return false
	}
	return s.matchAt(len(s.parts)-1, n, scope, def)
}

// maxSpecificity returns the most specific of the selectors, as :is() and
// :has() take the specificity of their most specific argument.
func maxSpecificity(sels []extSelector) (a, b, c int) {
	for _, s := range sels {
		xa, xb, xc := s.specificity()
		if xa > a || xa == a && (xb > b || xb == b && xc > c) {
			a, b, c = xa, xb, xc
		}
	}
	return a, b, c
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
	if c.pseudoElem != "" {
		e++
	}
	for _, p := range c.pseudos {
		switch p.name {
		case "where":
			continue // :where() has no specificity
		case "is", "has":
			ma, mb, me := maxSpecificity(p.sels)
			if p.name == "has" {
				var rel []extSelector
				for _, rs := range p.rel {
					rel = append(rel, rs.sel)
				}
				ma, mb, me = maxSpecificity(rel)
			}
			a, b, e = a+ma, b+mb, e+me
			continue
		case "nth-child", "nth-last-child":
			// A pseudo-class plus the most specific selector of "of S".
			ma, mb, me := maxSpecificity(p.of)
			a, b, e = a+ma, b+mb+1, e+me
			continue
		}
		if p.name != "not" {
			b++
			continue
		}
		ma, mb, me := maxSpecificity(p.not)
		a, b, e = a+ma, b+mb, e+me
	}
	return a, b, e
}

// selectorParent returns the parent selector matching walks to:
// the parent of a node whose parent is a shadow root is the shadow
// tree's host, because the root itself is not an element and is
// transparent to the combinators inside its tree (Issue #866).
func selectorParent(n *dom.Node) *dom.Node {
	p := n.Parent
	if p != nil && p.ShadowHost != nil {
		return p.ShadowHost
	}
	return p
}

func (s extSelector) matchAt(i int, n, scope *dom.Node, def definedFn) bool {
	if !s.parts[i].matches(n, scope, def) {
		return false
	}
	if i == 0 {
		return true
	}
	switch s.combs[i] {
	case '>':
		p := selectorParent(n)
		return p != nil && s.matchAt(i-1, p, scope, def)
	case '+', '~':
		if n.Parent == nil {
			return false
		}
		var prev []*dom.Node
		for _, c := range n.Parent.Children {
			if c == n {
				break
			}
			if !notElem(c) {
				prev = append(prev, c)
			}
		}
		if s.combs[i] == '+' {
			return len(prev) > 0 && s.matchAt(i-1, prev[len(prev)-1], scope, def)
		}
		for _, p := range prev {
			if s.matchAt(i-1, p, scope, def) {
				return true
			}
		}
		return false
	default:
		for a := selectorParent(n); a != nil; a = selectorParent(a) {
			if s.matchAt(i-1, a, scope, def) {
				return true
			}
		}
		return false
	}
}

// statePseudoClasses are the user-interaction and document-state
// pseudo-classes. They parse as valid selectors (so querySelector(":target")
// does not throw) and match only when MatchEnv.State says the state holds.
// The cascade has no such state, so there they never match and, inside
// :not(), exclude nothing: a visually-hidden rule written with
// :not(:focus) still applies.
var statePseudoClasses = map[string]bool{
	"hover": true, "active": true, "focus": true, "focus-visible": true,
	"focus-within": true, "visited": true, "target": true, "target-within": true,
	"autofill": true, "-webkit-autofill": true, "user-invalid": true,
	"user-valid": true, "popover-open": true, "modal": true, "fullscreen": true,
}

// isLink reports whether n is an a or area element with an href (:any-link).
func isLink(n *dom.Node) bool {
	if n.Tag != "a" && n.Tag != "area" {
		return false
	}
	_, ok := n.Attr["href"]
	return ok
}
