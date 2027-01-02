//go:build browser

package viewer

import (
	"sort"
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
)

// A page taking over from its preview is another document, so the
// element the user is reading is found again by its place in the tree
// and its content rather than by its node (Issue #989).

// maxAnchorCandidates bounds how many elements are tried as the anchor.
const maxAnchorCandidates = 50

// maxAnchorText is how many bytes of an element's text identify it.
const maxAnchorText = 400

// anchorSignature is what an element must share with its counterpart:
// its tag, id and the start of its text.
type anchorSignature struct{ tag, id, text string }

// anchorInfo describes one element for the match.
type anchorInfo struct {
	path string // element positions from the root
	sig  anchorSignature
	leaf bool // has no element children
}

// anchorIndex describes the elements of a page as they were when it was
// laid out. Scripts may edit the tree at any time afterwards, so the
// frame loop uses the nodes only as keys and never reads them.
type anchorIndex map[*dom.Node]anchorInfo

// newAnchorIndex reads the tree of doc. It must run on the loop
// goroutine of the page's session.
func newAnchorIndex(doc *dom.Document) anchorIndex {
	idx := anchorIndex{}
	if doc == nil || doc.Body == nil {
		return idx
	}
	var walk func(n *dom.Node, path string)
	walk = func(n *dom.Node, path string) {
		i := 0
		for _, c := range n.Children {
			if !c.IsText() {
				walk(c, path+"/"+strconv.Itoa(i))
				i++
			}
		}
		idx[n] = anchorInfo{path: path, sig: anchorSignature{n.Tag, n.Attr["id"], anchorText(n)}, leaf: i == 0}
	}
	walk(dom.RootOf(doc.Body), "")
	return idx
}

// anchorText returns the start of the text in n, whitespace collapsed.
func anchorText(n *dom.Node) string {
	var sb strings.Builder
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		for _, c := range n.Children {
			if sb.Len() >= maxAnchorText {
				return
			}
			if !c.IsText() {
				walk(c)
				continue
			}
			for w := range strings.FieldsSeq(c.Text) {
				if sb.Len() >= maxAnchorText {
					return
				}
				sb.WriteString(w)
				sb.WriteByte(' ')
			}
		}
	}
	walk(n)
	return sb.String()
}

// anchoredPage is a laid-out page seen by the match.
type anchoredPage struct {
	boxes []giobackend.ElementBox
	index anchorIndex
}

// onPage calls f for every visible box on page whose element is indexed.
func (p anchoredPage) onPage(page int, f func(giobackend.ElementBox, anchorInfo)) {
	for _, b := range p.boxes {
		if b.Page != page || b.H <= 0 {
			continue
		}
		if info, ok := p.index[b.Node]; ok {
			f(b, info)
		}
	}
}

// uniqueLeaves maps the signatures that only one leaf on page has to
// that leaf's top.
func (p anchoredPage) uniqueLeaves(page int) map[anchorSignature]float64 {
	count := map[anchorSignature]int{}
	out := map[anchorSignature]float64{}
	p.onPage(page, func(b giobackend.ElementBox, info anchorInfo) {
		if info.leaf && (info.sig.id != "" || info.sig.text != "") {
			count[info.sig]++
			out[info.sig] = b.Y
		}
	})
	for s, n := range count {
		if n > 1 {
			delete(out, s)
		}
	}
	return out
}

// candidates returns the elements on page to keep in place, best first:
// the innermost one crossing topPt, then those below it. A container
// crossing topPt is left out: its own top stays put while the content
// inside it moves.
func (p anchoredPage) candidates(page int, topPt float64) []giobackend.ElementBox {
	var crossing, below []giobackend.ElementBox
	p.onPage(page, func(b giobackend.ElementBox, info anchorInfo) {
		if b.Y > topPt {
			below = append(below, b)
		} else if topPt < b.Y+b.H && info.leaf {
			crossing = append(crossing, b)
		}
	})
	sort.SliceStable(crossing, func(i, j int) bool { return crossing[i].Y > crossing[j].Y })
	sort.SliceStable(below, func(i, j int) bool { return below[i].Y < below[j].Y })
	out := append(crossing, below...)
	return out[:min(len(out), maxAnchorCandidates)]
}

// previewAnchorDelta returns how far (in points) the content at topPt
// moved between a preview and the page replacing it. An element whose
// place changed because a script edited the page is matched by its
// signature when that is unique on both sides. It returns 0 when
// nothing can be matched.
func previewAnchorDelta(from, to anchoredPage, page int, topPt float64) float64 {
	candidates := from.candidates(page, topPt)
	if len(candidates) == 0 {
		return 0
	}
	type place struct {
		sig anchorSignature
		y   float64
	}
	byPath := map[string]place{}
	to.onPage(page, func(b giobackend.ElementBox, info anchorInfo) {
		byPath[info.path] = place{info.sig, b.Y}
	})
	var fromLeaves, toLeaves map[anchorSignature]float64
	for _, c := range candidates {
		info := from.index[c.Node]
		if p, ok := byPath[info.path]; ok && p.sig == info.sig {
			return p.y - c.Y
		}
		if fromLeaves == nil {
			fromLeaves, toLeaves = from.uniqueLeaves(page), to.uniqueLeaves(page)
		}
		_, unique := fromLeaves[info.sig]
		if y, ok := toLeaves[info.sig]; ok && unique && info.leaf {
			return y - c.Y
		}
	}
	return 0
}

// keepReadingPosition scrolls by as much as the content at the top of
// the viewport moved when the page from was replaced. A page still at
// its top stays there.
func (st *browserState) keepReadingPosition(from anchoredPage) {
	pos := &st.scroll.Position
	if st.lastK <= 0 || (pos.First == 0 && pos.Offset <= 0) {
		return
	}
	k := float64(st.lastK)
	to := anchoredPage{st.elemBoxes, st.page.anchors}
	if d := previewAnchorDelta(from, to, pos.First, float64(pos.Offset)/k); d != 0 {
		pos.Offset = max(pos.Offset+int(d*k), 0)
	}
}
