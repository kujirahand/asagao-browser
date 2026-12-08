package css

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// TestRuleIndexMatchesBruteForce proves the indexed lookup returns exactly
// the same matched slices (order and fields) as the brute-force matchRules
// for every element of documents and stylesheets that exercise the bucket
// keys (tag / class / id / universal) and the selector machinery.
func TestRuleIndexMatchesBruteForce(t *testing.T) {
	docs := []string{
		`<html><body><div id="a" class="x y"><p class="x">t</p><span>s</span></div><p id="b">u</p></body></html>`,
		`<html><body><ul><li>1</li><li class="on">2</li><li>3</li></ul><a href="https://example.com" data-k="v">l</a><input type="text"></body></html>`,
		`<html><body><div class="x x y"><p class="y">dup class tokens</p></div><section><article class="z">a</article></section></body></html>`,
	}
	sheets := []string{
		`div{color:red}.x{color:blue}#a{color:green}*{margin:0}p.x{font-weight:bold}div p{color:purple}div>p{color:orange}li+li{color:teal}li~li{color:olive}`,
		`li:nth-child(2){color:red}li:first-child{color:blue}a[href]{color:green}a[data-k="v"]{color:purple}:is(p,span){color:gray}:not(.x){color:black}input[type="text"]{color:brown}`,
		`.y::before{content:"b"}.z::after{content:"a"}::selection{color:yellow}p::selection{background-color:pink}div::before{content:"d"}`,
		`:root{--c:red}html body section article{color:red}.missing{color:blue}#missing{color:green}[data-none]{color:gray}???{color:red}`,
		`:where(.x, #a){color:red}div:where(.y){color:blue}head{color:green}title{color:gray}`,
	}
	ruleSets := map[string][]rule{}
	for i, sh := range sheets {
		ruleSets[fmt.Sprintf("sheet%d", i)] = parseSheet(sh)
	}
	ruleSets["ua"] = uaRules
	ruleSets["generated-before"] = generatedRules(parseSheet(sheets[2]), "before")
	ruleSets["generated-after"] = generatedRules(parseSheet(sheets[2]), "after")
	ruleSets["selection"] = selectionRules(parseSheet(sheets[2]))

	var walk func(n *dom.Node, f func(*dom.Node))
	walk = func(n *dom.Node, f func(*dom.Node)) {
		f(n)
		for _, c := range n.Children {
			walk(c, f)
		}
	}
	checked := 0
	for di, src := range docs {
		doc, err := dom.Parse(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		// Walk from the document element so html/head are checked too.
		start := doc.Body
		for start.Parent != nil && !start.Parent.IsText() {
			start = start.Parent
		}
		for name, rules := range ruleSets {
			ix := newRuleIndex(rules)
			walk(start, func(n *dom.Node) {
				if n.IsText() {
					return
				}
				checked++
				want := matchRules(rules, n, nil)
				got := ix.match(n, nil)
				if len(want) == 0 && len(got) == 0 {
					return
				}
				if !reflect.DeepEqual(want, got) {
					t.Errorf("doc%d %s node <%s>: mismatch\nwant: %+v\ngot:  %+v", di, name, n.Tag, want, got)
				}
			})
		}
	}
	if checked == 0 {
		t.Fatal("no nodes checked")
	}
}

// BenchmarkComputeStylesIndexed measures ComputeStylesOpts over a synthetic
// document with 200 author rules and a few thousand elements (Issue #464).
func BenchmarkComputeStylesIndexed(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("<html><head><style>")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, ".c%d{color:#333;margin:4px;padding:2px;font-size:%dpx}.c%d span{font-weight:bold}\n", i, 12+i%6, i)
	}
	sb.WriteString("</style></head><body>")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&sb, "<p class=\"c%d\">Paragraph %d with some <span>bold text</span> and a sentence to wrap.</p>", i%200, i)
	}
	sb.WriteString("</body></html>")
	src := sb.String()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		doc, err := dom.Parse(strings.NewReader(src))
		if err != nil {
			b.Fatal(err)
		}
		sheets, err := ResolveSheets(doc, "", "", false)
		if err != nil {
			b.Fatal(err)
		}
		_ = ComputeStylesOpts(doc, sheets, nil, ComputeOptions{Media: DefaultMedia()})
	}
}
