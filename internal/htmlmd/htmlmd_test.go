package htmlmd

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/mdhtml"
)

func convert(t *testing.T, html string, opt Options) string {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader("<html><body>" + html + "</body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	return Convert(doc, opt)
}

func TestConvert(t *testing.T) {
	resolve := func(ref string) string {
		if strings.HasPrefix(ref, "http") {
			return ref
		}
		return "https://example.com/dir/" + ref
	}
	for _, tc := range []struct {
		name string
		html string
		opt  Options
		want string
	}{
		{"heading and paragraph", `<h1>Title</h1><p>Hello <strong>bold</strong> and <em>em</em> and <del>gone</del>.</p>`, Options{},
			"# Title\n\nHello **bold** and *em* and ~~gone~~.\n"},
		{"whitespace collapse", "<p>a\n   b\t c</p>", Options{}, "a b c\n"},
		{"link resolved", `<p><a href="next.html">next</a></p>`, Options{Resolve: resolve},
			"[next](https://example.com/dir/next.html)\n"},
		{"link title and fragment", `<p><a href="#sec" title="Jump">go</a></p>`, Options{},
			"[go](#sec \"Jump\")\n"},
		{"link javascript", `<p><a href="javascript:void(0)">click</a></p>`, Options{}, "click\n"},
		{"link empty text", `<p><a href="https://example.com/"></a></p>`, Options{},
			"<https://example.com/>\n"},
		{"image", `<p><img src="a.png" alt="A pic"></p>`, Options{Resolve: resolve},
			"![A pic](https://example.com/dir/a.png)\n"},
		{"image data uri degrades to alt", `<p><img src="data:image/png;base64,xx" alt="alt text"></p>`, Options{},
			"alt text\n"},
		{"image lazy", `<p><img data-asagao-lazy-src="lazy.png" src="ph.png" alt="z"></p>`, Options{Resolve: resolve},
			"![z](https://example.com/dir/lazy.png)\n"},
		{"linked image", `<p><a href="big.png"><img src="small.png" alt="s"></a></p>`, Options{Resolve: resolve},
			"[![s](https://example.com/dir/small.png)](https://example.com/dir/big.png)\n"},
		{"unordered list", `<ul><li>one</li><li>two</li></ul>`, Options{}, "- one\n- two\n"},
		{"nested list", `<ul><li>a<ul><li>a1</li><li>a2</li></ul></li><li>b</li></ul>`, Options{},
			"- a\n  - a1\n  - a2\n- b\n"},
		{"ordered list start", `<ol start="3"><li>x</li><li>y</li></ol>`, Options{}, "3. x\n4. y\n"},
		{"task list", `<ul><li><input type="checkbox" checked>done</li><li><input type="checkbox">todo</li></ul>`, Options{},
			"- [x] done\n- [ ] todo\n"},
		{"blockquote nested", `<blockquote><p>outer</p><blockquote><p>inner</p></blockquote></blockquote>`, Options{},
			"> outer\n>\n> > inner\n"},
		{"pre with lang", "<pre><code class=\"language-go\">fmt.Println(1)\n</code></pre>", Options{},
			"```go\nfmt.Println(1)\n```\n"},
		{"pre keeps spaces", "<pre>a  b\n  c</pre>", Options{}, "```\na  b\n  c\n```\n"},
		{"pre with backticks", "<pre>code\n```\nmore</pre>", Options{}, "````\ncode\n```\nmore\n````\n"},
		{"inline code backtick", "<p>use <code>a`b</code> here</p>", Options{}, "use ``a`b`` here\n"},
		{"table thead", `<table><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr></tbody></table>`, Options{},
			"| A | B |\n| --- | --- |\n| 1 | 2 |\n"},
		{"table first row header", `<table><tr><td>A</td><td>B</td></tr><tr><td>1</td><td>x|y</td></tr></table>`, Options{},
			"| A | B |\n| --- | --- |\n| 1 | x\\|y |\n"},
		{"table colspan", `<table><tr><th colspan="2">H</th></tr><tr><td>1</td><td>2</td></tr></table>`, Options{},
			"| H |  |\n| --- | --- |\n| 1 | 2 |\n"},
		{"definition list", `<dl><dt>term</dt><dd>definition</dd></dl>`, Options{},
			"**term**\n\ndefinition\n"},
		{"excluded elements", `<p>keep</p><script>var x=1;</script><p hidden>drop</p><dialog><p>closed</p></dialog><template><p>t</p></template>`, Options{},
			"keep\n"},
		{"noscript scripting on", `<noscript><p>no js</p></noscript><p>body</p>`, Options{ScriptingEnabled: true},
			"body\n"},
		{"noscript scripting off", `<noscript><p>no js</p></noscript>`, Options{ScriptingEnabled: false},
			"no js\n"},
		{"escapes", `<p>1 * 2 and [x] and a_b</p>`, Options{}, "1 \\* 2 and \\[x\\] and a\\_b\n"},
		{"line start escapes", `<p># not a heading</p><p>1. not a list</p>`, Options{},
			"\\# not a heading\n\n1\\. not a list\n"},
		{"line start quote escape", `<p>> quoted</p>`, Options{}, "\\> quoted\n"},
		{"hr and br", `<p>line1<br>line2</p><hr><p>after</p>`, Options{},
			"line1\\\nline2\n\n---\n\nafter\n"},
		{"empty blocks dropped", `<p></p><div>  </div><p>real</p>`, Options{}, "real\n"},
		{"nav kept", `<nav><a href="/a">A</a></nav><main><p>content</p></main>`, Options{},
			"[A](/a)\n\ncontent\n"},
		{"nbsp not collapsed", `<p>a&nbsp;&nbsp;b</p>`, Options{}, "a  b\n"},
		{"pre hidden child dropped", `<pre><span hidden>secret</span>shown</pre>`, Options{}, "```\nshown\n```\n"},
		{"hidden checkbox is not a task", `<ul><li><input type="checkbox" hidden checked>text</li></ul>`, Options{}, "- text\n"},
		{"ordered task list", `<ol start="3"><li><input type="checkbox" checked>x</li><li>y</li></ol>`, Options{}, "3. [x] x\n4. y\n"},
		{"cell br inside emphasis", `<table><tr><th>H</th></tr><tr><td><b>a<br>b</b></td></tr></table>`, Options{},
			"| H |\n| --- |\n| **a b** |\n"},
		{"hidden row dropped", `<table><tr><th>H</th></tr><tr hidden><td>secret</td></tr><tr><td>shown</td></tr></table>`, Options{},
			"| H |\n| --- |\n| shown |\n"},
		{"table caption", `<table><caption>My table</caption><tr><th>H</th></tr><tr><td>1</td></tr></table>`, Options{},
			"My table\n\n| H |\n| --- |\n| 1 |\n"},
		{"pre br", "<pre>a<br>b</pre>", Options{}, "```\na\nb\n```\n"},
		{"trailing br dropped", `<p>a<br></p>`, Options{}, "a\n"},
		{"leading br dropped", `<p><br>a</p>`, Options{}, "a\n"},
		{"pua markers in text", "<p>x\ue001y\ue002z</p>", Options{}, "xyz\n"},
		{"wrap keeps spaces outside", `<p><b>x </b>y</p>`, Options{}, "**x** y\n"},
		{"empty link relative", `<p><a href="next.html"></a></p>`, Options{}, "[](next.html)\n"},
		{"javascript with tab", "<p><a href=\"java\tscript:alert(1)\">x</a></p>", Options{}, "x\n"},
		{"li two paragraphs", `<ul><li><p>a</p><p>b</p></li></ul>`, Options{}, "- a\n\n  b\n"},
		{"datalist dropped", `<p>a</p><datalist><option value="x">X</option></datalist>`, Options{}, "a\n"},
		{"strikethrough chars in text", `<p>a ~~ b</p>`, Options{}, "a \\~\\~ b\n"},
		{"entity amp", `<p>fish &amp; chips &amp;amp; sauce</p>`, Options{},
			"fish & chips &amp;amp; sauce\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := convert(t, tc.html, tc.opt); got != tc.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}
}

func TestConvertEmpty(t *testing.T) {
	if got := convert(t, ``, Options{}); got != "" {
		t.Errorf("empty body = %q, want empty", got)
	}
	if got := Convert(nil, Options{}); got != "" {
		t.Errorf("nil doc = %q, want empty", got)
	}
}

// TestRoundTrip checks that Markdown -> HTML (mdhtml) -> Markdown
// (htmlmd) keeps the structure of headings, lists and tables.
func TestRoundTrip(t *testing.T) {
	src := "# 見出し\n\n段落の**太字**です。\n\n- 項目1\n- 項目2\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	htmlDoc, err := mdhtml.Document([]byte(src), "", "")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := dom.Parse(strings.NewReader(string(htmlDoc)))
	if err != nil {
		t.Fatal(err)
	}
	got := Convert(doc, Options{})
	for _, want := range []string{"# 見出し", "**太字**", "- 項目1", "- 項目2", "| A | B |", "| 1 | 2 |"} {
		if !strings.Contains(got, want) {
			t.Errorf("round trip output lacks %q:\n%s", want, got)
		}
	}
}

func TestConvertBodyHidden(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><body hidden><p>x</p></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if got := Convert(doc, Options{}); got != "" {
		t.Errorf("hidden body = %q, want empty", got)
	}
}

func TestConvertColspanClamp(t *testing.T) {
	got := convert(t, `<table><tr><th colspan="2000000000">H</th></tr></table>`, Options{})
	// The header row is clamped to the HTML limit of 1000 columns.
	if n := strings.Count(strings.SplitN(got, "\n", 2)[0], "|"); n != 1001 {
		t.Errorf("header cell borders = %d, want 1001 (1000 cells)", n)
	}
}

func TestConvertIconLinkAndButton(t *testing.T) {
	for _, tc := range []struct{ html, want string }{
		{`<p><a href="#a" aria-label="Permalink: A"><svg></svg></a></p>`, "[Permalink: A](#a)\n"},
		{`<p><a href="#a" title="Jump"><svg></svg></a></p>`, "[Jump](#a)\n"},
		{`<ul><li><button>Products<svg></svg></button><ul><li>Platform</li></ul></li></ul>`, "- Products\n  - Platform\n"},
		{`<p><button>one</button><button>two</button></p>`, "one two\n"},
	} {
		if got := convert(t, tc.html, Options{}); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.html, got, tc.want)
		}
	}
}

func TestConvertCSSHidden(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<html><head><style>.a{display:none}.b{visibility:hidden}.c{visibility:visible}</style></head><body>` +
		`<p>keep <img class="a" src="dark.png"><img class="b" src="x.png"></p><div class="a">gone</div>` +
		`<div class="b">gone<span class="c">shown</span></div><ul><li class="b">gone</li></ul><hr class="b"></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	got := Convert(doc, Options{Styles: css.ComputeStyles(doc, doc.StylesheetText)})
	if want := "keep\n\nshown\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestConvertEmptyListItems(t *testing.T) {
	for _, tc := range []struct{ html, want string }{
		{`<ul><li aria-hidden="true" role="presentation"></li><li>a</li><li> </li></ul>`, "- a\n"},
		{`<ul><li></li></ul>`, ""},
		// Kept: the number of an ordered item and the state of a task item.
		{`<ol><li>a</li><li></li><li>c</li></ol>`, "1. a\n2.\n3. c\n"},
		{`<ul><li><input type="checkbox"></li></ul>`, "- [ ]\n"},
	} {
		if got := convert(t, tc.html, Options{}); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.html, got, tc.want)
		}
	}
}
