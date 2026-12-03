package layout

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestListUnorderedNestedShapes(t *testing.T) {
	html := `<ul>
		<li>L1
			<ul>
				<li>L2
					<ul>
						<li>L3</li>
					</ul>
				</li>
			</ul>
		</li>
	</ul>`
	pages := run(t, html)
	var discCount, circleCount, squareCount int
	for _, it := range pages[0].Items {
		r, ok := it.(RectItem)
		if !ok {
			continue
		}
		if r.Fill != nil {
			if r.RadiusX[0] > 0 {
				discCount++
			} else {
				squareCount++
			}
		} else if r.Stroke != nil && r.RadiusX[0] > 0 {
			circleCount++
		}
	}
	if discCount != 1 || circleCount != 1 || squareCount != 1 {
		t.Errorf("nested ul markers: disc=%d circle=%d square=%d, want 1, 1, 1", discCount, circleCount, squareCount)
	}
}

func TestListStyleNoneDrawsNoMarker(t *testing.T) {
	pages := run(t, `<ul style="list-style: none"><li>alpha</li><li>beta</li></ul>`)
	for _, it := range pages[0].Items {
		if _, ok := it.(RectItem); ok {
			t.Errorf("unexpected shape item with list-style: none: %+v", it)
		}
	}
	texts := textItems(pages)
	if len(texts) != 2 || texts[0].Text != "alpha" || texts[1].Text != "beta" {
		t.Errorf("texts = %+v, want only alpha and beta", texts)
	}
}

func TestListOrderedStartReversedValue(t *testing.T) {
	cases := []struct {
		name string
		html string
		want []string
	}{
		{
			"default",
			`<ol><li>a</li><li>b</li><li>c</li></ol>`,
			[]string{"1.", "2.", "3."},
		},
		{
			"start",
			`<ol start="5"><li>a</li><li>b</li></ol>`,
			[]string{"5.", "6."},
		},
		{
			"reversed default",
			`<ol reversed><li>a</li><li>b</li><li>c</li></ol>`,
			[]string{"3.", "2.", "1."},
		},
		{
			"reversed with start",
			`<ol reversed start="10"><li>a</li><li>b</li></ol>`,
			[]string{"10.", "9."},
		},
		{
			"li value override",
			`<ol><li>a</li><li value="20">b</li><li>c</li></ol>`,
			[]string{"1.", "20.", "21."},
		},
		{
			"ul with decimal",
			`<ul style="list-style-type: decimal"><li>a</li><li>b</li></ul>`,
			[]string{"1.", "2."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pages := run(t, tc.html)
			var got []string
			for _, tx := range textItems(pages) {
				s := strings.TrimSpace(tx.Text)
				if strings.HasSuffix(s, ".") {
					got = append(got, s)
				}
			}
			if len(got) != len(tc.want) {
				t.Fatalf("markers = %q, want %q", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("marker[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestFormatListCounter(t *testing.T) {
	cases := []struct {
		style string
		n     int
		want  string
	}{
		{"decimal", 1, "1. "},
		{"decimal", -2, "-2. "},
		{"decimal-leading-zero", 0, "00. "},
		{"decimal-leading-zero", 7, "07. "},
		{"decimal-leading-zero", 12, "12. "},
		{"decimal-leading-zero", -3, "-03. "},
		{"lower-alpha", 1, "a. "},
		{"lower-alpha", 26, "z. "},
		{"lower-alpha", 27, "aa. "},
		{"lower-alpha", 0, "0. "},
		{"upper-alpha", 1, "A. "},
		{"upper-latin", 28, "AB. "},
		{"lower-roman", 4, "iv. "},
		{"upper-roman", 1994, "MCMXCIV. "},
		{"upper-roman", 0, "0. "},
		{"lower-greek", 1, "α. "},
		{"lower-greek", 3, "γ. "},
		{"cjk-decimal", 0, "〇、"},
		{"cjk-decimal", 12, "一二、"},
		{"hiragana", 1, "あ、"},
		{"katakana", 2, "イ、"},
		{"hiragana-iroha", 1, "い、"},
		{"hiragana-iroha", 2, "ろ、"},
		{"katakana-iroha", 3, "ハ、"},
		{"japanese-informal", 1, "一、"},
		{"japanese-informal", 10, "十、"},
		{"japanese-informal", 12, "十二、"},
		{"japanese-informal", 105, "百五、"},
		{"japanese-informal", 1000, "千、"},
		{"japanese-formal", 1, "壱、"},
		{"japanese-formal", 10, "壱拾、"},
		{"japanese-formal", 23, "弐拾参、"},
	}
	for _, tc := range cases {
		if got := formatListCounter(tc.style, tc.n); got != tc.want {
			t.Errorf("formatListCounter(%q, %d) = %q, want %q", tc.style, tc.n, got, tc.want)
		}
	}
}

func TestListStylePositionInsideVsOutside(t *testing.T) {
	outPages := run(t, `<ul style="padding-left: 40px; list-style-position: outside"><li>item</li></ul>`)
	inPages := run(t, `<ul style="padding-left: 40px; list-style-position: inside"><li>item</li></ul>`)

	var outMarkerX, outTextX float64
	for _, it := range outPages[0].Items {
		switch v := it.(type) {
		case RectItem:
			if v.Fill != nil {
				outMarkerX = v.X
			}
		case TextItem:
			if strings.TrimSpace(v.Text) == "item" {
				outTextX = v.X
			}
		}
	}
	var inMarkerX, inTextX float64
	for _, it := range inPages[0].Items {
		switch v := it.(type) {
		case RectItem:
			if v.Fill != nil {
				inMarkerX = v.X
			}
		case TextItem:
			if strings.TrimSpace(v.Text) == "item" {
				inTextX = v.X
			}
		}
	}
	if outMarkerX >= outTextX {
		t.Errorf("outside: marker X (%v) should be left of text X (%v)", outMarkerX, outTextX)
	}
	if inMarkerX < outTextX-0.5 {
		t.Errorf("inside: marker X (%v) should start at content box (%v)", inMarkerX, outTextX)
	}
	if inTextX <= inMarkerX {
		t.Errorf("inside: text X (%v) should be to the right of marker X (%v)", inTextX, inMarkerX)
	}
}

func TestListStyleCustomString(t *testing.T) {
	pages := run(t, `<ul style='list-style-type: "-> "'><li>one</li></ul>`)
	texts := textItems(pages)
	if len(texts) != 2 {
		t.Fatalf("got %d text items, want 2: %+v", len(texts), texts)
	}
	if strings.TrimSpace(texts[0].Text) != "->" || strings.TrimSpace(texts[1].Text) != "one" {
		t.Errorf("texts = %q, %q; want \"->\", \"one\"", texts[0].Text, texts[1].Text)
	}
}

func TestListStyleImageAndFallback(t *testing.T) {
	// Generate a tiny 8x8 PNG data URI.
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())

	pages := run(t, `<ul style="list-style-image: url('`+uri+`')"><li>pic</li></ul>`)
	imgCount := 0
	for _, it := range pages[0].Items {
		if _, ok := it.(ImageItem); ok {
			imgCount++
		}
	}
	if imgCount != 1 {
		t.Errorf("list-style-image: got %d ImageItem, want 1", imgCount)
	}

	// Broken image URL must fall back to list-style-type (square).
	fbPages := run(t, `<ul style="list-style: square url('missing-marker.png')"><li>fb</li></ul>`)
	squareCount := 0
	for _, it := range fbPages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil && r.RadiusX[0] == 0 {
			squareCount++
		}
	}
	if squareCount != 1 {
		t.Errorf("fallback from broken list-style-image: got %d square fills, want 1", squareCount)
	}
}

func TestListEmptyItemAndNestedList(t *testing.T) {
	// An empty <li> must still draw its marker and take vertical space.
	pages := run(t, `<ul><li></li><li>second</li></ul>`)
	var ys []float64
	for _, it := range pages[0].Items {
		if r, ok := it.(RectItem); ok && r.Fill != nil {
			ys = append(ys, r.Y)
		}
	}
	if len(ys) != 2 {
		t.Fatalf("got %d bullets for empty+nonempty li, want 2", len(ys))
	}
	if ys[1] <= ys[0] {
		t.Errorf("second bullet Y (%v) should be below empty li bullet Y (%v)", ys[1], ys[0])
	}

	// An <li> whose only child is a nested <ul> must keep both markers.
	nested := run(t, `<ul><li><ul><li>inner</li></ul></li></ul>`)
	var discs, circles int
	for _, it := range nested[0].Items {
		r, ok := it.(RectItem)
		if !ok {
			continue
		}
		if r.Fill != nil && r.RadiusX[0] > 0 {
			discs++
		}
		if r.Stroke != nil && r.RadiusX[0] > 0 {
			circles++
		}
	}
	if discs != 1 || circles != 1 {
		t.Errorf("nested li>ul>li: discs=%d circles=%d, want 1, 1", discs, circles)
	}
}
