package layout

import (
	"errors"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/text"
)

func memoLayouter(t *testing.T, src string) (*layouter, *dom.Document) {
	t.Helper()
	fonts, err := text.LoadFontSet(nil, "", "", "", "")
	if err != nil {
		t.Skipf("no system font available: %v", err)
	}
	doc, err := dom.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	styles := css.ComputeStyles(doc, doc.StylesheetText)
	opt := Options{PageWidth: 595.28, PageHeight: 841.89, BaseDir: "../../testdata"}
	return &layouter{styles: styles, fonts: fonts, opt: opt, vp: styles.Viewport(), docRoot: doc.Body}, doc
}

func TestContentWidthsMemo(t *testing.T) {
	l, doc := memoLayouter(t, `<body><div id="d"><p>hello world, a rather long line of text</p></div></body>`)
	var div *dom.Node
	var find func(n *dom.Node)
	find = func(n *dom.Node) {
		if n.Attr["id"] == "d" {
			div = n
		}
		for _, c := range n.Children {
			find(c)
		}
	}
	find(doc.Body)
	st := l.styles.Style(div)

	mn1, mx1 := l.contentWidths(div, st, 400)
	if mx1 <= 0 {
		t.Fatalf("max-content = %v, want > 0", mx1)
	}
	entries := len(l.cwMemo)
	if entries == 0 {
		t.Fatal("nothing was memoized")
	}

	// Changing the text under the same node and style must not change the
	// answer: the second call is served from the memo. Real layouts never
	// mutate the DOM while a layouter lives (see cwKey), so serving the
	// first answer is the production behaviour; the edit here only makes
	// the memo hit observable.
	div.Children[0].Children[0].Text = "x"
	mn2, mx2 := l.contentWidths(div, st, 400)
	if mn2 != mn1 || mx2 != mx1 {
		t.Errorf("repeat = (%v,%v), want memoized (%v,%v)", mn2, mx2, mn1, mx1)
	}
	if len(l.cwMemo) != entries {
		t.Errorf("memo grew on a hit: %d -> %d", entries, len(l.cwMemo))
	}

	// A different containing width is a separate entry, computed afresh
	// (the text is now short, so the answer differs from the memoized one).
	_, mx3 := l.contentWidths(div, st, 401)
	if mx3 == mx1 {
		t.Errorf("cw=401 returned the cw=400 entry (%v)", mx3)
	}
	if len(l.cwMemo) <= entries {
		t.Errorf("cw=401 added no entry: %d", len(l.cwMemo))
	}
}

func TestContentWidthsMemoSkipsErrorAndFull(t *testing.T) {
	l, doc := memoLayouter(t, `<body><div>abc</div></body>`)
	n := doc.Body
	st := l.styles.Style(n)

	l.err = errors.New("budget")
	if mn, mx := l.contentWidths(n, st, 300); mn != 0 || mx != 0 {
		t.Errorf("with l.err set got (%v,%v), want (0,0)", mn, mx)
	}
	if len(l.cwMemo) != 0 {
		t.Errorf("memoized while l.err was set")
	}
	l.err = nil

	l.cwMemo = make(map[cwKey]cwVal, maxContentWidthsMemo)
	for i := 0; i < maxContentWidthsMemo; i++ {
		l.cwMemo[cwKey{cw: float64(-i - 1)}] = cwVal{}
	}
	l.contentWidths(n, st, 300)
	if len(l.cwMemo) != maxContentWidthsMemo {
		t.Errorf("full memo grew to %d", len(l.cwMemo))
	}
}
