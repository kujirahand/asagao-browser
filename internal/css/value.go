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
)

// Length is a CSS length with its unit.
type Length struct {
	Value float64
	Unit  Unit
	Calc  *CalcTerms // non-nil only when Unit == UnitCalc
}

// CalcTerms is a calc() expression folded into a linear form:
// length = Pt + Em*fontSize + Rem*rootFontSize + Pct*percentBase/100.
type CalcTerms struct {
	Pt, Em, Rem, Pct float64
}

var unitNames = map[string]Unit{
	"": UnitNone, "px": UnitPX, "em": UnitEM, "rem": UnitREM, "%": UnitPercent,
	"pt": UnitPT, "mm": UnitMM, "cm": UnitCM, "in": UnitIN,
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// ParseLength parses a CSS length or bare number. Malformed numbers such as
// "2.em" are rejected, as in CSS.
func ParseLength(s string) (Length, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(s, "calc(") {
		return parseCalc(s)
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
	if l.Unit != UnitCalc || l.Calc == nil {
		return l.Value < 0
	}
	c := l.Calc
	return c.Pt <= 0 && c.Em <= 0 && c.Rem <= 0 && c.Pct <= 0 &&
		(c.Pt < 0 || c.Em < 0 || c.Rem < 0 || c.Pct < 0)
}

func (l Length) Resolve(fontSize, rootFontSize, percentBase float64) float64 {
	switch l.Unit {
	case UnitCalc:
		if l.Calc == nil {
			return 0
		}
		c := l.Calc
		return c.Pt + c.Em*fontSize + c.Rem*rootFontSize + c.Pct*percentBase/100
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

// HasPercent reports whether the resolved value depends on the percentage
// base: a plain percentage, or a calc() with a nonzero percentage term.
func (l Length) HasPercent() bool {
	return l.Unit == UnitPercent || (l.Unit == UnitCalc && l.Calc != nil && l.Calc.Pct != 0)
}

// isCalcValue reports whether s is written as a calc() expression.
func isCalcValue(s string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "calc(")
}

// calcVal is a value during calc() evaluation: a pure number (isNum) or a
// length in linear form.
type calcVal struct {
	isNum bool
	n     float64
	t     CalcTerms
}

func (a calcVal) scale(k float64) calcVal {
	return calcVal{isNum: a.isNum, n: a.n * k, t: CalcTerms{a.t.Pt * k, a.t.Em * k, a.t.Rem * k, a.t.Pct * k}}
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
	for _, f := range [...]float64{v.t.Pt, v.t.Em, v.t.Rem, v.t.Pct} {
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
		return calcVal{t: CalcTerms{Pt: v * 0.75}}, true
	case "pt":
		return calcVal{t: CalcTerms{Pt: v}}, true
	case "mm":
		return calcVal{t: CalcTerms{Pt: v * 72 / 25.4}}, true
	case "cm":
		return calcVal{t: CalcTerms{Pt: v * 720 / 25.4}}, true
	case "in":
		return calcVal{t: CalcTerms{Pt: v * 72}}, true
	case "em":
		return calcVal{t: CalcTerms{Em: v}}, true
	case "rem":
		return calcVal{t: CalcTerms{Rem: v}}, true
	case "%":
		return calcVal{t: CalcTerms{Pct: v}}, true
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

var namedColors = map[string]Color{
	"black": rgb8(0, 0, 0), "white": rgb8(255, 255, 255), "navy": rgb8(0, 0, 128),
	"red": rgb8(255, 0, 0), "blue": rgb8(0, 0, 255), "green": rgb8(0, 128, 0),
	"gray": rgb8(128, 128, 128), "grey": rgb8(128, 128, 128), "silver": rgb8(192, 192, 192),
	"maroon": rgb8(128, 0, 0), "purple": rgb8(128, 0, 128), "yellow": rgb8(255, 255, 0),
	"orange": rgb8(255, 165, 0), "lime": rgb8(0, 255, 0), "aqua": rgb8(0, 255, 255),
	"cyan": rgb8(0, 255, 255), "fuchsia": rgb8(255, 0, 255), "magenta": rgb8(255, 0, 255),
	"teal": rgb8(0, 128, 128), "olive": rgb8(128, 128, 0), "brown": rgb8(165, 42, 42),
	"pink": rgb8(255, 192, 203), "lightgray": rgb8(211, 211, 211), "lightgrey": rgb8(211, 211, 211),
	"darkgray": rgb8(169, 169, 169), "darkgrey": rgb8(169, 169, 169),
}

// ParseColor parses a named color, #rgb/#rgba/#rrggbb/#rrggbbaa, or rgb()/rgba().
// An omitted alpha is opaque. In rgb()/rgba() the alpha is a 0..1 number or a
// percentage; RGB components are 0..255 or percentages.
func ParseColor(s string) (Color, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := namedColors[s]; ok {
		return c, true
	}
	if strings.HasPrefix(s, "#") {
		return parseHexColor(s[1:])
	}
	if strings.HasPrefix(s, "rgb") && strings.HasSuffix(s, ")") {
		open := strings.IndexByte(s, '(')
		if open < 0 {
			return Color{}, false
		}
		args := strings.FieldsFunc(s[open+1:len(s)-1], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
		if len(args) < 3 || len(args) > 4 {
			return Color{}, false
		}
		var comp [3]float64
		for i := 0; i < 3; i++ {
			v, ok := parseRGBComponent(args[i])
			if !ok {
				return Color{}, false
			}
			comp[i] = v
		}
		alpha := 1.0
		if len(args) == 4 {
			v, ok := parseAlpha(args[3])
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
