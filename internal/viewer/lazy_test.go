//go:build browser

package viewer

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

func TestLazyTrackerScan(t *testing.T) {
	doc := parseDoc(t, `<body>
		<img src="asagao-lazy.png" data-asagao-lazy-src="https://example.com/a.png">
		<img src="asagao-lazy.png" data-asagao-lazy-src="https://example.com/a.png">
		<img src="asagao-lazy.png" data-asagao-lazy-src="https://example.com/b.png">
		<img src="local.png">
	</body>`)

	tracker := newLazyTracker(doc, []string{"https://example.com/a.png", "https://example.com/b.png"}, func(string) (string, error) {
		return "", nil
	})

	if got := tracker.pendingCount(); got != 3 {
		t.Fatalf("pendingCount() = %d, want 3", got)
	}
	want := []string{"https://example.com/a.png", "https://example.com/b.png"}
	if got := tracker.remainingURLs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("remainingURLs() = %v, want %v", got, want)
	}
}

func TestLazyTrackerDue(t *testing.T) {
	doc := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/a.png">
		<img data-asagao-lazy-src="https://example.com/b.png">
		<img data-asagao-lazy-src="https://example.com/c.png">
		<img data-asagao-lazy-src="https://example.com/d.png">
	</body>`)
	tracker := newLazyTracker(doc, []string{"https://example.com/a.png", "https://example.com/b.png", "https://example.com/c.png", "https://example.com/d.png"}, nil)
	nodes := lazyTestNodes(doc)

	boxes := []giobackend.ElementBox{
		{Node: nodes[0], Y: 500, H: 100},
		{Node: nodes[1], Y: 2500, H: 100},
		{Node: nodes[2], Y: 3500, H: 100},
		{Node: nodes[3], Y: 10000, H: 100},
	}

	want := []string{"https://example.com/a.png", "https://example.com/b.png"}
	if got := tracker.due(boxes, 0, 1000); !reflect.DeepEqual(got, want) {
		t.Fatalf("due(first viewport) = %v, want %v", got, want)
	}

	want = []string{"https://example.com/c.png"}
	if got := tracker.due(boxes, 5000, 6000); !reflect.DeepEqual(got, want) {
		t.Fatalf("due(second viewport) = %v, want %v", got, want)
	}
}

func TestLazyTrackerStartPollApply(t *testing.T) {
	doc := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/a.png">
		<img data-asagao-lazy-src="https://example.com/a.png">
		<img data-asagao-lazy-src="https://example.com/b.png">
	</body>`)
	tracker := newLazyTracker(doc, []string{"https://example.com/a.png", "https://example.com/b.png"}, func(url string) (string, error) {
		return "file-" + url[len("https://example.com/"):], nil
	})

	tracker.start([]string{"https://example.com/a.png"})
	result := lazyTestResult(t, tracker)
	nodes := tracker.applyResult(result)

	if len(nodes) != 2 {
		t.Fatalf("applyResult() returned %d nodes, want 2", len(nodes))
	}
	if got := tracker.pendingCount(); got != 1 {
		t.Fatalf("pendingCount() = %d, want 1", got)
	}

	allNodes := lazyTestNodes(doc)
	boxes := []giobackend.ElementBox{
		{Node: allNodes[0], Y: 0, H: 100},
		{Node: allNodes[2], Y: 0, H: 100},
	}
	want := []string{"https://example.com/b.png"}
	if got := tracker.due(boxes, 0, 100); !reflect.DeepEqual(got, want) {
		t.Fatalf("due() = %v, want %v", got, want)
	}
}

func TestLazyTrackerFailure(t *testing.T) {
	doc := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/a.png">
	</body>`)
	tracker := newLazyTracker(doc, []string{"https://example.com/a.png"}, func(string) (string, error) {
		return "", errors.New("download failed")
	})
	nodes := lazyTestNodes(doc)
	boxes := []giobackend.ElementBox{{Node: nodes[0], Y: 0, H: 100}}

	tracker.start([]string{"https://example.com/a.png"})
	result := lazyTestResult(t, tracker)
	if got := tracker.applyResult(result); got != nil {
		t.Fatalf("applyResult() = %v, want nil", got)
	}
	// A failed URL keeps its nodes pending but is excluded from
	// due and remainingURLs; an export can still retry it once.
	if got := tracker.pendingCount(); got != 1 {
		t.Fatalf("pendingCount() = %d, want 1", got)
	}
	if got := tracker.due(boxes, 0, 100); len(got) != 0 {
		t.Fatalf("due() = %v, want no URLs", got)
	}
	if got := tracker.remainingURLs(); len(got) != 0 {
		t.Fatalf("remainingURLs() = %v, want no URLs", got)
	}
	if got := tracker.retryURLs(); len(got) != 1 || got[0] != "https://example.com/a.png" {
		t.Fatalf("retryURLs() = %v, want [https://example.com/a.png]", got)
	}
	if got := tracker.due(boxes, 0, 100); len(got) != 1 {
		t.Fatalf("due() after retryURLs = %v, want the retried URL", got)
	}
}

func TestLazyTrackerNilFetch(t *testing.T) {
	doc := parseDoc(t, `<body>
		<img data-asagao-lazy-src="https://example.com/a.png">
	</body>`)
	tracker := newLazyTracker(doc, []string{"https://example.com/a.png", "https://example.com/b.png", "https://example.com/c.png", "https://example.com/d.png"}, nil)
	nodes := lazyTestNodes(doc)
	boxes := []giobackend.ElementBox{{Node: nodes[0], Y: 0, H: 100}}

	tracker.start([]string{"https://example.com/a.png"})

	if len(tracker.inFlight) != 0 {
		t.Fatalf("inFlight = %v, want empty", tracker.inFlight)
	}
	want := []string{"https://example.com/a.png"}
	if got := tracker.due(boxes, 0, 100); !reflect.DeepEqual(got, want) {
		t.Fatalf("due() = %v, want %v", got, want)
	}
}

func lazyTestNodes(doc *dom.Document) []*dom.Node {
	root := doc.Body
	for root.Parent != nil {
		root = root.Parent
	}

	var nodes []*dom.Node
	var walk func(*dom.Node)
	walk = func(node *dom.Node) {
		if node == nil {
			return
		}
		if node.Tag == "img" && node.Attr["data-asagao-lazy-src"] != "" {
			nodes = append(nodes, node)
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(root)
	return nodes
}

func lazyTestResult(t *testing.T, tracker *lazyTracker) lazyResult {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		results := tracker.poll()
		if len(results) > 0 {
			return results[0]
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for lazy download")
	return lazyResult{}
}

func TestLazyTrackerIgnoresAuthorAttribute(t *testing.T) {
	// An img whose data-asagao-lazy-src was written by the page
	// itself (not by netload) is not in the deferred list and must
	// not be tracked.
	doc := parseDoc(t, `<body>
		<img src="local.png" data-asagao-lazy-src="https://example.com/author.png">
		<img src="asagao-lazy.png" data-asagao-lazy-src="https://example.com/real.png">
	</body>`)
	tracker := newLazyTracker(doc, []string{"https://example.com/real.png"}, nil)
	if got := tracker.pendingCount(); got != 1 {
		t.Fatalf("pendingCount() = %d, want 1", got)
	}
	want := []string{"https://example.com/real.png"}
	if got := tracker.remainingURLs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("remainingURLs() = %v, want %v", got, want)
	}
}

func TestLazyTrackerDueExcludesInFlight(t *testing.T) {
	doc := parseDoc(t, `<body>
		<img src="asagao-lazy.png" data-asagao-lazy-src="https://example.com/a.png">
		<img src="asagao-lazy.png" data-asagao-lazy-src="https://example.com/b.png">
	</body>`)
	release := make(chan struct{})
	tracker := newLazyTracker(doc, []string{"https://example.com/a.png", "https://example.com/b.png"}, func(url string) (string, error) {
		if url == "https://example.com/a.png" {
			<-release // hold a.png in flight
		}
		return "file-" + url[len("https://example.com/"):], nil
	})
	nodes := lazyTestNodes(doc)
	boxes := []giobackend.ElementBox{
		{Node: nodes[0], Y: 0, H: 100},
		{Node: nodes[1], Y: 100, H: 100},
	}

	tracker.start(tracker.due(boxes, 0, 100))
	// Both URLs are now in flight, so a second due call must
	// return nothing.
	if got := tracker.due(boxes, 0, 100); len(got) != 0 {
		t.Fatalf("due() while in flight = %v, want no URLs", got)
	}
	close(release)
	// poll drains every arrived result at once, so count them
	// instead of expecting one per call.
	got := 0
	deadline := time.Now().Add(5 * time.Second)
	for got < 2 && time.Now().Before(deadline) {
		got += len(tracker.poll())
		time.Sleep(time.Millisecond)
	}
	if got != 2 {
		t.Fatalf("polled %d results, want 2", got)
	}
}

func TestLazyTrackerNotifyOnResult(t *testing.T) {
	doc := parseDoc(t, `<body>
		<img src="asagao-lazy.png" data-asagao-lazy-src="https://example.com/a.png">
	</body>`)
	notified := make(chan struct{}, 1)
	tracker := newLazyTracker(doc, []string{"https://example.com/a.png"}, func(string) (string, error) {
		return "a.png", nil
	})
	tracker.notify = func() {
		select {
		case notified <- struct{}{}:
		default:
		}
	}
	tracker.start([]string{"https://example.com/a.png"})
	_ = lazyTestResult(t, tracker)
	select {
	case <-notified:
	default:
		t.Fatal("notify was not called after the fetch delivered its result")
	}
}
