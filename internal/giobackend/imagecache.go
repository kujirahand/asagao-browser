package giobackend

import (
	"container/list"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/op/paint"
)

const (
	// maxCachedImagePixels はラスタ画像キャッシュの上限総ピクセル数です。
	// 4バイト/ピクセルで約 192MB が天井になります。サムネイル中心の実ページでは
	// 数百枚規模を保持でき、フル解像度写真でも数枚は残る水準です。
	maxCachedImagePixels = 48_000_000

	// maxCachedSVGSources は、別サイズでの再ラスタライズ用に保持する SVG 元データの
	// 件数上限です。ページ遷移を重ねても元バイト列が無制限に溜まらないよう、上限を
	// 超えたら挿入順で最も古いエントリから追い出します（FIFO）。
	maxCachedSVGSources = 256

	// maxAsyncImageDecodes は非同期画像デコードの同時実行上限（ワーカー数上限）です。
	maxAsyncImageDecodes = 4
)

// imageState は画像キーごとのデコード状態を表します。
type imageState uint8

const (
	imageLoading imageState = iota + 1
	imageReady
	imageFailed
)

// svgSource caches an SVG's bytes and intrinsic size so repeat
// uses at other display sizes do not re-read the file.
type svgSource struct {
	data []byte
	w, h int
}

type imageJob struct {
	state    imageState
	noRaster bool // true のときはラスタを保持しない完了（SVG 初回用）
	done     chan struct{}
}

type queuedImageJob struct {
	key string
	j   *imageJob
	fn  func() (paint.ImageOp, int, int, error)
}

type cachedRaster struct {
	key    string
	op     paint.ImageOp
	w, h   int
	pixels int64
	elem   *list.Element
}

type imageCacheStats struct {
	decodeStarted      atomic.Int64
	decodeAsyncStarted atomic.Int64
	decodeCompleted    atomic.Int64
	decodeFailed       atomic.Int64
	cacheHits          atomic.Int64
	cacheMisses        atomic.Int64
	evictions          atomic.Int64
	evictedPixels      atomic.Int64
	decodeNanos        atomic.Int64
}

// imageCache は Renderer 配下の全レイアウト・全タブで共有する画像デコードキャッシュです。
// ジョブの重複実行を防ぎ、完了した paint.ImageOp をピクセル総量上限の LRU で保持します。
type imageCache struct {
	mu          sync.Mutex
	maxPixels   int64
	totalPixels int64
	jobs        map[string]*imageJob
	infos       map[string][2]int // base キー -> デコードした画像の原寸
	rasters     map[string]*cachedRaster
	lru         *list.List
	svgSrc      map[string]svgSource
	svgOrder    *list.List // 挿入順（先頭が最古、末尾が最新）のキー列（FIFO 追い出し用）
	queue       []queuedImageJob
	workers     int
	notify      func()
	counters    imageCacheStats
}

func newImageCache(maxPixels int64) *imageCache {
	if maxPixels <= 0 {
		maxPixels = maxCachedImagePixels
	}
	return &imageCache{
		maxPixels: maxPixels,
		jobs:      make(map[string]*imageJob),
		infos:     make(map[string][2]int),
		rasters:   make(map[string]*cachedRaster),
		lru:       list.New(),
		svgSrc:    make(map[string]svgSource),
		svgOrder:  list.New(),
	}
}

func isZeroImageOp(op paint.ImageOp) bool {
	return op.Size() == (image.Point{})
}

func (c *imageCache) setNotify(f func()) {
	c.mu.Lock()
	c.notify = f
	c.mu.Unlock()
}

func (c *imageCache) fireNotify() {
	c.mu.Lock()
	f := c.notify
	c.mu.Unlock()
	if f != nil {
		f()
	}
}

func (c *imageCache) lookup(key string) (paint.ImageOp, int, int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.rasters[key]
	if !ok {
		c.counters.cacheMisses.Add(1)
		return paint.ImageOp{}, 0, 0, false
	}
	c.lru.MoveToFront(r.elem)
	c.counters.cacheHits.Add(1)
	return r.op, r.w, r.h, true
}

// imageInfo は key でデコードした画像の原寸を返します。
// まだデコードしていない key では ok が false になります。
func (c *imageCache) imageInfo(key string) (int, int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	sz, ok := c.infos[key]
	return sz[0], sz[1], ok
}

// setImageInfo は key でデコードした画像の原寸を記録します。
func (c *imageCache) setImageInfo(key string, w, h int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.infos[key] = [2]int{w, h}
}

// forgetNoRasterJob は、ラスタを保持しない完了（noRaster）として
// 登録されたジョブを取り消し、次回の ensure でジョブを再実行できる
// ようにします。縮小版だけがサイズ別キーに保存されているラスタ画像で、
// 後から原寸が必要になったときに使います（SVG の noRaster 登録は
// 呼び出し側が svgSource で判別してから使うこと）。
func (c *imageCache) forgetNoRasterJob(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if j := c.jobs[key]; j != nil && j.state == imageReady && j.noRaster {
		delete(c.jobs, key)
	}
}

func (c *imageCache) jobState(key string) (imageState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	j, ok := c.jobs[key]
	if !ok {
		return 0, false
	}
	return j.state, true
}

func (c *imageCache) ensureSync(key string, job func() (paint.ImageOp, int, int, error)) (paint.ImageOp, int, int, bool) {
	for {
		c.mu.Lock()
		if r, ok := c.rasters[key]; ok {
			c.lru.MoveToFront(r.elem)
			op, w, h := r.op, r.w, r.h
			c.mu.Unlock()
			return op, w, h, true
		}
		if j := c.jobs[key]; j != nil {
			switch j.state {
			case imageReady:
				if j.noRaster {
					c.mu.Unlock()
					return paint.ImageOp{}, 0, 0, true
				}
				// ラスタが LRU で追い出されたので再実行する。
			case imageFailed:
				c.mu.Unlock()
				return paint.ImageOp{}, 0, 0, false
			case imageLoading:
				done := j.done
				c.mu.Unlock()
				<-done
				continue
			}
		}
		j := &imageJob{state: imageLoading, done: make(chan struct{})}
		c.jobs[key] = j
		c.counters.decodeStarted.Add(1)
		c.mu.Unlock()

		start := time.Now()
		op, w, h, err := job()
		c.counters.decodeNanos.Add(time.Since(start).Nanoseconds())
		if !c.finishJob(key, j, op, w, h, err) {
			return paint.ImageOp{}, 0, 0, false
		}
		return op, w, h, true
	}
}

func (c *imageCache) ensureAsync(key string, job func() (paint.ImageOp, int, int, error)) (paint.ImageOp, int, int, bool) {
	c.mu.Lock()
	if r, ok := c.rasters[key]; ok {
		c.lru.MoveToFront(r.elem)
		op, w, h := r.op, r.w, r.h
		c.mu.Unlock()
		return op, w, h, true
	}
	if j := c.jobs[key]; j != nil {
		switch j.state {
		case imageReady:
			if j.noRaster {
				c.mu.Unlock()
				return paint.ImageOp{}, 0, 0, true
			}
			// ラスタが LRU で追い出されたので再実行する。
		case imageLoading, imageFailed:
			c.mu.Unlock()
			return paint.ImageOp{}, 0, 0, false
		}
	}
	j := &imageJob{state: imageLoading, done: make(chan struct{})}
	c.jobs[key] = j
	c.queue = append(c.queue, queuedImageJob{key: key, j: j, fn: job})
	startWorker := false
	if c.workers < maxAsyncImageDecodes {
		c.workers++
		startWorker = true
	}
	c.mu.Unlock()

	if startWorker {
		go c.runWorker()
	}
	return paint.ImageOp{}, 0, 0, false
}

func (c *imageCache) runWorker() {
	for {
		c.mu.Lock()
		if len(c.queue) == 0 {
			c.workers--
			c.mu.Unlock()
			return
		}
		item := c.queue[0]
		c.queue[0] = queuedImageJob{}
		c.queue = c.queue[1:]
		if len(c.queue) == 0 {
			c.queue = nil
		}
		c.mu.Unlock()

		// 「開始」はキュー投入時ではなく実際にデコードが走るここで数える。
		c.counters.decodeStarted.Add(1)
		c.counters.decodeAsyncStarted.Add(1)
		start := time.Now()
		op, w, h, err := item.fn()
		c.counters.decodeNanos.Add(time.Since(start).Nanoseconds())
		c.finishJob(item.key, item.j, op, w, h, err)
		c.fireNotify()
	}
}

func (c *imageCache) finishJob(key string, j *imageJob, op paint.ImageOp, w, h int, err error) bool {
	c.mu.Lock()
	if err != nil {
		j.state = imageFailed
		c.counters.decodeFailed.Add(1)
		close(j.done)
		c.mu.Unlock()
		return false
	}
	j.state = imageReady
	if isZeroImageOp(op) {
		j.noRaster = true
	} else {
		c.putRasterLocked(key, op, w, h)
	}
	c.counters.decodeCompleted.Add(1)
	close(j.done)
	c.mu.Unlock()
	return true
}

func (c *imageCache) putRaster(key string, op paint.ImageOp, w, h int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.putRasterLocked(key, op, w, h)
	if _, exists := c.jobs[key]; !exists {
		done := make(chan struct{})
		close(done)
		c.jobs[key] = &imageJob{state: imageReady, done: done}
	}
}

func (c *imageCache) putRasterLocked(key string, op paint.ImageOp, w, h int) {
	pixels := int64(w) * int64(h)
	if pixels < 0 {
		pixels = 0
	}
	if existing, ok := c.rasters[key]; ok {
		c.totalPixels -= existing.pixels
		existing.op = op
		existing.w = w
		existing.h = h
		existing.pixels = pixels
		c.totalPixels += pixels
		c.lru.MoveToFront(existing.elem)
	} else {
		ent := &cachedRaster{key: key, op: op, w: w, h: h, pixels: pixels}
		ent.elem = c.lru.PushFront(ent)
		c.rasters[key] = ent
		c.totalPixels += pixels
	}
	for c.totalPixels > c.maxPixels && c.lru.Len() > 1 {
		oldest := c.lru.Back()
		ent := oldest.Value.(*cachedRaster)
		c.lru.Remove(oldest)
		delete(c.rasters, ent.key)
		c.totalPixels -= ent.pixels
		c.counters.evictions.Add(1)
		c.counters.evictedPixels.Add(ent.pixels)
	}
}

// svgSource は保持中の SVG 元データを返します。
// 参照しても挿入順は更新しません（LRU ではなく FIFO 追い出し）。
func (c *imageCache) svgSource(key string) (svgSource, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	sv, ok := c.svgSrc[key]
	return sv, ok
}

// putSVGSource は SVG 元データを保持します。件数が上限を超えたときは
// 挿入順で最も古いエントリから FIFO で追い出します。
func (c *imageCache) putSVGSource(key string, sv svgSource) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.svgSrc[key]; exists {
		c.svgSrc[key] = sv
		return
	}
	c.svgSrc[key] = sv
	c.svgOrder.PushBack(key)
	for len(c.svgSrc) > maxCachedSVGSources {
		oldest := c.svgOrder.Front()
		if oldest == nil {
			break
		}
		evKey := oldest.Value.(string)
		c.svgOrder.Remove(oldest)
		delete(c.svgSrc, evKey)
		if j := c.jobs[evKey]; j != nil && j.state == imageReady && j.noRaster {
			delete(c.jobs, evKey)
		}
	}
}
