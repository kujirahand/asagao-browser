//go:build browser

package viewer

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestLazyTrackerInFlightCap(t *testing.T) {
	urls := []string{
		"https://example.com/1.png",
		"https://example.com/2.png",
		"https://example.com/3.png",
		"https://example.com/4.png",
		"https://example.com/5.png",
		"https://example.com/6.png",
	}
	doc := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/1.png">
		<img data-asagao-lazy-src="https://example.com/2.png">
		<img data-asagao-lazy-src="https://example.com/3.png">
		<img data-asagao-lazy-src="https://example.com/4.png">
		<img data-asagao-lazy-src="https://example.com/5.png">
		<img data-asagao-lazy-src="https://example.com/6.png">
	</body>`)

	release := make(chan struct{}, len(urls))
	releasedAll := false
	defer func() {
		if !releasedAll {
			close(release)
		}
	}()

	var (
		mu      sync.Mutex
		started []string
		cur     atomic.Int32
		maxSeen atomic.Int32
	)
	tracker := newLazyTracker(doc, urls, func(url string) (string, error) {
		in := cur.Add(1)
		for {
			prev := maxSeen.Load()
			if in <= prev || maxSeen.CompareAndSwap(prev, in) {
				break
			}
		}
		defer cur.Add(-1)

		mu.Lock()
		started = append(started, url)
		mu.Unlock()

		<-release
		return "file-" + url[len("https://example.com/"):], nil
	})

	startedCount := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(started)
	}
	waitStarted := func(want int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if startedCount() >= want {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("timed out waiting for %d fetches to start; got %d", want, startedCount())
	}

	tracker.start(urls)
	waitStarted(maxLazyInFlight)

	// Give any excess goroutines a brief window to start if the cap were broken.
	time.Sleep(50 * time.Millisecond)
	if got := startedCount(); got != maxLazyInFlight {
		t.Fatalf("started %d fetches while capped, want %d", got, maxLazyInFlight)
	}
	if got := int(maxSeen.Load()); got > maxLazyInFlight {
		t.Fatalf("max concurrent fetches = %d, want <= %d", got, maxLazyInFlight)
	}
	if got := len(tracker.inFlight); got != maxLazyInFlight {
		t.Fatalf("len(inFlight) = %d, want %d", got, maxLazyInFlight)
	}
	if got := len(tracker.queue); got != len(urls)-maxLazyInFlight {
		t.Fatalf("len(queue) = %d, want %d", got, len(urls)-maxLazyInFlight)
	}

	// Releasing one fetch and applying its result frees a slot and pumps the 5th URL.
	release <- struct{}{}
	res := lazyTestResult(t, tracker)
	tracker.applyResult(res)
	waitStarted(maxLazyInFlight + 1)

	if got := int(maxSeen.Load()); got > maxLazyInFlight {
		t.Fatalf("max concurrent fetches after pump = %d, want <= %d", got, maxLazyInFlight)
	}

	// Release the remaining fetches and drain all results.
	releasedAll = true
	close(release)

	applied := 1
	deadline := time.Now().Add(5 * time.Second)
	for applied < len(urls) && time.Now().Before(deadline) {
		results := tracker.poll()
		if len(results) == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		for _, r := range results {
			tracker.applyResult(r)
			applied++
		}
	}
	if applied != len(urls) {
		t.Fatalf("applied %d results, want %d", applied, len(urls))
	}
	if got := tracker.pendingCount(); got != 0 {
		t.Fatalf("pendingCount() = %d, want 0", got)
	}
	if got := len(tracker.inFlight); got != 0 {
		t.Fatalf("len(inFlight) = %d, want 0", got)
	}
	if got := len(tracker.queue); got != 0 {
		t.Fatalf("len(queue) = %d, want 0", got)
	}
	if got := startedCount(); got != len(urls) {
		t.Fatalf("started %d fetches total, want %d", got, len(urls))
	}
	if got := int(maxSeen.Load()); got > maxLazyInFlight {
		t.Fatalf("max concurrent fetches = %d, want <= %d", got, maxLazyInFlight)
	}
}

func TestLazyTrackerDuePriority(t *testing.T) {
	urls := []string{
		"https://example.com/inview.png",
		"https://example.com/above.png",
		"https://example.com/below.png",
	}
	doc := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/inview.png">
		<img data-asagao-lazy-src="https://example.com/above.png">
		<img data-asagao-lazy-src="https://example.com/below.png">
	</body>`)
	tracker := newLazyTracker(doc, urls, nil)
	nodes := lazyTestNodes(doc)

	// Viewport [1000, 2000] has preload range [-1000, 4000].
	// Pass boxes in far-to-near order to verify distance sorting.
	boxes := []giobackend.ElementBox{
		{Node: nodes[2], Y: 3800, H: 100}, // below: distance 1800
		{Node: nodes[1], Y: 400, H: 100},  // above (bottom 500): distance 500
		{Node: nodes[0], Y: 1200, H: 100}, // in view: distance 0
	}

	want := []string{
		"https://example.com/inview.png",
		"https://example.com/above.png",
		"https://example.com/below.png",
	}
	if got := tracker.due(boxes, 1000, 2000); !reflect.DeepEqual(got, want) {
		t.Fatalf("due() = %v, want %v", got, want)
	}

	// A URL appearing in multiple boxes uses its smallest distance,
	// and equal distances preserve the boxes slice order.
	doc2 := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/a.png">
		<img data-asagao-lazy-src="https://example.com/b.png">
		<img data-asagao-lazy-src="https://example.com/a.png">
	</body>`)
	tracker2 := newLazyTracker(doc2, []string{"https://example.com/a.png", "https://example.com/b.png"}, nil)
	nodes2 := lazyTestNodes(doc2)
	boxes2 := []giobackend.ElementBox{
		{Node: nodes2[0], Y: 3800, H: 100}, // a.png far: distance 1800
		{Node: nodes2[1], Y: 1200, H: 100}, // b.png in view: distance 0
		{Node: nodes2[2], Y: 1400, H: 100}, // a.png in view: distance 0 (wins over 1800)
	}
	want2 := []string{"https://example.com/a.png", "https://example.com/b.png"}
	if got := tracker2.due(boxes2, 1000, 2000); !reflect.DeepEqual(got, want2) {
		t.Fatalf("due(multi-box tie) = %v, want %v", got, want2)
	}
}

func TestLazyTrackerDueThrottled(t *testing.T) {
	urls := []string{
		"https://example.com/a.png",
		"https://example.com/b.png",
		"https://example.com/c.png",
	}
	doc := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/a.png">
		<img data-asagao-lazy-src="https://example.com/b.png">
		<img data-asagao-lazy-src="https://example.com/c.png">
	</body>`)

	release := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()

	tracker := newLazyTracker(doc, urls, func(url string) (string, error) {
		<-release
		return "file-" + url[len("https://example.com/"):], nil
	})
	nodes := lazyTestNodes(doc)
	boxes := []giobackend.ElementBox{
		{Node: nodes[0], Y: 100, H: 100},
		{Node: nodes[1], Y: 5500, H: 100},
		{Node: nodes[2], Y: 200, H: 100},
	}
	boxesTwo := boxes[:2]

	// First call scans and returns the due URL for [0, 1000].
	wantFirst := []string{"https://example.com/a.png"}
	if got := tracker.due(boxesTwo, 0, 1000); !reflect.DeepEqual(got, wantFirst) {
		t.Fatalf("first due() = %v, want %v", got, wantFirst)
	}

	// Second call with identical boxes, range, and state is throttled
	// and returns nil even though a.png is still pending and unstarted.
	if got := tracker.due(boxesTwo, 0, 1000); got != nil {
		t.Fatalf("second identical due() = %v, want nil", got)
	}

	// A relayout invalidates the memo (rebuild calls invalidateDue):
	// the same boxes and range scan again and return the same URLs.
	tracker.invalidateDue()
	if got := tracker.due(boxesTwo, 0, 1000); !reflect.DeepEqual(got, wantFirst) {
		t.Fatalf("due() after invalidateDue = %v, want %v", got, wantFirst)
	}
	if got := tracker.due(boxesTwo, 0, 1000); got != nil {
		t.Fatalf("due() after invalidateDue rescan = %v, want nil (throttled again)", got)
	}

	// Changing the box count at the same range invalidates the memo.
	wantAllNear := []string{"https://example.com/a.png", "https://example.com/c.png"}
	if got := tracker.due(boxes, 0, 1000); !reflect.DeepEqual(got, wantAllNear) {
		t.Fatalf("due() after box count change = %v, want %v", got, wantAllNear)
	}

	// Changing the visible range forces a rescan for the new range.
	wantSecondRange := []string{"https://example.com/b.png"}
	gotSecondRange := tracker.due(boxes, 5000, 6000)
	if !reflect.DeepEqual(gotSecondRange, wantSecondRange) {
		t.Fatalf("due(new range) = %v, want %v", gotSecondRange, wantSecondRange)
	}

	// Starting the returned URL mutates tracker state, so calling due
	// with the same range rescans instead of taking the throttled path.
	tracker.start(gotSecondRange)
	if tracker.dueVersion == tracker.version {
		t.Fatalf("expected tracker.version (%d) to advance past dueVersion (%d)", tracker.version, tracker.dueVersion)
	}
	if got := tracker.due(boxes, 5000, 6000); len(got) != 0 {
		t.Fatalf("due() while in flight = %v, want empty", got)
	}
	if tracker.dueVersion != tracker.version {
		t.Fatalf("dueVersion = %d, want %d after rescan", tracker.dueVersion, tracker.version)
	}

	// A subsequent identical call is throttled again.
	if got := tracker.due(boxes, 5000, 6000); got != nil {
		t.Fatalf("throttled due() after rescan = %v, want nil", got)
	}

	released = true
	close(release)
	_ = lazyTestResult(t, tracker)
}
