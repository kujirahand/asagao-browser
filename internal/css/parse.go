package css

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/kujirahand/asagao-browser/internal/warn"
)

type decl struct {
	prop, val string
	important bool // written with !important (stripped from val)
}

type rule struct {
	sels     []extSelector
	selTexts []string
	decls    []decl
	line     int
	sheet    int
	ua       bool
	// layer holds the parser layer ID until rankLayers assigns priority.
	layer int
	// cq holds the enclosing @container conditions, evaluated against the
	// element's query container by the cascade. Shared, never mutated.
	cq []*containerQuery
}

// unlayeredRank is the layer rank of rules that are not inside @layer.
const unlayeredRank = 1 << 30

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
			std, ok := normalizeVendorProp(prop)
			if !ok {
				continue
			}
			prop = std
		}
		val := strings.TrimSpace(part[i+1:])
		important := false
		// !important is only valid at the very end of the value.
		if k := strings.LastIndexByte(val, '!'); k >= 0 && strings.EqualFold(strings.TrimSpace(val[k+1:]), "important") {
			val, important = strings.TrimSpace(val[:k]), true
		}
		if prop != "" && val != "" {
			out = append(out, decl{prop: prop, val: val, important: important})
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
	return parseSheetEnvAt(stripComments(src), w, env, 1)
}

func parseSheetEnvAt(s string, w *warn.Collector, env *Media, baseLine int) ([]rule, Page) {
	st := newSheetState()
	rules, page := parseSheetState(s, w, env, baseLine, st, parseCtx{})
	st.rankLayers(rules)
	return rules, page
}

// parseCtx is the nesting context of a block of rules: the enclosing
// @layer path ("" when unlayered) and the @scope root selector.
type parseCtx struct {
	layer  string
	scope  string
	nested bool
	// cq is the stack of enclosing @container conditions (all must hold).
	cq []*containerQuery
}

// parseSheetState parses rules at one nesting level. st collects the
// layer order, @property registrations and @font-face rules, and is shared
// by every sheet of a document so layer order spans sheets.
func parseSheetState(s string, w *warn.Collector, env *Media, baseLine int, st *sheetState, ctx parseCtx) ([]rule, Page) {
	var rules []rule
	var page Page
	line := baseLine
	for {
		ws := len(s) - len(strings.TrimLeftFunc(s, unicode.IsSpace))
		if ws > 0 {
			line += strings.Count(s[:ws], "\n")
			s = s[ws:]
		}
		if s == "" {
			return rules, page
		}
		open := strings.IndexByte(s, '{')
		if s[0] == '@' {
			key := atKeyword(s)
			semi := strings.IndexByte(s, ';')
			if semi >= 0 && (open < 0 || semi < open) {
				if key == "@layer" {
					// A layer statement only declares the order.
					for _, name := range strings.Split(s[len("@layer"):semi], ",") {
						if name = strings.TrimSpace(name); name != "" {
							st.layerID(ctx.qualify(name))
						}
					}
				} else {
					warnAtRule(w, key)
				}
				line += strings.Count(s[:semi+1], "\n")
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
		ruleLine := line
		bodyLine := line + strings.Count(s[:open+1], "\n")
		prelude := strings.TrimSpace(s[:open])
		body := ""
		if end > open {
			body = s[open+1 : end]
		}
		if end < len(s) {
			line += strings.Count(s[:end+1], "\n")
			s = s[end+1:]
		} else {
			line += strings.Count(s, "\n")
			s = ""
		}
		if strings.HasPrefix(prelude, "@") {
			kw := atKeyword(prelude)
			rest := ""
			if len(prelude) >= len(kw) {
				rest = strings.TrimSpace(prelude[len(kw):])
			}
			nested := func(c parseCtx) {
				c.nested = true
				inner, _ := parseSheetState(body, w, env, bodyLine, st, c)
				rules = append(rules, inner...)
			}
			switch {
			case kw == "@page" && !ctx.nested:
				if rest == "" {
					page.merge(parsePageBody(body, env))
				} else {
					names := strings.Split(rest, ",")
					for i, name := range names {
						names[i] = strings.TrimSpace(name)
						if !pageIdentifier(names[i]) {
							names = nil
							break
						}
					}
					if names == nil {
						warnAtRule(w, kw)
						break
					}
					if st.namedPages == nil {
						st.namedPages = map[string]Page{}
					}
					pg := parsePageBody(body, env)
					for _, name := range names {
						p := st.namedPages[name]
						p.merge(pg)
						st.namedPages[name] = p
					}
				}
			case kw == "@page" && rest == "":
				// Nested @page rules do not contribute to print setup.
			case env != nil && kw == "@media":
				if env.matches(parseMediaQueryList(rest)) {
					nested(ctx)
				}
			case kw == "@supports":
				if evalSupports(rest) {
					nested(ctx)
				}
			case env == nil && kw == "@container":
				warnAtRule(w, kw)
			case kw == "@container":
				// The condition depends on an ancestor container's size,
				// known only at cascade/layout time: keep it unevaluated
				// on the rules (nested blocks are ANDed).
				c := ctx
				c.cq = append(ctx.cq[:len(ctx.cq):len(ctx.cq)], parseContainerQuery(rest))
				nested(c)
			case kw == "@layer":
				c := ctx
				if rest == "" {
					st.anon++
					rest = "\x00anon" + strconv.Itoa(st.anon)
				}
				c.layer = ctx.qualify(rest)
				st.layerID(c.layer)
				nested(c)
			case kw == "@scope":
				c := ctx
				if root, ok := scopeRoot(rest); ok {
					c.scope = root
				}
				nested(c)
			case kw == "@property":
				st.recordProperty(rest, body)
			case kw == "@font-face":
				st.recordFontFace(body)
			case kw == "@keyframes", kw == "@-webkit-keyframes":
				// Only the name is recorded (the block is skipped whole):
				// scripting fires animation events for elements naming
				// a defined animation, but nothing is interpolated
				// (Issue #896).
				if name := strings.TrimSpace(rest); name != "" {
					st.recordKeyframes(name)
				}
			case kw == "@counter-style":
				// Parsed (the block is skipped whole) but not applied:
				// the engine has no custom counters.
			default:
				warnAtRule(w, kw)
			}
			continue
		}
		r := rule{decls: parseDecls(body), line: ruleLine, layer: unlayeredRank, cq: ctx.cq}
		if ctx.layer != "" {
			r.layer = st.layerID(ctx.layer)
		}
		hasSupportedSelector := false
		for _, part := range splitTop(prelude, ',') {
			sel, ok := parseExtSelector(scopedSelector(ctx.scope, part))
			if !ok && strings.Contains(part, ",") {
				// An unclosed bracket or quote hid the commas from
				// splitTop; retry with a plain split so a valid
				// selector later in the list still applies.
				for _, piece := range strings.Split(part, ",") {
					s2, ok2 := parseExtSelector(scopedSelector(ctx.scope, piece))
					if !ok2 {
						s2 = extSelector{never: true}
					}
					r.sels = append(r.sels, s2)
					r.selTexts = append(r.selTexts, strings.TrimSpace(piece))
				}
				continue
			}
			if !ok {
				// Unsupported or malformed: keep a selector that never
				// matches so the rest of the list still applies.
				sel = extSelector{never: true}
			}
			switch {
			case sel.pseudoElem == "", isGeneratedPseudo(sel.pseudoElem):
				hasSupportedSelector = true
			case w != nil && !isVendorPrefixed(sel.pseudoElem) && sel.pseudoElem != "selection" && sel.pseudoElem != "backdrop":
				w.Add("css-pseudo-element", sel.pseudoElem, "pseudo-element is parsed but not rendered: "+strings.TrimSpace(part))
			}
			r.sels = append(r.sels, sel)
			r.selTexts = append(r.selTexts, strings.TrimSpace(part))
		}
		if w != nil && hasSupportedSelector {
			for _, d := range r.decls {
				checkDecl(d, w)
			}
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
