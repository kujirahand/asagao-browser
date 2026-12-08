//go:build asagao_js

package scripting

// MEASURE-548 instrumentation (throwaway; branch measure/article-vanish-548
// only, never for main). Traces every JS-reachable removal path that could
// detach the Yahoo! News article element (article#uamods) so the caller
// behind the deletion can be identified. Enabled by ASAGAO_MEASURE548=1.
//
// The childList "removed" records a MutationObserver can observe are
// emitted from exactly three places in this package: detach
// (dom_sobek.go), setInnerHTML (innerhtml_sobek.go) and
// setTextContentMutating (mutation_sobek.go). All three are hooked.

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

var measure548On = os.Getenv("ASAGAO_MEASURE548") != ""

func measure548IsArticle(n *dom.Node) bool {
	return n != nil && !n.IsText() && n.Tag == "article" && n.Attr["id"] == "uamods"
}

// measure548Contains reports whether n's subtree (including n itself)
// holds the article element.
func measure548Contains(n *dom.Node) bool {
	if n == nil {
		return false
	}
	if measure548IsArticle(n) {
		return true
	}
	for _, c := range n.Children {
		if measure548Contains(c) {
			return true
		}
	}
	return false
}

// measure548AnyChildContains reports whether any current child of n
// holds the article element (the wholesale-replacement case).
func measure548AnyChildContains(n *dom.Node) bool {
	if n == nil {
		return false
	}
	for _, c := range n.Children {
		if measure548Contains(c) {
			return true
		}
	}
	return false
}

func measure548Name(n *dom.Node) string {
	if n == nil {
		return "null"
	}
	if n.IsText() {
		return "#text"
	}
	s := strings.ToUpper(n.Tag)
	if id := n.Attr["id"]; id != "" {
		s += "#" + id
	}
	return s
}

func measure548Path(n *dom.Node) string {
	var parts []string
	for x := n; x != nil; x = x.Parent {
		parts = append(parts, measure548Name(x))
	}
	return strings.Join(parts, " < ")
}

func (b *docBinding) measure548JSStack() (stack string) {
	if b == nil || b.vm == nil {
		return "(no vm)"
	}
	defer func() {
		if r := recover(); r != nil {
			stack = fmt.Sprintf("(js stack failed: %v)", r)
		}
	}()
	v, err := b.vm.RunString("(new Error()).stack")
	if err != nil {
		return "(js stack error: " + err.Error() + ")"
	}
	return v.String()
}

// measure548Report prints a marker for one removal operation. Callers
// pass the API name, the parent whose child list changes, and the node
// being detached (or the parent itself for wholesale replacements).
func (b *docBinding) measure548Report(api string, parent, node *dom.Node) {
	if !measure548On {
		return
	}
	fmt.Fprintf(os.Stderr, "[MEASURE548] api=%s parent=%s node=%s\n",
		api, measure548Path(parent), measure548Name(node))
	fmt.Fprintf(os.Stderr, "[MEASURE548] js-stack:\n%s\n", b.measure548JSStack())
	fmt.Fprintf(os.Stderr, "[MEASURE548] go-stack:\n%s\n", debug.Stack())
}

// measure548DetachHook is called at the top of detach.
func (b *docBinding) measure548DetachHook(n *dom.Node) {
	if measure548On && measure548Contains(n) {
		b.measure548Report("detach", n.Parent, n)
	}
}

// measure548ReplaceHook is called before a wholesale child replacement
// (innerHTML / textContent setters) on n.
func (b *docBinding) measure548ReplaceHook(api string, n *dom.Node, newValue string) {
	if !measure548On {
		return
	}
	if measure548AnyChildContains(n) || measure548IsArticle(n) {
		preview := newValue
		if len(preview) > 200 {
			preview = preview[:200] + "..."
		}
		fmt.Fprintf(os.Stderr, "[MEASURE548] %s on %s newValueLen=%d preview=%q\n",
			api, measure548Path(n), len(newValue), preview)
		b.measure548Report(api, n, n)
	}
}
