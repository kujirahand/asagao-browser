package tests

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	pngpkg "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	html2pdf "github.com/kujirahand/asagao-browser"
	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/pagesetup"
	"golang.org/x/image/font/gofont/goregular"
)

func TestConvertMinimal(t *testing.T) {
	skipWithoutFonts(t)
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte("<p>hello</p>"), &buf, nil); err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatalf("output does not start with %%PDF-: %q", buf.Bytes()[:min(8, buf.Len())])
	}
}

func TestConvertFixtures(t *testing.T) {
	skipWithoutFonts(t)
	for _, name := range []string{"minimal.html", "invoice.html"} {
		src, err := os.ReadFile(filepath.Join(testdataDir, name))
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := html2pdf.Convert(src, &buf, &html2pdf.Options{BaseDir: testdataDir}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.HasPrefix(buf.String(), "%PDF-") {
			t.Errorf("%s: not a PDF", name)
		}
	}
}

func TestConvertFontFileMissing(t *testing.T) {
	for _, o := range []*html2pdf.Options{
		{FontFile: "/nonexistent/font.ttf"},
		{FontFileBold: "/nonexistent/bold.ttf"},
	} {
		var buf bytes.Buffer
		if err := html2pdf.Convert([]byte("<p>hello</p>"), &buf, o); err == nil {
			t.Errorf("Convert(%+v) succeeded, want error for unreadable font file", o)
		}
	}
}

func TestConvertFontFile(t *testing.T) {
	const font = "/usr/share/fonts/opentype/noto/NotoSerifCJK-Regular.ttc"
	if _, err := os.Stat(font); err != nil {
		t.Skipf("Noto Serif CJK not available: %v", err)
	}
	src := `<style>h1 { font-family: "Noto Serif CJK JP", serif }</style><h1>見出し</h1><p><b>本文</b></p>`
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte(src), &buf, &html2pdf.Options{FontFile: font}); err != nil {
		t.Fatalf("Convert with FontFile: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Errorf("output is not a PDF")
	}
}

func TestConvertDataURIImage(t *testing.T) {
	skipWithoutFonts(t)
	var png bytes.Buffer
	if err := pngpkg.Encode(&png, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png.Bytes())
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte(`<p>hi <img src="`+uri+`"></p>`), &buf, nil); err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) {
		t.Error("PDF does not contain an image object")
	}
}

func TestConvertDataURIImageFormats(t *testing.T) {
	skipWithoutFonts(t)
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var g, j bytes.Buffer
	if err := gif.Encode(&g, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	for name, uri := range map[string]string{
		"gif":  "data:image/gif;base64," + base64.StdEncoding.EncodeToString(g.Bytes()),
		"jpeg": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(j.Bytes()),
	} {
		var buf bytes.Buffer
		if err := html2pdf.Convert([]byte(`<p>hi <img src="`+uri+`"></p>`), &buf, nil); err != nil {
			t.Fatalf("%s: Convert: %v", name, err)
		}
		if !bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) {
			t.Errorf("%s: PDF does not contain an image object", name)
		}
	}
}

func TestConvertBackgroundImage(t *testing.T) {
	skipWithoutFonts(t)
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 255, 255
	}
	var png bytes.Buffer
	if err := pngpkg.Encode(&png, img); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png.Bytes())
	html := `<body style="margin:0"><div style="width:40pt;padding-top:20pt;background:url(` + uri + `) repeat red"></div></body>`
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte(html), &buf, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) || !bytes.Contains(buf.Bytes(), []byte("/PatternType 1")) {
		t.Error("repeating background did not embed an image pattern")
	}
	pngs, err := html2pdf.ConvertPNG([]byte(html), nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(pngs) != 1 {
		t.Fatalf("%d pages, want 1", len(pngs))
	}
	decoded, err := pngpkg.Decode(bytes.NewReader(pngs[0]))
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := decoded.At(4, 4).RGBA()
	if r < 0x8000 {
		t.Errorf("PNG background pixel = %+v, want red", decoded.At(4, 4))
	}
}

// A thead background that repeats on every page is embedded once.
func TestTheadBackgroundEmbeddedOnce(t *testing.T) {
	dir := t.TempDir()
	font := filepath.Join(dir, "regular.ttf")
	if err := os.WriteFile(font, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	var png bytes.Buffer
	if err := pngpkg.Encode(&png, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bg.png"), png.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr><th style="background-image:url(bg.png)">H</th></tr></thead><tbody>`)
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, `<tr><td style="padding:8px">R%03d</td></tr>`, i)
	}
	b.WriteString(`</tbody></table>`)
	opt := &html2pdf.Options{BaseDir: dir, FontFile: font, PageWidth: 280, PageHeight: 240, Margin: 16}
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte(b.String()), &buf, opt); err != nil {
		t.Fatal(err)
	}
	pdf := buf.Bytes()
	pages := bytes.Count(pdf, []byte("/Type /Page")) - bytes.Count(pdf, []byte("/Type /Pages"))
	if pages < 3 {
		t.Fatalf("pages = %d, want at least 3", pages)
	}
	if n := bytes.Count(pdf, []byte("/Subtype /Image")); n != 1 {
		t.Fatalf("image objects = %d, want 1 across %d pages", n, pages)
	}
	pngs, err := html2pdf.ConvertPNG([]byte(b.String()), opt, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(pngs) != pages {
		t.Fatalf("PNG pages = %d, PDF pages = %d", len(pngs), pages)
	}
}

func TestPageSize(t *testing.T) {
	w, h, err := (&pagesetup.Spec{PageSize: "letter"}).Dimensions(css.Page{})
	if err != nil || w != 612 || h != 792 {
		t.Errorf("letter = %v x %v, %v", w, h, err)
	}
	w, h, _ = (&pagesetup.Spec{PageSize: "A5", PageWidth: 100}).Dimensions(css.Page{})
	if w != 100 || h != 595.28 {
		t.Errorf("explicit width = %v x %v", w, h)
	}
	if _, _, err := (&pagesetup.Spec{PageSize: "B9"}).Dimensions(css.Page{}); err == nil || !strings.Contains(err.Error(), `unknown page size "B9"`) {
		t.Errorf("unknown page size error = %v", err)
	}
}

func TestConvertFileExternalCSS(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("style.css", "p { color: red }")
	in := write("in.html", `<link rel="stylesheet" href="style.css"><link rel="stylesheet" href="http://example.com/x.css"><p>hello</p>`)
	out := filepath.Join(dir, "out.pdf")
	if err := html2pdf.ConvertFile(in, out, &html2pdf.Options{BaseDir: dir}); err != nil {
		t.Fatalf("ConvertFile: %v", err)
	}
	pdf, err := os.ReadFile(out)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("bad output: %v", err)
	}

	bad := write("bad.html", `<link rel="stylesheet" href="missing.css"><p>hello</p>`)
	badOut := filepath.Join(dir, "bad.pdf")
	if err := html2pdf.ConvertFile(bad, badOut, &html2pdf.Options{BaseDir: dir}); err == nil {
		t.Error("ConvertFile with a missing stylesheet succeeded, want error")
	}
	if _, err := os.Stat(badOut); err == nil {
		t.Error("failed conversion left an output file")
	}
}

func TestConvertFrameset(t *testing.T) {
	skipWithoutFonts(t)
	dir := t.TempDir()
	for name, body := range map[string]string{
		"a.html": "<p>left</p>",
		"b.html": "<p>right</p>",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := `<frameset cols="50%,50%"><frame src="a.html"><frame src="b.html"></frameset>`
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte(src), &buf, &html2pdf.Options{BaseDir: dir}); err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Error("output is not a PDF")
	}
}

func TestConvertRepeatThead(t *testing.T) {
	skipWithoutFonts(t)
	var src strings.Builder
	src.WriteString(`<table><thead><tr><th>Heading</th></tr></thead><tbody>`)
	for i := 0; i < 80; i++ {
		src.WriteString(`<tr><td>body row</td></tr>`)
	}
	src.WriteString(`</tbody></table>`)
	var repeated, once bytes.Buffer
	if err := html2pdf.Convert([]byte(src.String()), &repeated, &html2pdf.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := html2pdf.Convert([]byte(src.String()), &once, &html2pdf.Options{NoRepeatThead: true}); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(repeated.Bytes(), []byte("%PDF-")) || bytes.Equal(repeated.Bytes(), once.Bytes()) {
		t.Fatal("expected different PDF output with repeated headings")
	}
}

func TestMarkdownRepeatThead(t *testing.T) {
	skipWithoutFonts(t)
	src := "| Heading |\n|---|\n" + strings.Repeat("| body row |\n", 80)
	var repeated, once bytes.Buffer
	if err := html2pdf.ConvertMarkdown([]byte(src), &repeated, &html2pdf.Options{}); err != nil {
		t.Fatal(err)
	}
	if err := html2pdf.ConvertMarkdown([]byte(src), &once, &html2pdf.Options{NoRepeatThead: true}); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(repeated.Bytes(), once.Bytes()) {
		t.Fatal("Markdown did not pass the repeat option")
	}
}
