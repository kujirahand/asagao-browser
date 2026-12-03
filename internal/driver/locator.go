package driver

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// LocatorKind selects how a Locator finds elements.
type LocatorKind int

const (
	ByCSS LocatorKind = iota
	ByIDKind
	ByNameKind
	ByClassNameKind
	ByTagNameKind
	ByLinkTextKind
	ByPartialLinkTextKind
)

// Locator is a Selenium-style By: a strategy plus its argument. The
// constructors are named after the strategy; the JavaScript binding
// exposes them as By.css / By.id / ... .
type Locator struct {
	Kind  LocatorKind
	Value string
}

// CSS finds elements matching a CSS selector, within the subset the
// engine's selector implementation understands.
func CSS(sel string) Locator { return Locator{Kind: ByCSS, Value: sel} }

// ID finds elements whose id attribute is id.
func ID(id string) Locator { return Locator{Kind: ByIDKind, Value: id} }

// Name finds elements whose name attribute is name.
func Name(name string) Locator { return Locator{Kind: ByNameKind, Value: name} }

// ClassName finds elements carrying the single class name cls.
func ClassName(cls string) Locator { return Locator{Kind: ByClassNameKind, Value: cls} }

// TagName finds elements with the given tag name.
func TagName(tag string) Locator { return Locator{Kind: ByTagNameKind, Value: tag} }

// LinkText finds anchor elements whose normalized text is text.
func LinkText(text string) Locator { return Locator{Kind: ByLinkTextKind, Value: text} }

// PartialLinkText finds anchor elements whose normalized text
// contains text.
func PartialLinkText(text string) Locator {
	return Locator{Kind: ByPartialLinkTextKind, Value: text}
}

func (l Locator) String() string {
	switch l.Kind {
	case ByCSS:
		return "By.css(" + l.Value + ")"
	case ByIDKind:
		return "By.id(" + l.Value + ")"
	case ByNameKind:
		return "By.name(" + l.Value + ")"
	case ByClassNameKind:
		return "By.className(" + l.Value + ")"
	case ByTagNameKind:
		return "By.tagName(" + l.Value + ")"
	case ByLinkTextKind:
		return "By.linkText(" + l.Value + ")"
	case ByPartialLinkTextKind:
		return "By.partialLinkText(" + l.Value + ")"
	}
	return "By.unknown"
}

// matcher compiles the locator into a node predicate. The simple
// strategies match attributes directly rather than through a
// generated CSS selector, so values containing quotes or other CSS
// metacharacters need no escaping.
func (l Locator) matcher() (func(*dom.Node) bool, error) {
	switch l.Kind {
	case ByCSS:
		m, ok := css.CompileSelector(l.Value)
		if !ok {
			return nil, newError(InvalidSelectorError, "unsupported selector %q", l.Value)
		}
		return func(n *dom.Node) bool { return m.Matches(n) }, nil
	case ByIDKind:
		return func(n *dom.Node) bool { return n.Attr["id"] == l.Value }, nil
	case ByNameKind:
		return func(n *dom.Node) bool { return n.Attr["name"] == l.Value }, nil
	case ByClassNameKind:
		return func(n *dom.Node) bool {
			for _, c := range strings.Fields(n.Attr["class"]) {
				if c == l.Value {
					return true
				}
			}
			return false
		}, nil
	case ByTagNameKind:
		tag := strings.ToLower(l.Value)
		return func(n *dom.Node) bool { return n.Tag == tag }, nil
	case ByLinkTextKind:
		return func(n *dom.Node) bool {
			return n.Tag == "a" && NodeText(n) == l.Value
		}, nil
	case ByPartialLinkTextKind:
		return func(n *dom.Node) bool {
			return n.Tag == "a" && strings.Contains(NodeText(n), l.Value)
		}, nil
	}
	return nil, newError(InvalidSelectorError, "unknown locator kind %d", int(l.Kind))
}

// NodeText returns the normalized text of a subtree: descendant text
// joined with single spaces, whitespace collapsed.
func NodeText(n *dom.Node) string {
	var sb strings.Builder
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		if x.IsText() {
			sb.WriteString(x.Text)
			sb.WriteByte(' ')
			return
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(sb.String()), " ")
}

// findAll returns the elements under root (root itself included when
// includeSelf) matching loc, in document order. Callers run it inside
// the session's Sync.
func findAll(root *dom.Node, loc Locator, includeSelf bool) ([]*dom.Node, error) {
	m, err := loc.matcher()
	if err != nil {
		return nil, err
	}
	var out []*dom.Node
	var walk func(n *dom.Node, self bool)
	walk = func(n *dom.Node, self bool) {
		if n == nil {
			return
		}
		if self && !n.IsText() && m(n) {
			out = append(out, n)
		}
		for _, c := range n.Children {
			walk(c, true)
		}
	}
	walk(root, includeSelf)
	return out, nil
}
