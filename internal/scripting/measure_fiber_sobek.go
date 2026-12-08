//go:build asagao_js

package scripting

// MEASURE-569 (temporary, branch measure/mercari-fiber-569):
// Fiber-level instrumentation for Issue #569 (Mercari: the React
// Scheduler loop never converges and the root never commits).
//
// Enabled by ASAGAO_MEASURE_569=1. Two parts:
//
//  1. A prelude script (measure569Prelude) run before the page's
//     initial scripts. It installs window.__569 counters, the
//     __m* hooks the patched React chunk calls, a minimal React
//     DevTools hook (commit counting), and behavior-preserving
//     wrappers around geometry/observer/fetch APIs (candidate (ii)
//     census: which environment APIs the page actually exercises
//     while the loop spins).
//
//  2. Source patches to the react-dom chunk (the one containing
//     "pingCache"): hooks in handleThrow (um), getSuspendedThenable
//     (aA), the suspended-reason switch in renderRootConcurrent
//     (us), attachPingListener (uD), the ping callback (uA),
//     performUnitOfWork (u_), the settled-thenable retry (uw),
//     trackUsedThenable's pending throw (aR, i.e. use()), and the
//     lazy initializer's thenable throw (az).
//
// ASAGAO_MEASURE_569_FIRELOAD=1 additionally fires a load event on
// dynamically inserted script elements after they execute
// (candidate (i) experiment; browsers fire it, asagao does not).
// Measurement only; never merged to main.

import (
	"fmt"
	"os"
	"strings"
)

var measure569Enabled = os.Getenv("ASAGAO_MEASURE_569") == "1"
var measure569FireLoad = os.Getenv("ASAGAO_MEASURE_569_FIRELOAD") == "1"

func init() {
	if measure569Enabled {
		// Reuse the MessagePort / microtask counters and the
		// scheduler-chunk patch of the previous investigation.
		measureMPEnabled = true
	}
}

func measure569Log(format string, args ...any) {
	if !measure569Enabled {
		return
	}
	fmt.Fprintf(os.Stderr, "[measure-569] %s\n", fmt.Sprintf(format, args...))
}

// measure569PatchSource rewrites the react-dom chunk with the __m*
// hooks. A no-op for other scripts and unless enabled. Every
// replacement is verified; a miss is logged so anchor drift in a
// redeployed bundle is visible instead of silent.
func measure569PatchSource(name, src string) string {
	if !measure569Enabled || !strings.Contains(src, "pingCache") {
		return src
	}
	out := src
	for _, r := range measure569Replacements {
		if !strings.Contains(out, r.old) {
			measure569Log("patch MISS in %s: %.70q", name, r.old)
			continue
		}
		out = strings.Replace(out, r.old, r.new, 1)
	}
	measure569Log("patched react chunk in script %s (len %d)", name, len(out))
	return out
}

var measure569Replacements = []struct{ old, new string }{
	// handleThrow: classify the thrown value + the fiber that threw.
	{`function um(e,t){lp=null,Y.H=oT,`,
		`function um(e,t){lp=null,Y.H=oT,window.__mthrow&&window.__mthrow(t,sR),`},
	// getSuspendedThenable: the actual thenable behind a sentinel.
	{`var e=aD;return aD=null,e`,
		`var e=aD;window.__mthen&&window.__mthen(e);return aD=null,e`},
	// renderRootConcurrent suspended-reason switch.
	{`if(0!==sD&&null!==sR){t=sR;var l=sA;t:switch(sD){`,
		`if(0!==sD&&null!==sR){t=sR;var l=sA;window.__mreason&&window.__mreason(sD,sA,sR);t:switch(sD){`},
	// attachPingListener: a new (thenable, lane) pair is registered.
	{`e=uA.bind(null,e,t,n),t.then(e,e)`,
		`e=uA.bind(null,e,t,n),(window.__mping&&window.__mping(t),t.then(e,e))`},
	// The ping callback fired (the thenable settled).
	{`function uA(e,t,n){var r=e.pingCache;`,
		`function uA(e,t,n){window.__mpingfire&&window.__mpingfire(t);var r=e.pingCache;`},
	// performUnitOfWork: one unit of render work on fiber e.
	{`function u_(e){var t=ih(e.alternate,e,sU);`,
		`function u_(e){window.__munit&&window.__munit(e);var t=ih(e.alternate,e,sU);`},
	// Immediate retry of a fiber whose thenable already settled.
	{`function uw(e){var t=e,n=t.alternate;`,
		`function uw(e){window.__mretry&&window.__mretry(e);var t=e,n=t.alternate;`},
	// trackUsedThenable (use()): the pending throw point.
	{`throw aD=t,aT}`,
		`throw aD=t,(window.__muse&&window.__muse(t),aT)}`},
	// lazy initializer: _init threw a thenable (chunk / lazy payload).
	{`throw aD=e,aT;`,
		`throw aD=e,(window.__mlazy&&window.__mlazy(e),aT);`},
	// lazy initializer entry: identify the payload being resolved.
	{`function az(e){try{return(0,e._init)(e._payload)}`,
		`function az(e){window.__mpayload&&window.__mpayload(e);try{return(0,e._init)(e._payload)}`},
	// Root scheduling funnel: who keeps re-scheduling the root?
	{`function uQ(e){e!==uB&&null===e.next`,
		`function uQ(e){window.__msched&&window.__msched();e!==uB&&null===e.next`},
}

// measure569FlightReplacements patch the React Flight client, which
// ships inside the Next.js router chunk (gated on "resolved_model",
// a string the react-dom chunk does not contain).
var measure569FlightReplacements = []struct{ old, new string }{
	// getChunk: tag every chunk with the row id it waits for.
	{`,r.set(t,n)),n}`,
		`,r.set(t,n)),window.__mtagchunk?window.__mtagchunk(n,t):n}`},
	// resolveModelChunk: a chunk's model row arrived.
	{`function U(e,t,r){if("pending"!==t.status&&"pending_weak"!==t.status)`,
		`function U(e,t,r){window.__mresolve&&window.__mresolve(t,r);if("pending"!==t.status&&"pending_weak"!==t.status)`},
	// resolveModuleChunk: a client-reference row arrived.
	{`function k(e,t,r){if("pending"===t.status||"pending_weak"===t.status||"blocked"===t.status)`,
		`function k(e,t,r){window.__mmodresolve&&window.__mmodresolve(t,r);if("pending"===t.status||"pending_weak"===t.status||"blocked"===t.status)`},
	// Stream reader: log every completed row dispatch (id, tag).
	{`}(e,u,i,p,g,y),s=_,3===d&&s++,y=i=p=d=0,g.length=0`,
		`}(e,u,i,p,g,y),window.__mrow&&window.__mrow(i,p),s=_,3===d&&s++,y=i=p=d=0,g.length=0`},
	// Stream reader: log every read() delivery.
	{`o.read().then(function t(i){var c=i.value;if(i.done)return r();`,
		`o.read().then(function t(i){var c=i.value;window.__mread&&window.__mread(i.done,c?c.length:-1);if(i.done)return r();`},
	// Stream reader: log a reader-side fatal error (closeWithError).
	{`function ev(e,t,r){function n(t){B(e,t)}`,
		`function ev(e,t,r){function n(t){window.__mreaderr&&window.__mreaderr(t);B(e,t)}`},
}

// measure569PatchFlightSource rewrites the flight-client chunk with
// the chunk-id hooks. A no-op for other scripts and unless enabled.
func measure569PatchFlightSource(name, src string) string {
	if !measure569Enabled || !strings.Contains(src, "resolved_model") {
		return src
	}
	out := src
	for _, r := range measure569FlightReplacements {
		if !strings.Contains(out, r.old) {
			measure569Log("flight patch MISS in %s: %.70q", name, r.old)
			continue
		}
		out = strings.Replace(out, r.old, r.new, 1)
	}
	measure569Log("patched flight chunk in script %s (len %d)", name, len(out))
	return out
}

const measure569Prelude = `
(function(){
if (window.__569) return;
var S = {
  units:0, unitHist:{},
  throws:0, throwCls:{}, throwFiber:{},
  thenGets:0, thenIds:{},
  reasons:0, reasonHist:{}, reasonFiber:{},
  pingAttach:0, pingIds:{},
  pingFire:0, pingFireIds:{},
  retries:0, retryHist:{},
  usePend:0, useIds:{},
  lazyPend:0, lazyIds:{},
  commits:0,
  api:{}, mmQueries:{}, fetchHist:{}, xhrHist:{}, inserts:[],
  dumps:0
};
window.__569 = S;
var wm = (typeof WeakMap !== "undefined") ? new WeakMap() : null;
var nameCache = (typeof WeakMap !== "undefined") ? new WeakMap() : null;
var nextId = 1;
function tid(t){
  if (!wm || (typeof t !== "object" && typeof t !== "function") || t === null) return 0;
  var id = wm.get(t);
  if (!id){ id = nextId++; wm.set(t, id); }
  return id;
}
function tdesc(t){
  if (t === null) return "null";
  var ty = typeof t;
  if (ty !== "object" && ty !== "function") return ty+":"+String(t).slice(0,40);
  var parts = [];
  if (typeof Promise !== "undefined" && t instanceof Promise) parts.push("Promise");
  else if (typeof t.then === "function") parts.push("thenable");
  if ("status" in t) parts.push("status="+String(t.status));
  if (t instanceof Error) parts.push("Error:"+String(t.message||"").slice(0,90));
  return parts.join(" ") || ty;
}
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
    if (nameCache){ var c = nameCache.get(f); if (c) return c; }
    var n = nm(f.type) || nm(f.elementType) || ("tag"+f.tag);
    if (nameCache) nameCache.set(f, n);
    return n;
  }catch(e){ return "err"; }
}
function topHist(h, n){
  var arr = [];
  for (var k in h) arr.push([k, h[k]]);
  arr.sort(function(a,b){ return b[1]-a[1]; });
  var out = [];
  for (var i = 0; i < arr.length && i < n; i++) out.push(arr[i][0]+"="+arr[i][1]);
  return out.join(", ");
}
function stackStr(){
  try{
    var st = (new Error()).stack;
    if (!st) return "(no stack)";
    return String(st).split("\n").slice(1, 13).join(" <- ");
  }catch(e){ return "(stack err)"; }
}
window.__569dump = function(tag){
  try{
    S.dumps++;
    var els = -1, mainKids = -1;
    try{ els = document.getElementsByTagName("*").length; var m = document.querySelector("main"); mainKids = m ? m.childElementCount : -1; }catch(e){}
    console.log("M569-DUMP["+tag+"] units="+S.units+" throws="+S.throws+" throwCls="+JSON.stringify(S.throwCls)
      +" reasons="+S.reasons+" reasonHist="+JSON.stringify(S.reasonHist)
      +" pingAttach="+S.pingAttach+" pingFire="+S.pingFire+" retries="+S.retries
      +" usePend="+S.usePend+" lazyPend="+S.lazyPend+" thenGets="+S.thenGets+" commits="+S.commits
      +" sched="+(S.sched||0)+" payloadCalls="+(S.payloadCalls||0)
      +" els="+els+" mainKids="+mainKids);
    console.log("M569-TOP units: "+topHist(S.unitHist, 12));
    console.log("M569-TOP retry: "+topHist(S.retryHist, 8)+" | throwFiber: "+topHist(S.throwFiber, 8)+" | reasonFiber: "+topHist(S.reasonFiber, 8));
    console.log("M569-TOP thenGets: "+topHist(S.thenIds, 8)+" | pingIds: "+topHist(S.pingIds, 8)+" | pingFireIds: "+topHist(S.pingFireIds, 8));
    console.log("M569-API "+JSON.stringify(S.api)+" mm="+JSON.stringify(S.mmQueries));
    console.log("M569-NET fetchTop: "+topHist(S.fetchHist, 8)+" | xhrTop: "+topHist(S.xhrHist, 5)+" | inserts="+JSON.stringify(S.inserts.slice(0,20)));
    try{
      var unres = [];
      for (var cid in S.chunkReq) if (!S.chunkRes[cid]) unres.push(cid+"(x"+S.chunkReq[cid]+")");
      console.log("M569-CHUNKS readyState="+document.readyState+" requested="+Object.keys(S.chunkReq).length+" resolved="+Object.keys(S.chunkRes).length+" unresolved="+unres.slice(0,30).join(","));
      console.log("M569-ROWS reads="+S.reads+" readBytes="+S.readBytes+" rows="+S.rows.length+" last="+S.rows.slice(-12).join(","));
    }catch(e){}
  }catch(e){}
};
window.__munit = function(f){
  S.units++;
  var n = fname(f);
  S.unitHist[n] = (S.unitHist[n]||0)+1;
  if (S.units % 50000 === 0) window.__569dump("units"+S.units);
};
window.__mthrow = function(t, f){
  S.throws++;
  var cls;
  if (t !== null && (typeof t === "object" || typeof t === "function") && typeof t.then === "function") cls = "thenable";
  else if (t instanceof Error){
    var m = /#(\d+)/.exec(t.message||"");
    cls = m ? ("err#"+m[1]) : "error";
  }
  else cls = typeof t;
  S.throwCls[cls] = (S.throwCls[cls]||0)+1;
  var fn = fname(f);
  var key = cls+" @ "+fn;
  S.throwFiber[key] = (S.throwFiber[key]||0)+1;
  if (S.throws <= 10 || S.throws % 2000 === 0)
    console.log("M569-THROW #"+S.throws+" cls="+cls+" fiber="+fn+" val="+tdesc(t));
};
window.__mthen = function(t){
  S.thenGets++;
  var id = tid(t);
  S.thenIds[id] = (S.thenIds[id]||0)+1;
  if (S.thenIds[id] === 1)
    console.log("M569-THEN new id="+id+" "+tdesc(t));
  if (S.thenGets % 1000 === 0)
    console.log("M569-THENGETS "+S.thenGets+" distinct="+Object.keys(S.thenIds).length+" top: "+topHist(S.thenIds, 6));
};
window.__mreason = function(d, t, f){
  S.reasons++;
  S.reasonHist[d] = (S.reasonHist[d]||0)+1;
  var fn = fname(f);
  var key = d+" @ "+fn;
  S.reasonFiber[key] = (S.reasonFiber[key]||0)+1;
  if (S.reasons <= 10 || S.reasons % 1000 === 0)
    console.log("M569-REASON #"+S.reasons+" sD="+d+" fiber="+fn+" thenable="+(t ? ("id="+tid(t)+" "+tdesc(t)) : "null"));
};
window.__mping = function(t){
  S.pingAttach++;
  var id = tid(t);
  if (!(id in S.pingIds)){
    S.pingIds[id] = 0;
    console.log("M569-PING new thenable id="+id+" "+tdesc(t));
  }
  S.pingIds[id]++;
};
window.__mpingfire = function(t){
  S.pingFire++;
  var id = tid(t);
  S.pingFireIds[id] = (S.pingFireIds[id]||0)+1;
  if (S.pingFire % 2000 === 0) window.__569dump("pingfire"+S.pingFire);
};
window.__mretry = function(f){
  S.retries++;
  var n = fname(f);
  S.retryHist[n] = (S.retryHist[n]||0)+1;
};
window.__muse = function(t){
  S.usePend++;
  var id = tid(t);
  S.useIds[id] = (S.useIds[id]||0)+1;
  if (S.usePend <= 15 || S.usePend % 1000 === 0)
    console.log("M569-USE #"+S.usePend+" id="+id+" "+tdesc(t)+" stack= "+stackStr());
};
window.__mlazy = function(t){
  S.lazyPend++;
  var id = tid(t);
  S.lazyIds[id] = (S.lazyIds[id]||0)+1;
  if (S.lazyPend <= 15 || S.lazyPend % 1000 === 0)
    console.log("M569-LAZY #"+S.lazyPend+" id="+id+" "+tdesc(t)+" ownProps="+(function(){try{return Object.getOwnPropertyNames(t).join(",")}catch(e){return "err"}}())+" tag="+(t&&t.tag)+" stack= "+stackStr());
};
window.__mpayload = function(e){
  S.payloadCalls = (S.payloadCalls||0)+1;
  var n = S.payloadCalls;
  if (n <= 3 || n % 1000 === 1){
    try{
      var p = e && e._payload;
      var d = "M569-PAYLOAD #"+n+" typeKeys="+(e?Object.keys(e).join(","):"null");
      if (p && typeof p === "object")
        d += " pKeys="+Object.keys(p).join(",")+" pStatus="+p._status+" pResultType="+(typeof p._result)+" chunkStatus="+p.status+" chunkId="+p.__569id+" chunkResolved="+!!p.__569resolved;
      else d += " pType="+(typeof p);
      d += " initSrc="+String(e && e._init).slice(0,220);
      console.log(d);
    }catch(err){ console.log("M569-PAYLOAD err "+err); }
  }
};
window.__msched = function(){
  S.sched = (S.sched||0)+1;
  var n = S.sched;
  if (n <= 6 || n % 1000 === 1){
    try{ console.log("M569-SCHED #"+n+" "+String(new Error().stack||"").replace(/\n/g," <- ").slice(0,420)); }catch(e){}
  }
};
S.chunkReq = {};
S.chunkRes = {};
window.__mtagchunk = function(chunk, id){
  try{ chunk.__569id = id; S.chunkReq[id] = (S.chunkReq[id]||0)+1; }catch(e){}
  return chunk;
};
window.__mresolve = function(chunk, model){
  try{
    var id = chunk.__569id;
    if (id !== undefined && !S.chunkRes[id]){
      S.chunkRes[id] = String(model).slice(0, 80);
      console.log("M569-CHUNKRES id="+id+" model="+String(model).slice(0,120));
    }
    chunk.__569resolved = true;
  }catch(e){}
};
window.__mmodresolve = function(chunk, ref){
  try{
    var id = chunk.__569id;
    console.log("M569-CHUNKMOD id="+id+" ref="+String(JSON.stringify(ref)).slice(0,160));
    chunk.__569resolved = true;
    if (id !== undefined) S.chunkRes[id] = "module:"+String(JSON.stringify(ref)).slice(0,60);
  }catch(e){}
};
try{
  document.addEventListener("DOMContentLoaded", function(){ console.log("M569-DCL fired readyState="+document.readyState); });
}catch(e){}
S.rows = [];
S.reads = 0;
S.readBytes = 0;
window.__mrow = function(id, tag){
  S.rows.push(id+":"+(tag||0));
  if (S.rows.length <= 40 || id === 11) console.log("M569-ROW #"+S.rows.length+" id="+id+" tag="+(tag||0));
};
window.__mread = function(done, len){
  S.reads++;
  if (len > 0) S.readBytes += len;
  if (S.reads <= 30) console.log("M569-READ #"+S.reads+" done="+done+" len="+len+" totalBytes="+S.readBytes);
};
window.__mreaderr = function(e){ console.log("M569-READERR "+(e&&e.message||e)); };
try{
  if (!window.__REACT_DEVTOOLS_GLOBAL_HOOK__){
    var hook = {
      renderers: new Map(),
      supportsFiber: true,
      supportsFlight: true,
      inject: function(r){ var id = hook.renderers.size + 1; hook.renderers.set(id, r); return id; },
      onScheduleFiberRoot: function(){},
      onCommitFiberRoot: function(id, root){
        S.commits++;
        if (S.commits <= 8 || S.commits % 500 === 0){
          var info = "";
          try{ var fw = root.current && root.current.alternate; info = " finishedWork=" + (fw ? fname(fw) : "?"); }catch(e){}
          console.log("M569-COMMIT #"+S.commits+info);
        }
      },
      onCommitFiberUnmount: function(){},
      onPostCommitFiberRoot: function(){},
      getFiberRoots: function(){ return new Set(); },
      checkDCE: function(){}
    };
    window.__REACT_DEVTOOLS_GLOBAL_HOOK__ = hook;
  }
}catch(e){}
function count(key){ S.api[key] = (S.api[key]||0)+1; }
try{
  if (typeof Element !== "undefined" && Element.prototype && Element.prototype.getBoundingClientRect){
    var og = Element.prototype.getBoundingClientRect;
    Element.prototype.getBoundingClientRect = function(){ count("gBCR"); return og.apply(this, arguments); };
  }
}catch(e){}
try{
  if (window.getComputedStyle){
    var oc = window.getComputedStyle;
    window.getComputedStyle = function(){ count("gCS"); return oc.apply(this, arguments); };
  }
}catch(e){}
try{
  if (window.matchMedia){
    var om = window.matchMedia;
    window.matchMedia = function(q){ count("matchMedia"); S.mmQueries[q] = (S.mmQueries[q]||0)+1; return om.apply(this, arguments); };
  }
}catch(e){}
function wrapObserver(name, cbKey){
  try{
    var O = window[name];
    if (!O) return;
    var W = function(cb){
      count(name+"Ctor");
      var wrapped = function(a, b){ count(cbKey); return cb(a, b); };
      return new O(wrapped);
    };
    W.prototype = O.prototype;
    window[name] = W;
  }catch(e){}
}
wrapObserver("ResizeObserver", "ROcb");
wrapObserver("IntersectionObserver", "IOcb");
wrapObserver("MutationObserver", "MOcb");
try{
  if (window.fetch){
    var of = window.fetch;
    window.fetch = function(input){
      try{ var u = (typeof input === "string") ? input : ((input && input.url) || "?"); u = String(u).split("?")[0].slice(-70); S.fetchHist[u] = (S.fetchHist[u]||0)+1; }catch(e){}
      return of.apply(this, arguments);
    };
  }
}catch(e){}
try{
  if (typeof XMLHttpRequest !== "undefined" && XMLHttpRequest.prototype && XMLHttpRequest.prototype.open){
    var oo = XMLHttpRequest.prototype.open;
    XMLHttpRequest.prototype.open = function(m, u){ try{ var k = m+" "+String(u).split("?")[0].slice(-70); S.xhrHist[k] = (S.xhrHist[k]||0)+1; }catch(e){} return oo.apply(this, arguments); };
  }
}catch(e){}
try{
  if (typeof Node !== "undefined" && Node.prototype && Node.prototype.appendChild){
    var oa = Node.prototype.appendChild;
    Node.prototype.appendChild = function(child){
      try{
        if (child && (child.nodeName === "SCRIPT" || child.nodeName === "LINK")){
          S.inserts.push(child.nodeName+" "+(child.src || child.href || ""));
          if (S.inserts.length <= 40) console.log("M569-INSERT "+child.nodeName+" "+(child.src || child.href || ""));
        }
      }catch(e){}
      return oa.apply(this, arguments);
    };
  }
}catch(e){}
})();
`
