//go:build asagao_js

package scripting

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"

	"github.com/kujirahand/jswani-go/jswani"
)

// Intl.NumberFormat and Intl.PluralRules for the en/ja subset (Issue #590,
// ECMA-402 sections 15 and 16). Numbers are formatted from a decimal digit
// string rather than float64 arithmetic, so rounding matches ICU.

// intlDecimal is a finite non-negative decimal: value = 0.digits * 10^exp.
// digits has no leading zeros; "" means zero.
type intlDecimal struct {
	digits string
	exp    int
}

// intlDecimalFromFloat converts |f| using the shortest round-trip decimal.
func intlDecimalFromFloat(f float64) intlDecimal {
	str := strconv.FormatFloat(math.Abs(f), 'f', -1, 64)
	intPart, fracPart, _ := strings.Cut(str, ".")
	raw := intPart + fracPart
	point := len(intPart)
	for len(raw) > 0 && raw[0] == '0' {
		raw = raw[1:]
		point--
	}
	if raw == "" {
		return intlDecimal{}
	}
	return intlDecimal{digits: raw, exp: point}.trimmed()
}

// intlDecimalFromBig converts |n|.
func intlDecimalFromBig(n *big.Int) intlDecimal {
	digits := new(big.Int).Abs(n).String()
	if digits == "0" {
		return intlDecimal{}
	}
	return intlDecimal{digits: digits, exp: len(digits)}.trimmed()
}

// trimmed drops trailing zeros, which do not change the value.
func (d intlDecimal) trimmed() intlDecimal {
	d.digits = strings.TrimRight(d.digits, "0")
	if d.digits == "" {
		d.exp = 0
	}
	return d
}

func (d intlDecimal) isZero() bool { return d.digits == "" }

// intDigits is the number of integer digits of the value (at least 1).
func (d intlDecimal) intDigits() int {
	if d.digits == "" || d.exp < 1 {
		return 1
	}
	return d.exp
}

// shift multiplies the value by 10^n.
func (d intlDecimal) shift(n int) intlDecimal {
	if d.digits != "" {
		d.exp += n
	}
	return d
}

// roundDigits keeps the first keep digits, rounding half away from zero.
func roundDigits(digits string, exp, keep int) (string, int) {
	if keep >= len(digits) {
		return digits, exp
	}
	if keep < 0 {
		return "", 0
	}
	if keep == 0 {
		if digits[0] >= '5' {
			return "1", exp + 1
		}
		return "", 0
	}
	head := []byte(digits[:keep])
	if digits[keep] >= '5' {
		i := keep - 1
		for ; i >= 0; i-- {
			if head[i] == '9' {
				head[i] = '0'
				continue
			}
			head[i]++
			break
		}
		if i < 0 { // carried out of the top digit
			head = append([]byte{'1'}, head[:keep-1]...)
			exp++
		}
	}
	return string(head), exp
}

// roundFraction rounds to at most maxFrac fraction digits.
func (d intlDecimal) roundFraction(maxFrac int) intlDecimal {
	if d.digits == "" {
		return d
	}
	digits, exp := roundDigits(d.digits, d.exp, d.exp+maxFrac)
	return intlDecimal{digits, exp}
}

// roundSignificant rounds to at most maxSig significant digits.
func (d intlDecimal) roundSignificant(maxSig int) intlDecimal {
	if d.digits == "" {
		return d
	}
	digits, exp := roundDigits(d.digits, d.exp, maxSig)
	return intlDecimal{digits, exp}
}

// intlNumOptions are the digit and grouping settings used when rendering.
type intlNumOptions struct {
	MinInt, MinFrac, MaxFrac int
	MinSig, MaxSig           int // -1 = unset
	UseGrouping              bool
	GroupingMin2             bool // group only when the integer part has >= 5 digits
}

// rounded applies the rounding settings of o.
func (d intlDecimal) rounded(o intlNumOptions) intlDecimal {
	if o.MaxSig >= 0 {
		return d.roundSignificant(o.MaxSig)
	}
	return d.roundFraction(o.MaxFrac)
}

// renderStrings returns the ungrouped integer and fraction digit strings.
func (d intlDecimal) renderStrings(o intlNumOptions) (intPart, fracPart string) {
	d = d.rounded(o)
	sig := o.MaxSig >= 0
	digits := d.digits
	if sig {
		for len(digits) > o.MinSig && strings.HasSuffix(digits, "0") {
			digits = digits[:len(digits)-1]
		}
		if len(digits) < o.MinSig && digits != "" {
			digits += strings.Repeat("0", o.MinSig-len(digits))
		}
	}
	switch {
	case digits == "":
		intPart = "0"
		if sig && o.MinSig > 1 {
			fracPart = strings.Repeat("0", o.MinSig-1)
		}
	case d.exp <= 0:
		intPart = "0"
		fracPart = strings.Repeat("0", -d.exp) + digits
	case d.exp >= len(digits):
		intPart = digits + strings.Repeat("0", d.exp-len(digits))
	default:
		intPart, fracPart = digits[:d.exp], digits[d.exp:]
	}
	if !sig {
		for len(fracPart) > o.MinFrac && strings.HasSuffix(fracPart, "0") {
			fracPart = fracPart[:len(fracPart)-1]
		}
		if len(fracPart) < o.MinFrac {
			fracPart += strings.Repeat("0", o.MinFrac-len(fracPart))
		}
	}
	if len(intPart) < o.MinInt {
		intPart = strings.Repeat("0", o.MinInt-len(intPart)) + intPart
	}
	return intPart, fracPart
}

// render produces integer/group/decimal/fraction parts (no sign or affixes).
func (d intlDecimal) render(o intlNumOptions) []intlPart {
	intPart, fracPart := d.renderStrings(o)
	var parts []intlPart
	if o.UseGrouping && len(intPart) > 3 && (!o.GroupingMin2 || len(intPart) >= 5) {
		first := len(intPart) % 3
		if first == 0 {
			first = 3
		}
		parts = append(parts, intlPart{Type: "integer", Value: intPart[:first]})
		for i := first; i < len(intPart); i += 3 {
			parts = append(parts,
				intlPart{Type: "group", Value: ","},
				intlPart{Type: "integer", Value: intPart[i : i+3]})
		}
	} else {
		parts = append(parts, intlPart{Type: "integer", Value: intPart})
	}
	if fracPart != "" {
		parts = append(parts,
			intlPart{Type: "decimal", Value: "."},
			intlPart{Type: "fraction", Value: fracPart})
	}
	return parts
}

// intlCurrency is one row of the currency table.
type intlCurrency struct {
	digits   int
	sym      [2]string // en, ja
	nameEn   string
	pluralEn bool // append "s" when the value is not 1
	nameJa   string
}

var intlCurrencies = map[string]intlCurrency{
	"JPY": {0, [2]string{"¥", "￥"}, "Japanese yen", false, "日本円"},
	"USD": {2, [2]string{"$", "$"}, "US dollar", true, "米ドル"},
	"EUR": {2, [2]string{"€", "€"}, "euro", true, "ユーロ"},
	"GBP": {2, [2]string{"£", "£"}, "British pound", true, "英ポンド"},
	"CNY": {2, [2]string{"CN¥", "元"}, "Chinese yuan", false, "中国元"},
	"KRW": {0, [2]string{"₩", "₩"}, "South Korean won", false, "韓国ウォン"},
	"AUD": {2, [2]string{"A$", "A$"}, "Australian dollar", true, "オーストラリア ドル"},
	"CAD": {2, [2]string{"CA$", "CA$"}, "Canadian dollar", true, "カナダ ドル"},
	"CHF": {2, [2]string{"CHF", "CHF"}, "Swiss franc", true, "スイス フラン"},
	"TWD": {2, [2]string{"NT$", "NT$"}, "New Taiwan dollar", true, "新台湾ドル"},
	"HKD": {2, [2]string{"HK$", "HK$"}, "Hong Kong dollar", true, "香港ドル"},
	"SGD": {2, [2]string{"SGD", "SGD"}, "Singapore dollar", true, "シンガポール ドル"},
	"INR": {2, [2]string{"₹", "₹"}, "Indian rupee", true, "インド ルピー"},
	"BRL": {2, [2]string{"R$", "R$"}, "Brazilian real", false, "ブラジル レアル"},
	"MXN": {2, [2]string{"MX$", "MX$"}, "Mexican peso", true, "メキシコ ペソ"},
	"SEK": {2, [2]string{"SEK", "SEK"}, "Swedish krona", false, "スウェーデン クローナ"},
	"NZD": {2, [2]string{"NZ$", "NZ$"}, "New Zealand dollar", true, "ニュージーランド ドル"},
	"PLN": {2, [2]string{"PLN", "PLN"}, "Polish zloty", false, "ポーランド ズウォティ"},
	"THB": {2, [2]string{"THB", "THB"}, "Thai baht", false, "タイ バーツ"},
	"VND": {0, [2]string{"₫", "₫"}, "Vietnamese dong", false, "ベトナム ドン"},
	"PHP": {2, [2]string{"₱", "PHP"}, "Philippine peso", true, "フィリピン ペソ"},
	"IDR": {0, [2]string{"IDR", "IDR"}, "Indonesian rupiah", false, "インドネシア ルピア"},
	"MYR": {2, [2]string{"MYR", "MYR"}, "Malaysian ringgit", false, "マレーシア リンギット"},
	"RUB": {2, [2]string{"RUB", "RUB"}, "Russian ruble", true, "ロシア ルーブル"},
	"TRY": {2, [2]string{"TRY", "TRY"}, "Turkish lira", false, "トルコ リラ"},
	"ZAR": {2, [2]string{"ZAR", "ZAR"}, "South African rand", false, "南アフリカ ランド"},
	"AED": {2, [2]string{"AED", "AED"}, "UAE dirham", true, "UAE ディルハム"},
	"XOF": {0, [2]string{"F CFA", "F CFA"}, "West African CFA franc", true, "西アフリカ CFA フラン"},
}

// intlCurrencyInfo returns the table row, or a generic one for unknown codes.
func intlCurrencyInfo(code string) intlCurrency {
	if c, ok := intlCurrencies[code]; ok {
		return c
	}
	return intlCurrency{2, [2]string{code, code}, code, false, code}
}

// intlCompactUnit is one compact notation magnitude.
type intlCompactUnit struct {
	exp         int
	short, long string
}

var (
	intlCompactEn = []intlCompactUnit{{3, "K", "thousand"}, {6, "M", "million"}, {9, "B", "billion"}, {12, "T", "trillion"}}
	intlCompactJa = []intlCompactUnit{{4, "万", "万"}, {8, "億", "億"}, {12, "兆", "兆"}, {16, "京", "京"}}
)

// intlNumberFormat is the state of one Intl.NumberFormat instance.
type intlNumberFormat struct {
	loc             intlLocale
	style           string // decimal | currency | percent
	currency        string // uppercase code; "" unless currency style
	currencyDisplay string // symbol | code | name | narrowSymbol
	notation        string // standard | scientific | engineering | compact
	compactDisplay  string // short | long
	minInt          int
	minFrac         int
	maxFrac         int
	minSig, maxSig  int // -1 unset
	fracGiven       bool
	sigGiven        bool
	useGrouping     string // auto | always | never | min2
	signDisplay     string // auto | never | always | exceptZero

	bound      jswani.Value
	boundParts jswani.Value
}

// intlDigitOptions holds the digit options shared by NumberFormat and PluralRules.
type intlDigitOptions struct {
	minInt, minFrac, maxFrac int
	minSig, maxSig           int
	fracGiven, sigGiven      bool
}

// intlIntOption reads an integer option in [lo, hi]; ok is false when absent.
func (s *jswaniSession) intlIntOption(obj *jswani.Object, name string, lo, hi int) (int, bool) {
	if obj == nil {
		return 0, false
	}
	v := obj.Get(name)
	if v.IsZero() || jswani.IsUndefined(v) {
		return 0, false
	}
	f := v.ToFloat()
	if math.IsNaN(f) || f < float64(lo) || f > float64(hi) {
		panic(s.newRangeError(name + " value is out of range."))
	}
	return int(math.Floor(f)), true
}

// intlReadDigitOptions implements SetNumberFormatDigitOptions.
func (s *jswaniSession) intlReadDigitOptions(opts *jswani.Object, mnfdDef, mxfdDef int) intlDigitOptions {
	r := intlDigitOptions{minInt: 1, minSig: -1, maxSig: -1}
	if v, ok := s.intlIntOption(opts, "minimumIntegerDigits", 1, 21); ok {
		r.minInt = v
	}
	mn, hasMn := s.intlIntOption(opts, "minimumFractionDigits", 0, 20)
	mx, hasMx := s.intlIntOption(opts, "maximumFractionDigits", 0, 20)
	mnSig, hasMnSig := s.intlIntOption(opts, "minimumSignificantDigits", 1, 21)
	mxSig, hasMxSig := s.intlIntOption(opts, "maximumSignificantDigits", 1, 21)
	r.minFrac, r.maxFrac = mnfdDef, mxfdDef
	switch {
	case hasMn && hasMx:
		if mn > mx {
			panic(s.newRangeError("maximumFractionDigits value is out of range."))
		}
		r.minFrac, r.maxFrac = mn, mx
	case hasMn:
		r.minFrac, r.maxFrac = mn, max(mxfdDef, mn)
	case hasMx:
		r.minFrac, r.maxFrac = min(mnfdDef, mx), mx
	}
	r.fracGiven = hasMn || hasMx
	if hasMnSig || hasMxSig {
		r.minSig, r.maxSig = 1, 21
		if hasMnSig {
			r.minSig = mnSig
		}
		if hasMxSig {
			r.maxSig = mxSig
		} else if r.minSig > r.maxSig {
			r.maxSig = r.minSig
		}
		if r.minSig > r.maxSig {
			panic(s.newRangeError("maximumSignificantDigits value is out of range."))
		}
		r.sigGiven = true
	}
	return r
}

// numOptions returns the render options for plain (non-compact) output.
func (f *intlNumberFormat) numOptions() intlNumOptions {
	return intlNumOptions{
		MinInt: f.minInt, MinFrac: f.minFrac, MaxFrac: f.maxFrac,
		MinSig: f.minSig, MaxSig: f.maxSig,
		UseGrouping:  f.useGrouping != "never",
		GroupingMin2: f.useGrouping == "min2",
	}
}

// compactOptions picks the rounding for a scaled compact value: explicit user
// options win, otherwise integers for two or more digits, else 2 significant.
func (f *intlNumberFormat) compactOptions(scaled intlDecimal) intlNumOptions {
	o := f.numOptions()
	switch {
	case f.sigGiven:
	case f.fracGiven:
		o.MinSig, o.MaxSig = -1, -1
	case scaled.intDigits() >= 2:
		o.MinSig, o.MaxSig, o.MinFrac, o.MaxFrac = -1, -1, 0, 0
	default:
		o.MinSig, o.MaxSig = 1, 2
	}
	return o
}

// compactParts formats an absolute value in compact notation.
func (f *intlNumberFormat) compactParts(dec intlDecimal) []intlPart {
	units := intlCompactEn
	if f.loc.lang == "ja" {
		units = intlCompactJa
	}
	level := -1
	if !dec.isZero() {
		for i, u := range units {
			if dec.exp-1 >= u.exp {
				level = i
			}
		}
	}
	for {
		cur := 0
		if level >= 0 {
			cur = units[level].exp
		}
		scaled := dec.shift(-cur)
		o := f.compactOptions(scaled)
		if level+1 < len(units) && scaled.rounded(o).intDigits() > units[level+1].exp-cur {
			level++
			continue
		}
		parts := scaled.render(o)
		if level >= 0 {
			if f.compactDisplay == "long" && f.loc.lang == "en" {
				parts = append(parts, intlPart{Type: "literal", Value: " "},
					intlPart{Type: "compact", Value: units[level].long})
			} else {
				parts = append(parts, intlPart{Type: "compact", Value: units[level].short})
			}
		}
		return parts
	}
}

// formatParts formats v (Number, BigInt, or anything ToNumber accepts).
func (f *intlNumberFormat) formatParts(v jswani.Value) []intlPart {
	var (
		dec      intlDecimal
		neg      bool
		isNaN    bool
		isInf    bool
		isSingle bool
	)
	if b, ok := v.Export().(*big.Int); ok {
		dec = intlDecimalFromBig(b)
		neg = b.Sign() < 0
	} else {
		x := v.ToFloat()
		switch {
		case math.IsNaN(x):
			isNaN = true
		case math.IsInf(x, 0):
			isInf, neg = true, x < 0
		default:
			dec = intlDecimalFromFloat(x)
			neg = math.Signbit(x)
		}
	}
	isSingle = dec.digits == "1" && dec.exp == 1
	if f.style == "percent" {
		dec = dec.shift(2)
	}

	var body []intlPart
	switch {
	case isNaN:
		body = []intlPart{{Type: "nan", Value: "NaN"}}
	case isInf:
		body = []intlPart{{Type: "infinity", Value: "∞"}}
	case f.notation == "compact":
		body = f.compactParts(dec)
	default:
		// scientific and engineering fall back to standard formatting.
		body = dec.render(f.numOptions())
	}

	var sign string
	switch f.signDisplay {
	case "never":
	case "always":
		if neg {
			sign = "-"
		} else if !isNaN {
			sign = "+"
		}
	case "exceptZero":
		if !isNaN && !dec.isZero() && !isInf || isInf {
			if neg {
				sign = "-"
			} else {
				sign = "+"
			}
		}
	default:
		if neg && !isNaN {
			sign = "-"
		}
	}

	var parts []intlPart
	if sign == "-" {
		parts = append(parts, intlPart{Type: "minusSign", Value: "-"})
	} else if sign == "+" {
		parts = append(parts, intlPart{Type: "plusSign", Value: "+"})
	}
	switch f.style {
	case "currency":
		info := intlCurrencyInfo(f.currency)
		li := 0
		if f.loc.lang == "ja" {
			li = 1
		}
		switch f.currencyDisplay {
		case "code":
			parts = append(parts, intlPart{Type: "currency", Value: f.currency},
				intlPart{Type: "literal", Value: "\u00a0"})
			parts = append(parts, body...)
		case "name":
			name := info.nameEn
			if li == 1 {
				name = info.nameJa
			} else if info.pluralEn && !isSingle {
				name += "s"
			}
			parts = append(parts, body...)
			parts = append(parts, intlPart{Type: "literal", Value: " "},
				intlPart{Type: "currency", Value: name})
		default:
			sym := info.sym[li]
			parts = append(parts, intlPart{Type: "currency", Value: sym})
			if r := []rune(sym); unicode.IsLetter(r[len(r)-1]) {
				parts = append(parts, intlPart{Type: "literal", Value: "\u00a0"})
			}
			parts = append(parts, body...)
		}
	case "percent":
		parts = append(parts, body...)
		parts = append(parts, intlPart{Type: "percentSign", Value: "%"})
	default:
		parts = append(parts, body...)
	}
	return parts
}

func intlJoinParts(parts []intlPart) string {
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString(p.Value)
	}
	return sb.String()
}

// installIntlNumberFormat defines Intl.NumberFormat.
func (s *jswaniSession) installIntlNumberFormat(intl *jswani.Object, reg *intlRegistry) {
	vm := s.vm
	var proto *jswani.Object
	makeInstance := func(call jswani.FunctionCall) *jswani.Object {
		loc := s.resolveIntlLocale(call.Argument(0))
		opts := s.intlOptionsObject(call.Argument(1))
		f := &intlNumberFormat{loc: loc, currencyDisplay: "symbol"}
		f.style = s.intlStringOption(opts, "style", "decimal", "decimal", "currency", "percent")
		if f.style == "currency" {
			var raw jswani.Value
			if opts != nil {
				raw = opts.Get("currency")
			}
			if raw.IsZero() || jswani.IsUndefined(raw) {
				panic(vm.NewTypeError("Currency code is required with currency style."))
			}
			code := raw.String()
			if len(code) != 3 {
				panic(s.newRangeError("Invalid currency code: " + code))
			}
			for _, c := range code {
				if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
					panic(s.newRangeError("Invalid currency code: " + code))
				}
			}
			f.currency = strings.ToUpper(code)
			f.currencyDisplay = s.intlStringOption(opts, "currencyDisplay", "symbol",
				"symbol", "code", "name", "narrowSymbol")
		}
		f.notation = s.intlStringOption(opts, "notation", "standard",
			"standard", "scientific", "engineering", "compact")
		f.compactDisplay = s.intlStringOption(opts, "compactDisplay", "short", "short", "long")

		mnDef, mxDef := 0, 3
		switch f.style {
		case "currency":
			d := intlCurrencyInfo(f.currency).digits
			mnDef, mxDef = d, d
		case "percent":
			mxDef = 0
		}
		if f.notation == "compact" {
			mnDef, mxDef = 0, 0
		}
		d := s.intlReadDigitOptions(opts, mnDef, mxDef)
		f.minInt, f.minFrac, f.maxFrac = d.minInt, d.minFrac, d.maxFrac
		f.minSig, f.maxSig = d.minSig, d.maxSig
		f.fracGiven, f.sigGiven = d.fracGiven, d.sigGiven
		if f.notation == "compact" && !f.fracGiven && !f.sigGiven {
			f.minSig, f.maxSig = 1, 2
		}

		f.useGrouping = "auto"
		if f.notation == "compact" {
			f.useGrouping = "min2"
		}
		if opts != nil {
			if g := opts.Get("useGrouping"); !g.IsZero() && !jswani.IsUndefined(g) {
				if _, isStr := g.Export().(string); isStr {
					switch g.String() {
					case "auto", "always", "never", "min2":
						f.useGrouping = g.String()
					case "true", "false":
						f.useGrouping = "auto"
					default:
						panic(s.newRangeError("Value " + g.String() + " out of range for options property useGrouping"))
					}
				} else if g.ToBoolean() {
					f.useGrouping = "always"
				} else {
					f.useGrouping = "never"
				}
			}
		}
		f.signDisplay = s.intlStringOption(opts, "signDisplay", "auto",
			"auto", "never", "always", "exceptZero")

		obj := vm.NewObject()
		_ = obj.SetPrototype(proto)
		reg.numFmt[obj] = f
		return obj
	}
	ctor, proto := s.intlConstructor("NumberFormat", makeInstance)
	_ = ctor.Set("supportedLocalesOf", s.intlSupportedLocalesOf)

	lookup := func(this *jswani.Object) *intlNumberFormat {
		f := reg.numFmt[this]
		if f == nil {
			panic(vm.NewTypeError("Method Intl.NumberFormat.prototype.format called on incompatible receiver"))
		}
		return f
	}
	s.defineIntlBoundMethod(proto, "format", func(this *jswani.Object) jswani.Value {
		f := lookup(this)
		if f.bound.IsZero() {
			f.bound = vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				return vm.ToValue(intlJoinParts(f.formatParts(call.Argument(0))))
			})
		}
		return f.bound
	})
	s.defineIntlBoundMethod(proto, "formatToParts", func(this *jswani.Object) jswani.Value {
		f := lookup(this)
		if f.boundParts.IsZero() {
			f.boundParts = vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				return s.intlPartsValue(f.formatParts(call.Argument(0)), false)
			})
		}
		return f.boundParts
	})
	_ = proto.Set("resolvedOptions", func(call jswani.FunctionCall) jswani.Value {
		f := lookup(s.intlThis(call, "NumberFormat.prototype.resolvedOptions"))
		o := vm.NewObject()
		_ = o.Set("locale", f.loc.tag)
		_ = o.Set("numberingSystem", "latn")
		_ = o.Set("style", f.style)
		if f.style == "currency" {
			_ = o.Set("currency", f.currency)
			_ = o.Set("currencyDisplay", f.currencyDisplay)
			_ = o.Set("currencySign", "standard")
		}
		_ = o.Set("minimumIntegerDigits", f.minInt)
		_ = o.Set("minimumFractionDigits", f.minFrac)
		_ = o.Set("maximumFractionDigits", f.maxFrac)
		if f.minSig >= 0 {
			_ = o.Set("minimumSignificantDigits", f.minSig)
			_ = o.Set("maximumSignificantDigits", f.maxSig)
		}
		_ = o.Set("useGrouping", f.useGrouping)
		_ = o.Set("notation", f.notation)
		if f.notation == "compact" {
			_ = o.Set("compactDisplay", f.compactDisplay)
		}
		_ = o.Set("signDisplay", f.signDisplay)
		return o.Val()
	})
	_ = intl.Set("NumberFormat", ctor)
}

// intlPluralRules is the state of one Intl.PluralRules instance.
type intlPluralRules struct {
	loc            intlLocale
	typ            string // cardinal | ordinal
	minInt         int
	minFrac        int
	maxFrac        int
	minSig, maxSig int
}

// selectPlural returns the CLDR plural category of x.
func (p *intlPluralRules) selectPlural(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) || p.loc.lang != "en" {
		return "other"
	}
	o := intlNumOptions{MinInt: p.minInt, MinFrac: p.minFrac, MaxFrac: p.maxFrac,
		MinSig: p.minSig, MaxSig: p.maxSig}
	intPart, fracPart := intlDecimalFromFloat(x).renderStrings(o)
	i, _ := strconv.ParseFloat(intPart, 64)
	if p.typ == "ordinal" {
		if fracPart != "" || i >= 1<<53 {
			return "other"
		}
		n := int64(i)
		switch m10, m100 := n%10, n%100; {
		case m10 == 1 && m100 != 11:
			return "one"
		case m10 == 2 && m100 != 12:
			return "two"
		case m10 == 3 && m100 != 13:
			return "few"
		}
		return "other"
	}
	if fracPart == "" && i == 1 {
		return "one"
	}
	return "other"
}

// categories lists the plural categories of the locale and type.
func (p *intlPluralRules) categories() []interface{} {
	switch {
	case p.loc.lang != "en":
		return []interface{}{"other"}
	case p.typ == "ordinal":
		return []interface{}{"one", "two", "few", "other"}
	}
	return []interface{}{"one", "other"}
}

// installIntlPluralRules defines Intl.PluralRules.
func (s *jswaniSession) installIntlPluralRules(intl *jswani.Object, reg *intlRegistry) {
	vm := s.vm
	var proto *jswani.Object
	makeInstance := func(call jswani.FunctionCall) *jswani.Object {
		loc := s.resolveIntlLocale(call.Argument(0))
		opts := s.intlOptionsObject(call.Argument(1))
		p := &intlPluralRules{loc: loc}
		p.typ = s.intlStringOption(opts, "type", "cardinal", "cardinal", "ordinal")
		d := s.intlReadDigitOptions(opts, 0, 3)
		p.minInt, p.minFrac, p.maxFrac = d.minInt, d.minFrac, d.maxFrac
		p.minSig, p.maxSig = d.minSig, d.maxSig
		obj := vm.NewObject()
		_ = obj.SetPrototype(proto)
		reg.plural[obj] = p
		return obj
	}
	ctor, proto := s.intlConstructor("PluralRules", makeInstance)
	_ = ctor.Set("supportedLocalesOf", s.intlSupportedLocalesOf)

	lookup := func(call jswani.FunctionCall, method string) *intlPluralRules {
		p := reg.plural[s.intlThis(call, "PluralRules.prototype."+method)]
		if p == nil {
			panic(vm.NewTypeError("Method Intl.PluralRules.prototype." + method + " called on incompatible receiver"))
		}
		return p
	}
	_ = proto.Set("select", func(call jswani.FunctionCall) jswani.Value {
		p := lookup(call, "select")
		return vm.ToValue(p.selectPlural(call.Argument(0).ToFloat()))
	})
	_ = proto.Set("resolvedOptions", func(call jswani.FunctionCall) jswani.Value {
		p := lookup(call, "resolvedOptions")
		o := vm.NewObject()
		_ = o.Set("locale", p.loc.tag)
		_ = o.Set("type", p.typ)
		_ = o.Set("minimumIntegerDigits", p.minInt)
		_ = o.Set("minimumFractionDigits", p.minFrac)
		_ = o.Set("maximumFractionDigits", p.maxFrac)
		if p.minSig >= 0 {
			_ = o.Set("minimumSignificantDigits", p.minSig)
			_ = o.Set("maximumSignificantDigits", p.maxSig)
		}
		_ = o.Set("pluralCategories", vm.ToValue(p.categories()))
		return o.Val()
	})
	_ = intl.Set("PluralRules", ctor)
}
