package css

import (
	"slices"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// defaultBackdropColor is the HTML UA stylesheet's
// ::backdrop { background: rgba(0, 0, 0, 0.1) }.
var defaultBackdropColor = Color{R: 0, G: 0, B: 0, A: 0.1, HasAlpha: true}

// backdropRules returns the author rules that target ::backdrop with the
// pseudo-element stripped, so they can be matched against the owning
// element like selectionRules does for ::selection.
func backdropRules(author []rule) []rule {
	var out []rule
	for _, r := range author {
		if len(r.cq) > 0 {
			continue // a container condition cannot be resolved here
		}
		bdRule := r
		bdRule.sels, bdRule.selTexts = nil, nil
		for _, sel := range r.sels {
			if sel.pseudoElem != "backdrop" {
				continue
			}
			sel.parts = slices.Clone(sel.parts)
			sel.parts[len(sel.parts)-1].pseudoElem = ""
			sel.pseudoElem = ""
			bdRule.sels = append(bdRule.sels, sel)
		}
		if len(bdRule.sels) > 0 {
			out = append(out, bdRule)
		}
	}
	return out
}

// computeBackdropColor returns the ::backdrop background color of the
// modal dialog n. Only the background is rendered, so just background and
// background-color are cascaded; a backdrop with no color (transparent)
// is reported as nil.
func computeBackdropColor(ix *ruleIndex, n *dom.Node, s *Style, def definedFn) *Color {
	scratch := defaultStyle()
	scratch.BackgroundColor = &Color{R: defaultBackdropColor.R, G: defaultBackdropColor.G,
		B: defaultBackdropColor.B, A: defaultBackdropColor.A, HasAlpha: true}
	if ix != nil {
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
			if skip[i][d.prop] || !valid[i] || (d.prop != "background" && d.prop != "background-color") {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(values[i])) {
			case "initial", "unset":
				// The initial background color is transparent.
				scratch.BackgroundColor = nil
				continue
			case "inherit", "revert":
				// The backdrop has no parent to inherit from.
				continue
			}
			scratch.apply(d.prop, values[i], s.FontSize.Value)
		}
	}
	scratch.Color = s.Color
	scratch.resolveCurrentColor(s.Color)
	c := scratch.BackgroundColor
	if c == nil || c.Alpha() <= 0 {
		return nil
	}
	out := *c
	return &out
}

// BackdropColor returns the ::backdrop background color for n when n is a
// dialog currently open as a modal dialog, and nil otherwise (including
// when the author made the backdrop transparent).
func (c *Computed) BackdropColor(n *dom.Node) *Color {
	if c == nil {
		return nil
	}
	return c.backdrops[n]
}
