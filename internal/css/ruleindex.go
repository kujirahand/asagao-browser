package css

import (
	"cmp"
	"slices"
	"sort"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// indexEntry is one selector of one rule, with its specificity precomputed.
type indexEntry struct {
	rule, sel int
	a, b, c   int
}

// ruleIndex narrows the rules worth testing for a node by the rightmost
// compound of each selector (a necessary condition for a match). Entries
// are numbered in rule/selector order and live in exactly one bucket.
type ruleIndex struct {
	rules     []rule
	entries   []indexEntry
	byID      map[string][]int
	byClass   map[string][]int
	byTag     map[string][]int
	universal []int

	// Scratch buffers reused by match. Per-call indexes serve one
	// ComputeStyles walk at a time and every caller fully consumes
	// the returned slice before the next match on the same index
	// (the UA and author indexes are distinct instances, so
	// styleNode holding both results at once is safe). The one
	// exception is uaIndex, a package-level instance shared by
	// concurrent conversions: it is marked shared and match
	// allocates fresh buffers for it, as it did before the scratch.
	shared      bool
	candScratch []int
	outScratch  []matched
}

func newRuleIndex(rules []rule) *ruleIndex {
	ix := &ruleIndex{
		rules:   rules,
		byID:    map[string][]int{},
		byClass: map[string][]int{},
		byTag:   map[string][]int{},
	}
	for i, r := range rules {
		for j, sel := range r.sels {
			if sel.never || len(sel.parts) == 0 {
				continue
			}
			last := sel.parts[len(sel.parts)-1]
			if last.pseudoElem != "" {
				continue // a compound with a pseudo-element never matches an element
			}
			a, b, c := sel.specificity()
			if isGeneratedPseudo(sel.pseudoElem) && last.pseudoElem == "" {
				c++ // matching compounds omit the pseudo-element
			}
			id := len(ix.entries)
			ix.entries = append(ix.entries, indexEntry{rule: i, sel: j, a: a, b: b, c: c})
			switch {
			case last.id != "":
				ix.byID[last.id] = append(ix.byID[last.id], id)
			case len(last.classes) > 0:
				ix.byClass[last.classes[0]] = append(ix.byClass[last.classes[0]], id)
			case last.tag != "" && last.tag != "*":
				ix.byTag[last.tag] = append(ix.byTag[last.tag], id)
			default:
				ix.universal = append(ix.universal, id)
			}
		}
	}
	return ix
}

// match returns the declaration blocks of rules matching n, sorted by
// layer, specificity and then source order.
func (ix *ruleIndex) match(n *dom.Node, def definedFn) []matched {
	if len(ix.entries) == 0 {
		return nil
	}
	var cand []int
	var out []matched
	if ix.shared {
		cand = append([]int(nil), ix.universal...)
	} else {
		cand = append(ix.candScratch[:0], ix.universal...)
		out = ix.outScratch[:0]
	}
	if n.Tag != "" {
		cand = append(cand, ix.byTag[n.Tag]...)
	}
	if id, ok := n.Attr["id"]; ok && id != "" {
		cand = append(cand, ix.byID[id]...)
	}
	if cls, ok := n.Attr["class"]; ok && len(ix.byClass) > 0 {
		var seen []string
		for _, c := range strings.Fields(cls) {
			dup := false
			for _, s := range seen {
				if s == c {
					dup = true
					break
				}
			}
			if dup {
				continue // a repeated class token must not duplicate an entry
			}
			seen = append(seen, c)
			cand = append(cand, ix.byClass[c]...)
		}
	}
	sort.Ints(cand)
	for _, id := range cand {
		e := ix.entries[id]
		r := ix.rules[e.rule]
		if !r.sels[e.sel].matchesDefined(n, def) {
			continue
		}
		selText := ""
		if e.sel < len(r.selTexts) {
			selText = r.selTexts[e.sel]
		}
		out = append(out, matched{
			a: e.a, b: e.b, c: e.c, order: e.rule,
			layer:   r.layer,
			decls:   r.decls,
			selText: selText,
			line:    r.line,
			sheet:   r.sheet,
			ua:      r.ua,
		})
	}
	sortMatched(out)
	if !ix.shared {
		ix.candScratch = cand
		ix.outScratch = out
	}
	return out
}

func sortMatched(out []matched) {
	slices.SortStableFunc(out, func(x, y matched) int {
		// A later layer beats an earlier one, and unlayered rules beat
		// every layer, whatever the specificity (normal declarations).
		if x.layer != y.layer {
			return cmp.Compare(x.layer, y.layer)
		}
		if x.a != y.a {
			return cmp.Compare(x.a, y.a)
		}
		if x.b != y.b {
			return cmp.Compare(x.b, y.b)
		}
		if x.c != y.c {
			return cmp.Compare(x.c, y.c)
		}
		return cmp.Compare(x.order, y.order)
	})
}
