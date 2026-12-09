//go:build browser

package viewer

import (
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

func TestTopModalDialog(t *testing.T) {
	doc, err := dom.Parse(strings.NewReader(`<body>
		<dialog id="a" open></dialog>
		<dialog id="b" open></dialog>
		<div><dialog id="c" open></dialog></div>
		<dialog id="d"></dialog>
	</body>`))
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]*dom.Node{}
	var walk func(*dom.Node)
	walk = func(n *dom.Node) {
		if id := n.Attr["id"]; id != "" {
			byID[id] = n
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Body)
	if got := topModalDialog(doc.Body); got != nil {
		t.Errorf("no modal dialog: got %v", got.Attr)
	}
	byID["a"].DialogModal = true
	byID["b"].DialogModal = true
	if got := topModalDialog(doc.Body); got != byID["b"] {
		t.Errorf("got %v, want b (no sequence numbers: the later one in document order)", got)
	}
	byID["c"].DialogModal = true
	if got := topModalDialog(doc.Body); got != byID["c"] {
		t.Errorf("got %v, want c (nested, last in document order)", got)
	}
	// The showModal() order wins over document order: a was opened last,
	// so it is topmost even though c comes later in the document.
	byID["a"].DialogModalSeq = 30
	byID["b"].DialogModalSeq = 10
	byID["c"].DialogModalSeq = 20
	if got := topModalDialog(doc.Body); got != byID["a"] {
		t.Errorf("got %v, want a (opened last with showModal)", got)
	}
	byID["a"].DialogModalSeq = 0
	// A closed dialog never counts, even with a stale modal flag.
	byID["d"].DialogModal = true
	if got := topModalDialog(doc.Body); got != byID["c"] {
		t.Errorf("closed dialog d was picked: %v", got)
	}
	if topModalDialog(nil) != nil {
		t.Error("nil root should give nil")
	}
}
