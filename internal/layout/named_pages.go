package layout

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

type fragmentEdges uint8

const (
	continuation fragmentEdges = 1 << iota
	continues
)

type printRun struct {
	name     string
	children map[*dom.Node][]*dom.Node
	edges    map[*dom.Node]fragmentEdges
}

type printPlanner struct {
	styles *css.Computed
	root   *dom.Node
	budget *layouter
	seen   bool
	runs   []printRun
}

// printRuns partitions normal block flow at page-name changes. Each
// run reflows at its page type's width. Ancestors are fragmented, not
// cloned: DOM identities, styles, anchors and source paths are preserved.
func printRuns(body *dom.Node, styles *css.Computed, opt Options) ([]printRun, []*dom.Node, error) {
	if opt.NamedPage == nil || opt.Continuous || opt.Boxes != nil {
		return []printRun{{}}, nil, nil
	}
	st := styles.Style(body)
	base := st.PageName
	if base == "" && body.Parent != nil {
		base = styles.Style(body.Parent).PageName
	}
	if st.Display == "grid" || isFlexDisplay(st.Display) || st.Height != nil {
		return []printRun{{name: base}}, nil, nil
	}
	plan := printPlanner{styles: styles, root: body, budget: &layouter{opt: opt}}
	plan.runs = []printRun{newPrintRun(base)}
	var fixed []*dom.Node
	for _, child := range styles.LayoutChildren(body) {
		if !child.IsText() {
			cs := styles.Style(child)
			if cs.Display != "none" && cs.Position == "fixed" {
				fixed = append(fixed, child)
			}
		}
		plan.add(child, base)
		if plan.budget.err != nil {
			return nil, nil, plan.budget.err
		}
	}
	if len(plan.runs) == 1 {
		return []printRun{{name: plan.runs[0].name}}, nil, nil
	}
	// For boxes shared by successive runs only the outermost fragments
	// get the box's top/bottom decorations and named link destination.
	previous := make(map[*dom.Node]int)
	for i := range plan.runs {
		run := &plan.runs[i]
		for n := range run.children {
			if j, ok := previous[n]; ok {
				plan.runs[j].edges[n] |= continues
				run.edges[n] |= continuation
			}
			previous[n] = i
		}
	}
	return plan.runs, fixed, nil
}

func newPrintRun(name string) printRun {
	return printRun{
		name:     name,
		children: make(map[*dom.Node][]*dom.Node),
		edges:    make(map[*dom.Node]fragmentEdges),
	}
}

func (s *printPlanner) add(n *dom.Node, name string) {
	s.budget.step()
	if s.budget.err != nil {
		return
	}
	st := s.styles.Style(n)
	if s.styles.GeneratedOrigin(n) != nil || !participatesInPrintRun(n, st) {
		s.attach(n)
		return
	}
	if !n.IsText() {
		switch st.Display {
		case "block", "list-item", "table", "flex", "grid":
			if st.PageName != "" {
				name = st.PageName
			}
		}
		if s.hasFragmentableFlow(n, st) {
			for _, c := range s.styles.LayoutChildren(n) {
				s.add(c, name)
				if s.budget.err != nil {
					return
				}
			}
			return
		}
	}
	if !s.seen {
		s.runs[0].name = name
		s.seen = true
	} else if s.runs[len(s.runs)-1].name != name {
		s.runs = append(s.runs, newPrintRun(name))
	}
	s.attach(n)
}

// A wrapper can split at normal block children. Special layouts and
// definite-height containers stay atomic with respect to page names.
func (s *printPlanner) hasFragmentableFlow(n *dom.Node, st *css.Style) bool {
	if st.Display != "block" && st.Display != "list-item" || st.Height != nil || n.Tag == "iframe" || n.Tag == "fieldset" || isReplacedItem(n.Tag) {
		return false
	}
	// Inline-only boxes, including blank boxes with visible decoration,
	// are laid out as units in their parent's flow.
	for _, c := range n.Children {
		if c.IsText() {
			continue
		}
		cs := s.styles.Style(c)
		if isBlockLevel(cs.Display) && participatesInPrintRun(c, cs) {
			return true
		}
	}
	return false
}

func (s *printPlanner) attach(n *dom.Node) {
	run := &s.runs[len(s.runs)-1]
	for p := n.Parent; p != nil; p = n.Parent {
		s.budget.step()
		if s.budget.err != nil {
			return
		}
		children, present := run.children[p]
		if len(children) == 0 || children[len(children)-1] != n {
			run.children[p] = append(children, n)
		}
		if p == s.root || present {
			break
		}
		n = p
	}
}

// Keep fixed body children on every run. This materializes one run's
// extra children at a time; layout work limits remain global.
func (r printRun) addFixedChildren(body *dom.Node, styles *css.Computed, fixed []*dom.Node) {
	if len(fixed) == 0 {
		return
	}
	used := make(map[*dom.Node]bool)
	for _, child := range r.children[body] {
		if !child.IsText() && styles.Style(child).Position == "fixed" {
			used[child] = true
		}
	}
	for _, f := range fixed {
		if !used[f] {
			r.children[body] = append(r.children[body], f)
		}
	}
}

func participatesInPrintRun(n *dom.Node, cs *css.Style) bool {
	if n.IsText() {
		return strings.Trim(n.Text, " \t\n\r\f\v") != ""
	}
	if n.Tag == "input" && strings.EqualFold(n.Attr["type"], "hidden") {
		return false
	}
	return cs.Display != "none" && !outOfFlow(n, cs)
}

// fragmentStyle emulates sliced decorations on the wrapper spanning
// several page types. A box's first and last page keep the original edges.
func fragmentStyle(original *css.Style, edges fragmentEdges) *css.Style {
	if edges == 0 {
		return original
	}
	st := *original
	clearSide := func(side, a, b int) {
		st.Margin[side], st.Padding[side] = css.Length{}, css.Length{}
		st.BorderStyle[side] = "none"
		for _, corner := range []int{a, b} {
			st.BorderRadiusX[corner], st.BorderRadiusY[corner] = css.Length{}, css.Length{}
		}
	}
	if edges&continuation != 0 {
		clearSide(css.Top, css.TopLeft, css.TopRight)
		st.PageBreakBefore = false
	}
	if edges&continues != 0 {
		clearSide(css.Bottom, css.BottomLeft, css.BottomRight)
		st.PageBreakAfter, st.PageBreakAfterAvoid = false, false
	}
	return &st
}
