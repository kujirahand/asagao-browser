package raster

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

// patternImage returns a deterministic pseudo-random NRGBA with
// transparent, opaque and translucent pixels, and some rows copied from
// the row above so more than one PNG filter type gets a chance to win.
func patternImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	seed := uint32(12345)
	next := func() uint32 {
		seed = seed*1664525 + 1013904223
		return seed >> 8
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := img.PixOffset(x, y)
			v := next()
			switch {
			case y%7 == 3:
				j := img.PixOffset(x, y-1)
				copy(img.Pix[i:i+4], img.Pix[j:j+4])
			case v%5 == 0:
				// Fully transparent, with stray color bits.
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(v), byte(v>>8), byte(v>>16), 0
			case v%5 == 1:
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(v), byte(v>>8), byte(v>>16), byte(next())
			default:
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(x*3), byte(y*5), byte(v>>8), 255
			}
		}
	}
	return img
}

func decodeNRGBA(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	b := img.Bounds()
	out := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}

func samePixels(t *testing.T, got, want *image.NRGBA) {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds = %v, want %v", got.Bounds(), want.Bounds())
	}
	b := want.Bounds()
	diffs := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if g, w := got.NRGBAAt(x, y), want.NRGBAAt(x, y); g != w {
				if diffs < 10 {
					t.Errorf("pixel (%d,%d) = %v, want %v", x, y, g, w)
				}
				diffs++
			}
		}
	}
	if diffs > 0 {
		t.Fatalf("%d pixels differ", diffs)
	}
}

func encodeStd(t *testing.T, img *image.NRGBA) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPNGStreamMatchesStdEncoder(t *testing.T) {
	const w, h = 37, 50
	img := patternImage(w, h)
	var buf bytes.Buffer
	enc, err := NewPNGStreamEncoder(&buf, w, h)
	if err != nil {
		t.Fatal(err)
	}
	// Uneven bands: 1 row, 3 rows, the rest.
	for _, r := range [][2]int{{0, 1}, {1, 4}, {4, h}} {
		if err := enc.WriteBand(img.SubImage(image.Rect(0, r[0], w, r[1])).(*image.NRGBA)); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	got := decodeNRGBA(t, buf.Bytes())
	samePixels(t, got, decodeNRGBA(t, encodeStd(t, img)))
	samePixels(t, got, img)
}

func TestPNGStreamLargeImageMultipleChunks(t *testing.T) {
	// Noisy enough that the compressed data exceeds one IDAT chunk.
	const w, h = 300, 300
	img := patternImage(w, h)
	var buf bytes.Buffer
	enc, err := NewPNGStreamEncoder(&buf, w, h)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < h; y += 64 {
		if err := enc.WriteBand(img.SubImage(image.Rect(0, y, w, min(y+64, h))).(*image.NRGBA)); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	samePixels(t, decodeNRGBA(t, buf.Bytes()), img)
}

// A SubImage of a larger image has Stride > width*4 and Min != (0, 0).
func TestPNGStreamWideStrideBand(t *testing.T) {
	big := patternImage(120, 80)
	const w, h = 40, 30
	region := image.Rect(25, 10, 25+w, 10+h)
	if sub := big.SubImage(region).(*image.NRGBA); sub.Stride <= w*4 {
		t.Fatalf("stride = %d, want > %d", sub.Stride, w*4)
	}
	want := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			want.SetNRGBA(x, y, big.NRGBAAt(region.Min.X+x, region.Min.Y+y))
		}
	}
	var buf bytes.Buffer
	enc, err := NewPNGStreamEncoder(&buf, w, h)
	if err != nil {
		t.Fatal(err)
	}
	// Two bands, both with the wide stride.
	for _, r := range []image.Rectangle{
		image.Rect(region.Min.X, region.Min.Y, region.Max.X, region.Min.Y+11),
		image.Rect(region.Min.X, region.Min.Y+11, region.Max.X, region.Max.Y),
	} {
		if err := enc.WriteBand(big.SubImage(r).(*image.NRGBA)); err != nil {
			t.Fatal(err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	samePixels(t, decodeNRGBA(t, buf.Bytes()), want)
}

func TestPNGStreamWidthMismatch(t *testing.T) {
	var buf bytes.Buffer
	enc, err := NewPNGStreamEncoder(&buf, 10, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteBand(image.NewNRGBA(image.Rect(0, 0, 9, 2))); err == nil {
		t.Error("WriteBand with a narrower band succeeded, want error")
	}
	if err := enc.Close(); err == nil {
		t.Error("Close after a failed WriteBand succeeded, want error")
	}
}

func TestPNGStreamTooFewRows(t *testing.T) {
	var buf bytes.Buffer
	enc, err := NewPNGStreamEncoder(&buf, 10, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteBand(image.NewNRGBA(image.Rect(0, 0, 10, 3))); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err == nil {
		t.Error("Close with 3 of 4 rows succeeded, want error")
	}
}

func TestPNGStreamTooManyRows(t *testing.T) {
	var buf bytes.Buffer
	enc, err := NewPNGStreamEncoder(&buf, 10, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteBand(image.NewNRGBA(image.Rect(0, 0, 10, 3))); err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteBand(image.NewNRGBA(image.Rect(0, 3, 10, 5))); err == nil {
		t.Error("WriteBand past the height succeeded, want error")
	}
}

func TestPNGStreamInvalidSize(t *testing.T) {
	var buf bytes.Buffer
	if _, err := NewPNGStreamEncoder(&buf, 0, 5); err == nil {
		t.Error("width 0 succeeded, want error")
	}
	if _, err := NewPNGStreamEncoder(&buf, 5, 0); err == nil {
		t.Error("height 0 succeeded, want error")
	}
	if _, err := NewPNGStreamEncoder(&buf, 1<<31, 5); err == nil {
		t.Error("width 2^31 succeeded, want error")
	}
}
