package tests

import (
	"bytes"
	"compress/zlib"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	html2pdf "github.com/kujirahand/asagao-browser"
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/pagesetup"
)

func TestNamedPageSizes(t *testing.T) {
	want := map[string][2]float64{
		"A3":        {pagesetup.PtFromMM(297), pagesetup.PtFromMM(420)},
		"A4":        {pagesetup.PtFromMM(210), pagesetup.PtFromMM(297)},
		"A5":        {pagesetup.PtFromMM(148), pagesetup.PtFromMM(210)},
		"A6":        {pagesetup.PtFromMM(105), pagesetup.PtFromMM(148)},
		"B4":        {pagesetup.PtFromMM(257), pagesetup.PtFromMM(364)},
		"B5":        {pagesetup.PtFromMM(182), pagesetup.PtFromMM(257)},
		"B6":        {pagesetup.PtFromMM(128), pagesetup.PtFromMM(182)},
		"Letter":    {612, 792},
		"Legal":     {612, 1008},
		"Tabloid":   {792, 1224},
		"Executive": {522, 756},
	}
	if want["B5"] != [2]float64{515.91, 728.50} {
		t.Fatalf("JIS B5 = %v, want 515.91 x 728.50", want["B5"])
	}
	if want["A4"] != [2]float64{595.28, 841.89} || want["A5"] != [2]float64{419.53, 595.28} {
		t.Fatalf("A sizes drifted: A4 %v A5 %v", want["A4"], want["A5"])
	}
	for name, size := range want {
		w, h, err := (&pagesetup.Spec{PageSize: name}).Dimensions(css.Page{})
		if err != nil || w != size[0] || h != size[1] {
			t.Errorf("%s = %v x %v, %v; want %v x %v", name, w, h, err, size[0], size[1])
		}
	}
	w, h, err := (&pagesetup.Spec{PageSize: "A4", Landscape: true}).Dimensions(css.Page{})
	if err != nil || w != 841.89 || h != 595.28 {
		t.Errorf("landscape A4 = %v x %v, %v", w, h, err)
	}
	// One explicit dimension is applied before landscape swaps, as before.
	w, h, err = (&pagesetup.Spec{PageWidth: 100, Landscape: true}).Dimensions(css.Page{})
	if err != nil || w != 841.89 || h != 100 {
		t.Errorf("width then landscape = %v x %v, %v", w, h, err)
	}
	w, h, err = (&pagesetup.Spec{PageWidth: 50, PageHeight: 60, Landscape: true}).Dimensions(css.Page{HasSize: true, Name: "A3", Orientation: "landscape"})
	if err != nil || w != 50 || h != 60 {
		t.Errorf("both dimensions = %v x %v, %v", w, h, err)
	}
}

func TestPageRulePriority(t *testing.T) {
	a5 := css.Page{HasSize: true, Name: "A5", Orientation: "landscape"}
	w, h, err := (&pagesetup.Spec{}).Dimensions(a5)
	if err != nil || w != 595.28 || h != 419.53 {
		t.Errorf("@page landscape = %v x %v, %v", w, h, err)
	}
	w, h, err = (&pagesetup.Spec{Landscape: true}).Dimensions(a5)
	if err != nil || w != 595.28 || h != 419.53 {
		t.Errorf("landscape flag plus @page landscape = %v x %v, %v", w, h, err)
	}
	w, h, err = (&pagesetup.Spec{PageSize: "A4"}).Dimensions(a5)
	if err != nil || w != 595.28 || h != 841.89 {
		t.Errorf("explicit A4 = %v x %v, %v", w, h, err)
	}
	w, h, err = (&pagesetup.Spec{}).Dimensions(css.Page{HasSize: true, SizeW: 100, SizeH: 200})
	if err != nil || w != 100 || h != 200 {
		t.Errorf("lengths = %v x %v, %v", w, h, err)
	}
	w, h, err = (&pagesetup.Spec{PageWidth: 40}).Dimensions(css.Page{HasSize: true, Name: "A5"})
	if err != nil || w != 40 || h != 595.28 {
		t.Errorf("width over @page = %v x %v, %v", w, h, err)
	}
	if _, _, err := (&pagesetup.Spec{}).Dimensions(css.Page{HasSize: true, Name: "B9"}); err == nil || !strings.Contains(err.Error(), `unknown page size "B9"`) {
		t.Errorf("@page unknown = %v", err)
	}

	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte("<p>x</p>"), &buf, &html2pdf.Options{PageSize: "nope"}); err == nil || !strings.Contains(err.Error(), `unknown page size "nope"`) {
		t.Fatalf("Convert unknown = %v", err)
	}
}

func TestResolveMargins(t *testing.T) {
	page := css.Page{Margin: [4]float64{10, 11, 12, 13}, MarginSet: [4]bool{true, true, true, true}}
	if got := pagesetup.ResolveMargins(&pagesetup.Spec{Margin: 36, MarginLeft: 72}, page); got != [4]float64{36, 36, 36, 72} {
		t.Fatalf("explicit = %v", got)
	}
	if got := pagesetup.ResolveMargins(&pagesetup.Spec{}, page); got != page.Margin {
		t.Fatalf("@page = %v", got)
	}
	if got := pagesetup.ResolveMargins(&pagesetup.Spec{MarginLeft: 72}, page); got != [4]float64{10, 11, 12, 72} {
		t.Fatalf("one side over @page = %v", got)
	}
	zero := css.Page{MarginSet: [4]bool{true, true, true, true}}
	if got := pagesetup.ResolveMargins(&pagesetup.Spec{}, zero); got != [4]float64{} {
		t.Fatalf("explicit zero @page margin = %v", got)
	}
}

func TestPageRuleConverts(t *testing.T) {
	skipWithoutFonts(t)
	html := `<style>
		body, p { margin: 0; padding: 0 }
		@page {
			size: A5;
			margin: 20mm;
			@top-center { content: "a; b"; }
			@bottom-left { content: "x" }
		}
		@page :left { size: A3; margin: 1mm }
	</style><p>X</p>`
	var with, plain bytes.Buffer
	if err := html2pdf.Convert([]byte(html), &with, nil); err != nil {
		t.Fatalf("nested margin boxes: %v", err)
	}
	plainHTML := `<style>body, p { margin: 0; padding: 0 }</style><p>X</p>`
	if err := html2pdf.Convert([]byte(plainHTML), &plain, &html2pdf.Options{PageSize: "A5"}); err != nil {
		t.Fatal(err)
	}
	w, h := mediaSize(t, with.Bytes())
	if math.Abs(w-419.53) > 0.02 || math.Abs(h-595.28) > 0.02 {
		t.Fatalf("MediaBox = %v x %v, want A5", w, h)
	}
	x1, y1 := firstText(t, with.Bytes())
	x0, y0 := firstText(t, plain.Bytes())
	mm := 20 * 72 / 25.4
	if math.Abs((x1-x0)-mm) > 0.05 || math.Abs((y0-y1)-mm) > 0.05 {
		t.Fatalf("text delta = %v, %v; want %v pt", x1-x0, y0-y1, mm)
	}

	var forced bytes.Buffer
	if err := html2pdf.Convert([]byte(html), &forced, &html2pdf.Options{PageSize: "A4", Margin: 36, MarginLeft: 72}); err != nil {
		t.Fatal(err)
	}
	w, h = mediaSize(t, forced.Bytes())
	if math.Abs(w-595.28) > 0.02 || math.Abs(h-841.89) > 0.02 {
		t.Fatalf("explicit A4 MediaBox = %v x %v", w, h)
	}
	var a4 bytes.Buffer
	if err := html2pdf.Convert([]byte(plainHTML), &a4, &html2pdf.Options{PageSize: "A4"}); err != nil {
		t.Fatal(err)
	}
	ax, ay := firstText(t, a4.Bytes())
	x2, y2 := firstText(t, forced.Bytes())
	if math.Abs((x2-ax)-72) > 0.05 || math.Abs((ay-y2)-36) > 0.05 {
		t.Fatalf("explicit margin delta = %v, %v", x2-ax, ay-y2)
	}

	rightHTML := `<style>body, p { margin: 0; padding: 0 } p { text-align: right }</style><p>X</p>`
	var base, wide bytes.Buffer
	if err := html2pdf.Convert([]byte(rightHTML), &base, &html2pdf.Options{Margin: 36}); err != nil {
		t.Fatal(err)
	}
	if err := html2pdf.Convert([]byte(rightHTML), &wide, &html2pdf.Options{Margin: 36, MarginRight: 72}); err != nil {
		t.Fatal(err)
	}
	rx0, _ := firstText(t, base.Bytes())
	rx1, _ := firstText(t, wide.Bytes())
	if math.Abs((rx0-rx1)-36) > 0.05 {
		t.Fatalf("right margin moved text by %v, want 36", rx0-rx1)
	}

	lines := `<style>body,p{margin:0;padding:0;font-size:12pt;line-height:12pt}</style>` + strings.Repeat("<p>line</p>", 10)
	var one, two bytes.Buffer
	if err := html2pdf.Convert([]byte(lines), &one, &html2pdf.Options{PageHeight: 200}); err != nil {
		t.Fatal(err)
	}
	if err := html2pdf.Convert([]byte(lines), &two, &html2pdf.Options{PageHeight: 200, MarginBottom: 120}); err != nil {
		t.Fatal(err)
	}
	if n, m := bytes.Count(one.Bytes(), []byte("/MediaBox")), bytes.Count(two.Bytes(), []byte("/MediaBox")); n != 1 || m < 2 {
		t.Fatalf("pages with bottom margin = %d, without = %d", m, n)
	}
}

var mediaBoxLibrary = regexp.MustCompile(`/MediaBox\s*\[\s*0\s+0\s+([0-9.]+)\s+([0-9.]+)\s*\]`)

func mediaSize(t *testing.T, pdf []byte) (float64, float64) {
	t.Helper()
	m := mediaBoxLibrary.FindSubmatch(pdf)
	if m == nil {
		t.Fatal("MediaBox not found")
	}
	w, _ := strconv.ParseFloat(string(m[1]), 64)
	h, _ := strconv.ParseFloat(string(m[2]), 64)
	return w, h
}

var flateStream = regexp.MustCompile(`/Filter /FlateDecode /Length (\d+) >>\nstream\n`)

func inflateStreams(t *testing.T, pdf []byte) [][]byte {
	t.Helper()
	var out [][]byte
	rest := pdf
	for {
		m := flateStream.FindSubmatchIndex(rest)
		if m == nil {
			return out
		}
		n, err := strconv.Atoi(string(rest[m[2]:m[3]]))
		if err != nil {
			t.Fatal(err)
		}
		start := m[1]
		if start+n > len(rest) {
			t.Fatalf("stream length %d exceeds pdf", n)
		}
		zr, err := zlib.NewReader(bytes.NewReader(rest[start : start+n]))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(zr)
		zr.Close()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, raw)
		rest = rest[start+n:]
	}
}

func firstText(t *testing.T, pdf []byte) (float64, float64) {
	t.Helper()
	re := regexp.MustCompile(`1 0 0 1 ([0-9.]+) ([0-9.]+) Tm`)
	for _, raw := range inflateStreams(t, pdf) {
		if !bytes.Contains(raw, []byte("Tj")) {
			continue
		}
		m := re.FindSubmatch(raw)
		if m == nil {
			t.Fatalf("text stream has no Tm: %s", raw)
		}
		x, _ := strconv.ParseFloat(string(m[1]), 64)
		y, _ := strconv.ParseFloat(string(m[2]), 64)
		return x, y
	}
	t.Fatal("text position not found")
	return 0, 0
}

func TestPageRuleIgnoresScreenOnlySheet(t *testing.T) {
	skipWithoutFonts(t)
	// A @page rule inside a media="screen" sheet must not change the
	// printed page size, whichever order the sheets appear in.
	for _, html := range []string{
		`<style media="screen">@page { size: A6 }</style><style>@page { size: A5 }</style><p>X</p>`,
		`<style>@page { size: A5 }</style><style media="screen">@page { size: A6 }</style><p>X</p>`,
		`<style media="screen">@page { size: A6 }</style><p>X</p>`,
	} {
		var buf bytes.Buffer
		if err := html2pdf.Convert([]byte(html), &buf, nil); err != nil {
			t.Fatalf("convert: %v", err)
		}
		w, h := mediaSize(t, buf.Bytes())
		wantW, wantH := 419.53, 595.28 // A5; the third case has no print @page but defaults to A4 below
		if strings.Contains(html, "size: A5") {
			if math.Abs(w-wantW) > 0.02 || math.Abs(h-wantH) > 0.02 {
				t.Errorf("MediaBox = %v x %v, want A5 (screen @page leaked)", w, h)
			}
		} else if math.Abs(w-595.28) > 0.02 || math.Abs(h-841.89) > 0.02 {
			t.Errorf("MediaBox = %v x %v, want default A4 (screen @page leaked)", w, h)
		}
	}
}
