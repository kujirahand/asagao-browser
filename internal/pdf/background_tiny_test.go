package pdf

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestBackgroundPatternTinyTile(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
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
	p.DrawBackground(im, 0, 0, 80, 40, [4]float64{}, [4]float64{}, 0, 0, 0.01, 1, true, true)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("/PatternType 1")) {
		t.Error("tiny tile produced no pattern")
	}
}
