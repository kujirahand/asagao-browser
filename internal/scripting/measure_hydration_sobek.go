//go:build asagao_js

package scripting

// MEASURE-569C (temporary, branch measure/mercari-hydration-569c):
// Third-stage instrumentation for Issue #569. After PR #577 the
// MessagePort deadlock is gone, but Mercari still renders only the
// shell: React throws error #519 (hydration mismatch) once, falls
// back to a client re-render, and during that render
// "Cannot read property 'bind' of undefined or null" is thrown twice
// and scheduling stops with zero commits.
//
// Enabled by ASAGAO_MEASURE_569C=1 (implies the 569 fiber
// instrumentation). Two parts:
//
//  1. Source patches to the react-dom chunk (gated on "pingCache"):
//     hooks at throwOnHydrationMismatch (r1) itself and at every
//     call site that can raise it (property/textContent diff,
//     host-element claim, text claim, text-node value diff,
//     Suspense-boundary claim, useFormState F-marker search, and
//     the r4 claim-advance check). Each hook logs the fiber, the
//     hydration cursor node (rX) and related values so the exact
//     mismatching node is visible.
//
//  2. A .bind( receiver guard applied to every page script: each
//     `EXPR.bind(` is rewritten to `(window.__mbc?__mbc(EXPR,site):EXPR).bind(`
//     so a null/undefined receiver is logged with its source site
//     and the current fiber path before the TypeError is thrown.
//     Plus a prelude that wraps __munit/__mthrow to record fiber
//     component paths for thrown errors, and periodic dumps.
//
// Measurement only; never merged to main.

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var measure569CEnabled = os.Getenv("ASAGAO_MEASURE_569C") == "1"

func init() {
	if measure569CEnabled {
		measure569Enabled = true
		measureMPEnabled = true
	}
}

func measure569CLog(format string, args ...any) {
	if !measure569CEnabled {
		return
	}
	fmt.Fprintf(os.Stderr, "[measure-569c] %s\n", fmt.Sprintf(format, args...))
}

// measure569CHydrationReplacements patch the react-dom chunk at the
// hydration-mismatch throw sites. Anchors were extracted from the
// deployed chunk (390,177 bytes, contains "pingCache"); a miss or a
// non-unique anchor is logged, never silent.
var measure569CHydrationReplacements = []struct{ old, new string }{
	// throwOnHydrationMismatch (r1) entry: log fiber, cursor, parent.
	{`function r1(e){var t=Error(s(418,`,
		`function r1(e){window.__mhyd519&&window.__mhyd519(e,arguments[1],rX,rG,rZ);var t=Error(s(418,`},
	// diffHydratedProperties (r2): the single-text-child textContent check failed.
	{`t||r1(e,!0)}function r3(e){`,
		`t||(window.__mhydtext&&window.__mhydtext(e),r1(e,!0))}function r3(e){`},
	// r4 claim-advance: a fiber that expects a hydratable node found
	// the cursor already past it.
	{`t&&rX&&r1(e),r3(e)`,
		`t&&rX&&(window.__mhydr4&&window.__mhydr4(e,rX),r1(e)),r3(e)`},
	// useFormState hydration: the F/F! comment marker was not found.
	{`break e}}r1(r)}r=!1}`,
		`break e}}(window.__mhydform&&window.__mhydform(r,rX),r1(r))}r=!1}`},
	// Suspense boundary claim (beginWork case 13 via it()): no
	// boundary comment instance found at the cursor.
	{`null===e)throw r1(t);return c9(e)?t.lanes=32`,
		`null===e)throw (window.__mhydsusp&&window.__mhydsusp(t,rX),r1(t));return c9(e)?t.lanes=32`},
	// Activity/Suspense claim (case 31): same, other call shape.
	{`null===i)throw r1(u);return u.lanes=0x20000000`,
		`null===i)throw (window.__mhydsusp&&window.__mhydsusp(u,rX),r1(u));return u.lanes=0x20000000`},
	// Host component claim: no matching element at the cursor.
	{`a=!1),a||r1(t)),es(t)`,
		`a=!1),a||(window.__mhydhost&&window.__mhydhost(t,rX),r1(t))),es(t)`},
	// Host text claim: no text node at the cursor.
	{`e=!1),e||r1(t)),null;case 13:`,
		`e=!1),e||(window.__mhydtextclaim&&window.__mhydtextclaim(t,rX),r1(t))),null;case 13:`},
	// Text node value diff (completeWork case 6).
	{`||r1(t,!0)}else(e=cv(e).createTextNode(r))`,
		`||(window.__mhydtextnode&&window.__mhydtextnode(t),r1(t,!0))}else(e=cv(e).createTextNode(r))`},
}

var measure569CBindRe = regexp.MustCompile(`([A-Za-z_$][A-Za-z0-9_$]*(?:\.[A-Za-z_$][A-Za-z0-9_$]*)*)\.bind\(`)

// measure569CPatchSource applies the hydration hooks (react chunk)
// and the .bind receiver guard (all scripts).
func measure569CPatchSource(name, src string) string {
	if !measure569CEnabled {
		return src
	}
	if dir := os.Getenv("ASAGAO_MEASURE_SRCDIR"); dir != "" {
		short := name
		if i := strings.LastIndex(short, "/"); i >= 0 {
			short = short[i+1:]
		}
		_ = os.WriteFile(dir+"/"+short, []byte(src), 0o644)
	}
	out := src
	if strings.Contains(out, "pingCache") {
		for _, r := range measure569CHydrationReplacements {
			n := strings.Count(out, r.old)
			if n != 1 {
				measure569CLog("hydration patch anchor count=%d in %s: %.60q", n, name, r.old)
				continue
			}
			out = strings.Replace(out, r.old, r.new, 1)
		}
		measure569CLog("hydration hooks installed in %s", name)
	}
	if strings.Contains(out, ".bind(") {
		short := name
		if i := strings.LastIndex(short, "/"); i >= 0 {
			short = short[i+1:]
		}
		// Rewrite only matches whose receiver is a complete
		// expression: a match immediately preceded by '.', ')' or
		// ']' is the tail of a longer member expression (e.g.
		// e.r(534930).createFoo.bind() and wrapping the tail would
		// corrupt the syntax, so skip those.
		locs := measure569CBindRe.FindAllStringSubmatchIndex(out, -1)
		var b strings.Builder
		last := 0
		idx := 0
		for _, loc := range locs {
			start, end := loc[0], loc[1]
			if start > 0 {
				switch out[start-1] {
				case '.', ')', ']':
					continue
				}
			}
			recv := out[loc[2]:loc[3]]
			site := fmt.Sprintf("%s#%d", short, idx)
			idx++
			b.WriteString(out[last:start])
			fmt.Fprintf(&b, "(window.__mbc?window.__mbc(%s,%q):%s).bind(", recv, site, recv)
			last = end
		}
		if idx > 0 {
			b.WriteString(out[last:])
			out = b.String()
			measure569CLog("bind guard: %d sites in %s", idx, name)
		}
	}
	return out
}

const measure569CPrelude = `
(function(){
if (window.__569C) return;
try{
  // MEASURE-569C experiment: minimal Intl stub (asagao/Sobek has
  // no Intl at all). Formatting is approximate (plain String()),
  // only meant to test whether page code can proceed past it.
  if (typeof window.Intl === "undefined"){
    var loc = "ja-JP";
    function fmtCtor(kind){
      var F = function(locales, options){
        if (!(this instanceof F)) return new F(locales, options);
        this.__kind = kind; this.__loc = locales || loc; this.__opts = options || {};
      };
      F.prototype.resolvedOptions = function(){ return { locale: loc }; };
      F.prototype.format = function(v){
        if (this.__kind === "date") { try { return new Date(v).toString(); } catch(e){ return String(v); } }
        if (this.__kind === "relative") return String(v);
        if (this.__kind === "list") { try { return Array.prototype.join.call(v, ", "); } catch(e){ return String(v); } }
        if (this.__kind === "display") return String(v);
        return String(v);
      };
      F.prototype.formatToParts = function(v){ return [{ type: "integer", value: this.format(v) }]; };
      F.prototype.formatRange = function(a, b){ return this.format(a) + " - " + this.format(b); };
      F.prototype.select = function(){ return "other"; };
      F.supportedLocalesOf = function(l){ return [].concat(l || []); };
      return F;
    }
    var IntlStub = {
      DateTimeFormat: fmtCtor("date"),
      NumberFormat: fmtCtor("number"),
      RelativeTimeFormat: fmtCtor("relative"),
      ListFormat: fmtCtor("list"),
      DisplayNames: fmtCtor("display"),
      PluralRules: fmtCtor("plural"),
      Collator: function(){ return { compare: function(a, b){ return String(a) < String(b) ? -1 : String(a) > String(b) ? 1 : 0; }, resolvedOptions: function(){ return { locale: loc }; } }; },
      Segmenter: function(){ this.segment = function(s){ return [{ segment: String(s), index: 0, isWordLike: true }]; }; },
      getCanonicalLocales: function(l){ return [].concat(l || []); },
      supportedValuesOf: function(){ return []; }
    };
    IntlStub.PluralRules.prototype = IntlStub.PluralRules.prototype || {};
    window.Intl = IntlStub;
    console.log("M569C-INTL stub installed");
  }
}catch(e){ console.log("M569C-INTL stub failed "+e); }
try{
  // MEASURE-569C experiment: asagao's console has only
  // log/info/warn/error. Fill in the standard methods browsers
  // always provide, to test whether the 'bind' TypeErrors come
  // from libraries copying console.debug & friends.
  if (window.console){
    ["debug","trace","dir","dirxml","table","assert","count","countReset","time","timeEnd","timeLog","group","groupEnd","groupCollapsed","clear","profile","profileEnd"].forEach(function(k){
      if (typeof window.console[k] !== "function") window.console[k] = window.console.log || function(){};
    });
    console.log("M569C-CONSOLE augmented debug="+typeof window.console.debug+" trace="+typeof window.console.trace);
  }
}catch(e){}
var S = { bindChecks:0, bindNull:[], hyd:{}, throwErr:{}, lastFiber:null, dumps:0 };
window.__569C = S;
function nm(x){
  if (!x) return null;
  if (typeof x === "string") return "<"+x+">";
  if (typeof x === "function") return x.name || "anon-fn";
  if (typeof x === "object"){
    if (x.displayName) return String(x.displayName);
    if (x.render) return "fwd:"+((x.render && x.render.name) || "anon");
    if (x.type) return nm(x.type);
    if (x.$$typeof) return "special";
  }
  return null;
}
function fname(f){
  try{
    if (!f) return "?";
    return nm(f.type) || nm(f.elementType) || ("tag"+f.tag);
  }catch(e){ return "err"; }
}
function fiberPath(f){
  var parts = [];
  try{
    var cur = f, depth = 0;
    while (cur && depth < 18){
      parts.push(fname(cur));
      cur = cur.return;
      depth++;
    }
  }catch(e){}
  return parts.join(" < ");
}
function nodeDesc(n){
  if (!n) return null;
  try{
    var d = { nt: n.nodeType, name: n.nodeName };
    if (n.nodeType === 3 || n.nodeType === 8)
      d.data = String(n.data !== undefined && n.data !== null ? n.data : n.nodeValue).slice(0, 90);
    if (n.nodeType === 1){
      d.html = String(n.outerHTML || "").slice(0, 220);
      try{ d.parent = n.parentNode ? n.parentNode.nodeName : null; }catch(e){}
      try{ d.prev = n.previousSibling ? (n.previousSibling.nodeName + ":" + String(n.previousSibling.data || n.previousSibling.nodeValue || "").slice(0,30)) : null; }catch(e){}
      try{ d.next = n.nextSibling ? (n.nextSibling.nodeName + ":" + String(n.nextSibling.data || n.nextSibling.nodeValue || "").slice(0,30)) : null; }catch(e){}
    }
    return d;
  }catch(e){ return { err: String(e) }; }
}
function hydLog(kind, extra){
  S.hyd[kind] = (S.hyd[kind]||0)+1;
  console.log("M569C-HYD["+kind+"] "+extra);
}
window.__mhyd519 = function(fiber, isText, rX, rG, rZ){
  hydLog("519", "isText="+isText+" rZ="+rZ
    +" fiber="+fname(fiber)+" tag="+(fiber&&fiber.tag)
    +" path="+fiberPath(fiber)
    +" cursor="+JSON.stringify(nodeDesc(rX))
    +" stateNode="+JSON.stringify(nodeDesc(fiber&&fiber.stateNode)));
};
window.__mhydtext = function(fiber){
  var sn = fiber && fiber.stateNode;
  var exp = fiber && fiber.memoizedProps && fiber.memoizedProps.children;
  hydLog("textContent", "fiber="+fname(fiber)
    +" elem="+JSON.stringify(nodeDesc(sn))
    +" domText="+JSON.stringify(sn ? String(sn.textContent).slice(0,120) : null)
    +" expected="+JSON.stringify(String(exp).slice(0,120)));
};
window.__mhydtextnode = function(fiber){
  var sn = fiber && fiber.stateNode;
  hydLog("textNodeValue", "fiber="+fname(fiber)
    +" domValue="+JSON.stringify(sn ? String(sn.nodeValue).slice(0,120) : null)
    +" expected="+JSON.stringify(String(fiber&&fiber.memoizedProps).slice(0,120))
    +" node="+JSON.stringify(nodeDesc(sn)));
};
window.__mhydhost = function(fiber, rX){
  hydLog("hostClaim", "type="+fname(fiber)+" tag="+(fiber&&fiber.tag)
    +" path="+fiberPath(fiber)
    +" cursor="+JSON.stringify(nodeDesc(rX)));
};
window.__mhydtextclaim = function(fiber, rX){
  hydLog("textClaim", "expected="+JSON.stringify(String(fiber&&fiber.pendingProps).slice(0,90))
    +" cursor="+JSON.stringify(nodeDesc(rX))
    +" path="+fiberPath(fiber));
};
window.__mhydsusp = function(fiber, rX){
  hydLog("suspClaim", "fiber="+fname(fiber)+" tag="+(fiber&&fiber.tag)
    +" path="+fiberPath(fiber)
    +" cursor="+JSON.stringify(nodeDesc(rX)));
};
window.__mhydform = function(fiber, rX){
  hydLog("formMarker", "fiber="+fname(fiber)
    +" path="+fiberPath(fiber)
    +" cursor="+JSON.stringify(nodeDesc(rX)));
};
window.__mhydr4 = function(fiber, rX){
  hydLog("r4", "fiber="+fname(fiber)+" tag="+(fiber&&fiber.tag)+" type="+fname(fiber)
    +" path="+fiberPath(fiber)
    +" cursor="+JSON.stringify(nodeDesc(rX)));
};
window.__mbc = function(recv, site){
  S.bindChecks++;
  if (recv === null || recv === undefined){
    var rec = { site: site, recv: String(recv), path: S.lastFiber ? fiberPath(S.lastFiber) : "?" };
    S.bindNull.push(rec);
    console.log("M569C-BINDNULL "+JSON.stringify(rec));
  }
  return recv;
};
try{
  var omu = window.__munit;
  if (omu) window.__munit = function(f){ S.lastFiber = f; return omu(f); };
}catch(e){}
try{
  var omt = window.__mthrow;
  if (omt) window.__mthrow = function(v, f){
    try{
      if (v instanceof Error){
        var key = String(v.message).slice(0, 80);
        S.throwErr[key] = (S.throwErr[key]||0)+1;
        if (S.throwErr[key] <= 3)
          console.log("M569C-THROWERR msg="+JSON.stringify(key)+" fiber="+fname(f)+" path="+fiberPath(f));
      }
    }catch(e){}
    return omt(v, f);
  };
}catch(e){}
window.__569cdump = function(tag){
  try{
    S.dumps++;
    console.log("M569C-DUMP["+tag+"] bindChecks="+S.bindChecks+" bindNull="+JSON.stringify(S.bindNull)
      +" hyd="+JSON.stringify(S.hyd)+" throwErr="+JSON.stringify(S.throwErr));
  }catch(e){}
};
try{
  [400, 1600, 4000, 9000].forEach(function(ms){
    setTimeout(function(){
      try{ window.__569dump && window.__569dump("c"+ms); }catch(e){}
      try{ window.__569cdump("c"+ms); }catch(e){}
    }, ms);
  });
}catch(e){}
})();
`
