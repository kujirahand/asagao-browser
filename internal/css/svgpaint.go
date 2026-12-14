package css

import "strings"

// SVGPaint is a parsed SVG paint value, as used by the fill and stroke
// properties: none, a color, currentColor, or a url() reference to a
// paint server (gradient, pattern, ...) with an optional fallback
// color. The zero value is not a valid paint; a nil *SVGPaint on a
// Style means the property was not specified.
type SVGPaint struct {
	// None is true for the none keyword: no paint is applied.
	None bool
	// URL is the url(...) reference as written, or empty. The
	// reference is kept verbatim because fragment ids are
	// case-sensitive.
	URL string
	// Color is the paint color, or the fallback color when URL is
	// set. It may hold the CurrentColor sentinel until the cascade
	// resolves it (see Style.resolveCurrentColor).
	Color *Color
}

// parseSVGPaint parses a fill or stroke value. The value is kept in
// its written form where SVG needs it (the url reference), while a
// plain color goes through ParseColor so currentColor and none stay
// distinguishable from colors.
func parseSVGPaint(val string) (*SVGPaint, bool) {
	v := strings.TrimSpace(val)
	lv := strings.ToLower(v)
	if lv == "none" {
		return &SVGPaint{None: true}, true
	}
	if strings.HasPrefix(lv, "url(") {
		end := strings.IndexByte(v, ')')
		if end < 0 {
			return nil, false
		}
		p := &SVGPaint{URL: v[:end+1]}
		if rest := strings.TrimSpace(v[end+1:]); rest != "" {
			c, ok := ParseColor(rest)
			if !ok {
				return nil, false
			}
			p.Color = &c
		}
		return p, true
	}
	if c, ok := ParseColor(v); ok {
		return &SVGPaint{Color: &c}, true
	}
	return nil, false
}

// svgPaintValue reports whether v is a valid fill or stroke value.
func svgPaintValue(v string) bool {
	_, ok := parseSVGPaint(v)
	return ok
}
