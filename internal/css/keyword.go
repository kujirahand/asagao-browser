package css

import "strings"

// CSS-wide keywords as a whole declaration value: inherit, initial, unset
// revert and revert-layer, and the `all` shorthand that applies one of them to every
// supported property.

// isCSSWideKeyword reports whether v is one of the CSS-wide keywords.
func isCSSWideKeyword(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "inherit", "initial", "unset", "revert", "revert-layer":
		return true
	}
	return false
}

// allLonghands lists every longhand property Style.copyLonghand handles,
// which is what `all` expands to. Custom properties are not affected by
// `all`, as in CSS.
var allLonghands = func() []string {
	out := []string{
		"content", "display", "clip", "clip-path", "visibility", "opacity", "overflow-x", "overflow-y", "float", "clear", "container-type", "container-name", "contain", "contain-intrinsic-width", "contain-intrinsic-height", "font-size", "font-weight", "font-style", "font-family", "appearance",
		"color", "background-color", "background-image", "background-repeat",
		"background-position", "background-size", "background-clip", "background-origin", "object-fit", "object-position",
		"fill", "stroke", "stroke-width", "stroke-linecap", "stroke-linejoin", "fill-opacity", "stroke-opacity", "mask-image", "mask-repeat",
		"mask-position", "mask-size", "text-align", "text-decoration", "text-indent", "transform",
		"line-height", "width", "min-width", "max-width", "box-sizing", "height", "min-height", "max-height", "flex-direction", "flex-wrap",
		"justify-content", "align-items", "align-self", "flex-grow", "flex-shrink",
		"flex-basis", "row-gap", "column-gap", "grid-template-columns", "grid-template-rows", "grid-template-areas", "grid-area", "grid-column", "grid-row", "grid-auto-flow", "page-break-before", "page-break-after",
		"page-break-inside", "border-radius",
		"list-style-type", "list-style-position", "list-style-image",
	}
	for _, sd := range []string{"top", "right", "bottom", "left"} {
		out = append(out, "margin-"+sd, "padding-"+sd,
			"border-"+sd+"-width", "border-"+sd+"-style", "border-"+sd+"-color")
	}
	return out
}()

// applyKeyword applies a CSS-wide keyword for prop (or for every
// property when prop is "all"). parent is the parent's computed style.
// lower is the style as it stood after the user-agent origin, used by
// revert; it is nil while the UA origin itself is being applied, where
// revert acts as unset.
func (s *Style) applyKeyword(kw, prop string, parent, lower *Style) {
	props := expandProp(prop)
	var def *Style
	defaults := func() *Style {
		if def == nil {
			def = defaultStyle()
		}
		return def
	}
	for _, lh := range props {
		var src *Style
		switch {
		case kw == "inherit":
			src = parent
		case kw == "initial":
			src = defaults()
		case kw == "revert" && lower != nil:
			src = lower
		case inheritedProp(lh): // unset, or revert without a lower origin
			src = parent
		default:
			src = defaults()
		}
		s.copyLonghand(src, lh)
	}
}
