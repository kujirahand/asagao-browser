//go:build asagao_js

package scripting

import "testing"

// Number/BigInt toLocaleString (Issue #548): Jswani aliased these to
// toString, so a locale tag was read as a radix and threw RangeError.
func TestLocaleStringOverrides(t *testing.T) {
	log, _ := collectLog()
	doc := parseDoc(t, `<div id="a"></div>`)
	s := NewSession(doc, nil, nil, log)
	defer s.Close()
	s.Run(nil)
	got, _, err := s.Eval(`
var bad = [];
function eq(name, got, want) { if (got !== want) bad.push(name + "=" + got + " want " + want); }
eq("ja", (1234567).toLocaleString("ja-JP"), "1,234,567");
eq("noarg", (1234567).toLocaleString(), "1,234,567");
eq("undef", (1234567).toLocaleString(undefined), "1,234,567");
eq("340", (340).toLocaleString("ja-JP"), "340");
try { eq("bogus", (1234567).toLocaleString("bogus_locale!!"), "1,234,567"); } catch (e) { bad.push("bogus threw " + e); }
eq("frac", (1234.5678).toLocaleString("en-US"), "1,234.568");
eq("frac1", (1234.5).toLocaleString(), "1,234.5");
eq("neg", (-1234567.891).toLocaleString(), "-1,234,567.891");
eq("zero", (0).toLocaleString(), "0");
eq("negzero", (-0).toLocaleString(), "-0");
eq("nan", NaN.toLocaleString(), "NaN");
eq("inf", (Infinity).toLocaleString(), "∞");
eq("-inf", (-Infinity).toLocaleString(), "-∞");
eq("wrapper", new Number(1234567).toLocaleString(), "1,234,567");
eq("nogroup", (1234567).toLocaleString("en-US", {useGrouping: false}), "1234567");
eq("minfrac", (1234.5).toLocaleString("en-US", {minimumFractionDigits: 2}), "1,234.50");
eq("maxfrac0", (1234.6).toLocaleString("en-US", {maximumFractionDigits: 0}), "1,235");
eq("minint", (12).toLocaleString("en-US", {minimumIntegerDigits: 5}), "00,012");
try { (1).toLocaleString("en-US", {minimumFractionDigits: 21}); bad.push("no RangeError"); }
catch (e) { eq("range name", e.name, "RangeError"); }
eq("big", (1234567n).toLocaleString("ja-JP"), "1,234,567");
eq("big10", (10n).toLocaleString(), "10");
eq("bigneg", (-12345678901234567890n).toLocaleString(), "-12,345,678,901,234,567,890");
eq("radix", (255).toString(16), "ff");
eq("bigradix", (255n).toString(16), "ff");
eq("array", [1234567, 340].toLocaleString(), "1,234,567,340");
eq("date", typeof new Date(0).toLocaleString(), "string");
eq("lower", "ABC".toLocaleLowerCase("en-US"), "abc");
eq("1e21", (1e21).toLocaleString("en-US"), "1,000,000,000,000,000,000,000");
eq("halfexpand1", (1.25).toLocaleString("en-US", {maximumFractionDigits: 1}), "1.3");
eq("halfexpand0", (2.5).toLocaleString("en-US", {maximumFractionDigits: 0}), "3");
try { Number.prototype.toLocaleString.call({valueOf: function() { return 1; }}); bad.push("no TypeError number brand"); }
catch (e) { eq("number brand name", e.name, "TypeError"); }
try { BigInt.prototype.toLocaleString.call({valueOf: function() { return 1n; }}); bad.push("no TypeError bigint brand"); }
catch (e) { eq("bigint brand name", e.name, "TypeError"); }
bad.join(",");
`, "locale")
	if err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Errorf("toLocaleString failures: %s", got)
	}
}
