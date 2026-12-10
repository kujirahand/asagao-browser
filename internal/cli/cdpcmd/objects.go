package cdpcmd

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/kujirahand/asagao-browser/internal/driver"
)

// The page API carries results as JSON, so a real page object cannot
// travel to Go. Instead the page realm keeps a registry of objects and
// Go only sees small JSON markers describing them; the marker's
// objectId is the registry key. The bridge below is installed once per
// document generation.

const (
	promisePollInterval = 25 * time.Millisecond
	promiseSettleLimit  = 30 * time.Second
)

// bridgeSource is a function body that defines the bridge functions on
// globalThis. __ASAGAO_PREFIX__ is replaced with a per-install random
// token so objectIds never collide across documents.
const bridgeSource = `
var reg = {}, slots = {}, seq = 0;
var PREFIX = '__ASAGAO_PREFIX__';
function staleError() {
  var e = new Error('Could not find object with given id');
  e.__asagaoStale = true;
  return e;
}
function guard(f) {
  try { return f(); }
  catch (e) {
    if (e && e.__asagaoStale === true) return {kind: 'stale'};
    throw e;
  }
}
function describe(v, rv) {
  if (v === null) return {kind: 'null'};
  if (v === undefined) return {kind: 'undefined'};
  var t = typeof v;
  if (t === 'number') {
    if (v !== v) return {kind: 'unserializable', type: 'number', unserializableValue: 'NaN', description: 'NaN'};
    if (v === Infinity) return {kind: 'unserializable', type: 'number', unserializableValue: 'Infinity', description: 'Infinity'};
    if (v === -Infinity) return {kind: 'unserializable', type: 'number', unserializableValue: '-Infinity', description: '-Infinity'};
    if (v === 0 && 1 / v < 0) return {kind: 'unserializable', type: 'number', unserializableValue: '-0', description: '-0'};
    return {kind: 'value', type: 'number', value: v};
  }
  if (t === 'boolean' || t === 'string') return {kind: 'value', type: t, value: v};
  if (t === 'bigint') {
    var s = v.toString() + 'n';
    return {kind: 'unserializable', type: 'bigint', unserializableValue: s, description: s};
  }
  var className = 'Object';
  if (t === 'function') className = 'Function';
  else if (Array.isArray(v)) className = 'Array';
  else {
    try { if (v.constructor && v.constructor.name) className = v.constructor.name; } catch (e) {}
  }
  var out = {kind: 'object', type: t, className: className, description: className};
  var isNode = false, nodeType = 0;
  try {
    if (typeof v.nodeType === 'number') { isNode = true; nodeType = v.nodeType; }
  } catch (e) {}
  if (isNode) {
    out.subtype = 'node';
    var desc = '';
    try {
      if (nodeType === 1 && v.tagName) desc = String(v.tagName).toLowerCase();
      else if (nodeType === 9) desc = '#document';
      else desc = String(v.nodeName).toLowerCase();
    } catch (e) {}
    out.description = desc || className;
  } else if (Array.isArray(v)) {
    out.subtype = 'array';
    out.description = 'Array(' + v.length + ')';
  }
  if (rv && !isNode) {
    try {
      var snap = JSON.stringify(v);
      if (snap !== undefined) {
        out.value = JSON.parse(snap);
        return out;
      }
    } catch (e) {}
  }
  var id = 'asagao-' + PREFIX + '-' + (++seq);
  reg[id] = v;
  out.objectId = id;
  return out;
}
function describeAsync(v, rv) {
  if (v && (typeof v === 'object' || typeof v === 'function') && typeof v.then === 'function') {
    var slot = 'slot-' + PREFIX + '-' + (++seq);
    slots[slot] = {state: 'pending'};
    v.then(function (val) {
      try { slots[slot] = {state: 'fulfilled', marker: describe(val, rv)}; }
      catch (e) { slots[slot] = {state: 'rejected', message: String(e && e.message || e)}; }
    }, function (e) {
      var msg;
      try { msg = e && e.stack ? String(e.stack) : String(e); } catch (e2) { msg = 'rejected'; }
      slots[slot] = {state: 'rejected', message: msg};
    });
    return {kind: 'promise', slot: slot};
  }
  return describe(v, rv);
}
function resolve(desc) {
  if (desc === null || desc === undefined) return undefined;
  if (desc.objectId) {
    if (!Object.prototype.hasOwnProperty.call(reg, desc.objectId)) throw staleError();
    return reg[desc.objectId];
  }
  if (desc.unserializableValue) {
    var u = desc.unserializableValue;
    if (u === 'NaN') return NaN;
    if (u === 'Infinity') return Infinity;
    if (u === '-Infinity') return -Infinity;
    if (u === '-0') return -0;
    if (u.charAt(u.length - 1) === 'n') {
      try { return BigInt(u.slice(0, -1)); } catch (e) { return undefined; }
    }
    return undefined;
  }
  if (!('value' in desc)) return undefined;
  return desc.value;
}
var indirectEval = eval;
function pin(name, fn) {
  Object.defineProperty(globalThis, name, {value: fn, writable: false, configurable: false});
}
pin('__asagaoCdpEval', function (src, awaitP, rv) {
  return guard(function () {
    var r = indirectEval(src);
    return awaitP ? describeAsync(r, rv) : describe(r, rv);
  });
});
pin('__asagaoCdpCall', function (decl, thisDesc, argDescs, awaitP, rv) {
  return guard(function () {
    var fn = indirectEval('(' + decl + '\n)');
    var self = thisDesc ? resolve(thisDesc) : undefined;
    var args = [];
    for (var i = 0; i < argDescs.length; i++) args.push(resolve(argDescs[i]));
    var r = fn.apply(self, args);
    return awaitP ? describeAsync(r, rv) : describe(r, rv);
  });
});
pin('__asagaoCdpPoll', function (slot) {
  var s = slots[slot];
  if (!s || s.state === 'pending') return {kind: 'pending'};
  delete slots[slot];
  if (s.state === 'fulfilled') return s.marker;
  return {kind: 'rejected', message: s.message};
});
pin('__asagaoCdpRelease', function (id) {
  delete reg[id];
  delete slots[id];
  return null;
});
return null;
`

const bridgeCheckSource = "return [typeof globalThis.__asagaoCdpEval, typeof globalThis.__asagaoCdpCall, " +
	"typeof globalThis.__asagaoCdpPoll, typeof globalThis.__asagaoCdpRelease].join(',')"

// ensureBridge installs the page-side bridge for the current document
// generation. Callers hold mu.
func (s *server) ensureBridge() *rpcError {
	d := s.getDriver()
	if d.Tab().Session() == nil {
		return newRPCError(codeServerError, "Cannot evaluate: no page is loaded")
	}
	gen := d.Tab().Gen()
	if s.bridgeReady && s.bridgeGen == gen {
		return nil
	}
	s.bridgePrefix = randomID()
	src := strings.Replace(bridgeSource, "__ASAGAO_PREFIX__", s.bridgePrefix, 1)
	if _, err := d.ExecuteScript(src); err != nil {
		return newRPCError(codeServerError, "cannot install the object bridge: %v", err)
	}
	v, err := d.ExecuteScript(bridgeCheckSource)
	if got, _ := v.(string); err != nil || got != "function,function,function,function" {
		return newRPCError(codeServerError, "cannot install the object bridge: the page redefined its globals")
	}
	s.bridgeGen = d.Tab().Gen()
	s.bridgeReady = true
	return nil
}

func jsonLiteral(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

// bridgeEval evaluates expr in the page and returns a Runtime.evaluate
// result. Callers hold mu.
func (s *server) bridgeEval(expr string, awaitPromise, returnByValue bool) (any, *rpcError) {
	if rerr := s.ensureBridge(); rerr != nil {
		return nil, rerr
	}
	src := "return globalThis.__asagaoCdpEval(" + jsonLiteral(expr) + "," + jsonLiteral(awaitPromise) + "," + jsonLiteral(returnByValue) + ")"
	return s.runMarker(src)
}

// bridgeCall calls the function declaration decl with this and the
// arguments described by thisDesc / argDescs (maps with objectId,
// unserializableValue or value; an empty map is undefined). Callers
// hold mu.
func (s *server) bridgeCall(decl string, thisDesc any, argDescs []map[string]any, awaitPromise, returnByValue bool) (any, *rpcError) {
	if rerr := s.ensureBridge(); rerr != nil {
		return nil, rerr
	}
	if argDescs == nil {
		argDescs = []map[string]any{}
	}
	src := "return globalThis.__asagaoCdpCall(" + jsonLiteral(decl) + "," + jsonLiteral(thisDesc) + "," +
		jsonLiteral(argDescs) + "," + jsonLiteral(awaitPromise) + "," + jsonLiteral(returnByValue) + ")"
	return s.runMarker(src)
}

// runMarker runs a bridge call, waits for a promise marker and converts
// the outcome to a CDP result.
func (s *server) runMarker(src string) (any, *rpcError) {
	v, err := s.getDriver().ExecuteScript(src)
	if err != nil {
		return s.scriptError(err)
	}
	m, _ := v.(map[string]any)
	if m == nil {
		m = map[string]any{"kind": "undefined"}
	}
	if m["kind"] == "stale" {
		return nil, newRPCError(codeServerError, "Could not find object with given id")
	}
	m, rerr := s.settleMarker(m)
	if rerr != nil {
		return nil, rerr
	}
	return markerResult(m), nil
}

// scriptError converts an ExecuteScript failure to a CDP result.
func (s *server) scriptError(err error) (any, *rpcError) {
	if driver.ErrorName(err) == driver.JavascriptError {
		return exceptionResult(err.Error()), nil
	}
	return nil, newRPCError(codeServerError, "%v", err)
}

// settleMarker polls a promise marker until it settles. Any other
// marker is returned as is.
func (s *server) settleMarker(m map[string]any) (map[string]any, *rpcError) {
	if m["kind"] != "promise" {
		return m, nil
	}
	slot, _ := m["slot"].(string)
	deadline := time.Now().Add(promiseSettleLimit)
	for {
		if s.getDriver().Tab().Gen() != s.bridgeGen {
			return nil, newRPCError(codeServerError, "Execution context was destroyed")
		}
		v, err := s.getDriver().ExecuteScript("return globalThis.__asagaoCdpPoll(" + jsonLiteral(slot) + ")")
		if err != nil {
			return nil, newRPCError(codeServerError, "%v", err)
		}
		pm, _ := v.(map[string]any)
		if pm == nil {
			return nil, newRPCError(codeServerError, "promise state was lost")
		}
		if pm["kind"] != "pending" {
			return pm, nil
		}
		if time.Now().After(deadline) {
			_, _ = s.getDriver().ExecuteScript("return globalThis.__asagaoCdpRelease(" + jsonLiteral(slot) + ")")
			return nil, newRPCError(codeServerError, "timed out waiting for promise to settle")
		}
		time.Sleep(promisePollInterval)
	}
}

// markerResult converts a bridge marker to a Runtime.evaluate /
// callFunctionOn result.
func markerResult(m map[string]any) map[string]any {
	str := func(k string) string { s, _ := m[k].(string); return s }
	switch str("kind") {
	case "value":
		return map[string]any{"result": remoteObject(m["value"])}
	case "null":
		return map[string]any{"result": map[string]any{"type": "object", "subtype": "null", "value": nil}}
	case "unserializable":
		return map[string]any{"result": map[string]any{
			"type":                str("type"),
			"unserializableValue": str("unserializableValue"),
			"description":         str("description"),
		}}
	case "object":
		obj := map[string]any{
			"type":        str("type"),
			"className":   str("className"),
			"description": str("description"),
		}
		if st := str("subtype"); st != "" {
			obj["subtype"] = st
		}
		if id := str("objectId"); id != "" {
			obj["objectId"] = id
		} else if snap, ok := m["value"]; ok {
			obj["value"] = snap
		}
		return map[string]any{"result": obj}
	case "rejected":
		return exceptionResult(str("message"))
	}
	return map[string]any{"result": map[string]any{"type": "undefined"}}
}

// releaseObject drops an object from the page registry, best effort.
// Callers hold mu.
func (s *server) releaseObject(id string) {
	if !s.bridgeReady || id == "" {
		return
	}
	d := s.getDriver()
	if d.Tab().Session() == nil || d.Tab().Gen() != s.bridgeGen {
		return
	}
	_, _ = d.ExecuteScript("return globalThis.__asagaoCdpRelease(" + jsonLiteral(id) + ")")
}

// validUnserializable reports whether v is a CDP unserializableValue
// this server accepts.
func validUnserializable(v string) bool {
	switch v {
	case "NaN", "Infinity", "-Infinity", "-0":
		return true
	}
	if n, ok := strings.CutSuffix(v, "n"); ok {
		digits := strings.TrimPrefix(n, "-")
		return digits != "" && strings.Trim(digits, "0123456789") == ""
	}
	return false
}
