package giobackend

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRasterTargetSize(t *testing.T) {
	cases := []struct {
		hintW, hintH float64
		wantW, wantH int
	}{
		{100, 75, 266, 200},    // 100pt -> 100*96/72*2 = 266.6 -> 266
		{300, 225, 800, 600},   // ちょうど原寸と同じ目標
		{2000, 100, 2048, 266}, // 1辺は 2048 で頭打ち
		{0, 100, 0, 0},         // hint 無しは従来どおり原寸
		{100, 0, 0, 0},         //
		{-10, 100, 0, 0},       // 負の hint も無効
		{0.1, 0.1, 1, 1},       // 極小でも 1px は確保する
	}
	for _, c := range cases {
		if w, h := rasterTargetSize(c.hintW, c.hintH); w != c.wantW || h != c.wantH {
			t.Errorf("rasterTargetSize(%v, %v) = (%d, %d), want (%d, %d)",
				c.hintW, c.hintH, w, h, c.wantW, c.wantH)
		}
	}
}

func TestResizeRasterImageDownscale(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 800, 600))
	for y := 0; y < 600; y++ {
		for x := 0; x < 800; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	out := resizeRasterImage(src, 266, 200)
	if b := out.Bounds(); b.Dx() != 266 || b.Dy() != 200 {
		t.Fatalf("resized size = %v, want 266x200", b)
	}
	r, g, b, a := out.At(133, 100).RGBA()
	want := color.NRGBA{R: 200, G: 30, B: 30, A: 255}
	wr, wg, wb, wa := want.RGBA()
	if r != wr || g != wg || b != wb || a != wa {
		t.Fatalf("resized center pixel = (%d,%d,%d,%d), want (%d,%d,%d,%d)",
			r, g, b, a, wr, wg, wb, wa)
	}
}

func TestResizeRasterImageKeepsAspectAndNeverUpscales(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 800, 400))
	// 片方だけ超える場合はアスペクト維持で両方縮む。
	out := resizeRasterImage(src, 200, 200)
	if b := out.Bounds(); b.Dx() != 200 || b.Dy() != 100 {
		t.Fatalf("resized size = %v, want 200x100", b)
	}
	// 目標以下なら同じ画像をそのまま返す（拡大も再サンプリングもしない）。
	if got := resizeRasterImage(src, 800, 400); got != src {
		t.Fatalf("resize at intrinsic size returned a copy, want src itself")
	}
	if got := resizeRasterImage(src, 1600, 800); got != src {
		t.Fatalf("resize above intrinsic size returned a copy, want src itself")
	}
	if got := resizeRasterImage(src, 0, 0); got != src {
		t.Fatalf("resize with no target returned a copy, want src itself")
	}
}

// writeTestPNG は w x h の単色 PNG を dir/name に書きます。
func writeTestPNG(t testing.TB, dir, name string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 10, G: 120, B: 200, A: 255})
		}
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestLoadImageOpDownscalesRasterToDisplaySize(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, dir, "big.png", 800, 600)
	b := &builder{rootDir: dir}
	cache := b.imgCache()

	// 小さい表示（100x75pt）では目標寸法 266x200 に縮小して保持する。
	_, w, h, ok := b.loadImageOp("big.png", dir, 100, 75, nil)
	if !ok || w != 266 || h != 200 {
		t.Fatalf("loadImageOp small hint = (%d, %d, %v), want (266, 200, true)", w, h, ok)
	}
	if got := cache.counters.decodeStarted.Load(); got != 1 {
		t.Fatalf("decodeStarted = %d, want 1", got)
	}

	// 同じ表示サイズではキャッシュヒットし、再デコードしない。
	_, w, h, ok = b.loadImageOp("big.png", dir, 100, 75, nil)
	if !ok || w != 266 || h != 200 {
		t.Fatalf("loadImageOp cached = (%d, %d, %v), want (266, 200, true)", w, h, ok)
	}
	if got := cache.counters.decodeStarted.Load(); got != 1 {
		t.Fatalf("decodeStarted after hit = %d, want 1", got)
	}

	// 大きい表示（300x225pt、目標 800x600）では小さい縮小結果を
	// 使い回さず、原寸でデコードし直す。
	_, w, h, ok = b.loadImageOp("big.png", dir, 300, 225, nil)
	if !ok || w != 800 || h != 600 {
		t.Fatalf("loadImageOp large hint = (%d, %d, %v), want (800, 600, true)", w, h, ok)
	}
	if got := cache.counters.decodeStarted.Load(); got != 2 {
		t.Fatalf("decodeStarted after large hint = %d, want 2", got)
	}

	// hint 無しは従来どおり base キーで原寸。
	_, w, h, ok = b.loadImageOp("big.png", dir, 0, 0, nil)
	if !ok || w != 800 || h != 600 {
		t.Fatalf("loadImageOp no hint = (%d, %d, %v), want (800, 600, true)", w, h, ok)
	}
}

// BenchmarkLoadImageOpBigPhotoSmallDisplay は 4000x3000 の写真を
// 200x150pt で表示するときの読み込み（デコード＋縮小）を測ります。
// 変更前は原寸 12,000,000 px を保持していましたが、変更後は
// 533x400 = 213,200 px の保持になります。
func BenchmarkLoadImageOpBigPhotoSmallDisplay(b *testing.B) {
	dir := b.TempDir()
	writeTestPNG(b, dir, "big.png", 4000, 3000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bb := &builder{rootDir: dir}
		if _, w, h, ok := bb.loadImageOp("big.png", dir, 200, 150, nil); !ok || w != 533 || h != 400 {
			b.Fatalf("loadImageOp = (%d, %d, %v), want (533, 400, true)", w, h, ok)
		}
	}
}

// TestLoadImageOpAsyncTwoSizes は、非同期デコード中に異なる表示サイズの
// 要求が重なっても、それぞれのサイズで収束することを確認します。
// 小さい方のジョブが先に終わって縮小版だけが置かれた後、大きい方の
// 要求は noRaster 登録を取り消して原寸をデコードし直します。
func TestLoadImageOpAsyncTwoSizes(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, dir, "big.png", 800, 600)
	b := &builder{rootDir: dir, async: true}

	if _, _, _, ok := b.loadImageOp("big.png", dir, 100, 75, nil); ok {
		t.Fatal("first async loadImageOp = ready, want not-ready")
	}
	if _, _, _, ok := b.loadImageOp("big.png", dir, 300, 225, nil); ok {
		t.Fatal("second async loadImageOp = ready, want not-ready")
	}

	want := map[[2]float64][2]int{
		{100, 75}:  {266, 200},
		{300, 225}: {800, 600},
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(want) > 0 {
		for hint, size := range want {
			if _, w, h, ok := b.loadImageOp("big.png", dir, hint[0], hint[1], nil); ok {
				if w != size[0] || h != size[1] {
					t.Fatalf("async loadImageOp hint %v = (%d, %d), want (%d, %d)",
						hint, w, h, size[0], size[1])
				}
				delete(want, hint)
			}
		}
		if len(want) > 0 {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for async decodes, remaining: %v", want)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestLoadImageOpAsyncDownscalePendingKey(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, dir, "big.png", 800, 600)
	b := &builder{rootDir: dir, async: true}

	sink := &pendingSink{}
	if _, _, _, ok := b.loadImageOp("big.png", dir, 100, 75, sink); ok {
		t.Fatal("first async loadImageOp = ready, want not-ready")
	}
	// 初回ジョブの pending は従来どおり base キーで記録されること
	// （縮小版はサイズ別キーに置かれるが、ジョブの追跡は base）。
	wantKey := b.imageKey("big.png", dir)
	if len(sink.keys) != 1 || sink.keys[0] != wantKey {
		t.Fatalf("pending keys = %v, want [%q]", sink.keys, wantKey)
	}

	// ジョブ完了後は縮小サイズで引けること。
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, w, h, ok := b.loadImageOp("big.png", dir, 100, 75, nil); ok {
			if w != 266 || h != 200 {
				t.Fatalf("async loadImageOp = (%d, %d), want (266, 200)", w, h)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for async decode")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
