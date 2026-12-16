package css

import (
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// This file is the single place that lists what the engine supports, for the
// -warn / Options.OnWarning feature. Anything not listed here is reported as
// unsupported. When a feature is implemented (for example font-style), add its
// property to `supported` with a value checker, or remove the entry from
// `ineffective` (HTML attributes that are accepted but have no effect).

type valueCheck func(string) bool

func oneOf(values ...string) valueCheck {
	return func(v string) bool {
		for _, x := range values {
			if v == x {
				return true
			}
		}
		return false
	}
}

// decorationValue accepts the text-decoration values the engine
// honors: none on its own, or any combination of underline and
// line-through.
func decorationValue(v string) bool {
	parts := strings.Fields(v)
	if len(parts) == 0 {
		return false
	}
	for _, p := range parts {
		switch p {
		case "none":
			return len(parts) == 1
		case "underline", "line-through":
		default:
			return false
		}
	}
	return true
}

func length(v string) bool      { _, ok := ParseLength(v); return ok }
func color(v string) bool       { _, ok := ParseColor(v); return ok }
func box(v string) bool         { _, ok := parseBoxLengths(v); return ok }
func nonnegative(v string) bool { l, ok := ParseLength(v); return ok && l.Value >= 0 }
func tokens(check valueCheck, max int) valueCheck {
	return func(v string) bool {
		ts := splitTokens(v)
		if len(ts) == 0 || len(ts) > max {
			return false
		}
		for _, t := range ts {
			if !check(t) {
				return false
			}
		}
		return true
	}
}
func borderWidth(v string) bool { _, ok := parseBorderWidth(v); return ok }
func borderStyle(v string) bool { _, ok := parseBorderStyle(v); return ok }
func border(v string) bool {
	return tokens(func(t string) bool { return borderWidth(t) || borderStyle(t) || color(t) }, 3)(v)
}
func radius(v string) bool {
	parts := strings.Split(v, "/")
	if len(parts) > 2 {
		return false
	}
	for _, p := range parts {
		ls, ok := parseRadiusList(p)
		if !ok || len(ls) > 4 {
			return false
		}
	}
	return true
}

// autoOrLength accepts the inset values: "auto" or any length.
func autoOrLength(v string) bool { return v == "auto" || length(v) }

var supported = func() map[string]valueCheck {
	m := map[string]valueCheck{
		"content": validGeneratedContent,
		"float":   oneOf("none", "left", "right"), "clear": oneOf("none", "left", "right", "both"),
		"position": oneOf("static", "relative", "absolute", "fixed", "sticky"),
		"appearance": oneOf("none", "auto", "button", "textfield", "searchfield", "textarea",
			"push-button", "slider-horizontal", "checkbox", "radio", "square-button",
			"menulist", "menulist-button", "listbox", "meter", "progress-bar"),
		"z-index": func(v string) bool {
			if v == "auto" {
				return true
			}
			_, err := strconv.Atoi(v)
			return err == nil
		},
		"top": autoOrLength, "right": autoOrLength, "bottom": autoOrLength, "left": autoOrLength,
		"inset": tokens(autoOrLength, 4),
		// container-type and the container shorthand share the cascade's
		// parsing so lint and layout agree (Issue #662).
		"container-type": func(v string) bool { _, ok := parseContainerType(v); return ok },
		"container-name": func(v string) bool { _, ok := parseContainerNames(v); return ok },
		"container":      func(v string) bool { _, _, ok := parseContainerShorthand(v); return ok },
		// The contain validators likewise share the cascade's parsers
		// (Issue #662). The logical variants need no entries: lint
		// expands them to the physical properties first.
		"text-indent": func(v string) bool { _, ok := parseTextIndent(v); return ok },
		// Only translate-only transforms are honored (Issue #832).
		"transform": func(v string) bool {
			if v == "none" {
				return true
			}
			_, _, ok, _ := parseTranslateTransform(v)
			return ok
		},
		"contain":                  func(v string) bool { _, ok := parseContain(v); return ok },
		"contain-intrinsic-width":  func(v string) bool { _, ok := parseContainIntrinsic(v); return ok },
		"contain-intrinsic-height": func(v string) bool { _, ok := parseContainIntrinsic(v); return ok },
		"contain-intrinsic-size":   func(v string) bool { _, _, ok := parseContainIntrinsicSize(v); return ok },
		// The display validator shares the cascade's acceptance
		// (normalizeDisplay) so lint and layout agree on the value set.
		"display":               func(v string) bool { _, ok := normalizeDisplay(v); return ok },
		"box-shadow":            func(v string) bool { _, ok := parseBoxShadow(v); return ok },
		"grid-template":         func(v string) bool { _, ok := parseNamedGrid(v); return ok },
		"grid-area":             validGridArea,
		"grid-column":           func(v string) bool { _, ok := ParseGridLine(v); return ok },
		"grid-row":              func(v string) bool { _, ok := ParseGridLine(v); return ok },
		"grid-auto-flow":        func(v string) bool { _, ok := parseGridAutoFlow(v); return ok },
		"grid-template-areas":   func(v string) bool { _, ok := parseGridAreas(v); return ok },
		"grid-template-columns": func(v string) bool { _, ok := parseGridColumns(v); return ok || len(parseGridTracks(v)) > 0 },
		"grid-template-rows":    func(v string) bool { return v == "none" || len(parseGridTracks(v)) > 0 },
		"clip":                  func(v string) bool { return v == "auto" || isEmptyClipRect(v) },
		"clip-path":             func(v string) bool { return v == "none" || isEmptyClipPath(v) },
		"font-size": func(v string) bool {
			if _, ok := fontSizeKeywords[v]; ok {
				return true
			}
			l, ok := ParseLength(v)
			return ok && (l.Unit != UnitNone || l.Value == 0) && l.Value >= 0
		},
		"font-weight": func(v string) bool {
			if oneOf("normal", "bold", "bolder", "lighter")(v) {
				return true
			}
			l, ok := ParseLength(v)
			return ok && l.Unit == UnitNone
		},
		"font":        fontValue,
		"font-family": func(v string) bool { return len(parseFontFamily(v)) > 0 }, "font-style": oneOf("normal", "italic", "oblique"), "color": color,
		"background-color":      func(v string) bool { return color(v) || v == "transparent" || v == "none" },
		"background":            backgroundValue,
		"background-image":      backgroundImageValue,
		"background-repeat":     backgroundRepeatValue,
		"background-position":   backgroundPositionValue,
		"background-size":       backgroundSizeValue,
		"background-clip":       oneOf("border-box", "padding-box", "content-box"),
		"background-origin":     oneOf("border-box", "padding-box", "content-box"),
		"object-fit":            oneOf("fill", "contain", "cover", "none", "scale-down"),
		"object-position":       backgroundPositionValue,
		"fill":                  svgPaintValue,
		"stroke":                svgPaintValue,
		"stroke-width":          nonnegative,
		"stroke-linecap":        oneOf("butt", "round", "square"),
		"stroke-linejoin":       oneOf("miter", "round", "bevel", "miter-clip", "arcs"),
		"fill-opacity":          func(v string) bool { _, ok := parseOpacity(v); return ok },
		"stroke-opacity":        func(v string) bool { _, ok := parseOpacity(v); return ok },
		"mask":                  maskValue,
		"mask-image":            maskImageValue,
		"mask-repeat":           maskRepeatValue,
		"mask-position":         maskPositionValue,
		"mask-size":             maskSizeValue,
		"-webkit-mask-image":    maskImageValue,
		"-webkit-mask-repeat":   maskRepeatValue,
		"-webkit-mask-position": maskPositionValue,
		"-webkit-mask-size":     maskSizeValue,
		"user-select":           oneOf("auto", "text", "none"),
		"overflow": func(v string) bool {
			parts := strings.Fields(v)
			if len(parts) < 1 || len(parts) > 2 {
				return false
			}
			for _, p := range parts {
				if !isOverflowValue(p) {
					return false
				}
			}
			return true
		},
		"overflow-x": isOverflowValue,
		"overflow-y": isOverflowValue,
		"visibility": oneOf("visible", "hidden", "collapse"),
		"opacity": func(v string) bool {
			_, ok := parseOpacity(v)
			return ok
		},
		"text-align": oneOf("left", "right", "center", "start", "end"), "text-decoration": decorationValue, "text-decoration-line": decorationValue,
		"vertical-align": func(v string) bool {
			if oneOf("baseline", "sub", "super", "text-top", "text-bottom", "middle", "top", "bottom")(v) {
				return true
			}
			l, ok := ParseLength(v)
			return ok && (l.Unit != UnitNone || l.Value == 0)
		},
		"line-height": func(v string) bool { return v == "normal" || nonnegative(v) }, "margin": box, "padding": box,
		"width": func(v string) bool {
			return oneOf("auto", "max-content", "min-content", "fit-content")(v) || nonnegative(v)
		},
		"min-width":    func(v string) bool { return v == "auto" || nonnegative(v) },
		"max-width":    func(v string) bool { return v == "none" || nonnegative(v) },
		"min-height":   func(v string) bool { return v == "auto" || nonnegative(v) },
		"max-height":   func(v string) bool { return v == "none" || nonnegative(v) },
		"box-sizing":   oneOf("content-box", "border-box"),
		"aspect-ratio": func(v string) bool { _, _, ok := parseAspectRatio(v); return ok },
		"height": func(v string) bool {
			if v == "auto" {
				return true
			}
			l, ok := ParseLength(v)
			return ok && l.Value >= 0 && !l.HasPercent()
		},
		"flex-direction": oneOf("row", "row-reverse", "column", "column-reverse"), "flex-wrap": oneOf("nowrap", "wrap", "wrap-reverse"),
		"justify-content": oneOf("flex-start", "flex-end", "center", "space-between", "space-around", "space-evenly", "start", "end", "left", "right", "normal"),
		"align-items":     oneOf("stretch", "flex-start", "flex-end", "center", "baseline", "start", "end", "self-start", "self-end"),
		"align-self":      oneOf("auto", "stretch", "flex-start", "flex-end", "center", "baseline", "start", "end", "self-start", "self-end"),
		"flex-grow":       func(v string) bool { l, ok := ParseLength(v); return ok && l.Unit == UnitNone && l.Value >= 0 },
		"flex-shrink":     func(v string) bool { l, ok := ParseLength(v); return ok && l.Unit == UnitNone && l.Value >= 0 },
		"flex-basis":      func(v string) bool { return v == "auto" || v == "content" || nonnegative(v) },
		"flex": func(v string) bool {
			if oneOf("none", "auto", "initial")(v) {
				return true
			}
			nums, basis := 0, false
			for _, p := range strings.Fields(v) {
				if l, ok := ParseLength(p); ok && l.Unit == UnitNone && l.Value >= 0 {
					nums++
					continue
				}
				if (p == "auto" || p == "content" || nonnegative(p)) && !basis {
					basis = true
					continue
				}
				return false
			}
			return nums <= 2 && (nums > 0 || basis)
		},
		"gap": func(v string) bool {
			parts := strings.Fields(v)
			if len(parts) < 1 || len(parts) > 2 {
				return false
			}
			for _, p := range parts {
				if p != "normal" && !nonnegative(p) {
					return false
				}
			}
			return true
		},
		"row-gap":           func(v string) bool { return v == "normal" || nonnegative(v) },
		"column-gap":        func(v string) bool { return v == "normal" || nonnegative(v) },
		"page":              func(v string) bool { return strings.EqualFold(v, "auto") || pageIdentifier(v) },
		"page-break-before": oneOf("always", "page", "left", "right", "auto", "avoid"), "break-before": oneOf("always", "page", "left", "right", "auto", "avoid"),
		"page-break-after": oneOf("always", "page", "left", "right", "auto", "avoid"), "break-after": oneOf("always", "page", "left", "right", "auto", "avoid"),
		"page-break-inside": oneOf("auto", "avoid"), "break-inside": oneOf("auto", "avoid"),
		"border-radius": radius, "border": border, "border-width": tokens(borderWidth, 4), "border-style": tokens(borderStyle, 4), "border-color": tokens(color, 4),
		"list-style": listStyleValue, "list-style-type": listStyleTypeValue, "list-style-position": listStylePositionValue, "list-style-image": listStyleImageValue,
	}
	for _, s := range []string{"top", "right", "bottom", "left"} {
		m["margin-"+s] = func(v string) bool { return v == "auto" || length(v) }
		m["padding-"+s] = m["margin-"+s]
		m["border-"+s] = border
		m["border-"+s+"-width"] = borderWidth
		m["border-"+s+"-style"] = borderStyle
		m["border-"+s+"-color"] = color
	}
	for p := range cornerProps {
		m[p] = func(v string) bool { ls, ok := parseRadiusList(v); return ok && len(ls) <= 2 }
	}
	return m
}()
var ineffective = map[string][]string{
	"td": {"align", "valign", "bgcolor", "nowrap"}, "th": {"align", "valign", "bgcolor", "nowrap"},
	"table": {"border", "cellpadding", "cellspacing", "bgcolor", "align"}, "font": {"color", "face", "size"},
	"img": {"hspace", "vspace", "align", "border"},
}

func checkDecl(d decl, w *warn.Collector) {
	if w == nil {
		return
	}
	if strings.HasPrefix(d.prop, "--") {
		return // custom properties take any value
	}
	prop, ok := normalizeVendorProp(d.prop)
	if !ok {
		return
	}
	d.prop = prop
	if d.prop == "all" {
		if !isCSSWideKeyword(d.val) {
			key := "all: " + strings.ToLower(strings.TrimSpace(d.val))
			w.Add("css-value", key, "unsupported CSS value: "+key)
		}
		return
	}
	if decls, ok := expandLogical(d.prop, d.val); ok {
		v := strings.ToLower(strings.TrimSpace(d.val))
		if strings.Contains(v, "var(") || hasAttrEnv(v) || isCSSWideKeyword(v) {
			return
		}
		if len(decls) == 0 {
			key := d.prop + ": " + v
			w.Add("css-value", key, "unsupported CSS value: "+key)
		}
		for _, pd := range decls {
			checkDecl(decl{prop: pd[0], val: pd[1]}, w)
		}
		return
	}
	check, ok := supported[d.prop]
	if !ok {
		w.Add("css-property", d.prop, "unsupported CSS property: "+d.prop)
		return
	}
	v := strings.ToLower(strings.TrimSpace(d.val))
	if strings.Contains(v, "var(") || hasAttrEnv(v) || isCSSWideKeyword(v) {
		return // validated after substitution, at computed-value time
	}
	if !check(v) {
		key := d.prop + ": " + v
		w.Add("css-value", key, "unsupported CSS value: "+key)
	}
}
func checkAttrs(n *dom.Node, w *warn.Collector) {
	if w == nil {
		return
	}
	for _, a := range ineffective[n.Tag] {
		if _, ok := n.Attr[a]; ok {
			key := n.Tag + "[" + a + "]"
			w.Add("html-attribute", key, "ignored HTML attribute: "+key)
		}
	}
}

// WarnRemoteSheets reports stylesheet references skipped by ResolveSheets.
func WarnRemoteSheets(doc *dom.Document, w *warn.Collector) {
	if w == nil || doc == nil {
		return
	}
	for _, s := range doc.Sheets {
		if s.Href != "" && (IsURL(s.Href) || filex.IsNetworkPath(s.Href)) {
			w.Add("remote-resource", s.Href, "ignored remote stylesheet: "+s.Href)
		}
		if s.Href == "" && strings.Contains(strings.ToLower(s.Text), "@import") {
			_, imps := splitImports(s.Text)
			for _, im := range imps {
				if im.url != "" && (IsURL(im.url) || filex.IsNetworkPath(im.url)) {
					w.Add("remote-resource", im.url, "ignored remote stylesheet: "+im.url)
				}
			}
		}
	}
}
