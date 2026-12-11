//go:build asagao_js

package scripting

import (
	"math"
	"math/big"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"
)

// localeNumberOptions holds the subset of Intl.NumberFormat options
// that Number/BigInt.prototype.toLocaleString honors.
type localeNumberOptions struct {
	minIntegerDigits  int
	minFractionDigits int
	maxFractionDigits int
	useGrouping       bool
}

// installLocaleOverrides replaces Jswani's Number and BigInt
// toLocaleString, which are aliases of toString and so read the first
// argument (a locale tag) as a radix and throw RangeError (Issue #548).
// The replacements ignore the locales argument and format like en-US.
func (s *jswaniSession) installLocaleOverrides() {
	s.defineLocaleString("Number", func(call jswani.FunctionCall) jswani.Value {
		v := s.thisValueOf(call.This, jswani.IsNumber, "Number")
		o := s.parseLocaleNumberOptions(call.Argument(1))
		return s.vm.ToValue(formatLocaleFloat(v.ToFloat(), o))
	})
	s.defineLocaleString("BigInt", func(call jswani.FunctionCall) jswani.Value {
		v := s.thisValueOf(call.This, jswani.IsBigInt, "BigInt")
		n, ok := v.Export().(*big.Int)
		if !ok {
			panic(s.vm.NewTypeError("BigInt.prototype.toLocaleString called on incompatible receiver"))
		}
		o := s.parseLocaleNumberOptions(call.Argument(1))
		digits := new(big.Int).Abs(n).String()
		return s.vm.ToValue(formatLocaleNumber(n.Sign() < 0, digits, strings.Repeat("0", o.minFractionDigits), o))
	})
}

func (s *jswaniSession) defineLocaleString(ctor string, fn func(jswani.FunctionCall) jswani.Value) {
	c, ok := s.vm.Get(ctor).(*jswani.Object)
	if !ok || c == nil {
		return
	}
	proto, ok := c.Get("prototype").(*jswani.Object)
	if !ok || proto == nil {
		return
	}
	_ = proto.DefineDataProperty("toLocaleString", s.vm.ToValue(fn), jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_FALSE)
}

// thisValueOf returns the primitive receiver of a toLocaleString call,
// unwrapping wrapper objects through valueOf, or throws a TypeError.
func (s *jswaniSession) thisValueOf(this jswani.Value, is func(jswani.Value) bool, name string) jswani.Value {
	if is(this) {
		return this
	}
	if obj, ok := this.(*jswani.Object); ok && obj != nil {
		if obj.ClassName() != name {
			panic(s.vm.NewTypeError(name + ".prototype.toLocaleString called on incompatible receiver"))
		}
		if fn, ok := jswani.AssertFunction(obj.Get("valueOf")); ok {
			if r, err := fn(obj); err == nil && is(r) {
				return r
			}
		}
	}
	panic(s.vm.NewTypeError(name + ".prototype.toLocaleString called on incompatible receiver"))
}

func (s *jswaniSession) parseLocaleNumberOptions(v jswani.Value) localeNumberOptions {
	o := localeNumberOptions{minIntegerDigits: 1, useGrouping: true}
	maxSet := false
	if v != nil && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		obj := v.ToObject(s.vm)
		readInt := func(name string, lo, hi int) (int, bool) {
			p := obj.Get(name)
			if p == nil || jswani.IsUndefined(p) {
				return 0, false
			}
			n := p.ToInteger()
			if n < int64(lo) || n > int64(hi) {
				panic(s.newRangeError(name + " value is out of range"))
			}
			return int(n), true
		}
		if n, ok := readInt("minimumIntegerDigits", 1, 21); ok {
			o.minIntegerDigits = n
		}
		if n, ok := readInt("minimumFractionDigits", 0, 20); ok {
			o.minFractionDigits = n
		}
		if n, ok := readInt("maximumFractionDigits", 0, 20); ok {
			o.maxFractionDigits = n
			maxSet = true
		}
		if g := obj.Get("useGrouping"); g != nil && !jswani.IsUndefined(g) {
			if str, ok := g.Export().(string); ok {
				o.useGrouping = str != "never"
			} else {
				o.useGrouping = g.ToBoolean()
			}
		}
	}
	if !maxSet {
		o.maxFractionDigits = max(o.minFractionDigits, 3)
	} else if o.maxFractionDigits < o.minFractionDigits {
		o.maxFractionDigits = o.minFractionDigits
	}
	return o
}

func formatLocaleFloat(f float64, o localeNumberOptions) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "∞"
	case math.IsInf(f, -1):
		return "-∞"
	}
	neg := f < 0 || (f == 0 && math.Signbit(f))
	r := new(big.Rat).SetFloat64(math.Abs(f))
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(o.maxFractionDigits)), nil)
	num := new(big.Int).Mul(r.Num(), scale)
	den := r.Denom()
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	// half-expand: ties round away from zero (ECMA-402 default)
	if rem.Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	digits := q.String()
	if n := o.maxFractionDigits + 1 - len(digits); n > 0 {
		digits = strings.Repeat("0", n) + digits
	}
	split := len(digits) - o.maxFractionDigits
	intPart, fracPart := digits[:split], digits[split:]
	return formatLocaleNumber(neg, intPart, fracPart, o)
}

func formatLocaleNumber(negative bool, intPart, fracPart string, o localeNumberOptions) string {
	for len(fracPart) > o.minFractionDigits && strings.HasSuffix(fracPart, "0") {
		fracPart = fracPart[:len(fracPart)-1]
	}
	if n := o.minIntegerDigits - len(intPart); n > 0 {
		intPart = strings.Repeat("0", n) + intPart
	}
	if o.useGrouping && len(intPart) > 3 {
		var b strings.Builder
		first := len(intPart) % 3
		if first > 0 {
			b.WriteString(intPart[:first])
		}
		for i := first; i < len(intPart); i += 3 {
			if b.Len() > 0 {
				b.WriteByte(',')
			}
			b.WriteString(intPart[i : i+3])
		}
		intPart = b.String()
	}
	out := intPart
	if fracPart != "" {
		out += "." + fracPart
	}
	if negative {
		out = "-" + out
	}
	return out
}
