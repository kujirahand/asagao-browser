package html2pdf

import (
	"bytes"
	"strings"
	"testing"
)

// BenchmarkConvertText measures a full PDF conversion of a text-heavy
// document with inline runs (3000 paragraphs), the fixture used for the
// Issue #464 profiling.
func BenchmarkConvertText(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("<html><head><style>p { margin: 1em 0 } b { color: #333 }</style></head><body>")
	for i := 0; i < 3000; i++ {
		sb.WriteString("<p>Hello <b>world</b>, this is <i>another</i> paragraph of text with several inline runs.</p>")
	}
	sb.WriteString("</body></html>")
	src := []byte(sb.String())
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		var buf bytes.Buffer
		if err := Convert(src, &buf, &Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkConvertPNGPages measures a full PNG conversion of the same
// text-heavy fixture (86 A4 pages), covering layout, the parallel page
// rendering and the parallel PNG encoding (Issue #482 Q1).
func BenchmarkConvertPNGPages(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("<html><head><style>p { margin: 1em 0 } b { color: #333 }</style></head><body>")
	for i := 0; i < 3000; i++ {
		sb.WriteString("<p>Hello <b>world</b>, this is <i>another</i> paragraph of text with several inline runs.</p>")
	}
	sb.WriteString("</body></html>")
	src := []byte(sb.String())
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if _, err := ConvertPNG(src, &Options{}, 1); err != nil {
			b.Fatal(err)
		}
	}
}
