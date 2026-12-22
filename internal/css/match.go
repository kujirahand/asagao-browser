package css

import (
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// MatchEnv supplies document state the selector engine cannot see in the
// tree itself. A nil MatchEnv, or a nil field, treats every hyphenated tag
// as undefined and every dynamic state as not holding.
type MatchEnv struct {
	// Defined reports whether a custom element name is registered (for
	// :defined).
	Defined func(name string) bool
	// State reports whether n is in the dynamic state of the named
	// pseudo-class (lowercase, without the colon): "target", "focus",
	// "focus-within", "hover" and the others in statePseudoClasses.
	State func(name string, n *dom.Node) bool
}

// definedFn is the environment threaded through matching.
type definedFn = *MatchEnv

// Matcher is a compiled selector list, for matching nodes outside the
// cascade (for example querySelector).
type Matcher struct {
	sels    []extSelector
	defined definedFn
}

// CompileSelector parses a comma-separated selector list. It accepts tag,
// .class, #id, attribute selectors, the descendant, child and sibling
// combinators, structural pseudo-classes (including the nth family and
// :empty), and :not(). ok is false when any selector is empty or uses
// unsupported syntax.
func CompileSelector(s string) (m *Matcher, ok bool) {
	return CompileSelectorWithDefined(s, nil)
}

// CompileSelectorWithDefined is CompileSelector with a checker for
// :defined: defined(name) reports whether the custom element name is
// registered. A nil checker treats every hyphenated tag as undefined.
func CompileSelectorWithDefined(s string, defined func(string) bool) (m *Matcher, ok bool) {
	var env *MatchEnv
	if defined != nil {
		env = &MatchEnv{Defined: defined}
	}
	return CompileSelectorEnv(s, env)
}

// CompileSelectorEnv is CompileSelector with a matching environment for
// :defined and the dynamic pseudo-classes (:target, :focus, ...). A nil
// env matches none of the dynamic states.
func CompileSelectorEnv(s string, env *MatchEnv) (m *Matcher, ok bool) {
	// The query grammar (querySelector, matches, closest): a
	// trailing known pseudo-element is a valid selector that
	// matches no element — only an unknown pseudo-element makes
	// the selector invalid (DOM "match a selectors string").
	var sels []extSelector
	for _, part := range splitTop(s, ',') {
		sel, ok := parseExtSelector(part)
		if !ok || (sel.pseudoElem != "" && !knownPseudoElems[sel.pseudoElem]) {
			return nil, false
		}
		sels = append(sels, sel)
	}
	if len(sels) == 0 {
		return nil, false
	}
	return &Matcher{sels: sels, defined: env}, true
}

// Matches reports whether n matches any selector in the list.
func (m *Matcher) Matches(n *dom.Node) bool {
	return m.MatchesScoped(n, nil)
}

// MatchesScoped evaluates :scope against scope. A nil scope uses the root.
func (m *Matcher) MatchesScoped(n, scope *dom.Node) bool {
	for _, s := range m.sels {
		if s.matchesScoped(n, scope, m.defined) {
			return true
		}
	}
	return false
}
