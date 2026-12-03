package layout

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

func joinedText(pages []*Page) string {
	var sb strings.Builder
	for _, it := range textItems(pages) {
		sb.WriteString(it.Text)
	}
	return sb.String()
}

func TestQQuotesBasic(t *testing.T) {
	pages := run(t, `<p><q>引用</q></p>`)
	got := joinedText(pages)
	want := "\u201c引用\u201d"
	if got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestQQuotesNested(t *testing.T) {
	cases := []struct {
		name string
		html string
		want string
	}{
		{
			name: "two levels",
			html: `<p><q>外<q>内</q></q></p>`,
			want: "\u201c外\u2018内\u2019\u201d",
		},
		{
			name: "three levels repeat inner pair",
			html: `<p><q>1<q>2<q>3</q></q></q></p>`,
			want: "\u201c1\u20182\u20183\u2019\u2019\u201d",
		},
		{
			name: "siblings stay at same level",
			html: `<p><q>a</q> and <q>b</q></p>`,
			want: "\u201ca\u201d and \u201cb\u201d",
		},
		{
			name: "nested siblings",
			html: `<p><q><q>a</q> and <q>b</q></q></p>`,
			want: "\u201c\u2018a\u2019 and \u2018b\u2019\u201d",
		},
		{
			name: "inline styled child inside q",
			html: `<p><q>say <b>hi</b></q></p>`,
			want: "\u201csay hi\u201d",
		},
		{
			name: "empty q",
			html: `<p>a <q></q> b</p>`,
			want: "a \u201c\u201d b",
		},
		{
			name: "empty q before block is not dropped",
			html: `<q></q><p>next</p>`,
			want: "\u201c\u201dnext",
		},
		{
			name: "display none emits nothing",
			html: `<p>before<q style="display:none">hidden</q>after</p>`,
			want: "beforeafter",
		},
		{
			name: "block display q and nested inline q",
			html: `<q style="display:block">outer <q>inner</q></q>`,
			want: "\u201couter \u2018inner\u2019\u201d",
		},
		{
			name: "block display q wrapping block child",
			html: `<q style="display:block"><div>mid</div></q>`,
			want: "\u201cmid\u201d",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pages := run(t, tc.html)
			got := joinedText(pages)
			if got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestQStyleAndBackground(t *testing.T) {
	pages := run(t, `<p><q style="color:#ff0000;background-color:#00ff00">hi</q></p>`)
	items := textItems(pages)
	if len(items) == 0 {
		t.Fatalf("no text items")
	}
	for _, it := range items {
		if it.Color.R != 1 || it.Color.G != 0 || it.Color.B != 0 {
			t.Errorf("item %q color = %+v, want red", it.Text, it.Color)
		}
		if it.Source.Tag != "q" {
			t.Errorf("item %q Source.Tag = %q, want q", it.Text, it.Source.Tag)
		}
	}
	var hasBg bool
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil && r.Fill.R == 0 && r.Fill.G == 1 && r.Fill.B == 0 {
			hasBg = true
		}
	}
	if !hasBg {
		t.Errorf("expected green inline background covering <q>")
	}
}

func TestQNoMissingGlyphWarning(t *testing.T) {
	fonts := invoiceFonts(t)
	doc, err := dom.Parse(strings.NewReader(`<p><q>outer <q>inner</q></q></p>`))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	var wc warn.Collector
	pages, err := Layout(doc, styles, fonts, Options{PageWidth: 595.28, PageHeight: 841.89, Warn: &wc})
	if err != nil {
		t.Fatal(err)
	}
	WarnMissingGlyphs(pages, fonts, &wc)
	for _, w := range wc.Sorted() {
		if w.Kind == "missing-glyph" {
			t.Errorf("unexpected missing-glyph warning for <q> quotes: %+v", w)
		}
	}
}
