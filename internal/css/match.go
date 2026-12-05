package css

import (
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Matcher is a compiled selector list, for matching nodes outside the
// cascade (for example querySelector).
type Matcher struct {
	sels []extSelector
}

// CompileSelector parses a comma-separated selector list. It accepts tag,
// .class, #id, attribute selectors, the descendant, child and sibling
// combinators, structural pseudo-classes (including the nth family and
// :empty), and :not(). ok is false when any selector is empty or uses
// unsupported syntax.
func CompileSelector(s string) (m *Matcher, ok bool) {
	sels, ok := parseSelectorList(s)
	if !ok {
		return nil, false
	}
	return &Matcher{sels: sels}, true
}

// Matches reports whether n matches any selector in the list.
func (m *Matcher) Matches(n *dom.Node) bool {
	return m.MatchesScoped(n, nil)
}

// MatchesScoped evaluates :scope against scope. A nil scope uses the root.
func (m *Matcher) MatchesScoped(n, scope *dom.Node) bool {
	for _, s := range m.sels {
		if s.matchesScoped(n, scope) {
			return true
		}
	}
	return false
}
