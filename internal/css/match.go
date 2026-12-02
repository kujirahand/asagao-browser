package css

import (
	"strings"

	"github.com/kujirahand/html2pdf-go/internal/dom"
)

// Matcher is a compiled selector list, for matching nodes outside the
// cascade (for example querySelector).
type Matcher struct {
	sels []selector
}

// CompileSelector parses a comma-separated selector list. It accepts the
// same syntax as stylesheets do (tag, .class, #id, descendant); ok is false
// when any selector is empty or uses unsupported syntax.
func CompileSelector(s string) (m *Matcher, ok bool) {
	m = &Matcher{}
	for _, part := range strings.Split(s, ",") {
		sel := parseSelector(part)
		if sel.invalid {
			return nil, false
		}
		m.sels = append(m.sels, sel)
	}
	return m, true
}

// Matches reports whether n matches any selector in the list.
func (m *Matcher) Matches(n *dom.Node) bool {
	for _, s := range m.sels {
		if s.matches(n) {
			return true
		}
	}
	return false
}
