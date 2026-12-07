package giobackend

import (
	"errors"
	"image"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/op/paint"
)

func testImageOp(w, h int) paint.ImageOp {
	return paint.NewImageOp(image.NewNRGBA(image.Rect(0, 0, w, h)))
}

func TestImageCacheAsyncDedup(t *testing.T) {
	c := newImageCache(maxCachedImagePixels)
	notified := make(chan struct{}, 4)
	c.setNotify(func() { notified <- struct{}{} })

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var calls atomic.Int32
	job := func() (paint.ImageOp, int, int, error) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		return testImageOp(8, 8), 8, 8, nil
	}

	if _, _, _, ok := c.ensureAsync("k", job); ok {
		t.Fatal("first ensureAsync = ready, want not-ready")
	}
	if _, _, _, ok := c.ensureAsync("k", job); ok {
		t.Fatal("second ensureAsync while loading = ready, want not-ready")
	}

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for async job to start")
	}
	if st, ok := c.jobState("k"); !ok || st != imageLoading {
		t.Fatalf("jobState while running = (%v, %v), want (loading, true)", st, ok)
	}

	close(release)
	select {
	case <-notified:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for decode notify")
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("job ran %d times, want 1", got)
	}
	if st, ok := c.jobState("k"); !ok || st != imageReady {
		t.Fatalf("jobState after completion = (%v, %v), want (ready, true)", st, ok)
	}
	if _, w, h, ok := c.lookup("k"); !ok || w != 8 || h != 8 {
		t.Fatalf("lookup = (%d, %d, %v), want (8, 8, true)", w, h, ok)
	}
	if _, w, h, ok := c.ensureAsync("k", job); !ok || w != 8 || h != 8 {
		t.Fatalf("ensureAsync after completion = (%d, %d, %v), want (8, 8, true)", w, h, ok)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("job ran %d times after cached hit, want 1", got)
	}
}

func TestImageCacheSyncDedup(t *testing.T) {
	c := newImageCache(maxCachedImagePixels)

	var calls atomic.Int32
	job := func() (paint.ImageOp, int, int, error) {
		calls.Add(1)
		return testImageOp(4, 6), 4, 6, nil
	}
	if _, w, h, ok := c.ensureSync("a", job); !ok || w != 4 || h != 6 {
		t.Fatalf("first ensureSync = (%d, %d, %v), want (4, 6, true)", w, h, ok)
	}
	if _, w, h, ok := c.ensureSync("a", job); !ok || w != 4 || h != 6 {
		t.Fatalf("second ensureSync = (%d, %d, %v), want (4, 6, true)", w, h, ok)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("sequential ensureSync ran job %d times, want 1", got)
	}

	var concCalls atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	concJob := func() (paint.ImageOp, int, int, error) {
		if concCalls.Add(1) == 1 {
			close(entered)
		}
		<-release
		return testImageOp(10, 5), 10, 5, nil
	}

	const n = 8
	type result struct {
		w, h int
		ok   bool
	}
	results := make([]result, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, w, h, ok := c.ensureSync("b", concJob)
			results[idx] = result{w: w, h: h, ok: ok}
		}(i)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for concurrent ensureSync job")
	}
	time.Sleep(10 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := concCalls.Load(); got != 1 {
		t.Fatalf("concurrent ensureSync ran job %d times, want 1", got)
	}
	for i, r := range results {
		if !r.ok || r.w != 10 || r.h != 5 {
			t.Errorf("goroutine %d got (%d, %d, %v), want (10, 5, true)", i, r.w, r.h, r.ok)
		}
	}
}

func TestImageCacheFailure(t *testing.T) {
	c := newImageCache(maxCachedImagePixels)

	var calls atomic.Int32
	failJob := func() (paint.ImageOp, int, int, error) {
		calls.Add(1)
		return paint.ImageOp{}, 0, 0, errors.New("decode failed")
	}
	if _, _, _, ok := c.ensureSync("bad", failJob); ok {
		t.Fatal("ensureSync on failing job = true, want false")
	}
	if st, ok := c.jobState("bad"); !ok || st != imageFailed {
		t.Fatalf("jobState = (%v, %v), want (failed, true)", st, ok)
	}
	if _, _, _, ok := c.ensureSync("bad", failJob); ok {
		t.Fatal("repeat ensureSync on failed key = true, want false")
	}
	if _, _, _, ok := c.ensureAsync("bad", failJob); ok {
		t.Fatal("ensureAsync on failed key = true, want false")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("failed job ran %d times, want 1", got)
	}

	notified := make(chan struct{}, 2)
	c.setNotify(func() { notified <- struct{}{} })
	var asyncCalls atomic.Int32
	asyncFail := func() (paint.ImageOp, int, int, error) {
		asyncCalls.Add(1)
		return paint.ImageOp{}, 0, 0, errors.New("async fail")
	}
	if _, _, _, ok := c.ensureAsync("bad-async", asyncFail); ok {
		t.Fatal("ensureAsync on new failing job = true, want false")
	}
	select {
	case <-notified:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for notify on failed async job")
	}
	if st, ok := c.jobState("bad-async"); !ok || st != imageFailed {
		t.Fatalf("async failed jobState = (%v, %v), want (failed, true)", st, ok)
	}
	if _, _, _, ok := c.ensureAsync("bad-async", asyncFail); ok {
		t.Fatal("repeat ensureAsync on failed key = true, want false")
	}
	if got := asyncCalls.Load(); got != 1 {
		t.Fatalf("async failed job ran %d times, want 1", got)
	}
}

func TestImageCacheLRU(t *testing.T) {
	c := newImageCache(100)
	c.putRaster("A", testImageOp(8, 8), 8, 8)
	c.putRaster("B", testImageOp(8, 8), 8, 8)
	if _, _, _, ok := c.lookup("A"); ok {
		t.Error("A should have been evicted when B pushed total over 100 pixels")
	}
	if _, w, h, ok := c.lookup("B"); !ok || w != 8 || h != 8 {
		t.Errorf("B lookup = (%d, %d, %v), want (8, 8, true)", w, h, ok)
	}

	// 150 ピクセル上限なら 8x8（64px）を 2 枚保持でき、3 枚目で最も古い 1 枚が追い出される。
	c2 := newImageCache(150)
	c2.putRaster("A", testImageOp(8, 8), 8, 8)
	c2.putRaster("B", testImageOp(8, 8), 8, 8)
	if _, _, _, ok := c2.lookup("A"); !ok {
		t.Fatal("A should be present before touch")
	}
	c2.putRaster("C", testImageOp(8, 8), 8, 8)
	if _, _, _, ok := c2.lookup("B"); ok {
		t.Error("B should have been evicted after touching A and inserting C")
	}
	if _, _, _, ok := c2.lookup("A"); !ok {
		t.Error("A should remain cached after touch")
	}
	if _, _, _, ok := c2.lookup("C"); !ok {
		t.Error("C should remain cached")
	}
}

func TestImageCacheAsyncWorkerLimit(t *testing.T) {
	c := newImageCache(maxCachedImagePixels)
	const total = 16
	notified := make(chan struct{}, total+4)
	c.setNotify(func() { notified <- struct{}{} })

	started := make(chan struct{}, total)
	release := make(chan struct{})
	var active, maxActive, calls atomic.Int32
	job := func() (paint.ImageOp, int, int, error) {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		calls.Add(1)
		started <- struct{}{}
		<-release
		active.Add(-1)
		return testImageOp(4, 4), 4, 4, nil
	}

	for i := range total {
		key := "k" + strconv.Itoa(i)
		if _, _, _, ok := c.ensureAsync(key, job); ok {
			t.Fatalf("ensureAsync(%q) = ready, want not-ready", key)
		}
	}

	for range maxAsyncImageDecodes {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for worker goroutines to start")
		}
	}

	c.mu.Lock()
	workers := c.workers
	queued := len(c.queue)
	c.mu.Unlock()
	if workers != maxAsyncImageDecodes {
		t.Fatalf("workers while saturated = %d, want %d", workers, maxAsyncImageDecodes)
	}
	if queued != total-maxAsyncImageDecodes {
		t.Fatalf("queue len while saturated = %d, want %d", queued, total-maxAsyncImageDecodes)
	}
	if got := maxActive.Load(); got != maxAsyncImageDecodes {
		t.Fatalf("max concurrent jobs while blocked = %d, want %d", got, maxAsyncImageDecodes)
	}

	close(release)
	for i := range total {
		select {
		case <-notified:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for notification %d/%d", i+1, total)
		}
	}

	if got := calls.Load(); got != total {
		t.Fatalf("total job runs = %d, want %d", got, total)
	}
	if got := maxActive.Load(); got > maxAsyncImageDecodes {
		t.Fatalf("peak concurrency = %d, exceeds limit %d", got, maxAsyncImageDecodes)
	}
	for i := range total {
		key := "k" + strconv.Itoa(i)
		if _, w, h, ok := c.lookup(key); !ok || w != 4 || h != 4 {
			t.Errorf("lookup(%q) = (%d, %d, %v), want (4, 4, true)", key, w, h, ok)
		}
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		w := c.workers
		c.mu.Unlock()
		if w == 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.mu.Lock()
	remainingWorkers := c.workers
	c.mu.Unlock()
	if remainingWorkers != 0 {
		t.Fatalf("workers after drain = %d, want 0", remainingWorkers)
	}

	if _, _, _, ok := c.ensureAsync("after-drain", func() (paint.ImageOp, int, int, error) {
		return testImageOp(2, 2), 2, 2, nil
	}); ok {
		t.Fatal("ensureAsync(after-drain) = ready, want not-ready")
	}
	select {
	case <-notified:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for job after worker drain")
	}
	if _, w, h, ok := c.lookup("after-drain"); !ok || w != 2 || h != 2 {
		t.Fatalf("lookup(after-drain) = (%d, %d, %v), want (2, 2, true)", w, h, ok)
	}
}

func TestImageCacheSVGSourceFIFO(t *testing.T) {
	c := newImageCache(maxCachedImagePixels)
	for i := range maxCachedSVGSources {
		key := "svg-" + strconv.Itoa(i)
		c.putSVGSource(key, svgSource{data: []byte(key), w: i + 1, h: 10})
	}

	// 最古エントリを参照しても FIFO なので追い出し順序は変わらない。
	if sv, ok := c.svgSource("svg-0"); !ok || sv.w != 1 {
		t.Fatalf("svgSource(svg-0) = (%+v, %v), want w=1", sv, ok)
	}

	c.putSVGSource("svg-new-1", svgSource{data: []byte("new1"), w: 100, h: 20})
	c.putSVGSource("svg-new-2", svgSource{data: []byte("new2"), w: 200, h: 20})

	if _, ok := c.svgSource("svg-0"); ok {
		t.Error("svg-0 should have been evicted (FIFO)")
	}
	if _, ok := c.svgSource("svg-1"); ok {
		t.Error("svg-1 should have been evicted (FIFO)")
	}
	if sv, ok := c.svgSource("svg-2"); !ok || sv.w != 3 {
		t.Errorf("svgSource(svg-2) = (%+v, %v), want w=3", sv, ok)
	}
	if sv, ok := c.svgSource("svg-new-1"); !ok || sv.w != 100 {
		t.Errorf("svgSource(svg-new-1) = (%+v, %v), want w=100", sv, ok)
	}
	if sv, ok := c.svgSource("svg-new-2"); !ok || sv.w != 200 {
		t.Errorf("svgSource(svg-new-2) = (%+v, %v), want w=200", sv, ok)
	}

	// 既存キーの上書きでは件数が増えず他のエントリを追い出さない。
	c.putSVGSource("svg-2", svgSource{data: []byte("updated"), w: 999, h: 30})
	if sv, ok := c.svgSource("svg-2"); !ok || sv.w != 999 {
		t.Errorf("updated svgSource(svg-2) = (%+v, %v), want w=999", sv, ok)
	}
	if len(c.svgSrc) != maxCachedSVGSources {
		t.Errorf("len(svgSrc) = %d, want %d", len(c.svgSrc), maxCachedSVGSources)
	}
}
