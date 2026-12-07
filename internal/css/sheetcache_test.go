package css

import (
	"container/list"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

var sheetCacheTestSheets = []string{
	// Sheet 1: named layers (with nesting and a statement-only order
	// declaration), @font-face, @property, a named @page, an
	// unsupported property and an unsupported at-rule (warnings).
	// Layer "a" also sets .card's color so that sheet 2's conflicting
	// layered colors expose any layer-ID mixup between the cached
	// (sheet-local) numbering and the document numbering.
	`
	@layer a { .card { color: #010000; } }
	@layer reset, components;
	@layer components.ui { .card { color: #111; } }
	@layer reset { .card { color: #999; margin: 0; } }
	@font-face { font-family: "Cached"; src: url(cached.woff2); }
	@property --accent { syntax: "<color>"; inherits: false; initial-value: #123456; }
	@page chapter { margin: 2cm; size: A5; }
	@page { margin: 1cm; }
	.card { --accent: #abcdef; bogus-property: 1; }
	.other { bogus-property: 5; }
	@unknown-at-rule { x: y; }
	@layer q { @layer { .card { background-color: #0d0000; } } @layer mid { .card { background-color: #0e0000; } } @layer { .card { background-color: #0f0000; } } }
	`,
	// Sheet 2: an anonymous layer, a layer declared in sheet 1,
	// @media that matches and one that does not, another @page for
	// the same name (contributions must merge across sheets).
	`
	@layer q { @layer { .card { background-color: #100000; } } }
	@layer { .card { padding: 4px; color: #020000; } }
	@layer a { .card { color: #030000; } }
	@layer components { .card { border-width: 1px; } }
	@media screen and (min-width: 100px) { .card { display: block; } }
	@media print { .card { display: none; } }
	@page chapter { margin-top: 3cm; }
	.title { font-family: "Cached"; color: var(--accent); bogus-property: 2; }
	`,
}

var sheetCacheTestDoc *dom.Document

func computeForSheetCacheTest(t *testing.T) (*Computed, *warn.Collector) {
	t.Helper()
	// One shared document: Computed keys styles by node pointer, so
	// cross-run comparison needs the same nodes.
	if sheetCacheTestDoc == nil {
		doc, err := dom.Parse(strings.NewReader(
			`<html><body><div class="card"><h1 class="title">T</h1></div></body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		sheetCacheTestDoc = doc
	}
	doc := sheetCacheTestDoc
	sheets := make([]Sheet, len(sheetCacheTestSheets))
	for i, text := range sheetCacheTestSheets {
		sheets[i] = Sheet{Text: text, BaseDir: "/base/"}
	}
	w := &warn.Collector{}
	c := ComputeStylesOpts(doc, sheets, w, ComputeOptions{Media: DefaultMedia()})
	return c, w
}

func TestSheetCacheReplayEquivalence(t *testing.T) {
	// Reference run with the cache disabled (direct parse), then a
	// cold cached run (capture + replay) and a warm run (replay):
	// all three must produce identical results. Comparing cached
	// runs only against each other would not catch a replay bug,
	// because the capture path itself finishes through replay.
	sheetCacheEnabled = false
	cold, coldW := computeForSheetCacheTest(t)
	sheetCacheEnabled = true
	defer func() { sheetCacheEnabled = true }()

	saved := parsedSheets
	parsedSheets = &sheetCache{items: map[sheetCacheKey]*list.Element{}, order: list.New()}
	defer func() { parsedSheets = saved }()
	cold2, cold2W := computeForSheetCacheTest(t)
	warm, warmW := computeForSheetCacheTest(t)

	for name, pair := range map[string][2]*Computed{"warm": {cold, warm}, "cold2": {cold, cold2}} {
		a, b := pair[0], pair[1]
		if !reflect.DeepEqual(a.FontFaces, b.FontFaces) {
			t.Errorf("%s: FontFaces differ:\n%+v\n%+v", name, a.FontFaces, b.FontFaces)
		}
		if !reflect.DeepEqual(a.NamedPages, b.NamedPages) {
			t.Errorf("%s: NamedPages differ:\n%+v\n%+v", name, a.NamedPages, b.NamedPages)
		}
		if !reflect.DeepEqual(a.Page, b.Page) {
			t.Errorf("%s: Page differs:\n%+v\n%+v", name, a.Page, b.Page)
		}
		if len(a.styles) != len(b.styles) {
			t.Fatalf("%s: style count %d vs %d", name, len(a.styles), len(b.styles))
		}
		for n, sa := range a.styles {
			sb, ok := b.styles[n]
			if !ok {
				t.Fatalf("%s: node missing from second run", name)
			}
			if !reflect.DeepEqual(sa, sb) {
				t.Errorf("%s: style differs for <%s>:\n%+v\n%+v", name, n.Tag, sa, sb)
			}
		}
	}
	if !reflect.DeepEqual(coldW.Sorted(), warmW.Sorted()) {
		t.Errorf("warnings differ:\n%v\n%v", coldW.Sorted(), warmW.Sorted())
	}
	if !reflect.DeepEqual(coldW.Sorted(), cold2W.Sorted()) {
		t.Errorf("cold2 warnings differ:\n%v\n%v", coldW.Sorted(), cold2W.Sorted())
	}
	if len(coldW.Sorted()) == 0 {
		t.Fatal("expected parse warnings from the fixture sheets")
	}
}

// The same text under a different media environment must not be
// served the other environment's parse.
func TestSheetCacheMediaKey(t *testing.T) {
	text := `@media print { .x { display: none; } } .x { color: red; }`
	parse := func(m Media) []rule {
		st := newSheetState()
		rules, _ := parseSheetCached(text, nil, &m, st)
		return rules
	}
	screenM := Media{Type: "screen", Width: 800, Height: 600}
	screen := parse(screenM)
	printM := Media{Type: "print", Width: 800, Height: 600}
	printed := parse(printM)
	if len(screen) == len(printed) {
		t.Fatalf("screen rules %d, print rules %d: media key not separating", len(screen), len(printed))
	}
	// And the screen parse is still intact afterwards.
	if got := parse(screenM); len(got) != len(screen) {
		t.Fatalf("screen rules changed: %d vs %d", len(got), len(screen))
	}
}

// BenchmarkSheetCacheWarmCompute measures repeated style computation
// over a document using one large shared stylesheet: the first
// iteration parses, the rest replay from the cache.
func BenchmarkSheetCacheWarmCompute(b *testing.B) {
	doc, err := dom.Parse(strings.NewReader(
		`<html><body><div class="card"><h1 class="title">T</h1></div></body></html>`))
	if err != nil {
		b.Fatal(err)
	}
	sheets := []Sheet{{Text: bigSheetText(2000)}}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		ComputeStylesOpts(doc, sheets, nil, ComputeOptions{Media: DefaultMedia()})
	}
}

func bigSheetText(nRules int) string {
	var sb strings.Builder
	for i := 0; i < nRules; i++ {
		fmt.Fprintf(&sb, ".cls%d > div.item%d[data-x='%d'] { margin: %dpx %dpx; padding: 4px 8px; color: #336699; background: linear-gradient(to right, red, blue); font-size: 14px; line-height: 1.5; border: 1px solid #ccc; }\n", i, i, i, i%20, i%7)
		if i%50 == 0 {
			sb.WriteString("@media screen and (min-width: 800px) { .wide { display: flex; gap: 8px; } }\n")
		}
	}
	return sb.String()
}
