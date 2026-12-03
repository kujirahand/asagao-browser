package tests

import (
	"bytes"
	"image/color"
	pngpkg "image/png"
	"os"
	"path/filepath"
	"testing"

	html2pdf "github.com/kujirahand/asagao-browser"
	"golang.org/x/image/font/gofont/goregular"
)

func testFontOpts(t *testing.T) *html2pdf.Options {
	t.Helper()
	path := filepath.Join(t.TempDir(), "regular.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0o600); err != nil {
		t.Fatal(err)
	}
	return &html2pdf.Options{FontFile: path}
}

func TestOpaqueDocumentOmitsExtGState(t *testing.T) {
	opt := testFontOpts(t)
	for _, html := range []string{
		`<p style="color:#112233;background:#eeeeee;border:1px solid #333333;text-decoration:underline">Hi</p>`,
		`<p style="color:#ff0000ff;background:#00ff00ff">Hi</p>`,
		`<div style="background:#f00f;border:1px solid #00f"></div>`,
		`<p>Hi</p>`,
	} {
		var buf bytes.Buffer
		if err := html2pdf.Convert([]byte(html), &buf, opt); err != nil {
			t.Fatalf("Convert(%s): %v", html, err)
		}
		if bytes.Contains(buf.Bytes(), []byte("ExtGState")) {
			t.Fatalf("opaque document emitted an ExtGState: %s", html)
		}
	}
}

func TestAlphaReachesPDF(t *testing.T) {
	opt := testFontOpts(t)
	var warns []html2pdf.Warning
	opt.OnWarning = func(w html2pdf.Warning) { warns = append(warns, w) }
	html := `<p style="color:rgba(255,0,0,0.5);background:#0000ff80;border:3px solid rgb(0 128 0 / 25%);text-decoration:underline">Hi</p>`
	var buf bytes.Buffer
	if err := html2pdf.Convert([]byte(html), &buf, opt); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	for _, want := range []string{"/ExtGState", "/ca 0.5 ", "/ca 0.502", "/CA 0.25", "/CA 0.5 "} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("PDF lacks %q", want)
		}
	}
	for _, w := range warns {
		if bytes.Contains([]byte(w.Message), []byte("rgba")) || bytes.Contains([]byte(w.Message), []byte("#0000ff80")) {
			t.Errorf("alpha color was reported unsupported: %s", w.Message)
		}
	}
}

func TestAlphaCompositesInPNG(t *testing.T) {
	opt := testFontOpts(t)
	html := `<body style="margin:0"><div style="background-color:#0000ff;width:80px;padding:10px"><div style="background-color:rgba(255,0,0,0.5);width:40px;padding-top:20px"></div></div></body>`
	pages, err := html2pdf.ConvertPNG([]byte(html), opt, 2)
	if err != nil {
		t.Fatal(err)
	}
	img, err := pngpkg.Decode(bytes.NewReader(pages[0]))
	if err != nil {
		t.Fatal(err)
	}
	at := func(x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	}
	// Outer padding is pure blue. The inner box is 50% red over that blue.
	if got := at(4, 4); got != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("padding pixel = %v, want blue", got)
	}
	got := at(20, 20)
	if got.G != 0 || got.A != 255 || got.R < 120 || got.R > 135 || got.B < 120 || got.B > 135 {
		t.Errorf("composited pixel = %v, want about {128, 0, 127, 255}", got)
	}
}
