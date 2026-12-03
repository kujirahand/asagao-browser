package querycmd

// Comprehensive tests that use the query command itself as the probe:
// selector coverage, the text / HTML / line / path fields, and layout
// geometry read back through the box field. Geometry assertions are
// relative (order, containment, non-overlap) or tolerant, because exact
// positions depend on fonts and the px-to-pt scale (1px = 0.75pt).

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// q runs Run on a page given as a string and returns the parsed report.
func q(t *testing.T, page, selector string, extra ...string) (report, int) {
	t.Helper()
	return qfiles(t, map[string]string{"page.html": page}, "page.html", selector, extra...)
}

// qfiles writes files into a fresh directory and queries one of them.
func qfiles(t *testing.T, files map[string]string, main, selector string, extra ...string) (report, int) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := append([]string{selector, "-nojs"}, extra...)
	args = append(args, filepath.Join(dir, main))
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	var rep report
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("query %q: output is not JSON: %v\n%s\n%s", selector, err, out.String(), errb.String())
		}
	}
	return rep, code
}

// one returns the single match of a query that must succeed with one hit.
func one(t *testing.T, page, selector string, extra ...string) match {
	t.Helper()
	rep, code := q(t, page, selector, extra...)
	if code != exitOK || rep.Count != 1 {
		t.Fatalf("query %q: exit = %d, count = %d, want 0/1", selector, code, rep.Count)
	}
	return rep.Matches[0]
}

func mustBox(t *testing.T, m match) *box {
	t.Helper()
	if m.Box == nil {
		t.Fatalf("match %s has no box", m.Path)
	}
	return m.Box
}

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v ± %v", what, got, want, tol)
	}
}

// --- selectors -----------------------------------------------------------

const selPage = `<!DOCTYPE html>
<html lang="en-US">
<body>
<div id="a" class="x y" data-kind="alpha-beta" lang="en">
  <p class="x">one</p>
  <span data-kind="beta">two</span>
</div>
<div id="b" class="y"><p>three</p></div>
<em class="x">four</em>
</body>
</html>
`

func TestSelBasicKinds(t *testing.T) {
	for sel, want := range map[string]int{
		"*":        9, // html, head (implied), body, div#a, p, span, div#b, p, em
		"div":      2,
		"DIV":      2, // tag names are case-insensitive
		".x":       3,
		".x.y":     1,
		"#a":       1,
		"div.x":    1,
		"p.x":      1,
		"em, span": 2,
	} {
		rep, code := q(t, selPage, sel)
		if code != exitOK || rep.Count != want {
			t.Errorf("query %q: exit = %d, count = %d, want %d", sel, code, rep.Count, want)
		}
	}
}

func TestSelAttributes(t *testing.T) {
	for sel, want := range map[string]int{
		"[data-kind]":           2,
		`[data-kind="beta"]`:    1,
		`[data-kind^="alpha"]`:  1,
		`[data-kind$="beta"]`:   2,
		`[data-kind*="pha-be"]`: 1,
		`[class~="y"]`:          2,
		`[lang|="en"]`:          2, // html (en-US) and div#a (en)
		`[data-kind="BETA"]`:    0, // values are case-sensitive
	} {
		rep, _ := q(t, selPage, sel)
		if rep.Count != want {
			t.Errorf("query %q: count = %d, want %d", sel, rep.Count, want)
		}
	}
}

func TestSelCombinators(t *testing.T) {
	for sel, want := range map[string]int{
		"#a p":       1, // descendant
		"#a > p":     1, // child
		"body > p":   0,
		"div + em":   1, // em directly follows div#b
		"#a + div":   1, // adjacent sibling
		"#a ~ em":    1, // general sibling
		"div div":    0,
		"body > div": 2,
	} {
		rep, _ := q(t, selPage, sel)
		if rep.Count != want {
			t.Errorf("query %q: count = %d, want %d", sel, rep.Count, want)
		}
	}
}

func TestSelPseudoClasses(t *testing.T) {
	for sel, want := range map[string]int{
		"p:first-child":   2, // p in #a, p in #b
		"p:last-child":    1, // only #b's p; #a's last child is span
		"span:last-child": 1,
		"em:only-child":   0,
		":root":           1,
		"div:not(.x)":     1, // #b
		"div:not(#a)":     1,
		"*:not(div)":      7,
	} {
		rep, _ := q(t, selPage, sel)
		if rep.Count != want {
			t.Errorf("query %q: count = %d, want %d", sel, rep.Count, want)
		}
	}
	if m := one(t, selPage, ":root"); m.Tag != "html" {
		t.Errorf(":root matched %q, want html", m.Tag)
	}
}

func TestSelStructuralPseudoClasses(t *testing.T) {
	const page = `<main id="items">
		<p id="a"></p>text<!-- ignored --><em id="b"> </em><p id="c">text</p>
		<span id="d"><b></b></span><p id="e"><!-- also ignored --></p><i id="f">&nbsp;</i>
	</main>`
	for suffix, want := range map[string][]string{
		":nth-child(odd)":       {"a", "c", "e"},
		":nth-child(EVEN)":      {"b", "d", "f"},
		":nth-child( +3 )":      {"c"},
		":nth-child(2N + 1)":    {"a", "c", "e"},
		":nth-child(-n+3)":      {"a", "b", "c"},
		":nth-child(n - 2)":     {"a", "b", "c", "d", "e", "f"},
		":nth-child(0n+2)":      {"b"},
		":nth-child(0)":         nil,
		":nth-child(-1)":        nil,
		":nth-last-child(2n)":   {"a", "c", "e"},
		"p:nth-of-type(2)":      {"c"},
		"p:nth-last-of-type(1)": {"e"},
		"p:first-of-type":       {"a"},
		"p:last-of-type":        {"e"},
		":only-of-type":         {"b", "d", "f"},
		":not(:nth-child(odd))": {"b", "d", "f"},
		// Unlike stable Chromium, Asagao follows Selectors Level 4
		// for whitespace-only text nodes (but not for a nonbreaking space).
		":empty": {"a", "b", "e"},
	} {
		t.Run(suffix, func(t *testing.T) {
			rep, code := q(t, page, "#items > "+suffix)
			wantCode := exitOK
			if len(want) == 0 {
				wantCode = exitNoMatch
			}
			var ids []string
			for _, m := range rep.Matches {
				ids = append(ids, m.ID)
			}
			if code != wantCode || !slices.Equal(ids, want) {
				t.Errorf("exit = %d, IDs = %v; want %d, %v", code, ids, wantCode, want)
			}
		})
	}
}

func TestSelDocumentOrder(t *testing.T) {
	// Matches come back in document order, not selector order.
	rep, _ := q(t, selPage, "em, div")
	if rep.Count != 3 || rep.Matches[0].ID != "a" || rep.Matches[2].Tag != "em" {
		t.Errorf("order = %+v", rep.Matches)
	}
	for i, m := range rep.Matches {
		if m.Index != i {
			t.Errorf("match %d has index %d", i, m.Index)
		}
	}
}

func TestSelUnsupported(t *testing.T) {
	page := writePage(t)
	for _, sel := range []string{
		"div >> p", "[", "div,", ",div", "a:hover", "div::before",
		"div >", "#", ".", ":empty()", ":only-of-type()", ":nth-last-of-type",
		":nth-child(foo)", ":nth-child()", ":nth-child(2 n+1)", ":nth-child(n 1)",
		":nth-child(n+-2)", ":nth-child(n + +2)", ":nth-child(1.5n)",
		":nth-child(2 of .x)", ":nth-of-type(n+)", ":nth-last-child(--n)",
	} {
		var out, errb bytes.Buffer
		if code := Run([]string{sel, page}, &out, &errb); code != exitUsage {
			t.Errorf("Run(%q) exit = %d, want %d", sel, code, exitUsage)
		}
	}
}

func TestSelDuplicateIDs(t *testing.T) {
	// querySelectorAll semantics: every element with the id matches.
	rep, code := q(t, `<html><body><p id="d">1</p><p id="d">2</p></body></html>`, "#d")
	if code != exitOK || rep.Count != 2 {
		t.Errorf("exit = %d, count = %d, want 0/2", code, rep.Count)
	}
}

func TestSelHeadElements(t *testing.T) {
	page := "<html><head><title>My Title</title><meta name=\"a\" content=\"b\"></head><body><p>x</p></body></html>"
	if m := one(t, page, "title"); m.Text != "My Title" {
		t.Errorf("title text = %q", m.Text)
	}
	if m := one(t, page, "meta"); m.Attributes["content"] != "b" {
		t.Errorf("meta = %+v", m)
	}
	// Style and script elements are not part of the node tree (their
	// contents live in the document's sheet / script lists).
	rep, _ := q(t, page+"<style>p{color:red}</style>", "style")
	if rep.Count != 0 {
		t.Errorf("style count = %d, want 0", rep.Count)
	}
}

// --- text, html, attributes, lines, paths --------------------------------

func TestTextExtraction(t *testing.T) {
	page := `<html><body>
<div id="t">  Hello
   <b> brave </b> <i>new</i>
   world  </div>
<p id="e">Fish &amp; Chips &lt;3 &#65;</p>
<p id="j">日本語のテキストです</p>
</body></html>`
	if m := one(t, page, "#t"); m.Text != "Hello brave new world" {
		t.Errorf("text = %q", m.Text)
	}
	if m := one(t, page, "#e"); m.Text != "Fish & Chips <3 A" {
		t.Errorf("entity text = %q", m.Text)
	}
	m := one(t, page, "#j")
	if m.Text != "日本語のテキストです" {
		t.Errorf("japanese text = %q", m.Text)
	}
	if b := mustBox(t, m); b.Width <= 0 {
		t.Errorf("japanese box = %+v", b)
	}
}

func TestTextAndHTMLTruncation(t *testing.T) {
	long := strings.Repeat("abcdefghij", 80) // 800 chars of text
	page := `<html><body><p id="t">` + long + `</p></body></html>`
	m := one(t, page, "#t")
	if got := len([]rune(m.Text)); got != maxText+1 { // 500 + ellipsis
		t.Errorf("text runes = %d, want %d", got, maxText+1)
	}
	big := `<html><body><div id="t">` + strings.Repeat(`<span data-x="0123456789">y</span>`, 200) + `</div></body></html>`
	m = one(t, big, "#t")
	if !m.HTMLTruncated {
		t.Errorf("htmlTruncated = false for a huge element")
	}
	if got := len([]rune(m.HTML)); got != maxHTML+1 {
		t.Errorf("html runes = %d, want %d", got, maxHTML+1)
	}
}

func TestAttributesAndHTML(t *testing.T) {
	page := `<html><body><input id="i" type="checkbox" checked disabled data-x="1" class="c1 c2"></body></html>`
	m := one(t, page, "#i")
	for k, want := range map[string]string{
		"type": "checkbox", "data-x": "1", "class": "c1 c2",
	} {
		if m.Attributes[k] != want {
			t.Errorf("attr %s = %q, want %q", k, m.Attributes[k], want)
		}
	}
	if _, ok := m.Attributes["checked"]; !ok {
		t.Errorf("boolean attribute checked missing: %v", m.Attributes)
	}
	if !strings.Contains(m.HTML, `type="checkbox"`) {
		t.Errorf("html = %q", m.HTML)
	}
}

func TestLineNumbers(t *testing.T) {
	page := "<!DOCTYPE html>\n<html>\n<body>\n<p id=\"a\">1</p>\n\n<p\n  id=\"b\">2</p>\n<div><p id=\"c\">3</p></div>\n</body>\n</html>\n"
	if m := one(t, page, "#a"); m.Line != 4 {
		t.Errorf("#a line = %d, want 4", m.Line)
	}
	if m := one(t, page, "#b"); m.Line != 6 { // the line the tag starts on
		t.Errorf("#b line = %d, want 6", m.Line)
	}
	if m := one(t, page, "#c"); m.Line != 8 {
		t.Errorf("#c line = %d, want 8", m.Line)
	}
}

func TestPaths(t *testing.T) {
	page := `<html><body>
<div><p>a</p><p>b</p><span>c</span><p>d</p></div>
<div><p>e</p></div>
</body></html>`
	rep, _ := q(t, page, "p")
	want := []string{
		"/html/body/div[1]/p[1]", "/html/body/div[1]/p[2]",
		"/html/body/div[1]/p[3]", "/html/body/div[2]/p[1]",
	}
	if rep.Count != len(want) {
		t.Fatalf("count = %d", rep.Count)
	}
	for i, w := range want {
		if rep.Matches[i].Path != w {
			t.Errorf("match %d path = %q, want %q", i, rep.Matches[i].Path, w)
		}
	}
}

func TestMalformedAndEmpty(t *testing.T) {
	// Unclosed tags and stray text must not break the query.
	rep, code := q(t, `<html><body><div id="x"><p>unclosed`, "#x")
	if code != exitOK || rep.Count != 1 || rep.Matches[0].Text != "unclosed" {
		t.Errorf("malformed: exit = %d, rep = %+v", code, rep)
	}
	// An empty body still has a body element.
	m := one(t, `<html><body></body></html>`, "body")
	if m.Text != "" {
		t.Errorf("empty body text = %q", m.Text)
	}
	// Nothing matches: exit 1 and an empty matches array.
	rep, code = q(t, `<html><body></body></html>`, ".nothing")
	if code != exitNoMatch || rep.Count != 0 || rep.Matches == nil {
		t.Errorf("empty page: exit = %d, rep = %+v", code, rep)
	}
}

func TestManyElements(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<html><body>")
	for i := 0; i < 200; i++ {
		sb.WriteString(`<p class="row">row</p>`)
	}
	sb.WriteString("</body></html>")
	rep, code := q(t, sb.String(), ".row")
	if code != exitOK || rep.Count != 200 {
		t.Fatalf("exit = %d, count = %d", code, rep.Count)
	}
	prevY := -1.0
	for i, m := range rep.Matches {
		b := mustBox(t, m)
		if b.Y < prevY {
			t.Fatalf("match %d y = %v goes backwards (prev %v)", i, b.Y, prevY)
		}
		prevY = b.Y
	}
}

func TestDeepNesting(t *testing.T) {
	page := strings.Repeat("<div>", 50) + `<p id="deep">bottom</p>` + strings.Repeat("</div>", 50)
	page = "<html><body>" + page + "</body></html>"
	m := one(t, page, "#deep")
	if !strings.HasSuffix(m.Path, "/p[1]") || strings.Count(m.Path, "/div") != 50 {
		t.Errorf("path = %q", m.Path)
	}
	if b := mustBox(t, m); b.Width <= 0 {
		t.Errorf("deep box = %+v", b)
	}
}

// --- layout geometry -------------------------------------------------------

func TestBoxStacking(t *testing.T) {
	page := `<html><body>
<div class="row" style="background:#111">r1</div>
<div class="row" style="background:#222">r2</div>
<div class="row" style="background:#333">r3</div>
</body></html>`
	rep, _ := q(t, page, ".row")
	if rep.Count != 3 {
		t.Fatalf("count = %d", rep.Count)
	}
	b0 := mustBox(t, rep.Matches[0])
	b1 := mustBox(t, rep.Matches[1])
	b2 := mustBox(t, rep.Matches[2])
	if !(b0.Y < b1.Y && b1.Y < b2.Y) {
		t.Errorf("rows not stacked: %v %v %v", b0.Y, b1.Y, b2.Y)
	}
	if b0.Y+b0.Height > b1.Y+0.01 || b1.Y+b1.Height > b2.Y+0.01 {
		t.Errorf("rows overlap: %+v %+v %+v", b0, b1, b2)
	}
	near(t, "row x", b1.X, b0.X, 0.01)
	near(t, "row width", b1.Width, b0.Width, 0.01)
}

func TestBoxMarginsAndPadding(t *testing.T) {
	page := `<html><body>
<div id="plain" style="background:#111">a</div>
<div id="shifted" style="background:#222;margin-left:40px;margin-top:20px">b</div>
<div id="padded" style="background:#333;padding:20px">c</div>
</body></html>`
	plain := mustBox(t, one(t, page, "#plain"))
	shifted := mustBox(t, one(t, page, "#shifted"))
	near(t, "margin-left shift", shifted.X-plain.X, 40*0.75, 1)
	if gap := shifted.Y - (plain.Y + plain.Height); gap < 20*0.75-1 {
		t.Errorf("margin-top gap = %v, want about %v", gap, 20*0.75)
	}
	padded := mustBox(t, one(t, page, "#padded"))
	plainH := mustBox(t, one(t, page, "#plain")).Height
	if padded.Height < plainH+2*20*0.75-1 {
		t.Errorf("padded height = %v, plain = %v; padding not reflected", padded.Height, plainH)
	}
}

func TestBoxExplicitSize(t *testing.T) {
	// width applies to blocks; height on a regular block is a documented
	// limitation (docs/unsupported.md) and is ignored there, but it does
	// apply to images (TestBoxImage) and as a minimum row height on
	// table cells.
	page := `<html><body><div id="s" style="width:200px;background:#f00">x</div>
<table><tr><td id="c" style="height:60px;background:#00f">y</td></tr></table></body></html>`
	b := mustBox(t, one(t, page, "#s"))
	near(t, "block width", b.Width, 200*0.75, 1)
	c := mustBox(t, one(t, page, "#c"))
	if c.Height < 60*0.75-1 {
		t.Errorf("cell height = %v, want at least about %v", c.Height, 60*0.75)
	}
}

func TestBoxPercentWidth(t *testing.T) {
	page := `<html><body><div style="width:400px;background:#eee"><div id="half" style="width:50%;background:#f00">x</div></div></body></html>`
	b := mustBox(t, one(t, page, "#half"))
	near(t, "50% width", b.Width, 200*0.75, 2)
}

func TestBoxFlexRowAndColumn(t *testing.T) {
	page := `<html><body>
<div style="display:flex" id="row">
  <div class="cell" style="background:#111">c1</div>
  <div class="cell" style="background:#222">c2</div>
  <div class="cell" style="background:#333">c3</div>
</div>
<div style="display:flex;flex-direction:column" id="col">
  <div class="vcell" style="background:#111">v1</div>
  <div class="vcell" style="background:#222">v2</div>
</div>
</body></html>`
	rep, _ := q(t, page, "#row .cell")
	if rep.Count != 3 {
		t.Fatalf("row cells = %d", rep.Count)
	}
	c0 := mustBox(t, rep.Matches[0])
	c1 := mustBox(t, rep.Matches[1])
	c2 := mustBox(t, rep.Matches[2])
	if !(c0.X < c1.X && c1.X < c2.X) {
		t.Errorf("flex row not left-to-right: %v %v %v", c0.X, c1.X, c2.X)
	}
	near(t, "flex row y", c1.Y, c0.Y, 0.5)
	rep, _ = q(t, page, "#col .vcell")
	v0 := mustBox(t, rep.Matches[0])
	v1 := mustBox(t, rep.Matches[1])
	if !(v0.Y < v1.Y) {
		t.Errorf("flex column not top-to-bottom: %v %v", v0.Y, v1.Y)
	}
	near(t, "flex column x", v1.X, v0.X, 0.5)
}

func TestBoxTable(t *testing.T) {
	page := `<html><body><table>
<tr><td id="c11">a</td><td id="c12">bb</td></tr>
<tr><td id="c21">c</td><td id="c22">dd</td></tr>
</table></body></html>`
	c11 := mustBox(t, one(t, page, "#c11"))
	c12 := mustBox(t, one(t, page, "#c12"))
	c21 := mustBox(t, one(t, page, "#c21"))
	if !(c12.X > c11.X) {
		t.Errorf("second column not to the right: %v vs %v", c11.X, c12.X)
	}
	near(t, "row y", c12.Y, c11.Y, 0.5)
	if !(c21.Y > c11.Y) {
		t.Errorf("second row not below: %v vs %v", c11.Y, c21.Y)
	}
	near(t, "column x", c21.X, c11.X, 0.5)
}

func TestBoxImage(t *testing.T) {
	// A 8x8 PNG as a data URI, displayed at 120x60 CSS px via attributes.
	page := `<html><body><img id="im" width="120" height="60" src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAgAAAAIAQMAAAD+wSzIAAAABlBMVEX///+/v7+jQ3Y5AAAADklEQVQI12P4AIX8EAgALgAD/aNpbtEAAAAASUVORK5CYII="></body></html>`
	b := mustBox(t, one(t, page, "#im"))
	near(t, "img width", b.Width, 120*0.75, 1)
	near(t, "img height", b.Height, 60*0.75, 1)
}

func TestBoxDisplayNone(t *testing.T) {
	withHidden := `<html><body>
<div id="gone" style="display:none;background:#f00">hidden</div>
<div id="after1" style="background:#111">a</div>
</body></html>`
	without := `<html><body>
<div id="after2" style="background:#111">a</div>
</body></html>`
	gone := one(t, withHidden, "#gone")
	if gone.Box != nil {
		t.Errorf("display:none box = %+v, want nil", gone.Box)
	}
	a1 := mustBox(t, one(t, withHidden, "#after1"))
	a2 := mustBox(t, one(t, without, "#after2"))
	near(t, "hidden element takes no space", a1.Y, a2.Y, 0.01)
}

func TestBoxInlineAndFloat(t *testing.T) {
	page := `<html><body>
<p id="p">lead <span id="s1">one</span> <span id="s2">two</span></p>
<div id="fl" style="float:right;width:80px;background:#ff0">F</div>
<div id="nf" style="background:#111">normal</div>
</body></html>`
	p := mustBox(t, one(t, page, "#p"))
	s1 := mustBox(t, one(t, page, "#s1"))
	s2 := mustBox(t, one(t, page, "#s2"))
	if s1.X < p.X || s1.Y < p.Y-0.5 || s1.Y > p.Y+p.Height+0.5 {
		t.Errorf("span not inside paragraph line: p=%+v s1=%+v", p, s1)
	}
	if !(s2.X > s1.X) {
		t.Errorf("second span not after first: %v vs %v", s1.X, s2.X)
	}
	fl := mustBox(t, one(t, page, "#fl"))
	nf := mustBox(t, one(t, page, "#nf"))
	if fl.X <= nf.X {
		t.Errorf("float:right not on the right: fl=%+v nf=%+v", fl, nf)
	}
	near(t, "float width", fl.Width, 80*0.75, 1)
}

func TestBoxStyledByCSS(t *testing.T) {
	page := `<html><head><style>
.w { width: 160px; background: #f00; }
</style></head><body><div class="w" id="t">x</div></body></html>`
	b := mustBox(t, one(t, page, "#t"))
	near(t, "style-element width", b.Width, 160*0.75, 1)

	files := map[string]string{
		"page.html": `<html><head><link rel="stylesheet" href="s.css"></head><body><div class="w" id="t">x</div></body></html>`,
		"s.css":     `.w { width: 240px; background: #f00; }`,
	}
	rep, code := qfiles(t, files, "page.html", "#t")
	if code != exitOK || rep.Count != 1 {
		t.Fatalf("linked css: exit = %d, count = %d", code, rep.Count)
	}
	near(t, "linked css width", mustBox(t, rep.Matches[0]).Width, 240*0.75, 1)
}

func TestBoxMediaQuery(t *testing.T) {
	page := `<html><head><style>
.m { width: 100px; background: #f00; }
@media screen { .m { width: 180px; } }
@media print { .m { width: 20px; } }
</style></head><body><div class="m" id="t">x</div></body></html>`
	b := mustBox(t, one(t, page, "#t"))
	near(t, "screen media width", b.Width, 180*0.75, 1)
}

// TestBoxEmptySizedElement documents a known engine bug (Issue #155):
// an empty element draws no background item at all (its height collapses
// to zero: height on blocks is ignored, which is documented, but the
// background of an empty, padded or sized element should still paint),
// so the query reports no box for it.
func TestBoxEmptySizedElement(t *testing.T) {
	t.Skip("known bug: Issue #155 (empty elements get no height / background)")
	page := `<html><body><div id="e" style="width:200px;height:50px;background:#f00"></div></body></html>`
	b := mustBox(t, one(t, page, "#e"))
	near(t, "width", b.Width, 200*0.75, 1)
	near(t, "height", b.Height, 50*0.75, 1)
}

// TestBoxAbsolutePosition documents the current state: position:absolute
// is not applied, the element is laid out in flow (but keeps its size).
func TestBoxAbsolutePosition(t *testing.T) {
	page := `<html><body><p>before</p><div id="abs" style="position:absolute;left:300px;top:200px;width:40px;background:#00f">A</div></body></html>`
	b := mustBox(t, one(t, page, "#abs"))
	if b.X > 100 { // would be 300px*0.75=225 if absolute positioning worked
		t.Errorf("absolute positioning unexpectedly applied: %+v", b)
	}
	near(t, "in-flow width", b.Width, 40*0.75, 1)
}

// --- forms and structure ---------------------------------------------------

func TestFormControls(t *testing.T) {
	page := `<html><body><form>
<input id="txt" type="text" value="hello">
<input id="chk" type="checkbox" checked>
<select id="sel"><option>one</option><option>two</option></select>
<textarea id="ta">body text</textarea>
<button id="btn">Press</button>
<input id="hid" type="hidden" value="v">
</form></body></html>`
	if m := one(t, page, "#txt"); m.Attributes["value"] != "hello" || m.Box == nil {
		t.Errorf("text input = %+v", m)
	}
	if m := one(t, page, "#chk"); m.Box == nil {
		t.Errorf("checkbox has no box")
	}
	if m := one(t, page, "#sel"); m.Text != "one two" || m.Box == nil {
		t.Errorf("select = %+v", m)
	}
	if m := one(t, page, "#ta"); m.Text != "body text" || m.Box == nil {
		t.Errorf("textarea = %+v", m)
	}
	if m := one(t, page, "#btn"); m.Text != "Press" || m.Box == nil {
		t.Errorf("button = %+v", m)
	}
	if m := one(t, page, "#hid"); m.Box != nil {
		t.Errorf("hidden input box = %+v, want nil", m.Box)
	}
	rep, _ := q(t, page, "form input")
	if rep.Count != 3 {
		t.Errorf("form inputs = %d, want 3", rep.Count)
	}
}

func TestListsAndDetails(t *testing.T) {
	page := `<html><body>
<ul id="list"><li>one</li><li>two</li><li>three</li></ul>
<details id="det"><summary>Head</summary><p>Body text</p></details>
</body></html>`
	rep, _ := q(t, page, "#list li")
	if rep.Count != 3 {
		t.Fatalf("li count = %d", rep.Count)
	}
	l0 := mustBox(t, rep.Matches[0])
	l1 := mustBox(t, rep.Matches[1])
	if !(l1.Y > l0.Y) {
		t.Errorf("list items not stacked: %v %v", l0.Y, l1.Y)
	}
	if m := one(t, page, "#det summary"); m.Text != "Head" {
		t.Errorf("summary = %q", m.Text)
	}
	if m := one(t, page, "#det"); !strings.Contains(m.Text, "Body text") {
		t.Errorf("details text = %q", m.Text)
	}
}

// --- loading over HTTP -----------------------------------------------------

func TestQueryOverHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><p id="srv">from server</p></body></html>`))
	}))
	defer srv.Close()
	var out, errb bytes.Buffer
	code := Run([]string{"#srv", srv.URL + "/page.html"}, &out, &errb)
	if code != exitOK {
		t.Fatalf("exit = %d (%s)", code, errb.String())
	}
	var rep report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Count != 1 || rep.Matches[0].Text != "from server" {
		t.Errorf("rep = %+v", rep)
	}
}

func TestQueryHTTP404(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	var out, errb bytes.Buffer
	if code := Run([]string{"#x", srv.URL}, &out, &errb); code == exitOK {
		t.Errorf("404 page queried successfully: %s", out.String())
	}
}

// A fieldset's legend sits on the top border, above the fieldset's
// body content (Issue #110).
func TestBoxFieldsetLegend(t *testing.T) {
	page := `<fieldset><legend>Title</legend><p>Body</p></fieldset>`
	leg := mustBox(t, one(t, page, "legend"))
	bod := mustBox(t, one(t, page, "fieldset p"))
	if !(leg.Y < bod.Y) {
		t.Errorf("legend y=%v, body y=%v: legend must sit above the body", leg.Y, bod.Y)
	}
	// The legend overlaps the border, so the body starts within about
	// one legend height of the legend, not a full in-flow line lower.
	if bod.Y-leg.Y > leg.Height+30 {
		t.Errorf("body starts %v below the legend (legend h=%v): legend took a full in-flow line", bod.Y-leg.Y, leg.Height)
	}
}
