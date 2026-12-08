package css

import (
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// definedFn reports whether a custom element name is registered (for
// :defined).
type definedFn = func(string) bool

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
	sels, ok := parseSelectorList(s)
	if !ok {
		return nil, false
	}
	return &Matcher{sels: sels, defined: defined}, true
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
