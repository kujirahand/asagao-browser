//go:build asagao_js

package scripting

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/kujirahand/jswani-go/jswani"
	"golang.org/x/text/unicode/norm"
)

// Intl.RelativeTimeFormat, ListFormat, DisplayNames and Collator for the
// en/ja subset (Issue #590, ECMA-402 sections 17, 13, 12 and 10).

// intlNewInstance creates an instance object with the given prototype.
func (s *jswaniSession) intlNewInstance(proto *jswani.Object) *jswani.Object {
	obj := s.vm.NewObject()
	_ = obj.SetPrototype(proto)
	return obj
}

// ---------------------------------------------------------------------------
// Intl.RelativeTimeFormat
// ---------------------------------------------------------------------------

type intlRelativeTimeFormat struct {
	loc            intlLocale
	style          string // long | short | narrow
	numeric        string // always | auto
	minFrac        int
	maxFrac        int
	minSig, maxSig int // -1 unset
	bound          jswani.Value
}

var intlRelUnits = map[string]bool{
	"second": true, "minute": true, "hour": true, "day": true,
	"week": true, "month": true, "quarter": true, "year": true,
}

// intlRelAuto holds the numeric:"auto" phrases, keyed by lang, unit and value.
var intlRelAuto = map[string]map[string]map[int]string{
	"en": {
		"second":  {0: "now"},
		"day":     {-1: "yesterday", 0: "today", 1: "tomorrow"},
		"week":    {-1: "last week", 0: "this week", 1: "next week"},
		"month":   {-1: "last month", 0: "this month", 1: "next month"},
		"quarter": {-1: "last quarter", 0: "this quarter", 1: "next quarter"},
		"year":    {-1: "last year", 0: "this year", 1: "next year"},
	},
	"ja": {
		"second":  {0: "今"},
		"day":     {-2: "一昨日", -1: "昨日", 0: "今日", 1: "明日", 2: "明後日"},
		"week":    {-1: "先週", 0: "今週", 1: "来週"},
		"month":   {-1: "先月", 0: "今月", 1: "来月"},
		"quarter": {-1: "前四半期", 0: "今四半期", 1: "翌四半期"},
		"year":    {-1: "昨年", 0: "今年", 1: "来年"},
	},
}

// intlRelEnUnits holds the English unit words, [singular, plural].
var intlRelEnUnits = map[string]map[string][2]string{
	"long": {
		"second": {"second", "seconds"}, "minute": {"minute", "minutes"},
		"hour": {"hour", "hours"}, "day": {"day", "days"},
		"week": {"week", "weeks"}, "month": {"month", "months"},
		"quarter": {"quarter", "quarters"}, "year": {"year", "years"},
	},
	"short": {
		"second": {"sec.", "sec."}, "minute": {"min.", "min."},
		"hour": {"hr.", "hr."}, "day": {"day", "days"},
		"week": {"wk.", "wk."}, "month": {"mo.", "mo."},
		"quarter": {"qtr.", "qtrs."}, "year": {"yr.", "yr."},
	},
	"narrow": {
		"second": {"s", "s"}, "minute": {"m", "m"}, "hour": {"h", "h"},
		"day": {"d", "d"}, "week": {"w", "w"}, "month": {"mo", "mo"},
		"quarter": {"q", "q"}, "year": {"y", "y"},
	},
}

var intlRelJaUnits = map[string]string{
	"second": "秒", "minute": "分", "hour": "時間", "day": "日",
	"week": "週間", "month": "か月", "quarter": "四半期", "year": "年",
}

// parts implements PartitionRelativeTimePattern for a validated value/unit.
func (f *intlRelativeTimeFormat) parts(value float64, unit string) []intlPart {
	past := value < 0 || (value == 0 && math.Signbit(value))
	if f.numeric == "auto" && value == math.Trunc(value) && math.Abs(value) < 100 {
		if txt, ok := intlRelAuto[f.loc.lang][unit][int(value)]; ok {
			return []intlPart{{Type: "literal", Value: txt}}
		}
	}
	dec := intlDecimalFromFloat(math.Abs(value))
	o := intlNumOptions{MinInt: 1, MinFrac: f.minFrac, MaxFrac: f.maxFrac, MinSig: f.minSig, MaxSig: f.maxSig}
	intStr, fracStr := dec.renderStrings(o)
	numParts := dec.render(o)
	for i := range numParts {
		numParts[i].Unit = unit
	}
	one := intStr == "1" && fracStr == ""

	var tpl string
	if f.loc.lang == "ja" {
		sp := " "
		if f.style == "narrow" {
			sp = ""
		}
		u := intlRelJaUnits[unit]
		if past {
			tpl = "{n}" + sp + u + "前"
		} else {
			tpl = "{n}" + sp + u + "後"
		}
	} else {
		names := intlRelEnUnits[f.style][unit]
		u := names[1]
		if one {
			u = names[0]
		}
		switch {
		case f.style == "narrow" && past:
			tpl = "{n}" + u + " ago"
		case f.style == "narrow":
			tpl = "in {n}" + u
		case past:
			tpl = "{n} " + u + " ago"
		default:
			tpl = "in {n} " + u
		}
	}
	before, after, _ := strings.Cut(tpl, "{n}")
	var out []intlPart
	if before != "" {
		out = append(out, intlPart{Type: "literal", Value: before})
	}
	out = append(out, numParts...)
	if after != "" {
		out = append(out, intlPart{Type: "literal", Value: after})
	}
	return out
}

// intlRelParts validates the arguments (ToNumber / unit normalization) and builds
// the parts. Invalid input throws as in ECMA-402 PartitionRelativeTimePattern.
func (s *jswaniSession) intlRelParts(f *intlRelativeTimeFormat, v, u jswani.Value) []intlPart {
	if u.IsZero() || jswani.IsUndefined(u) {
		panic(s.vm.NewTypeError("Invalid unit argument for format() 'undefined'"))
	}
	unitStr := u.String()
	unit := unitStr
	if strings.HasSuffix(unit, "s") && intlRelUnits[unit[:len(unit)-1]] {
		unit = unit[:len(unit)-1]
	}
	val := 0.0
	if !v.IsZero() {
		val = v.ToFloat()
	}
	if !intlRelUnits[unit] {
		panic(s.newRangeError("Invalid unit argument for format() '" + unitStr + "'"))
	}
	if math.IsNaN(val) || math.IsInf(val, 0) {
		panic(s.newRangeError("Value need to be finite number for Intl.RelativeTimeFormat.prototype.format()"))
	}
	return f.parts(val, unit)
}

func (s *jswaniSession) installIntlRelativeTimeFormat(intlObj *jswani.Object, reg *intlRegistry) {
	vm := s.vm
	var proto *jswani.Object
	makeInstance := func(call jswani.FunctionCall) *jswani.Object {
		loc := s.resolveIntlLocale(call.Argument(0))
		opts := s.intlOptionsObject(call.Argument(1))
		f := &intlRelativeTimeFormat{loc: loc}
		f.style = s.intlStringOption(opts, "style", "long", "long", "short", "narrow")
		f.numeric = s.intlStringOption(opts, "numeric", "always", "always", "auto")
		d := s.intlReadDigitOptions(opts, 0, 3)
		f.minFrac, f.maxFrac, f.minSig, f.maxSig = d.minFrac, d.maxFrac, d.minSig, d.maxSig
		obj := s.intlNewInstance(proto)
		reg.relFmt[obj] = f
		return obj
	}
	ctor, p := s.intlConstructor("RelativeTimeFormat", makeInstance)
	proto = p
	state := func(call jswani.FunctionCall, name string) *intlRelativeTimeFormat {
		if f := reg.relFmt[s.intlThis(call, name)]; f != nil {
			return f
		}
		panic(vm.NewTypeError("Method Intl.RelativeTimeFormat.prototype." + name + " called on incompatible receiver"))
	}
	s.defineIntlBoundMethod(proto, "format", func(this *jswani.Object) jswani.Value {
		f := reg.relFmt[this]
		if f == nil {
			panic(vm.NewTypeError("Method get Intl.RelativeTimeFormat.prototype.format called on incompatible receiver"))
		}
		if f.bound.IsZero() {
			f.bound = vm.ToValue(func(c jswani.FunctionCall) jswani.Value {
				return vm.ToValue(intlJoinParts(s.intlRelParts(f, c.Argument(0), c.Argument(1))))
			})
		}
		return f.bound
	})
	_ = proto.Set("formatToParts", func(call jswani.FunctionCall) jswani.Value {
		f := state(call, "formatToParts")
		return s.intlPartsValue(s.intlRelParts(f, call.Argument(0), call.Argument(1)), true)
	})
	_ = proto.Set("resolvedOptions", func(call jswani.FunctionCall) jswani.Value {
		f := state(call, "resolvedOptions")
		o := vm.NewObject()
		_ = o.Set("locale", f.loc.tag)
		_ = o.Set("style", f.style)
		_ = o.Set("numeric", f.numeric)
		_ = o.Set("numberingSystem", "latn")
		return o.Val()
	})
	_ = ctor.Set("supportedLocalesOf", s.intlSupportedLocalesOf)
	_ = intlObj.Set("RelativeTimeFormat", ctor)
}

// ---------------------------------------------------------------------------
// Intl.ListFormat
// ---------------------------------------------------------------------------

type intlListFormat struct {
	loc   intlLocale
	typ   string // conjunction | disjunction | unit
	style string // long | short | narrow
	bound jswani.Value
}

// intlListPattern holds the join templates ({0} = left, {1} = right).
type intlListPattern struct{ two, start, middle, end string }

func intlListPatterns(lang, typ, style string) intlListPattern {
	all := func(t string) intlListPattern { return intlListPattern{t, t, t, t} }
	if lang == "ja" {
		switch typ {
		case "disjunction":
			return intlListPattern{"{0}または{1}", "{0}、{1}", "{0}、{1}", "{0}、または{1}"}
		case "unit":
			return all("{0} {1}")
		}
		return all("{0}、{1}")
	}
	switch typ {
	case "disjunction":
		return intlListPattern{"{0} or {1}", "{0}, {1}", "{0}, {1}", "{0}, or {1}"}
	case "unit":
		if style == "narrow" {
			return all("{0} {1}")
		}
		return all("{0}, {1}")
	}
	switch style {
	case "short":
		return intlListPattern{"{0} & {1}", "{0}, {1}", "{0}, {1}", "{0}, & {1}"}
	case "narrow":
		return all("{0}, {1}")
	}
	return intlListPattern{"{0} and {1}", "{0}, {1}", "{0}, {1}", "{0}, and {1}"}
}

// intlApplyListPattern substitutes left and right into tpl, emitting literal
// parts for the template text between the placeholders.
func intlApplyListPattern(tpl string, left, right []intlPart) []intlPart {
	var out []intlPart
	lit := func(t string) {
		if t != "" {
			out = append(out, intlPart{Type: "literal", Value: t})
		}
	}
	for tpl != "" {
		i0, i1 := strings.Index(tpl, "{0}"), strings.Index(tpl, "{1}")
		switch {
		case i0 >= 0 && (i1 < 0 || i0 < i1):
			lit(tpl[:i0])
			out = append(out, left...)
			tpl = tpl[i0+3:]
		case i1 >= 0:
			lit(tpl[:i1])
			out = append(out, right...)
			tpl = tpl[i1+3:]
		default:
			lit(tpl)
			tpl = ""
		}
	}
	return out
}

func (f *intlListFormat) parts(items []string) []intlPart {
	elem := func(i int) []intlPart { return []intlPart{{Type: "element", Value: items[i]}} }
	n := len(items)
	if n == 0 {
		return nil
	}
	if n == 1 {
		return elem(0)
	}
	pat := intlListPatterns(f.loc.lang, f.typ, f.style)
	if n == 2 {
		return intlApplyListPattern(pat.two, elem(0), elem(1))
	}
	res := intlApplyListPattern(pat.start, elem(0), elem(1))
	for i := 2; i < n-1; i++ {
		res = intlApplyListPattern(pat.middle, res, elem(i))
	}
	return intlApplyListPattern(pat.end, res, elem(n-1))
}

// intlStringList implements StringListFromIterable for array-likes.
func (s *jswaniSession) intlStringList(v jswani.Value) []string {
	if v.IsZero() || jswani.IsUndefined(v) {
		return nil
	}
	obj, ok := v.AsObject()
	if !ok || jswani.IsNull(v) {
		panic(s.vm.NewTypeError("Iterable yielded " + v.String() + " which is not a string"))
	}
	n := 0
	if lv := obj.Get("length"); !lv.IsZero() && !jswani.IsUndefined(lv) {
		n = int(lv.ToInteger())
	}
	items := make([]string, 0, n)
	for i := 0; i < n; i++ {
		e := obj.Get(strconv.Itoa(i))
		if e.IsZero() || jswani.IsUndefined(e) || jswani.IsNull(e) {
			panic(s.vm.NewTypeError("Iterable yielded undefined which is not a string"))
		}
		items = append(items, e.String())
	}
	return items
}

func (s *jswaniSession) installIntlListFormat(intlObj *jswani.Object, reg *intlRegistry) {
	vm := s.vm
	var proto *jswani.Object
	makeInstance := func(call jswani.FunctionCall) *jswani.Object {
		loc := s.resolveIntlLocale(call.Argument(0))
		opts := s.intlOptionsObject(call.Argument(1))
		f := &intlListFormat{loc: loc}
		f.typ = s.intlStringOption(opts, "type", "conjunction", "conjunction", "disjunction", "unit")
		f.style = s.intlStringOption(opts, "style", "long", "long", "short", "narrow")
		obj := s.intlNewInstance(proto)
		reg.listFmt[obj] = f
		return obj
	}
	ctor, p := s.intlConstructor("ListFormat", makeInstance)
	proto = p
	state := func(call jswani.FunctionCall, name string) *intlListFormat {
		if f := reg.listFmt[s.intlThis(call, name)]; f != nil {
			return f
		}
		panic(vm.NewTypeError("Method Intl.ListFormat.prototype." + name + " called on incompatible receiver"))
	}
	s.defineIntlBoundMethod(proto, "format", func(this *jswani.Object) jswani.Value {
		f := reg.listFmt[this]
		if f == nil {
			panic(vm.NewTypeError("Method get Intl.ListFormat.prototype.format called on incompatible receiver"))
		}
		if f.bound.IsZero() {
			f.bound = vm.ToValue(func(c jswani.FunctionCall) jswani.Value {
				return vm.ToValue(intlJoinParts(f.parts(s.intlStringList(c.Argument(0)))))
			})
		}
		return f.bound
	})
	_ = proto.Set("formatToParts", func(call jswani.FunctionCall) jswani.Value {
		f := state(call, "formatToParts")
		return s.intlPartsValue(f.parts(s.intlStringList(call.Argument(0))), false)
	})
	_ = proto.Set("resolvedOptions", func(call jswani.FunctionCall) jswani.Value {
		f := state(call, "resolvedOptions")
		o := vm.NewObject()
		_ = o.Set("locale", f.loc.tag)
		_ = o.Set("type", f.typ)
		_ = o.Set("style", f.style)
		return o.Val()
	})
	_ = ctor.Set("supportedLocalesOf", s.intlSupportedLocalesOf)
	_ = intlObj.Set("ListFormat", ctor)
}

// ---------------------------------------------------------------------------
// Intl.DisplayNames
// ---------------------------------------------------------------------------

type intlDisplayNames struct {
	loc             intlLocale
	typ             string
	style           string
	fallback        string // code | none
	languageDisplay string // standard | dialect
}

// intlLanguageNames maps language subtags to [en, ja] display names.
var intlLanguageNames = map[string][2]string{
	"en": {"English", "英語"}, "ja": {"Japanese", "日本語"},
	"zh": {"Chinese", "中国語"}, "ko": {"Korean", "韓国語"},
	"fr": {"French", "フランス語"}, "de": {"German", "ドイツ語"},
	"es": {"Spanish", "スペイン語"}, "it": {"Italian", "イタリア語"},
	"pt": {"Portuguese", "ポルトガル語"}, "ru": {"Russian", "ロシア語"},
	"ar": {"Arabic", "アラビア語"}, "hi": {"Hindi", "ヒンディー語"},
	"nl": {"Dutch", "オランダ語"}, "sv": {"Swedish", "スウェーデン語"},
	"pl": {"Polish", "ポーランド語"}, "tr": {"Turkish", "トルコ語"},
	"vi": {"Vietnamese", "ベトナム語"}, "th": {"Thai", "タイ語"},
	"id": {"Indonesian", "インドネシア語"}, "ms": {"Malay", "マレー語"},
	"uk": {"Ukrainian", "ウクライナ語"}, "el": {"Greek", "ギリシャ語"},
	"he": {"Hebrew", "ヘブライ語"}, "fa": {"Persian", "ペルシャ語"},
	"ur": {"Urdu", "ウルドゥー語"}, "bn": {"Bengali", "ベンガル語"},
	"sw": {"Swahili", "スワヒリ語"}, "fil": {"Filipino", "フィリピン語"},
	"und": {"Unknown language", "不明な言語"},
}

func intlAllLetters(str string, n int) bool {
	if len(str) != n {
		return false
	}
	for _, c := range str {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

func intlAllDigits(str string, n int) bool {
	if len(str) != n {
		return false
	}
	for _, c := range str {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// intlTitleWords upper-cases the first letter of each space-separated word
// (English currency names are title-cased by DisplayNames).
func intlTitleWords(str string) string {
	words := strings.Split(str, " ")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// of implements Intl.DisplayNames.prototype.of; ok is false for "undefined".
func (s *jswaniSession) intlDisplayOf(f *intlDisplayNames, str string) (string, bool) {
	idx := 0
	if f.loc.lang == "ja" {
		idx = 1
	}
	code := str
	name := ""
	found := false
	switch f.typ {
	case "region":
		if !intlAllLetters(str, 2) && !intlAllDigits(str, 3) {
			panic(s.newRangeError("Invalid region code: " + str))
		}
		code = strings.ToUpper(str)
		if code == "ZZ" {
			name, found = [2]string{"Unknown Region", "不明な地域"}[idx], true
		} else if n, ok := intlRegionNames[code]; ok {
			name, found = n[idx], true
		}
	case "language":
		if !validIntlTagStructure(str) {
			panic(s.newRangeError("Invalid language code: " + str))
		}
		code = str
		// Region and script subtags are ignored at this stage.
		if n, ok := intlLanguageNames[intlLangOf(str)]; ok {
			name, found = n[idx], true
		}
	case "currency":
		if !intlAllLetters(str, 3) {
			panic(s.newRangeError("Invalid currency code: " + str))
		}
		code = strings.ToUpper(str)
		if c, ok := intlCurrencies[code]; ok {
			if idx == 1 {
				name = c.nameJa
			} else {
				name = intlTitleWords(c.nameEn)
			}
			found = true
		}
	case "script":
		if !intlAllLetters(str, 4) {
			panic(s.newRangeError("Invalid script code: " + str))
		}
		code = strings.ToUpper(str[:1]) + strings.ToLower(str[1:])
	}
	if found {
		return name, true
	}
	if f.fallback == "code" {
		return code, true
	}
	return "", false
}

func (s *jswaniSession) installIntlDisplayNames(intlObj *jswani.Object, reg *intlRegistry) {
	vm := s.vm
	var proto *jswani.Object
	makeInstance := func(call jswani.FunctionCall) *jswani.Object {
		loc := s.resolveIntlLocale(call.Argument(0))
		opts := s.intlOptionsObject(call.Argument(1))
		f := &intlDisplayNames{loc: loc}
		f.style = s.intlStringOption(opts, "style", "long", "long", "short", "narrow")
		f.typ = s.intlStringOption(opts, "type", "",
			"language", "region", "script", "currency", "calendar", "dateTimeField")
		if f.typ == "" {
			panic(vm.NewTypeError("Intl.DisplayNames constructor: property type is required"))
		}
		f.fallback = s.intlStringOption(opts, "fallback", "code", "code", "none")
		f.languageDisplay = s.intlStringOption(opts, "languageDisplay", "standard", "standard", "dialect")
		obj := s.intlNewInstance(proto)
		reg.dispName[obj] = f
		return obj
	}
	ctor, p := s.intlConstructor("DisplayNames", makeInstance)
	proto = p
	state := func(call jswani.FunctionCall, name string) *intlDisplayNames {
		if f := reg.dispName[s.intlThis(call, name)]; f != nil {
			return f
		}
		panic(vm.NewTypeError("Method Intl.DisplayNames.prototype." + name + " called on incompatible receiver"))
	}
	_ = proto.Set("of", func(call jswani.FunctionCall) jswani.Value {
		f := state(call, "of")
		arg := call.Argument(0)
		if arg.IsZero() || jswani.IsUndefined(arg) {
			panic(vm.NewTypeError("Intl.DisplayNames.prototype.of requires a code"))
		}
		name, ok := s.intlDisplayOf(f, arg.String())
		if !ok {
			return jswani.Undefined()
		}
		return vm.ToValue(name)
	})
	_ = proto.Set("resolvedOptions", func(call jswani.FunctionCall) jswani.Value {
		f := state(call, "resolvedOptions")
		o := vm.NewObject()
		_ = o.Set("locale", f.loc.tag)
		_ = o.Set("style", f.style)
		_ = o.Set("type", f.typ)
		_ = o.Set("fallback", f.fallback)
		if f.typ == "language" {
			_ = o.Set("languageDisplay", f.languageDisplay)
		}
		return o.Val()
	})
	_ = ctor.Set("supportedLocalesOf", s.intlSupportedLocalesOf)
	_ = intlObj.Set("DisplayNames", ctor)
}

// ---------------------------------------------------------------------------
// Intl.Collator
// ---------------------------------------------------------------------------

type intlCollator struct {
	loc               intlLocale
	usage             string // sort | search
	sensitivity       string // base | accent | case | variant
	ignorePunctuation bool
	numeric           bool
	caseFirst         string // upper | lower | false
	bound             jswani.Value
}

// primary builds the comparison key of str: NFD, lowercased, with combining
// marks removed when accents are insignificant (base, case) and punctuation
// removed when ignorePunctuation is set.
func (c *intlCollator) primary(str string) []rune {
	out := make([]rune, 0, len(str))
	stripMarks := c.sensitivity == "base" || c.sensitivity == "case"
	for _, r := range norm.NFD.String(strings.ToLower(str)) {
		if stripMarks && unicode.Is(unicode.Mn, r) {
			continue
		}
		if c.ignorePunctuation && unicode.IsPunct(r) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func intlIsDigit(r rune) bool { return r >= '0' && r <= '9' }

// comparePrimary compares two keys in code point order. With numeric set,
// ASCII digit runs are compared by integer value.
func (c *intlCollator) comparePrimary(a, b []rune) int {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if c.numeric && intlIsDigit(a[i]) && intlIsDigit(b[j]) {
			si := i
			for i < len(a) && intlIsDigit(a[i]) {
				i++
			}
			sj := j
			for j < len(b) && intlIsDigit(b[j]) {
				j++
			}
			da := strings.TrimLeft(string(a[si:i]), "0")
			db := strings.TrimLeft(string(b[sj:j]), "0")
			if len(da) != len(db) {
				if len(da) < len(db) {
					return -1
				}
				return 1
			}
			if da != db {
				if da < db {
					return -1
				}
				return 1
			}
			continue
		}
		if a[i] != b[j] {
			if a[i] < b[j] {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	switch {
	case i < len(a):
		return 1
	case j < len(b):
		return -1
	}
	return 0
}

// compare is an approximation of the UCA tertiary comparison: a primary key
// comparison (case folded, accents/punctuation per options), then a case
// tiebreak at the first differing letter (lowercase first unless caseFirst is
// "upper") for sensitivity case/variant, and for variant a final code point
// comparison so that distinct strings never compare equal.
func (c *intlCollator) compare(x, y string) int {
	if r := c.comparePrimary(c.primary(x), c.primary(y)); r != 0 {
		return r
	}
	if c.sensitivity != "case" && c.sensitivity != "variant" {
		return 0
	}
	ra, rb := []rune(norm.NFD.String(x)), []rune(norm.NFD.String(y))
	for i := 0; i < len(ra) && i < len(rb); i++ {
		p, q := ra[i], rb[i]
		if p == q || unicode.ToLower(p) != unicode.ToLower(q) {
			continue
		}
		pUpper := unicode.IsUpper(p) && unicode.IsLower(q)
		qUpper := unicode.IsUpper(q) && unicode.IsLower(p)
		if !pUpper && !qUpper {
			continue
		}
		if (c.caseFirst == "upper") == pUpper {
			return -1
		}
		return 1
	}
	if c.sensitivity == "variant" {
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	}
	return 0
}

func (s *jswaniSession) installIntlCollator(intlObj *jswani.Object, reg *intlRegistry) {
	vm := s.vm
	var proto *jswani.Object
	makeInstance := func(call jswani.FunctionCall) *jswani.Object {
		loc := s.resolveIntlLocale(call.Argument(0))
		opts := s.intlOptionsObject(call.Argument(1))
		c := &intlCollator{loc: loc}
		c.usage = s.intlStringOption(opts, "usage", "sort", "sort", "search")
		c.sensitivity = s.intlStringOption(opts, "sensitivity", "variant", "base", "accent", "case", "variant")
		c.ignorePunctuation = s.intlBoolOption(opts, "ignorePunctuation", false)
		c.numeric = s.intlBoolOption(opts, "numeric", false)
		c.caseFirst = s.intlStringOption(opts, "caseFirst", "false", "upper", "lower", "false")
		obj := s.intlNewInstance(proto)
		reg.collator[obj] = c
		return obj
	}
	ctor, p := s.intlConstructor("Collator", makeInstance)
	proto = p
	s.defineIntlBoundMethod(proto, "compare", func(this *jswani.Object) jswani.Value {
		c := reg.collator[this]
		if c == nil {
			panic(vm.NewTypeError("Method get Intl.Collator.prototype.compare called on incompatible receiver"))
		}
		if c.bound.IsZero() {
			c.bound = vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				if len(call.Arguments) < 2 {
					panic(vm.NewTypeError("Intl.Collator.prototype.compare requires two arguments"))
				}
				return vm.ToValue(c.compare(call.Argument(0).String(), call.Argument(1).String()))
			})
		}
		return c.bound
	})
	_ = proto.Set("resolvedOptions", func(call jswani.FunctionCall) jswani.Value {
		c := reg.collator[s.intlThis(call, "resolvedOptions")]
		if c == nil {
			panic(vm.NewTypeError("Method Intl.Collator.prototype.resolvedOptions called on incompatible receiver"))
		}
		o := vm.NewObject()
		_ = o.Set("locale", c.loc.tag)
		_ = o.Set("usage", c.usage)
		_ = o.Set("sensitivity", c.sensitivity)
		_ = o.Set("ignorePunctuation", c.ignorePunctuation)
		_ = o.Set("collation", "default")
		_ = o.Set("numeric", c.numeric)
		_ = o.Set("caseFirst", c.caseFirst)
		return o.Val()
	})
	_ = ctor.Set("supportedLocalesOf", s.intlSupportedLocalesOf)
	_ = intlObj.Set("Collator", ctor)
}
