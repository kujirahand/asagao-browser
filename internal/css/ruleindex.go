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
	return newRuleIndexFreq(rules, nil)
}

// newRuleIndexFreq is newRuleIndex with the class token frequencies of
// the document (from classFrequencies). A rightmost compound with several
// classes is bucketed under its least frequent class, the first one on a
// tie, so fewer elements pull it in as a candidate (Issue #739). Any one
// class is a sound key: a matching element carries all of them. A nil
// freq keeps the first class.
func newRuleIndexFreq(rules []rule, freq map[string]int) *ruleIndex {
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
				key := rarestClass(last.classes, freq)
				ix.byClass[key] = append(ix.byClass[key], id)
			case last.tag != "" && last.tag != "*":
				ix.byTag[last.tag] = append(ix.byTag[last.tag], id)
			default:
				ix.universal = append(ix.universal, id)
			}
		}
	}
	return ix
}

// rarestClass returns the class of classes with the lowest count in freq,
// the earliest one on a tie; with a nil freq it is classes[0].
func rarestClass(classes []string, freq map[string]int) string {
	key := classes[0]
	if freq == nil {
		return key
	}
	best := freq[key]
	for _, c := range classes[1:] {
		if n := freq[c]; n < best {
			key, best = c, n
		}
	}
	return key
}

// hasMultiClassKey reports whether some selector of rules would be
// bucketed by class with more than one class to choose from, i.e. whether
// classFrequencies can change the index built from rules.
func hasMultiClassKey(rules []rule) bool {
	for _, r := range rules {
		for _, sel := range r.sels {
			if len(sel.parts) == 0 {
				continue
			}
			last := sel.parts[len(sel.parts)-1]
			if last.id == "" && len(last.classes) > 1 {
				return true
			}
		}
	}
	return false
}

// classFrequencies counts, for each class token, the elements under root
// (shadow trees included) whose class attribute carries it. A token
// repeated within one attribute counts once, as in match.
func classFrequencies(root *dom.Node) map[string]int {
	freq := map[string]int{}
	var seen []string
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if cls, ok := n.Attr["class"]; ok && cls != "" {
			seen = seen[:0]
		tokens:
			for _, c := range strings.Fields(cls) {
				for _, s := range seen {
					if s == c {
						continue tokens
					}
				}
				seen = append(seen, c)
				freq[c]++
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
		if n.ShadowRoot != nil {
			for _, ch := range n.ShadowRoot.Children {
				walk(ch)
			}
		}
	}
	walk(root)
	return freq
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
			cq:      r.cq,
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
