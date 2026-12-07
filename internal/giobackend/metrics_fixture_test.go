package giobackend

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/op"
)

// sekigaharaPNGURI returns a small PNG data URI whose pixels vary with i so
// every image in the fixture gets a distinct cache key.
func sekigaharaPNGURI(tb testing.TB, i int) string {
	tb.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	r := uint8((i*37 + 19) & 0xff)
	g := uint8((i*73 + 53) & 0xff)
	b := uint8((i*131 + 97) & 0xff)
	hi := uint8((i >> 8) & 0xff)
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, color.RGBA{R: r ^ hi, G: g, B: b, A: 0xff})
		}
	}
	img.SetRGBA(0, 0, color.RGBA{
		R: uint8(i & 0xff),
		G: uint8((i >> 8) & 0xff),
		B: uint8((i >> 16) & 0xff),
		A: 0xff,
	})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		tb.Fatalf("png.Encode(%d): %v", i, err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// sekigaharaFixture builds a long HTML document alternating Japanese text
// paragraphs and distinct lazy <img> elements, mimicking an image-heavy article.
func sekigaharaFixture(tb testing.TB, images int) string {
	tb.Helper()
	const para = "慶長五年九月十五日、美濃国不破郡関ヶ原において東西両軍が対峙した。長い本文と多数の画像を交互に含む記事ページのレイアウトおよび非同期画像デコード経路の負荷を再現するためのダミー段落である。複数の行に折り返される程度の文章量を持たせ、帯キャッシュと非同期デコードが実ページに近い間隔で動作するようにしている。"
	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><style>body{margin:0}</style></head><body>`)
	for i := 0; i < images; i++ {
		uri := sekigaharaPNGURI(tb, i)
		fmt.Fprintf(&sb, "<p>%d. %s</p><img src=\"%s\" width=\"120\" height=\"80\" loading=\"lazy\">\n", i+1, para, uri)
	}
	sb.WriteString("</body></html>")
	return sb.String()
}

func writeFixtureHTML(tb testing.TB, html string) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "page.html")
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		tb.Fatal(err)
	}
	return path
}

// layoutFixtureOrSkip lays p out, skipping the test or benchmark when no font
// is available.
func layoutFixtureOrSkip(tb testing.TB, r *Renderer, p *Parsed) *Document {
	tb.Helper()
	doc, err := r.Layout(p)
	if err != nil {
		if strings.Contains(err.Error(), "font") {
			tb.Skipf("Layout unavailable (fonts?): %v", err)
		}
		tb.Fatalf("Layout: %v", err)
	}
	return doc
}

func waitPendingImages(tb testing.TB, doc *Document, page *Page, timeout time.Duration) {
	tb.Helper()
	deadline := time.Now().Add(timeout)
	for {
		doc.RefreshDecodedImages()
		if len(page.pendingImages) == 0 {
			return
		}
		if time.Now().After(deadline) {
			tb.Fatalf("timed out waiting for %d pending images to decode", len(page.pendingImages))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitPendingImagesNotify is waitPendingImages for benchmarks: instead of
// polling on a timer it blocks on the renderer's decode-completion
// notifications, so the measured time is not padded by poll intervals.
func waitPendingImagesNotify(tb testing.TB, r *Renderer, doc *Document, page *Page, timeout time.Duration) {
	tb.Helper()
	done := make(chan struct{}, 64)
	r.SetImageDecodeNotify(func() {
		select {
		case done <- struct{}{}:
		default:
		}
	})
	deadline := time.Now().Add(timeout)
	for {
		doc.RefreshDecodedImages()
		if len(page.pendingImages) == 0 {
			return
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			tb.Fatalf("timed out waiting for %d pending images to decode", len(page.pendingImages))
		}
		select {
		case <-done:
		case <-time.After(remain):
		}
	}
}

func TestImageStatsSekigaharaInvariants(t *testing.T) {
	const imageCount = 12
	html := sekigaharaFixture(t, imageCount)
	p, err := ParseFile(writeFixtureHTML(t, html))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Session.Close() })

	r := NewRenderer()
	r.SetAsyncImages(true)
	doc := layoutFixtureOrSkip(t, r, p)
	if len(doc.Pages) == 0 {
		t.Fatal("Layout returned no pages")
	}
	page := doc.Pages[0]

	var ops op.Ops
	page.Draw(&ops, 0, page.Height)
	waitPendingImages(t, doc, page, 10*time.Second)

	got := r.ImageStats()
	if got.DecodeStarted != imageCount {
		t.Errorf("DecodeStarted = %d, want %d", got.DecodeStarted, imageCount)
	}
	if got.DecodeAsyncStarted != imageCount {
		t.Errorf("DecodeAsyncStarted = %d, want %d", got.DecodeAsyncStarted, imageCount)
	}
	if got.DecodeCompleted != imageCount {
		t.Errorf("DecodeCompleted = %d, want %d", got.DecodeCompleted, imageCount)
	}
	if got.DecodeFailed != 0 {
		t.Errorf("DecodeFailed = %d, want 0", got.DecodeFailed)
	}

	var ops2 op.Ops
	page.Draw(&ops2, 0, page.Height)

	after := r.ImageStats()
	if after.DecodeStarted != imageCount {
		t.Errorf("DecodeStarted after redraw = %d, want %d", after.DecodeStarted, imageCount)
	}
	if after.CacheHits < imageCount {
		t.Errorf("CacheHits after redraw = %d, want >= %d", after.CacheHits, imageCount)
	}
}

func BenchmarkSekigaharaImagePipeline(b *testing.B) {
	html := sekigaharaFixture(b, 40)
	p, err := ParseFile(writeFixtureHTML(b, html))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { p.Session.Close() })

	probe := NewRenderer()
	probe.SetAsyncImages(true)
	layoutFixtureOrSkip(b, probe, p)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := NewRenderer()
		r.SetAsyncImages(true)
		doc := layoutFixtureOrSkip(b, r, p)
		if len(doc.Pages) == 0 {
			b.Fatal("Layout returned no pages")
		}
		page := doc.Pages[0]

		var ops op.Ops
		page.Draw(&ops, 0, page.Height)
		waitPendingImagesNotify(b, r, doc, page, 10*time.Second)

		var ops2 op.Ops
		page.Draw(&ops2, 0, page.Height)
	}
}
