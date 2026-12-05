//go:build browser

package viewer

import (
	"fmt"
	"sync"

	"gioui.org/layout"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/netload"
)

// lazyPreloadScreens is how many viewport heights beyond the visible
// range a lazy image may be and still be fetched.
const lazyPreloadScreens = 2.0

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
	failed   map[string]bool
	ch       chan lazyResult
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

// due returns the unique URLs that should start downloading now:
// a URL qualifies when at least one pending node's box intersects
// [top-margin, bottom+margin], where margin is lazyPreloadScreens
// times the viewport height (bottom-top). URLs in flight or failed
// are excluded. Boxes for other nodes are ignored. Order follows
// the boxes slice order, duplicates removed.
func (t *lazyTracker) due(boxes []giobackend.ElementBox, top, bottom float64) []string {
	margin := lazyPreloadScreens * (bottom - top)
	minY := top - margin
	maxY := bottom + margin
	seen := make(map[string]bool)
	var urls []string

	for _, box := range boxes {
		url, ok := t.pending[box.Node]
		if !ok || t.inFlight[url] || t.failed[url] || seen[url] {
			continue
		}
		if box.Y+box.H < minY || box.Y > maxY {
			continue
		}
		seen[url] = true
		urls = append(urls, url)
	}
	return urls
}

// start marks each URL in flight and downloads it in its own
// goroutine, delivering a lazyResult on the tracker's channel.
// No-op when t.fetch is nil.
func (t *lazyTracker) start(urls []string) {
	if t.fetch == nil {
		return
	}
	for _, url := range urls {
		if t.inFlight[url] || t.failed[url] {
			continue
		}
		hasPending := false
		for _, pendingURL := range t.pending {
			if pendingURL == url {
				hasPending = true
				break
			}
		}
		if !hasPending {
			continue
		}

		t.inFlight[url] = true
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
// through retryURLs. Either way the URL leaves inFlight.
func (t *lazyTracker) applyResult(r lazyResult) []*dom.Node {
	delete(t.inFlight, r.url)
	if r.err != nil {
		t.failed[r.url] = true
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
	for _, url := range urls {
		delete(t.failed, url)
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
	st.relayout()
	fmt.Printf("LAZY LOADED %d images\n", len(pairs))
}
