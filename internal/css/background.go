package css

import "strings"

// Background size kinds for Style.BackgroundSize.
const (
	BgSizeAuto = iota
	BgSizeCover
	BgSizeContain
	BgSizeLengths
)

// Background box kinds for Style.BackgroundClip and
// Style.BackgroundOrigin (Issue #370 stage 3).
const (
	BgBoxBorder = iota
	BgBoxPadding
	BgBoxContent
)

// parseBgBox parses a background-clip / background-origin keyword.
// background-clip: text is rejected: it needs glyph-shaped clipping in
// every backend and is not supported.
func parseBgBox(val string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "border-box":
		return BgBoxBorder, true
	case "padding-box":
		return BgBoxPadding, true
	case "content-box":
		return BgBoxContent, true
	}
	return 0, false
}

func (s *Style) setBackgroundClip(val string) {
	if b, ok := parseBgBox(val); ok {
		s.BackgroundClip = b
	}
}

func (s *Style) setBackgroundOrigin(val string) {
	if b, ok := parseBgBox(val); ok {
		s.BackgroundOrigin = b
	}
}

func isBgBoxToken(t string) bool {
	_, ok := parseBgBox(t)
	return ok
}

// setBackgroundColor applies background-color. The value must be exactly
// one color: a value with anything extra (red blue, red bogus) is invalid
// as a whole and the declaration is dropped, leaving the color set by any
// earlier declaration untouched — the same verdict the lint check in
// supported.go gives. transparent and none clear it (none is an engine
// extension kept for compatibility; see docs/reference).
func (s *Style) setBackgroundColor(val string) {
	tokens := splitTokens(val)
	if len(tokens) != 1 {
		return
	}
	lv := strings.ToLower(tokens[0])
	if lv == "transparent" || lv == "none" {
		s.BackgroundColor = nil
		return
	}
	if c, ok := ParseColor(tokens[0]); ok {
		c := c
		s.BackgroundColor = &c
	}
}

// applyBackground applies the background shorthand. It resets every
// background longhand, then reads one layer (color, one url(), repeat,
// position and size). A comma-separated list uses only the first layer.
// The attachment keyword is skipped (painting is always scroll); the
// box keywords set background-origin and background-clip (one keyword
// sets both, two set origin then clip).
func (s *Style) applyBackground(val string) {
	// An invalid shorthand is dropped whole, leaving earlier longhands alone.
	if !backgroundValue(strings.ToLower(strings.TrimSpace(firstBgLayer(val)))) {
		return
	}
	s.resetBackground()
	tokens := splitTokens(firstBgLayer(spaceSlash(val)))
	pre, size := splitBgSize(tokens)
	if len(size) > 0 && len(size) <= 2 {
		s.setBackgroundSize(strings.Join(size, " "))
	}
	var pos, rep, boxes []string
	for _, t := range pre {
		lt := strings.ToLower(t)
		switch {
		case lt == "none" || lt == "transparent":
			// color and image are already at their initial values
		case isBgBoxToken(lt):
			boxes = append(boxes, lt)
		case lt == "scroll" || lt == "fixed" || lt == "local":
			// attachment is not applied (always scroll)
		case isRepeatToken(lt):
			rep = append(rep, lt)
		case isPosKeyword(lt) || isBgLength(t):
			pos = append(pos, t)
		default:
			if isGradientToken(t) {
				if g, ok := parseGradient(t); ok && s.BackgroundImage == "" && s.BackgroundGradient == nil {
					s.BackgroundGradient = g
				}
				continue
			}
			if u, ok := parseCSSURL(t); ok {
				if s.BackgroundImage == "" && s.BackgroundGradient == nil {
					s.BackgroundImage = u
				}
				continue
			}
			if s.BackgroundColor == nil {
				if c, ok := ParseColor(t); ok {
					c := c
					s.BackgroundColor = &c
				}
			}
		}
	}
	// Box keywords: one sets both origin and clip, two set origin
	// then clip, as in CSS Backgrounds 3.
	if len(boxes) >= 1 {
		if b, ok := parseBgBox(boxes[0]); ok {
			s.BackgroundOrigin = b
			s.BackgroundClip = b
		}
	}
	if len(boxes) == 2 {
		if b, ok := parseBgBox(boxes[1]); ok {
			s.BackgroundClip = b
		}
	}
	if len(rep) > 0 && len(rep) <= 2 {
		s.setBackgroundRepeat(strings.Join(rep, " "))
	}
	if len(pos) > 0 && len(pos) <= 2 {
		s.setBackgroundPosition(strings.Join(pos, " "))
	}
}

// setBackgroundImage applies background-image. Only none, a single url() or a
// single linear-gradient() in the first layer is accepted; anything else
// leaves the value unchanged. A gradient and a url() exclude each other.
func (s *Style) setBackgroundImage(val string) {
	tokens := splitTokens(firstBgLayer(val))
	if len(tokens) != 1 {
		return
	}
	if strings.EqualFold(tokens[0], "none") {
		s.BackgroundImage = ""
		s.BackgroundGradient = nil
		return
	}
	if g, ok := parseGradient(tokens[0]); ok {
		s.BackgroundGradient = g
		s.BackgroundImage = ""
		return
	}
	if u, ok := parseCSSURL(tokens[0]); ok {
		s.BackgroundImage = u
		s.BackgroundGradient = nil
	}
}

// setBackgroundRepeat applies background-repeat. space and round are rejected.
func (s *Style) setBackgroundRepeat(val string) bool {
	ts := splitTokens(val)
	if len(ts) == 0 || len(ts) > 2 {
		return false
	}
	low := make([]string, len(ts))
	for i, t := range ts {
		low[i] = strings.ToLower(t)
	}
	if len(low) == 1 {
		switch low[0] {
		case "repeat":
			s.BackgroundRepeatX, s.BackgroundRepeatY = true, true
		case "no-repeat":
			s.BackgroundRepeatX, s.BackgroundRepeatY = false, false
		case "repeat-x":
			s.BackgroundRepeatX, s.BackgroundRepeatY = true, false
		case "repeat-y":
			s.BackgroundRepeatX, s.BackgroundRepeatY = false, true
		default:
			return false
		}
		return true
	}
	var axes [2]bool
	for i, t := range low {
		switch t {
		case "repeat":
			axes[i] = true
		case "no-repeat":
			axes[i] = false
		default:
			return false
		}
	}
	s.BackgroundRepeatX, s.BackgroundRepeatY = axes[0], axes[1]
	return true
}

// setBackgroundPosition applies a one- or two-value background-position.
// The three- and four-value forms are rejected.
func (s *Style) setBackgroundPosition(val string) bool {
	x, y, ok := parsePositionValue(val)
	if !ok {
		return false
	}
	s.BackgroundPosX, s.BackgroundPosY = x, y
	return true
}

// setObjectPosition applies a one- or two-value object-position. The
// grammar matches background-position; the three- and four-value forms
// are rejected, as for background-position.
func (s *Style) setObjectPosition(val string) bool {
	x, y, ok := parsePositionValue(val)
	if !ok {
		return false
	}
	s.ObjectPosX, s.ObjectPosY = x, y
	return true
}

// parsePositionValue parses a one- or two-value position. The three- and
// four-value forms are rejected.
func parsePositionValue(val string) (x, y Length, ok bool) {
	ts := splitTokens(val)
	if len(ts) == 0 || len(ts) > 2 {
		return Length{}, Length{}, false
	}
	center := Length{Value: 50, Unit: UnitPercent}
	if len(ts) == 1 {
		t := strings.ToLower(ts[0])
		switch t {
		case "left", "right", "center":
			l, ok := posKeyword(t, true)
			if !ok {
				return Length{}, Length{}, false
			}
			return l, center, true
		case "top", "bottom":
			l, ok := posKeyword(t, false)
			if !ok {
				return Length{}, Length{}, false
			}
			return center, l, true
		}
		l, ok := ParseLength(ts[0])
		if !ok {
			return Length{}, Length{}, false
		}
		return l, center, true
	}
	x, y, ok = pairPosition(ts[0], ts[1])
	if !ok {
		return Length{}, Length{}, false
	}
	return x, y, true
}

// setBackgroundSize applies background-size.
func (s *Style) setBackgroundSize(val string) bool {
	ts := splitTokens(val)
	if len(ts) == 0 || len(ts) > 2 {
		return false
	}
	if len(ts) == 1 {
		switch strings.ToLower(ts[0]) {
		case "cover":
			s.BackgroundSize = BgSizeCover
			return true
		case "contain":
			s.BackgroundSize = BgSizeContain
			return true
		case "auto":
			s.BackgroundSize = BgSizeAuto
			s.BackgroundSizeWAuto, s.BackgroundSizeHAuto = true, true
			return true
		}
		l, ok := ParseLength(ts[0])
		if !ok || l.Value < 0 {
			return false
		}
		s.BackgroundSize = BgSizeLengths
		s.BackgroundSizeW, s.BackgroundSizeWAuto = l, false
		s.BackgroundSizeH, s.BackgroundSizeHAuto = Length{}, true
		return true
	}
	w, wAuto, okW := parseSizeAxis(ts[0])
	h, hAuto, okH := parseSizeAxis(ts[1])
	if !okW || !okH {
		return false
	}
	if wAuto && hAuto {
		s.BackgroundSize = BgSizeAuto
		s.BackgroundSizeWAuto, s.BackgroundSizeHAuto = true, true
		return true
	}
	s.BackgroundSize = BgSizeLengths
	s.BackgroundSizeW, s.BackgroundSizeWAuto = w, wAuto
	s.BackgroundSizeH, s.BackgroundSizeHAuto = h, hAuto
	return true
}

func parseSizeAxis(t string) (Length, bool, bool) {
	if strings.EqualFold(t, "auto") {
		return Length{}, true, true
	}
	l, ok := ParseLength(t)
	if !ok || l.Value < 0 {
		return Length{}, false, false
	}
	return l, false, true
}

// spaceSlash inserts spaces around a `/` that is outside parentheses, so
// `center/cover` splits into a position and a size.
func spaceSlash(val string) string {
	var b strings.Builder
	depth := 0
	for i := 0; i < len(val); i++ {
		c := val[i]
		switch c {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
		if c == '/' && depth == 0 {
			b.WriteString(" / ")
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// firstBgLayer returns the text before the first comma that is outside
// parentheses, so a multi-layer list keeps only its first layer.
func firstBgLayer(val string) string {
	depth := 0
	for i := 0; i < len(val); i++ {
		switch val[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				return val[:i]
			}
		}
	}
	return val
}

func hasBgComma(val string) bool {
	return firstBgLayer(val) != val
}

// parseCSSURL parses a url() token, including quoted forms and surrounding
// whitespace inside the parentheses. The returned string keeps its case.
func parseCSSURL(tok string) (string, bool) {
	t := strings.TrimSpace(tok)
	if len(t) < 5 || !strings.EqualFold(t[:4], "url(") || t[len(t)-1] != ')' {
		return "", false
	}
	inner := strings.TrimSpace(t[4 : len(t)-1])
	if inner == "" {
		return "", false
	}
	if len(inner) >= 2 {
		q := inner[0]
		if (q == '"' || q == '\'') && inner[len(inner)-1] == q {
			// A quoted url() holds a CSS string, so decode its escapes
			// (e.g. \" inside an inline SVG data URI).
			inner = decodeStringEscapes(strings.TrimSpace(inner[1 : len(inner)-1]))
		} else if strings.ContainsAny(inner, " \t\n\r\"'") {
			return "", false
		}
	}
	if inner == "" {
		return "", false
	}
	return inner, true
}

func isRepeatToken(t string) bool {
	switch t {
	case "repeat", "no-repeat", "repeat-x", "repeat-y":
		return true
	}
	return false
}

func isPosKeyword(t string) bool {
	switch t {
	case "left", "right", "top", "bottom", "center":
		return true
	}
	return false
}

func isBgLength(t string) bool {
	_, ok := ParseLength(t)
	return ok
}

func posKeyword(t string, horiz bool) (Length, bool) {
	switch t {
	case "left":
		if !horiz {
			return Length{}, false
		}
		return Length{Value: 0, Unit: UnitPercent}, true
	case "right":
		if !horiz {
			return Length{}, false
		}
		return Length{Value: 100, Unit: UnitPercent}, true
	case "top":
		if horiz {
			return Length{}, false
		}
		return Length{Value: 0, Unit: UnitPercent}, true
	case "bottom":
		if horiz {
			return Length{}, false
		}
		return Length{Value: 100, Unit: UnitPercent}, true
	case "center":
		return Length{Value: 50, Unit: UnitPercent}, true
	}
	return Length{}, false
}

// pairPosition resolves two background-position tokens to x and y.
func pairPosition(a, b string) (x, y Length, ok bool) {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	horiz := func(t string) bool { return t == "left" || t == "right" }
	vert := func(t string) bool { return t == "top" || t == "bottom" }
	var xs, ys string
	xLen, yLen := false, false
	switch {
	case (horiz(la) || la == "center") && (vert(lb) || lb == "center") && (horiz(la) || vert(lb) || la == "center"):
		// "left top", "left center", "center center", "center top".
		// "center left" is not this case: left is horizontal, not vertical.
		if la == "center" && horiz(lb) {
			xs, ys = b, a
		} else {
			xs, ys = a, b
		}
	case (vert(la) || la == "center") && (horiz(lb) || lb == "center"):
		xs, ys = b, a
	case horiz(la) && isBgLength(b):
		xs, ys, yLen = a, b, true
	case isBgLength(a) && vert(lb):
		xs, ys, xLen = a, b, true
	case isBgLength(a) && (isBgLength(b) || lb == "center"):
		xs, ys, xLen = a, b, true
		yLen = lb != "center"
	case la == "center" && isBgLength(b):
		xs, ys, yLen = a, b, true
	default:
		return Length{}, Length{}, false
	}
	if xLen {
		x, ok = ParseLength(xs)
	} else {
		x, ok = posKeyword(strings.ToLower(xs), true)
	}
	if !ok {
		return Length{}, Length{}, false
	}
	if yLen {
		y, ok = ParseLength(ys)
	} else {
		y, ok = posKeyword(strings.ToLower(ys), false)
	}
	if !ok {
		return Length{}, Length{}, false
	}
	return x, y, true
}

// backgroundValue reports whether a background shorthand value is supported.
// checkDecl passes the value already lower-cased.
func backgroundValue(v string) bool {
	if hasBgComma(v) {
		return false
	}
	tokens := splitTokens(spaceSlash(v))
	if len(tokens) == 0 {
		return false
	}
	pre, sizeTokens := splitBgSize(tokens)
	if len(sizeTokens) > 2 {
		return false
	}
	for _, t := range sizeTokens {
		if !sizeTokenOK(t) {
			return false
		}
	}
	var colors, urls, reps, poss, boxes int
	var repTokens, posTokens []string
	for _, t := range pre {
		switch {
		case t == "none" || t == "transparent":
		case isBgBoxToken(t):
			boxes++
		case t == "scroll" || t == "fixed" || t == "local":
		case isRepeatToken(t):
			reps++
			repTokens = append(repTokens, t)
		case isPosKeyword(t) || isBgLength(t):
			poss++
			posTokens = append(posTokens, t)
		case func() bool { _, ok := parseCSSURL(t); return ok }():
			urls++
		case isGradientToken(t):
			if _, ok := parseGradient(t); !ok {
				return false
			}
			urls++
		case color(t):
			colors++
		default:
			return false
		}
	}
	if colors > 1 || urls > 1 || reps > 2 || poss > 2 || boxes > 2 {
		return false
	}
	s := &Style{}
	if len(repTokens) > 0 && !s.setBackgroundRepeat(strings.Join(repTokens, " ")) {
		return false
	}
	if len(posTokens) > 0 && !s.setBackgroundPosition(strings.Join(posTokens, " ")) {
		return false
	}
	if len(sizeTokens) > 0 && !s.setBackgroundSize(strings.Join(sizeTokens, " ")) {
		return false
	}
	return true
}

// splitBgSize pulls the one or two size tokens that follow a `/`.
// Anything that is not a size token stays with the rest of the layer, so
// `center / cover no-repeat red` does not treat `no-repeat` as a size.
func splitBgSize(tokens []string) (pre, size []string) {
	for i := 0; i < len(tokens); i++ {
		if tokens[i] != "/" || len(size) > 0 {
			pre = append(pre, tokens[i])
			continue
		}
		for n := 0; n < 2 && i+1 < len(tokens) && sizeTokenOK(tokens[i+1]); n++ {
			i++
			size = append(size, tokens[i])
		}
	}
	return pre, size
}

func sizeTokenOK(t string) bool {
	switch t {
	case "auto", "cover", "contain":
		return true
	}
	l, ok := ParseLength(t)
	return ok && l.Value >= 0
}

func backgroundImageValue(v string) bool {
	if hasBgComma(v) {
		return false
	}
	ts := splitTokens(v)
	if len(ts) != 1 {
		return false
	}
	if ts[0] == "none" {
		return true
	}
	if isGradientToken(ts[0]) {
		_, ok := parseGradient(ts[0])
		return ok
	}
	_, ok := parseCSSURL(ts[0])
	return ok
}

func backgroundRepeatValue(v string) bool {
	s := &Style{}
	return s.setBackgroundRepeat(v)
}

func backgroundPositionValue(v string) bool {
	s := &Style{}
	return s.setBackgroundPosition(v)
}

func backgroundSizeValue(v string) bool {
	s := &Style{}
	return s.setBackgroundSize(v)
}
