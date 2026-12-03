package css

import (
	"math"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func find(n *dom.Node, tag string) *dom.Node {
	if n.Tag == tag {
		return n
	}
	for _, c := range n.Children {
		if r := find(c, tag); r != nil {
			return r
		}
	}
	return nil
}

func findAll(n *dom.Node, tag string) []*dom.Node {
	var out []*dom.Node
	if n.Tag == tag {
		out = append(out, n)
	}
	for _, c := range n.Children {
		out = append(out, findAll(c, tag)...)
	}
	return out
}

func compute(t *testing.T, src string) (*dom.Document, *Computed) {
	t.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc, ComputeStyles(doc, doc.StylesheetText)
}

func TestResolve(t *testing.T) {
	tests := []struct {
		in   string
		want float64
	}{
		{"16px", 12}, {"2em", 24}, {"50%", 100}, {"25.4mm", 72}, {"2.54cm", 72},
		{"1in", 72}, {"3pt", 3}, {"1rem", 12}, {"0", 0},
	}
	for _, tt := range tests {
		l, ok := ParseLength(tt.in)
		if !ok {
			t.Fatalf("ParseLength(%q) failed", tt.in)
		}
		if got := l.Resolve(12, 12, 200); !near(got, tt.want) {
			t.Errorf("Resolve(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
	for _, bad := range []string{"2.em", "auto", "px", ""} {
		if _, ok := ParseLength(bad); ok {
			t.Errorf("ParseLength(%q) should fail", bad)
		}
	}
}

func TestParseColor(t *testing.T) {
	tests := []struct {
		in         string
		r, g, b, a float64
	}{
		{"navy", 0, 0, 128.0 / 255, 1}, {"#fff", 1, 1, 1, 1}, {"#000080", 0, 0, 128.0 / 255, 1},
		{"rgb(255, 0, 0)", 1, 0, 0, 1}, {"White", 1, 1, 1, 1},
		{"#ff000080", 1, 0, 0, 128.0 / 255}, {"#f008", 1, 0, 0, 0x88 / 255.0},
		{"#f00f", 1, 0, 0, 1}, {"#00ff00ff", 0, 1, 0, 1}, {"#00000000", 0, 0, 0, 0},
		{"rgba(255, 0, 0, 0.5)", 1, 0, 0, 0.5}, {"rgb(255, 0, 0, 0.5)", 1, 0, 0, 0.5},
		{"rgb(255 0 0 / 0.5)", 1, 0, 0, 0.5}, {"rgb(255 0 0/0.5)", 1, 0, 0, 0.5},
		{"rgb(100%, 0%, 0%, 50%)", 1, 0, 0, 0.5}, {"rgba(255 0 0 / 40%)", 1, 0, 0, 0.4},
		{"rgb(300, -10, 0, 2)", 1, 0, 0, 1}, {"rgba(255, 0, 0, 0)", 1, 0, 0, 0},
		{"rgba(0, 0, 255, .25)", 0, 0, 1, 0.25},
	}
	for _, tt := range tests {
		c, ok := ParseColor(tt.in)
		if !ok || !c.HasAlpha || c.Alpha() != c.A ||
			!near(c.R, tt.r) || !near(c.G, tt.g) || !near(c.B, tt.b) || !near(c.A, tt.a) {
			t.Errorf("ParseColor(%q) = %+v, %v", tt.in, c, ok)
		}
	}
	for _, bad := range []string{"nonsense", "#ff0000gg", "#12345", "#12", "#", "#ff0000f", "rgb(1, 2)", "rgba(255, 0, 0, nope)", "rgb(255, 0, 0, 0.5, 1)"} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) should fail", bad)
		}
	}
}

func TestZeroColorIsOpaque(t *testing.T) {
	c := Color{}
	if c.HasAlpha || c.Alpha() != 1 {
		t.Fatalf("zero Color = %+v, alpha %v; want opaque black", c, c.Alpha())
	}
}

func TestColorAlphaInProperties(t *testing.T) {
	doc, cs := compute(t, `<div style="color:#ff000080; background-color: rgba(255, 0, 0, 0.5); border: 2px solid rgb(0 0 255 / 25%)">x</div>`)
	st := cs.Style(find(doc.Body, "div"))
	if !near(st.Color.A, 128.0/255) || st.Color.Alpha() == 1 {
		t.Errorf("color = %+v", st.Color)
	}
	if st.BackgroundColor == nil || !near(st.BackgroundColor.A, 0.5) {
		t.Errorf("background = %+v", st.BackgroundColor)
	}
	if !near(st.BorderColor[Top].A, 0.25) || st.BorderColor[Right] != st.BorderColor[Top] {
		t.Errorf("border color = %+v", st.BorderColor)
	}
	plain, cs2 := compute(t, `<p>t</p>`)
	init := cs2.Style(find(plain.Body, "p")).Color
	if init.HasAlpha || init.Alpha() != 1 {
		t.Errorf("initial color = %+v", init)
	}
}

func TestCascade(t *testing.T) {
	doc, cs := compute(t, `<style>
p { color: red }
.a { color: blue }
div p { color: green }
p.a { color: navy }
* { margin: 0 }
.x { text-align: center }
</style>
<body><div><p class="a">t</p><p style="color: white">u</p><p>v</p></div></body>`)
	var ps []*dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "p" {
			ps = append(ps, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	navy, _ := ParseColor("navy")
	white, _ := ParseColor("white")
	green, _ := ParseColor("green")
	if got := cs.Style(ps[0]).Color; got != navy {
		t.Errorf("p.a color = %v, want navy (class+element beats descendant)", got)
	}
	if got := cs.Style(ps[1]).Color; got != white {
		t.Errorf("inline style color = %v, want white", got)
	}
	if got := cs.Style(ps[2]).Color; got != green {
		t.Errorf("div p color = %v, want green (later rule wins on tie)", got)
	}
	// Author "* { margin: 0 }" overrides the UA "p { margin: 1em 0 }".
	if m := cs.Style(ps[0]).Margin[Top]; m.Value != 0 {
		t.Errorf("margin-top = %v, want 0", m)
	}
}

func TestInheritanceAndShorthand(t *testing.T) {
	doc, cs := compute(t, `<style>
body { font-size: 2em; text-align: center; padding: 1px 2px 3px }
div { border: 1px solid navy; border-bottom: 2px solid red; padding: 4px }
</style><body><div><span>x</span></div></body>`)
	body := cs.Style(doc.Body)
	if !near(body.FontSize.Value, 24) {
		t.Errorf("body font-size = %v pt, want 24", body.FontSize.Value)
	}
	if body.Padding[Right].Value != 2 || body.Padding[Bottom].Value != 3 || body.Padding[Left].Value != 2 {
		t.Errorf("padding expansion wrong: %v", body.Padding)
	}
	div := find(doc.Body, "div")
	span := find(doc.Body, "span")
	ds, ss := cs.Style(div), cs.Style(span)
	if ss.TextAlign != "center" || !near(ss.FontSize.Value, 24) {
		t.Errorf("span did not inherit: %+v", ss)
	}
	if ss.Padding[Top].Value != 0 || ss.BorderStyle[Top] != "none" {
		t.Errorf("non-inherited properties leaked into span")
	}
	navy, _ := ParseColor("navy")
	if ds.BorderStyle[Top] != "solid" || ds.BorderColor[Top] != navy || ds.BorderWidth[Top].Value != 1 {
		t.Errorf("border-top wrong: %v %v %v", ds.BorderStyle[Top], ds.BorderColor[Top], ds.BorderWidth[Top])
	}
	if ds.BorderWidth[Bottom].Value != 2 {
		t.Errorf("border-bottom width = %v, want 2", ds.BorderWidth[Bottom])
	}
}

func TestPageBreakProperties(t *testing.T) {
	doc, cs := compute(t, `<style>
h2 { page-break-before: always; page-break-after: auto; page-break-inside: auto }
p { break-before: left; break-after: avoid; break-inside: avoid }
span { page-break-before: avoid; page-break-after: always }
div { page-break-inside: auto }
b { page-break-before: nope; page-break-inside: always }
</style><body><div><h2>h</h2><p><span>s</span><b>b</b></p></div></body>`)
	h2 := cs.Style(find(doc.Body, "h2"))
	if !h2.PageBreakBefore || h2.PageBreakAfter || h2.PageBreakAfterAvoid || h2.PageBreakInsideAvoid {
		t.Errorf("h2 breaks = before %v after %v avoid %v inside %v", h2.PageBreakBefore, h2.PageBreakAfter, h2.PageBreakAfterAvoid, h2.PageBreakInsideAvoid)
	}
	p := cs.Style(find(doc.Body, "p"))
	if !p.PageBreakBefore || p.PageBreakAfter || !p.PageBreakAfterAvoid || !p.PageBreakInsideAvoid {
		t.Errorf("p breaks = before %v after %v avoid %v inside %v", p.PageBreakBefore, p.PageBreakAfter, p.PageBreakAfterAvoid, p.PageBreakInsideAvoid)
	}
	span := cs.Style(find(doc.Body, "span"))
	if span.PageBreakBefore || !span.PageBreakAfter || span.PageBreakAfterAvoid || span.PageBreakInsideAvoid {
		t.Errorf("span should not inherit p, got before %v after %v avoid %v inside %v", span.PageBreakBefore, span.PageBreakAfter, span.PageBreakAfterAvoid, span.PageBreakInsideAvoid)
	}
	b := cs.Style(find(doc.Body, "b"))
	if b.PageBreakBefore || b.PageBreakInsideAvoid {
		t.Errorf("unknown values should not set flags: %+v", b)
	}
	// UA keeps headings with the following block unless the author cancels it.
	plain, plainCS := compute(t, `<h2>h</h2>`)
	uh := plainCS.Style(find(plain.Body, "h2"))
	if uh.PageBreakAfter || !uh.PageBreakAfterAvoid || !uh.PageBreakInsideAvoid {
		t.Errorf("UA heading breaks = after %v avoid %v inside %v", uh.PageBreakAfter, uh.PageBreakAfterAvoid, uh.PageBreakInsideAvoid)
	}
}

func TestWidthHint(t *testing.T) {
	doc, cs := compute(t, `<style>.w { width: 30% }</style><body><table width="100%"><tr><td width="50%" class="w">x</td><td width="40"></td></tr></table></body>`)
	tds := find(doc.Body, "table").Children[0].Children[0].Children
	if w := cs.Style(find(doc.Body, "table")).Width; w == nil || w.Unit != UnitPercent || w.Value != 100 {
		t.Errorf("table width hint = %v", w)
	}
	if w := cs.Style(tds[0]).Width; w == nil || w.Value != 30 {
		t.Errorf("CSS should beat width attribute, got %v", w)
	}
	if w := cs.Style(tds[1]).Width; w == nil || w.Unit != UnitPX || w.Value != 40 {
		t.Errorf("bare numeric width hint = %v", w)
	}
}

func TestDialogDisplay(t *testing.T) {
	doc, cs := compute(t, `
		<style>
			.show { display: block }
		</style>
		<body>
			<dialog id="closed"><p>hidden</p></dialog>
			<dialog id="opened" open><p>visible</p></dialog>
			<dialog id="forced" class="show"><p>author</p></dialog>
			<dialog id="inline-hide" open style="display: none"><p>hidden</p></dialog>
		</body>`)
	ds := findAll(doc.Body, "dialog")
	if len(ds) != 4 {
		t.Fatalf("got %d dialog nodes, want 4", len(ds))
	}
	want := []struct {
		id      string
		display string
	}{
		{"closed", "none"},
		{"opened", "block"},
		{"forced", "block"},
		{"inline-hide", "none"},
	}
	for i, w := range want {
		if got := cs.Style(ds[i]).Display; got != w.display {
			t.Errorf("dialog#%s display = %q, want %q", w.id, got, w.display)
		}
	}
}

func TestButtonDefaultColors(t *testing.T) {
	doc, cs := compute(t, `
		<style>
			.dark { background-color: #222; color: white }
			.primary { background-color: #0066cc; color: white }
			.ghost { background-color: transparent; color: white }
		</style>
		<body class="dark">
			<button id="def">OK</button>
			<button id="primary" class="primary">Go</button>
			<button id="ghost" class="ghost">Close</button>
			<input id="sub" type="submit" value="Send">
			<input id="rst" type="reset" value="Reset">
			<input id="btn" type="button" value="Click">
			<input id="txt" type="text" value="Hi">
			<select id="sel"><option>A</option></select>
			<textarea id="ta">B</textarea>
		</body>`)
	black, _ := ParseColor("#000")
	white, _ := ParseColor("white")
	gray, _ := ParseColor("#f0f0f0")
	blue, _ := ParseColor("#0066cc")

	bs := findAll(doc.Body, "button")
	if len(bs) != 3 {
		t.Fatalf("got %d buttons, want 3", len(bs))
	}
	def := cs.Style(bs[0])
	if def.Color != black {
		t.Errorf("default button color = %+v, want black %+v", def.Color, black)
	}
	if def.BackgroundColor == nil || *def.BackgroundColor != gray {
		t.Errorf("default button background = %+v, want gray %+v", def.BackgroundColor, gray)
	}

	pri := cs.Style(bs[1])
	if pri.Color != white || pri.BackgroundColor == nil || *pri.BackgroundColor != blue {
		t.Errorf("primary button = color %+v bg %+v, want white / blue", pri.Color, pri.BackgroundColor)
	}

	ghost := cs.Style(bs[2])
	if ghost.Color != white || ghost.BackgroundColor != nil {
		t.Errorf("ghost button = color %+v bg %+v, want white / nil", ghost.Color, ghost.BackgroundColor)
	}

	for _, inp := range findAll(doc.Body, "input") {
		st := cs.Style(inp)
		if st.Color != black {
			t.Errorf("input#%s color = %+v, want black", inp.Attr["id"], st.Color)
		}
		isBtn := inp.Attr["type"] != "text"
		if isBtn && (st.BackgroundColor == nil || *st.BackgroundColor != gray) {
			t.Errorf("input#%s background = %+v, want gray", inp.Attr["id"], st.BackgroundColor)
		}
		if !isBtn && st.BackgroundColor != nil {
			t.Errorf("input#%s background = %+v, want nil", inp.Attr["id"], st.BackgroundColor)
		}
	}
	if st := cs.Style(find(doc.Body, "select")); st.Color != black {
		t.Errorf("select color = %+v, want black", st.Color)
	}
	if st := cs.Style(find(doc.Body, "textarea")); st.Color != black {
		t.Errorf("textarea color = %+v, want black", st.Color)
	}
}
