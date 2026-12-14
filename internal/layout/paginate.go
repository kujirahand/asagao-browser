package layout

import (
	"github.com/kujirahand/asagao-browser/internal/css"
	"sort"
	"strconv"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

const pageEps = 0.01

// srcOf describes the element behind n for Item.Source: nil for a nil node;
// for a text node the tag, id and path come from its parent element and the
// line from the node itself (it inherits the parent's). Results are memoized
// per node, so the items of one element share a value.
func (l *layouter) srcOf(n *dom.Node) *ItemSource {
	if n == nil {
		return nil
	}
	if s, ok := l.srcs[n]; ok {
		return s
	}
	el := n
	if n.IsText() {
		el = n.Parent
	}
	if origin := l.styles.GeneratedOrigin(el); origin != nil {
		el = origin
	}
	var s *ItemSource
	if el != nil {
		s = &ItemSource{Line: n.Line, Tag: el.Tag, ID: el.Attr["id"], Path: l.nodePath(el)}
	}
	if l.srcs == nil {
		l.srcs = map[*dom.Node]*ItemSource{}
	}
	l.srcs[n] = s
	return s
}

// nodePath returns dom.NodePath(el) for an element node, memoized. A miss
// fills the paths of all element children of el's parent in one pass, so a
// flat parent costs O(children) in total instead of per call.
func (l *layouter) nodePath(el *dom.Node) string {
	if p, ok := l.paths[el]; ok {
		return p
	}
	if l.paths == nil {
		l.paths = map[*dom.Node]string{}
	}
	parent := el.Parent
	if parent == nil || parent.IsText() || parent.Tag == "" {
		p := dom.NodePath(el)
		l.paths[el] = p
		return p
	}
	parentPath := l.nodePath(parent)
	counts := map[string]int{}
	for _, c := range parent.Children {
		if c.IsText() {
			continue
		}
		counts[c.Tag]++
		switch c.Tag {
		case "html", "head", "body":
			l.paths[c] = parentPath + "/" + c.Tag
		default:
			l.paths[c] = parentPath + "/" + c.Tag + "[" + strconv.Itoa(counts[c.Tag]) + "]"
		}
	}
	if p, ok := l.paths[el]; ok {
		return p
	}
	// el is not among its parent's children (an inconsistent tree):
	// defer to NodePath rather than returning "" or rescanning per call.
	p := dom.NodePath(el)
	l.paths[el] = p
	return p
}

// paginate chooses page start positions in flow space and maps every
// primitive to its page.
func (l *layouter) paginate(bottom float64) []*Page {
	o := l.opt
	avail := o.PageHeight - o.MarginTop - o.MarginBottom
	starts := []float64{0}
	// banded is the full continuous height when MaxPageHeight split
	// the page into bands, zero otherwise.
	var banded float64
	if o.Continuous {
		for _, u := range l.units {
			bottom = max(bottom, u.bottom)
		}
		// The page is sized to the content once there is any, and it
		// always grows to cover content past the default height —
		// including documents whose only content is out of flow
		// (positioned boxes create no units).
		if len(l.units) > 0 || bottom > o.PageHeight {
			o.PageHeight = max(0, bottom+o.MarginTop+o.MarginBottom)
		}
		if o.MaxPageHeight > 0 && o.PageHeight > o.MaxPageHeight {
			// Split the tall page into bands of MaxPageHeight so a
			// raster backend can hold each band's bitmap (Issue
			// #356). The bands reuse the paged conversion below:
			// starts are the band tops in flow coordinates and the
			// last band is shortened to the remainder afterwards.
			starts = starts[:0]
			for s := 0.0; s < o.PageHeight; s += o.MaxPageHeight {
				starts = append(starts, s)
			}
			banded = o.PageHeight
			o.PageHeight = o.MaxPageHeight
		}
	} else {
		var sim pageSim
		for _, u := range l.units {
			if sim.feed(u, avail) && sim.breakAt > starts[len(starts)-1]+pageEps {
				starts = append(starts, sim.breakAt)
			}
		}
	}

	pages := make([]*Page, len(starts))
	for i := range pages {
		pages[i] = &Page{Width: o.PageWidth, Height: o.PageHeight}
	}
	if banded > 0 {
		// The last band takes only the remaining height.
		pages[len(pages)-1].Height = banded - starts[len(starts)-1]
	}

	pageOf := func(y float64) int {
		k := sort.Search(len(starts), func(i int) bool { return starts[i] > y+pageEps }) - 1
		return max(k, 0)
	}
	// span clips the vertical extent [y, y+h] to page k.
	span := func(k int, y, h float64) (top, bot float64) {
		top, bot = max(y, starts[k]), y+h
		if k+1 < len(starts) {
			bot = min(bot, starts[k+1])
		}
		return top, bot
	}
	off := func(k int) float64 { return o.MarginTop - starts[k] }
	// Pin metadata (Issue #284) is stamped only in continuous
	// output: paginated output already repeats fixed content per
	// page and has no scrolling viewport to pin to. The pins are
	// converted to page coordinates (flow + the page offset).
	var pagePins map[*dom.Node]*Pin
	if o.Continuous {
		if pins := l.buildPins(); len(pins) > 0 {
			pagePins = make(map[*dom.Node]*Pin, len(pins))
			for n, pin := range pins {
				cp := *pin
				cp.Y += off(0)
				cp.VY += off(0)
				cp.CBY += off(0)
				pagePins[n] = &cp
				pages[0].Pins = append(pages[0].Pins, &cp)
			}
		}
	}

	// position:fixed content repeats on every page: duplicate its
	// primitives once per extra page, shifted to that page's start.
	// (In continuous output there is a single page, so nothing
	// duplicates; pinning fixed content to the viewport while
	// scrolling is a viewer concern, not pagination's.)
	prims := l.prims
	if !o.Continuous && len(starts) > 1 {
		expanded := make([]prim, 0, len(prims))
		for i := range prims {
			p := prims[i]
			expanded = append(expanded, p)
			switch p.kind {
			case pFill, pRoundStroke, pHLine, pVLine, pText, pImage, pBgImage, pGradient, pLink:
			default:
				continue
			}
			if !l.primIsFixed(&p) {
				continue
			}
			for k := 1; k < len(starts); k++ {
				q := p
				q.y += starts[k] - starts[0]
				if q.kind == pBgImage {
					q.oy += starts[k] - starts[0]
				}
				if q.kind == pGradient {
					q.gy += starts[k] - starts[0]
				}
				expanded = append(expanded, q)
			}
		}
		prims = expanded
	}

	// openClips tracks the overflow clip currently open in each
	// page's item list (Issue #384), in flow coordinates. syncClip
	// reconciles page k's open clip with the clip a primitive
	// carries, emitting the ClipItem transitions paint order needs.
	type openClip struct {
		c   primClip
		pin *Pin
	}
	openClips := make([]*openClip, len(pages))
	syncClip := func(k int, c *primClip, pin *Pin) {
		cur := openClips[k]
		if c == nil && cur == nil {
			return
		}
		if c != nil && cur != nil && cur.c == *c && cur.pin == pin {
			return
		}
		if cur != nil {
			pages[k].Items = append(pages[k].Items, ClipItem{End: true, Pin: cur.pin})
			openClips[k] = nil
		}
		if c != nil {
			// An axis that does not clip gets an extent far
			// beyond any page, so only the clipping axes bound
			// the item.
			x, w, y, h := c.x, c.w, c.y, c.h
			if !c.cx {
				x, w = -1e6, 2e6
			}
			if !c.cy {
				y, h = -1e6, 2e6
			}
			pages[k].Items = append(pages[k].Items, ClipItem{X: x, Y: y + off(k), W: w, H: h, Pin: pin})
			openClips[k] = &openClip{c: *c, pin: pin}
		}
	}

	// openGroups tracks the opacity groups (Issue #695) open in each
	// page's item list, outermost first. syncGroups reconciles them
	// with the groups a primitive paints in: groups are opened outside
	// the overflow clip, so the clip is closed before any group
	// changes. A group interrupted by other content (paint order or a
	// page break) is reopened as a new group with the same alpha.
	type openGroup struct {
		node *dom.Node
		pin  *Pin
	}
	openGroups := make([][]openGroup, len(pages))
	closeClip := func(k int) {
		if cur := openClips[k]; cur != nil {
			pages[k].Items = append(pages[k].Items, ClipItem{End: true, Pin: cur.pin})
			openClips[k] = nil
		}
	}
	syncGroups := func(k int, gs []opGroup, pin *Pin) {
		cur := openGroups[k]
		n := 0
		for n < len(cur) && n < len(gs) && cur[n].node == gs[n].node && cur[n].pin == pin {
			n++
		}
		if n == len(cur) && n == len(gs) {
			return
		}
		closeClip(k)
		for i := len(cur) - 1; i >= n; i-- {
			pages[k].Items = append(pages[k].Items, ClipItem{End: true, Pin: cur[i].pin})
		}
		cur = cur[:n]
		for _, g := range gs[n:] {
			pages[k].Items = append(pages[k].Items, ClipItem{X: -1e6, Y: -1e6, W: 2e6, H: 2e6, Opacity: g.alpha, Pin: pin})
			cur = append(cur, openGroup{g.node, pin})
		}
		openGroups[k] = cur
	}

	for _, p := range prims {
		from := p.from
		if from == nil {
			from = p.node
		}
		pin := primPin(pagePins, &p)
		var src ItemSource
		switch p.kind {
		case pFill, pRoundStroke, pHLine, pVLine, pText, pImage, pBgImage, pGradient:
			if s := l.srcOf(from); s != nil {
				src = *s
				if l.styles != nil {
					switch p.kind {
					case pText:
						if orig, prop, ok := l.styles.Origin(from, "color"); ok {
							src.CSS = orig.Describe(prop)
						}
					case pFill:
						if orig, prop, ok := l.styles.Origin(from, "background-color", "background"); ok {
							src.CSS = orig.Describe(prop)
						}
					case pGradient:
						if orig, prop, ok := l.styles.Origin(from, "background-image", "background"); ok {
							src.CSS = orig.Describe(prop)
						}
					}
				}
			}
		}
		switch p.kind {
		case pLink:
			k := pageOf(p.y)
			pages[k].Links = append(pages[k].Links, Link{Href: p.text, X: p.x, Y: p.y + off(k), W: p.w, H: p.h, Node: p.node, Pin: pin})
		case pLabel:
			k := pageOf(p.y)
			pages[k].Labels = append(pages[k].Labels, Link{X: p.x, Y: p.y + off(k), W: p.w, H: p.h, Node: p.node, Pin: pin})
		case pControl:
			k := pageOf(p.y)
			pages[k].Controls = append(pages[k].Controls, Control{Node: p.node, Kind: p.text, X: p.x, Y: p.y + off(k), W: p.w, H: p.h, FontSize: p.fs, TextColor: p.color, Baseline: p.base, Pin: pin, anchor: p.anchor})
		case pTarget:
			k := pageOf(p.w)
			pages[k].Targets = append(pages[k].Targets, Target{ID: p.id, Title: p.text, Level: p.level, X: p.x, Y: max(p.y, starts[k]) + off(k)})
		case pFill:
			for k := pageOf(p.y); k <= pageOf(p.y+p.h-pageEps); k++ {
				if top, bot := span(k, p.y, p.h); bot-top > pageEps {
					syncGroups(k, p.groups, pin)
					syncClip(k, p.clip, pin)
					c := p.color
					pages[k].Items = append(pages[k].Items, RectItem{X: p.x, Y: top + off(k), W: p.w, H: bot - top, Fill: &c, RadiusX: p.rx, RadiusY: p.ry, Control: p.node, Pin: pin, Source: src})
				}
			}
		case pRoundStroke:
			for k := pageOf(p.y); k <= pageOf(p.y+p.h-pageEps); k++ {
				if top, bot := span(k, p.y, p.h); bot-top > pageEps {
					syncGroups(k, p.groups, pin)
					syncClip(k, p.clip, pin)
					c := p.color
					pages[k].Items = append(pages[k].Items, RectItem{X: p.x, Y: top + off(k), W: p.w, H: bot - top, Stroke: &c, LineWidth: p.lw, RadiusX: p.rx, RadiusY: p.ry, Pin: pin, Source: src})
				}
			}
		case pHLine:
			k := pageOf(p.y)
			y := p.y + off(k)
			syncGroups(k, p.groups, pin)
			syncClip(k, p.clip, pin)
			pages[k].Items = append(pages[k].Items, LineItem{X1: p.x, Y1: y, X2: p.x + p.w, Y2: y, LineWidth: p.lw, Color: p.color, Style: p.style, Pin: pin, Source: src})
		case pVLine:
			for k := pageOf(p.y); k <= pageOf(p.y+p.h-pageEps); k++ {
				if top, bot := span(k, p.y, p.h); bot-top > pageEps {
					syncGroups(k, p.groups, pin)
					syncClip(k, p.clip, pin)
					pages[k].Items = append(pages[k].Items, LineItem{X1: p.x, Y1: top + off(k), X2: p.x, Y2: bot + off(k), LineWidth: p.lw, Color: p.color, Style: p.style, Pin: pin, Source: src})
				}
			}
		case pText:
			k := pageOf(p.y)
			syncGroups(k, p.groups, pin)
			syncClip(k, p.clip, pin)
			var unselectable bool
			var selection css.SelectionStyle
			if p.from != nil {
				style := l.styles.Style(p.from)
				unselectable, selection = style.UserSelect == "none", style.Selection
			}
			pages[k].Items = append(pages[k].Items, TextItem{Text: p.text, X: p.x, Y: p.y + off(k), Size: p.size,
				Unselectable: unselectable, Selection: selection,
				Bold: p.bold, Italic: p.italic, Face: p.face, Color: p.color, Underline: p.underline, LineThrough: p.strike, Control: p.node, Pin: pin, Source: src})
		case pImage:
			k := pageOf(p.y)
			it := ImageItem{Src: p.src, Dir: p.dir, X: p.x, Y: p.y + off(k), W: p.w, H: p.h, Node: p.from, Opacity: p.opacity, Pin: pin, Source: src}
			if p.ofit != "" && p.ofit != "fill" && p.oiw > 0 && p.oih > 0 && p.w > 0 && p.h > 0 {
				dx, dy, cw, ch := l.objectFitRect(&p)
				it.X, it.Y, it.W, it.H = p.x+dx, p.y+off(k)+dy, cw, ch
				if dx < 0 || dy < 0 || dx+cw > p.w || dy+ch > p.h {
					it.ClipX, it.ClipY, it.ClipW, it.ClipH = p.x, p.y+off(k), p.w, p.h
				}
			}
			syncGroups(k, p.groups, pin)
			syncClip(k, p.clip, pin)
			pages[k].Items = append(pages[k].Items, it)
		case pBgImage:
			for k := pageOf(p.y); k <= pageOf(p.y+p.h-pageEps); k++ {
				if top, bot := span(k, p.y, p.h); bot-top > pageEps {
					syncGroups(k, p.groups, pin)
					syncClip(k, p.clip, pin)
					pages[k].Items = append(pages[k].Items, BackgroundImageItem{
						Src: p.src, Dir: p.dir,
						X: p.x, Y: top + off(k), W: p.w, H: bot - top,
						RadiusX: p.rx, RadiusY: p.ry,
						OriginX: p.ox, OriginY: p.oy + off(k),
						TileW: p.tw, TileH: p.th,
						RepeatX: p.repX, RepeatY: p.repY,
						Opacity: p.opacity, Pin: pin, Source: src,
					})
				}
			}
		case pGradient:
			for k := pageOf(p.y); k <= pageOf(p.y+p.h-pageEps); k++ {
				if top, bot := span(k, p.y, p.h); bot-top > pageEps {
					syncGroups(k, p.groups, pin)
					syncClip(k, p.clip, pin)
					pages[k].Items = append(pages[k].Items, GradientItem{
						X: p.x, Y: top + off(k), W: p.w, H: bot - top,
						RadiusX: p.rx, RadiusY: p.ry,
						GradX: p.gx, GradY: p.gy + off(k), GradW: p.gw, GradH: p.gh,
						VX: p.vx, VY: p.vy, LineLen: p.lineLen,
						Stops: p.stops, Source: src,
						Kind: p.gkind, CX: p.gcx, CY: p.gcy, RX: p.grx, RY: p.gry,
						From: p.gfrom, Repeat: p.grepeat,
						Pin: pin,
					})
				}
			}
		case pFrame:
			// The frame is never split: it goes whole on the page of its top.
			k := pageOf(p.y)
			y := p.y + off(k)
			// An overflow clip around the frame stays open across
			// the frame's own clip pair, which nests inside it.
			syncGroups(k, p.groups, pin)
			syncClip(k, p.clip, pin)
			pages[k].Items = append(pages[k].Items, ClipItem{X: p.x, Y: y, W: p.w, H: p.h, Pin: pin})
			for _, it := range p.items {
				// The frame's content moves with the frame: when
				// the frame element itself is pinned, its content
				// takes the frame's pin (translate dropped any
				// pin of the frame document itself).
				pages[k].Items = append(pages[k].Items, setItemPin(translate(it, p.x, y), pin))
			}
			pages[k].Items = append(pages[k].Items, ClipItem{End: true, Pin: pin})
		}
	}
	for k := range pages {
		closeClip(k)
		for i := len(openGroups[k]) - 1; i >= 0; i-- {
			pages[k].Items = append(pages[k].Items, ClipItem{End: true, Pin: openGroups[k][i].pin})
		}
	}
	// Drop pages that carry no content of their own. An empty page-break
	// element can start a page and then force the following content onto
	// yet another page, and a block whose border box crosses a page
	// boundary by a fraction of a point leaves stray border fragments on
	// the next page. Both would otherwise surface as phantom blank pages.
	// (A deliberately blank page cannot be expressed yet.)
	if banded > 0 {
		// Bands are positional slices of one page: a band holding
		// only fills still carries pixels, and dropping it would
		// lose them and break the stack order (Issue #356).
		return pages
	}
	hasContent := func(pg *Page) bool {
		for _, it := range pg.Items {
			switch it.(type) {
			case TextItem, ImageItem, BackgroundImageItem, GradientItem, ClipItem:
				return true
			}
		}
		return false
	}
	kept := pages[:0]
	for _, pg := range pages {
		if hasContent(pg) {
			kept = append(kept, pg)
		}
	}
	if len(kept) == 0 {
		kept = pages[:1]
	}
	return kept
}

// objectFitRect resolves object-fit for an image whose content box is
// (w, h) and whose intrinsic size is (iw, ih) in points. It returns the
// concrete rect's offset from the box's top-left and its size. The
// caller clips to the box when the rect extends outside it.
func (l *layouter) objectFitRect(p *prim) (dx, dy, w, h float64) {
	iw, ih := p.oiw, p.oih
	switch p.ofit {
	case "contain":
		s := min(p.w/iw, p.h/ih)
		w, h = iw*s, ih*s
	case "cover":
		s := max(p.w/iw, p.h/ih)
		w, h = iw*s, ih*s
	case "none":
		w, h = iw, ih
	case "scale-down":
		s := min(1.0, min(p.w/iw, p.h/ih))
		w, h = iw*s, ih*s
	default: // fill and anything unknown
		return 0, 0, p.w, p.h
	}
	rootFS := p.orootFS
	if rootFS == 0 {
		rootFS = css.RootFontSize
	}
	dx = bgOffset(l.vp, p.oposX, p.w, w, p.ofs, rootFS)
	dy = bgOffset(l.vp, p.oposY, p.h, h, p.ofs, rootFS)
	return dx, dy, w, h
}
