package css

import "strings"

// At-rule support beyond @media and @page: @supports, @layer, @container,
// @scope, @property and @font-face. See parseSheetState for how they are
// dispatched.

// FontFace is an applicable @font-face rule.
type FontFace struct {
	Family  string
	Src     []string // url() values, in order
	BaseDir string   // directory against which relative sources resolve
	Weight  string
	Style   string
}

// propRegistration is an @property registration.
type propRegistration struct {
	Syntax     string
	Inherits   bool
	Initial    string
	HasInitial bool
}

// sheetState carries what the at-rules of a whole document accumulate:
// the layer order (shared by all sheets), @property registrations and
// @font-face rules.
type sheetState struct {
	layers     []string
	anon       int
	props      map[string]propRegistration
	fontFaces  []FontFace
	namedPages map[string]Page
}

func newSheetState() *sheetState {
	return &sheetState{props: map[string]propRegistration{}}
}

// layerID registers the full layer path, including any implicit parents.
func (st *sheetState) layerID(name string) int {
	for i, n := range st.layers {
		if n == name {
			return i + 1
		}
	}
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		st.layerID(name[:i])
	}
	st.layers = append(st.layers, name)
	return len(st.layers)
}

// rankLayers orders each sibling list by first declaration. Rules written
// directly in a layer are in its implicit final sublayer.
func (st *sheetState) rankLayers(rules []rule) {
	if len(st.layers) == 0 {
		return
	}
	children := make(map[string][]int)
	for i, name := range st.layers {
		parent := ""
		if j := strings.LastIndexByte(name, '.'); j >= 0 {
			parent = name[:j]
		}
		children[parent] = append(children[parent], i+1)
	}
	ranks := make([]int, len(st.layers)+1)
	rank := 0
	var visit func(string)
	visit = func(parent string) {
		for _, id := range children[parent] {
			visit(st.layers[id-1])
			rank++
			ranks[id] = rank
		}
	}
	visit("")
	for i := range rules {
		if id := rules[i].layer; id != unlayeredRank {
			rules[i].layer = ranks[id]
		}
	}
}

// qualify prefixes name with the enclosing layer path.
func (c parseCtx) qualify(name string) string {
	name = strings.TrimSpace(name)
	if c.layer == "" {
		return name
	}
	return c.layer + "." + name
}

// recordProperty records an @property registration.
func (st *sheetState) recordProperty(name, body string) {
	name = strings.TrimSpace(name)
	if !strings.HasPrefix(name, "--") || len(name) <= 2 {
		return
	}
	var reg propRegistration
	for _, d := range parseDecls(body) {
		switch d.prop {
		case "syntax":
			reg.Syntax = strings.Trim(d.val, "\"' ")
		case "inherits":
			reg.Inherits = strings.EqualFold(d.val, "true")
		case "initial-value":
			reg.Initial, reg.HasInitial = d.val, true
		}
	}
	st.props[name] = reg
}

// recordFontFace records an @font-face rule.
func (st *sheetState) recordFontFace(body string) {
	var ff FontFace
	for _, d := range parseDecls(body) {
		switch d.prop {
		case "font-family":
			if fam := parseFontFamily(d.val); len(fam) > 0 {
				ff.Family = fam[0]
			}
		case "src":
			for _, part := range splitTopLevel(d.val, ',') {
				for _, tok := range splitTokens(strings.TrimSpace(part)) {
					if u, ok := parseCSSURL(tok); ok {
						ff.Src = append(ff.Src, u)
					}
				}
			}
		case "font-weight":
			ff.Weight = strings.ToLower(d.val)
		case "font-style":
			ff.Style = strings.ToLower(d.val)
		}
	}
	if ff.Family != "" {
		st.fontFaces = append(st.fontFaces, ff)
	}
}

// containerCondition turns the prelude of @container (after the keyword)
// into a media query list: the optional container name is dropped, and
// style() and scroll-state() queries become a condition that never holds.
func containerCondition(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s[0] == '(' {
		return s
	}
	i := strings.IndexAny(s, " \t\n(")
	if i < 0 {
		return ""
	}
	switch first := strings.ToLower(s[:i]); first {
	case "not":
		return s
	case "style", "scroll-state":
		return "(unsupported-container-query: 1)"
	}
	if s[i] == '(' {
		return s
	}
	return strings.TrimSpace(s[i:])
}

// scopeRoot extracts the root selector from the prelude of @scope, such as
// "(.card) to (.limit)". The limit is ignored; of a selector list only the
// first selector is used.
func scopeRoot(rest string) (string, bool) {
	rest = strings.TrimSpace(rest)
	if rest == "" || rest[0] != '(' {
		return "", false
	}
	end := matchClose(rest, 0, '(', ')')
	if end < 0 {
		return "", false
	}
	root := strings.TrimSpace(splitTop(rest[1:end], ',')[0])
	return root, root != ""
}

// scopedSelector prefixes a selector of a @scope block with the scope
// root, as a descendant; a leading :scope stands for the root itself.
func scopedSelector(scope, part string) string {
	if scope == "" {
		return part
	}
	p := strings.TrimSpace(part)
	if strings.HasPrefix(strings.ToLower(p), ":scope") {
		return scope + p[len(":scope"):]
	}
	return scope + " " + p
}

// evalSupports evaluates the condition of @supports: declarations such as
// (display: flex), selector(...), and the not / and / or combinations.
// A declaration is supported when the engine's value checker for that
// property accepts it.
func evalSupports(cond string) bool {
	cond = strings.TrimSpace(cond)
	if cond == "" {
		return false
	}
	if lc := strings.ToLower(cond); strings.HasPrefix(lc, "not") && len(cond) > 3 && (isSpace(cond[3]) || cond[3] == '(') {
		return !evalSupports(cond[3:])
	}
	var vals []bool
	joiner := ""
	rest := cond
	for {
		op, tail, ok := takeSupportsOperand(strings.TrimSpace(rest))
		if !ok {
			return false
		}
		vals = append(vals, op)
		tail = strings.TrimSpace(tail)
		if tail == "" {
			break
		}
		j := 0
		for j < len(tail) && (tail[j] >= 'a' && tail[j] <= 'z' || tail[j] >= 'A' && tail[j] <= 'Z') {
			j++
		}
		word := strings.ToLower(tail[:j])
		if (word != "and" && word != "or") || (joiner != "" && joiner != word) {
			return false
		}
		joiner = word
		rest = tail[j:]
	}
	out := vals[0]
	for _, v := range vals[1:] {
		if joiner == "and" {
			out = out && v
		} else {
			out = out || v
		}
	}
	return out
}

// takeSupportsOperand reads one parenthesized or function operand and
// returns its value and the remaining text.
func takeSupportsOperand(s string) (val bool, rest string, ok bool) {
	if s == "" {
		return false, "", false
	}
	if strings.HasPrefix(strings.ToLower(s), "selector(") {
		end := matchClose(s, len("selector"), '(', ')')
		if end < 0 {
			return false, "", false
		}
		_, valid := parseExtSelector(s[len("selector("):end])
		return valid, s[end+1:], true
	}
	if s[0] == '(' {
		end := matchClose(s, 0, '(', ')')
		if end < 0 {
			return false, "", false
		}
		return evalSupportsInner(strings.TrimSpace(s[1:end])), s[end+1:], true
	}
	// An unknown function such as font-tech(...) is not supported.
	if i := strings.IndexByte(s, '('); i > 0 {
		for k := 0; k < i; k++ {
			if !isIdentByte(s[k]) {
				return false, "", false
			}
		}
		if end := matchClose(s, i, '(', ')'); end >= 0 {
			return false, s[end+1:], true
		}
	}
	return false, "", false
}

func evalSupportsInner(inner string) bool {
	li := strings.ToLower(inner)
	if inner == "" {
		return false
	}
	if inner[0] == '(' || (strings.HasPrefix(li, "not") && len(inner) > 3 && (isSpace(inner[3]) || inner[3] == '(')) {
		return evalSupports(inner)
	}
	prop, val, found := strings.Cut(inner, ":")
	if !found {
		return evalSupports(inner)
	}
	prop = strings.ToLower(strings.TrimSpace(prop))
	val = strings.ToLower(strings.TrimSpace(val))
	if k := strings.LastIndexByte(val, '!'); k >= 0 && strings.TrimSpace(val[k+1:]) == "important" {
		val = strings.TrimSpace(val[:k])
	}
	if strings.HasPrefix(prop, "--") {
		return true
	}
	prop, vok := normalizeVendorProp(prop)
	if !vok {
		return false
	}
	check, ok := supported[prop]
	if !ok || val == "" {
		return false
	}
	if isCSSWideKeyword(val) || strings.Contains(val, "var(") {
		return true
	}
	return check(val)
}
