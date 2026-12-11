//go:build asagao_js

package scripting

import (
	"strings"
	"testing"
)

// Intl subset (Issue #590): the expected values are the outputs of
// Node's ICU implementation for the same calls, collected as golden
// values. The default time zone is pinned to Asia/Tokyo via TZ.
func evalIntl(t *testing.T, langs []string, src string) string {
	t.Helper()
	t.Setenv("TZ", "Asia/Tokyo")
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	if langs != nil {
		s.SetLanguages(langs)
	}
	s.Run(nil)
	got, _, err := s.Eval(src, "intl")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

const intlEqPrelude = `
var bad = [];
function eq(name, got, want) { if (got !== want) bad.push(name + "=" + JSON.stringify(got) + " want " + JSON.stringify(want)); }
function throws(name, fn, errName) { try { fn(); bad.push(name + " did not throw"); } catch (e) { if (e.name !== errName) bad.push(name + " threw " + e.name + " want " + errName); } }
`

func checkIntl(t *testing.T, langs []string, src string) {
	t.Helper()
	got := evalIntl(t, langs, intlEqPrelude+src+"\nbad.join(\",\");")
	if got != "" {
		t.Errorf("Intl failures: %s", got)
	}
}

func TestIntlShape(t *testing.T) {
	checkIntl(t, []string{"ja"}, `
eq("tag", Object.prototype.toString.call(Intl), "[object Intl]");
eq("dtf tag", Object.prototype.toString.call(new Intl.DateTimeFormat("en")), "[object Intl.DateTimeFormat]");
eq("nf tag", Object.prototype.toString.call(new Intl.NumberFormat("en")), "[object Intl.NumberFormat]");
eq("nf instanceof", new Intl.NumberFormat("en") instanceof Intl.NumberFormat, true);
eq("dtf instanceof", new Intl.DateTimeFormat("en") instanceof Intl.DateTimeFormat, true);
eq("rtf in", "RelativeTimeFormat" in Intl, true);
eq("pr in", "PluralRules" in Intl, true);
eq("lf in", "ListFormat" in Intl, true);
eq("dn in", "DisplayNames" in Intl, true);
eq("col in", "Collator" in Intl, true);
eq("seg absent", "Segmenter" in Intl, false);
eq("canon ja-jp", JSON.stringify(Intl.getCanonicalLocales("ja-jp")), "[\"ja-JP\"]");
eq("canon list", JSON.stringify(Intl.getCanonicalLocales(["EN-us", "ja"])), "[\"en-US\",\"ja\"]");
eq("canon num", JSON.stringify(Intl.getCanonicalLocales(5)), "[]");
eq("canon undef", JSON.stringify(Intl.getCanonicalLocales()), "[]");
throws("canon bad", function() { Intl.getCanonicalLocales("bogus_locale!!"); }, "RangeError");
eq("supported nf", JSON.stringify(Intl.NumberFormat.supportedLocalesOf(["en", "fr", "ja-JP", "de-DE", "en-GB"])), "[\"en\",\"ja-JP\",\"en-GB\"]");
throws("supported bad", function() { Intl.DateTimeFormat.supportedLocalesOf("bogus!!"); }, "RangeError");
eq("default locale ja", new Intl.NumberFormat().resolvedOptions().locale, "ja");
eq("fallback fr", new Intl.NumberFormat("fr").resolvedOptions().locale, "ja");
eq("en-GB kept", new Intl.NumberFormat("en-GB").resolvedOptions().locale, "en-GB");
`)
}

func TestIntlNumberFormat(t *testing.T) {
	checkIntl(t, []string{"en-US"}, `
var nf = function(l, o) { return new Intl.NumberFormat(l, o); };
eq("ja plain", nf("ja").format(1234567.891), "1,234,567.891");
eq("en min2", nf("en", {minimumFractionDigits: 2}).format(1234.5), "1,234.50");
eq("neg zero", nf("en").format(-0), "-0");
eq("nan", nf("en").format(NaN), "NaN");
eq("inf", nf("en").format(Infinity), "∞");
eq("neg inf", nf("en").format(-Infinity), "-∞");
eq("jpy code", nf("ja-JP", {style: "currency", currency: "JPY", currencyDisplay: "code"}).format(1234567), "JPY 1,234,567");
eq("jpy symbol ja", nf("ja", {style: "currency", currency: "JPY"}).format(1234567), "￥1,234,567");
eq("jpy symbol en", nf("en", {style: "currency", currency: "JPY"}).format(1234.5), "¥1,235");
eq("usd", nf("en-US", {style: "currency", currency: "USD"}).format(1234.5), "$1,234.50");
eq("usd code", nf("en", {style: "currency", currency: "USD", currencyDisplay: "code"}).format(1234.5), "USD 1,234.50");
eq("eur", nf("en", {style: "currency", currency: "EUR"}).format(1234.5), "€1,234.50");
eq("usd ja", nf("ja", {style: "currency", currency: "USD"}).format(1234.5), "$1,234.50");
eq("chf", nf("en", {style: "currency", currency: "CHF"}).format(1234.5), "CHF 1,234.50");
eq("percent en", nf("en", {style: "percent"}).format(0.1234), "12%");
eq("percent ja", nf("ja", {style: "percent"}).format(0.5), "50%");
eq("compact en", nf("en-US", {notation: "compact"}).format(1234567), "1.2M");
eq("compact en k", nf("en", {notation: "compact"}).format(1234), "1.2K");
eq("compact en small", nf("en", {notation: "compact"}).format(999), "999");
eq("compact en neg", nf("en", {notation: "compact"}).format(-2500000), "-2.5M");
eq("compact en promote", nf("en", {notation: "compact"}).format(999999), "1M");
eq("compact en 10k", nf("en", {notation: "compact"}).format(9999), "10K");
eq("compact ja", nf("ja", {notation: "compact"}).format(12345678), "1235万");
eq("compact ja small", nf("ja", {notation: "compact"}).format(1234), "1234");
eq("compact ja oku", nf("ja", {notation: "compact"}).format(123456789), "1.2億");
eq("compact ja promote", nf("ja", {notation: "compact"}).format(99999999), "1億");
eq("compact ja man", nf("ja", {notation: "compact"}).format(10000), "1万");
eq("compact ja 1.2man", nf("ja", {notation: "compact"}).format(12345), "1.2万");
eq("minint", nf("en", {minimumIntegerDigits: 3}).format(5), "005");
eq("nogroup", nf("en", {useGrouping: false}).format(1234567), "1234567");
eq("sig", nf("en", {minimumSignificantDigits: 2, maximumSignificantDigits: 4}).format(12345), "12,350");
eq("string input", nf("en").format("1234.5"), "1,234.5");
eq("bigint", nf("en").format(1234567n), "1,234,567");
eq("half expand", nf("en", {maximumFractionDigits: 2}).format(1.005), "1.01");
var f = nf("en").format;
eq("detached", f(1234.5), "1,234.5");
eq("parts usd", JSON.stringify(nf("en", {style: "currency", currency: "USD"}).formatToParts(1234.5)),
  "[{\"type\":\"currency\",\"value\":\"$\"},{\"type\":\"integer\",\"value\":\"1\"},{\"type\":\"group\",\"value\":\",\"},{\"type\":\"integer\",\"value\":\"234\"},{\"type\":\"decimal\",\"value\":\".\"},{\"type\":\"fraction\",\"value\":\"50\"}]");
var ro = nf("ja", {style: "currency", currency: "JPY"}).resolvedOptions();
eq("ro locale", ro.locale, "ja");
eq("ro style", ro.style, "currency");
eq("ro currency", ro.currency, "JPY");
eq("ro maxfrac", ro.maximumFractionDigits, 0);
eq("ro numbering", ro.numberingSystem, "latn");
eq("lower currency", nf("en", {style: "currency", currency: "usd"}).resolvedOptions().currency, "USD");
throws("currency required", function() { nf("en", {style: "currency"}); }, "TypeError");
throws("bad style", function() { nf("en", {style: "bogus"}); }, "RangeError");
throws("bad minint", function() { nf("en", {minimumIntegerDigits: 22}); }, "RangeError");
throws("bad currency code", function() { nf("en", {style: "currency", currency: "US"}); }, "RangeError");
`)
}

func TestIntlDateTimeFormat(t *testing.T) {
	checkIntl(t, []string{"ja"}, `
var D = Date.UTC(2026, 11, 8, 14, 5, 9);
var dtf = function(l, o) { return new Intl.DateTimeFormat(l, o); };
eq("ja default", dtf("ja").format(D), "2026/12/8");
eq("en default", dtf("en").format(D), "12/8/2026");
eq("ja tokyo full", dtf("ja-JP", {timeZone: "Asia/Tokyo", year: "numeric", month: "numeric", day: "numeric", hour: "numeric", minute: "numeric", second: "numeric", weekday: "short"}).format(D), "2026/12/8(火) 23:05:09");
eq("no new", Intl.DateTimeFormat("ja-JP", {timeZone: "Asia/Tokyo", year: "numeric", month: "2-digit", day: "2-digit"}).format(D), "2026/12/08");
eq("en combo", dtf("en", {month: "short", day: "numeric", hour: "numeric", minute: "numeric", year: "numeric"}).format(D), "Dec 8, 2026, 11:05 PM");
eq("ja h24", dtf("ja", {year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false}).format(D), "2026/12/08 23:05");
eq("en utc tzname", dtf("en", {month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", timeZone: "UTC", timeZoneName: "short", hour12: false}).format(D), "Dec 8, 14:05 UTC");
eq("en long", dtf("en", {weekday: "long", year: "numeric", month: "long", day: "numeric"}).format(D), "Tuesday, December 8, 2026");
eq("ja long", dtf("ja", {weekday: "long", year: "numeric", month: "long", day: "numeric"}).format(D), "2026年12月8日火曜日");
eq("en hour", dtf("en", {hour: "numeric"}).format(D), "11 PM");
eq("ja hour", dtf("ja", {hour: "numeric"}).format(D), "23時");
eq("ja weekday", dtf("ja", {weekday: "short"}).format(D), "火");
eq("en month", dtf("en", {month: "short"}).format(D), "Dec");
eq("ja month", dtf("ja", {month: "long"}).format(D), "12月");
eq("ja jst", dtf("ja", {hour: "numeric", timeZone: "Asia/Tokyo", timeZoneName: "short"}).format(D), "23時 JST");
eq("en est", dtf("en", {hour: "numeric", timeZone: "America/New_York", timeZoneName: "short"}).format(D), "9 AM EST");
eq("en time", dtf("en", {hour: "numeric", minute: "numeric", second: "numeric"}).format(D), "11:05:09 PM");
eq("parts", JSON.stringify(dtf("ja", {year: "numeric", month: "2-digit", day: "2-digit"}).formatToParts(D)),
  "[{\"type\":\"year\",\"value\":\"2026\"},{\"type\":\"literal\",\"value\":\"/\"},{\"type\":\"month\",\"value\":\"12\"},{\"type\":\"literal\",\"value\":\"/\"},{\"type\":\"day\",\"value\":\"08\"}]");
var ro = dtf("ja", {timeZone: "Asia/Tokyo", hour: "numeric"}).resolvedOptions();
eq("ro tz", ro.timeZone, "Asia/Tokyo");
eq("ro cycle", ro.hourCycle, "h23");
eq("ro hour12", ro.hour12, false);
eq("ro calendar", ro.calendar, "gregory");
eq("default tz", dtf("en").resolvedOptions().timeZone, "Asia/Tokyo");
throws("bad tz", function() { dtf("en", {timeZone: "Nowhere/Such"}); }, "RangeError");
throws("bad month", function() { dtf("en", {month: "huge"}); }, "RangeError");
throws("invalid date", function() { dtf("en").format(NaN); }, "RangeError");
`)
}

func TestIntlRelativeTimeFormat(t *testing.T) {
	checkIntl(t, []string{"ja"}, `
var rtf = function(l, o) { return new Intl.RelativeTimeFormat(l, o); };
eq("ja narrow past", rtf("ja", {style: "narrow"}).format(-3, "day"), "3日前");
eq("ja long past", rtf("ja").format(-3, "day"), "3 日前");
eq("ja narrow future", rtf("ja", {style: "narrow"}).format(1, "day"), "1日後");
eq("ja narrow hour", rtf("ja", {style: "narrow"}).format(-2, "hour"), "2時間前");
eq("ja short month", rtf("ja", {style: "short"}).format(3, "month"), "3 か月後");
eq("en past", rtf("en").format(-3, "day"), "3 days ago");
eq("en future", rtf("en").format(1, "day"), "in 1 day");
eq("en narrow hour", rtf("en", {style: "narrow"}).format(-1, "hour"), "1h ago");
eq("en short sec", rtf("en", {style: "short"}).format(-2, "second"), "2 sec. ago");
eq("auto en", rtf("en", {numeric: "auto"}).format(-1, "day"), "yesterday");
eq("auto ja", rtf("ja", {numeric: "auto"}).format(-1, "day"), "昨日");
eq("auto ja -2", rtf("ja", {numeric: "auto"}).format(-2, "day"), "一昨日");
eq("auto ja week", rtf("ja", {numeric: "auto"}).format(1, "week"), "来週");
eq("plural unit", rtf("en").format(-2, "days"), "2 days ago");
eq("parts", JSON.stringify(rtf("en").formatToParts(-3, "day")),
  "[{\"type\":\"integer\",\"value\":\"3\",\"unit\":\"day\"},{\"type\":\"literal\",\"value\":\" days ago\"}]");
var ro = rtf("ja", {style: "narrow"}).resolvedOptions();
eq("ro style", ro.style, "narrow");
eq("ro numeric", ro.numeric, "always");
throws("bad unit", function() { rtf("en").format(1, "fortnight"); }, "RangeError");
throws("nan value", function() { rtf("en").format(NaN, "day"); }, "RangeError");
`)
}

func TestIntlPluralRules(t *testing.T) {
	checkIntl(t, []string{"en-US"}, `
var pr = function(l, o) { return new Intl.PluralRules(l, o); };
eq("en card 1", pr("en").select(1), "one");
eq("en card 2", pr("en").select(2), "other");
eq("en card 1.5", pr("en").select(1.5), "other");
eq("en ord 1", pr("en", {type: "ordinal"}).select(1), "one");
eq("en ord 2", pr("en", {type: "ordinal"}).select(2), "two");
eq("en ord 3", pr("en", {type: "ordinal"}).select(3), "few");
eq("en ord 4", pr("en", {type: "ordinal"}).select(4), "other");
eq("en ord 11", pr("en", {type: "ordinal"}).select(11), "other");
eq("en ord 12", pr("en", {type: "ordinal"}).select(12), "other");
eq("en ord 13", pr("en", {type: "ordinal"}).select(13), "other");
eq("en ord 21", pr("en", {type: "ordinal"}).select(21), "one");
eq("en ord 22", pr("en", {type: "ordinal"}).select(22), "two");
eq("en ord 23", pr("en", {type: "ordinal"}).select(23), "few");
eq("en ord 111", pr("en", {type: "ordinal"}).select(111), "other");
eq("ja card", pr("ja").select(1), "other");
eq("ja ord", pr("ja", {type: "ordinal"}).select(3), "other");
var ro = pr("en", {type: "ordinal"}).resolvedOptions();
eq("ro type", ro.type, "ordinal");
eq("ro cats", JSON.stringify(ro.pluralCategories), "[\"one\",\"two\",\"few\",\"other\"]");
`)
}

func TestIntlListFormat(t *testing.T) {
	checkIntl(t, []string{"en-US"}, `
var lf = function(l, o) { return new Intl.ListFormat(l, o); };
eq("en 3", lf("en").format(["a", "b", "c"]), "a, b, and c");
eq("en 2", lf("en").format(["a", "b"]), "a and b");
eq("en 1", lf("en").format(["a"]), "a");
eq("en 0", lf("en").format([]), "");
eq("en 4", lf("en").format(["a", "b", "c", "d"]), "a, b, c, and d");
eq("ja 3", lf("ja").format(["a", "b", "c"]), "a、b、c");
eq("ja 2", lf("ja").format(["a", "b"]), "a、b");
eq("en unit", lf("en", {type: "unit"}).format(["a", "b", "c"]), "a, b, c");
eq("en disj", lf("en", {type: "disjunction"}).format(["a", "b", "c"]), "a, b, or c");
eq("ja disj 2", lf("ja", {type: "disjunction"}).format(["a", "b"]), "aまたはb");
eq("ja disj 3", lf("ja", {type: "disjunction"}).format(["a", "b", "c"]), "a、b、またはc");
eq("en short", lf("en", {style: "short"}).format(["a", "b", "c"]), "a, b, & c");
eq("en narrow unit", lf("en", {type: "unit", style: "narrow"}).format(["a", "b", "c"]), "a b c");
eq("ja unit", lf("ja", {type: "unit"}).format(["a", "b", "c"]), "a b c");
eq("parts ja", JSON.stringify(lf("ja").formatToParts(["a", "b", "c"])),
  "[{\"type\":\"element\",\"value\":\"a\"},{\"type\":\"literal\",\"value\":\"、\"},{\"type\":\"element\",\"value\":\"b\"},{\"type\":\"literal\",\"value\":\"、\"},{\"type\":\"element\",\"value\":\"c\"}]");
var ro = lf("en").resolvedOptions();
eq("ro type", ro.type, "conjunction");
eq("ro style", ro.style, "long");
throws("bad type", function() { lf("en", {type: "bogus"}); }, "RangeError");
`)
}

func TestIntlDisplayNames(t *testing.T) {
	checkIntl(t, []string{"ja"}, `
var dn = function(l, o) { return new Intl.DisplayNames(l, o); };
eq("ja US", dn("ja", {type: "region"}).of("US"), "アメリカ合衆国");
eq("ja JP", dn("ja", {type: "region"}).of("JP"), "日本");
eq("en JP", dn("en", {type: "region"}).of("JP"), "Japan");
eq("en FR", dn("en", {type: "region"}).of("FR"), "France");
eq("ja world", dn("ja", {type: "region"}).of("001"), "世界");
eq("ja ZZ", dn("ja", {type: "region"}).of("ZZ"), "不明な地域");
eq("en XX fallback", dn("en", {type: "region"}).of("XX"), "XX");
eq("lower code", dn("ja", {type: "region"}).of("jp"), "日本");
eq("en language", dn("en", {type: "language"}).of("ja"), "Japanese");
eq("ja currency", dn("ja", {type: "currency"}).of("USD"), "米ドル");
var ro = dn("ja", {type: "region"}).resolvedOptions();
eq("ro type", ro.type, "region");
eq("ro fallback", ro.fallback, "code");
throws("of bad", function() { dn("ja", {type: "region"}).of("U"); }, "RangeError");
throws("of num", function() { dn("ja", {type: "region"}).of(5); }, "RangeError");
throws("no type", function() { dn("ja", {}); }, "TypeError");
`)
}

func TestIntlCollator(t *testing.T) {
	checkIntl(t, []string{"en-US"}, `
var col = function(l, o) { return new Intl.Collator(l, o); };
eq("a<b", col("en").compare("a", "b"), -1);
eq("B>a", col("en").compare("B", "a"), 1);
eq("a<A", col("en").compare("a", "A"), -1);
eq("eq", col("en").compare("a", "a"), 0);
eq("ja kana", col("ja").compare("あ", "い"), -1);
eq("ja sort", ["か", "あ", "さ", "い"].sort(col("ja").compare).join(""), "あいかさ");
eq("numeric sort", ["a10", "a2", "a1"].sort(col("en", {numeric: true}).compare).join(","), "a1,a2,a10");
var cmp = col("en").compare;
eq("detached", cmp("a", "b"), -1);
var ro = col("en").resolvedOptions();
eq("ro usage", ro.usage, "sort");
eq("ro sensitivity", ro.sensitivity, "variant");
eq("ro numeric", ro.numeric, false);
`)
}

func TestIntlMercariPatterns(t *testing.T) {
	// The option combinations Mercari's i18n module builds at startup
	// (Issue #569 survey): constructing them must not throw, and the
	// Datadog-style time zone probe must yield a usable IANA name.
	checkIntl(t, []string{"ja"}, `
var combos = [
  {month: "short", day: "numeric", hour: "numeric", minute: "numeric", year: "numeric"},
  {year: "numeric", month: "2-digit", day: "2-digit"},
  {year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false},
  {month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", timeZone: "UTC", timeZoneName: "short", hour12: false},
  {weekday: "long", year: "numeric", month: "long", day: "numeric"},
  {dayPeriod: "short", month: "long", day: "2-digit", hour: "numeric", minute: "numeric"}
];
for (var i = 0; i < combos.length; i++) {
  for (var l of ["ja", "en"]) {
    var s = new Intl.DateTimeFormat(l, combos[i]).format(1765266000000);
    if (typeof s !== "string" || s.length === 0) bad.push("combo " + i + " " + l + " empty");
  }
}
var tz = new Intl.DateTimeFormat().resolvedOptions().timeZone;
if (typeof tz !== "string" || tz.indexOf("/") < 0) bad.push("tz probe: " + tz);
var price = new Intl.NumberFormat("ja-JP", {style: "currency", currency: "JPY", currencyDisplay: "code", maximumFractionDigits: 0}).format(12800).replace("JPY", "").trim();
eq("mercari price", price, "12,800");
var rel = new Intl.RelativeTimeFormat("ja", {style: "narrow"}).format(-3, "day");
eq("mercari rel", rel, "3日前");
`)
	if !strings.Contains(evalIntl(t, []string{"ja"}, `typeof Intl`), "object") {
		t.Fatal("Intl missing")
	}
}
