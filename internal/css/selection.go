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

func computeSelection(rules []rule, n *dom.Node, s *Style, parent SelectionStyle) SelectionStyle {
	result := parent
	matches := matchRules(rules, n)
	for _, important := range []bool{false, true} {
		for _, m := range matches {
			for _, d := range m.decls {
				if d.important != important || d.prop != "color" && d.prop != "background-color" {
					continue
				}
				value, ok := substituteVars(d.val, func(name string) (string, bool) {
					value, ok := s.customs[name]
					return value, ok
				}, 0)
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
		}
	}
	return result
}
