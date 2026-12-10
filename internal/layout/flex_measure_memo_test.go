package layout

import (
	"errors"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Issue #658: flexMeasure results are memoized per layouter; the same
// item at the same width must not be laid out in scratch space twice.
func TestFlexMeasureMemo(t *testing.T) {
	l, doc := memoLayouter(t, `<body><div style="display:flex"><div id="i"><p>hello world, a rather long line of text that wraps</p></div></div></body>`)
	var item *dom.Node
	var find func(n *dom.Node)
	find = func(n *dom.Node) {
		if n.Attr["id"] == "i" {
			item = n
		}
		for _, c := range n.Children {
			find(c)
		}
	}
	find(doc.Body)
	if item == nil {
		t.Fatal("item not found")
	}
	st := l.styles.Style(item)
	it := &flexItem{node: item, st: st}
	it.bm = l.boxMetrics(st, 400)
	it.w = 100

	h1 := l.flexMeasure(it, 400)
	if h1 <= 0 {
		t.Fatalf("measured height = %v, want > 0", h1)
	}
	if len(l.flexMemo) != 1 {
		t.Fatalf("memo holds %d entries, want 1", len(l.flexMemo))
	}
	h2 := l.flexMeasure(it, 400)
	if h2 != h1 {
		t.Errorf("second measure = %v, want %v", h2, h1)
	}
	if len(l.flexMemo) != 1 {
		t.Errorf("memo grew to %d entries on a repeat measure", len(l.flexMemo))
	}
	// The repeat call must return the memoized value itself, not a
	// recomputation: poison the single entry and expect it back.
	for k := range l.flexMemo {
		l.flexMemo[k] = 4242
	}
	if h3 := l.flexMeasure(it, 400); h3 != 4242 {
		t.Errorf("poisoned memo: measure = %v, want the memoized 4242", h3)
	}
	for k := range l.flexMemo {
		l.flexMemo[k] = h1
	}

	// A different containing width is a different key.
	l.flexMeasure(it, 300)
	if len(l.flexMemo) != 2 {
		t.Errorf("memo holds %d entries after a new cw, want 2", len(l.flexMemo))
	}
	// A different resolved width is a different key.
	it.w = 200
	l.flexMeasure(it, 400)
	if len(l.flexMemo) != 3 {
		t.Errorf("memo holds %d entries after a new width, want 3", len(l.flexMemo))
	}
}

func TestFlexMeasureMemoSkipsErrorAndFull(t *testing.T) {
	l, doc := memoLayouter(t, `<body><div style="display:flex"><div id="i"><p>abc</p></div></div></body>`)
	var item *dom.Node
	var find func(n *dom.Node)
	find = func(n *dom.Node) {
		if n.Attr["id"] == "i" {
			item = n
		}
		for _, c := range n.Children {
			find(c)
		}
	}
	find(doc.Body)
	if item == nil {
		t.Fatal("item not found")
	}
	st := l.styles.Style(item)
	it := &flexItem{node: item, st: st}
	it.bm = l.boxMetrics(st, 400)
	it.w = 100

	l.err = errors.New("budget")
	l.flexMeasure(it, 400)
	if len(l.flexMemo) != 0 {
		t.Errorf("memoized while l.err was set")
	}
	l.err = nil

	l.flexMemo = make(map[flexMeasureKey]float64, maxFlexMeasureMemo)
	for i := 0; i < maxFlexMeasureMemo; i++ {
		l.flexMemo[flexMeasureKey{cw: float64(-i - 1)}] = 0
	}
	l.flexMeasure(it, 400)
	if len(l.flexMemo) != maxFlexMeasureMemo {
		t.Errorf("full memo grew to %d", len(l.flexMemo))
	}
}
