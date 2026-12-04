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

func parseColorFunc(name, inner string) (Color, bool) {
	comp, alphaStr, hasAlpha, ok := colorArgs(inner, name == "hsl" || name == "hsla")
	if !ok {
		return Color{}, false
	}
	alpha := 1.0
	if hasAlpha {
		if alpha, ok = parseAlpha(alphaStr); !ok {
			return Color{}, false
		}
	}
	var r, g, b float64
	switch name {
	case "hsl", "hsla":
		h, ok1 := parseHue(comp[0])
		s, ok2 := parsePctOnly(comp[1])
		l, ok3 := parsePctOnly(comp[2])
		if !ok1 || !ok2 || !ok3 {
			return Color{}, false
		}
		r, g, b = hslToRGB(h, clamp01(s), clamp01(l))
	case "hwb":
		h, ok1 := parseHue(comp[0])
		w, ok2 := parsePctOnly(comp[1])
		bl, ok3 := parsePctOnly(comp[2])
		if !ok1 || !ok2 || !ok3 {
			return Color{}, false
		}
		w, bl = clamp01(w), clamp01(bl)
		if w+bl >= 1 {
			gray := w / (w + bl)
			r, g, b = gray, gray, gray
		} else {
			r, g, b = hslToRGB(h, 1, 0.5)
			k := 1 - w - bl
			r, g, b = r*k+w, g*k+w, b*k+w
		}
	case "lab", "lch":
		L, ok1 := parseNumPct(comp[0], 100)
		if !ok1 {
			return Color{}, false
		}
		// The lightness is clamped to [0, 100] before conversion; with a
		// non-zero chroma this is not equivalent to clipping the result.
		L = min(max(L, 0), 100)
		var a, bb float64
		if name == "lab" {
			var ok2, ok3 bool
			a, ok2 = parseNumPct(comp[1], 125)
			bb, ok3 = parseNumPct(comp[2], 125)
			if !ok2 || !ok3 {
				return Color{}, false
			}
		} else {
			c, ok2 := parseNumPct(comp[1], 150)
			h, ok3 := parseHue(comp[2])
			if !ok2 || !ok3 {
				return Color{}, false
			}
			// A negative chroma is clamped to 0, not treated as the
			// opposite hue.
			c = max(c, 0)
			a, bb = c*math.Cos(h*math.Pi/180), c*math.Sin(h*math.Pi/180)
		}
		r, g, b = labToSRGB(L, a, bb)
	case "oklab", "oklch":
		L, ok1 := parseNumPct(comp[0], 1)
		if !ok1 {
			return Color{}, false
		}
		L = clamp01(L)
		var a, bb float64
		if name == "oklab" {
			var ok2, ok3 bool
			a, ok2 = parseNumPct(comp[1], 0.4)
			bb, ok3 = parseNumPct(comp[2], 0.4)
			if !ok2 || !ok3 {
				return Color{}, false
			}
		} else {
			c, ok2 := parseNumPct(comp[1], 0.4)
			h, ok3 := parseHue(comp[2])
			if !ok2 || !ok3 {
				return Color{}, false
			}
			c = max(c, 0)
			a, bb = c*math.Cos(h*math.Pi/180), c*math.Sin(h*math.Pi/180)
		}
		r, g, b = oklabToSRGB(L, a, bb)
	default:
		return Color{}, false
	}
	return Color{R: clamp01(r), G: clamp01(g), B: clamp01(b), A: alpha, HasAlpha: true}, true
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

// parseColorMix parses the inside of color-mix(): "in srgb, <color> <pct>?,
// <color> <pct>?". Only the srgb and srgb-linear interpolation spaces are
// supported. Percentages are normalized as in CSS Color 5: when both are
// omitted they are 50/50, when one is omitted it is the remainder, when
// they do not sum to 100% they are scaled to, and a sum below 100% scales
// the result's alpha.
func parseColorMix(inner string) (Color, bool) {
	parts := splitTopLevel(inner, ',')
	if len(parts) != 3 {
		return Color{}, false
	}
	head := strings.Fields(parts[0])
	if len(head) != 2 || head[0] != "in" || (head[1] != "srgb" && head[1] != "srgb-linear") {
		return Color{}, false
	}
	linear := head[1] == "srgb-linear"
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
	chans := func(c Color) [3]float64 {
		if linear {
			return [3]float64{gammaDecode(c.R), gammaDecode(c.G), gammaDecode(c.B)}
		}
		return [3]float64{c.R, c.G, c.B}
	}
	c0, c1 := chans(cols[0]), chans(cols[1])
	var out [3]float64
	if alpha > 0 {
		for k := 0; k < 3; k++ {
			out[k] = (c0[k]*a0*w0 + c1[k]*a1*w1) / alpha
			if linear {
				out[k] = gammaEncode(out[k])
			}
		}
	}
	return Color{R: clamp01(out[0]), G: clamp01(out[1]), B: clamp01(out[2]), A: alpha * alphaScale, HasAlpha: true}, true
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
	return !c.HasLen && c.Pt == 0 && c.Em == 0 && c.Rem == 0 &&
		c.Vw == 0 && c.Vh == 0 && c.VMin == 0 && c.VMax == 0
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
