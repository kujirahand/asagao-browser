package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func mustColor(t *testing.T, s string) Color {
	t.Helper()
	c, ok := ParseColor(s)
	if !ok {
		t.Fatalf("ParseColor(%q) failed", s)
	}
	return c
}

func TestMediaMatches(t *testing.T) {
	print800 := Media{Type: "print", Width: 800, Height: 1000}
	screen400 := Media{Type: "screen", Width: 400, Height: 300}
	tests := []struct {
		q    string
		env  Media
		want bool
	}{
		{"print", print800, true},
		{"screen", print800, false},
		{"all", screen400, true},
		{"", print800, true},
		{"only screen", screen400, true},
		{"not screen", print800, true},
		{"not print", print800, false},
		{"screen, print", print800, true},
		{"tv", print800, false},
		{"not tv", print800, true},
		{"(max-width: 600px)", screen400, true},
		{"(max-width: 600px)", print800, false},
		{"(min-width: 600px)", print800, true},
		{"screen and (min-width: 300px) and (max-width: 500px)", screen400, true},
		{"print and (max-width: 600px)", print800, false},
		{"(min-width: 40em)", print800, true},  // 40em = 640px
		{"(min-width: 60em)", print800, false}, // 60em = 960px
		{"(orientation: portrait)", print800, true},
		{"(orientation: landscape)", screen400, true},
		{"(orientation: landscape)", print800, false},
		{"(hover: hover)", print800, false}, // unknown feature: not all
		{"(width)", print800, true},
		{"not (max-width: 600px)", print800, true},
	}
	for _, tt := range tests {
		if got := tt.env.matches(parseMediaQueryList(tt.q)); got != tt.want {
			t.Errorf("matches(%q, %+v) = %v, want %v", tt.q, tt.env, got, tt.want)
		}
	}
}

func TestMediaPrefers(t *testing.T) {
	def := Media{Type: "screen", Width: 1024, Height: 768}
	dark := Media{Type: "screen", Width: 1024, Height: 768, ColorScheme: "dark"}
	tests := []struct {
		q    string
		env  Media
		want bool
	}{
		{"(prefers-color-scheme: dark)", def, false},
		{"(prefers-color-scheme: light)", def, true},
		{"(prefers-color-scheme: no-preference)", def, false},
		{"(prefers-color-scheme)", def, true},
		{"(prefers-color-scheme: bogus)", def, false},
		{"(prefers-color-scheme: dark)", dark, true},
		{"(prefers-color-scheme: light)", dark, false},
		{"(prefers-reduced-motion: reduce)", def, false},
		{"(prefers-reduced-motion: no-preference)", def, true},
		{"screen and (prefers-color-scheme: light)", def, true},
		{"screen and (prefers-color-scheme: dark)", def, false},
		{"not screen and (prefers-color-scheme: dark)", def, true},
		{"(prefers-color-scheme: dark), (min-width: 100px)", def, true},
		{"(prefers-color-scheme: light) and (prefers-reduced-motion: reduce)", def, false},
	}
	for _, tt := range tests {
		if got := tt.env.MatchesAttr(tt.q); got != tt.want {
			t.Errorf("MatchesAttr(%q, %+v) = %v, want %v", tt.q, tt.env, got, tt.want)
		}
	}
}

// Issue #353: MediaWiki writes its breakpoints with calc()
// (max-width: calc(1120px - 1px)). A calc() with no percentage term
// must evaluate; one with a percentage has no base and stays invalid.
func TestMediaCalcLengths(t *testing.T) {
	screen800 := Media{Type: "screen", Width: 800, Height: 1000}
	screen1200 := Media{Type: "screen", Width: 1200, Height: 1000}
	tests := []struct {
		q    string
		env  Media
		want bool
	}{
		{"screen and (max-width: calc(1120px - 1px))", screen800, true},
		{"screen and (max-width: calc(1120px - 1px))", screen1200, false},
		{"screen and (min-width: calc(640px - 1px))", screen800, true},
		{"screen and (min-width: calc(640px - 1px))", Media{Type: "screen", Width: 600}, false},
		{"screen and (min-width: calc(1120px))", screen1200, true},
		{"(width <= calc(1120px - 1px))", screen800, true},
		{"(width <= calc(1120px - 1px))", screen1200, false},
		{"(max-width: calc(100% - 10px))", screen800, false}, // percentage: no base
		{"(max-width: calc(0% + 600px))", screen800, false},  // a % term, even with a zero coefficient
		{"(max-width: calc(100% - 100% + 600px))", screen800, false},
		{"(max-width: min(600px, calc(700px - 10px)))", screen800, false},
		{"(max-width: min(600px, calc(700px - 10px)))", Media{Type: "screen", Width: 500}, true},
	}
	for _, tt := range tests {
		if got := tt.env.matches(parseMediaQueryList(tt.q)); got != tt.want {
			t.Errorf("matches(%q, %+v) = %v, want %v", tt.q, tt.env, got, tt.want)
		}
	}
}

// The Wikipedia search container pair: hidden by default, shown at
// min-width:1120px. With the calc() breakpoints around it evaluating
// as in a browser, the container follows the viewport width.
func TestMediaBlocksApplyCalc(t *testing.T) {
	src := `<style>
.box { display: none }
@media screen and (min-width: 1120px) { .box { display: block } }
@media screen and (max-width: calc(1120px - 1px)) { .box { color: red } }
</style><div class="box"></div>`
	styleWith := func(env Media) *Style {
		doc, err := dom.Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		styles := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil, ComputeOptions{Media: env})
		return styles.Style(find(doc.Body, "div"))
	}
	if got := styleWith(Media{Type: "screen", Width: 1200, Height: 1000}).Display; got != "block" {
		t.Errorf("wide display = %q, want block", got)
	}
	st := styleWith(Media{Type: "screen", Width: 800, Height: 1000})
	if st.Display != "none" {
		t.Errorf("narrow display = %q, want none", st.Display)
	}
	if st.Color != mustColor(t, "red") {
		t.Errorf("narrow color = %v, want red (calc max-width block applied)", st.Color)
	}
}

func TestMediaBlocksApply(t *testing.T) {
	src := `<style>
		p { color: #111111 }
		@media print { p { color: #222222 } }
		@media screen { p { color: #333333 } }
		@media (max-width: 600px) { p { font-size: 20pt } }
		@media print { @media (min-width: 100px) { p { text-decoration: underline } } }
	</style><p>x</p>`
	computeWith := func(env Media) *Style {
		doc, err := dom.Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		styles := ComputeStylesOpts(doc, SheetsOf(doc.StylesheetText), nil, ComputeOptions{Media: env})
		return styles.Style(find(doc.Body, "p"))
	}
	p := computeWith(Media{Type: "print", Width: 800, Height: 1000})
	if p.Color != mustColor(t, "#222222") {
		t.Errorf("print color = %v, want #222222", p.Color)
	}
	if p.TextDecoration != "underline" {
		t.Errorf("nested @media did not apply: %q", p.TextDecoration)
	}
	s := computeWith(Media{Type: "screen", Width: 400, Height: 300})
	if s.Color != mustColor(t, "#333333") {
		t.Errorf("screen color = %v, want #333333", s.Color)
	}
	if s.FontSize.Value != 20 {
		t.Errorf("max-width font-size = %v, want 20", s.FontSize.Value)
	}
}

func TestMediaAttributeFiltersSheet(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style media="screen">p { color: #333333 }</style><style media="print">p { color: #222222 }</style><p>x</p>`))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := ResolveSheets(doc, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	styles := ComputeStylesOpts(doc, sheets, nil, ComputeOptions{Media: Media{Type: "print", Width: 800}})
	if got := styles.Style(find(doc.Body, "p")).Color; got != mustColor(t, "#222222") {
		t.Errorf("print color = %v, want #222222 (screen sheet must be skipped)", got)
	}
}

func TestMediaRangeSyntax(t *testing.T) {
	print800 := Media{Type: "print", Width: 800, Height: 1000}
	tests := []struct {
		q    string
		want bool
	}{
		{"(width >= 600px)", true},
		{"(width > 800px)", false},
		{"(width <= 800px)", true},
		{"(width < 800px)", false},
		{"(600px <= width)", true},
		{"(900px > width)", true},
		{"(400px <= width <= 800px)", true},
		{"(400px <= width < 800px)", false},
		{"(400px < width <= 900px)", true},
		{"(width >= 40em)", true},  // 640px
		{"(WIDTH >= 600px)", true}, // feature names are case-insensitive
		{"(600px <= Width)", true}, // in every position
		{"(400px <= WIDTH <= 800px)", true},
		{"(height >= 600px)", false}, // height features unsupported: not all
	}
	for _, tt := range tests {
		if got := print800.matches(parseMediaQueryList(tt.q)); got != tt.want {
			t.Errorf("matches(%q) = %v, want %v", tt.q, got, tt.want)
		}
	}
}

func TestSheetMatchesMedia(t *testing.T) {
	// Property: a sheet carrying two media lists matches exactly when
	// both lists do, across a matrix of list shapes and environments
	// (including unknown heights, where every height condition and
	// "landscape" are false but "portrait" is true).
	lists := []string{
		"", "all", "screen", "print", "only screen",
		"not screen", "not print", "not all", "tv", "not tv",
		"(min-width: 500px)", "(max-width: 600px)", "(width)",
		"(min-height: 0px)", "(min-height: 100px)",
		"screen and (min-width: 300px)", "print, screen",
		"screen and (min-width: 300px), print and (max-width: 600px)",
		"(orientation: landscape)", "(orientation: portrait)",
		"not (orientation: landscape)", "not (max-width: 600px)",
		"(hover: hover)", "(min-width: 40em)",
	}
	envs := []Media{
		{Type: "print", Width: 800, Height: 1000},
		{Type: "screen", Width: 400, Height: 300},
		{Type: "screen", Width: 800, Height: 600},
		{Type: "print", Width: 400, Height: 300},
		{Type: "screen", Width: 550, Height: 700},
		{Type: "screen", Width: 800, Height: 0}, // height unknown
		{Type: "print", Width: 800, Height: 0},
	}
	for _, a := range lists {
		for _, b := range lists {
			sh := Sheet{Media: []string{a, b}}
			for _, env := range envs {
				want := env.MatchesAttr(a) && env.MatchesAttr(b)
				if got := sh.MatchesMedia(env); got != want {
					t.Errorf("Sheet{%q, %q}.MatchesMedia(%+v) = %v, want %v", a, b, env, got, want)
				}
			}
		}
	}
	// An empty chain and empty lists match everything.
	for _, env := range envs {
		if !(Sheet{}).MatchesMedia(env) {
			t.Errorf("empty sheet does not match %+v", env)
		}
	}
}
