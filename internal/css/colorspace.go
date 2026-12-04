package css

import "math"

// Color space conversions beyond sRGB (Issue #370 stage 2): the
// predefined spaces of color(), the component forms used by relative
// colors and color-mix() in non-sRGB spaces. The hub is CIE XYZ with
// the D65 white point; D50 colors (CIE Lab, ProPhoto RGB) cross over
// with the Bradford transform, as in labToSRGB. Wide-gamut results are
// clipped channel by channel when a Color is produced, the same policy
// as lab() / oklch().

// mat3 is a row-major 3x3 matrix multiplying a column vector.
type mat3 [3][3]float64

func (m mat3) mul(v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

// mulMat composes two matrices: the result applies b first, then a.
func (m mat3) mulMat(b mat3) mat3 {
	var out mat3
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			out[i][j] = m[i][0]*b[0][j] + m[i][1]*b[1][j] + m[i][2]*b[2][j]
		}
	}
	return out
}

func (m mat3) inverse() mat3 {
	a, b, c := m[0][0], m[0][1], m[0][2]
	d, e, f := m[1][0], m[1][1], m[1][2]
	g, h, i := m[2][0], m[2][1], m[2][2]
	det := a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
	inv := 1 / det
	return mat3{
		{(e*i - f*h) * inv, (c*h - b*i) * inv, (b*f - c*e) * inv},
		{(f*g - d*i) * inv, (a*i - c*g) * inv, (c*d - a*f) * inv},
		{(d*h - e*g) * inv, (b*g - a*h) * inv, (a*e - b*d) * inv},
	}
}

// Forward matrices from linear-light RGB to CIE XYZ (D65), from
// CSS Color 4. The matching XYZ -> RGB matrices are computed with
// inverse() so the pair can never disagree.
var (
	linearSRGBToXYZ = mat3{
		{0.41239079926595948, 0.35758433938387796, 0.18048078840183429},
		{0.21263900587151036, 0.71516867876775693, 0.07219231536073371},
		{0.01933081871559185, 0.11919477979462599, 0.95053215224966058},
	}
	linearP3ToXYZ = mat3{
		{0.4865709486482162, 0.26566769316909306, 0.1982172852343625},
		{0.2289745640697488, 0.6917385218365064, 0.079286914093745},
		{0, 0.04511338185890264, 1.043944368900976},
	}
	linearA98ToXYZ = mat3{
		{0.5766690429101305, 0.1855582379065463, 0.18822864623436134},
		{0.29734497525053605, 0.6273635662554661, 0.07529145849399788},
		{0.02703136138697634, 0.07068885253582723, 0.9913375368376388},
	}
	linearRec2020ToXYZ = mat3{
		{0.6369580483012914, 0.14461690358620832, 0.1688809751641721},
		{0.2627002120112671, 0.6779980715188708, 0.05930171646986196},
		{0, 0.028072693049087428, 1.060985057710791},
	}
	// ProPhoto RGB is defined against D50, so its matrix targets
	// XYZ D50; bradfordD50ToD65 adapts the result to the hub.
	linearProPhotoToXYZD50 = mat3{
		{0.7977604896723027, 0.13518583717574031, 0.0313493495815248},
		{0.2880711282292934, 0.7118432178101014, 0.00008565396060525902},
		{0, 0, 0.8251046025104602},
	}
	// Bradford D50 -> D65, the same coefficients labToSRGB applies.
	bradfordD50ToD65 = mat3{
		{0.9554734527042182, -0.023098536874261423, 0.0632593086610217},
		{-0.028369706963208136, 1.0099954580058226, 0.021041398966943008},
		{0.012314001688319899, -0.020507696433477912, 1.3303659366080753},
	}

	xyzToLinearSRGB    = linearSRGBToXYZ.inverse()
	xyzToLinearP3      = linearP3ToXYZ.inverse()
	xyzToLinearA98     = linearA98ToXYZ.inverse()
	xyzToLinearRec2020 = linearRec2020ToXYZ.inverse()
	bradfordD65ToD50   = bradfordD50ToD65.inverse()
	// linear ProPhoto -> XYZ D65 in one step.
	linearProPhotoToXYZ = bradfordD50ToD65.mulMat(linearProPhotoToXYZD50)
	xyzToLinearProPhoto = linearProPhotoToXYZ.inverse()
	linearSRGBToXYZD50  = bradfordD65ToD50.mulMat(linearSRGBToXYZ)
	xyzD50ToLinearSRGB  = linearSRGBToXYZD50.inverse()
	oklabM1             = mat3{
		{1, 0.3963377774, 0.2158037573},
		{1, -0.1055613458, -0.0638541728},
		{1, -0.0894841775, -1.2914855480},
	}
	oklabM2 = mat3{
		{4.0767416621, -3.3077115913, 0.2309699292},
		{-1.2684380046, 2.6097574011, -0.3413193965},
		{-0.0041960863, -0.7034186147, 1.7076147010},
	}
	oklabM1Inv = oklabM1.inverse()
	oklabM2Inv = oklabM2.inverse()
)

// srgbToXYZ converts a gamma-encoded sRGB color to CIE XYZ (D65).
func srgbToXYZ(c Color) [3]float64 {
	return linearSRGBToXYZ.mul([3]float64{gammaDecode(c.R), gammaDecode(c.G), gammaDecode(c.B)})
}

// colorFromXYZ builds a Color from CIE XYZ (D65), clipping each
// gamma-encoded channel to the sRGB gamut.
func colorFromXYZ(xyz [3]float64, alpha float64) Color {
	lin := xyzToLinearSRGB.mul(xyz)
	return Color{
		R: clamp01(gammaEncode(lin[0])), G: clamp01(gammaEncode(lin[1])), B: clamp01(gammaEncode(lin[2])),
		A: alpha, HasAlpha: true,
	}
}

// Transfer functions of the predefined color() spaces.

func powSigned(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

// A98 RGB uses the exponent 563/256 (CSS Color 4), not exactly 2.2.
func a98Decode(v float64) float64 { return powSigned(v, 563.0/256.0) }
func a98Encode(v float64) float64 { return powSigned(v, 256.0/563.0) }

const (
	rec2020Alpha = 1.09929682680944
	rec2020Beta  = 0.018053968510807
)

func rec2020Decode(v float64) float64 {
	sign := 1.0
	if v < 0 {
		sign, v = -1, -v
	}
	if v <= 4.5*rec2020Beta {
		return sign * v / 4.5
	}
	return sign * math.Pow((v+rec2020Alpha-1)/rec2020Alpha, 1/0.45)
}

func rec2020Encode(v float64) float64 {
	sign := 1.0
	if v < 0 {
		sign, v = -1, -v
	}
	if v <= rec2020Beta {
		return sign * 4.5 * v
	}
	return sign * (rec2020Alpha*math.Pow(v, 0.45) - (rec2020Alpha - 1))
}

// ProPhoto RGB (ROMM) decode: a linear segment below 16/512 and a
// 1.8 power above it.
func proPhotoDecode(v float64) float64 {
	sign := 1.0
	if v < 0 {
		sign, v = -1, -v
	}
	if v <= 16.0/512.0 {
		return sign * v / 16
	}
	return sign * math.Pow(v, 1.8)
}

func proPhotoEncode(v float64) float64 {
	sign := 1.0
	if v < 0 {
		sign, v = -1, -v
	}
	if v <= 1.0/512.0 {
		return sign * 16 * v
	}
	return sign * math.Pow(v, 1/1.8)
}

// CIE Lab helpers (D50). xyzToLab takes XYZ relative to the D50 white
// point. The white ratios mirror the scaling labToSRGB applies
// (xr * 0.3457/0.3585 and zr * (1-0.3457-0.3585)/0.3585), so component
// extraction and labToSRGB are inverses of each other and a relative
// lab(from lab(...)) round-trips; they differ from the textbook D50
// white (0.96422, 1, 0.82521) by less than 1e-4 relative.
var labD50White = [3]float64{0.3457 / 0.3585, 1.0, (1 - 0.3457 - 0.3585) / 0.3585}

func labF(t float64) float64 {
	const eps = 216.0 / 24389
	if t > eps {
		return math.Cbrt(t)
	}
	return (24389.0/27*t + 16) / 116
}

func xyzToLab(xyz [3]float64) (L, a, b float64) {
	fx := labF(xyz[0] / labD50White[0])
	fy := labF(xyz[1] / labD50White[1])
	fz := labF(xyz[2] / labD50White[2])
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}

// srgbToLab converts an sRGB color to CIE Lab (D50) components.
func srgbToLab(c Color) (L, a, b float64) {
	xyz50 := bradfordD65ToD50.mul(srgbToXYZ(c))
	return xyzToLab(xyz50)
}

// srgbToOklab converts an sRGB color to Oklab components by running
// oklabToSRGB's matrices backwards.
func srgbToOklab(c Color) (L, a, b float64) {
	lms := oklabM2Inv.mul([3]float64{gammaDecode(c.R), gammaDecode(c.G), gammaDecode(c.B)})
	lms = [3]float64{math.Cbrt(lms[0]), math.Cbrt(lms[1]), math.Cbrt(lms[2])}
	lab := oklabM1Inv.mul(lms)
	return lab[0], lab[1], lab[2]
}

// srgbToHSL converts an sRGB color to HSL components: hue in degrees
// [0, 360), saturation and lightness in 0..1.
func srgbToHSL(c Color) (h, s, l float64) {
	max := math.Max(c.R, math.Max(c.G, c.B))
	min := math.Min(c.R, math.Min(c.G, c.B))
	l = (max + min) / 2
	d := max - min
	if d == 0 {
		return 0, 0, l
	}
	if l > 0.5 {
		s = d / (2 - max - min)
	} else {
		s = d / (max + min)
	}
	switch max {
	case c.R:
		h = math.Mod((c.G-c.B)/d, 6)
	case c.G:
		h = (c.B-c.R)/d + 2
	default:
		h = (c.R-c.G)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, l
}

// srgbToHWB converts an sRGB color to HWB components.
func srgbToHWB(c Color) (h, w, b float64) {
	h, _, _ = srgbToHSL(c)
	w = math.Min(c.R, math.Min(c.G, c.B))
	b = 1 - math.Max(c.R, math.Max(c.G, c.B))
	return h, w, b
}

// hwbToRGB converts HWB components (hue degrees, whiteness and
// blackness in 0..1) to gamma-encoded sRGB, unclamped.
func hwbToRGB(h, w, bl float64) (r, g, b float64) {
	w, bl = clamp01(w), clamp01(bl)
	if w+bl >= 1 {
		gray := w / (w + bl)
		return gray, gray, gray
	}
	r, g, b = hslToRGB(h, 1, 0.5)
	k := 1 - w - bl
	return r*k + w, g*k + w, b*k + w
}

// colorSpaceID identifies a component space for relative colors and
// color-mix(). Component units are the native ones of each syntax:
// srgb channels 0..1 (gamma or linear), hsl (degrees, 0..1, 0..1),
// hwb (degrees, 0..1, 0..1), lab (0..100, a, b), lch (0..100, chroma,
// degrees), oklab (0..1, a, b), oklch (0..1, chroma, degrees).
type colorSpaceID int

const (
	spaceSRGB colorSpaceID = iota
	spaceSRGBLinear
	spaceHSL
	spaceHWB
	spaceLab
	spaceLCH
	spaceOklab
	spaceOklch
)

// hueIndex returns the component index of the hue in a polar space,
// or -1 for rectangular spaces.
func (sp colorSpaceID) hueIndex() int {
	switch sp {
	case spaceHSL, spaceHWB:
		return 0
	case spaceLCH, spaceOklch:
		return 2
	}
	return -1
}

// channelNames lists the relative-color channel keywords of a space.
func (sp colorSpaceID) channelNames() [3]string {
	switch sp {
	case spaceSRGB, spaceSRGBLinear:
		return [3]string{"r", "g", "b"}
	case spaceHSL:
		return [3]string{"h", "s", "l"}
	case spaceHWB:
		return [3]string{"h", "w", "b"}
	case spaceLab, spaceOklab:
		return [3]string{"l", "a", "b"}
	case spaceLCH, spaceOklch:
		return [3]string{"l", "c", "h"}
	}
	return [3]string{}
}

// components returns the color's components in the given space.
func (c Color) components(sp colorSpaceID) [3]float64 {
	switch sp {
	case spaceSRGB:
		return [3]float64{c.R, c.G, c.B}
	case spaceSRGBLinear:
		return [3]float64{gammaDecode(c.R), gammaDecode(c.G), gammaDecode(c.B)}
	case spaceHSL:
		h, s, l := srgbToHSL(c)
		return [3]float64{h, s, l}
	case spaceHWB:
		h, w, b := srgbToHWB(c)
		return [3]float64{h, w, b}
	case spaceLab:
		L, a, b := srgbToLab(c)
		return [3]float64{L, a, b}
	case spaceLCH:
		L, a, b := srgbToLab(c)
		return [3]float64{L, math.Hypot(a, b), hueOfAB(a, b)}
	case spaceOklab:
		L, a, b := srgbToOklab(c)
		return [3]float64{L, a, b}
	case spaceOklch:
		L, a, b := srgbToOklab(c)
		return [3]float64{L, math.Hypot(a, b), hueOfAB(a, b)}
	}
	return [3]float64{}
}

func hueOfAB(a, b float64) float64 {
	h := math.Atan2(b, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return h
}

func normHue(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	return h
}

// colorFromComponents builds a Color from native components in a
// space, applying the same clamping as the absolute syntaxes (Lab
// lightness clamped to [0, 100] before conversion, negative chroma
// read as 0, and so on) and clipping the result to sRGB.
func colorFromComponents(sp colorSpaceID, comp [3]float64, alpha float64) Color {
	var r, g, b float64
	switch sp {
	case spaceSRGB:
		r, g, b = comp[0], comp[1], comp[2]
	case spaceSRGBLinear:
		r, g, b = gammaEncode(comp[0]), gammaEncode(comp[1]), gammaEncode(comp[2])
	case spaceHSL:
		r, g, b = hslToRGB(normHue(comp[0]), clamp01(comp[1]), clamp01(comp[2]))
	case spaceHWB:
		r, g, b = hwbToRGB(normHue(comp[0]), comp[1], comp[2])
	case spaceLab:
		r, g, b = labToSRGB(min(max(comp[0], 0), 100), comp[1], comp[2])
	case spaceLCH:
		c := max(comp[1], 0)
		h := normHue(comp[2]) * math.Pi / 180
		r, g, b = labToSRGB(min(max(comp[0], 0), 100), c*math.Cos(h), c*math.Sin(h))
	case spaceOklab:
		r, g, b = oklabToSRGB(clamp01(comp[0]), comp[1], comp[2])
	case spaceOklch:
		c := max(comp[1], 0)
		h := normHue(comp[2]) * math.Pi / 180
		r, g, b = oklabToSRGB(clamp01(comp[0]), c*math.Cos(h), c*math.Sin(h))
	}
	return Color{R: clamp01(r), G: clamp01(g), B: clamp01(b), A: alpha, HasAlpha: true}
}
