package css

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// BenchmarkComputeStylesOpts measures the cascade over a text-heavy
// document (3000 paragraphs, 200 author rules), the fixture used for the
// Issue #464 profiling.
func BenchmarkComputeStylesOpts(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("<html><head><style>")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&sb, ".c%d { margin: 1px; padding: 2px } ", i)
	}
	sb.WriteString("</style></head><body>")
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&sb, "<p class=\"c%d\">Hello world, this is a paragraph of text.</p>", i%50)
	}
	sb.WriteString("</body></html>")
	src := sb.String()
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		b.Fatal(err)
	}
	i, j := strings.Index(src, "<style>"), strings.Index(src, "</style>")
	sheets := SheetsOf([]string{src[i+7 : j]})
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		ComputeStylesOpts(doc, sheets, nil, ComputeOptions{Media: DefaultMedia()})
	}
}
