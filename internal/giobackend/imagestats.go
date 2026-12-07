package giobackend

import "time"

// ImageStats holds a snapshot of the image decode and cache counters
// collected by a Renderer's shared image cache (Issue #495 stage D).
// The snapshot is best-effort: each counter is read individually, so
// values may straddle a decode or eviction that lands mid-read.
type ImageStats struct {
	DecodeStarted      int64
	DecodeAsyncStarted int64
	DecodeCompleted    int64
	DecodeFailed       int64
	CacheHits          int64
	CacheMisses        int64
	Evictions          int64
	EvictedPixels      int64
	CurrentPixels      int64
	DecodeTime         time.Duration
}

func (c *imageCache) stats() ImageStats {
	c.mu.Lock()
	curPixels := c.totalPixels
	c.mu.Unlock()
	return ImageStats{
		DecodeStarted:      c.counters.decodeStarted.Load(),
		DecodeAsyncStarted: c.counters.decodeAsyncStarted.Load(),
		DecodeCompleted:    c.counters.decodeCompleted.Load(),
		DecodeFailed:       c.counters.decodeFailed.Load(),
		CacheHits:          c.counters.cacheHits.Load(),
		CacheMisses:        c.counters.cacheMisses.Load(),
		Evictions:          c.counters.evictions.Load(),
		EvictedPixels:      c.counters.evictedPixels.Load(),
		CurrentPixels:      curPixels,
		DecodeTime:         time.Duration(c.counters.decodeNanos.Load()),
	}
}

// ImageStats returns a snapshot of the shared image cache counters
// across all layouts performed by this Renderer so far (Issue #495 stage D).
func (r *Renderer) ImageStats() ImageStats {
	return r.imageCache().stats()
}
