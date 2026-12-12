//go:build asagao_js

package scripting

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

// Intl.DateTimeFormat for the en and ja locales (Issue #590, ECMA-402 11).
// Only the gregory calendar and latn numbering are supported. Patterns are
// hand-written approximations of the CLDR data for en and ja.

// intlDateTimeFormat is the state of one Intl.DateTimeFormat instance.
type intlDateTimeFormat struct {
	loc        intlLocale
	tzName     string
	tz         *time.Location
	weekday    string // "", narrow, short, long
	era        string
	year       string // "", numeric, 2-digit
	month      string // "", numeric, 2-digit, narrow, short, long
	day        string
	dayPeriod  string // "", narrow, short, long
	hour       string
	minute     string
	second     string
	tzStyle    string // timeZoneName: "", short, long, shortOffset, longOffset, shortGeneric, longGeneric
	hourCycle  string // h11, h12, h23, h24
	hour12     bool
	hcExplicit bool // hourCycle or hour12 was given in the options
	dateStyle  string
	timeStyle  string
	bound      jswani.Value
	boundParts jswani.Value
}

var (
	dtEnMonthsShort = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	dtEnMonthsLong  = [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	dtEnDaysShort   = [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	dtEnDaysLong    = [...]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	dtEnDaysNarrow  = [...]string{"S", "M", "T", "W", "T", "F", "S"}
	dtJaDaysShort   = [...]string{"日", "月", "火", "水", "木", "金", "土"}
	dtJaDaysLong    = [...]string{"日曜日", "月曜日", "火曜日", "水曜日", "木曜日", "金曜日", "土曜日"}

	// dtZoneShort holds the {standard, daylight} abbreviations of well-known zones.
	dtZoneShort = map[string][2]string{
		"Asia/Tokyo": {"JST", "JST"},
		"UTC":        {"UTC", "UTC"}, "Etc/UTC": {"UTC", "UTC"}, "Etc/Universal": {"UTC", "UTC"}, "Zulu": {"UTC", "UTC"},
		"America/New_York": {"EST", "EDT"}, "America/Detroit": {"EST", "EDT"},
		"America/Toronto": {"EST", "EDT"}, "America/Montreal": {"EST", "EDT"},
		"America/Chicago": {"CST", "CDT"}, "America/Winnipeg": {"CST", "CDT"},
		"America/Denver": {"MST", "MDT"}, "America/Edmonton": {"MST", "MDT"},
		"America/Phoenix":     {"MST", "MST"},
		"America/Los_Angeles": {"PST", "PDT"}, "America/Vancouver": {"PST", "PDT"},
		"America/Anchorage": {"AKST", "AKDT"},
		"Pacific/Honolulu":  {"HST", "HST"},
	}

	// dtZoneLong holds {en standard, en daylight, ja standard, ja daylight}.
	dtZoneLong = map[string][4]string{
		"Asia/Tokyo":          {"Japan Standard Time", "Japan Standard Time", "日本標準時", "日本標準時"},
		"UTC":                 {"Coordinated Universal Time", "Coordinated Universal Time", "協定世界時", "協定世界時"},
		"Etc/UTC":             {"Coordinated Universal Time", "Coordinated Universal Time", "協定世界時", "協定世界時"},
		"America/New_York":    {"Eastern Standard Time", "Eastern Daylight Time", "東部標準時", "東部夏時間"},
		"America/Chicago":     {"Central Standard Time", "Central Daylight Time", "中部標準時", "中部夏時間"},
		"America/Denver":      {"Mountain Standard Time", "Mountain Daylight Time", "山地標準時", "山地夏時間"},
		"America/Los_Angeles": {"Pacific Standard Time", "Pacific Daylight Time", "太平洋標準時", "太平洋夏時間"},
		"Europe/London":       {"Greenwich Mean Time", "British Summer Time", "グリニッジ標準時", "英国夏時間"},
	}
)

func dtLit(v string) intlPart       { return intlPart{Type: "literal", Value: v} }
func dtPart(typ, v string) intlPart { return intlPart{Type: typ, Value: v} }
func dtPad2(n int) string           { return fmt.Sprintf("%02d", n) }
func dtIsTextMonth(style string) bool {
	return style == "short" || style == "long" || style == "narrow"
}
func dtNumField(n int, style string) string {
	if style == "2-digit" {
		return dtPad2(n)
	}
	return strconv.Itoa(n)
}

// installIntlDateTimeFormat defines Intl.DateTimeFormat.
func (s *jswaniSession) installIntlDateTimeFormat(intlObj *jswani.Object, reg *intlRegistry) {
	vm := s.vm
	var proto *jswani.Object
	makeInstance := func(call jswani.FunctionCall) *jswani.Object {
		st := s.newIntlDateTimeFormat(call.Argument(0), call.Argument(1), reg)
		obj := vm.NewObject()
		_ = obj.SetPrototype(proto)
		reg.dateFmt[obj] = st
		return obj
	}
	var ctor *jswani.Object
	ctor, proto = s.intlConstructor("DateTimeFormat", makeInstance)

	lookup := func(this *jswani.Object) *intlDateTimeFormat {
		st := reg.dateFmt[this]
		if st == nil {
			panic(vm.NewTypeError("Method Intl.DateTimeFormat.prototype.format called on incompatible receiver"))
		}
		return st
	}
	s.defineIntlBoundMethod(proto, "format", func(this *jswani.Object) jswani.Value {
		st := lookup(this)
		if st.bound.IsZero() {
			st.bound = vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				t := s.intlTimeArg(call.Argument(0), st)
				return vm.ToValue(dtJoin(st.parts(t)))
			})
		}
		return st.bound
	})
	s.defineIntlBoundMethod(proto, "formatToParts", func(this *jswani.Object) jswani.Value {
		st := lookup(this)
		if st.boundParts.IsZero() {
			st.boundParts = vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				t := s.intlTimeArg(call.Argument(0), st)
				return s.intlPartsValue(st.parts(t), false)
			})
		}
		return st.boundParts
	})
	_ = proto.Set("resolvedOptions", func(call jswani.FunctionCall) jswani.Value {
		st := lookup(s.intlThis(call, "DateTimeFormat.prototype.resolvedOptions"))
		return s.dateTimeResolvedOptions(st)
	})
	_ = ctor.Set("supportedLocalesOf", s.intlSupportedLocalesOf)
	_ = intlObj.Set("DateTimeFormat", ctor)
}

// newIntlDateTimeFormat implements CreateDateTimeFormat.
func (s *jswaniSession) newIntlDateTimeFormat(locArg, optArg jswani.Value, reg *intlRegistry) *intlDateTimeFormat {
	st := &intlDateTimeFormat{loc: s.resolveIntlLocale(locArg)}
	opts := s.intlOptionsObject(optArg)

	var tzArg jswani.Value
	if opts != nil {
		tzArg = opts.Get("timeZone")
	}
	st.tzName, st.tz = resolveIntlTimeZone(s, tzArg, reg.defTZ)

	st.weekday = s.intlStringOption(opts, "weekday", "", "narrow", "short", "long")
	st.era = s.intlStringOption(opts, "era", "", "narrow", "short", "long")
	st.year = s.intlStringOption(opts, "year", "", "numeric", "2-digit")
	st.month = s.intlStringOption(opts, "month", "", "numeric", "2-digit", "narrow", "short", "long")
	st.day = s.intlStringOption(opts, "day", "", "numeric", "2-digit")
	st.dayPeriod = s.intlStringOption(opts, "dayPeriod", "", "narrow", "short", "long")
	st.hour = s.intlStringOption(opts, "hour", "", "numeric", "2-digit")
	st.minute = s.intlStringOption(opts, "minute", "", "numeric", "2-digit")
	st.second = s.intlStringOption(opts, "second", "", "numeric", "2-digit")
	st.tzStyle = s.intlStringOption(opts, "timeZoneName", "", "short", "long", "shortOffset", "longOffset", "shortGeneric", "longGeneric")
	st.dateStyle = s.intlStringOption(opts, "dateStyle", "", "full", "long", "medium", "short")
	st.timeStyle = s.intlStringOption(opts, "timeStyle", "", "full", "long", "medium", "short")
	hcOpt := s.intlStringOption(opts, "hourCycle", "", "h11", "h12", "h23", "h24")

	hour12Set, hour12Val := false, false
	if opts != nil {
		if v := opts.Get("hour12"); !v.IsZero() && !jswani.IsUndefined(v) {
			hour12Set, hour12Val = true, v.ToBoolean()
		}
	}

	hasComponent := st.weekday != "" || st.era != "" || st.year != "" || st.month != "" || st.day != "" ||
		st.dayPeriod != "" || st.hour != "" || st.minute != "" || st.second != "" || st.tzStyle != ""
	hasStyle := st.dateStyle != "" || st.timeStyle != ""
	if hasStyle && hasComponent {
		panic(s.vm.NewTypeError("Intl.DateTimeFormat cannot combine dateStyle/timeStyle with component options"))
	}

	// hour12 overrides hourCycle (ECMA-402 11.1.2 step 36 onwards).
	switch {
	case hour12Set && hour12Val:
		st.hourCycle = "h12"
	case hour12Set:
		st.hourCycle = "h23"
	case hcOpt != "":
		st.hourCycle = hcOpt
	case st.loc.lang == "ja":
		st.hourCycle = "h23"
	default:
		st.hourCycle = "h12"
	}
	st.hour12 = st.hourCycle == "h11" || st.hourCycle == "h12"
	st.hcExplicit = hour12Set || hcOpt != ""

	switch {
	case hasStyle:
		st.applyStyles()
	case st.year == "" && st.month == "" && st.day == "" && st.weekday == "" &&
		st.dayPeriod == "" && st.hour == "" && st.minute == "" && st.second == "":
		// ToDateTimeOptions defaults: "date" / "date".
		st.year, st.month, st.day = "numeric", "numeric", "numeric"
	}
	return st
}

// applyStyles expands dateStyle / timeStyle into component fields.
func (st *intlDateTimeFormat) applyStyles() {
	ja := st.loc.lang == "ja"
	switch st.dateStyle {
	case "full":
		st.weekday, st.year, st.month, st.day = "long", "numeric", "long", "numeric"
	case "long":
		st.year, st.month, st.day = "numeric", "long", "numeric"
	case "medium":
		if ja {
			st.year, st.month, st.day = "numeric", "2-digit", "2-digit"
		} else {
			st.year, st.month, st.day = "numeric", "short", "numeric"
		}
	case "short":
		if ja {
			st.year, st.month, st.day = "numeric", "2-digit", "2-digit"
		} else {
			st.year, st.month, st.day = "2-digit", "numeric", "numeric"
		}
	}
	switch st.timeStyle {
	case "full":
		st.hour, st.minute, st.second, st.tzStyle = "numeric", "numeric", "numeric", "long"
	case "long":
		st.hour, st.minute, st.second, st.tzStyle = "numeric", "numeric", "numeric", "short"
	case "medium":
		st.hour, st.minute, st.second = "numeric", "numeric", "numeric"
	case "short":
		st.hour, st.minute = "numeric", "numeric"
	}
}

// intlTimeArg converts the format() argument to a time in the instance zone.
// undefined means the current time; NaN or out-of-range values are a RangeError.
func (s *jswaniSession) intlTimeArg(v jswani.Value, st *intlDateTimeFormat) time.Time {
	if v.IsZero() || jswani.IsUndefined(v) {
		return time.Now().In(st.tz)
	}
	x := v.ToFloat()
	if math.IsNaN(x) || math.Abs(x) > 8.64e15 {
		panic(s.newRangeError("Invalid time value"))
	}
	return time.UnixMilli(int64(math.Trunc(x))).In(st.tz)
}

func dtJoin(parts []intlPart) string {
	var out string
	for _, p := range parts {
		out += p.Value
	}
	return out
}

// dateTimeResolvedOptions builds the resolvedOptions() object.
func (s *jswaniSession) dateTimeResolvedOptions(st *intlDateTimeFormat) jswani.Value {
	o := s.vm.NewObject()
	set := func(k, v string) {
		if v != "" {
			_ = o.Set(k, v)
		}
	}
	_ = o.Set("locale", st.loc.tag)
	_ = o.Set("calendar", "gregory")
	_ = o.Set("numberingSystem", "latn")
	_ = o.Set("timeZone", st.tzName)
	if st.hour != "" || st.hcExplicit {
		_ = o.Set("hourCycle", st.hourCycle)
		_ = o.Set("hour12", st.hour12)
	}
	if st.dateStyle != "" || st.timeStyle != "" {
		set("dateStyle", st.dateStyle)
		set("timeStyle", st.timeStyle)
		return o.Val()
	}
	set("weekday", st.weekday)
	set("era", st.era)
	set("year", st.year)
	set("month", st.month)
	set("day", st.day)
	set("dayPeriod", st.dayPeriod)
	set("hour", st.hour)
	set("minute", st.minute)
	set("second", st.second)
	set("timeZoneName", st.tzStyle)
	return o.Val()
}

// parts formats t into typed parts: date, then time, then the zone name.
func (st *intlDateTimeFormat) parts(t time.Time) []intlPart {
	var date []intlPart
	if st.loc.lang == "ja" {
		date = st.jaDate(t)
	} else {
		date = st.enDate(t)
	}
	tm := st.timeParts(t)
	if st.tzStyle != "" {
		tz := dtPart("timeZoneName", st.zoneName(t))
		switch {
		case len(tm) > 0:
			tm = append(tm, dtLit(" "), tz)
		case len(date) > 0:
			date = append(date, dtLit(" "), tz)
		default:
			tm = []intlPart{tz}
		}
	}
	if len(date) == 0 {
		return tm
	}
	if len(tm) == 0 {
		return date
	}
	sep := ", "
	if st.loc.lang == "ja" {
		sep = " "
	}
	out := append(date, dtLit(sep))
	return append(out, tm...)
}

func (st *intlDateTimeFormat) yearText(t time.Time) string {
	if st.year == "2-digit" {
		return dtPad2(t.Year() % 100)
	}
	return strconv.Itoa(t.Year())
}

func (st *intlDateTimeFormat) enMonthText(t time.Time) string {
	m := int(t.Month())
	switch st.month {
	case "long":
		return dtEnMonthsLong[m-1]
	case "short":
		return dtEnMonthsShort[m-1]
	case "narrow":
		return dtEnMonthsShort[m-1][:1]
	}
	return dtNumField(m, st.month)
}

func (st *intlDateTimeFormat) enDate(t time.Time) []intlPart {
	hasY, hasM, hasD := st.year != "", st.month != "", st.day != ""
	y := dtPart("year", st.yearText(t))
	m := dtPart("month", st.enMonthText(t))
	d := dtPart("day", dtNumField(t.Day(), st.day))
	text := dtIsTextMonth(st.month)

	var body []intlPart
	switch {
	case hasY && hasM && hasD:
		if text {
			body = []intlPart{m, dtLit(" "), d, dtLit(", "), y}
		} else {
			body = []intlPart{m, dtLit("/"), d, dtLit("/"), y}
		}
	case hasM && hasD:
		if text {
			body = []intlPart{m, dtLit(" "), d}
		} else {
			body = []intlPart{m, dtLit("/"), d}
		}
	case hasY && hasM:
		if text {
			body = []intlPart{m, dtLit(" "), y}
		} else {
			body = []intlPart{m, dtLit("/"), y}
		}
	case hasY && hasD:
		body = []intlPart{y, dtLit("/"), d}
	case hasY:
		body = []intlPart{y}
	case hasM:
		body = []intlPart{m}
	case hasD:
		body = []intlPart{d}
	}
	if st.era != "" && hasY {
		era := "AD"
		switch st.era {
		case "long":
			era = "Anno Domini"
		case "narrow":
			era = "A"
		}
		body = append(body, dtLit(" "), dtPart("era", era))
	}
	if st.weekday != "" {
		wd := int(t.Weekday())
		name := dtEnDaysShort[wd]
		switch st.weekday {
		case "long":
			name = dtEnDaysLong[wd]
		case "narrow":
			name = dtEnDaysNarrow[wd]
		}
		wp := dtPart("weekday", name)
		if len(body) > 0 {
			body = append([]intlPart{wp, dtLit(", ")}, body...)
		} else {
			body = []intlPart{wp}
		}
	}
	return body
}

func (st *intlDateTimeFormat) jaDate(t time.Time) []intlPart {
	hasY, hasM, hasD := st.year != "", st.month != "", st.day != ""
	kanji := dtIsTextMonth(st.month)
	y := dtPart("year", st.yearText(t))
	mv := dtNumField(int(t.Month()), st.month)
	if kanji {
		mv = strconv.Itoa(int(t.Month())) + "月"
	}
	m := dtPart("month", mv)
	d := dtPart("day", dtNumField(t.Day(), st.day))

	var body []intlPart
	switch {
	case hasY && hasM && hasD:
		if kanji {
			body = []intlPart{y, dtLit("年"), m, d, dtLit("日")}
		} else {
			body = []intlPart{y, dtLit("/"), m, dtLit("/"), d}
		}
	case hasM && hasD:
		if kanji {
			body = []intlPart{m, d, dtLit("日")}
		} else {
			body = []intlPart{m, dtLit("/"), d}
		}
	case hasY && hasM:
		if kanji {
			body = []intlPart{y, dtLit("年"), m}
		} else {
			body = []intlPart{y, dtLit("/"), m}
		}
	case hasY && hasD:
		body = []intlPart{y, dtLit("/"), d}
	case hasY:
		body = []intlPart{y, dtLit("年")}
	case hasM:
		body = []intlPart{m}
	case hasD:
		body = []intlPart{d, dtLit("日")}
	}
	if st.era != "" && hasY {
		body = append([]intlPart{dtPart("era", "西暦")}, body...)
	}
	if st.weekday != "" {
		wd := int(t.Weekday())
		if len(body) == 0 {
			name := dtJaDaysShort[wd]
			if st.weekday == "long" {
				name = dtJaDaysLong[wd]
			}
			return []intlPart{dtPart("weekday", name)}
		}
		if st.weekday == "long" && kanji {
			body = append(body, dtPart("weekday", dtJaDaysLong[wd]))
		} else {
			body = append(body, dtLit("("), dtPart("weekday", dtJaDaysShort[wd]), dtLit(")"))
		}
	}
	return body
}

// hourText formats the hour according to the hour cycle.
func (st *intlDateTimeFormat) hourText(h int) string {
	switch st.hourCycle {
	case "h11":
		h %= 12
	case "h12":
		h %= 12
		if h == 0 {
			h = 12
		}
	case "h24":
		if h == 0 {
			h = 24
		}
	}
	return dtNumField(h, st.hour)
}

func (st *intlDateTimeFormat) periodText(h int) string {
	pm := h >= 12
	if st.loc.lang == "ja" {
		if pm {
			return "午後"
		}
		return "午前"
	}
	switch {
	case st.dayPeriod == "narrow" && pm:
		return "p"
	case st.dayPeriod == "narrow":
		return "a"
	case pm:
		return "PM"
	}
	return "AM"
}

func (st *intlDateTimeFormat) timeParts(t time.Time) []intlPart {
	hasH, hasM, hasS := st.hour != "", st.minute != "", st.second != ""
	h24 := t.Hour()
	cycle12 := st.hourCycle == "h11" || st.hourCycle == "h12"
	emitPeriod := cycle12 && (hasH || st.dayPeriod != "")
	if !hasH && !hasM && !hasS {
		if emitPeriod {
			return []intlPart{dtPart("dayPeriod", st.periodText(h24))}
		}
		return nil
	}
	period := dtPart("dayPeriod", st.periodText(h24))

	// Minutes and seconds are zero padded when they follow another field.
	minText := dtNumField(t.Minute(), st.minute)
	if hasH || hasS {
		minText = dtPad2(t.Minute())
	}
	secText := dtNumField(t.Second(), st.second)
	if hasH || hasM {
		secText = dtPad2(t.Second())
	}
	var hp, mp, sp intlPart
	if hasH {
		hp = dtPart("hour", st.hourText(h24))
	}
	mp = dtPart("minute", minText)
	sp = dtPart("second", secText)

	n := 0
	for _, b := range []bool{hasH, hasM, hasS} {
		if b {
			n++
		}
	}
	ja := st.loc.lang == "ja"
	var out []intlPart
	if ja && n == 1 {
		switch {
		case hasH:
			if emitPeriod {
				out = append(out, period)
			}
			out = append(out, hp, dtLit("時"))
		case hasM:
			out = []intlPart{mp, dtLit("分")}
		default:
			out = []intlPart{sp, dtLit("秒")}
		}
		return out
	}
	if ja && emitPeriod {
		out = append(out, period)
	}
	first := true
	add := func(ok bool, p intlPart) {
		if !ok {
			return
		}
		if !first {
			out = append(out, dtLit(":"))
		}
		out = append(out, p)
		first = false
	}
	add(hasH, hp)
	add(hasM, mp)
	add(hasS, sp)
	if !ja && emitPeriod {
		out = append(out, dtLit(" "), period)
	}
	return out
}

// dtOffset formats a UTC offset as GMT±H[:MM] (long: GMT±HH:MM).
func dtOffset(off int, long bool) string {
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	h, m := off/3600, off%3600/60
	if long {
		return fmt.Sprintf("GMT%s%02d:%02d", sign, h, m)
	}
	if m != 0 {
		return fmt.Sprintf("GMT%s%d:%02d", sign, h, m)
	}
	return fmt.Sprintf("GMT%s%d", sign, h)
}

// zoneName computes the timeZoneName text for t.
func (st *intlDateTimeFormat) zoneName(t time.Time) string {
	_, off := t.Zone()
	// Daylight time: the offset exceeds the zone's standard (smaller) offset.
	_, o1 := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, st.tz).Zone()
	_, o2 := time.Date(t.Year(), 7, 1, 0, 0, 0, 0, st.tz).Zone()
	dst := off > min(o1, o2)
	idx := 0
	if dst {
		idx = 1
	}
	switch st.tzStyle {
	case "shortOffset":
		if off == 0 {
			return "GMT+00:00"
		}
		return dtOffset(off, false)
	case "longOffset":
		return dtOffset(off, true)
	case "long", "longGeneric":
		if names, ok := dtZoneLong[st.tzName]; ok {
			if st.loc.lang == "ja" {
				return names[2+idx]
			}
			return names[idx]
		}
		return dtOffset(off, true)
	}
	// short, shortGeneric
	if names, ok := dtZoneShort[st.tzName]; ok {
		return names[idx]
	}
	if off == 0 {
		return "GMT"
	}
	return dtOffset(off, false)
}
