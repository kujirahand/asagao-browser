package css

import (
	"slices"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// vendorWarnings computes styles for src and returns the collected
// warnings keyed by "kind:key".
func vendorWarnings(t *testing.T, src string) (*dom.Document, *Computed, map[string]int) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	w := new(warn.Collector)
	sheets, err := ResolveSheets(doc, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	cs := ComputeStylesOpts(doc, sheets, w, ComputeOptions{Media: DefaultMedia()})
	counts := map[string]int{}
	for _, v := range w.Sorted() {
		counts[v.Kind+":"+v.Key] = v.Count
	}
	return doc, cs, counts
}

// Issue #721: prefixed properties map to their standard names.
func TestVendorPrefixCascade(t *testing.T) {
	doc, cs, counts := vendorWarnings(t, `<style>
.a { -webkit-user-select: none }
.b { -moz-user-select: none }
.c { -webkit-box-sizing: border-box }
.d { -webkit-column-break-inside: avoid }
.e { -webkit-mask-image: url(a.png) }
</style><p class="a">a</p><p class="b">b</p><p class="c">c</p><p class="d">d</p><p class="e">e</p>`)
	if len(counts) != 0 {
		t.Errorf("unexpected warnings: %v", counts)
	}
	ps := findAll(doc.Body, "p")
	if got := cs.Style(ps[0]).UserSelect; got != "none" {
		t.Errorf("-webkit-user-select: UserSelect = %q", got)
	}
	if got := cs.Style(ps[1]).UserSelect; got != "none" {
		t.Errorf("-moz-user-select: UserSelect = %q", got)
	}
	if !cs.Style(ps[2]).BorderBox {
		t.Error("-webkit-box-sizing: border-box not applied (BorderBox is false)")
	}
	if cs.Style(ps[0]).BorderBox {
		t.Error("ps[0] unexpectedly has BorderBox set")
	}
	if !cs.Style(ps[3]).PageBreakInsideAvoid {
		t.Error("-webkit-column-break-inside: avoid not applied")
	}
	if got := cs.Style(ps[4]).MaskImage; got != "a.png" {
		t.Errorf("-webkit-mask-image = %q", got)
	}
}

// A prefixed name and its standard name are the same property in the
// cascade: within one rule, the later declaration wins either way.
func TestVendorPrefixCascadeOrder(t *testing.T) {
	doc, cs, _ := vendorWarnings(t, `<style>
.a { user-select: text; -webkit-user-select: none }
.b { -webkit-user-select: none; user-select: text }
</style><p class="a">a</p><p class="b">b</p>`)
	ps := findAll(doc.Body, "p")
	if got := cs.Style(ps[0]).UserSelect; got != "none" {
		t.Errorf("standard then prefixed: UserSelect = %q, want none", got)
	}
	if got := cs.Style(ps[1]).UserSelect; got != "text" {
		t.Errorf("prefixed then standard: UserSelect = %q, want text", got)
	}
}

func TestVendorPrefixIgnored(t *testing.T) {
	const body = `<p>a</p>`
	doc, cs, counts := vendorWarnings(t, `<style>
p { -webkit-tap-highlight-color: red; -moz-appearance: none; -webkit-text-fill-color: red; -webkit-hyphens: auto }
</style>`+body)
	if len(counts) != 0 {
		t.Errorf("unexpected warnings: %v", counts)
	}
	pdoc, pcs, _ := vendorWarnings(t, body)
	got := cs.Style(find(doc.Body, "p"))
	want := pcs.Style(find(pdoc.Body, "p"))
	// The ignored properties have no style fields of their own; the
	// observable risk is one of them leaking into a real field (for
	// example -webkit-text-fill-color into Color).
	if got.Color != want.Color || got.UserSelect != want.UserSelect ||
		got.Display != want.Display || got.BorderBox != want.BorderBox ||
		got.PageBreakInsideAvoid != want.PageBreakInsideAvoid ||
		got.MaskImage != want.MaskImage || !slices.Equal(got.FontFamily, want.FontFamily) {
		t.Errorf("ignored properties changed the style:\n%+v\n%+v", got, want)
	}
}

func TestVendorPrefixLint(t *testing.T) {
	_, _, counts := vendorWarnings(t, `<style>p { -webkit-user-select: bogus }</style><p>a</p>`)
	if counts["css-value:user-select: bogus"] != 1 || len(counts) != 1 {
		t.Errorf("warnings = %v", counts)
	}
	_, _, counts = vendorWarnings(t, `<style>p { -webkit-user-select: none }</style><p>a</p>`)
	if len(counts) != 0 {
		t.Errorf("warnings = %v", counts)
	}
}

func TestVendorPseudoElements(t *testing.T) {
	_, _, counts := vendorWarnings(t, `<style>
input::-moz-focus-inner { border: 0 }
input::-webkit-search-cancel-button { display: none }
input::-webkit-search-decoration { display: none }
</style><input>`)
	if len(counts) != 0 {
		t.Errorf("unexpected warnings: %v", counts)
	}
	_, _, counts = vendorWarnings(t, `<style>li::marker { color: red }</style><ul><li>a</li></ul>`)
	if counts["css-pseudo-element:marker"] != 1 {
		t.Errorf("::marker warning missing: %v", counts)
	}
}

func TestMozSelection(t *testing.T) {
	doc, cs, counts := vendorWarnings(t, `<style>p::-moz-selection { color: red }</style><p>a</p>`)
	if len(counts) != 0 {
		t.Errorf("unexpected warnings: %v", counts)
	}
	s := cs.Style(find(doc.Body, "p"))
	if s.Selection.Foreground == nil || *s.Selection.Foreground != mustColor(t, "red") {
		t.Errorf("selection = %+v", s.Selection)
	}
}

func TestVendorSupports(t *testing.T) {
	for cond, want := range map[string]bool{
		"(-webkit-mask-image: none)":         true,
		"(-webkit-user-select: none)":        true,
		"(-webkit-tap-highlight-color: red)": false,
	} {
		if got := evalSupports(cond); got != want {
			t.Errorf("evalSupports(%q) = %v, want %v", cond, got, want)
		}
	}
}
