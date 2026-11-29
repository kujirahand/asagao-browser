package layout

import (
	"fmt"
	"strings"
	"testing"
)

func pageTexts(pg *Page) string {
	var sb strings.Builder
	for _, it := range pg.Items {
		if ti, ok := it.(TextItem); ok {
			sb.WriteString(ti.Text)
		}
	}
	return sb.String()
}

func TestPageBreakTag(t *testing.T) {
	for _, src := range []string{
		"<body><p>ONE</p><page-break></page-break><p>TWO</p></body>",
		"<body><p>ONE</p><page-break><p>TWO</p></body>",
	} {
		pages := run(t, src)
		if len(pages) != 2 {
			t.Fatalf("%s: got %d pages, want 2", src, len(pages))
		}
		if got := pageTexts(pages[0]); !strings.Contains(got, "ONE") || strings.Contains(got, "TWO") {
			t.Errorf("%s: page 1 text = %q", src, got)
		}
		if got := pageTexts(pages[1]); !strings.Contains(got, "TWO") || strings.Contains(got, "ONE") {
			t.Errorf("%s: page 2 text = %q", src, got)
		}
	}
}

func TestPageBreakTagNoBlankPages(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int
	}{
		{"leading", "<body><page-break><p>ONE</p></body>", 1},
		{"trailing", "<body><p>ONE</p><page-break></body>", 1},
		{"consecutive", "<body><p>ONE</p><page-break><page-break><p>TWO</p></body>", 2},
	}
	for _, c := range cases {
		if pages := run(t, c.src); len(pages) != c.want {
			t.Errorf("%s: got %d pages, want %d", c.name, len(pages), c.want)
		}
	}
}

func TestPageBreakTagInDivAndAfterBreakBlock(t *testing.T) {
	// A break inside a div still starts a new page.
	pages := run(t, "<body><div><p>ONE</p><page-break><p>TWO</p></div></body>")
	if len(pages) != 2 {
		t.Fatalf("div case: got %d pages, want 2", len(pages))
	}
	// A block with page-break-after followed by <page-break> breaks once.
	pages = run(t, `<body><p style="page-break-after: always">ONE</p><page-break><p>TWO</p></body>`)
	if len(pages) != 2 {
		t.Fatalf("double case: got %d pages, want 2", len(pages))
	}
	if got := pageTexts(pages[1]); !strings.Contains(got, "TWO") {
		t.Errorf("double case: page 2 text = %q", got)
	}
}

func pageHas(pg *Page, text string) bool {
	for _, it := range pg.Items {
		if ti, ok := it.(TextItem); ok && ti.Text == text {
			return true
		}
	}
	return false
}

// breakCSS fixes line boxes at 20pt on the 841.89pt page used by run.
// 42 lines fill 840pt; the next line starts a new page.
const breakCSS = `<style>
body, p, h1, h2, h3, h4, h5, h6, div { margin: 0; padding: 0; font-size: 12pt; line-height: 20pt; font-weight: normal }
</style>`

func repeatLines(n int, label string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `<div class="line">%s-%d</div>`, label, i)
	}
	return b.String()
}

func TestPageBreakBeforeHeading(t *testing.T) {
	for _, prop := range []string{"page-break-before", "break-before"} {
		for _, val := range []string{"always", "page", "left", "right"} {
			src := fmt.Sprintf(`<style>body, p, h2 { margin: 0; padding: 0 }</style><p>ONE</p><h2 style="%s: %s">HEAD</h2><p>TWO</p>`, prop, val)
			pages := run(t, src)
			if len(pages) != 2 {
				t.Fatalf("%s:%s: got %d pages, want 2", prop, val, len(pages))
			}
			if pageHas(pages[0], "HEAD") || !pageHas(pages[0], "ONE") {
				t.Fatalf("%s:%s: page 1 = %q", prop, val, pageTexts(pages[0]))
			}
			head := findText(pages[1], "HEAD")
			if head == nil || !pageHas(pages[1], "TWO") || pageHas(pages[1], "ONE") {
				t.Fatalf("%s:%s: page 2 = %q", prop, val, pageTexts(pages[1]))
			}
			for _, it := range pages[1].Items {
				ti, ok := it.(TextItem)
				if ok && ti.Y+0.01 < head.Y {
					t.Fatalf("%s:%s: %q at y %v is above the heading at %v", prop, val, ti.Text, ti.Y, head.Y)
				}
			}
		}
	}
	// auto and avoid cancel the break. They do not keep the element with the previous one.
	for _, val := range []string{"auto", "avoid"} {
		pages := run(t, fmt.Sprintf(`<style>body, p, h2 { margin: 0 }</style><p>ONE</p><h2 style="page-break-before: %s">HEAD</h2>`, val))
		if len(pages) != 1 || !pageHas(pages[0], "ONE") || !pageHas(pages[0], "HEAD") {
			t.Fatalf("%s: got %d pages, text %q", val, len(pages), pageTexts(pages[0]))
		}
	}
}

func TestPageBreakBeforeIgnoredInCellAndInline(t *testing.T) {
	cases := []string{
		`<p>ONE</p><table><tr><td><p style="page-break-before: always">TWO</p></td></tr></table>`,
		`<p>ONE</p><table><tr><td style="break-before: page">TWO</td></tr></table>`,
		`<p>ONE <span style="page-break-before: always">TWO</span></p>`,
	}
	for _, src := range cases {
		pages := run(t, `<style>body, p, td { margin: 0 }</style>`+src)
		if len(pages) != 1 {
			t.Fatalf("%s: got %d pages, want 1 (break ignored)", src, len(pages))
		}
		if got := pageTexts(pages[0]); !strings.Contains(got, "ONE") || !strings.Contains(got, "TWO") {
			t.Fatalf("%s: text = %q", src, got)
		}
	}
}

func TestPageBreakBeforeNoBlankPages(t *testing.T) {
	leading := run(t, `<style>body, h2 { margin: 0 }</style><h2 style="page-break-before: always">HEAD</h2>`)
	if len(leading) != 1 || !pageHas(leading[0], "HEAD") {
		t.Fatalf("leading: %d pages, %q", len(leading), pageTexts(leading[0]))
	}
	trailing := run(t, `<style>body, p, div { margin: 0 }</style><p>ONE</p><div style="page-break-before: always"></div>`)
	if len(trailing) != 1 || !pageHas(trailing[0], "ONE") {
		t.Fatalf("trailing: %d pages, %q", len(trailing), pageTexts(trailing[0]))
	}
	// Author page-break-after: always overrides the heading's UA avoid.
	forced := run(t, `<style>body, h2, p { margin: 0 }</style><h2 style="page-break-after: always">ONE</h2><p>TWO</p>`)
	if len(forced) != 2 || !pageHas(forced[0], "ONE") || pageHas(forced[0], "TWO") || !pageHas(forced[1], "TWO") {
		t.Fatalf("heading always: p1 %q p2 %q", pageTexts(forced[0]), pageTexts(forced[1]))
	}
}

func TestPageBreakBeforeOnTable(t *testing.T) {
	pages := run(t, `<style>body, p { margin: 0 }</style><p>ONE</p><table style="page-break-before: always"><tr><td>TWO</td></tr></table>`)
	if len(pages) != 2 || !pageHas(pages[0], "ONE") || pageHas(pages[0], "TWO") || !pageHas(pages[1], "TWO") {
		t.Fatalf("table break: %d pages, p1 %q p2 %q", len(pages), pageTexts(pages[0]), pageTexts(pages[1]))
	}
}

func TestPageBreakInsideAvoidMovesBox(t *testing.T) {
	// 41 lines leave 21.89pt. One 20pt line still fits; a 60pt box does not.
	body := repeatLines(41, "F") + `<div class="keep">` + repeatLines(3, "K") + `</div>`
	open := run(t, breakCSS+body)
	if len(open) < 2 || !pageHas(open[0], "K-0") || pageHas(open[0], "K-2") || !pageHas(open[1], "K-2") {
		t.Fatalf("control should straddle the page: %d pages, p1 %q p2 %q", len(open), pageTexts(open[0]), pageTexts(open[1]))
	}
	kept := run(t, breakCSS+strings.Replace(body, `class="keep"`, `class="keep" style="page-break-inside: avoid"`, 1))
	if len(kept) != 2 {
		t.Fatalf("avoid: got %d pages, want 2", len(kept))
	}
	if pageHas(kept[0], "K-0") || pageHas(kept[0], "K-1") || pageHas(kept[0], "K-2") {
		t.Fatalf("avoid box leaked onto page 1: %q", pageTexts(kept[0]))
	}
	for _, s := range []string{"K-0", "K-1", "K-2"} {
		if !pageHas(kept[1], s) {
			t.Fatalf("avoid box missing %s on page 2: %q", s, pageTexts(kept[1]))
		}
	}
	// break-inside is the same property.
	alias := run(t, breakCSS+strings.Replace(body, `class="keep"`, `class="keep" style="break-inside: avoid"`, 1))
	if len(alias) != 2 || pageHas(alias[0], "K-0") || !pageHas(alias[1], "K-2") {
		t.Fatalf("break-inside: %d pages, p1 %q", len(alias), pageTexts(alias[0]))
	}
}

func TestPageBreakInsideAvoidSplitsOversize(t *testing.T) {
	// The box is taller than the page, so it must split in place. Moving it
	// whole would add a page or loop; a leading line makes that visible.
	src := breakCSS + repeatLines(2, "B") + `<div style="page-break-inside: avoid">` + repeatLines(50, "L") + `</div>`
	pages := run(t, src)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if !pageHas(pages[0], "B-0") || !pageHas(pages[0], "L-0") || pageHas(pages[0], "L-49") {
		t.Fatalf("page 1 = %q", pageTexts(pages[0]))
	}
	if !pageHas(pages[1], "L-49") || pageHas(pages[1], "L-0") {
		t.Fatalf("page 2 = %q", pageTexts(pages[1]))
	}
}

func TestPageBreakInsideNested(t *testing.T) {
	// The outer avoid box is taller than a page, so it splits. The inner
	// avoid box still moves whole.
	src := breakCSS + `<div style="page-break-inside: avoid">` +
		repeatLines(41, "F") +
		`<div style="page-break-inside: avoid">` + repeatLines(3, "K") + `</div>` +
		repeatLines(10, "M") + `</div>`
	pages := run(t, src)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if !pageHas(pages[0], "F-0") || pageHas(pages[0], "K-0") {
		t.Fatalf("page 1 = %q", pageTexts(pages[0]))
	}
	for _, s := range []string{"K-0", "K-2", "M-0"} {
		if !pageHas(pages[1], s) {
			t.Fatalf("page 2 missing %s: %q", s, pageTexts(pages[1]))
		}
	}
}

func TestHeadingKeptWithNext(t *testing.T) {
	// The heading fits in the 21.89pt left after 41 lines; the heading plus
	// the next line does not. Default UA page-break-after: avoid moves both.
	src := breakCSS + repeatLines(41, "F") + `<h2>HEAD</h2><p>AFTER</p>`
	pages := run(t, src)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if pageHas(pages[0], "HEAD") || pageHas(pages[0], "AFTER") || !pageHas(pages[0], "F-40") {
		t.Fatalf("page 1 = %q", pageTexts(pages[0]))
	}
	head := findText(pages[1], "HEAD")
	if head == nil || !pageHas(pages[1], "AFTER") {
		t.Fatalf("page 2 = %q", pageTexts(pages[1]))
	}
	for _, it := range pages[1].Items {
		if ti, ok := it.(TextItem); ok && ti.Y+0.01 < head.Y {
			t.Fatalf("%q at y %v is above the heading", ti.Text, ti.Y)
		}
	}
	// page-break-after: auto cancels the keep. The same property on a div keeps.
	cancelled := run(t, breakCSS+`<style>h2 { page-break-after: auto }</style>`+repeatLines(41, "F")+`<h2>HEAD</h2><p>AFTER</p>`)
	if len(cancelled) != 2 || !pageHas(cancelled[0], "HEAD") || pageHas(cancelled[0], "AFTER") || !pageHas(cancelled[1], "AFTER") {
		t.Fatalf("auto should leave the heading: p1 %q p2 %q", pageTexts(cancelled[0]), pageTexts(cancelled[1]))
	}
	kept := run(t, breakCSS+repeatLines(41, "F")+`<div style="page-break-after: avoid">TAIL</div><div>NEXT</div>`)
	if len(kept) != 2 || pageHas(kept[0], "TAIL") || !pageHas(kept[1], "TAIL") || !pageHas(kept[1], "NEXT") {
		t.Fatalf("div avoid: p1 %q p2 %q", pageTexts(kept[0]), pageTexts(kept[1]))
	}
}

func TestKeepWithNextChain(t *testing.T) {
	// 40 lines leave 41.89pt: both headings fit, the following 60pt avoid box
	// does not. The whole chain moves, so the first heading is not orphaned.
	src := breakCSS + repeatLines(40, "F") + `<h2>HEADA</h2><h2>HEADB</h2><div style="page-break-inside: avoid">` + repeatLines(3, "K") + `</div>`
	pages := run(t, src)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if pageHas(pages[0], "HEADA") || pageHas(pages[0], "HEADB") || pageHas(pages[0], "K-0") || !pageHas(pages[0], "F-39") {
		t.Fatalf("page 1 = %q", pageTexts(pages[0]))
	}
	for _, s := range []string{"HEADA", "HEADB", "K-0", "K-2"} {
		if !pageHas(pages[1], s) {
			t.Fatalf("page 2 missing %s: %q", s, pageTexts(pages[1]))
		}
	}
}

func TestKeepWithNextThroughBorderedBox(t *testing.T) {
	// 39 lines leave 61.89pt. The bordered box (about 42pt) fits; the 40pt
	// avoid box after it does not.
	follower := `<div style="page-break-inside: avoid">` + repeatLines(2, "K") + `</div>`
	box := func(inner string) string {
		return breakCSS + repeatLines(39, "F") + `<div style="border: 1px solid #000">` + inner + `</div>` + follower
	}
	// A heading last inside the box keeps the box with the next block.
	pages := run(t, box(`<p>PARA</p><h2>HEAD</h2>`))
	if len(pages) != 2 || pageHas(pages[0], "HEAD") || pageHas(pages[0], "K-0") || !pageHas(pages[1], "HEAD") || !pageHas(pages[1], "K-0") {
		t.Fatalf("heading last: %d pages, p1 %q", len(pages), pageTexts(pages[0]))
	}
	// A heading followed by a paragraph inside does not drag the box along.
	pages = run(t, box(`<h2>HEAD</h2><p>PARA</p>`))
	if len(pages) != 2 || !pageHas(pages[0], "HEAD") || !pageHas(pages[0], "PARA") || pageHas(pages[0], "K-0") || !pageHas(pages[1], "K-0") {
		t.Fatalf("heading first: %d pages, p1 %q", len(pages), pageTexts(pages[0]))
	}
}

func TestKeepWithNextAllowsTallFollower(t *testing.T) {
	// The heading fits, but the heading plus the following avoid box (840pt)
	// is taller than a page. The break is allowed and the box moves whole.
	src := breakCSS + repeatLines(41, "F") + `<h2>HEAD</h2><div style="page-break-inside: avoid">` + repeatLines(42, "BOX") + `</div>`
	pages := run(t, src)
	if len(pages) != 2 {
		t.Fatalf("got %d pages, want 2", len(pages))
	}
	if !pageHas(pages[0], "HEAD") || pageHas(pages[0], "BOX-0") {
		t.Fatalf("page 1 = %q", pageTexts(pages[0]))
	}
	if !pageHas(pages[1], "BOX-0") || !pageHas(pages[1], "BOX-41") || pageHas(pages[1], "HEAD") {
		t.Fatalf("page 2 = %q", pageTexts(pages[1]))
	}
}
