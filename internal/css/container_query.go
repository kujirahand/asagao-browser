package css

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// @container support (Issue #662 stage 2a).
//
// A @container condition depends on the size of an ancestor query
// container, which is only known during layout. The parser therefore keeps
// the condition unevaluated (containerQuery on every rule inside the block)
// and the cascade evaluates it per element:
//
//   - Before layout, against an approximation: the container's specified
//     width (and height for size containers), when it resolves to an
//     absolute length. Otherwise the condition is false.
//   - During layout, once the container's real content box is known,
//     layout calls Computed.ResolveContainer, which re-evaluates the
//     queries that depend on that container and re-styles the container's
//     subtree when a result changed.
//
// A document without @container rules has a nil Computed.cq and pays
// nothing for any of this.

// Axes a container query reads.
const (
	cqAxisInline uint8 = 1 << iota
	cqAxisBlock
)

// containerQuery is one unevaluated @container prelude.
type containerQuery struct {
	// name is the container-name the query is scoped to; "" is unnamed.
	// It is case-sensitive.
	name string
	// queries is the condition, parsed with the media query grammar
	// (width / height features, and, not).
	queries []mediaQuery
	// axes is the set of axes the condition reads.
	axes uint8
	// never marks conditions that are always false: style() and
	// scroll-state() queries (not evaluated yet), features other than
	// width / height, and syntax errors.
	never bool
}

// parseContainerQuery parses the prelude of @container (after the keyword).
func parseContainerQuery(s string) *containerQuery {
	q := &containerQuery{}
	s = strings.TrimSpace(s)
	if s == "" {
		q.never = true
		return q
	}
	if s[0] != '(' {
		i := strings.IndexAny(s, " \t\r\n(")
		if i < 0 {
			q.never = true
			return q
		}
		switch first := s[:i]; strings.ToLower(first) {
		case "not":
		case "style", "scroll-state":
			q.never = true
			return q
		default:
			if s[i] == '(' || !isContainerName(first) {
				q.never = true
				return q
			}
			q.name = first
			s = strings.TrimSpace(s[i:])
		}
	}
	if ls := strings.ToLower(s); strings.Contains(ls, "style(") || strings.Contains(ls, "scroll-state(") {
		q.never = true
		return q
	}
	q.queries = parseMediaQueryList(s)
	// A container condition is a single query: a list, a media type or
	// "or" (which the media grammar reads as a type) is not valid here.
	if len(q.queries) != 1 || q.queries[0].typ != "" {
		q.never = true
		return q
	}
	for _, c := range q.queries[0].conds {
		switch {
		case c.bad:
			q.never = true
		case c.name == "width":
			q.axes |= cqAxisInline
		case c.name == "height":
			q.axes |= cqAxisBlock
		default:
			q.never = true // orientation, prefers-*: not container features
		}
	}
	if q.axes == 0 {
		q.never = true
	}
	return q
}

// cqFrame is the content box of a query container in CSS px. A dimension
// that is not known (an unresolvable width, an auto height) answers
// every query that reads it with false.
type cqFrame struct {
	w, h           float64
	wKnown, hKnown bool
}

// holds evaluates q against the frame.
func (q *containerQuery) holds(f *cqFrame) bool {
	if q.never || f == nil {
		return false
	}
	if q.axes&cqAxisInline != 0 && !f.wKnown {
		return false
	}
	if q.axes&cqAxisBlock != 0 && !f.hKnown {
		return false
	}
	m := Media{Width: f.w, Height: f.h, HeightKnown: f.hKnown}
	return m.matches(q.queries)
}

// cqState is the container query state of a Computed. It is nil when the
// document has no @container rule.
type cqState struct {
	// frames holds the content box of each query container.
	frames map[*dom.Node]*cqFrame
	// deps records, per container, the queries evaluated against it.
	deps map[*dom.Node]*cqDep
}

func newCQState() *cqState {
	return &cqState{frames: map[*dom.Node]*cqFrame{}, deps: map[*dom.Node]*cqDep{}}
}

// maxCQSnapshots bounds the stored subtree styles per container (one per
// combination of query results).
const maxCQSnapshots = 4

// cqDep is what depends on one container: the queries evaluated against
// it, their results in the styles currently applied, and the subtree
// styles of the result combinations left behind.
type cqDep struct {
	queries []*containerQuery
	index   map[*containerQuery]int
	cur     []bool
	snaps   map[string]*cqSnapshot
	order   []string // snaps keys, oldest first
}

func (d *cqDep) clone() *cqDep {
	c := &cqDep{
		queries: append([]*containerQuery(nil), d.queries...),
		index:   make(map[*containerQuery]int, len(d.index)),
		cur:     append([]bool(nil), d.cur...),
		snaps:   d.snaps,
		order:   d.order,
	}
	for k, v := range d.index {
		c.index[k] = v
	}
	return c
}

func (d *cqDep) key() string {
	b := make([]byte, len(d.cur))
	for i, r := range d.cur {
		if r {
			b[i] = '1'
		} else {
			b[i] = '0'
		}
	}
	return string(b)
}

func (d *cqDep) store(key string, s *cqSnapshot) {
	if d.snaps == nil {
		d.snaps = map[string]*cqSnapshot{}
	}
	if _, ok := d.snaps[key]; !ok {
		if len(d.order) >= maxCQSnapshots {
			delete(d.snaps, d.order[0])
			d.order = append([]string(nil), d.order[1:]...)
		}
		d.order = append(d.order, key)
	}
	d.snaps[key] = s
}

// record notes that q was evaluated against container node with result r.
func (cq *cqState) record(node *dom.Node, q *containerQuery, r bool) {
	d := cq.deps[node]
	if d == nil {
		d = &cqDep{index: map[*containerQuery]int{}}
		cq.deps[node] = d
	}
	if i, ok := d.index[q]; ok {
		d.cur[i] = r
		return
	}
	d.index[q] = len(d.queries)
	d.queries = append(d.queries, q)
	d.cur = append(d.cur, r)
}

// cqContainer returns the node of the query container q is evaluated against
// for an element whose nearest candidate ancestor is start (the parent of
// an element, or the originating element of a pseudo-element), or nil.
// It is the nearest ancestor that has a container-type, carries q's name
// when q has one, and can answer the axes q reads (an inline-size
// container cannot answer block-axis queries). There is no fallback to the
// viewport.
func (c *Computed) cqContainer(start *dom.Node, q *containerQuery) *dom.Node {
	for a := start; a != nil; a = a.Parent {
		st := c.styles[a]
		if !c.ContainerEligible(a, st) {
			continue
		}
		if q.name != "" && !containsString(st.ContainerName, q.name) {
			continue
		}
		if q.axes&cqAxisBlock != 0 && st.ContainerType != "size" {
			continue
		}
		return a
	}
	return nil
}

// containmentEligible reports whether the box of n with computed style
// st can establish containment at all. It is the box-eligibility core
// shared by ContainerEligible and SizeContainment.
//
// A box is ineligible when it has no principal box or cannot contain
// others in the sense of CSS Containment: display none / contents,
// tables and table-internal boxes, ruby, replaced elements and form
// controls (a button is eligible only when its contents flow, i.e. it
// has an in-flow block-level child), and in-flow inline boxes. An
// inline box in a blockified context — floated, absolutely positioned,
// or a flex / grid item — is eligible, matching layout, which blockifies
// it there.
//
// A nil Computed is supported: eligibility that depends only on n and
// st is still decided, while parent- and child-dependent conditions
// read as false.
func (c *Computed) containmentEligible(n *dom.Node, st *Style) bool {
	if n == nil || st == nil {
		return false
	}
	switch st.Display {
	case "none", "contents", "table", "inline-table",
		"table-row", "table-row-group", "table-cell", "table-column",
		"table-column-group", "table-header-group", "table-footer-group",
		"ruby", "ruby-base", "ruby-text", "ruby-base-container",
		"ruby-text-container":
		return false
	}
	if st.Display == "inline" {
		blockified := st.Float != "none" ||
			st.Position == "absolute" || st.Position == "fixed"
		if !blockified && c != nil && n.Parent != nil {
			if parent := c.cascadedStyle(n.Parent); parent != nil {
				switch parent.Display {
				case "flex", "inline-flex", "grid", "inline-grid":
					blockified = true
				}
			}
		}
		if !blockified {
			return false
		}
	}
	switch n.Tag {
	case "input", "select", "textarea", "progress", "meter", "img", "canvas", "svg",
		"iframe", "video", "object", "embed":
		return false
	case "button":
		if c == nil {
			return false
		}
		for _, child := range c.LayoutChildren(n) {
			if child == nil || child.IsText() {
				continue
			}
			cs := c.cascadedStyle(child)
			if cs == nil || cs.Float != "none" ||
				cs.Position == "absolute" || cs.Position == "fixed" {
				continue
			}
			switch cs.Display {
			case "block", "list-item", "table", "table-row", "table-cell",
				"table-row-group", "table-caption", "flex", "inline-flex", "grid":
				return true
			}
		}
		return false
	}
	return true
}

// SizeContainment reports the size containment applying to each axis of
// n with computed style st (Issue #662 stage 3). container-type: size
// and contain: size give (true, true), while container-type: inline-size
// and contain: inline-size give (true, false). The axes from both sources
// are unioned. contain alone never makes a query container; that remains
// ContainerEligible's rule.
func (c *Computed) SizeContainment(n *dom.Node, st *Style) (inline, block bool) {
	if n == nil || st == nil {
		return false, false
	}
	inline = st.ContainerType == "inline-size" || st.ContainerType == "size" ||
		st.Contain&containSize != 0 || st.Contain&containInlineSize != 0
	block = st.ContainerType == "size" || st.Contain&containSize != 0
	if !inline && !block {
		return false, false
	}
	if !c.containmentEligible(n, st) {
		return false, false
	}
	return inline, block
}

// ContainerEligible reports whether n can serve as a query container
// with computed style st (Issue #662 stage 2b). It is the single
// eligibility rule shared by the cascade (container selection, the
// approximation frame, ResolveContainer) and by layout (whether a box
// establishes a container at all). The box-eligibility part lives in
// containmentEligible, shared with SizeContainment: a query container
// additionally needs a container-type, and contain: size alone does not
// make one.
func (c *Computed) ContainerEligible(n *dom.Node, st *Style) bool {
	if n == nil || st == nil {
		return false
	}
	if st.ContainerType != "inline-size" && st.ContainerType != "size" {
		return false
	}
	return c.containmentEligible(n, st)
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// cqHolds evaluates every query of a nested @container stack for an
// element, recording the dependencies. It does not stop at the first
// false result: a later query against another container must still be
// recorded, or that container could never re-resolve it.
func (cs *cascader) cqHolds(start *dom.Node, stack []*containerQuery) bool {
	c := cs.c
	all := true
	for _, q := range stack {
		if q.never {
			all = false
			continue
		}
		node := c.cqContainer(start, q)
		if node == nil {
			all = false
			continue
		}
		f := c.cq.frames[node]
		r := q.holds(f)
		c.cq.record(node, q, r)
		if !r {
			all = false
		}
	}
	return all
}

// filterContainer drops the matched rules whose @container conditions do
// not hold. start is the first ancestor to consider as a container. The
// slice is filtered in place (it is the rule index's scratch buffer).
func (cs *cascader) filterContainer(start *dom.Node, ms []matched) []matched {
	if cs.c.cq == nil || len(ms) == 0 {
		return ms
	}
	out := ms[:0]
	for _, m := range ms {
		if len(m.cq) == 0 || cs.cqHolds(start, m.cq) {
			out = append(out, m)
		}
	}
	return out
}

// approxFrame records the approximate content box of container n before
// layout: its specified width (and height for size containers) when they
// resolve without a layout; otherwise the dimension is unknown.
func (cs *cascader) approxFrame(n *dom.Node, s *Style) {
	f := &cqFrame{}
	vp := s.viewport()
	// px resolves a specified size to the content-box size in CSS px. For
	// border-box sizing the padding and border of the axis are removed.
	px := func(l *Length, a, b int) (float64, bool) {
		if l == nil || l.HasPercent() {
			return 0, false
		}
		pt := l.ResolveVP(vp, s.FontSize.Value, s.RemBase(), 0)
		if s.BorderBox {
			for _, i := range [2]int{a, b} {
				if s.Padding[i].HasPercent() {
					return 0, false
				}
				pt -= s.Padding[i].ResolveVP(vp, s.FontSize.Value, s.RemBase(), 0)
				if bs := s.BorderStyle[i]; bs != "none" && bs != "" && bs != "hidden" {
					pt -= s.BorderWidth[i].ResolveVP(vp, s.FontSize.Value, s.RemBase(), 0)
				}
			}
		}
		if pt < 0 {
			pt = 0
		}
		return pt / 0.75, true
	}
	// pxDirect resolves contain-intrinsic-* as a content size; box-sizing
	// conversion does not apply.
	pxDirect := func(l *Length) (float64, bool) {
		if l == nil || l.HasPercent() {
			return 0, false
		}
		pt := l.ResolveVP(vp, s.FontSize.Value, s.RemBase(), 0)
		if pt < 0 {
			pt = 0
		}
		return pt / 0.75, true
	}
	if s.WidthKeyword == "" {
		f.w, f.wKnown = px(s.Width, 3, 1) // left, right
	}
	if s.ContainerType == "size" {
		f.h, f.hKnown = px(s.Height, 0, 2) // top, bottom
	}
	if s.ContainerType == "size" && !f.hKnown && s.Height == nil {
		_, block := cs.c.SizeContainment(n, s)
		if block {
			// A contained auto height is content-independent. Its base is
			// contain-intrinsic-height, or 0 when absent; percentage intrinsic
			// and min-height values remain unknown for layout to settle.
			base := 0.0
			intrinsicOK := true
			if s.ContainIntrinsicH != nil {
				base, intrinsicOK = pxDirect(s.ContainIntrinsicH)
			}
			if intrinsicOK {
				if s.MinHeight == nil {
					f.h = base
					f.hKnown = true
				} else if h, ok := px(s.MinHeight, 0, 2); ok {
					if h < 0 {
						h = 0
					}
					if h > base {
						base = h
					}
					f.h = base
					f.hKnown = true
				}
			}
		}
	}
	cs.c.cq.frames[n] = f
}

// cqSnapshot is the styles of a container's subtree (excluding the
// container itself) under one combination of query results.
type cqSnapshot struct {
	styles     map[*dom.Node]*Style
	origins    map[*dom.Node]map[string]DeclOrigin
	generated  map[*dom.Node][]*dom.Node
	genOrigins map[*dom.Node]*dom.Node
	summaries  map[*dom.Node]bool
	backdrops  map[*dom.Node]*Color
	// deps and frames are the state of containers nested in the subtree,
	// so that restoring the styles also restores which results they
	// reflect.
	deps   map[*dom.Node]*cqDep
	frames map[*dom.Node]*cqFrame
}

// subtreeNodes lists the descendants of n, including generated
// pseudo-element and default summary nodes (but not n).
func (c *Computed) subtreeNodes(n *dom.Node) []*dom.Node {
	var out []*dom.Node
	var visit func(x *dom.Node, root bool)
	visit = func(x *dom.Node, root bool) {
		if !root {
			out = append(out, x)
		}
		kids := x.Children
		if g, ok := c.generated[x]; ok {
			kids = g
		}
		for _, ch := range kids {
			visit(ch, false)
		}
		if x.ShadowRoot != nil {
			for _, ch := range x.ShadowRoot.Children {
				visit(ch, false)
			}
		}
	}
	visit(n, true)
	return out
}

// cqCapture copies the subtree state of n.
func (c *Computed) cqCapture(n *dom.Node) *cqSnapshot {
	snap := &cqSnapshot{
		styles:     map[*dom.Node]*Style{},
		origins:    map[*dom.Node]map[string]DeclOrigin{},
		generated:  map[*dom.Node][]*dom.Node{},
		genOrigins: map[*dom.Node]*dom.Node{},
		summaries:  map[*dom.Node]bool{},
		backdrops:  map[*dom.Node]*Color{},
		deps:       map[*dom.Node]*cqDep{},
		frames:     map[*dom.Node]*cqFrame{},
	}
	if g, ok := c.generated[n]; ok {
		snap.generated[n] = g
	}
	for _, x := range c.subtreeNodes(n) {
		if v, ok := c.styles[x]; ok {
			snap.styles[x] = v
		}
		if v, ok := c.origins[x]; ok {
			snap.origins[x] = v
		}
		if v, ok := c.generated[x]; ok {
			snap.generated[x] = v
		}
		if v, ok := c.generatedOrigins[x]; ok {
			snap.genOrigins[x] = v
		}
		if c.defaultSummaries[x] {
			snap.summaries[x] = true
		}
		if v, ok := c.backdrops[x]; ok {
			snap.backdrops[x] = v
		}
		if d, ok := c.cq.deps[x]; ok {
			snap.deps[x] = d.clone()
		}
		if f, ok := c.cq.frames[x]; ok {
			cp := *f
			snap.frames[x] = &cp
		}
	}
	return snap
}

// cqClear removes the style state of the subtree of n (not n's own style).
func (c *Computed) cqClear(n *dom.Node) {
	for _, x := range c.subtreeNodes(n) {
		delete(c.styles, x)
		delete(c.origins, x)
		delete(c.generated, x)
		delete(c.generatedOrigins, x)
		delete(c.defaultSummaries, x)
		delete(c.backdrops, x)
		delete(c.cq.deps, x)
		delete(c.cq.frames, x)
	}
	delete(c.generated, n)
}

// cqRestore replaces the subtree state of n with a snapshot.
func (c *Computed) cqRestore(n *dom.Node, snap *cqSnapshot) {
	c.cqClear(n)
	for x, v := range snap.styles {
		c.styles[x] = v
	}
	for x, v := range snap.origins {
		c.origins[x] = v
	}
	for x, v := range snap.generated {
		if c.generated == nil {
			c.generated = map[*dom.Node][]*dom.Node{}
		}
		c.generated[x] = v
	}
	for x, v := range snap.genOrigins {
		if c.generatedOrigins == nil {
			c.generatedOrigins = map[*dom.Node]*dom.Node{}
		}
		c.generatedOrigins[x] = v
	}
	for x := range snap.summaries {
		if c.defaultSummaries == nil {
			c.defaultSummaries = map[*dom.Node]bool{}
		}
		c.defaultSummaries[x] = true
	}
	for x, v := range snap.backdrops {
		if c.backdrops == nil {
			c.backdrops = map[*dom.Node]*Color{}
		}
		c.backdrops[x] = v
	}
	for x, d := range snap.deps {
		c.cq.deps[x] = d.clone()
	}
	for x, f := range snap.frames {
		cp := *f
		c.cq.frames[x] = &cp
	}
}

// ResolveContainer tells the cascade the real content box of the query
// container n, in CSS px, as laid out. hKnown reports whether h is a
// definite height (only a size container answers height queries; with an
// auto height they read false). It re-evaluates the @container queries
// that were evaluated against n and, when a result changed, re-styles
// n's subtree (the children and the generated ::before / ::after of n,
// with n's style as their parent) and returns true; the caller must then
// re-read the styles of the subtree. It returns false, and changes
// nothing, when no query depends on n or every result is unchanged.
//
// Unlike the rest of Computed, which is immutable once ComputeStyles
// returns, a Computed that has @container rules changes during layout:
// the Style pointers of a subtree are replaced, never mutated in place
// (layout memoizes on *Style identity), so a stale memo cannot hit. A
// Computed must not be shared by concurrent layouts. The number of nodes
// re-styled is added to ContainerRewalks.
func (c *Computed) ResolveContainer(n *dom.Node, w, h float64, hKnown bool) bool {
	if c == nil || c.cq == nil {
		return false
	}
	dep := c.cq.deps[n]
	st := c.styles[n]
	if dep == nil || st == nil || !c.ContainerEligible(n, st) {
		return false
	}
	f := &cqFrame{w: w, h: h, wKnown: true, hKnown: hKnown && st.ContainerType == "size"}
	c.cq.frames[n] = f
	next := make([]bool, len(dep.queries))
	changed := false
	for i, q := range dep.queries {
		next[i] = q.holds(f)
		if next[i] != dep.cur[i] {
			changed = true
		}
	}
	if !changed {
		return false
	}
	// Leave the current state in a snapshot so that a later return to the
	// same results (during a scratch measurement, say) restores the very
	// same Style pointers. Capturing, clearing and restoring each walk
	// the whole subtree, so they are charged to ContainerRewalks just
	// like a fresh re-cascade: otherwise a container whose results keep
	// flipping between known snapshots would re-process its subtree
	// without ever touching the layout work budget.
	scanned := len(c.subtreeNodes(n))
	dep.store(dep.key(), c.cqCapture(n))
	c.cqRewalks += scanned
	dep.cur = next
	if snap, ok := dep.snaps[dep.key()]; ok {
		c.cqRestore(n, snap)
		c.cqRewalks += scanned
		return true
	}
	c.cqClear(n)
	c.cqRewalks += scanned
	cs := c.cascader
	before := cs.styled
	cs.walkChildren(n, st)
	c.cqRewalks += cs.styled - before
	return true
}

// ContainerRewalks returns the total number of subtree nodes
// ResolveContainer has processed so far: freshly re-styled nodes plus the
// nodes scanned to capture, clear or restore a snapshot. Layout reads it
// to charge that work to its work budget.
func (c *Computed) ContainerRewalks() int {
	if c == nil {
		return 0
	}
	return c.cqRewalks
}
