package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

func TestGeneratedContentCascadeAndDOMIsolation(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>
		#subject { --prefix: "["; color: blue }
		#subject::before { content: var(--prefix) attr(data-value) "\5D" }
		p::before { content: "wrong specificity" }
		p::before { color: red !important }
		#subject:before { color: green }
		p:first-child::after { content: attr(data-missing, "fallback") }
		p:last-child::after { content: "wrong child index" }
		span:empty::before { content: "" }
		span:empty::after { content: attr(data-missing) }
		span::after { content: "wrong specificity" }
		span::marker { content: "unsupported" }
		@supports (content: attr(data-value)) { p::after { color: green } }
	</style><main><p id="subject" data-value="&quot;var(--no)\tail">original</p><span></span></main>`))
	if err != nil {
		t.Fatal(err)
	}
	p := find(doc.Body, "p")
	span := find(doc.Body, "span")
	original := dom.Serialize(doc.Body)
	w := &warn.Collector{}
	styles := ComputeStylesW(doc, doc.StylesheetText, w)
	if got := dom.Serialize(doc.Body); got != original {
		t.Fatalf("cascade mutated the DOM: %q -> %q", original, got)
	}
	children := styles.LayoutChildren(p)
	if len(children) != 3 || children[1] != p.Children[0] {
		t.Fatalf("unexpected generated child order: %+v", children)
	}
	for i, want := range []string{`["var(--no)\tail]`, "fallback"} {
		pseudo := children[2*i]
		if got := pseudo.Children[0].Text; got != want {
			t.Errorf("generated text = %q, want %q", got, want)
		}
		if styles.GeneratedOrigin(pseudo) != p || pseudo.Parent != p {
			t.Errorf("incorrect originating element for %s", pseudo.Tag)
		}
	}
	red, _ := ParseColor("red")
	blue, _ := ParseColor("blue")
	green, _ := ParseColor("green")
	if styles.Style(children[0]).Color != red || styles.Style(children[2]).Color != green || styles.Style(children[2].Children[0]).Color != green || styles.Style(p).Color != blue {
		t.Fatal("pseudo styles did not apply independently and inherit from the originating element")
	}
	if children := styles.LayoutChildren(span); len(span.Children) != 0 || len(children) != 2 || len(children[0].Children) != 0 || len(children[1].Children) != 0 {
		t.Fatal("empty content should generate an empty box without changing :empty")
	}
	for _, warning := range w.Sorted() {
		if warning.Kind == "css-pseudo-element" && warning.Key != "marker" {
			t.Errorf("supported pseudo-element warned: %+v", warning)
		}
	}
}

func TestGeneratedContentSuppression(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>
		article::before, article::after, img::before, aside::after { content: "suppressed" }
		article::before { display: none }
		article::after { content: none }
		aside::after { content: var(--missing) }
	</style><article>x</article><img><aside>y</aside>`))
	if err != nil {
		t.Fatal(err)
	}
	styles := ComputeStyles(doc, doc.StylesheetText)
	for _, tag := range []string{"article", "img", "aside"} {
		n := find(doc.Body, tag)
		if got := len(styles.LayoutChildren(n)); got != len(n.Children) {
			t.Errorf("%s has %d layout children, want %d DOM children only", tag, got, len(n.Children))
		}
	}
}

func TestGeneratedContentUsesLayerCascade(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>
		@layer first, last;
		@layer first {
			p::before { content: "first" !important }
			p::after { content: "fallback" }
		}
		@layer last {
			p::before { content: "not first" !important }
			p::after { content: "discarded"; content: revert-layer }
		}
		p::before { content: "unlayered" !important }
	</style><p>body</p>`))
	if err != nil {
		t.Fatal(err)
	}
	s := ComputeStyles(doc, doc.StylesheetText)
	children := s.LayoutChildren(find(doc.Body, "p"))
	if len(children) != 3 || len(children[0].Children) != 1 || len(children[2].Children) != 1 {
		t.Fatalf("generated boxes missing: %+v", children)
	}
	if before, after := children[0].Children[0].Text, children[2].Children[0].Text; before != "first" || after != "fallback" {
		t.Errorf("generated text before = %q, after = %q", before, after)
	}
}
