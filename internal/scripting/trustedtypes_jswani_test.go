//go:build asagao_js

package scripting

// Tests for the Trusted Types API (Issue #958): the trustedTypes factory,
// policies and the Trusted* string types, TrustedHTMLParserOptions, and the
// integration with the HTML insertion sinks and Document.parseHTML /
// parseHTMLUnsafe when the document carries an enforcing
// require-trusted-types-for 'script' CSP meta. Expectations follow the
// Trusted Types specification and the vendored WPT files in
// testdata/wpt/sanitizer-api (sethtml-with-trustedtypes*.html,
// parsehtmlunsafe-with-trustedtypes.html) and testdata/wpt/domparsing
// (positional-methods-with-trusted-types*.html).

import (
	"strings"
	"testing"
)

// runTTJS runs src in a session whose document is html and returns the
// joined console log lines.
func runTTJS(t *testing.T, html, src string) string {
	t.Helper()
	log, out := collectLog()
	New().Run(parseDoc(t, html), []Script{{Name: "t", Source: src}}, log)
	return strings.Join(*out, "|")
}

const ttPlainDoc = `<html><head><title>t</title></head><body><div id="x"></div></body></html>`

const ttCSPDoc = `<html><head><meta http-equiv="Content-Security-Policy" content="require-trusted-types-for 'script'"><title>t</title></head><body><div id="x"></div></body></html>`

func checkTTLog(t *testing.T, got string, want ...string) {
	t.Helper()
	if wantJoined := strings.Join(want, "|"); got != wantJoined {
		t.Errorf("log =\n  %s\nwant:\n  %s", got, wantJoined)
	}
}

// The factory exists, policies create branded string types, and the basic
// validation rules (missing callbacks, null results, duplicate default,
// invalid names, illegal constructors) behave per spec.
func TestTrustedTypesFactoryBasics(t *testing.T) {
	got := runTTJS(t, ttPlainDoc, `
function throwsType(f) { try { f(); return "no-throw"; } catch (e) { return e instanceof TypeError ? "TypeError" : "other:" + e; } }
console.log(typeof trustedTypes, typeof trustedTypes.createPolicy, typeof window.trustedTypes);
console.log(trustedTypes.defaultPolicy === null);
var p = trustedTypes.createPolicy("passthrough", {
  createHTML: function (s) { return s.toUpperCase(); },
  createScript: function (s) { return s + "!"; },
  createScriptURL: function (s) { return s; },
});
console.log(p.name, p === trustedTypes.defaultPolicy);
var th = p.createHTML("<b>x</b>");
console.log(trustedTypes.isHTML(th), trustedTypes.isScript(th), trustedTypes.isScriptURL(th), String(th), th instanceof TrustedHTML);
console.log(String(p.createScript("go()")), String(p.createScriptURL("https://example.org/a.js")));
var fake = Object.create(TrustedHTML.prototype);
console.log(trustedTypes.isHTML(fake), trustedTypes.isHTML("<b>plain</b>"));
console.log(String(trustedTypes.emptyHTML) === "", String(trustedTypes.emptyScript) === "", trustedTypes.isHTML(trustedTypes.emptyHTML), trustedTypes.isScript(trustedTypes.emptyScript));
console.log(throwsType(function () { return new TrustedHTML(); }), throwsType(function () { return new TrustedScript(); }), throwsType(function () { return new TrustedHTMLParserOptions(); }));
console.log(throwsType(function () { trustedTypes.createPolicy("nocallbacks", {}).createHTML("x"); }));
var nullPolicy = trustedTypes.createPolicy("nuller", { createHTML: function () { return null; } });
console.log(JSON.stringify(String(nullPolicy.createHTML("abc"))));
var dp = trustedTypes.createPolicy("default", { createHTML: function (s) { return s; } });
console.log(trustedTypes.defaultPolicy === dp);
console.log(throwsType(function () { trustedTypes.createPolicy("default", {}); }));
console.log(throwsType(function () { trustedTypes.createPolicy("", {}); }), throwsType(function () { trustedTypes.createPolicy("has space", {}); }));
var dup1 = trustedTypes.createPolicy("dup", {}), dup2 = trustedTypes.createPolicy("dup", {});
console.log(dup1 !== dup2, dup1.name === "dup");
`)
	checkTTLog(t, got,
		"log: object function object",
		"log: true",
		"log: passthrough false",
		"log: true false false <B>X</B> true",
		"log: go()! https://example.org/a.js",
		"log: false false",
		"log: true true true true",
		"log: TypeError TypeError TypeError",
		"log: TypeError",
		`log: ""`,
		"log: true",
		"log: TypeError",
		"log: TypeError TypeError",
		"log: true true",
	)
}

// createParserOptions: a policy without the callback throws, a null result
// throws, and a dictionary result becomes an opaque
// TrustedHTMLParserOptions (no public members, prototype has only the
// constructor).
func TestTrustedTypesCreateParserOptions(t *testing.T) {
	got := runTTJS(t, ttPlainDoc, `
function throwsType(f) { try { f(); return "no-throw"; } catch (e) { return e instanceof TypeError ? "TypeError" : "other:" + e; } }
var bare = trustedTypes.createPolicy("bare", {});
console.log(throwsType(function () { bare.createParserOptions({}); }));
var nuller = trustedTypes.createPolicy("nuller", { createParserOptions: function () { return null; } });
console.log(throwsType(function () { nuller.createParserOptions({}); }));
var seen = null;
var p = trustedTypes.createPolicy("po", {
  createParserOptions: function (options, type, sink) { seen = [type, sink, options.runScripts, options.sanitizer instanceof Sanitizer]; return options; },
});
var opts = p.createParserOptions({ sanitizer: { elements: [{ name: "div" }] }, runScripts: true }, "TrustedHTMLParserOptions", "Test sink");
console.log(opts instanceof TrustedHTMLParserOptions, JSON.stringify(seen));
console.log(Object.getOwnPropertyNames(TrustedHTMLParserOptions.prototype).join(","));
console.log("sanitizer" in opts, "runScripts" in opts, Object.keys(opts).length);
`)
	checkTTLog(t, got,
		"log: TypeError",
		"log: TypeError",
		`log: true ["TrustedHTMLParserOptions","Test sink",true,true]`,
		"log: constructor",
		"log: false false 0",
	)
}

// Without a CSP requiring trusted types, the sinks never consult the
// default policy: existing behavior is preserved bit-for-bit.
func TestTrustedTypesNotRequiredWithoutCSP(t *testing.T) {
	got := runTTJS(t, ttPlainDoc, `
var calls = [];
trustedTypes.createPolicy("default", {
  createHTML: function (s, type, sink) { calls.push("html:" + sink); return s; },
  createParserOptions: function (o, type, sink) { calls.push("po:" + sink); return o; },
});
var el = document.getElementById("x");
el.setHTMLUnsafe("<b>u</b>");
el.setHTML("<b>s</b>");
el.innerHTML = "<b>i</b>";
console.log(calls.length, el.innerHTML);
`)
	checkTTLog(t, got, "log: 0 <b>i</b>")
}

// With an enforcing require-trusted-types-for meta: unsafe sinks route a
// plain string through the default policy's createHTML (with type and sink
// arguments), safe sinks never call createHTML, TrustedHTML inputs bypass
// it, and a null createHTML result throws before any mutation.
func TestTrustedTypesDefaultPolicySinks(t *testing.T) {
	got := runTTJS(t, ttCSPDoc, `
var calls = [];
trustedTypes.createPolicy("default", {
  createHTML: function (s, type, sink) { calls.push(type + "|" + sink); return s.replace("BAD", "good"); },
});
var el = document.getElementById("x");
el.setHTMLUnsafe("a BAD b");
console.log(el.innerHTML, JSON.stringify(calls));
calls = [];
el.setHTML("a BAD b");
console.log(el.innerHTML, JSON.stringify(calls));
var p = trustedTypes.createPolicy("maker", { createHTML: function (s) { return s; } });
el.setHTMLUnsafe(p.createHTML("a BAD b"));
console.log(el.innerHTML, JSON.stringify(calls));
el.innerHTML = "a BAD b";
console.log(el.innerHTML, JSON.stringify(calls));
`)
	checkTTLog(t, got,
		`log: a good b ["TrustedHTML|Element setHTMLUnsafe"]`,
		"log: a BAD b []",
		"log: a BAD b []",
		`log: a good b ["TrustedHTML|Element innerHTML"]`,
	)
}

// A default policy whose createHTML returns null makes unsafe sinks and
// legacy sinks throw a TypeError and leave the tree unchanged.
func TestTrustedTypesNullDefaultPolicyThrows(t *testing.T) {
	got := runTTJS(t, ttCSPDoc, `
function throwsType(f) { try { f(); return "no-throw"; } catch (e) { return e instanceof TypeError ? "TypeError" : "other:" + e; } }
var maker = trustedTypes.createPolicy("maker", { createHTML: function (s) { return s; } });
var el = document.getElementById("x");
el.innerHTML = maker.createHTML("keep");
trustedTypes.createPolicy("default", { createHTML: function () { return null; } });
console.log(throwsType(function () { el.setHTMLUnsafe("x"); }), el.innerHTML);
console.log(throwsType(function () { el.innerHTML = "x"; }), el.innerHTML);
console.log(throwsType(function () { Document.parseHTMLUnsafe("x"); }));
console.log(throwsType(function () { el.beforeHTMLUnsafe("x"); }));
`)
	checkTTLog(t, got,
		"log: TypeError keep",
		"log: TypeError keep",
		"log: TypeError",
		"log: TypeError",
	)
}

// The default policy's createParserOptions is consulted by the unsafe
// sinks (here parseHTMLUnsafe) and can inject a sanitizer there, but the
// safe methods never consult it (HTML Standard: their steps only read a
// sanitizer config from the options). A TrustedHTMLParserOptions passed
// directly is honored by both, without any policy call.
func TestTrustedTypesCreateParserOptionsIntegration(t *testing.T) {
	got := runTTJS(t, ttCSPDoc, `
var seen = [];
trustedTypes.createPolicy("default", {
  createHTML: function (s) { return s; },
  createParserOptions: function (options, type, sink) {
    seen.push(sink);
    return { sanitizer: { removeElements: [{ name: "p" }] }, runScripts: false };
  },
});
var el = document.getElementById("x");
el.setHTML("<div>d</div><p>p</p><span>s</span>");
console.log(el.innerHTML, JSON.stringify(seen));
var doc = Document.parseHTMLUnsafe("<div>d</div><p>p</p>");
console.log(doc.body.innerHTML, JSON.stringify(seen));
var p = trustedTypes.createPolicy("direct", {
  createParserOptions: function (options) { return { sanitizer: { removeElements: [{ name: "div" }] } }; },
});
var opts = p.createParserOptions({});
var el2 = document.createElement("div");
el2.setHTML("<div>d</div><p>p</p>", opts);
console.log(el2.innerHTML, JSON.stringify(seen));
var el3 = document.createElement("div");
el3.setHTMLUnsafe("<div>d</div><p>p</p>", opts);
console.log(el3.innerHTML, JSON.stringify(seen));
`)
	checkTTLog(t, got,
		"log: <div>d</div><p>p</p><span>s</span> []",
		`log: <div>d</div> ["Document parseHTMLUnsafe"]`,
		`log: <p>p</p> ["Document parseHTMLUnsafe"]`,
		`log: <p>p</p> ["Document parseHTMLUnsafe"]`,
	)
}

// Vetting-free options with a createHTML-only default policy: safe methods
// never invoke the policy at all, unsafe methods invoke createHTML once.
func TestTrustedTypesVettingFreeOptions(t *testing.T) {
	got := runTTJS(t, ttCSPDoc, `
var count = 0;
trustedTypes.createPolicy("default", { createHTML: function (s) { count++; return s; } });
var el = document.getElementById("x");
el.setHTML("<b>1</b>", {});
el.setHTML("<b>2</b>", { runScripts: false });
el.setHTML("<b>3</b>", { sanitizer: {} });
console.log(count);
el.setHTMLUnsafe("<b>4</b>", {});
console.log(count);
`)
	checkTTLog(t, got,
		"log: 0",
		"log: 1",
	)
}

// TT resolution for the child-node unsafe methods happens before the
// parent checks: on a detached node with a default policy whose
// createParserOptions throws for vetting options, the policy's error wins
// over the hierarchy error; and a TrustedHTML input to a positional unsafe
// method skips the default policy entirely.
func TestTrustedTypesPositionalOrdering(t *testing.T) {
	got := runTTJS(t, ttCSPDoc, `
var marker = new Error("policy says no");
trustedTypes.createPolicy("default", {
  createHTML: function (s) { return s; },
  createParserOptions: function (options) { if (options.runScripts) throw marker; return options; },
});
var detached = document.createElement("div");
var got2 = "no-throw";
try { detached.beforeHTMLUnsafe("x", { runScripts: true }); } catch (e) { got2 = e === marker ? "policy-error" : "other:" + e; }
console.log(got2);
var host = document.getElementById("x");
host.innerHTML = "<p>mid</p>";
var mid = host.firstChild;
var htmlCalls = 0;
var p = trustedTypes.createPolicy("maker", { createHTML: function (s) { return s; } });
mid.beforeHTMLUnsafe(p.createHTML("<b>before</b>"));
console.log(host.innerHTML);
`)
	checkTTLog(t, got,
		"log: policy-error",
		"log: <b>before</b><p>mid</p>",
	)
}
