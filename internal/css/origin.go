package css

import (
	"fmt"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// DeclOrigin identifies where a winning CSS declaration came from.
type DeclOrigin struct {
	// Selector is the matched selector text (empty for inline styles).
	Selector string
	// Sheet is the 1-based author stylesheet index; 0 for UA and inline styles.
	Sheet int
	// Line is the 1-based starting line of the rule in its stylesheet
	// (or within the UA stylesheet for UA rules).
	Line   int
	Inline bool
	UA     bool
}

// String formats o as a human-readable source, such as
// "p.note (sheet 1 line 3)", "inline style", or "user-agent stylesheet".
func (o DeclOrigin) String() string {
	if o.Inline {
		return "inline style"
	}
	if o.UA {
		return "user-agent stylesheet"
	}
	var loc string
	switch {
	case o.Sheet > 0 && o.Line > 0:
		loc = fmt.Sprintf("sheet %d line %d", o.Sheet, o.Line)
	case o.Sheet > 0:
		loc = fmt.Sprintf("sheet %d", o.Sheet)
	case o.Line > 0:
		loc = fmt.Sprintf("line %d", o.Line)
	}
	if o.Selector != "" && loc != "" {
		return fmt.Sprintf("%s (%s)", o.Selector, loc)
	}
	if o.Selector != "" {
		return o.Selector
	}
	return loc
}

// Describe formats o together with the property name, such as
// "color from p.note (sheet 1 line 3)".
func (o DeclOrigin) Describe(prop string) string {
	s := o.String()
	if s == "" {
		return ""
	}
	if prop == "" {
		return s
	}
	return prop + " from " + s
}

// Origin walks from n up through its ancestors and returns the winning
// declaration origin for the first property in props found on a node,
// along with the matched property name.
func (c *Computed) Origin(n *dom.Node, props ...string) (DeclOrigin, string, bool) {
	if c == nil || len(c.origins) == 0 || len(props) == 0 {
		return DeclOrigin{}, "", false
	}
	for cur := n; cur != nil; cur = cur.Parent {
		m := c.origins[cur]
		if len(m) == 0 {
			continue
		}
		for _, prop := range props {
			if orig, ok := m[prop]; ok {
				return orig, prop, true
			}
		}
	}
	return DeclOrigin{}, "", false
}
