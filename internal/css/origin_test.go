package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func findByID(n *dom.Node, id string) *dom.Node {
	if n == nil {
		return nil
	}
	if !n.IsText() && n.Attr["id"] == id {
		return n
	}
	for _, c := range n.Children {
		if r := findByID(c, id); r != nil {
			return r
		}
	}
	return nil
}

func TestOriginSelectorSheetLine(t *testing.T) {
	sheet1 := "" +
		"p { color: red }\n" +
		"div, p.note { color: blue }\n" +
		"@media print {\n" +
		"  span.m { color: green }\n" +
		"}\n"
	sheet2 := "" +
		"/* comment */\n" +
		".late { color: navy }\n" +
		".late { color: teal }\n"

	doc, err := dom.Parse(strings.NewReader(`<body>` +
		`<p class="note" id="p1"><span id="child">t1</span></p>` +
		`<p class="late" id="p2">t2</p>` +
		`<p class="late" id="p3" style="color: white">t3</p>` +
		`<span class="m" id="s1">m</span>` +
		`<a id="a1">link</a>` +
		`</body>`))
	if err != nil {
		t.Fatal(err)
	}
	cs := ComputeStyles(doc, []string{sheet1, sheet2})

	p1 := findByID(doc.Body, "p1")
	orig, prop, ok := cs.Origin(p1, "color")
	if !ok || prop != "color" || orig.Selector != "p.note" || orig.Sheet != 1 || orig.Line != 2 || orig.Inline || orig.UA {
		t.Errorf("p1 origin = (%+v, %q, %v), want p.note sheet 1 line 2", orig, prop, ok)
	}
	if got := orig.String(); got != "p.note (sheet 1 line 2)" {
		t.Errorf("p1 String() = %q", got)
	}
	if got := orig.Describe(prop); got != "color from p.note (sheet 1 line 2)" {
		t.Errorf("p1 Describe() = %q", got)
	}

	// Child element and its text node inherit p1's color origin.
	child := findByID(doc.Body, "child")
	if orig, prop, ok := cs.Origin(child, "color"); !ok || prop != "color" || orig.Selector != "p.note" || orig.Sheet != 1 || orig.Line != 2 {
		t.Errorf("child inherited origin = (%+v, %q, %v), want p.note sheet 1 line 2", orig, prop, ok)
	}
	if len(child.Children) == 0 || !child.Children[0].IsText() {
		t.Fatalf("expected text child under #child")
	}
	if orig, prop, ok := cs.Origin(child.Children[0], "color"); !ok || prop != "color" || orig.Selector != "p.note" || orig.Sheet != 1 || orig.Line != 2 {
		t.Errorf("text node inherited origin = (%+v, %q, %v), want p.note sheet 1 line 2", orig, prop, ok)
	}

	// Same specificity: later rule wins.
	p2 := findByID(doc.Body, "p2")
	if orig, prop, ok := cs.Origin(p2, "color"); !ok || prop != "color" || orig.Selector != ".late" || orig.Sheet != 2 || orig.Line != 3 {
		t.Errorf("p2 origin = (%+v, %q, %v), want .late sheet 2 line 3", orig, prop, ok)
	}

	// Inline style wins over author rules.
	p3 := findByID(doc.Body, "p3")
	if orig, prop, ok := cs.Origin(p3, "color"); !ok || prop != "color" || !orig.Inline || orig.Selector != "" || orig.Sheet != 0 || orig.Line != 0 || orig.UA {
		t.Errorf("p3 origin = (%+v, %q, %v), want inline style", orig, prop, ok)
	} else if got := orig.Describe(prop); got != "color from inline style" {
		t.Errorf("p3 Describe() = %q", got)
	}

	// Rule inside @media keeps its stylesheet line offset.
	s1 := findByID(doc.Body, "s1")
	if orig, prop, ok := cs.Origin(s1, "color"); !ok || prop != "color" || orig.Selector != "span.m" || orig.Sheet != 1 || orig.Line != 4 {
		t.Errorf("s1 origin = (%+v, %q, %v), want span.m sheet 1 line 4", orig, prop, ok)
	}

	// UA stylesheet origin.
	a1 := findByID(doc.Body, "a1")
	if orig, prop, ok := cs.Origin(a1, "color"); !ok || prop != "color" || !orig.UA || orig.Sheet != 0 || orig.Line <= 0 {
		t.Errorf("a1 origin = (%+v, %q, %v), want UA stylesheet", orig, prop, ok)
	} else if got := orig.Describe(prop); got != "color from user-agent stylesheet" {
		t.Errorf("a1 Describe() = %q", got)
	}
}

func TestOriginShorthandAndInvalidVar(t *testing.T) {
	doc, cs := compute(t, "<style>\n.bg { background: #123456 }\n</style><body><div class=\"bg\">x</div></body>")
	div := find(doc.Body, "div")
	if orig, prop, ok := cs.Origin(div, "background-color", "background"); !ok || prop != "background-color" || orig.Selector != ".bg" || orig.Sheet != 1 || orig.Line != 2 {
		t.Errorf("shorthand origin = (%+v, %q, %v), want background-color from .bg sheet 1 line 2", orig, prop, ok)
	}

	// Invalid var() clears the winning declaration's origin; custom properties are not recorded.
	doc, cs = compute(t, `<style>p { --c: red; color: green; color: var(--nope) }</style><body><p>x</p></body>`)
	p := find(doc.Body, "p")
	if orig, prop, ok := cs.Origin(p, "color"); ok {
		t.Errorf("invalid var() color origin = (%+v, %q), want none", orig, prop)
	}
	if orig, prop, ok := cs.Origin(p, "--c"); ok {
		t.Errorf("custom property origin = (%+v, %q), want none", orig, prop)
	}

	// When an element's own color becomes invalid via var(), lookup falls back to the inherited parent origin.
	doc, cs = compute(t, "<style>body { color: red }\np { color: green; color: var(--nope) }</style><body><p>x</p></body>")
	p = find(doc.Body, "p")
	if orig, prop, ok := cs.Origin(p, "color"); !ok || prop != "color" || orig.Selector != "body" || orig.Line != 1 {
		t.Errorf("invalid var() fallback origin = (%+v, %q, %v), want body line 1", orig, prop, ok)
	}
}

// A later valid declaration clears the invalid-at-computed-value-time mark
// left by an earlier failing one: the computed value is the valid
// declaration's, not the unset value.
func TestInvalidVarThenValidDeclaration(t *testing.T) {
	doc, cs := compute(t, `<style>p { color: var(--nope); color: green }</style><body><p>x</p></body>`)
	p := find(doc.Body, "p")
	green, _ := ParseColor("green")
	if got := cs.Style(p).Color; got != green {
		t.Errorf("color = %v, want green %v", got, green)
	}
}
