package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestSheetEscapedSelectors(t *testing.T) {
	const body = `<p id="a" class="!relative"></p>` +
		`<p id="b" class="w-1/2"></p>` +
		`<p id="c" class="lg:relative"></p>` +
		`<p id="d" class="123"></p>` +
		`<p id="e" class="Ab"></p>` +
		"<p id=\"f\" class=\"Л\"></p>" +
		`<p id="123"></p>` +
		`<p id="g" data-x="a:b"></p>` +
		`<div id="h"><span id="i" class="123"></span></div>`
	ids := []string{"a", "b", "c", "d", "e", "f", "123", "g", "i"}
	cases := []struct {
		sel  string
		want []string
	}{
		{`.\!relative`, []string{"a"}},
		{`.w-1\/2`, []string{"b"}},
		{`.lg\:relative`, []string{"c"}},
		{`.\31 23`, []string{"d", "i"}},
		{`.\41 b`, []string{"e"}},
		{`.\41b`, []string{"f"}},
		{`#\31 23`, []string{"123"}},
		{`[data-x=a\:b]`, []string{"g"}},
		{`div .\31 23`, []string{"i"}},
		{`div > .\31 23`, []string{"i"}},
		{`.\31 23, .\!relative`, []string{"a", "d", "i"}},
		{`p.\!relative`, []string{"a"}},
	}
	for _, c := range cases {
		got := redIDs(t, `<style>`+c.sel+` { background-color: #ff0000 }</style>`+body, ids...)
		t.Run(c.sel, func(t *testing.T) { wantRed(t, got, c.want...) })
	}
}

func TestSheetEscapedNamesAndValues(t *testing.T) {
	const body = `<div id="a" data-x="ab"></div>` +
		`<section id="b" data-x="a]b"></section>` +
		`<p id="c" data-x="a:b"></p>` +
		`<ul id="d"><li id="e"></li></ul>` +
		`<span id="h" class="a)b"></span>`
	ids := []string{"a", "b", "c", "d", "e", "h"}
	cases := []struct {
		sel  string
		want []string
	}{
		// Escaped tag names, decoded and then case-folded.
		{`d\69v`, []string{"a"}},
		{`D\49 V`, []string{"a"}},
		{`ul > l\69`, []string{"e"}},
		{`d\69v.x`, nil},
		// Escaped attribute names.
		{`[dat\61-x="ab"]`, []string{"a"}},
		{`[dat\61-x=ab]`, []string{"a"}},
		// Hex escapes in quoted values; \61b is the single code point U+061B.
		{`[data-x="\61 b"]`, []string{"a"}},
		{`[data-x="\61b"]`, nil},
		{`[data-x="a\3a b"]`, []string{"c"}},
		{`[data-x="a\3a  b"]`, nil},
		// An escaped ] does not close the attribute selector.
		{`[data-x=a\]b]`, []string{"b"}},
		{`[data-x="a]b"]`, []string{"b"}},
		{`[data-x=a\:b]`, []string{"c"}},
		// Escaped pseudo-class names.
		{`li:first\2d child`, []string{"e"}},
		{`li:FIRST\2D CHILD`, []string{"e"}},
		// An escaped ) does not close a functional pseudo-class.
		{`:is(.a\)b)`, []string{"h"}},
	}
	for _, c := range cases {
		got := redIDs(t, `<style>`+c.sel+` { background-color: #ff0000 }</style>`+body, ids...)
		t.Run(c.sel, func(t *testing.T) { wantRed(t, got, c.want...) })
	}
}

func TestDecodeStringEscapes(t *testing.T) {
	for in, want := range map[string]string{
		`abc`:       "abc",
		`\61 b`:     "ab",
		`\61  b`:    "a b",
		`a\"b`:      `a"b`,
		"a\\\nb":    "ab",
		"a\\\r\nb":  "ab",
		`a\`:        "a",
		`\0 x`:      "�x",
		`\110000 x`: "�x",
	} {
		if got := decodeStringEscapes(in); got != want {
			t.Errorf("decodeStringEscapes(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompileSelectorEscaped(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<div class="!relative w-1/2"><i class="123"></i></div>`))
	if err != nil {
		t.Fatal(err)
	}
	count := func(sel string) int {
		m, ok := CompileSelector(sel)
		if !ok {
			t.Fatalf("%q rejected", sel)
		}
		n := 0
		var walk func(*dom.Node)
		walk = func(x *dom.Node) {
			if m.Matches(x) {
				n++
			}
			for _, c := range x.Children {
				walk(c)
			}
		}
		walk(doc.Body)
		return n
	}
	for sel, want := range map[string]int{
		`.\!relative`: 1,
		`.w-1\/2`:     1,
		`.\31 23`:     1,
		`div .\31 23`: 1,
	} {
		if got := count(sel); got != want {
			t.Errorf("%q: got %d, want %d", sel, got, want)
		}
	}
}

func TestEscapedSelectorSingleCompound(t *testing.T) {
	sel, ok := parseExtSelector(`div .\31 23`)
	if !ok {
		t.Fatal("rejected")
	}
	if len(sel.parts) != 2 {
		t.Fatalf("got %d compounds, want 2", len(sel.parts))
	}
	if got := sel.parts[1].classes; len(got) != 1 || got[0] != "123" {
		t.Errorf("classes = %q, want [123]", got)
	}
	// An escaped combinator character stays inside the compound.
	sel, ok = parseExtSelector(`.a\+b`)
	if !ok || len(sel.parts) != 1 || sel.parts[0].classes[0] != "a+b" {
		t.Errorf(`.a\+b parsed as %+v (ok=%v)`, sel, ok)
	}
	sels, ok := parseSelectorList(`.a\,b`)
	if !ok || len(sels) != 1 || sels[0].parts[0].classes[0] != "a,b" {
		t.Errorf(`.a\,b parsed as %+v (ok=%v)`, sels, ok)
	}
}

func TestReadIdentEscapes(t *testing.T) {
	cases := []struct {
		in   string
		want string
		end  int
	}{
		{`abc`, "abc", 3},
		{`a\:b`, "a:b", 4},
		{`\31 23`, "123", 6},
		{`\31  23`, "1", 4}, // only one terminating space is consumed
		{`\41 b`, "Ab", 5},
		{`\41b`, "Л", 4},
		{`\0 x`, "�x", 4},
		{`\D800 x`, "�x", 7},
		{`\110000 x`, "�x", 9},
		{`\0000041`, "\x041", 8}, // at most 6 hex digits: \000004 then a literal 1
		{"\\éx", "éx", 4},
		{`ab\`, "ab�", 3}, // an escape at the end of the input yields U+FFFD
		{"ab\\\ncd", "ab", 2},
		{"\\31\r\n23", "123", 7},   // a CRLF pair is the one whitespace terminator
		{"ab\\\r\ncd", "ab", 2},   // a backslash before a newline is invalid
	}
	for _, c := range cases {
		got, end := readIdent(c.in, 0)
		if got != c.want || end != c.end {
			t.Errorf("readIdent(%q) = %q, %d; want %q, %d", c.in, got, end, c.want, c.end)
		}
	}
}

func TestPageIdentifierEscapes(t *testing.T) {
	// Reserved words stay reserved when spelled with escapes: the decoded
	// identifier is what is compared.
	for _, v := range []string{`aut\o`, `AUTO`, `inher\69 t`} {
		if pageIdentifier(v) {
			t.Errorf("pageIdentifier(%q) = true, want false (reserved)", v)
		}
	}
	for _, v := range []string{`my-page`, `my\2d page`, `p\61 ge`} {
		if !pageIdentifier(v) {
			t.Errorf("pageIdentifier(%q) = false, want true", v)
		}
	}
}

func TestEscapedSelectorInvalid(t *testing.T) {
	// A backslash before a newline is an invalid escape, so the
	// selector is invalid. (A backslash at the very end of the
	// input is NOT invalid: it yields U+FFFD per CSS Syntax, so
	// `.a\` selects the class "a\uFFFD" — see WPT
	// ParentNode-querySelector-escapes, Issue #866.)
	for _, bad := range []string{"div.\\\nb"} {
		// No panic; a stylesheet rule with such a selector must simply not match.
		if _, ok := CompileSelector(bad); ok {
			t.Errorf("%q accepted", bad)
		}
		got := redIDs(t, `<style>`+bad+` { background-color: #ff0000 }</style><p id="a" class="a"></p>`, "a")
		wantRed(t, got)
	}
	for _, good := range []string{`.a\`, `.\`} {
		if _, ok := CompileSelector(good); !ok {
			t.Errorf("%q rejected, want valid (trailing escape is U+FFFD)", good)
		}
	}
}
