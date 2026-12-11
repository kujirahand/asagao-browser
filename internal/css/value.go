package css

import (
	"math"
	"strconv"
	"strings"
)

// Unit is a CSS length unit.
type Unit int

const (
	UnitNone Unit = iota // bare number
	UnitPX
	UnitEM
	UnitREM
	UnitPercent
	UnitPT
	UnitMM
	UnitCM
	UnitIN
	UnitCalc // calc() expression; the terms are in Length.Calc
	UnitPC   // pica, 12pt
	UnitCH   // advance of '0' in the element's font; 0.5em without font metrics
	UnitEX   // x-height of the element's font; approximated as 0.5em
	UnitVW   // 1% of the viewport width (see Viewport)
	UnitVH   // 1% of the viewport height
	UnitVMin // 1% of the smaller viewport dimension
	UnitVMax // 1% of the larger viewport dimension
	UnitMath // min(), max() or clamp(); the arguments are in Length.Fn
	// cqw resolves against the nearest query container's width and cqh
	// against its height, each falling back to the viewport per axis when
	// there is none.
	UnitCQW   // 1% of the container width
	UnitCQH   // 1% of the container height
	UnitCQMin // min(container width, container height) / 100
	UnitCQMax // max(container width, container height) / 100
)

// Length is a CSS length with its unit.
type Length struct {
	Value float64
	Unit  Unit
	Calc  *CalcTerms // non-nil only when Unit == UnitCalc
	Fn    *MathFunc  // non-nil only when Unit == UnitMath
}

// MathFunc is a min(), max() or clamp() length: Kind is "min", "max" or
// "clamp" (Args are then the lower bound, the value and the upper bound).
type MathFunc struct {
	Kind string
	Args []Length
}

// CalcTerms is a calc() expression folded into a linear form:
// length = Pt + Em*fontSize + Rem*rootFontSize + Pct*percentBase/100 +
// Vw*viewportWidth/100 + Vh*viewportHeight/100 +
// VMin*min(viewportWidth, viewportHeight)/100 +
// VMax*max(viewportWidth, viewportHeight)/100 +
// Cqw*containerWidth/100 + Cqh*containerHeight/100 +
// Cqmin*min(containerWidth, containerHeight)/100 +
// Cqmax*max(containerWidth, containerHeight)/100.
// The viewport terms stay symbolic until resolution, so a parsed
// calc() resolves correctly under any viewport shape. The container
// terms fall back to the corresponding viewport dimension per axis
// when no container is set.
type CalcTerms struct {
	Pt, Em, Rem, Pct       float64
	Vw, Vh, VMin, VMax     float64
	Cqw, Cqh, Cqmin, Cqmax float64
	// Ch and Ex are the coefficients of ch and ex terms. They cannot
	// fold into Em: 1ch is the advance of the '0' glyph in the
	// element's font, known only at resolution time (ResolveFont).
	// ResolveVP, which has no font, approximates both as 0.5em.
	Ch, Ex float64
	// HasPct records that a percentage term appeared at all, even
	// one whose coefficient later cancels to zero: contexts that
	// reject percentages outright (media features) test for the
	// term's presence, not its value.
	HasPct bool
	// HasLen records that a length term appeared at all, even one
	// whose coefficient later cancels to zero (calc(1px - 1px)).
	// Color components test for it: a calc() that is typed as a
	// length is not a number or a percentage, however it folds.
	HasLen bool
	// Fns holds min()/max()/clamp() subexpressions that cannot fold
	// into the linear form. The calc value is the linear terms plus
	// Σ Scale·Fn(...), each Fn resolved with the same context.
	Fns []CalcFnTerm
}

// CalcFnTerm is a math function term of a calc(), with its coefficient.
type CalcFnTerm struct {
	Fn    *MathFunc
	Scale float64
}

var unitNames = map[string]Unit{
	"": UnitNone, "px": UnitPX, "em": UnitEM, "rem": UnitREM, "%": UnitPercent,
	"pt": UnitPT, "mm": UnitMM, "cm": UnitCM, "in": UnitIN, "pc": UnitPC,
	"ch": UnitCH, "ex": UnitEX,
	"vw": UnitVW, "svw": UnitVW, "dvw": UnitVW, "lvw": UnitVW, "cqw": UnitCQW, "cqi": UnitCQW,
	"vh": UnitVH, "svh": UnitVH, "dvh": UnitVH, "lvh": UnitVH, "cqh": UnitCQH, "cqb": UnitCQH,
	"vmin": UnitVMin, "svmin": UnitVMin, "dvmin": UnitVMin, "lvmin": UnitVMin, "cqmin": UnitCQMin,
	"vmax": UnitVMax, "svmax": UnitVMax, "dvmax": UnitVMax, "lvmax": UnitVMax, "cqmax": UnitCQMax,
}

// Viewport is the size that vw, vh, vmin and vmax resolve against,
// in points. It travels with the computation — ComputeStylesOpts
// derives it from ComputeOptions.Media and the resulting Computed
// carries it to layout — so parallel conversions of differently
// sized documents never see each other's viewport.
type Viewport struct {
	W, H float64
	// ContainerW is the content width in points of the nearest query
	// container (container-type: inline-size or size) that cqw, cqmin
	// and cqmax resolve against. ContainerWSet marks that a container
	// is in scope at all: a container may legitimately be 0 wide, so
	// the width alone cannot double as the "no container" sentinel.
	// Without a container the units fall back to the viewport. Layout
	// sets both while laying out a container's subtree; setting only
	// a positive ContainerW also works, for callers that construct a
	// Viewport by hand.
	ContainerW    float64
	ContainerWSet bool
	// ContainerH is the content height in points of the nearest size
	// container (container-type: size) that cqh resolves against. Only
	// a size container establishes a container height: an inline-size
	// container leaves the height to the enclosing container, so
	// layout sets ContainerH only while laying out a size container's
	// subtree. ContainerHSet marks that a size container is in scope
	// at all: a contained container may legitimately be 0 tall, so
	// the height alone cannot double as the "no container" sentinel.
	ContainerH    float64
	ContainerHSet bool
}

// cqW is the width the container query units resolve against.
func (vp Viewport) cqW() float64 {
	if vp.ContainerWSet || vp.ContainerW > 0 {
		return vp.ContainerW
	}
	return vp.W
}

// cqH is the height the container query units resolve against.
func (vp Viewport) cqH() float64 {
	if vp.ContainerHSet || vp.ContainerH > 0 {
		return vp.ContainerH
	}
	return vp.H
}

// ViewportFromMedia converts a Media (CSS pixels) to a Viewport
// (points). A non-positive dimension falls back to DefaultMedia's.
func ViewportFromMedia(m Media) Viewport {
	d := DefaultMedia()
	if !(m.Width > 0) {
		m.Width = d.Width
	}
	if !(m.Height > 0) {
		m.Height = d.Height
	}
	return Viewport{W: m.Width * 0.75, H: m.Height * 0.75}
}

// DefaultViewport returns the viewport of DefaultMedia.
func DefaultViewport() Viewport {
	return ViewportFromMedia(DefaultMedia())
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// ParseLength parses a CSS length or bare number. Malformed numbers such as
// "2.em" are rejected, as in CSS.
func ParseLength(s string) (Length, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "calc(") {
		return parseCalc(s)
	}
	for _, kind := range [...]string{"min", "max", "clamp"} {
		if strings.HasPrefix(s, kind+"(") {
			return parseMathFunc(kind, s)
		}
	}
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && isDigit(s[i]) {
		i++
		digits++
	}
	if i+1 < len(s) && s[i] == '.' && isDigit(s[i+1]) {
		i++
		for i < len(s) && isDigit(s[i]) {
			i++
			digits++
		}
	}
	if digits == 0 {
		return Length{}, false
	}
	v, err := strconv.ParseFloat(s[:i], 64)
	if err != nil {
		return Length{}, false
	}
	u, ok := unitNames[s[i:]]
	if !ok {
		return Length{}, false
	}
	return Length{Value: v, Unit: u}, true
}

// Resolve converts l to points. fontSize and rootFontSize are in points;
// percentBase is the reference size for percentages.
// DefinitelyNegative reports whether the length resolves to a negative
// value under every font size and percentage base (both are always
// non-negative). A plain length checks its value; a calc() is definite
// only when all of its terms are non-positive and at least one is
// negative, since a mix of signs can resolve either way. Guards that
// reject negative lengths (width, height, font-size, ...) use this so
// calc() cannot slip a negative past them through the zero Value.
func (l Length) DefinitelyNegative() bool {
	if l.Unit == UnitMath && l.Fn != nil {
		switch l.Fn.Kind {
		case "min": // negative when any argument is
			for _, a := range l.Fn.Args {
				if a.DefinitelyNegative() {
					return true
				}
			}
		case "max": // negative only when every argument is
			for _, a := range l.Fn.Args {
				if !a.DefinitelyNegative() {
					return false
				}
			}
			return len(l.Fn.Args) > 0
		case "clamp":
			// clamp(lo, val, hi) = max(lo, min(val, hi)): the result is
			// negative under every resolution exactly when lo is negative
			// and min(val, hi) is, and min() is negative when either of
			// its arguments is.
			if len(l.Fn.Args) != 3 {
				return false
			}
			lo, val, hi := l.Fn.Args[0], l.Fn.Args[1], l.Fn.Args[2]
			return lo.DefinitelyNegative() &&
				(val.DefinitelyNegative() || hi.DefinitelyNegative())
		}
		return false
	}
	if l.Unit != UnitCalc || l.Calc == nil {
		return l.Value < 0
	}
	c := l.Calc
	if len(c.Fns) > 0 {
		return calcWithFnsDefinitelyNegative(c)
	}
	return c.Pt <= 0 && c.Em <= 0 && c.Rem <= 0 && c.Pct <= 0 && c.Vw <= 0 && c.Vh <= 0 && c.VMin <= 0 && c.VMax <= 0 && c.Ch <= 0 && c.Ex <= 0 &&
		c.Cqw <= 0 && c.Cqh <= 0 && c.Cqmin <= 0 && c.Cqmax <= 0 &&
		(c.Pt < 0 || c.Em < 0 || c.Rem < 0 || c.Pct < 0 || c.Vw < 0 || c.Vh < 0 || c.VMin < 0 || c.VMax < 0 || c.Ch < 0 || c.Ex < 0 ||
			c.Cqw < 0 || c.Cqh < 0 || c.Cqmin < 0 || c.Cqmax < 0)
}

// calcWithFnsDefinitelyNegative is the conservative DefinitelyNegative for
// a calc() holding math function terms: every linear term and every
// function term must be provably non-positive, with at least one strictly
// negative contribution.
func calcWithFnsDefinitelyNegative(c *CalcTerms) bool {
	if c.Pt > 0 || c.Em > 0 || c.Rem > 0 || c.Pct > 0 || c.Vw > 0 || c.Vh > 0 || c.VMin > 0 || c.VMax > 0 || c.Ch > 0 || c.Ex > 0 ||
		c.Cqw > 0 || c.Cqh > 0 || c.Cqmin > 0 || c.Cqmax > 0 {
		return false
	}
	strict := c.Pt < 0 || c.Em < 0 || c.Rem < 0 || c.Pct < 0 || c.Vw < 0 || c.Vh < 0 || c.VMin < 0 || c.VMax < 0 || c.Ch < 0 || c.Ex < 0 ||
		c.Cqw < 0 || c.Cqh < 0 || c.Cqmin < 0 || c.Cqmax < 0
	for _, f := range c.Fns {
		if f.Scale == 0 {
			continue
		}
		if f.Scale < 0 || f.Fn == nil || !(Length{Unit: UnitMath, Fn: f.Fn}).DefinitelyNegative() {
			return false
		}
		strict = true
	}
	return strict
}

// Resolve converts l to points against DefaultViewport; see
// ResolveVP for the general form.
func (l Length) Resolve(fontSize, rootFontSize, percentBase float64) float64 {
	return l.ResolveVP(DefaultViewport(), fontSize, rootFontSize, percentBase)
}

// ResolveVP converts l to points. fontSize and rootFontSize are in
// points; percentBase is the reference size for percentages; vp is
// the viewport the viewport units resolve against. The font-relative
// ch and ex units are approximated as 0.5em; callers that know the
// element's font use ResolveFont to resolve ch exactly.
func (l Length) ResolveVP(vp Viewport, fontSize, rootFontSize, percentBase float64) float64 {
	return l.ResolveFont(vp, fontSize, rootFontSize, percentBase, fontSize*0.5, fontSize*0.5)
}

// ResolveFont is ResolveVP with explicit font metrics: chPt is the
// size of 1ch in points (the advance of the '0' glyph in the
// element's font at its font size) and exPt is the size of 1ex.
func (l Length) ResolveFont(vp Viewport, fontSize, rootFontSize, percentBase, chPt, exPt float64) float64 {
	switch l.Unit {
	case UnitCalc:
		if l.Calc == nil {
			return 0
		}
		c := l.Calc
		v := c.Pt + c.Em*fontSize + c.Rem*rootFontSize + c.Pct*percentBase/100 +
			c.Vw*vp.W/100 + c.Vh*vp.H/100 +
			c.VMin*math.Min(vp.W, vp.H)/100 + c.VMax*math.Max(vp.W, vp.H)/100 +
			c.Cqw*vp.cqW()/100 + c.Cqh*vp.cqH()/100 +
			c.Cqmin*math.Min(vp.cqW(), vp.cqH())/100 + c.Cqmax*math.Max(vp.cqW(), vp.cqH())/100 +
			c.Ch*chPt + c.Ex*exPt
		for _, f := range c.Fns {
			v += f.Scale * Length{Unit: UnitMath, Fn: f.Fn}.ResolveFont(vp, fontSize, rootFontSize, percentBase, chPt, exPt)
		}
		return v
	case UnitMath:
		if l.Fn == nil || len(l.Fn.Args) == 0 {
			return 0
		}
		args := make([]float64, len(l.Fn.Args))
		for i, a := range l.Fn.Args {
			args[i] = a.ResolveFont(vp, fontSize, rootFontSize, percentBase, chPt, exPt)
		}
		switch l.Fn.Kind {
		case "min":
			v := args[0]
			for _, a := range args[1:] {
				v = math.Min(v, a)
			}
			return v
		case "max":
			v := args[0]
			for _, a := range args[1:] {
				v = math.Max(v, a)
			}
			return v
		default: // clamp(lo, val, hi) = max(lo, min(val, hi))
			if len(args) != 3 {
				return 0
			}
			return math.Max(args[0], math.Min(args[1], args[2]))
		}
	case UnitPC:
		return l.Value * 12
	case UnitCH:
		return l.Value * chPt
	case UnitEX:
		return l.Value * exPt
	case UnitVW:
		return l.Value * vp.W / 100
	case UnitVH:
		return l.Value * vp.H / 100
	case UnitVMin:
		return l.Value * math.Min(vp.W, vp.H) / 100
	case UnitVMax:
		return l.Value * math.Max(vp.W, vp.H) / 100
	case UnitCQW:
		return l.Value * vp.cqW() / 100
	case UnitCQH:
		return l.Value * vp.cqH() / 100
	case UnitCQMin:
		return l.Value * math.Min(vp.cqW(), vp.cqH()) / 100
	case UnitCQMax:
		return l.Value * math.Max(vp.cqW(), vp.cqH()) / 100
	case UnitEM:
		return l.Value * fontSize
	case UnitREM:
		return l.Value * rootFontSize
	case UnitPercent:
		return percentBase * l.Value / 100
	case UnitPT:
		return l.Value
	case UnitMM:
		return l.Value * 72 / 25.4
	case UnitCM:
		return l.Value * 720 / 25.4
	case UnitIN:
		return l.Value * 72
	}
	return l.Value * 0.75 // px and bare numbers
}

// HasCh reports whether resolving the length depends on the ch unit:
// a plain ch length, or a calc() / math function holding a nonzero ch
// term (including inside nested function arguments). Layout uses it
// to consult the element's font only when the answer can actually
// change, so lengths without ch never trigger a face lookup.
func (l Length) HasCh() bool {
	switch l.Unit {
	case UnitCH:
		return true
	case UnitCalc:
		if l.Calc == nil {
			return false
		}
		if l.Calc.Ch != 0 {
			return true
		}
		for _, f := range l.Calc.Fns {
			if f.Scale != 0 && f.Fn != nil && (Length{Unit: UnitMath, Fn: f.Fn}).HasCh() {
				return true
			}
		}
	case UnitMath:
		if l.Fn == nil {
			return false
		}
		for _, a := range l.Fn.Args {
			if a.HasCh() {
				return true
			}
		}
	}
	return false
}

// HasPercent reports whether the resolved value depends on the percentage
// base: a plain percentage, or a calc() with a nonzero percentage term.
func (l Length) HasPercent() bool {
	if l.Unit == UnitMath && l.Fn != nil {
		for _, a := range l.Fn.Args {
			if a.HasPercent() {
				return true
			}
		}
		return false
	}
	if l.Unit == UnitCalc && l.Calc != nil {
		if l.Calc.Pct != 0 {
			return true
		}
		for _, f := range l.Calc.Fns {
			if f.Fn != nil && (Length{Unit: UnitMath, Fn: f.Fn}).HasPercent() {
				return true
			}
		}
		return false
	}
	return l.Unit == UnitPercent
}

// isCalcValue reports whether s is written as a calc(), min(), max() or
// clamp() expression.
func isCalcValue(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(s, "calc(") || strings.HasPrefix(s, "min(") ||
		strings.HasPrefix(s, "max(") || strings.HasPrefix(s, "clamp(")
}

// parseMathFunc parses a complete min(), max() or clamp() value (already
// lower-cased and trimmed). Each argument is a length, a calc() or a bare
// calc expression such as "100% - 20px". When every argument is a bare
// number the result is folded into a number.
func parseMathFunc(kind, s string) (Length, bool) {
	open := len(kind)
	if len(s) < open+2 || s[open] != '(' || matchClose(s, open, '(', ')') != len(s)-1 {
		return Length{}, false
	}
	parts := splitTopLevel(s[open+1:len(s)-1], ',')
	if len(parts) == 0 || (kind == "clamp" && len(parts) != 3) {
		return Length{}, false
	}
	args := make([]Length, 0, len(parts))
	allNum := true
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return Length{}, false
		}
		l, ok := ParseLength(p)
		if !ok {
			l, ok = parseCalc("calc(" + p + ")")
		}
		if !ok {
			return Length{}, false
		}
		if l.Unit != UnitNone {
			allNum = false
		}
		args = append(args, l)
	}
	if allNum {
		f := Length{Unit: UnitMath, Fn: &MathFunc{Kind: kind, Args: args}}
		return Length{Value: f.Resolve(0, 0, 0) / 0.75, Unit: UnitNone}, true
	}
	for _, a := range args {
		if a.Unit == UnitNone {
			return Length{}, false // a number cannot mix with lengths
		}
	}
	return Length{Unit: UnitMath, Fn: &MathFunc{Kind: kind, Args: args}}, true
}

// calcVal is a value during calc() evaluation: a pure number (isNum) or a
// length in linear form.
type calcVal struct {
	isNum bool
	n     float64
	t     CalcTerms
}

func (a calcVal) scale(k float64) calcVal {
	var fns []CalcFnTerm
	if len(a.t.Fns) > 0 {
		fns = make([]CalcFnTerm, len(a.t.Fns))
		for i, f := range a.t.Fns {
			fns[i] = CalcFnTerm{Fn: f.Fn, Scale: f.Scale * k}
		}
	}
	return calcVal{isNum: a.isNum, n: a.n * k, t: CalcTerms{
		Pt: a.t.Pt * k, Em: a.t.Em * k, Rem: a.t.Rem * k, Pct: a.t.Pct * k,
		Vw: a.t.Vw * k, Vh: a.t.Vh * k, VMin: a.t.VMin * k, VMax: a.t.VMax * k,
		Cqw: a.t.Cqw * k, Cqh: a.t.Cqh * k, Cqmin: a.t.Cqmin * k, Cqmax: a.t.Cqmax * k,
		Ch: a.t.Ch * k, Ex: a.t.Ex * k,
		HasPct: a.t.HasPct, HasLen: a.t.HasLen, Fns: fns,
	}}
}

// mathFuncTraits derives the HasLen / HasPct provenance flags of a math
// function from its arguments.
func mathFuncTraits(f *MathFunc) (hasLen, hasPct bool) {
	for _, a := range f.Args {
		if lengthArgHasLen(a) {
			hasLen = true
		}
		if a.HasPercent() || (a.Unit == UnitCalc && a.Calc != nil && a.Calc.HasPct) {
			hasPct = true
		}
	}
	return
}

// lengthArgHasLen reports whether a math function argument carries a real
// length term. Percentage-only arguments, including nested calc() / min() /
// max() / clamp() made of percentages alone, do not.
func lengthArgHasLen(a Length) bool {
	switch a.Unit {
	case UnitNone, UnitPercent:
		return false
	case UnitCalc:
		if a.Calc == nil {
			return false
		}
		if a.Calc.HasLen {
			return true
		}
		for _, ft := range a.Calc.Fns {
			if ft.Fn != nil {
				if l, _ := mathFuncTraits(ft.Fn); l {
					return true
				}
			}
		}
		return false
	case UnitMath:
		if a.Fn == nil {
			return false
		}
		l, _ := mathFuncTraits(a.Fn)
		return l
	}
	return true
}

type calcParser struct {
	s   string
	pos int
}

// parseCalc parses a complete "calc(...)" value (already lower-cased and
// trimmed). A result without any length term is a bare number.
func parseCalc(s string) (Length, bool) {
	p := &calcParser{s: s}
	v, ok := p.factor()
	if !ok {
		return Length{}, false
	}
	p.skipSpace()
	if p.pos != len(p.s) {
		return Length{}, false
	}
	if v.isNum {
		if math.IsNaN(v.n) || math.IsInf(v.n, 0) {
			return Length{}, false
		}
		return Length{Value: v.n, Unit: UnitNone}, true
	}
	checks := []float64{v.t.Pt, v.t.Em, v.t.Rem, v.t.Pct, v.t.Vw, v.t.Vh, v.t.VMin, v.t.VMax, v.t.Cqw, v.t.Cqh, v.t.Cqmin, v.t.Cqmax, v.t.Ch, v.t.Ex}
	for _, f := range v.t.Fns {
		checks = append(checks, f.Scale)
	}
	for _, f := range checks {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return Length{}, false
		}
	}
	t := v.t
	return Length{Unit: UnitCalc, Calc: &t}, true
}

func (p *calcParser) skipSpace() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t' || p.s[p.pos] == '\n' || p.s[p.pos] == '\r' || p.s[p.pos] == '\f') {
		p.pos++
	}
}

// expr := term (('+'|'-') term)*
func (p *calcParser) expr() (calcVal, bool) {
	a, ok := p.term()
	if !ok {
		return a, false
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.s) || (p.s[p.pos] != '+' && p.s[p.pos] != '-') {
			return a, true
		}
		op := p.s[p.pos]
		p.pos++
		b, ok := p.term()
		if !ok || a.isNum != b.isNum {
			return a, false
		}
		if op == '-' {
			b = b.scale(-1)
		}
		a.n += b.n
		a.t.Pt += b.t.Pt
		a.t.Em += b.t.Em
		a.t.Rem += b.t.Rem
		a.t.Pct += b.t.Pct
		a.t.HasPct = a.t.HasPct || b.t.HasPct
		a.t.HasLen = a.t.HasLen || b.t.HasLen
		a.t.Vw += b.t.Vw
		a.t.Vh += b.t.Vh
		a.t.VMin += b.t.VMin
		a.t.VMax += b.t.VMax
		a.t.Cqw += b.t.Cqw
		a.t.Cqh += b.t.Cqh
		a.t.Cqmin += b.t.Cqmin
		a.t.Cqmax += b.t.Cqmax
		a.t.Ch += b.t.Ch
		a.t.Ex += b.t.Ex
		if len(b.t.Fns) > 0 {
			merged := make([]CalcFnTerm, 0, len(a.t.Fns)+len(b.t.Fns))
			merged = append(merged, a.t.Fns...)
			a.t.Fns = append(merged, b.t.Fns...)
		}
	}
}

// term := factor (('*'|'/') factor)*
func (p *calcParser) term() (calcVal, bool) {
	a, ok := p.factor()
	if !ok {
		return a, false
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.s) || (p.s[p.pos] != '*' && p.s[p.pos] != '/') {
			return a, true
		}
		op := p.s[p.pos]
		p.pos++
		b, ok := p.factor()
		if !ok {
			return a, false
		}
		if op == '*' {
			switch {
			case a.isNum:
				a = b.scale(a.n)
			case b.isNum:
				a = a.scale(b.n)
			default:
				return a, false // length * length
			}
			continue
		}
		if !b.isNum || b.n == 0 {
			return a, false
		}
		a = a.scale(1 / b.n)
	}
}

// factor := number[unit] | '(' expr ')' | 'calc(' expr ')' | ('-'|'+') factor
func (p *calcParser) factor() (calcVal, bool) {
	p.skipSpace()
	if p.pos >= len(p.s) {
		return calcVal{}, false
	}
	switch c := p.s[p.pos]; {
	case c == '(':
		p.pos++
		return p.group()
	case strings.HasPrefix(p.s[p.pos:], "calc("):
		p.pos += len("calc(")
		return p.group()
	case strings.HasPrefix(p.s[p.pos:], "min("), strings.HasPrefix(p.s[p.pos:], "max("),
		strings.HasPrefix(p.s[p.pos:], "clamp("):
		return p.mathFn()
	case c == '-' || c == '+':
		p.pos++
		v, ok := p.factor()
		if !ok {
			return v, false
		}
		if c == '-' {
			v = v.scale(-1)
		}
		return v, true
	}
	return p.number()
}

// mathFn parses a min(), max() or clamp() factor at the current position.
func (p *calcParser) mathFn() (calcVal, bool) {
	open := p.pos + strings.IndexByte(p.s[p.pos:], '(')
	end := matchClose(p.s, open, '(', ')')
	if end < 0 {
		return calcVal{}, false
	}
	l, ok := ParseLength(p.s[p.pos : end+1])
	if !ok {
		return calcVal{}, false
	}
	p.pos = end + 1
	switch l.Unit {
	case UnitNone:
		return calcVal{isNum: true, n: l.Value}, true
	case UnitCalc:
		if l.Calc == nil {
			return calcVal{}, false
		}
		return calcVal{t: *l.Calc}, true
	case UnitMath:
		if l.Fn == nil {
			return calcVal{}, false
		}
		hasLen, hasPct := mathFuncTraits(l.Fn)
		return calcVal{t: CalcTerms{
			Fns:    []CalcFnTerm{{Fn: l.Fn, Scale: 1}},
			HasLen: hasLen, HasPct: hasPct,
		}}, true
	}
	return calcVal{}, false
}

// group parses the inside of a parenthesis whose '(' is already consumed.
func (p *calcParser) group() (calcVal, bool) {
	v, ok := p.expr()
	if !ok {
		return v, false
	}
	p.skipSpace()
	if p.pos >= len(p.s) || p.s[p.pos] != ')' {
		return v, false
	}
	p.pos++
	return v, true
}

// number parses an unsigned number with an optional unit and folds the unit
// into the linear form.
func (p *calcParser) number() (calcVal, bool) {
	s, i := p.s, p.pos
	digits := 0
	for i < len(s) && isDigit(s[i]) {
		i++
		digits++
	}
	if i+1 < len(s) && s[i] == '.' && isDigit(s[i+1]) {
		i++
		for i < len(s) && isDigit(s[i]) {
			i++
			digits++
		}
	}
	if digits == 0 {
		return calcVal{}, false
	}
	v, err := strconv.ParseFloat(s[p.pos:i], 64)
	if err != nil {
		return calcVal{}, false
	}
	j := i
	for j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] == '%') {
		j++
	}
	unit := s[i:j]
	p.pos = j
	switch unit {
	case "":
		return calcVal{isNum: true, n: v}, true
	case "px":
		return calcVal{t: CalcTerms{Pt: v * 0.75, HasLen: true}}, true
	case "pt":
		return calcVal{t: CalcTerms{Pt: v, HasLen: true}}, true
	case "mm":
		return calcVal{t: CalcTerms{Pt: v * 72 / 25.4, HasLen: true}}, true
	case "cm":
		return calcVal{t: CalcTerms{Pt: v * 720 / 25.4, HasLen: true}}, true
	case "in":
		return calcVal{t: CalcTerms{Pt: v * 72, HasLen: true}}, true
	case "em":
		return calcVal{t: CalcTerms{Em: v, HasLen: true}}, true
	case "ch":
		// ch stays its own term: its size depends on the element's
		// font, not on the font size alone.
		return calcVal{t: CalcTerms{Ch: v, HasLen: true}}, true
	case "ex":
		return calcVal{t: CalcTerms{Ex: v, HasLen: true}}, true
	case "rem":
		return calcVal{t: CalcTerms{Rem: v, HasLen: true}}, true
	case "%":
		return calcVal{t: CalcTerms{Pct: v, HasPct: true}}, true
	case "pc":
		return calcVal{t: CalcTerms{Pt: v * 12, HasLen: true}}, true
	}
	// Viewport units stay symbolic terms; vmin and vmax pick their
	// dimension at resolution time, not from the viewport shape that
	// happens to be current while parsing.
	if u, ok := unitNames[unit]; ok {
		switch u {
		case UnitVW:
			return calcVal{t: CalcTerms{Vw: v, HasLen: true}}, true
		case UnitVH:
			return calcVal{t: CalcTerms{Vh: v, HasLen: true}}, true
		case UnitVMin:
			return calcVal{t: CalcTerms{VMin: v, HasLen: true}}, true
		case UnitVMax:
			return calcVal{t: CalcTerms{VMax: v, HasLen: true}}, true
		case UnitCQW:
			return calcVal{t: CalcTerms{Cqw: v, HasLen: true}}, true
		case UnitCQH:
			return calcVal{t: CalcTerms{Cqh: v, HasLen: true}}, true
		case UnitCQMin:
			return calcVal{t: CalcTerms{Cqmin: v, HasLen: true}}, true
		case UnitCQMax:
			return calcVal{t: CalcTerms{Cqmax: v, HasLen: true}}, true
		}
	}
	return calcVal{}, false
}

// Color is an sRGB color. R, G, B and A are in 0..1.
// When HasAlpha is true, A is the alpha (0 is fully transparent, 1 is opaque).
// When HasAlpha is false, the color is opaque. The zero Color is therefore
// opaque black: the initial color property, and composite literals that set
// only R, G and B, stay opaque.
type Color struct {
	R, G, B  float64
	A        float64
	HasAlpha bool
}

// Alpha returns the alpha in 0..1. A color with HasAlpha false is opaque.
func (c Color) Alpha() float64 {
	if !c.HasAlpha {
		return 1
	}
	return clamp01(c.A)
}

func rgb8(r, g, b int) Color {
	return Color{float64(r) / 255, float64(g) / 255, float64(b) / 255, 1, true}
}

// currentColorAlpha marks the currentColor keyword: a Color whose A is this
// value with HasAlpha set. It is resolved by the cascade (see
// Style.resolveCurrentColor) once the element's own color is known, so it
// never reaches layout. Using a sentinel keeps Color's fields unchanged.
const currentColorAlpha = -1.0

// CurrentColor is the unresolved currentColor keyword.
var CurrentColor = Color{A: currentColorAlpha, HasAlpha: true}

// IsCurrentColor reports whether c is the unresolved currentColor keyword.
func (c Color) IsCurrentColor() bool { return c.HasAlpha && c.A == currentColorAlpha }

// namedColorHex lists the CSS named colors (CSS Color 4) as 0xRRGGBB.
var namedColorHex = map[string]uint32{
	"aliceblue": 0xf0f8ff, "antiquewhite": 0xfaebd7, "aqua": 0x00ffff, "aquamarine": 0x7fffd4,
	"azure": 0xf0ffff, "beige": 0xf5f5dc, "bisque": 0xffe4c4, "black": 0x000000,
	"blanchedalmond": 0xffebcd, "blue": 0x0000ff, "blueviolet": 0x8a2be2, "brown": 0xa52a2a,
	"burlywood": 0xdeb887, "cadetblue": 0x5f9ea0, "chartreuse": 0x7fff00, "chocolate": 0xd2691e,
	"coral": 0xff7f50, "cornflowerblue": 0x6495ed, "cornsilk": 0xfff8dc, "crimson": 0xdc143c,
	"cyan": 0x00ffff, "darkblue": 0x00008b, "darkcyan": 0x008b8b, "darkgoldenrod": 0xb8860b,
	"darkgray": 0xa9a9a9, "darkgreen": 0x006400, "darkgrey": 0xa9a9a9, "darkkhaki": 0xbdb76b,
	"darkmagenta": 0x8b008b, "darkolivegreen": 0x556b2f, "darkorange": 0xff8c00, "darkorchid": 0x9932cc,
	"darkred": 0x8b0000, "darksalmon": 0xe9967a, "darkseagreen": 0x8fbc8f, "darkslateblue": 0x483d8b,
	"darkslategray": 0x2f4f4f, "darkslategrey": 0x2f4f4f, "darkturquoise": 0x00ced1, "darkviolet": 0x9400d3,
	"deeppink": 0xff1493, "deepskyblue": 0x00bfff, "dimgray": 0x696969, "dimgrey": 0x696969,
	"dodgerblue": 0x1e90ff, "firebrick": 0xb22222, "floralwhite": 0xfffaf0, "forestgreen": 0x228b22,
	"fuchsia": 0xff00ff, "gainsboro": 0xdcdcdc, "ghostwhite": 0xf8f8ff, "gold": 0xffd700,
	"goldenrod": 0xdaa520, "gray": 0x808080, "green": 0x008000, "greenyellow": 0xadff2f,
	"grey": 0x808080, "honeydew": 0xf0fff0, "hotpink": 0xff69b4, "indianred": 0xcd5c5c,
	"indigo": 0x4b0082, "ivory": 0xfffff0, "khaki": 0xf0e68c, "lavender": 0xe6e6fa,
	"lavenderblush": 0xfff0f5, "lawngreen": 0x7cfc00, "lemonchiffon": 0xfffacd, "lightblue": 0xadd8e6,
	"lightcoral": 0xf08080, "lightcyan": 0xe0ffff, "lightgoldenrodyellow": 0xfafad2, "lightgray": 0xd3d3d3,
	"lightgreen": 0x90ee90, "lightgrey": 0xd3d3d3, "lightpink": 0xffb6c1, "lightsalmon": 0xffa07a,
	"lightseagreen": 0x20b2aa, "lightskyblue": 0x87cefa, "lightslategray": 0x778899, "lightslategrey": 0x778899,
	"lightsteelblue": 0xb0c4de, "lightyellow": 0xffffe0, "lime": 0x00ff00, "limegreen": 0x32cd32,
	"linen": 0xfaf0e6, "magenta": 0xff00ff, "maroon": 0x800000, "mediumaquamarine": 0x66cdaa,
	"mediumblue": 0x0000cd, "mediumorchid": 0xba55d3, "mediumpurple": 0x9370db, "mediumseagreen": 0x3cb371,
	"mediumslateblue": 0x7b68ee, "mediumspringgreen": 0x00fa9a, "mediumturquoise": 0x48d1cc, "mediumvioletred": 0xc71585,
	"midnightblue": 0x191970, "mintcream": 0xf5fffa, "mistyrose": 0xffe4e1, "moccasin": 0xffe4b5,
	"navajowhite": 0xffdead, "navy": 0x000080, "oldlace": 0xfdf5e6, "olive": 0x808000,
	"olivedrab": 0x6b8e23, "orange": 0xffa500, "orangered": 0xff4500, "orchid": 0xda70d6,
	"palegoldenrod": 0xeee8aa, "palegreen": 0x98fb98, "paleturquoise": 0xafeeee, "palevioletred": 0xdb7093,
	"papayawhip": 0xffefd5, "peachpuff": 0xffdab9, "peru": 0xcd853f, "pink": 0xffc0cb,
	"plum": 0xdda0dd, "powderblue": 0xb0e0e6, "purple": 0x800080, "rebeccapurple": 0x663399,
	"red": 0xff0000, "rosybrown": 0xbc8f8f, "royalblue": 0x4169e1, "saddlebrown": 0x8b4513,
	"salmon": 0xfa8072, "sandybrown": 0xf4a460, "seagreen": 0x2e8b57, "seashell": 0xfff5ee,
	"sienna": 0xa0522d, "silver": 0xc0c0c0, "skyblue": 0x87ceeb, "slateblue": 0x6a5acd,
	"slategray": 0x708090, "slategrey": 0x708090, "snow": 0xfffafa, "springgreen": 0x00ff7f,
	"steelblue": 0x4682b4, "tan": 0xd2b48c, "teal": 0x008080, "thistle": 0xd8bfd8,
	"tomato": 0xff6347, "turquoise": 0x40e0d0, "violet": 0xee82ee, "wheat": 0xf5deb3,
	"white": 0xffffff, "whitesmoke": 0xf5f5f5, "yellow": 0xffff00, "yellowgreen": 0x9acd32,
}

// systemColorHex lists the CSS system colors (CSS Color 4) with the
// light-theme values this engine paints. They are kept apart from the
// named colors because their values come from the (fixed, light) user
// agent theme, not from the color keyword table: Canvas is the page
// background, ButtonFace matches the UA default button background
// (#f0f0f0 in cascade.go), Highlight / SelectedItem use the common
// light-theme selection blue and AccentColor the common UA accent blue.
var systemColorHex = map[string]uint32{
	"canvas": 0xffffff, "canvastext": 0x000000,
	"buttonface": 0xf0f0f0, "buttontext": 0x000000, "buttonborder": 0x767676,
	"field": 0xffffff, "fieldtext": 0x000000,
	"highlight": 0x3390ff, "highlighttext": 0xffffff,
	"linktext": 0x0000ee, "visitedtext": 0x551a8b, "activetext": 0xff0000,
	"graytext": 0x6d6d6d,
	"mark":     0xffff00, "marktext": 0x000000,
	"accentcolor": 0x0078d4, "accentcolortext": 0xffffff,
	"selecteditem": 0x3390ff, "selecteditemtext": 0xffffff,
}

var systemColors = func() map[string]Color {
	m := make(map[string]Color, len(systemColorHex))
	for name, v := range systemColorHex {
		m[name] = rgb8(int(v>>16), int(v>>8&0xff), int(v&0xff))
	}
	return m
}()

var namedColors = func() map[string]Color {
	m := make(map[string]Color, len(namedColorHex))
	for name, v := range namedColorHex {
		m[name] = rgb8(int(v>>16), int(v>>8&0xff), int(v&0xff))
	}
	return m
}()

// ParseColor parses a named color, a system color, currentColor,
// #rgb/#rgba/#rrggbb/#rrggbbaa, rgb()/rgba(), hsl()/hsla(), hwb(), lab(),
// lch(), oklab(), oklch(), color-mix(), light-dark(), color() with a
// predefined color space, and the relative color syntax
// (rgb(from <color> ...) and friends). An omitted alpha is opaque.
// In rgb()/rgba() the alpha is a 0..1 number or a percentage; RGB
// components are 0..255 or percentages. Wide-gamut results are
// clipped to sRGB.
func ParseColor(s string) (Color, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := namedColors[s]; ok {
		return c, true
	}
	if c, ok := systemColors[s]; ok {
		return c, true
	}
	if s == "currentcolor" {
		return CurrentColor, true
	}
	if s == "transparent" {
		// transparent is the <color> keyword for rgba(0, 0, 0, 0).
		return Color{HasAlpha: true}, true
	}
	if strings.HasPrefix(s, "#") {
		return parseHexColor(s[1:])
	}
	if strings.HasPrefix(s, "light-dark(") && strings.HasSuffix(s, ")") {
		return parseLightDark(s[len("light-dark(") : len(s)-1])
	}
	if strings.HasPrefix(s, "color-mix(") && strings.HasSuffix(s, ")") {
		return parseColorMix(s[len("color-mix(") : len(s)-1])
	}
	if strings.HasPrefix(s, "color(") && strings.HasSuffix(s, ")") {
		return parseColorSpace(s[len("color(") : len(s)-1])
	}
	if i := strings.IndexByte(s, '('); i > 0 && strings.HasSuffix(s, ")") {
		switch s[:i] {
		case "hsl", "hsla", "hwb", "lab", "lch", "oklab", "oklch":
			return parseColorFunc(s[:i], s[i+1:len(s)-1])
		}
	}
	if strings.HasPrefix(s, "rgb") && strings.HasSuffix(s, ")") {
		open := strings.IndexByte(s, '(')
		if open < 0 {
			return Color{}, false
		}
		inner := s[open+1 : len(s)-1]
		if isRelativeInner(inner) {
			return parseRelativeColor("rgb", inner)
		}
		compStr, alphaStr, hasAlpha, ok := colorArgs(inner, true)
		if !ok {
			return Color{}, false
		}
		if hasTopLevelChar(inner, ',') {
			// The legacy rgb() syntax does not mix numbers and
			// percentages across the three components. A calc()
			// component counts by the kind of value it evaluates to.
			pct := colorComponentIsPercent(compStr[0])
			if colorComponentIsPercent(compStr[1]) != pct || colorComponentIsPercent(compStr[2]) != pct {
				return Color{}, false
			}
		}
		var comp [3]float64
		for i := 0; i < 3; i++ {
			v, ok := parseRGBComponent(compStr[i])
			if !ok {
				return Color{}, false
			}
			comp[i] = v
		}
		alpha := 1.0
		if hasAlpha {
			v, ok := parseAlpha(alphaStr)
			if !ok {
				return Color{}, false
			}
			alpha = v
		}
		return Color{comp[0], comp[1], comp[2], alpha, true}, true
	}
	return Color{}, false
}

// parseHexColor parses rgb, rgba, rrggbb, or rrggbbaa hex digits.
func parseHexColor(h string) (Color, bool) {
	switch len(h) {
	case 3, 4:
		var b strings.Builder
		b.Grow(len(h) * 2)
		for i := 0; i < len(h); i++ {
			b.WriteByte(h[i])
			b.WriteByte(h[i])
		}
		h = b.String()
	case 6, 8:
	default:
		return Color{}, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return Color{}, false
	}
	if len(h) == 6 {
		return rgb8(int(v>>16), int(v>>8&0xff), int(v&0xff)), true
	}
	return Color{
		float64(v>>24) / 255,
		float64(v>>16&0xff) / 255,
		float64(v>>8&0xff) / 255,
		float64(v&0xff) / 255,
		true,
	}, true
}

func parseRGBComponent(s string) (float64, bool) {
	if isCalcValue(s) {
		v, pct, ok := evalColorCalc(s)
		if !ok {
			return 0, false
		}
		if pct {
			return clamp01(v / 100), true
		}
		return clamp01(v / 255), true
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(s[:len(s)-1], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return clamp01(v / 100), true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return clamp01(v / 255), true
}

// parseAlpha parses a CSS alpha value: a number in 0..1, or a percentage.
func parseAlpha(s string) (float64, bool) {
	if isCalcValue(s) {
		v, pct, ok := evalColorCalc(s)
		if !ok {
			return 0, false
		}
		if pct {
			return clamp01(v / 100), true
		}
		return clamp01(v), true
	}
	if strings.HasSuffix(s, "%") {
		v, err := strconv.ParseFloat(s[:len(s)-1], 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return clamp01(v / 100), true
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return clamp01(v), true
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
