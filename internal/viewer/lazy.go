//go:build browser

package viewer

import (
	"fmt"
	"sort"
	"sync"

	"gioui.org/layout"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// lazyPreloadScreens is how many viewport heights beyond the visible
// range a lazy image may be and still be fetched.
const lazyPreloadScreens = 2.0

// maxLazyInFlight caps how many lazy downloads run at once. The
// initial load limits subresource fetches with a semaphore of 8;
// lazy fetches get a tighter cap because they compete with
// scrolling, and the stage-B image decoder pool is also 4 wide,
// so fetch and decode stay balanced instead of flooding the
// connection and CPU when an image-dense region scrolls in.
const maxLazyInFlight = 4

type lazyResult struct {
	url, name string
	err       error
}

// lazyTracker tracks the deferred images of one loaded page.
type lazyTracker struct {
	fetch    func(string) (string, error)
	pending  map[*dom.Node]string // img node -> absolute URL
	order    []*dom.Node
	inFlight map[string]bool
	queue    []string        // URLs waiting for a free slot, in start order
	queued   map[string]bool // membership set for queue
	failed   map[string]bool
	version  uint64 // bumped on every state change
	// Memo of the last due() scan so identical frames skip scanning.
	dueValid   bool
	dueTop     float64
	dueBottom  float64
	dueVersion uint64
	dueBoxes   int
	ch         chan lazyResult
	// notify, when set, runs after a fetch goroutine delivers its
	// result, so the owner can request a redraw: without it a
	// finished download only becomes visible at the next unrelated
	// frame.
	notify func()
}

// newLazyTracker scans doc for <img data-asagao-lazy-src="...">
// elements and returns a tracker for them. Only URLs listed in
// deferred (the ones netload actually deferred for this page) are
// tracked: a page can carry the attribute in its own markup, and
// such an image was not deferred. fetch may be nil, in which case
// the tracker never starts a download.
func newLazyTracker(doc *dom.Document, deferred []string, fetch func(string) (string, error)) *lazyTracker {
	allowed := make(map[string]bool, len(deferred))
	for _, u := range deferred {
		allowed[u] = true
	}
	t := &lazyTracker{
		fetch:    fetch,
		pending:  make(map[*dom.Node]string),
		inFlight: make(map[string]bool),
		queued:   make(map[string]bool),
		failed:   make(map[string]bool),
		ch:       make(chan lazyResult, 1),
	}
	if doc == nil || doc.Body == nil {
		return t
	}
	defer func() {
		// Size the result channel for the page's image count, so a
		// burst of finished downloads never blocks a fetch goroutine.
		if len(t.pending) > 1 {
			t.ch = make(chan lazyResult, len(t.pending))
		}
	}()

	root := doc.Body
	for root.Parent != nil {
		root = root.Parent
	}

	var walk func(*dom.Node)
	walk = func(node *dom.Node) {
		if node == nil {
			return
		}
		if node.Tag == "img" {
			if url := node.Attr["data-asagao-lazy-src"]; url != "" && allowed[url] {
				t.pending[node] = url
				t.order = append(t.order, node)
			}
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return t
}

// pendingCount returns how many img nodes still wait for their image.
func (t *lazyTracker) pendingCount() int {
	return len(t.pending)
}

// touch records a tracker state mutation so the next due() call
// rescans instead of reusing a stale memo.
func (t *lazyTracker) touch() {
	t.version++
}

// invalidateDue drops the due() scan memo. The browserState calls
// it whenever the element boxes are rebuilt (a relayout can move
// images into the visible range without any tracker state change,
// and the memo key only counts the boxes, not their contents).
func (t *lazyTracker) invalidateDue() {
	t.dueValid = false
}

// hasPending reports whether at least one pending node still
// references url.
func (t *lazyTracker) hasPending(url string) bool {
	for _, pendingURL := range t.pending {
		if pendingURL == url {
			return true
		}
	}
	return false
}

// removeFromQueue deletes url from the pending queue if present.
func (t *lazyTracker) removeFromQueue(url string) {
	if !t.queued[url] {
		return
	}
	delete(t.queued, url)
	kept := t.queue[:0]
	for _, u := range t.queue {
		if u != url {
			kept = append(kept, u)
		}
	}
	for i := len(kept); i < len(t.queue); i++ {
		t.queue[i] = ""
	}
	t.queue = kept
	if len(t.queue) == 0 {
		t.queue = nil
	}
}

// due returns the unique URLs that should start downloading now:
// a URL qualifies when at least one pending node's box intersects
// [top-margin, bottom+margin], where margin is lazyPreloadScreens
// times the viewport height (bottom-top). URLs in flight, queued,
// or failed are excluded. Boxes for other nodes are ignored.
//
// Qualifying URLs are ordered by their smallest distance to the
// visible range [top, bottom] (0 when intersecting); ties keep the
// order in which the URLs first appear in the boxes slice.
//
// Repeated calls with the same [top, bottom], box count, and
// tracker state return nil without rescanning. Queued URLs are
// started by pump independently of scans, so skipping a scan
// never strands the queue.
func (t *lazyTracker) due(boxes []giobackend.ElementBox, top, bottom float64) []string {
	if t.dueValid && t.dueTop == top && t.dueBottom == bottom && t.dueVersion == t.version && t.dueBoxes == len(boxes) {
		return nil
	}

	margin := lazyPreloadScreens * (bottom - top)
	minY := top - margin
	maxY := bottom + margin

	type candidate struct {
		url  string
		dist float64
	}
	index := make(map[string]int)
	var candidates []candidate

	for _, box := range boxes {
		url, ok := t.pending[box.Node]
		if !ok || t.inFlight[url] || t.failed[url] || t.queued[url] {
			continue
		}
		if box.Y+box.H < minY || box.Y > maxY {
			continue
		}
		var dist float64
		if box.Y+box.H < top {
			dist = top - (box.Y + box.H)
		} else if box.Y > bottom {
			dist = box.Y - bottom
		}
		if idx, exists := index[url]; exists {
			if dist < candidates[idx].dist {
				candidates[idx].dist = dist
			}
			continue
		}
		index[url] = len(candidates)
		candidates = append(candidates, candidate{url: url, dist: dist})
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].dist < candidates[j].dist
	})

	t.dueValid = true
	t.dueTop = top
	t.dueBottom = bottom
	t.dueVersion = t.version
	t.dueBoxes = len(boxes)

	if len(candidates) == 0 {
		return nil
	}
	urls := make([]string, len(candidates))
	for i, c := range candidates {
		urls[i] = c.url
	}
	return urls
}

// start enqueues each qualifying URL and pumps up to maxLazyInFlight
// concurrent downloads, each running in its own goroutine and
// delivering a lazyResult on the tracker's channel. URLs already in
// flight, queued, failed, or without a pending node are skipped.
// No-op when t.fetch is nil.
func (t *lazyTracker) start(urls []string) {
	if t.fetch == nil {
		return
	}
	for _, url := range urls {
		if t.inFlight[url] || t.failed[url] || t.queued[url] {
			continue
		}
		if !t.hasPending(url) {
			continue
		}
		t.queue = append(t.queue, url)
		t.queued[url] = true
		t.touch()
	}
	t.pump()
}

// pump starts queued downloads while fewer than maxLazyInFlight are
// running. Each started fetch runs in its own goroutine and delivers
// a lazyResult on t.ch, then invokes t.notify when set.
func (t *lazyTracker) pump() {
	if t.fetch == nil {
		return
	}
	for len(t.inFlight) < maxLazyInFlight && len(t.queue) > 0 {
		url := t.queue[0]
		t.queue[0] = ""
		t.queue = t.queue[1:]
		if len(t.queue) == 0 {
			t.queue = nil
		}
		delete(t.queued, url)

		if t.inFlight[url] || t.failed[url] || !t.hasPending(url) {
			continue
		}

		t.inFlight[url] = true
		t.touch()
		go func(url string) {
			name, err := t.fetch(url)
			t.ch <- lazyResult{url: url, name: name, err: err}
			if t.notify != nil {
				t.notify()
			}
		}(url)
	}
}

// poll drains the results that have arrived, without blocking.
func (t *lazyTracker) poll() []lazyResult {
	var results []lazyResult
	for {
		select {
		case result := <-t.ch:
			results = append(results, result)
		default:
			return results
		}
	}
}

// applyResult settles one finished download: on success it removes
// and returns the pending nodes for the URL (the caller points them
// at r.name); on failure it marks the URL failed and keeps its
// nodes pending, returning nil — due and remainingURLs skip failed
// URLs, so scrolling never retries, but an export can retry once
// through retryURLs. Either way the URL leaves inFlight (and queue,
// if an export settled a queued URL directly) and pump starts the
// next queued download.
func (t *lazyTracker) applyResult(r lazyResult) []*dom.Node {
	delete(t.inFlight, r.url)
	t.removeFromQueue(r.url)
	t.touch()

	if r.err != nil {
		t.failed[r.url] = true
		t.pump()
		return nil
	}

	var nodes []*dom.Node
	order := t.order[:0]
	for _, node := range t.order {
		if t.pending[node] != r.url {
			order = append(order, node)
			continue
		}
		delete(t.pending, node)
		nodes = append(nodes, node)
	}
	t.order = order
	t.pump()
	return nodes
}

// retryURLs lists the pending URLs whose earlier fetch failed and
// clears their failed marks, allowing exactly one more attempt.
// fetchAllLazy uses it so an export can still complete a page
// whose scroll-time download hit a transient error.
func (t *lazyTracker) retryURLs() []string {
	seen := make(map[string]bool)
	var urls []string
	for _, node := range t.order {
		url, ok := t.pending[node]
		if !ok || !t.failed[url] || seen[url] {
			continue
		}
		seen[url] = true
		urls = append(urls, url)
	}
	if len(urls) > 0 {
		for _, url := range urls {
			delete(t.failed, url)
		}
		t.touch()
	}
	return urls
}

// remainingURLs lists the unique URLs still pending (not failed,
// whether or not in flight), in first-seen order.
func (t *lazyTracker) remainingURLs() []string {
	seen := make(map[string]bool)
	var urls []string
	for _, node := range t.order {
		url, ok := t.pending[node]
		if !ok || t.failed[url] || seen[url] {
			continue
		}
		seen[url] = true
		urls = append(urls, url)
	}
	return urls
}

type lazyNodeFile struct {
	node *dom.Node
	name string
}

// startDueLazy starts downloads for the lazy images near the
// visible range. pos is the scroll position in pixels, winW and
// viewH the page area in pixels.
func (st *browserState) startDueLazy(pos layout.Position, winW, viewH int) {
	if st.lazy == nil || st.page.doc == nil || len(st.page.doc.Pages) == 0 || winW <= 0 {
		return
	}

	pageIndex := min(max(pos.First, 0), len(st.page.doc.Pages)-1)
	page := st.page.doc.Pages[pageIndex]
	if page.Width <= 0 {
		return
	}

	top := float64(pos.Offset) * page.Width / float64(winW)
	height := float64(viewH) * page.Width / float64(winW)
	st.lazy.start(st.lazy.due(st.elemBoxes, top, top+height))
}

// pollDecodedImages invalidates bands whose asynchronously decoded images
// finished (Issue #495 stage B) and prefetches images near the visible range.
func (st *browserState) pollDecodedImages(winW, viewH int) {
	doc := st.page.doc
	if doc == nil {
		return
	}
	doc.RefreshDecodedImages()
	if len(doc.Pages) == 0 || winW <= 0 || viewH <= 0 {
		return
	}
	pos := st.scroll.Position
	pageIndex := min(max(pos.First, 0), len(doc.Pages)-1)
	page := doc.Pages[pageIndex]
	if page.Width <= 0 {
		return
	}
	top := float64(pos.Offset) * page.Width / float64(winW)
	height := float64(viewH) * page.Width / float64(winW)
	margin := lazyPreloadScreens * height
	doc.PrefetchImages(top-margin, top+height+margin)
}

// pollLazyResults applies every arrived lazy download to the DOM
// and re-lays the page out once if any image landed.
func (st *browserState) pollLazyResults() {
	if st.lazy == nil {
		return
	}

	results := st.lazy.poll()
	if len(results) == 0 {
		return
	}

	var pairs []lazyNodeFile
	for _, result := range results {
		nodes := st.lazy.applyResult(result)
		if result.err != nil {
			fmt.Printf("LAZY FAILED %s: %v\n", result.url, result.err)
			continue
		}
		for _, node := range nodes {
			pairs = append(pairs, lazyNodeFile{node: node, name: result.name})
		}
	}
	st.applyLazyNodes(pairs)
}

// fetchAllLazy downloads every remaining lazy image and applies
// it, for exports (PDF/PNG) that must show all images. Downloads
// run in parallel and results are applied in page order; a URL
// whose scroll-time fetch failed gets one retry. It ends with one
// relayout if anything changed.
//
// This path deliberately bypasses the tracker's queue and in-flight
// cap: an export must not wait for scroll-time scheduling. A URL
// that is queued or already in flight is fetched again here, which
// is safe because the underlying FetchDeferred is idempotent (a
// per-URL lock makes concurrent calls for one URL download once
// and share the result); applyResult then settles the tracker
// state, and the scroll-time goroutine's late result finds no
// pending nodes left to apply.
func (st *browserState) fetchAllLazy() {
	if st.lazy == nil || st.lazy.fetch == nil || st.page.parsed == nil {
		return
	}

	urls := append(st.lazy.remainingURLs(), st.lazy.retryURLs()...)
	results := make([]lazyResult, len(urls))
	var wg sync.WaitGroup
	for i, url := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name, err := st.lazy.fetch(url)
			results[i] = lazyResult{url: url, name: name, err: err}
		}()
	}
	wg.Wait()

	var pairs []lazyNodeFile
	for _, result := range results {
		nodes := st.lazy.applyResult(result)
		if result.err != nil {
			fmt.Printf("LAZY FAILED %s: %v\n", result.url, result.err)
			continue
		}
		for _, node := range nodes {
			pairs = append(pairs, lazyNodeFile{node: node, name: result.name})
		}
	}
	st.applyLazyNodes(pairs)
}

// applyLazyNodes points the arrived images' DOM nodes at their files.
// When every image sits in a box whose size does not depend on the
// image (see giobackend.Document.ApplyLoadedImage), only the affected
// bands are re-recorded; otherwise the page is laid out again, with
// the scroll position anchored so the content at the top of the
// viewport stays put. fetchAllLazy shares this path: for an export the
// anchoring is harmless, since the viewer keeps showing the page
// afterwards and keeping its position is what the user expects.
func (st *browserState) applyLazyNodes(pairs []lazyNodeFile) {
	if len(pairs) == 0 || st.page.parsed == nil {
		return
	}

	st.page.parsed.Session.Sync(func() {
		for _, pair := range pairs {
			// A script may have replaced the src while the
			// download was in flight; only a node still
			// pointing at the placeholder is ours to update.
			if pair.node.Attr["src"] == netload.PlaceholderName {
				pair.node.Attr["src"] = pair.name
			}
			delete(pair.node.Attr, "data-asagao-lazy-src")
		}
	})

	// ApplyLoadedImage touches only the Document's drawing items and
	// band cache, never the DOM, so it runs outside Sync; like the
	// drawing code it runs on the UI goroutine.
	fast := st.page.doc != nil
	if fast {
		for _, pair := range pairs {
			if !st.page.doc.ApplyLoadedImage(pair.node, pair.name) {
				fast = false
				break
			}
		}
	}
	if fast {
		viewerMetrics.lazyFastPath.Add(1)
		fmt.Printf("LAZY LOADED %d images (no relayout)\n", len(pairs))
		return
	}

	// A fast-path failure may leave some images already swapped; the
	// relayout below rebuilds every item from the DOM anyway.
	var oldBoxes []giobackend.ElementBox
	var topPt float64
	page := 0
	anchored := st.lastK > 0 && st.page.doc != nil
	if anchored {
		oldBoxes = st.elemBoxes
		topPt = float64(st.scroll.Position.Offset) / float64(st.lastK)
		page = st.scroll.Position.First
	}
	viewerMetrics.lazyRelayout.Add(1)
	st.relayout()
	if anchored {
		if delta := scrollAnchorDelta(oldBoxes, st.elemBoxes, page, topPt); delta != 0 {
			st.scroll.Position.Offset = max(st.scroll.Position.Offset+int(delta*float64(st.lastK)), 0)
		}
	}
	fmt.Printf("LAZY LOADED %d images\n", len(pairs))
}

// scrollAnchorDelta returns how far (in points) the element at the top
// of the viewport moved between oldBoxes and newBoxes, so the caller
// can scroll by the same amount and keep it in place. The anchor is
// the element on page that straddles topPt or, failing that, the
// topmost one below it. It returns 0 without an anchor or when the
// anchor has no box in newBoxes. The slices' order is not relied on.
func scrollAnchorDelta(oldBoxes, newBoxes []giobackend.ElementBox, page int, topPt float64) float64 {
	var anchor *giobackend.ElementBox
	var below *giobackend.ElementBox
	for i := range oldBoxes {
		b := &oldBoxes[i]
		if b.Page != page || b.Node == nil {
			continue
		}
		if b.Y <= topPt && topPt < b.Y+b.H {
			if anchor == nil || b.Y > anchor.Y {
				anchor = b // the innermost straddling element starts lowest
			}
		} else if b.Y > topPt && (below == nil || b.Y < below.Y) {
			below = b
		}
	}
	if anchor == nil {
		anchor = below
	}
	if anchor == nil {
		return 0
	}
	for _, b := range newBoxes {
		if b.Node == anchor.Node && b.Page == page {
			return b.Y - anchor.Y
		}
	}
	return 0
}
