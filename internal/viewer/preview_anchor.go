//go:build browser

package viewer

import (
	"sort"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// A page taking over from its preview is another document, so the
// element the user is reading is found again by its place in the tree
// and its content rather than by its node (Issue #989).

// maxAnchorCandidates bounds how many elements are tried as the anchor.
const maxAnchorCandidates = 50

// anchorSignature is what an element must share with its counterpart:
// its tag, id and the start of its text.
type anchorSignature struct{ tag, id, text string }

func signatureOf(n *dom.Node) anchorSignature {
	s := []rune(strings.Join(strings.Fields(nodeText(n)), " "))
	return anchorSignature{n.Tag, n.Attr["id"], string(s[:min(len(s), 200)])}
}

func hasElementChild(n *dom.Node) bool {
	for _, c := range n.Children {
		if !c.IsText() {
			return true
		}
	}
	return false
}

// anchorCandidates returns the elements on page to keep in place, best
// first: the innermost one crossing topPt, then those below it. A
// container crossing topPt is left out: its own top stays put while the
// content inside it moves.
func anchorCandidates(boxes []giobackend.ElementBox, page int, topPt float64) []giobackend.ElementBox {
	var crossing, below []giobackend.ElementBox
	for _, b := range boxes {
		if b.Page != page || b.Node == nil || b.H <= 0 {
			continue
		}
		if b.Y > topPt {
			below = append(below, b)
		} else if topPt < b.Y+b.H && !hasElementChild(b.Node) {
			crossing = append(crossing, b)
		}
	}
	sort.SliceStable(crossing, func(i, j int) bool { return crossing[i].Y > crossing[j].Y })
	sort.SliceStable(below, func(i, j int) bool { return below[i].Y < below[j].Y })
	out := append(crossing, below...)
	return out[:min(len(out), maxAnchorCandidates)]
}

// counterpart finds the element of the tree under root that stands at
// the same place as n in its own tree, or nil.
func counterpart(n, root *dom.Node) *dom.Node {
	var path []int
	for ; n.Parent != nil; n = n.Parent {
		i := 0
		for _, c := range n.Parent.Children {
			if c == n {
				break
			}
			if !c.IsText() {
				i++
			}
		}
		path = append(path, i)
	}
	for k := len(path) - 1; k >= 0; k-- {
		var next *dom.Node
		i := path[k]
		for _, c := range root.Children {
			if c.IsText() {
				continue
			}
			if i == 0 {
				next = c
				break
			}
			i--
		}
		if next == nil {
			return nil
		}
		root = next
	}
	return root
}

// previewAnchorDelta returns how far (in points) the content at topPt
// moved between the boxes of a preview and those of the page replacing
// it. An element whose place changed because a script edited the page
// is matched by its signature when that is unique on both sides. It
// returns 0 when nothing can be matched.
func previewAnchorDelta(oldBoxes, newBoxes []giobackend.ElementBox, page int, topPt float64) float64 {
	candidates := anchorCandidates(oldBoxes, page, topPt)
	if len(candidates) == 0 {
		return 0
	}
	newY := make(map[*dom.Node]float64, len(newBoxes))
	var root *dom.Node
	for _, b := range newBoxes {
		if b.Node == nil || b.Page != page || b.H <= 0 {
			continue
		}
		newY[b.Node] = b.Y
		if root == nil {
			root = dom.RootOf(b.Node)
		}
	}
	if root == nil {
		return 0
	}
	// Only the leaves can match a unique text, and hashing just them
	// keeps the work linear in the size of the page.
	index := func(boxes []giobackend.ElementBox) map[anchorSignature][]giobackend.ElementBox {
		m := map[anchorSignature][]giobackend.ElementBox{}
		for _, b := range boxes {
			if b.Node == nil || b.Page != page || b.H <= 0 || hasElementChild(b.Node) {
				continue
			}
			if s := signatureOf(b.Node); s.id != "" || s.text != "" {
				m[s] = append(m[s], b)
			}
		}
		return m
	}
	var oldSig, newSig map[anchorSignature][]giobackend.ElementBox
	for _, c := range candidates {
		sig := signatureOf(c.Node)
		if n := counterpart(c.Node, root); n != nil && signatureOf(n) == sig {
			if y, ok := newY[n]; ok {
				return y - c.Y
			}
		}
		if oldSig == nil {
			oldSig, newSig = index(oldBoxes), index(newBoxes)
		}
		if len(oldSig[sig]) == 1 && len(newSig[sig]) == 1 {
			return newSig[sig][0].Y - c.Y
		}
	}
	return 0
}

// keepReadingPosition scrolls by as much as the content at the top of
// the viewport moved when the page with oldBoxes was replaced. A page
// still at its top stays there.
func (st *browserState) keepReadingPosition(oldBoxes []giobackend.ElementBox) {
	pos := &st.scroll.Position
	if st.lastK <= 0 || (pos.First == 0 && pos.Offset <= 0) {
		return
	}
	k := float64(st.lastK)
	if d := previewAnchorDelta(oldBoxes, st.elemBoxes, pos.First, float64(pos.Offset)/k); d != 0 {
		pos.Offset = max(pos.Offset+int(d*k), 0)
	}
}
