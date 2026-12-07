package giobackend

import "github.com/kujirahand/asagao-browser/internal/layout"

// RefreshDecodedImages checks images that were still decoding when a band was
// recorded (Issue #495 stage B). For each key whose decode is now ready, it
// drops the affected bands from the band cache so the next Draw re-records
// them with the decoded image, removes the key from pendingImages, and counts
// it. Keys that failed or have no job entry (e.g. evicted) are removed from
// pendingImages without dropping bands; keys still loading remain pending.
//
// Like ApplyLoadedImage, Document's bands and pendingImages are owned by the
// drawing goroutine: call this from the viewer's frame loop on the same
// goroutine as Draw.
func (d *Document) RefreshDecodedImages() int {
	if d == nil {
		return 0
	}
	invalidated := 0
	for _, page := range d.Pages {
		if page == nil || page.builder == nil || len(page.pendingImages) == 0 {
			continue
		}
		cache := page.builder.imgCache()
		for key, bands := range page.pendingImages {
			st, ok := cache.jobState(key)
			if !ok || st == imageFailed {
				delete(page.pendingImages, key)
				continue
			}
			if st == imageLoading {
				continue
			}
			// imageReady: この画像を含んでいた帯を無効化して次回 Draw で再記録させる。
			for idx := range bands {
				delete(page.bands, idx)
			}
			delete(page.pendingImages, key)
			invalidated++
		}
	}
	return invalidated
}

// PrefetchImages starts asynchronous decoding for image and background-image
// items whose Y range intersects [minY, maxY] (in page points), without
// registering them as pending bands. It is a no-op for synchronous documents
// and when [minY, maxY] is already covered by previously prefetched ranges.
// It returns the number of image items whose decode was triggered or checked.
//
// The Y range is in each page's own coordinates. The only caller that
// enables asynchronous decoding is the viewer, whose documents are a single
// continuous page, so a document-wide remembered range is sufficient there.
//
// Call this from the viewer's frame loop on the same goroutine as Draw.
func (d *Document) PrefetchImages(minY, maxY float64) int {
	if d == nil || len(d.Pages) == 0 || maxY <= minY {
		return 0
	}
	hasAsync := false
	for _, page := range d.Pages {
		if page != nil && page.builder != nil && page.builder.async {
			hasAsync = true
			break
		}
	}
	if !hasAsync {
		return 0
	}
	if d.prefetchSet && minY >= d.prefetchLo && maxY <= d.prefetchHi {
		return 0
	}
	if !d.prefetchSet {
		d.prefetchLo = minY
		d.prefetchHi = maxY
		d.prefetchSet = true
	} else {
		d.prefetchLo = min(d.prefetchLo, minY)
		d.prefetchHi = max(d.prefetchHi, maxY)
	}

	started := 0
	for _, page := range d.Pages {
		if page == nil || page.builder == nil || !page.builder.async {
			continue
		}
		b := page.builder
		for _, it := range page.items {
			switch it := it.(type) {
			case layout.ImageItem:
				yMin, yMax, ok := itemYRange(it)
				if !ok || yMax < minY || yMin > maxY {
					continue
				}
				b.loadImageOp(it.Src, it.Dir, it.W, it.H, nil)
				started++
			case layout.BackgroundImageItem:
				yMin, yMax, ok := itemYRange(it)
				if !ok || yMax < minY || yMin > maxY {
					continue
				}
				b.loadImageOp(it.Src, it.Dir, it.TileW, it.TileH, nil)
				started++
			}
		}
	}
	return started
}
