package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/text"
	"golang.org/x/image/font/gofont/goregular"
)

// Synthetic nesting benchmarks (Issue #658). Each generates a document
// in which one layout container is nested depth levels deep, every level
// holding a text leaf next to the next level, and lays it out. Comparing
// ns/op across depths shows whether layout time grows linearly or
// exponentially with nesting (an exponential case shows ns/op roughly
// multiplying by a constant at every extra level). The scratch/op and
// contentWidths/op metrics are the layout counters of one extra,
// untimed run, so the growth is visible even when timings are noisy.
//
//	go test -run '^$' -bench 'BenchmarkNested' ./internal/layout/
//
// They measure only; no test asserts on time.

var nestedDepths = []int{2, 4, 6, 8, 10, 12}

// nestedShapes maps a benchmark name to the open and close markup of one
// nesting level. The leaf text is placed before the nested content.
var nestedShapes = []struct {
	name        string
	open, close string
}{
	{"FlexRow", `<div style="display:flex">`, `</div>`},
	{"FlexColumn", `<div style="display:flex;flex-direction:column">`, `</div>`},
	{"Grid", `<div style="display:grid;grid-template-columns:auto auto">`, `</div>`},
	{"Table", `<table><tr><td>`, `</td></tr></table>`},
	{"InlineBlock", `<span style="display:inline-block">`, `</span>`},
}

// nestedHTML returns a body with shape nested depth levels deep.
func nestedHTML(open, close string, depth int) string {
	var b strings.Builder
	b.WriteString(`<body style="margin:0">`)
	for i := 0; i < depth; i++ {
		b.WriteString(open)
		fmt.Fprintf(&b, `<span>level %d text</span> `, i)
	}
	b.WriteString("leaf")
	for i := 0; i < depth; i++ {
		b.WriteString(close)
	}
	b.WriteString(`</body>`)
	return b.String()
}

// benchFonts loads the bundled Go Regular font so the benchmark does not
// depend on the system fonts.
func benchFonts(b *testing.B) *text.FontSet {
	b.Helper()
	path := filepath.Join(b.TempDir(), "regular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o600); err != nil {
		b.Fatal(err)
	}
	fonts, err := text.LoadFontSet([]string{filepath.Dir(path)}, path, "", "", "")
	if err != nil {
		b.Fatal(err)
	}
	return fonts
}

func benchLayout(b *testing.B, src string, fonts *text.FontSet) error {
	b.Helper()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		b.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	_, err = Layout(doc, styles, fonts, Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata"})
	return err
}

func runNestedBenchmarks(b *testing.B, open, close string) {
	fonts := benchFonts(b)
	for _, depth := range nestedDepths {
		src := nestedHTML(open, close, depth)
		b.Run(fmt.Sprintf("depth=%d", depth), func(b *testing.B) {
			if err := benchLayout(b, src, fonts); err != nil {
				// A layout budget error is a result, not a failure.
				b.Skipf("layout stopped at depth %d: %v", depth, err)
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := benchLayout(b, src, fonts); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			rec := loadprofile.New()
			loadprofile.SetActive(rec)
			err := benchLayout(b, src, fonts)
			loadprofile.SetActive(nil)
			if err == nil {
				b.ReportMetric(float64(rec.Count("layout.scratch")), "scratch/op")
				b.ReportMetric(float64(rec.Count("layout.contentWidths")), "contentWidths/op")
			}
		})
	}
}

func BenchmarkNestedFlexRow(b *testing.B) { runNestedShape(b, 0) }

func BenchmarkNestedFlexColumn(b *testing.B) { runNestedShape(b, 1) }

func BenchmarkNestedGrid(b *testing.B) { runNestedShape(b, 2) }

func BenchmarkNestedTable(b *testing.B) { runNestedShape(b, 3) }

func BenchmarkNestedInlineBlock(b *testing.B) { runNestedShape(b, 4) }

func runNestedShape(b *testing.B, i int) {
	runNestedBenchmarks(b, nestedShapes[i].open, nestedShapes[i].close)
}
