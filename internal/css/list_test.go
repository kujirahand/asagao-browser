package css

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

func TestListStyleLonghandsAndInheritance(t *testing.T) {
	html := `<style>
		ul { list-style-type: square; list-style-position: inside; list-style-image: url("dot.png") }
		li.custom { list-style-type: "→ "; list-style-image: none }
		li.strnone { list-style-type: "none" }
	</style>
	<ul>
		<li id="a">a</li>
		<li id="b" class="custom">b</li>
		<li id="c" class="strnone">c</li>
	</ul>`
	w := new(warn.Collector)
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := ResolveSheets(doc, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	cs := ComputeStylesOpts(doc, sheets, w, ComputeOptions{Media: DefaultMedia()})
	if got := w.Sorted(); len(got) != 0 {
		t.Fatalf("unexpected warnings: %+v", got)
	}

	lis := findAll(doc.Body, "li")
	if len(lis) != 3 {
		t.Fatalf("got %d li, want 3", len(lis))
	}
	// Inherited from ul.
	sa := cs.Style(lis[0])
	if sa.ListStyleType != "square" || sa.ListStyleString || sa.ListStylePosition != "inside" || sa.ListStyleImage != "dot.png" {
		t.Errorf("li#a = type:%q str:%v pos:%q img:%q", sa.ListStyleType, sa.ListStyleString, sa.ListStylePosition, sa.ListStyleImage)
	}
	// Custom string overrides type, none clears image, position stays inherited.
	sb := cs.Style(lis[1])
	if sb.ListStyleType != "→ " || !sb.ListStyleString || sb.ListStylePosition != "inside" || sb.ListStyleImage != "" {
		t.Errorf("li#b = type:%q str:%v pos:%q img:%q", sb.ListStyleType, sb.ListStyleString, sb.ListStylePosition, sb.ListStyleImage)
	}
	// Quoted "none" is a literal string, not the keyword none.
	sc := cs.Style(lis[2])
	if sc.ListStyleType != "none" || !sc.ListStyleString {
		t.Errorf("li#c = type:%q str:%v, want literal string \"none\"", sc.ListStyleType, sc.ListStyleString)
	}
}

func TestListStyleShorthand(t *testing.T) {
	cases := []struct {
		decl     string
		wantType string
		wantStr  bool
		wantPos  string
		wantImg  string
	}{
		{"list-style: none", "none", false, "outside", ""},
		{"list-style: inside", "disc", false, "inside", ""},
		{"list-style: square inside", "square", false, "inside", ""},
		{"list-style: inside url(a.png) circle", "circle", false, "inside", "a.png"},
		{`list-style: "★ " inside`, "★ ", true, "inside", ""},
		{"list-style: none url(a.png)", "none", false, "outside", "a.png"},
		{"list-style: disc none", "disc", false, "outside", ""},
		{"list-style: none none", "none", false, "outside", ""},
		// Shorthand resets omitted longhands to initial values.
		{"list-style-position: inside; list-style-image: url(x.png); list-style: upper-roman", "upper-roman", false, "outside", ""},
		// Invalid shorthand is dropped atomically.
		{"list-style: square inside; list-style: bogus inside", "square", false, "inside", ""},
		{"list-style: square inside; list-style: none none none", "square", false, "inside", ""},
		{"list-style: square inside; list-style: disc circle", "square", false, "inside", ""},
	}
	for _, tc := range cases {
		doc, cs := compute(t, `<style>li { `+tc.decl+` }</style><ul><li>x</li></ul>`)
		s := cs.Style(find(doc.Body, "li"))
		if s.ListStyleType != tc.wantType || s.ListStyleString != tc.wantStr || s.ListStylePosition != tc.wantPos || s.ListStyleImage != tc.wantImg {
			t.Errorf("%s => type:%q str:%v pos:%q img:%q; want type:%q str:%v pos:%q img:%q",
				tc.decl, s.ListStyleType, s.ListStyleString, s.ListStylePosition, s.ListStyleImage,
				tc.wantType, tc.wantStr, tc.wantPos, tc.wantImg)
		}
	}
}

func TestListUADefaultsAndNesting(t *testing.T) {
	html := `
	<ul id="u1"><li>1
		<ul id="u2"><li>2
			<ul id="u3"><li>3
				<ul id="u4"><li>4</li></ul>
			</li></ul>
		</li></ul>
		<ol id="o1"><li>o1
			<ul id="ou1"><li>ou1</li></ul>
		</li></ol>
	</li></ul>
	<ol id="o2"><li>o2
		<ul id="ou2"><li>ou2</li></ul>
	</li></ol>
	<menu id="m1"><li>m</li></menu>`
	doc, cs := compute(t, html)
	want := map[string]string{
		"u1":  "disc",
		"u2":  "circle",
		"u3":  "square",
		"u4":  "square",
		"o1":  "decimal",
		"ou1": "square",
		"o2":  "decimal",
		"ou2": "circle",
		"m1":  "disc",
	}
	var check func(*dom.Node)
	check = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			if exp, ok := want[id]; ok {
				if got := cs.Style(n).ListStyleType; got != exp {
					t.Errorf("#%s list-style-type = %q, want %q", id, got, exp)
				}
			}
		}
		for _, c := range n.Children {
			check(c)
		}
	}
	check(doc.Body)
}

func TestListHTMLTypeHintsAndOverride(t *testing.T) {
	html := `<style>#override { list-style-type: lower-greek }</style>
	<ol id="o1" type="a"><li>x</li></ol>
	<ol id="o2" type="A"><li>x</li></ol>
	<ol id="o3" type="i"><li>x</li></ol>
	<ol id="o4" type="I"><li>x</li></ol>
	<ol id="o5" type="1"><li>x</li></ol>
	<ul id="u1" type="square"><li id="li1" type="circle">x</li></ul>
	<ol id="override" type="A"><li>x</li></ol>`
	doc, cs := compute(t, html)
	want := map[string]string{
		"o1":       "lower-alpha",
		"o2":       "upper-alpha",
		"o3":       "lower-roman",
		"o4":       "upper-roman",
		"o5":       "decimal",
		"u1":       "square",
		"li1":      "circle",
		"override": "lower-greek",
	}
	var check func(*dom.Node)
	check = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			if exp, ok := want[id]; ok {
				if got := cs.Style(n).ListStyleType; got != exp {
					t.Errorf("#%s list-style-type = %q, want %q", id, got, exp)
				}
			}
		}
		for _, c := range n.Children {
			check(c)
		}
	}
	check(doc.Body)
}

func TestListStyleKeywords(t *testing.T) {
	html := `<style>
		ul { list-style: square inside url(x.png) }
		li.init { list-style: initial }
		li.rev { list-style: revert }
	</style>
	<ul>
		<li class="init">a</li>
		<li class="rev">b</li>
	</ul>`
	doc, cs := compute(t, html)
	lis := findAll(doc.Body, "li")
	s0 := cs.Style(lis[0])
	if s0.ListStyleType != "disc" || s0.ListStylePosition != "outside" || s0.ListStyleImage != "" {
		t.Errorf("initial => type:%q pos:%q img:%q", s0.ListStyleType, s0.ListStylePosition, s0.ListStyleImage)
	}
	// revert on li returns to inherited from ul (UA doesn't set list-style on li).
	s1 := cs.Style(lis[1])
	if s1.ListStyleType != "square" || s1.ListStylePosition != "inside" || s1.ListStyleImage != "x.png" {
		t.Errorf("revert => type:%q pos:%q img:%q", s1.ListStyleType, s1.ListStylePosition, s1.ListStyleImage)
	}
}
