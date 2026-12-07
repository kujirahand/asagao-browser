//go:build browser

package viewer

import (
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// viewerMetrics はセッション中の再レイアウト回数・時間と、遅延画像の高速経路／
// 再レイアウト経路の適用回数を記録します（Issue #495 段階D）。
var viewerMetrics struct {
	relayouts     atomic.Int64
	relayoutNanos atomic.Int64
	lazyFastPath  atomic.Int64
	lazyRelayout  atomic.Int64
}

type viewerMetricsSnapshot struct {
	Relayouts    int64
	RelayoutTime time.Duration
	LazyFastPath int64
	LazyRelayout int64
}

func snapshotViewerMetrics() viewerMetricsSnapshot {
	return viewerMetricsSnapshot{
		Relayouts:    viewerMetrics.relayouts.Load(),
		RelayoutTime: time.Duration(viewerMetrics.relayoutNanos.Load()),
		LazyFastPath: viewerMetrics.lazyFastPath.Load(),
		LazyRelayout: viewerMetrics.lazyRelayout.Load(),
	}
}

func resetViewerMetrics() {
	viewerMetrics.relayouts.Store(0)
	viewerMetrics.relayoutNanos.Store(0)
	viewerMetrics.lazyFastPath.Store(0)
	viewerMetrics.lazyRelayout.Store(0)
}

// reportSessionMetrics writes a one-line summary of the session's relayout,
// lazy-image, and image-decode counters to w when at least one counter is
// non-zero (Issue #495 stage D).
func reportSessionMetrics(w io.Writer, r *giobackend.Renderer) {
	vm := snapshotViewerMetrics()
	var img giobackend.ImageStats
	if r != nil {
		img = r.ImageStats()
	}
	if vm == (viewerMetricsSnapshot{}) && img == (giobackend.ImageStats{}) {
		return
	}
	fmt.Fprintf(
		w,
		"asagao: session metrics: relayouts=%d (%s), lazy fast-path=%d, lazy relayout=%d, image decodes: started=%d (async %d), completed=%d, failed=%d, cache hits=%d, misses=%d, evictions=%d (%d px), cached=%d px, decode time=%s\n",
		vm.Relayouts,
		vm.RelayoutTime,
		vm.LazyFastPath,
		vm.LazyRelayout,
		img.DecodeStarted,
		img.DecodeAsyncStarted,
		img.DecodeCompleted,
		img.DecodeFailed,
		img.CacheHits,
		img.CacheMisses,
		img.Evictions,
		img.EvictedPixels,
		img.CurrentPixels,
		img.DecodeTime,
	)
}
