package pdf

import (
	"bytes"
	"compress/zlib"
	"image"
	"image/color"
	"image/png"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/text"
)

func checkStructure(t *testing.T, out []byte) {
	t.Helper()
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Errorf("output does not start with %%PDF-")
	}
	if !bytes.HasSuffix(bytes.TrimSpace(out), []byte("%%EOF")) {
		t.Errorf("output does not end with %%%%EOF")
	}
	i := bytes.LastIndex(out, []byte("startxref\n"))
	if i < 0 {
		t.Fatal("missing startxref")
	}
	rest := strings.Fields(string(out[i+len("startxref\n"):]))
	pos, err := strconv.Atoi(rest[0])
	if err != nil {
		t.Fatalf("bad startxref offset %q: %v", rest[0], err)
	}
	if !bytes.HasPrefix(out[pos:], []byte("xref\n")) {
		t.Errorf("startxref offset %d does not point at the xref table", pos)
	}
}

func TestTextPDF(t *testing.T) {
	fonts, err := text.LoadFonts(nil)
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	var buf bytes.Buffer
	w := NewWriter(&buf)
	f := w.NewFont(fonts.Regular)
	p := w.AddPage(595, 842)
	p.SetFillColor(0.9, 0.9, 0.9)
	p.FillRect(50, 50, 200, 30)
	p.SetFillColor(0, 0, 0)
	p.ShowText(f, 14, 56, 70, "Hello, こんにちは")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	checkStructure(t, out)
	for _, want := range []string{"/Type /Page ", "/Type /Pages", "/Subtype /Type3", "/ToUnicode", "/F0_0"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
}

// contentStreams returns the inflated content of every Flate stream in out.
func contentStreams(out []byte) string {
	var sb strings.Builder
	rest := out
	for {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			break
		}
		rest = rest[i+len("stream\n"):]
		j := bytes.Index(rest, []byte("\nendstream"))
		if j < 0 {
			break
		}
		if zr, err := zlib.NewReader(bytes.NewReader(rest[:j])); err == nil {
			data, _ := io.ReadAll(zr)
			sb.Write(data)
		}
		rest = rest[j:]
	}
	return sb.String()
}

func TestOpaqueColorOmitsExtGState(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	p := w.AddPage(100, 100)
	p.SetFillColor(1, 0, 0)
	p.FillRect(0, 0, 10, 10)
	p.SetStrokeColor(0, 0, 0)
	p.StrokeRect(0, 0, 10, 10, 1)
	p.SetFillColorAlpha(0, 1, 0, 1)
	p.FillRect(10, 10, 10, 10)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if bytes.Contains(out, []byte("ExtGState")) || bytes.Contains(out, []byte("/GS")) {
		t.Fatalf("opaque page emitted an ExtGState:\n%s", out)
	}
	cs := contentStreams(out)
	want := "1 0 0 rg\n0 90 10 10 re f\n0 0 0 RG\n1 w\n0 90 10 10 re S\n0 1 0 rg\n10 80 10 10 re f\n"
	if cs != want {
		t.Fatalf("content stream =\n%s\nwant\n%s", cs, want)
	}
}

func TestFillAndStrokeAlpha(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	p := w.AddPage(100, 100)
	p.SetFillColorAlpha(1, 0, 0, 0.5)
	p.FillRect(0, 0, 10, 10)
	// The same alpha is reused and does not emit another gs.
	p.SetFillColorAlpha(0, 1, 0, 0.5)
	p.FillRect(10, 0, 10, 10)
	p.SetStrokeColorAlpha(0, 0, 1, 0.25)
	p.FillStrokeRect(0, 20, 10, 10, 2)
	// Returning the stroke to opaque emits a CA of 1; the fill alpha stays 0.5.
	p.SetStrokeColor(0, 0, 0)
	p.StrokeRect(20, 20, 10, 10, 1)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	for _, want := range []string{"/Type /ExtGState", "/ca 0.5", "/CA 0.25", "/CA 1", "/ExtGState << /GS0 "} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
	cs := contentStreams(out)
	if strings.Count(cs, " gs\n") != 3 {
		t.Errorf("got %d gs operators, want 3 (one fill alpha, one stroke alpha, one stroke reset):\n%s", strings.Count(cs, " gs\n"), cs)
	}
	if !strings.Contains(cs, "/GS0 gs\n1 0 0 rg\n") || !strings.Contains(cs, "/GS1 gs\n0 0 1 RG\n") || !strings.Contains(cs, "/GS2 gs\n0 0 0 RG\n") {
		t.Errorf("content stream:\n%s", cs)
	}
	// The second fill shares GS0 and must not repeat the gs operator.
	if strings.Count(cs, "/GS0 gs\n") != 1 {
		t.Errorf("fill alpha was not reused:\n%s", cs)
	}
}

func TestAlphaRestoredWithClip(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	p := w.AddPage(100, 100)
	p.SetFillColor(0, 0, 0)
	p.ClipRect(0, 0, 50, 50)
	p.SetFillColorAlpha(1, 0, 0, 0.5)
	p.FillRect(0, 0, 10, 10)
	p.Restore()
	p.SetFillColor(0, 0, 1)
	p.FillRect(10, 10, 10, 10)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if bytes.Contains(out, []byte("/ca 1")) {
		t.Fatalf("clip restore should not need an opaque ExtGState:\n%s", out)
	}
	cs := contentStreams(out)
	want := "0 0 0 rg\nq\n0 50 50 50 re W n\n/GS0 gs\n1 0 0 rg\n0 90 10 10 re f\nQ\n0 0 1 rg\n10 80 10 10 re f\n"
	if cs != want {
		t.Fatalf("content stream =\n%s\nwant\n%s", cs, want)
	}
}

// A fill alpha selected for one element must not leak into an image or a
// repeating background pattern painted after it: both paint with their
// own alpha.
func TestImageAndPatternIgnoreFillAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.Set(0, 0, color.NRGBA{G: 255, A: 255})
	var png1 bytes.Buffer
	if err := png.Encode(&png1, src); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := NewWriter(&buf)
	img, err := w.AddPNGImage(png1.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	p := w.AddPage(200, 200)
	p.SetFillColorAlpha(1, 0, 0, 0.25)
	p.FillRect(0, 0, 50, 50)
	p.DrawImage(img, 60, 0, 20, 20)
	p.SetFillColorAlpha(1, 0, 0, 0.25)
	p.FillRect(0, 60, 50, 50)
	p.DrawBackground(img, 0, 60, 50, 50, [4]float64{}, [4]float64{}, 0, 60, 10, 10, true, true)
	cs := p.buf.String()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if !bytes.Contains(out, []byte("/ca 0.25")) || !bytes.Contains(out, []byte("/ca 1")) {
		t.Fatalf("output lacks the translucent and reset ExtGStates:\n%s", out)
	}
	// DrawImage must select the opaque state (GS1 is /ca 1) right before
	// its q/Do, and the repeating background must do the same right
	// before its q/pattern fill.
	if !strings.Contains(cs, "/GS1 gs\nq ") || !strings.Contains(cs, " Do Q\n") {
		t.Errorf("image is not painted right after the opaque reset:\n%s", cs)
	}
	if !strings.Contains(cs, "/GS1 gs\nq\n/Pattern cs") {
		t.Errorf("pattern fill is not painted right after the opaque reset:\n%s", cs)
	}
}

func TestDrawStyledLine(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf)
	p := w.AddPage(595, 842)
	p.DrawStyledLine(10, 10, 100, 10, 2, "dashed")
	p.DrawStyledLine(10, 20, 100, 20, 2, "dotted")
	p.DrawStyledLine(10, 30, 100, 30, 2, "solid")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	cs := contentStreams(buf.Bytes())
	for _, want := range []string{"[6 4] 0 d", "1 J", "[0 4] 0 d"} {
		if !strings.Contains(cs, want) {
			t.Errorf("content stream lacks %q:\n%s", want, cs)
		}
	}
	if n := strings.Count(cs, " d\n"); n != 2 {
		t.Errorf("got %d dash operators, want 2 (solid line must not set one)", n)
	}
	if strings.Count(cs, "q\n") != strings.Count(cs, "Q\n") {
		t.Errorf("unbalanced q/Q:\n%s", cs)
	}
}

func TestFontChunking(t *testing.T) {
	fonts, err := text.LoadFonts(nil)
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	var buf bytes.Buffer
	w := NewWriter(&buf)
	f := w.NewFont(fonts.Regular)
	p := w.AddPage(595, 842)
	var sb strings.Builder
	for r := rune(0x4E00); r < 0x4E00+300; r++ {
		sb.WriteRune(r)
	}
	p.ShowText(f, 10, 10, 20, sb.String())
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	checkStructure(t, buf.Bytes())
	if !bytes.Contains(buf.Bytes(), []byte("/F0_1")) {
		t.Error("expected a second font chunk /F0_1")
	}
}

func TestPNGImage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.Set(0, 0, color.NRGBA{R: 255, A: 255})
	src.Set(1, 0, color.NRGBA{G: 255, A: 128})
	var png1 bytes.Buffer
	if err := png.Encode(&png1, src); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := NewWriter(&buf)
	img, err := w.AddPNGImage(png1.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	p := w.AddPage(200, 200)
	p.DrawImage(img, 10, 10, 50, 50)
	p.SetStrokeColor(0, 0, 0)
	p.StrokeRect(10, 10, 50, 50, 1)
	p.DrawLine(0, 0, 100, 100, 0.5)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	checkStructure(t, buf.Bytes())
	for _, want := range []string{"/Subtype /Image", "/SMask", "/XObject"} {
		if !bytes.Contains(buf.Bytes(), []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
	if _, err := NewWriter(&bytes.Buffer{}).AddPNGImage([]byte("not a png")); err == nil {
		t.Error("expected error for invalid PNG")
	}
}

func TestBackgroundPattern(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var png1 bytes.Buffer
	if err := png.Encode(&png1, img); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w := NewWriter(&buf)
	im, err := w.AddPNGImage(png1.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	p := w.AddPage(200, 100)
	p.DrawBackground(im, 0, 0, 80, 40, [4]float64{}, [4]float64{}, 10, 10, 20, 10, true, true)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	checkStructure(t, out)
	for _, want := range []string{"/PatternType 1", "/BBox [0 0 20 10]", "/XStep 20", "/YStep 10", "/Matrix [1 0 0 1 10 80]"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}

	buf.Reset()
	w = NewWriter(&buf)
	im, err = w.AddPNGImage(png1.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	p = w.AddPage(200, 100)
	p.DrawBackground(im, 0, 0, 80, 40, [4]float64{4, 4, 4, 4}, [4]float64{4, 4, 4, 4}, 0, 0, 80, 40, false, false)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("/PatternType")) {
		t.Error("no-repeat background should not use a tiling pattern")
	}
	if !bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) {
		t.Error("no-repeat background did not embed the image")
	}
}
