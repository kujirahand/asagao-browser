package giobackend

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestExtractPlainText(t *testing.T) {
	html := `<!DOCTYPE html>
<html>
<head><title>Ignored Title</title><style>body { color: red; }</style></head>
<body>
  <h1>Heading</h1>
  <p>Hello   <strong>world</strong>!<br>Second line.</p>
  <p hidden>Should not appear</p>
  <script>var x = 1;</script>
  <table>
    <tr><th>A</th><th>B</th></tr>
    <tr><td>1</td><td>2</td></tr>
  </table>
  <pre>  keep
    indent</pre>
</body>
</html>`
	doc, err := dom.Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	got := extractPlainText(doc)
	want := "Heading\nHello world!\nSecond line.\nA\tB\n1\t2\n  keep\n    indent\n"
	if got != want {
		t.Fatalf("extractPlainText =\n%q\nwant:\n%q", got, want)
	}
}
