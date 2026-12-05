package css

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

func nearPage(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestPageRuleSizeAndMargin(t *testing.T) {
	src := `
		@page {
			size: A5;
			margin: 20mm;
			@top-center { content: "a; b"; }
			@bottom-left { content: "x"; }
		}
		p { color: red }
	`
	rules, page := parseSheetW(src, nil)
	if len(rules) != 1 || rules[0].decls[0].prop != "color" {
		t.Fatalf("rules = %+v", rules)
	}
	if !page.HasSize || page.Name != "A5" || page.Orientation != "" || page.SizeW != 0 {
		t.Fatalf("size = %+v", page)
	}
	want := 20 * 72 / 25.4
	for i, set := range page.MarginSet {
		if !set || !nearPage(page.Margin[i], want) {
			t.Fatalf("margin[%d] = %v set=%v, want %v", i, page.Margin[i], set, want)
		}
	}

	_, page = parseSheetW(`@page { size: A4 landscape; margin: 10pt 20pt 30pt 40pt; margin-left: 7pt }`, nil)
	if page.Name != "A4" || page.Orientation != "landscape" {
		t.Fatalf("named landscape = %+v", page)
	}
	if page.Margin != [4]float64{10, 20, 30, 7} {
		t.Fatalf("longhand = %v", page.Margin)
	}

	_, page = parseSheetW(`@page { size: landscape; } @page { margin-top: 5mm }`, nil)
	if !page.HasSize || page.Name != "" || page.Orientation != "landscape" || !page.MarginSet[Top] || page.MarginSet[Right] {
		t.Fatalf("orientation then margin = %+v", page)
	}

	_, page = parseSheetW(`@page { size: 10cm 20cm }`, nil)
	if !nearPage(page.SizeW, 10*720/25.4) || !nearPage(page.SizeH, 20*720/25.4) || page.Name != "" {
		t.Fatalf("lengths = %+v", page)
	}
	_, page = parseSheetW(`@page { size: 8cm }`, nil)
	if !nearPage(page.SizeW, 8*720/25.4) || page.SizeW != page.SizeH {
		t.Fatalf("square = %+v", page)
	}
	_, page = parseSheetW(`@page { size: portrait A3 }`, nil)
	if page.Name != "A3" || page.Orientation != "portrait" {
		t.Fatalf("portrait name = %+v", page)
	}
}

func TestPageRuleIgnoresSelectorsAndNestedBoxes(t *testing.T) {
	w := new(warn.Collector)
	src := `@page :left { size: A3; margin: 1mm } @page { @top-center { content: "h"; } size: A5; margin: 0 } @media print { p { color: red } }`
	rules, page := parseSheetW(src, w)
	if len(rules) != 0 {
		t.Fatalf("rules leaked: %+v", rules)
	}
	if !page.HasSize || page.Name != "A5" || !page.MarginSet[Top] || page.Margin[Top] != 0 {
		t.Fatalf("page = %+v", page)
	}
	got := map[string]int{}
	for _, v := range w.Sorted() {
		got[v.Kind+":"+v.Key] = v.Count
	}
	if got["css-at-rule:@page"] != 1 || got["css-at-rule:@media"] != 1 || len(got) != 2 {
		t.Fatalf("warnings = %+v", w.Sorted())
	}

	doc, err := dom.Parse(strings.NewReader(`<style>@page { size: B5 }</style><style>@page { margin: 4pt }</style><p>x</p>`))
	if err != nil {
		t.Fatal(err)
	}
	c := ComputeStylesW(doc, doc.StylesheetText, nil)
	if c.Page.Name != "B5" || !c.Page.MarginSet[Left] || c.Page.Margin[Left] != 4 {
		t.Fatalf("merged = %+v", c.Page)
	}
}

func TestPageRuleZeroSizeIsIgnored(t *testing.T) {
	for _, bad := range []string{"0", "0pt", "0mm", "0 10mm", "10mm 0pt"} {
		_, page := parseSheetW(`@page { size: A5 } @page { size: `+bad+` }`, nil)
		if !page.HasSize || page.Name != "A5" || page.SizeW != 0 || page.SizeH != 0 {
			t.Fatalf("size %q erased earlier size: %+v", bad, page)
		}
	}
	_, page := parseSheetW(`@page { size: 0 }`, nil)
	if page.HasSize {
		t.Fatalf("lone zero size accepted: %+v", page)
	}
}

func TestPageRuleBracesInStrings(t *testing.T) {
	for _, s := range []string{`"}"`, `"{"`, `'}'`, `"\"}"`} {
		src := `@page { @top-center { content: ` + s + `; } size: A5; margin-top: 3pt }`
		_, page := parseSheetW(src, nil)
		if !page.HasSize || page.Name != "A5" || !page.MarginSet[Top] || page.Margin[Top] != 3 {
			t.Fatalf("content %s broke following declarations: %+v", s, page)
		}
	}

	src := `@media print { p::before { content: "}"; } @page { size: A3 } } @page { size: A5 }`
	rules, page := parseSheetW(src, nil)
	if len(rules) != 0 || page.Name != "A5" {
		t.Fatalf("string brace in @media leaked: rules=%+v page=%+v", rules, page)
	}
}

func TestPrintPageNamedCascade(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<style>
  @page Appendix, Reports { size: 160pt 120pt; margin-left: 17pt; @top-center { content: "selected" } }
  @page { size: A4; margin: 13pt; @top-center { content: "base; " counter(page) "/" counter(pages); color: red } }
  @page Appendix { @top-center { content: "not valid" unknown(); color: blue } }
  @page Reports { @top-center { content: none } }
 </style><section style="page: Appendix"><p style="page: inherit">one</p></section><aside style="page: Reports; page: 14px">two</aside>`))
	if err != nil {
		t.Fatal(err)
	}
	c := ComputeStyles(doc, doc.StylesheetText)
	a, b := doc.Body.Children[0], doc.Body.Children[1]
	if c.Style(a).PageName != "Appendix" || c.Style(a.Children[0]).PageName != "Appendix" || c.Style(b).PageName != "Reports" {
		t.Fatalf("page declarations lost")
	}
	p := c.PageRule("Appendix")
	if p.SizeW != 160 || p.SizeH != 120 || p.Margin != [4]float64{13, 13, 13, 17} {
		t.Fatalf("named page = %+v", p)
	}
	boxes := p.MarginBoxes(2, 3)
	if len(boxes) != 1 || boxes[0].Text != "selected" || boxes[0].Style.Color.B != 1 {
		t.Fatalf("named boxes = %+v", boxes)
	}
	if b := c.PageRule("Reports").MarginBoxes(3, 3); len(b) != 0 {
		t.Fatalf("content:none failed: %+v", b)
	}
	if b := c.PageRule("appendix").MarginBoxes(1, 3); len(b) != 1 || b[0].Text != "base; 1/3" {
		t.Fatalf("unnamed boxes = %+v", b)
	}
}
