package css

import (
	"math"
	"strconv"
	"strings"
)

// Color functions beyond rgb(): hsl(), hwb(), lab(), lch(), oklab(),
// oklch() and color-mix(). Results are converted to sRGB and clipped to
// the sRGB gamut.

// colorArgs parses the inside of a color function as either the legacy
// comma syntax or the modern space syntax, returning its three components
// and an optional alpha. The two syntaxes must not be mixed: the legacy
// form is three or four comma-separated single tokens with no "/" and no
// "none" component, and the modern form is exactly three space-separated
// components with the alpha, when present, after a "/" (hsl(0 50% 50% /
// 0.5)). A "/" glued to its neighbours ("50%/0.5") still separates, as CSS
// tokenization does. Only rgb()/rgba() and hsl()/hsla() have a legacy
// syntax at all; the other color functions pass allowLegacy=false.
// hasTopLevelChar reports whether c occurs in s outside parentheses, so
// the commas and slashes inside a calc()/min()/max()/clamp() component do
// not count as color-function separators.
func hasTopLevelChar(s string, c byte) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && s[i] == c {
				return true
			}
		}
	}
	return false
}

func colorArgs(inner string, allowLegacy bool) (comp [3]string, alpha string, hasAlpha, ok bool) {
	if hasTopLevelChar(inner, ',') {
		if !allowLegacy {
			return comp, "", false, false
		}
		parts := splitTopLevel(inner, ',')
		if len(parts) != 3 && len(parts) != 4 {
			return comp, "", false, false
		}
		for i, part := range parts {
			part = strings.TrimSpace(part)
			if hasTopLevelChar(part, '/') || len(splitTokens(part)) != 1 || part == "none" {
				return comp, "", false, false
			}
			if i < 3 {
				comp[i] = part
			} else {
				alpha = part
			}
		}
		return comp, alpha, len(parts) == 4, true
	}
	var args []string
	slashAt := -1
	start := -1
	depth := 0
	flush := func(end int) {
		if start >= 0 {
			args = append(args, inner[start:end])
			start = -1
		}
	}
	for i := 0; i < len(inner); i++ {
		switch {
		case inner[i] == '(':
			depth++
			if start < 0 {
				start = i
			}
		case inner[i] == ')':
			if depth > 0 {
				depth--
			}
			if start < 0 {
				start = i
			}
		case depth == 0 && (inner[i] == ' ' || inner[i] == '\t' || inner[i] == '\n' || inner[i] == '\r' || inner[i] == '\f'):
			flush(i)
		case depth == 0 && inner[i] == '/':
			flush(i)
			if slashAt >= 0 {
				return comp, "", false, false
			}
			slashAt = len(args)
		default:
			if start < 0 {
				start = i
			}
		}
	}
	flush(len(inner))
	if slashAt < 0 {
		if len(args) != 3 {
			return comp, "", false, false
		}
		copy(comp[:], args)
		return comp, "", false, true
	}
	if slashAt != 3 || len(args) != 4 {
		return comp, "", false, false
	}
	copy(comp[:], args[:3])
	return comp, args[3], true, true
}

// parseHue parses a hue: a bare number (degrees), an angle, "none" (which
// reads as 0, as in every other component position), or a numeric calc().
// The result is in degrees, normalized to [0, 360). A percentage calc()
// is not a hue, and an angle-unit calc() (calc(0.5turn)) stays invalid
// because the length calc parser has no angle units.
func parseHue(s string) (float64, bool) {
	if s == "none" {
		return 0, true
	}
	var deg float64
	if isCalcValue(s) {
		v, pct, ok := evalColorCalc(s)
		if !ok || pct {
			return 0, false
		}
		deg = v
	} else if v, err := strconv.ParseFloat(s, 64); err == nil {
		deg = v
	} else if a, ok := parseAngle(s); ok {
		deg = a
	} else {
		return 0, false
	}
	if math.IsNaN(deg) || math.IsInf(deg, 0) {
		return 0, false
	}
	deg = math.Mod(deg, 360)
	if deg < 0 {
		deg += 360
	}
	return deg, true
}

// parseNumPct parses a number or a percentage. A percentage p% yields
// p/100*pctScale; a bare number is returned as is.
func parseNumPct(s string, pctScale float64) (float64, bool) {
	if isCalcValue(s) {
		v, pct, ok := evalColorCalc(s)
		if !ok {
			return 0, false
		}
		if pct {
			return v / 100 * pctScale, true
		}
		return v, true
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(s[:len(s)-1], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v / 100 * pctScale, true
	}
	if s == "none" {
		return 0, true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// parsePctOnly parses a percentage (as 0..1) or none; bare numbers are
// invalid (hsl() saturation/lightness, hwb() whiteness/blackness). A
// calc() is accepted only when it evaluates to a percentage.
func parsePctOnly(s string) (float64, bool) {
	if isCalcValue(s) {
		v, pct, ok := evalColorCalc(s)
		if !ok || !pct {
			return 0, false
		}
		return v / 100, true
	}
	if s != "none" && !strings.HasSuffix(s, "%") {
		return 0, false
	}
	return parseNumPct(s, 1)
}

// parseComponent parses one component of a color function in the
// space's native units (the units components() returns): position i of
// space sp, written as s. It is the per-position parser the absolute
// syntaxes use, shared with relative colors.
func parseComponent(sp colorSpaceID, i int, s string) (float64, bool) {
	switch sp {
	case spaceSRGB:
		return parseRGBComponent(s)
	case spaceHSL, spaceHWB:
		if i == 0 {
			return parseHue(s)
		}
		return parsePctOnly(s)
	case spaceLab:
		if i == 0 {
			return parseNumPct(s, 100)
		}
		return parseNumPct(s, 125)
	case spaceLCH:
		switch i {
		case 0:
			return parseNumPct(s, 100)
		case 1:
			return parseNumPct(s, 150)
		default:
			return parseHue(s)
		}
	case spaceOklab:
		if i == 0 {
			return parseNumPct(s, 1)
		}
		return parseNumPct(s, 0.4)
	case spaceOklch:
		switch i {
		case 0:
			return parseNumPct(s, 1)
		case 1:
			return parseNumPct(s, 0.4)
		default:
			return parseHue(s)
		}
	}
	return 0, false
}

// spaceForFunc maps a color function name to its component space.
func spaceForFunc(name string) (colorSpaceID, bool) {
	switch name {
	case "rgb", "rgba":
		return spaceSRGB, true
	case "hsl", "hsla":
		return spaceHSL, true
	case "hwb":
		return spaceHWB, true
	case "lab":
		return spaceLab, true
	case "lch":
		return spaceLCH, true
	case "oklab":
		return spaceOklab, true
	case "oklch":
		return spaceOklch, true
	}
	return 0, false
}

func parseColorFunc(name, inner string) (Color, bool) {
	if isRelativeInner(inner) {
		return parseRelativeColor(name, inner)
	}
	sp, ok := spaceForFunc(name)
	if !ok || sp == spaceSRGB {
		return Color{}, false
	}
	compStr, alphaStr, hasAlpha, ok := colorArgs(inner, name == "hsl" || name == "hsla")
	if !ok {
		return Color{}, false
	}
	alpha := 1.0
	if hasAlpha {
		if alpha, ok = parseAlpha(alphaStr); !ok {
			return Color{}, false
		}
	}
	var comp [3]float64
	for i := 0; i < 3; i++ {
		v, ok := parseComponent(sp, i, compStr[i])
		if !ok {
			return Color{}, false
		}
		comp[i] = v
	}
	return colorFromComponents(sp, comp, alpha), true
}

// isRelativeInner reports whether a color function's argument list
// uses the relative syntax ("from <color> ...").
func isRelativeInner(inner string) bool {
	t := strings.TrimSpace(inner)
	if t == "from" {
		return true
	}
	return strings.HasPrefix(t, "from") && len(t) > 4 && strings.IndexByte(" \t\n\r\f", t[4]) >= 0
}

// parseRelativePct parses a percentage channel of a relative color
// (hsl saturation / lightness, hwb whiteness / blackness). Unlike the
// absolute syntax, the relative syntax also allows a bare number or a
// number-valued calc(), read as the percentage value (50 means 50%):
// inside a calc() the channel keywords are numbers in this scale, so
// calc(s - 20) must work as well as calc(s - 20%) would in the
// absolute form (the latter is a calc type error here, as in CSS).
func parseRelativePct(s string) (float64, bool) {
	if s == "none" {
		return 0, true
	}
	if isCalcValue(s) {
		v, _, ok := evalColorCalc(s)
		if !ok {
			return 0, false
		}
		return v / 100, true
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(s[:len(s)-1], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v / 100, true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v / 100, true
}

// parseRelativeColor parses the relative color syntax:
// rgb(from <color> r g b / alpha) and its hsl / hwb / lab / lch /
// oklab / oklch counterparts. The origin color is converted to the
// function's space; each component is then a channel keyword (that
// channel of the origin), a number, a percentage, none, or a calc().
// Inside a calc(), channel keywords are substituted with the origin's
// channel values in their natural scale (RGB channels as 0..255
// numbers, saturation-like components as percentage numbers such as
// 100 for 100%, hues as degree numbers, alpha as a 0..1 number) and
// the existing numeric calc machinery evaluates the result; the calc
// parser has no variables of its own, so this substitution is the
// whole extension. An omitted alpha keeps the origin color's alpha.
func parseRelativeColor(name, inner string) (Color, bool) {
	sp, ok := spaceForFunc(name)
	if !ok {
		return Color{}, false
	}
	toks := splitTokens(strings.TrimSpace(inner))
	if len(toks) < 3 || toks[0] != "from" {
		return Color{}, false
	}
	origin, ok := ParseColor(toks[1])
	if !ok || origin.IsCurrentColor() {
		return Color{}, false
	}
	compStr, alphaStr, hasAlpha, ok := colorArgs(strings.Join(toks[2:], " "), false)
	if !ok {
		return Color{}, false
	}
	originComp := origin.components(sp)
	originAlpha := origin.Alpha()
	names := sp.channelNames()
	var comp [3]float64
	for i := 0; i < 3; i++ {
		tok := compStr[i]
		if j := indexName(names, tok); j >= 0 {
			comp[i] = originComp[j]
			continue
		}
		sub := substituteChannels(tok, sp, originComp, originAlpha)
		var v float64
		var ok bool
		if (sp == spaceHSL || sp == spaceHWB) && i > 0 {
			v, ok = parseRelativePct(sub)
		} else {
			v, ok = parseComponent(sp, i, sub)
		}
		if !ok {
			return Color{}, false
		}
		comp[i] = v
	}
	alpha := originAlpha
	if hasAlpha {
		if alphaStr == "alpha" {
			alpha = originAlpha
		} else if v, ok := parseAlpha(substituteChannels(alphaStr, sp, originComp, originAlpha)); ok {
			alpha = v
		} else {
			return Color{}, false
		}
	}
	return colorFromComponents(sp, comp, alpha), true
}

func indexName(names [3]string, tok string) int {
	for j, n := range names {
		if tok == n {
			return j
		}
	}
	return -1
}

// substituteChannels replaces the channel keywords (and "alpha") in a
// calc() component with the origin color's values, in the scale the
// component parsers expect inside a calc(): see parseRelativeColor.
// Non-calc components are returned unchanged.
func substituteChannels(s string, sp colorSpaceID, comp [3]float64, alpha float64) string {
	if !isCalcValue(s) {
		return s
	}
	names := sp.channelNames()
	repl := func(word string) (string, bool) {
		if word == "alpha" {
			return strconv.FormatFloat(alpha, 'f', -1, 64), true
		}
		j := indexName(names, word)
		if j < 0 {
			return "", false
		}
		v := comp[j]
		switch {
		case sp == spaceSRGB:
			return strconv.FormatFloat(v*255, 'f', -1, 64), true
		case (sp == spaceHSL || sp == spaceHWB) && j > 0:
			// Percentage channels are numbers in calc() (100 for
			// 100%), as in CSS Color 5; parseRelativePct reads the
			// result back in that scale.
			return strconv.FormatFloat(v*100, 'f', -1, 64), true
		default:
			return strconv.FormatFloat(v, 'f', -1, 64), true
		}
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			j := i
			for j < len(s) && s[j] >= 'a' && s[j] <= 'z' {
				j++
			}
			if r, ok := repl(s[i:j]); ok {
				b.WriteString(r)
			} else {
				b.WriteString(s[i:j])
			}
			i = j
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

// parseColorSpace parses the inside of a color() function:
// color(<space> <components> / <alpha>?). The predefined spaces are
// converted to sRGB through XYZ D65 and clipped per channel, the same
// policy as lab() / oklch(). Components are numbers or percentages
// (100% = 1), with none reading as 0.
func parseColorSpace(inner string) (Color, bool) {
	inner = strings.TrimSpace(inner)
	idx := strings.IndexAny(inner, " \t\n\r\f")
	if idx < 0 {
		return Color{}, false
	}
	spaceName, rest := inner[:idx], inner[idx+1:]
	compStr, alphaStr, hasAlpha, ok := colorArgs(rest, false)
	if !ok {
		return Color{}, false
	}
	alpha := 1.0
	if hasAlpha {
		if alpha, ok = parseAlpha(alphaStr); !ok {
			return Color{}, false
		}
	}
	var comp [3]float64
	for i := 0; i < 3; i++ {
		v, ok := parseNumPct(compStr[i], 1)
		if !ok {
			return Color{}, false
		}
		comp[i] = v
	}
	switch spaceName {
	case "srgb":
		return colorFromComponents(spaceSRGB, comp, alpha), true
	case "srgb-linear":
		return colorFromComponents(spaceSRGBLinear, comp, alpha), true
	case "display-p3":
		lin := [3]float64{gammaDecode(comp[0]), gammaDecode(comp[1]), gammaDecode(comp[2])}
		return colorFromXYZ(linearP3ToXYZ.mul(lin), alpha), true
	case "display-p3-linear":
		return colorFromXYZ(linearP3ToXYZ.mul(comp), alpha), true
	case "a98-rgb":
		lin := [3]float64{a98Decode(comp[0]), a98Decode(comp[1]), a98Decode(comp[2])}
		return colorFromXYZ(linearA98ToXYZ.mul(lin), alpha), true
	case "prophoto-rgb":
		lin := [3]float64{proPhotoDecode(comp[0]), proPhotoDecode(comp[1]), proPhotoDecode(comp[2])}
		return colorFromXYZ(linearProPhotoToXYZ.mul(lin), alpha), true
	case "rec2020":
		lin := [3]float64{rec2020Decode(comp[0]), rec2020Decode(comp[1]), rec2020Decode(comp[2])}
		return colorFromXYZ(linearRec2020ToXYZ.mul(lin), alpha), true
	case "xyz", "xyz-d65":
		return colorFromXYZ(comp, alpha), true
	case "xyz-d50":
		return colorFromXYZ(bradfordD50ToD65.mul(comp), alpha), true
	}
	return Color{}, false
}

// hslToRGB converts hue (degrees), saturation and lightness (0..1).
func hslToRGB(h, s, l float64) (r, g, b float64) {
	c := (1 - math.Abs(2*l-1)) * s
	hp := h / 60
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r1, g1, b1 float64
	switch {
	case hp < 1:
		r1, g1, b1 = c, x, 0
	case hp < 2:
		r1, g1, b1 = x, c, 0
	case hp < 3:
		r1, g1, b1 = 0, c, x
	case hp < 4:
		r1, g1, b1 = 0, x, c
	case hp < 5:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	m := l - c/2
	return r1 + m, g1 + m, b1 + m
}

// gammaEncode converts a linear-light sRGB channel to its sRGB encoding.
func gammaEncode(v float64) float64 {
	neg := v < 0
	if neg {
		v = -v
	}
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	if neg {
		return -v
	}
	return v
}

// gammaDecode converts an sRGB channel to linear light.
func gammaDecode(v float64) float64 {
	neg := v < 0
	if neg {
		v = -v
	}
	if v <= 0.04045 {
		v /= 12.92
	} else {
		v = math.Pow((v+0.055)/1.055, 2.4)
	}
	if neg {
		return -v
	}
	return v
}

// oklabToSRGB converts Oklab to gamma-encoded sRGB (unclamped).
func oklabToSRGB(L, a, b float64) (float64, float64, float64) {
	l := L + 0.3963377774*a + 0.2158037573*b
	m := L - 0.1055613458*a - 0.0638541728*b
	s := L - 0.0894841775*a - 1.2914855480*b
	l, m, s = l*l*l, m*m*m, s*s*s
	r := +4.0767416621*l - 3.3077115913*m + 0.2309699292*s
	g := -1.2684380046*l + 2.6097574011*m - 0.3413193965*s
	bl := -0.0041960863*l - 0.7034186147*m + 1.7076147010*s
	return gammaEncode(r), gammaEncode(g), gammaEncode(bl)
}

// labToSRGB converts CIE Lab (D50 white) to gamma-encoded sRGB
// (unclamped), adapting D50 to D65 with the Bradford transform.
func labToSRGB(L, a, b float64) (float64, float64, float64) {
	const (
		eps   = 216.0 / 24389
		kappa = 24389.0 / 27
	)
	fy := (L + 16) / 116
	fx := fy + a/500
	fz := fy - b/200
	var xr, yr, zr float64
	if fx3 := fx * fx * fx; fx3 > eps {
		xr = fx3
	} else {
		xr = (116*fx - 16) / kappa
	}
	if L > kappa*eps {
		yr = fy * fy * fy
	} else {
		yr = L / kappa
	}
	if fz3 := fz * fz * fz; fz3 > eps {
		zr = fz3
	} else {
		zr = (116*fz - 16) / kappa
	}
	// D50 white point.
	x, y, z := xr*0.3457/0.3585, yr, zr*(1-0.3457-0.3585)/0.3585
	// D50 -> D65 (Bradford).
	x65 := 0.9554734527042182*x - 0.023098536874261423*y + 0.0632593086610217*z
	y65 := -0.028369706963208136*x + 1.0099954580058226*y + 0.021041398966943008*z
	z65 := 0.012314001688319899*x - 0.020507696433477912*y + 1.3303659366080753*z
	// XYZ D65 -> linear sRGB.
	r := 3.2409699419045226*x65 - 1.537383177570094*y65 - 0.4986107602930034*z65
	g := -0.9692436362808796*x65 + 1.8759675015077202*y65 + 0.04155505740717559*z65
	bl := 0.05563007969699366*x65 - 0.20397695888897652*y65 + 1.0569715142428786*z65
	return gammaEncode(r), gammaEncode(g), gammaEncode(bl)
}

// adjustHue unwraps two hues (degrees) for interpolation by the
// given method, following CSS Color 5: the result endpoints may lie
// outside [0, 360); the interpolated value is normalized later.
// Identical hues are left alone even for "longer" (the interpolated
// hue must stay that hue).
func adjustHue(h1, h2 float64, method string) (float64, float64) {
	h1, h2 = normHue(h1), normHue(h2)
	switch method {
	case "shorter":
		if h2-h1 > 180 {
			h1 += 360
		} else if h1-h2 > 180 {
			h2 += 360
		}
	case "longer":
		if d := h2 - h1; d > 0 && d < 180 {
			h1 += 360
		} else if d < 0 && d > -180 {
			h2 += 360
		}
	case "increasing":
		if h2 < h1 {
			h2 += 360
		}
	case "decreasing":
		if h1 < h2 {
			h1 += 360
		}
	}
	return h1, h2
}

// hueIsPowerless reports whether a polar space's hue carries no
// information for the given components (CSS Color 5: the hue of an
// achromatic color): hsl with zero saturation, hwb whose whiteness
// and blackness sum to the whole, lch / oklch with zero chroma.
func hueIsPowerless(sp colorSpaceID, comp [3]float64) bool {
	switch sp {
	case spaceHSL:
		return comp[1] == 0
	case spaceHWB:
		return comp[1]+comp[2] >= 1
	case spaceLCH, spaceOklch:
		return comp[1] == 0
	}
	return false
}

// parseColorMix parses the inside of color-mix():
// "in <space> [<method> hue], <color> <pct>?, <color> <pct>?".
// Percentages are normalized as in CSS Color 5: when both are
// omitted they are 50/50, when one is omitted it is the remainder,
// when they do not sum to 100% they are scaled to, and a sum below
// 100% scales the result's alpha. Non-hue components are interpolated
// premultiplied by alpha; the hue of a polar space is interpolated
// directly (never premultiplied), after applying the hue method and
// the powerless-hue rules.
func parseColorMix(inner string) (Color, bool) {
	parts := splitTopLevel(inner, ',')
	if len(parts) != 3 {
		return Color{}, false
	}
	head := strings.Fields(parts[0])
	if len(head) < 2 || head[0] != "in" {
		return Color{}, false
	}
	var sp colorSpaceID
	switch head[1] {
	case "srgb":
		sp = spaceSRGB
	case "srgb-linear":
		sp = spaceSRGBLinear
	case "hsl":
		sp = spaceHSL
	case "hwb":
		sp = spaceHWB
	case "lab":
		sp = spaceLab
	case "lch":
		sp = spaceLCH
	case "oklab":
		sp = spaceOklab
	case "oklch":
		sp = spaceOklch
	default:
		return Color{}, false
	}
	method := "shorter"
	if len(head) == 4 {
		if head[3] != "hue" || sp.hueIndex() < 0 {
			return Color{}, false
		}
		switch head[2] {
		case "shorter", "longer", "increasing", "decreasing":
			method = head[2]
		default:
			return Color{}, false
		}
	} else if len(head) != 2 {
		return Color{}, false
	}
	var cols [2]Color
	var pcts [2]float64
	var have [2]bool
	for i := 0; i < 2; i++ {
		var colorToks []string
		for _, t := range splitTokens(strings.TrimSpace(parts[i+1])) {
			if strings.HasSuffix(t, "%") && !have[i] {
				v, err := strconv.ParseFloat(t[:len(t)-1], 64)
				if err != nil || math.IsNaN(v) || v < 0 || v > 100 {
					return Color{}, false
				}
				pcts[i], have[i] = v, true
				continue
			}
			colorToks = append(colorToks, t)
		}
		c, ok := ParseColor(strings.Join(colorToks, " "))
		if !ok || c.IsCurrentColor() {
			return Color{}, false
		}
		cols[i] = c
	}
	switch {
	case !have[0] && !have[1]:
		pcts = [2]float64{50, 50}
	case have[0] && !have[1]:
		pcts[1] = 100 - pcts[0]
	case !have[0] && have[1]:
		pcts[0] = 100 - pcts[1]
	}
	sum := pcts[0] + pcts[1]
	if sum <= 0 {
		return Color{}, false
	}
	w0, w1 := pcts[0]/sum, pcts[1]/sum
	alphaScale := 1.0
	if sum < 100 {
		alphaScale = sum / 100
	}
	a0, a1 := cols[0].Alpha(), cols[1].Alpha()
	alpha := a0*w0 + a1*w1
	c0, c1 := cols[0].components(sp), cols[1].components(sp)
	hi := sp.hueIndex()
	if hi >= 0 {
		p0, p1 := hueIsPowerless(sp, c0), hueIsPowerless(sp, c1)
		switch {
		case p0 && p1:
			c0[hi], c1[hi] = 0, 0
		case p0:
			c0[hi] = c1[hi]
		case p1:
			c1[hi] = c0[hi]
		}
		c0[hi], c1[hi] = adjustHue(c0[hi], c1[hi], method)
	}
	var out [3]float64
	for k := 0; k < 3; k++ {
		if k == hi {
			out[k] = c0[k]*w0 + c1[k]*w1
		} else if alpha > 0 {
			out[k] = (c0[k]*a0*w0 + c1[k]*a1*w1) / alpha
		}
	}
	return colorFromComponents(sp, out, alpha*alphaScale), true
}

// evalColorCalc evaluates a calc() / min() / max() / clamp() used as a
// color component through the length machinery (ParseLength). It returns
// the raw component value: a plain number (isPercent false), or the
// percentage number itself (50 for 50%, isPercent true) which each caller
// scales by its own component range. An expression that mixes in length
// terms (px, em, vw, ...) is rejected: color components take only numbers
// and percentages. Angle units are not part of the length calc parser,
// so a calc() in a hue position can only be a bare number of degrees.
func evalColorCalc(s string) (value float64, isPercent, ok bool) {
	l, ok := ParseLength(s)
	if !ok {
		return 0, false, false
	}
	switch l.Unit {
	case UnitNone:
		return l.Value, false, true
	case UnitPercent:
		return l.Value, true, true
	case UnitCalc:
		if l.Calc == nil || !calcTermsAreNumberOrPercent(l.Calc) {
			return 0, false, false
		}
		return l.Calc.Pct, true, true
	case UnitMath:
		if l.Fn == nil || !mathFuncIsPercentOnly(l.Fn) {
			return 0, false, false
		}
		// With a percentage base of 100, a percentage-only min()/max()/
		// clamp() resolves to the percentage number itself.
		return l.Resolve(0, 0, 100), true, true
	}
	return 0, false, false
}

// calcTermsAreNumberOrPercent reports whether a folded calc() has no
// length terms. The coefficients alone are not enough: a length term
// whose coefficient cancels to zero (calc(1px - 1px)) still makes the
// expression a length, so the HasLen provenance flag decides.
func calcTermsAreNumberOrPercent(c *CalcTerms) bool {
	return !c.HasLen && len(c.Fns) == 0 && c.Pt == 0 && c.Em == 0 && c.Rem == 0 &&
		c.Vw == 0 && c.Vh == 0 && c.VMin == 0 && c.VMax == 0 && c.Ch == 0 && c.Ex == 0
}

func mathFuncIsPercentOnly(f *MathFunc) bool {
	if len(f.Args) == 0 {
		return false
	}
	for _, a := range f.Args {
		switch a.Unit {
		case UnitPercent:
		case UnitCalc:
			if a.Calc == nil || !calcTermsAreNumberOrPercent(a.Calc) {
				return false
			}
		case UnitMath:
			if a.Fn == nil || !mathFuncIsPercentOnly(a.Fn) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// colorComponentIsPercent reports whether a color component is written
// as a percentage: a literal one, or a calc() that evaluates to one.
func colorComponentIsPercent(s string) bool {
	if strings.HasSuffix(s, "%") {
		return true
	}
	if isCalcValue(s) {
		_, pct, ok := evalColorCalc(s)
		return ok && pct
	}
	return false
}

// parseLightDark parses the inside of light-dark(<color>, <color>). The
// engine only ever paints the light scheme (media features other than
// width, height and orientation never match, so a dark color scheme is
// never selected), so the first color wins; the second is still parsed,
// because an invalid dark color makes the whole value invalid. Either
// argument may itself be any color, including a nested light-dark().
func parseLightDark(inner string) (Color, bool) {
	args := splitTopLevel(inner, ',')
	if len(args) != 2 {
		return Color{}, false
	}
	light, ok := ParseColor(args[0])
	if !ok {
		return Color{}, false
	}
	if _, ok := ParseColor(args[1]); !ok {
		return Color{}, false
	}
	return light, true
}

// resolveCurrentColor replaces currentColor keywords with concrete colors:
// the color property itself takes the inherited color, every other color
// property the element's own computed color.
func (s *Style) resolveCurrentColor(inherited Color) {
	if s.Color.IsCurrentColor() {
		s.Color = inherited
	}
	cur := s.Color
	for _, p := range []*SVGPaint{s.Fill, s.Stroke} {
		if p != nil && p.Color != nil && p.Color.IsCurrentColor() {
			c := cur
			p.Color = &c
		}
	}
	if s.BackgroundColor != nil && s.BackgroundColor.IsCurrentColor() {
		c := cur
		s.BackgroundColor = &c
	}
	for i := 0; i < 4; i++ {
		if s.BorderColor[i].IsCurrentColor() {
			s.BorderColor[i] = cur
		}
	}
	if g := s.BackgroundGradient; g != nil {
		fix := false
		for _, st := range g.Stops {
			if st.Color.IsCurrentColor() {
				fix = true
				break
			}
		}
		if fix {
			ng := *g
			ng.Stops = append([]GradientStop(nil), g.Stops...)
			for i := range ng.Stops {
				if ng.Stops[i].Color.IsCurrentColor() {
					ng.Stops[i].Color = cur
				}
			}
			s.BackgroundGradient = &ng
		}
	}
}
