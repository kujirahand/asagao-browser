package css

import (
	"slices"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// SelectionStyle contains the supported ::selection colors.
type SelectionStyle struct {
	Foreground, Background *Color
}

func selectionRules(author []rule) []rule {
	var out []rule
	for _, r := range author {
		if len(r.cq) > 0 {
			continue // a container condition cannot be resolved here
		}
		selRule := r
		selRule.sels, selRule.selTexts = nil, nil
		for _, sel := range r.sels {
			if sel.pseudoElem != "selection" {
				continue
			}
			sel.parts = slices.Clone(sel.parts)
			sel.parts[len(sel.parts)-1].pseudoElem = ""
			sel.pseudoElem = ""
			selRule.sels = append(selRule.sels, sel)
		}
		if len(selRule.sels) > 0 {
			out = append(out, selRule)
		}
	}
	return out
}

func computeSelection(ix *ruleIndex, n *dom.Node, s *Style, parent SelectionStyle, def definedFn) SelectionStyle {
	result := parent
	matches := ix.match(n, def)
	ds := cascadeBlock(nil, matches, cascadeAuthor, false)
	ds = cascadeBlock(ds, matches, cascadeAuthor, true)
	values := make([]string, len(ds))
	valid := make([]bool, len(ds))
	for i, d := range ds {
		values[i], valid[i] = substituteVars(d.val, func(name string) (string, bool) {
			value, ok := s.customs[name]
			return value, ok
		}, 0)
	}
	skip := layerExclusions(ds, func(i int) bool {
		return valid[i] && isLayerRollback(values[i])
	})
	for i, d := range ds {
		if skip[i][d.prop] || (d.prop != "color" && d.prop != "background-color") {
			continue
		}
		value, ok := values[i], valid[i]
		var resolved *Color
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "inherit":
			resolved = parent.Foreground
			if d.prop == "background-color" {
				resolved = parent.Background
			}
		case "unset":
			// color is inherited, so unset inherits it;
			// background-color is not, so unset is its
			// initial value (transparent, kept as nil).
			if d.prop == "color" {
				resolved = parent.Foreground
			}
		case "initial", "revert":
		case "currentcolor":
			c := s.Color
			resolved = &c
		default:
			c, valid := ParseColor(value)
			if !ok || !valid {
				continue
			}
			resolved = &c
		}
		if d.prop == "color" {
			result.Foreground = resolved
		} else {
			result.Background = resolved
		}
	}
	return result
}
