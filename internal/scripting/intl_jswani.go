//go:build asagao_js

package scripting

import (
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/kujirahand/jswani-go/jswani"
	"golang.org/x/text/language"
)

// Intl subset (Issue #590): NumberFormat, DateTimeFormat, RelativeTimeFormat,
// PluralRules, ListFormat, DisplayNames, and Collator for the en and ja
// locales. This file holds the locale machinery and the shared helpers.

// intlLocale is a resolved locale for the en/ja subset.
type intlLocale struct {
	tag  string // canonical tag kept for resolvedOptions, e.g. "en", "en-GB", "ja-JP"
	lang string // data selector: "en" or "ja"
}

// intlPart is one piece of a formatted value (ECMA-402 *ToParts).
type intlPart struct {
	Type  string
	Value string
	Unit  string // only used by RelativeTimeFormat parts; "" otherwise
}

// intlRegistry holds per-instance state of every Intl constructor. The
// closures created in installIntl share one registry.
type intlRegistry struct {
	numFmt   map[*jswani.Object]*intlNumberFormat
	dateFmt  map[*jswani.Object]*intlDateTimeFormat
	relFmt   map[*jswani.Object]*intlRelativeTimeFormat
	plural   map[*jswani.Object]*intlPluralRules
	listFmt  map[*jswani.Object]*intlListFormat
	dispName map[*jswani.Object]*intlDisplayNames
	collator map[*jswani.Object]*intlCollator
	defLoc   intlLocale
	defTZ    string
}

var intlSupportedLangs = map[string]bool{"en": true, "ja": true}

// validIntlTagStructure reports whether tag has the BCP 47 shape accepted by
// ECMA-402: hyphen-separated alphanumeric subtags of 1-8 characters, the first
// being 2-8 letters. language.Parse is more lenient (it accepts '_'), so the
// structure is checked first.
func validIntlTagStructure(tag string) bool {
	if tag == "" {
		return false
	}
	for i, sub := range strings.Split(tag, "-") {
		if len(sub) < 1 || len(sub) > 8 {
			return false
		}
		for _, c := range sub {
			isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
			isDigit := c >= '0' && c <= '9'
			if !isLetter && !(isDigit && i > 0) {
				return false
			}
		}
		if i == 0 && len(sub) < 2 {
			return false
		}
	}
	return true
}

// canonicalIntlTag canonicalizes a BCP 47 language tag.
func canonicalIntlTag(tag string) (string, bool) {
	if !validIntlTagStructure(tag) {
		return "", false
	}
	t, err := language.Parse(tag)
	if err != nil {
		return "", false
	}
	return t.String(), true
}

// intlLangOf returns the lowercased first subtag of a canonical tag.
func intlLangOf(tag string) string {
	if i := strings.IndexByte(tag, '-'); i >= 0 {
		tag = tag[:i]
	}
	return strings.ToLower(tag)
}

// canonicalIntlList is a subset of ECMA-402 CanonicalizeLocaleList.
func (s *jswaniSession) canonicalIntlList(v jswani.Value) []string {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil
	}
	canon := func(str string) string {
		tag, ok := canonicalIntlTag(str)
		if !ok {
			panic(s.newRangeError("Incorrect locale information provided"))
		}
		return tag
	}
	if _, ok := v.Export().(string); ok {
		return []string{canon(v.String())}
	}
	obj, ok := v.AsObject()
	if !ok {
		return nil
	}
	n := 0
	if lv := obj.Get("length"); !lv.IsZero() && !jswani.IsUndefined(lv) {
		n = int(lv.ToInteger())
	}
	var out []string
	for i := 0; i < n; i++ {
		e := obj.Get(strconv.Itoa(i))
		if e.IsZero() || jswani.IsUndefined(e) || jswani.IsNull(e) {
			continue
		}
		tag := canon(e.String())
		dup := false
		for _, t := range out {
			if t == tag {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, tag)
		}
	}
	return out
}

// intlDefaultLocale derives the default locale from the session languages.
func (s *jswaniSession) intlDefaultLocale() intlLocale {
	langs := s.languages()
	if len(langs) > 0 {
		if tag, ok := canonicalIntlTag(langs[0]); ok {
			if lang := intlLangOf(tag); intlSupportedLangs[lang] {
				return intlLocale{tag: tag, lang: lang}
			}
		}
	}
	return intlLocale{tag: "en-US", lang: "en"}
}

// resolveIntlLocale picks the first supported locale of the requested list,
// falling back to the default locale.
func (s *jswaniSession) resolveIntlLocale(v jswani.Value) intlLocale {
	for _, tag := range s.canonicalIntlList(v) {
		if lang := intlLangOf(tag); intlSupportedLangs[lang] {
			return intlLocale{tag: tag, lang: lang}
		}
	}
	return s.intlDefaultLocale()
}

// intlSupportedLocalesOf implements supportedLocalesOf for every constructor.
func (s *jswaniSession) intlSupportedLocalesOf(call jswani.FunctionCall) jswani.Value {
	if opts, ok := call.Argument(1).AsObject(); ok && opts != nil {
		if m := opts.Get("localeMatcher"); !m.IsZero() && !jswani.IsUndefined(m) {
			if str := m.String(); str != "lookup" && str != "best fit" {
				panic(s.newRangeError("Invalid localeMatcher"))
			}
		}
	}
	out := []interface{}{}
	for _, tag := range s.canonicalIntlList(call.Argument(0)) {
		if intlSupportedLangs[intlLangOf(tag)] {
			out = append(out, tag)
		}
	}
	return s.vm.ToValue(out)
}

// intlDefaultTimeZone returns the IANA name of the host time zone.
func intlDefaultTimeZone() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(target, "zoneinfo/"); i >= 0 {
			name := target[i+len("zoneinfo/"):]
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	if name := time.Local.String(); name != "Local" {
		if _, err := time.LoadLocation(name); err == nil {
			return name
		}
	}
	return "UTC"
}

// resolveIntlTimeZone resolves a timeZone option, using def when undefined.
func resolveIntlTimeZone(s *jswaniSession, v jswani.Value, def string) (string, *time.Location) {
	if v.IsZero() || jswani.IsUndefined(v) {
		loc, err := time.LoadLocation(def)
		if err != nil {
			return "UTC", time.UTC
		}
		return def, loc
	}
	name := v.String()
	if strings.EqualFold(name, "UTC") {
		return "UTC", time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(s.newRangeError("Invalid time zone specified: " + name))
	}
	return name, loc
}

// intlConstructor builds the prototype and constructor function for an Intl
// class. makeInstance creates the instance object, so the constructor works
// both with and without new, as ECMA-402 requires.
func (s *jswaniSession) intlConstructor(name string, makeInstance func(call jswani.FunctionCall) *jswani.Object) (ctor, proto *jswani.Object) {
	vm := s.vm
	proto = vm.NewObject()
	proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("Intl."+name),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// A ConstructorCall-typed function is the only Go shape Jswani
	// treats as a constructor; it also stays callable without new
	// (Jswani routes plain calls through the same construct path),
	// which is exactly the ECMA-402 constructor behavior.
	ctor = mustObject(vm.ToValue(func(ccall jswani.ConstructorCall) *jswani.Object {
		return makeInstance(jswani.FunctionCall{This: ccall.This.Val(), Arguments: ccall.Arguments})
	}))
	_ = ctor.Set("prototype", proto)
	_ = proto.Set("constructor", ctor)
	return ctor, proto
}

// intlThis returns call.This as an object or panics with a TypeError.
func (s *jswaniSession) intlThis(call jswani.FunctionCall, method string) *jswani.Object {
	if o, ok := call.This.AsObject(); ok && o != nil {
		return o
	}
	panic(s.vm.NewTypeError("Method Intl." + method + " called on incompatible receiver"))
}

// defineIntlBoundMethod installs an accessor property whose getter returns
// the per-instance bound function stored in the state.
func (s *jswaniSession) defineIntlBoundMethod(proto *jswani.Object, name string, getBound func(this *jswani.Object) jswani.Value) {
	_ = proto.DefineAccessorProperty(name,
		s.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			return getBound(s.intlThis(call, name))
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}

// intlPartsValue converts parts to a JS array of {type, value[, unit]}.
func (s *jswaniSession) intlPartsValue(parts []intlPart, withUnit bool) jswani.Value {
	arr := make([]interface{}, 0, len(parts))
	for _, p := range parts {
		o := s.vm.NewObject()
		_ = o.Set("type", p.Type)
		_ = o.Set("value", p.Value)
		if withUnit && p.Unit != "" {
			_ = o.Set("unit", p.Unit)
		}
		arr = append(arr, o)
	}
	return s.vm.ToValue(arr)
}

// intlOptionsObject returns the options argument as an object, or nil when
// it is undefined or null. Primitives are boxed with ToObject.
func (s *jswaniSession) intlOptionsObject(v jswani.Value) *jswani.Object {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil
	}
	if o, ok := v.AsObject(); ok {
		return o
	}
	return v.ToObject(s.vm)
}

// intlStringOption reads an enumerated string option. It returns def when the
// option is absent and panics with a RangeError when the value is not allowed.
func (s *jswaniSession) intlStringOption(obj *jswani.Object, name, def string, allowed ...string) string {
	if obj == nil {
		return def
	}
	v := obj.Get(name)
	if v.IsZero() || jswani.IsUndefined(v) {
		return def
	}
	str := v.String()
	if len(allowed) > 0 {
		found := false
		for _, a := range allowed {
			if a == str {
				found = true
				break
			}
		}
		if !found {
			panic(s.newRangeError("Value " + str + " out of range for options property " + name))
		}
	}
	return str
}

// intlBoolOption reads a boolean option, returning def when absent.
func (s *jswaniSession) intlBoolOption(obj *jswani.Object, name string, def bool) bool {
	if obj == nil {
		return def
	}
	v := obj.Get(name)
	if v.IsZero() || jswani.IsUndefined(v) {
		return def
	}
	return v.ToBoolean()
}

// installIntl defines the global Intl object.
func (s *jswaniSession) installIntl() {
	reg := &intlRegistry{
		numFmt:   map[*jswani.Object]*intlNumberFormat{},
		dateFmt:  map[*jswani.Object]*intlDateTimeFormat{},
		relFmt:   map[*jswani.Object]*intlRelativeTimeFormat{},
		plural:   map[*jswani.Object]*intlPluralRules{},
		listFmt:  map[*jswani.Object]*intlListFormat{},
		dispName: map[*jswani.Object]*intlDisplayNames{},
		collator: map[*jswani.Object]*intlCollator{},
		defLoc:   s.intlDefaultLocale(),
		defTZ:    intlDefaultTimeZone(),
	}
	intl := s.vm.NewObject()
	intl.DefineDataPropertySymbol(jswani.SymToStringTag, s.vm.ToValue("Intl"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = intl.Set("getCanonicalLocales", func(call jswani.FunctionCall) jswani.Value {
		out := []interface{}{}
		for _, tag := range s.canonicalIntlList(call.Argument(0)) {
			out = append(out, tag)
		}
		return s.vm.ToValue(out)
	})
	s.installIntlNumberFormat(intl, reg)
	s.installIntlPluralRules(intl, reg)
	s.installIntlDateTimeFormat(intl, reg)
	s.installIntlRelativeTimeFormat(intl, reg)
	s.installIntlListFormat(intl, reg)
	s.installIntlDisplayNames(intl, reg)
	s.installIntlCollator(intl, reg)
	_ = s.vm.Set("Intl", intl)
}
