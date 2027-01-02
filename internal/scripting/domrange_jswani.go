//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"
	"github.com/kujirahand/jswani-go/unistring"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// rangeFactory bundles the entry points installRanges defines: the
// factory behind document.createRange / new Range(), and the
// live-range adjustment dispatchers the DOM mutation paths call when
// the tree or a node's data changes (Issue #866, phase 4).
type rangeFactory struct {
	create        jswani.Callable
	onInsert      jswani.Callable
	onRemove      jswani.Callable
	onReplaceData jswani.Callable
	onSplit       jswani.Callable
	onMerge       jswani.Callable

	// setFragmentParser installs the Go helper behind
	// Range.prototype.createContextualFragment (Issue #907).
	setFragmentParser jswani.Callable
}

// installRanges defines the global Range interface in JS, following
// the NodeIterator precedent (node_iterator_jswani.go): the whole
// boundary-point model — (node, offset) pairs, position comparison,
// the set/insert/remove/replace-data/split steps that keep live
// ranges attached to a changing tree — is plain JS over the node
// wrappers, and the Go mutation paths reach it through the
// dispatchers on docBinding. Geometry (getBoundingClientRect,
// getClientRects) stays unsupported, as docs/unsupported.md records.
func installRanges(vm *jswani.Runtime) rangeFactory {
	v, err := vm.RunString(domRangeJS)
	if err != nil {
		panic(err)
	}
	o := v.ToObject(vm)
	get := func(name string) jswani.Callable {
		fn, ok := jswani.AssertFunction(o.Get(name))
		if !ok {
			panic("scripting: Range installer missing " + name)
		}
		return fn
	}
	return rangeFactory{
		create:        get("create"),
		onInsert:      get("onInsert"),
		onRemove:      get("onRemove"),
		onReplaceData: get("onReplaceData"),
		onSplit:       get("onSplit"),
		onMerge:       get("onMerge"),

		setFragmentParser: get("setFragmentParser"),
	}
}

// parseContextualFragment runs the fragment parse behind
// Range.createContextualFragment (DOM Parsing, Issue #907) with ctx
// as the context element. A nil or non-element context, and an html
// element (the spec swaps it for a new body element), parse as in a
// body element, so the result never holds the head/body wrappers an
// html-context parse would produce. A template context keeps the tag "template": the
// parser then starts in the "in template" insertion mode, so the
// nodes come back as the template's contents would, the same context
// the template innerHTML setter uses. The nodes are returned
// parentless; their scripts are not marked already started (the
// spec clears that flag), so they run once the fragment is inserted
// — except an unclosed one, which dom.ParseFragment marks. Parsing
// always follows the HTML rules, also for an XML document's element.
func parseContextualFragment(ctx *dom.Node, markup string) []*dom.Node {
	tag := "body"
	if isElementNode(ctx) && ctx.Tag != "html" {
		tag = ctx.Tag
	}
	nodes, _, err := dom.ParseFragment(tag, markup)
	if err != nil {
		return nil
	}
	return nodes
}

// parseContextualFragmentWith is parseContextualFragment under Trusted
// Types (Issue #958): the nodes are sanitized with cfg when a policy's
// TrustedHTMLParserOptions carries one, and their scripts are marked
// already started when mark is set (the options' runScripts is false).
func parseContextualFragmentWith(ctx *dom.Node, markup string, cfg *sanitizerConfig, mark bool) []*dom.Node {
	nodes := parseContextualFragment(ctx, markup)
	if cfg != nil {
		nodes, _ = sanitizeNodes(nodes, cfg)
	}
	if mark {
		markFragmentScriptsStarted(nodes)
	}
	return nodes
}

// utf16Units returns the UTF-16 code units of s. A Go string at the
// JS boundary carries a lone surrogate in WTF-8 form (jswani-go
// issue #201); unistring.Scan restores it, where []rune turned each
// of its bytes into a separate U+FFFD.
func utf16Units(s string) []uint16 {
	if u := unistring.Scan(s); u != nil {
		return u[1:] // Scan prepends a BOM marker to its buffer
	}
	// Pure ASCII (or empty): Scan returns nil and each byte is a unit.
	u := make([]uint16, len(s))
	for i := 0; i < len(s); i++ {
		u[i] = uint16(s[i])
	}
	return u
}

// utf16String converts UTF-16 code units back to a Go string,
// encoding lone surrogates as WTF-8 so they survive the trip back
// into JS; utf16.Decode replaced them with U+FFFD.
func utf16String(u []uint16) string { return unistring.DecodeWTF8(u) }

// utf16Len is the length of s in UTF-16 code units, the unit DOM
// boundary-point offsets and CharacterData lengths use.
func utf16Len(s string) int { return len(utf16Units(s)) }

const domRangeJS = `(function() {
  var live = new Set();
  var states = new WeakMap();

  function domExc(name, msg) { return new DOMException(msg, name); }
  function isCharData(n) { var t = n.nodeType; return t === 3 || t === 4 || t === 7 || t === 8; }
  function lengthOf(n) { return isCharData(n) ? n.length : n.childNodes.length; }
  function indexOf(n) {
    var p = n.parentNode;
    if (!p) return -1;
    var kids = p.childNodes;
    for (var i = 0; i < kids.length; i++) if (kids[i] === n) return i;
    return -1;
  }
  function rootOf(n) { var r = n; while (r.parentNode) r = r.parentNode; return r; }
  function inclAncestor(a, n) {
    for (var x = n; x; x = x.parentNode) if (x === a) return true;
    return false;
  }
  // Boundary-point position of (aNode, aOff) relative to (bNode,
  // bOff): -1 before, 0 equal, 1 after (DOM "position" algorithm).
  function pos(aNode, aOff, bNode, bOff) {
    if (aNode === bNode) return aOff < bOff ? -1 : (aOff > bOff ? 1 : 0);
    if (inclAncestor(aNode, bNode)) {
      var child = bNode;
      while (child.parentNode !== aNode) child = child.parentNode;
      return indexOf(child) < aOff ? 1 : -1;
    }
    if (inclAncestor(bNode, aNode)) return -pos(bNode, bOff, aNode, aOff);
    var anc = [];
    for (var x = aNode; x; x = x.parentNode) anc.push(x);
    var common = null;
    for (var y = bNode; y; y = y.parentNode) if (anc.indexOf(y) >= 0) { common = y; break; }
    var ca = aNode; while (ca.parentNode !== common) ca = ca.parentNode;
    var cb = bNode; while (cb.parentNode !== common) cb = cb.parentNode;
    return indexOf(ca) < indexOf(cb) ? -1 : 1;
  }
  function checkNode(node, what) {
    if (!node || typeof node.nodeType !== "number")
      throw new TypeError("Failed to execute '" + what + "' on 'Range': parameter 1 is not of type 'Node'.");
  }
  function checkBP(node, offset, what) {
    checkNode(node, what);
    if (node.nodeType === 10)
      throw domExc("InvalidNodeTypeError", "Failed to execute '" + what + "' on 'Range': The node is a doctype node.");
    if (offset > lengthOf(node))
      throw domExc("IndexSizeError", "Failed to execute '" + what + "' on 'Range': The offset is out of bounds.");
  }
  // comparePoint / isPointInRange check root first, then doctype, then offset,
  // following the DOM Standard step order (checkBP has no root step).
  function checkDoctypeOffset(node, offset, what) {
    if (node.nodeType === 10)
      throw domExc("InvalidNodeTypeError", "Failed to execute '" + what + "' on 'Range': The node is a doctype node.");
    if (offset > lengthOf(node))
      throw domExc("IndexSizeError", "Failed to execute '" + what + "' on 'Range': The offset is out of bounds.");
  }
  function setStartBP(st, node, offset) {
    if (rootOf(node) !== rootOf(st.s) || pos(node, offset, st.e, st.eo) > 0) {
      st.e = node; st.eo = offset;
    }
    st.s = node; st.so = offset;
  }
  function setEndBP(st, node, offset) {
    if (rootOf(node) !== rootOf(st.s) || pos(node, offset, st.s, st.so) < 0) {
      st.s = node; st.so = offset;
    }
    st.e = node; st.eo = offset;
  }
  function stateOf(self, what) {
    var st = states.get(self);
    if (!st || st.isStatic) throw new TypeError("Failed to execute '" + what + "' on 'Range': Illegal invocation.");
    return st;
  }
  // staticStateOf is stateOf for StaticRange (Issue #902): the
  // shared states map holds both kinds, told apart by isStatic.
  function staticStateOf(self, what) {
    var st = states.get(self);
    if (!st || !st.isStatic) throw new TypeError("Failed to execute '" + what + "' on 'StaticRange': Illegal invocation.");
    return st;
  }
  function commonAncestor(st) {
    var n = st.s;
    while (!inclAncestor(n, st.e)) n = n.parentNode;
    return n;
  }
  function docOf(st) { return st.s.nodeType === 9 ? st.s : (st.s.ownerDocument || st.doc); }
  function isContained(st, node) {
    return pos(node, 0, st.s, st.so) > 0 && pos(node, lengthOf(node), st.e, st.eo) < 0;
  }
  // The child of ca that is an inclusive ancestor of sideNode but
  // not of otherNode (the partially contained child on that side),
  // or null.
  function partialChildOf(st, ca, sideNode, otherNode) {
    var kids = ca.childNodes;
    for (var i = 0; i < kids.length; i++) {
      var c = kids[i];
      if (inclAncestor(c, sideNode) && !inclAncestor(c, otherNode)) return c;
    }
    return null;
  }
  function containedChildren(st, ca) {
    var out = [], kids = ca.childNodes;
    for (var i = 0; i < kids.length; i++) if (isContained(st, kids[i])) out.push(kids[i]);
    return out;
  }
  function cloneCharPart(node, offset, count) {
    var clone = node.cloneNode(false);
    clone.data = node.data.substring(offset, offset + count);
    return clone;
  }
  function newSubRange(doc, s, so, e, eo) {
    var r = create(doc), st = states.get(r);
    st.s = s; st.so = so; st.e = e; st.eo = eo;
    return st;
  }

  function cloneContentsImpl(st) {
    var doc = docOf(st);
    var frag = doc.createDocumentFragment();
    if (st.s === st.e && st.so === st.eo) return frag;
    var s = st.s, e = st.e;
    if (s === e && isCharData(s)) {
      frag.appendChild(cloneCharPart(s, st.so, st.eo - st.so));
      return frag;
    }
    var ca = commonAncestor(st);
    var firstP = partialChildOf(st, ca, s, e);
    var lastP = partialChildOf(st, ca, e, s);
    var contained = containedChildren(st, ca);
    for (var i = 0; i < contained.length; i++)
      if (contained[i].nodeType === 10)
        throw domExc("HierarchyRequestError", "Failed to execute 'cloneContents' on 'Range': The range contains a doctype node.");
    if (firstP) {
      if (isCharData(firstP)) {
        frag.appendChild(cloneCharPart(s, st.so, lengthOf(s) - st.so));
      } else {
        var c1 = firstP.cloneNode(false);
        frag.appendChild(c1);
        c1.appendChild(cloneContentsImpl(newSubRange(doc, s, st.so, firstP, lengthOf(firstP))));
      }
    }
    for (var j = 0; j < contained.length; j++) frag.appendChild(contained[j].cloneNode(true));
    if (lastP) {
      if (isCharData(lastP)) {
        frag.appendChild(cloneCharPart(e, 0, st.eo));
      } else {
        var c2 = lastP.cloneNode(false);
        c2.appendChild(cloneContentsImpl(newSubRange(doc, lastP, 0, e, st.eo)));
        frag.appendChild(c2);
      }
    }
    return frag;
  }

  function extractContentsImpl(st) {
    var doc = docOf(st);
    var frag = doc.createDocumentFragment();
    if (st.s === st.e && st.so === st.eo) return frag;
    var s = st.s, e = st.e, so = st.so, eo = st.eo;
    if (s === e && isCharData(s)) {
      frag.appendChild(cloneCharPart(s, so, eo - so));
      s.replaceData(so, eo - so, "");
      return frag;
    }
    var ca = commonAncestor(st);
    var firstP = partialChildOf(st, ca, s, e);
    var lastP = partialChildOf(st, ca, e, s);
    var contained = containedChildren(st, ca);
    for (var i = 0; i < contained.length; i++)
      if (contained[i].nodeType === 10)
        throw domExc("HierarchyRequestError", "Failed to execute 'extractContents' on 'Range': The range contains a doctype node.");
    // The range's new position is set before anything is extracted
    // (DOM extract steps).
    var newNode, newOffset;
    if (inclAncestor(s, e)) { newNode = s; newOffset = so; }
    else {
      var ref = s;
      while (ref.parentNode && !inclAncestor(ref.parentNode, e)) ref = ref.parentNode;
      newNode = ref.parentNode; newOffset = indexOf(ref) + 1;
    }
    st.s = newNode; st.so = newOffset; st.e = newNode; st.eo = newOffset;
    if (firstP) {
      if (isCharData(firstP)) {
        frag.appendChild(cloneCharPart(s, so, lengthOf(s) - so));
        s.replaceData(so, lengthOf(s) - so, "");
      } else {
        var c1 = firstP.cloneNode(false);
        frag.appendChild(c1);
        c1.appendChild(extractContentsImpl(newSubRange(doc, s, so, firstP, lengthOf(firstP))));
      }
    }
    for (var j = 0; j < contained.length; j++) frag.appendChild(contained[j]);
    if (lastP) {
      if (isCharData(lastP)) {
        frag.appendChild(cloneCharPart(e, 0, eo));
        e.replaceData(0, eo, "");
      } else {
        var c2 = lastP.cloneNode(false);
        c2.appendChild(extractContentsImpl(newSubRange(doc, lastP, 0, e, eo)));
        frag.appendChild(c2);
      }
    }
    return frag;
  }

  function deleteContentsImpl(st) {
    if (st.s === st.e && st.so === st.eo) return;
    var s = st.s, e = st.e, so = st.so, eo = st.eo;
    if (s === e && isCharData(s)) { s.replaceData(so, eo - so, ""); return; }
    var ca = commonAncestor(st);
    // Contained nodes whose parent is not itself contained, in
    // tree order.
    var toRemove = [];
    (function walk(n) {
      var kids = n.childNodes;
      for (var i = 0; i < kids.length; i++) {
        var c = kids[i];
        if (isContained(st, c) && !isContained(st, n)) toRemove.push(c);
        walk(c);
      }
    })(ca);
    var newNode, newOffset;
    if (inclAncestor(s, e)) { newNode = s; newOffset = so; }
    else {
      var ref = s;
      while (ref.parentNode && !inclAncestor(ref.parentNode, e)) ref = ref.parentNode;
      newNode = ref.parentNode; newOffset = indexOf(ref) + 1;
    }
    st.s = newNode; st.so = newOffset; st.e = newNode; st.eo = newOffset;
    if (isCharData(s)) s.replaceData(so, lengthOf(s) - so, "");
    for (var j = 0; j < toRemove.length; j++) {
      var node = toRemove[j];
      if (node.parentNode) node.parentNode.removeChild(node);
    }
    if (isCharData(e)) e.replaceData(0, eo, "");
  }

  function Range() {
    if (!new.target)
      throw new TypeError("Failed to construct 'Range': Please use the 'new' operator, this DOM object constructor cannot be called as a function.");
    return create(document);
  }
  function create(doc) {
    var r = Object.create(Range.prototype);
    var st = { s: doc, so: 0, e: doc, eo: 0, doc: doc };
    states.set(r, st);
    live.add(st);
    return r;
  }

  // getter defines a state-backed accessor on proto; lookup resolves
  // the receiver's state (stateOf for Range, staticStateOf for
  // StaticRange, Issue #902).
  function getter(proto, lookup, name, fn) {
    Object.defineProperty(proto, name, {
      get: function() { return fn(lookup(this, name)); },
      enumerable: true, configurable: true
    });
  }
  function boundaryGetters(proto, lookup) {
    getter(proto, lookup, "startContainer", function(st) { return st.s; });
    getter(proto, lookup, "startOffset", function(st) { return st.so; });
    getter(proto, lookup, "endContainer", function(st) { return st.e; });
    getter(proto, lookup, "endOffset", function(st) { return st.eo; });
    getter(proto, lookup, "collapsed", function(st) { return st.s === st.e && st.so === st.eo; });
  }
  boundaryGetters(Range.prototype, stateOf);
  getter(Range.prototype, stateOf, "commonAncestorContainer", function(st) { return commonAncestor(st); });

  // StaticRange (Issue #902): a boundary pair fixed at construction.
  // The offsets are neither range-checked nor ordered, and the state
  // stays out of the live set, so DOM mutations never move it.
  function StaticRange(init) {
    if (!new.target)
      throw new TypeError("Failed to construct 'StaticRange': Please use the 'new' operator, this DOM object constructor cannot be called as a function.");
    if (init === undefined || init === null || (typeof init !== "object" && typeof init !== "function"))
      throw new TypeError("Failed to construct 'StaticRange': 1 argument required, but only 0 present.");
    var keys = ["endContainer", "endOffset", "startContainer", "startOffset"];
    var vals = {};
    for (var i = 0; i < keys.length; i++) {
      var v = init[keys[i]];
      if (v === undefined)
        throw new TypeError("Failed to construct 'StaticRange': Failed to read the '" + keys[i] + "' property from 'StaticRangeInit': Required member is undefined.");
      if (keys[i] === "endContainer" || keys[i] === "startContainer") {
        if (v === null || typeof v !== "object" || typeof v.nodeType !== "number")
          throw new TypeError("Failed to construct 'StaticRange': Failed to read the '" + keys[i] + "' property from 'StaticRangeInit': The provided value is not of type 'Node'.");
      } else {
        v = v >>> 0;
      }
      vals[keys[i]] = v;
    }
    var sc = vals.startContainer, ec = vals.endContainer;
    if (sc.nodeType === 10 || sc.nodeType === 2 || ec.nodeType === 10 || ec.nodeType === 2)
      throw domExc("InvalidNodeTypeError", "Failed to construct 'StaticRange': The container is a DocumentType or Attr node.");
    states.set(this, { s: sc, so: vals.startOffset, e: ec, eo: vals.endOffset, isStatic: true });
  }
  boundaryGetters(StaticRange.prototype, staticStateOf);
  Object.defineProperty(StaticRange.prototype, Symbol.toStringTag,
    { value: "StaticRange", writable: false, enumerable: false, configurable: true });
  globalThis.StaticRange = StaticRange;

  Range.prototype.setStart = function(node, offset) {
    var st = stateOf(this, "setStart");
    offset = offset >>> 0;
    checkBP(node, offset, "setStart");
    setStartBP(st, node, offset);
  };
  Range.prototype.setEnd = function(node, offset) {
    var st = stateOf(this, "setEnd");
    offset = offset >>> 0;
    checkBP(node, offset, "setEnd");
    setEndBP(st, node, offset);
  };
  function setBeforeAfter(st, node, isStart, after, what) {
    checkNode(node, what);
    var parent = node.parentNode;
    if (!parent)
      throw domExc("InvalidNodeTypeError", "Failed to execute '" + what + "' on 'Range': The node has no parent.");
    var idx = indexOf(node) + (after ? 1 : 0);
    if (isStart) setStartBP(st, parent, idx); else setEndBP(st, parent, idx);
  }
  Range.prototype.setStartBefore = function(node) { setBeforeAfter(stateOf(this, "setStartBefore"), node, true, false, "setStartBefore"); };
  Range.prototype.setStartAfter = function(node) { setBeforeAfter(stateOf(this, "setStartAfter"), node, true, true, "setStartAfter"); };
  Range.prototype.setEndBefore = function(node) { setBeforeAfter(stateOf(this, "setEndBefore"), node, false, false, "setEndBefore"); };
  Range.prototype.setEndAfter = function(node) { setBeforeAfter(stateOf(this, "setEndAfter"), node, false, true, "setEndAfter"); };
  Range.prototype.selectNode = function(node) {
    var st = stateOf(this, "selectNode");
    checkNode(node, "selectNode");
    var parent = node.parentNode;
    if (!parent)
      throw domExc("InvalidNodeTypeError", "Failed to execute 'selectNode' on 'Range': The node has no parent.");
    var idx = indexOf(node);
    st.s = parent; st.so = idx; st.e = parent; st.eo = idx + 1;
  };
  Range.prototype.selectNodeContents = function(node) {
    var st = stateOf(this, "selectNodeContents");
    checkNode(node, "selectNodeContents");
    if (node.nodeType === 10)
      throw domExc("InvalidNodeTypeError", "Failed to execute 'selectNodeContents' on 'Range': The node is a doctype node.");
    st.s = node; st.so = 0; st.e = node; st.eo = lengthOf(node);
  };
  Range.prototype.collapse = function(toStart) {
    var st = stateOf(this, "collapse");
    if (toStart) { st.e = st.s; st.eo = st.so; }
    else { st.s = st.e; st.so = st.eo; }
  };
  Range.prototype.cloneRange = function() {
    var st = stateOf(this, "cloneRange");
    var r = create(st.doc), nst = states.get(r);
    nst.s = st.s; nst.so = st.so; nst.e = st.e; nst.eo = st.eo;
    return r;
  };
  Range.prototype.detach = function() {};
  Range.prototype.comparePoint = function(node, offset) {
    var st = stateOf(this, "comparePoint");
    offset = offset >>> 0;
    checkNode(node, "comparePoint");
    if (rootOf(node) !== rootOf(st.s))
      throw domExc("WrongDocumentError", "Failed to execute 'comparePoint' on 'Range': The node is in a different document.");
    checkDoctypeOffset(node, offset, "comparePoint");
    if (pos(node, offset, st.s, st.so) < 0) return -1;
    if (pos(node, offset, st.e, st.eo) > 0) return 1;
    return 0;
  };
  Range.prototype.isPointInRange = function(node, offset) {
    var st = stateOf(this, "isPointInRange");
    offset = offset >>> 0;
    checkNode(node, "isPointInRange");
    if (rootOf(node) !== rootOf(st.s)) return false;
    checkDoctypeOffset(node, offset, "isPointInRange");
    return pos(node, offset, st.s, st.so) >= 0 && pos(node, offset, st.e, st.eo) <= 0;
  };
  Range.prototype.intersectsNode = function(node) {
    var st = stateOf(this, "intersectsNode");
    checkNode(node, "intersectsNode");
    if (rootOf(node) !== rootOf(st.s)) return false;
    var parent = node.parentNode;
    if (!parent) return true;
    var idx = indexOf(node);
    return pos(parent, idx, st.e, st.eo) < 0 && pos(parent, idx + 1, st.s, st.so) > 0;
  };
  // WebIDL unsigned short conversion (ToNumber, truncate, modulo 2^16).
  function toUnsignedShort(v) {
    var n = Number(v);
    if (isNaN(n) || n === 0 || n === Infinity || n === -Infinity) return 0;
    var posInt = (n < 0 ? -1 : 1) * Math.floor(Math.abs(n));
    var r = posInt % 65536;
    return r < 0 ? r + 65536 : r;
  }
  Range.prototype.compareBoundaryPoints = function(how, source) {
    var st = stateOf(this, "compareBoundaryPoints");
    var sst = source && states.get(source);
    if (!sst)
      throw new TypeError("Failed to execute 'compareBoundaryPoints' on 'Range': parameter 2 is not of type 'Range'.");
    how = toUnsignedShort(how);
    if (how !== 0 && how !== 1 && how !== 2 && how !== 3)
      throw domExc("NotSupportedError", "Failed to execute 'compareBoundaryPoints' on 'Range': The comparison type is not supported.");
    if (rootOf(st.s) !== rootOf(sst.s))
      throw domExc("WrongDocumentError", "Failed to execute 'compareBoundaryPoints' on 'Range': The two ranges are in different documents.");
    var aNode, aOff, bNode, bOff;
    if (how === 0) { aNode = st.s; aOff = st.so; bNode = sst.s; bOff = sst.so; }
    else if (how === 1) { aNode = st.e; aOff = st.eo; bNode = sst.s; bOff = sst.so; }
    else if (how === 2) { aNode = st.e; aOff = st.eo; bNode = sst.e; bOff = sst.eo; }
    else { aNode = st.s; aOff = st.so; bNode = sst.e; bOff = sst.eo; }
    return pos(aNode, aOff, bNode, bOff);
  };
  Range.prototype.cloneContents = function() { return cloneContentsImpl(stateOf(this, "cloneContents")); };
  Range.prototype.extractContents = function() { return extractContentsImpl(stateOf(this, "extractContents")); };
  Range.prototype.deleteContents = function() { deleteContentsImpl(stateOf(this, "deleteContents")); };
  Range.prototype.insertNode = function(node) {
    var st = stateOf(this, "insertNode");
    checkNode(node, "insertNode");
    var sn = st.s;
    if (sn.nodeType === 7 || sn.nodeType === 8 || (sn.nodeType === 3 && !sn.parentNode) || node === sn)
      throw domExc("HierarchyRequestError", "Failed to execute 'insertNode' on 'Range': The node cannot be inserted at the range's start.");
    var referenceNode = null;
    if (sn.nodeType === 3) referenceNode = sn;
    else {
      var kids = sn.childNodes;
      referenceNode = st.so < kids.length ? kids[st.so] : null;
    }
    var parent = referenceNode === null ? sn : referenceNode.parentNode;
    // Ensure pre-insert validity: only an element, document or
    // fragment can take the node — an Attr-rooted range cannot
    // (Issue #902). Checked before the text node is split.
    var pt = parent.nodeType;
    if (pt !== 1 && pt !== 9 && pt !== 11)
      throw domExc("HierarchyRequestError", "Failed to execute 'insertNode' on 'Range': The node cannot be inserted at the range's start.");
    // The node must not be a host-including inclusive ancestor of the
    // parent either. insertBefore checks that too, but only after the
    // split and the removal below have changed the tree (Issue #984).
    for (var anc = parent; anc; anc = anc.parentNode || (anc.nodeType === 11 ? anc.host : null))
      if (anc === node)
        throw domExc("HierarchyRequestError", "Failed to execute 'insertNode' on 'Range': The new node contains the range's start.");
    if (sn.nodeType === 3) referenceNode = sn.splitText(st.so);
    if (node === referenceNode) referenceNode = referenceNode.nextSibling;
    if (node.parentNode) node.parentNode.removeChild(node);
    var newOffset = (referenceNode === null ? parent.childNodes.length : indexOf(referenceNode)) +
      (node.nodeType === 11 ? node.childNodes.length : 1);
    parent.insertBefore(node, referenceNode);
    if (st.s === st.e && st.so === st.eo) { st.e = parent; st.eo = newOffset; }
  };
  Range.prototype.surroundContents = function(newParent) {
    var st = stateOf(this, "surroundContents");
    checkNode(newParent, "surroundContents");
    var n;
    for (n = st.s; n && !inclAncestor(n, st.e); n = n.parentNode)
      if (n.nodeType !== 3)
        throw domExc("InvalidStateError", "Failed to execute 'surroundContents' on 'Range': The range partially selects a non-Text node.");
    for (n = st.e; n && !inclAncestor(n, st.s); n = n.parentNode)
      if (n.nodeType !== 3)
        throw domExc("InvalidStateError", "Failed to execute 'surroundContents' on 'Range': The range partially selects a non-Text node.");
    if (newParent.nodeType === 9 || newParent.nodeType === 10 || newParent.nodeType === 11)
      throw domExc("InvalidNodeTypeError", "Failed to execute 'surroundContents' on 'Range': The new parent is not an element.");
    var frag = extractContentsImpl(st);
    while (newParent.firstChild) newParent.removeChild(newParent.firstChild);
    this.insertNode(newParent);
    newParent.appendChild(frag);
    var parent = newParent.parentNode, idx = indexOf(newParent);
    st.s = parent; st.so = idx; st.e = parent; st.eo = idx + 1;
  };
  Range.prototype.toString = function() {
    var st = stateOf(this, "toString");
    var s = st.s, e = st.e;
    if (s === e && s.nodeType === 3) return s.data.substring(st.so, st.eo);
    var out = "";
    if (s.nodeType === 3) out += s.data.substring(st.so);
    var ca = commonAncestor(st);
    (function walk(n) {
      var kids = n.childNodes;
      for (var i = 0; i < kids.length; i++) {
        var c = kids[i];
        if (c.nodeType === 3 && c !== s && c !== e &&
            pos(c, 0, s, st.so) > 0 && pos(c, c.length, e, st.eo) < 0)
          out += c.data;
        walk(c);
      }
    })(ca);
    if (e.nodeType === 3) out += e.data.substring(0, st.eo);
    return out;
  };

  // --- Range.expand (Chromium/WebKit extension, Issue #902) -------
  // The range grows to unit boundaries without leaving its root, so a
  // range inside a shadow tree stays there: shadow contents never
  // appear in childNodes, and the walks below only follow childNodes.
  var inlineTags = {};
  ["span", "a", "b", "i", "em", "strong", "small", "code", "sub", "sup", "u", "s",
   "abbr", "cite", "q", "mark", "time", "br", "wbr"].forEach(function(t) { inlineTags[t] = true; });
  // Computed display of el, or null when it cannot be read.
  function displayOf(el) {
    if (typeof getComputedStyle !== "function") return null;
    try {
      var d = getComputedStyle(el).display;
      if (typeof d === "string" && d !== "") return d;
    } catch (err) {}
    return null;
  }
  function isInlineEl(el) {
    var d = displayOf(el);
    if (d === null) return inlineTags[String(el.localName || el.nodeName).toLowerCase()] === true;
    return d === "inline";
  }
  function isHiddenEl(el) {
    try { if (el.style && el.style.display === "none") return true; } catch (err) {}
    if (el.isConnected === false) return false;
    return displayOf(el) === "none";
  }
  // Nearest block-level inclusive ancestor of node, else its root.
  function blockOf(node) {
    var last = node;
    for (var x = node; x; x = x.parentNode) {
      if (x.nodeType === 1 && !isInlineEl(x)) return x;
      last = x;
    }
    return last;
  }
  function isTextData(n) { return n.nodeType === 3 || n.nodeType === 4; }
  // The text of block as a list of { node, start, len, run } entries
  // plus their concatenation. A run is a stretch of adjacent sibling
  // text nodes; an element boundary between two text nodes starts a
  // new run, and word / sentence scans do not cross runs.
  function blockText(block) {
    var list = [], text = "", run = -1;
    (function walk(n) {
      var kids = n.childNodes;
      for (var i = 0; i < kids.length; i++) {
        var c = kids[i];
        if (isTextData(c)) {
          var prev = c.previousSibling;
          if (!prev || !isTextData(prev) || list.length === 0) run++;
          list.push({ node: c, start: text.length, len: c.data.length, run: run });
          text += c.data;
        } else {
          walk(c);
        }
      }
    })(block);
    return { list: list, text: text };
  }
  // Text position and run of the boundary point (node, offset) inside
  // the block's text, or null. forward picks the run after an element
  // boundary point (for a start), otherwise the run before it.
  function locate(info, node, offset, forward) {
    var list = info.list, i;
    for (i = 0; i < list.length; i++)
      if (list[i].node === node) {
        var e = list[i];
        return { pos: e.start + Math.min(offset, e.len), run: e.run };
      }
    if (list.length === 0) return null;
    var before = 0, count = 0;
    for (i = 0; i < list.length; i++)
      if (pos(list[i].node, list[i].len, node, offset) <= 0) { before = i + 1; count = list[i].start + list[i].len; }
    var k = forward ? (before < list.length ? before : before - 1) : (before > 0 ? before - 1 : 0);
    var ent = list[k];
    var p = Math.max(ent.start, Math.min(count, ent.start + ent.len));
    return { pos: p, run: ent.run };
  }
  function runBounds(info, run) {
    var lo = -1, hi = 0;
    for (var i = 0; i < info.list.length; i++) {
      var e = info.list[i];
      if (e.run !== run) continue;
      if (lo < 0) lo = e.start;
      hi = e.start + e.len;
    }
    return { lo: lo, hi: hi };
  }
  // Inverse of locate within one run: a position at the end of a text
  // node maps to that node's end rather than the next node's start.
  function pointAt(info, run, p) {
    var last = null;
    for (var i = 0; i < info.list.length; i++) {
      var e = info.list[i];
      if (e.run !== run) continue;
      last = e;
      if (p <= e.start + e.len) return { node: e.node, offset: Math.max(0, p - e.start) };
    }
    return last ? { node: last.node, offset: last.len } : null;
  }
  function isWordChar(c) {
    return (c >= 48 && c <= 57) || (c >= 65 && c <= 90) || (c >= 97 && c <= 122) || c === 95 || c >= 0x80;
  }
  function isSpace(ch) { return /\s/.test(ch); }
  function isTrimSpace(ch) { return ch === " " || ch === "\t" || ch === "\n" || ch === "\r" || ch === "\f"; }
  function isTerminatorAt(text, k, hi) {
    var ch = text.charAt(k);
    return (ch === "." || ch === "!" || ch === "?") && (k + 1 >= hi || isSpace(text.charAt(k + 1)));
  }
  // The point (node, offset) moved to the unit boundary on its side.
  function expandPoint(node, offset, unit, isStart) {
    var info = blockText(blockOf(node));
    var loc = locate(info, node, offset, isStart);
    if (!loc) return null;
    var b = runBounds(info, loc.run), text = info.text, p = loc.pos;
    if (unit === "word") {
      if (isStart) { while (p > b.lo && isWordChar(text.charCodeAt(p - 1))) p--; }
      else { while (p < b.hi && isWordChar(text.charCodeAt(p))) p++; }
    } else {
      // The sentence around p, then trimmed of edge whitespace so the
      // expanded sentence never starts or ends with it.
      var k = p - 1;
      while (k >= b.lo && !isTerminatorAt(text, k, b.hi)) k--;
      var q = k >= b.lo ? k + 1 : b.lo;
      var j = p;
      while (j < b.hi && !isTerminatorAt(text, j, b.hi)) j++;
      var r = j < b.hi ? j + 1 : b.hi;
      while (q < r && isTrimSpace(text.charAt(q))) q++;
      while (r > q && isTrimSpace(text.charAt(r - 1))) r--;
      p = isStart ? q : r;
    }
    return pointAt(info, loc.run, p);
  }
  Range.prototype.expand = function(unit) {
    var st = stateOf(this, "expand");
    unit = String(unit);
    if (unit !== "word" && unit !== "sentence" && unit !== "block" && unit !== "document")
      throw new TypeError("Failed to execute 'expand' on 'Range': The unit '" + unit + "' is not supported.");
    // Nothing is laid out under a display:none ancestor: no-op.
    for (var x = st.s; x; x = x.parentNode)
      if (x.nodeType === 1 && isHiddenEl(x)) return;
    if (unit === "document") {
      var root = rootOf(st.s);
      st.s = root; st.so = 0; st.e = root; st.eo = lengthOf(root);
      return;
    }
    if (unit === "block") {
      var block = blockOf(st.s);
      st.s = block; st.so = 0; st.e = block; st.eo = lengthOf(block);
      return;
    }
    var ns = expandPoint(st.s, st.so, unit, true);
    var ne = expandPoint(st.e, st.eo, unit, false);
    if (ns) { st.s = ns.node; st.so = ns.offset; }
    if (ne) { st.e = ne.node; st.eo = ne.offset; }
  };

  // createContextualFragment (DOM Parsing, Issue #907): the context
  // element follows the start node — the element itself, a character
  // data node's parent element, or none for a Document /
  // DocumentFragment (Go then parses as in a body element). The
  // fragment parse itself is the Go helper set by setFragmentParser.
  var parseFragment = null;
  function setFragmentParser(fn) { parseFragment = fn; }
  Range.prototype.createContextualFragment = function(fragment) {
    var st = stateOf(this, "createContextualFragment");
    if (arguments.length < 1)
      throw new TypeError("Failed to execute 'createContextualFragment' on 'Range': 1 argument required, but only 0 present.");
    if (typeof fragment === "symbol")
      throw new TypeError("Failed to execute 'createContextualFragment' on 'Range': Cannot convert a Symbol value to a string.");
    // The raw value goes to Go too: Trusted Types needs to tell a
    // TrustedHTML from a plain string (Issue #958).
    var rawFragment = fragment;
    fragment = String(fragment); // WebIDL DOMString: null -> "null", undefined -> "undefined"
    var node = st.s, el = null;
    if (node.nodeType === 1) el = node;
    else if (isCharData(node)) {
      var p = node.parentNode;
      if (p && p.nodeType === 1) el = p;
    }
    return parseFragment(el, fragment, docOf(st), rawFragment);
  };

  var constants = { START_TO_START: 0, START_TO_END: 1, END_TO_END: 2, END_TO_START: 3 };
  Object.keys(constants).forEach(function(k) {
    var d = { value: constants[k], writable: false, enumerable: true, configurable: false };
    Object.defineProperty(Range, k, d);
    Object.defineProperty(Range.prototype, k, d);
  });
  Object.defineProperty(Range.prototype, Symbol.toStringTag,
    { value: "Range", writable: false, enumerable: false, configurable: true });
  globalThis.Range = Range;

  // --- live-range adjustment dispatchers (called from Go) --------
  function eachRange(fn) {
    var arr = Array.from(live);
    for (var i = 0; i < arr.length; i++) fn(arr[i]);
  }
  function onInsert(parent, index) {
    eachRange(function(st) {
      if (st.s === parent && st.so > index) st.so++;
      if (st.e === parent && st.eo > index) st.eo++;
    });
  }
  function onRemove(node) {
    var parent = node.parentNode;
    if (!parent) return;
    var index = indexOf(node);
    eachRange(function(st) {
      if (inclAncestor(node, st.s)) { st.s = parent; st.so = index; }
      if (inclAncestor(node, st.e)) { st.e = parent; st.eo = index; }
      if (st.s === parent && st.so > index) st.so--;
      if (st.e === parent && st.eo > index) st.eo--;
    });
  }
  function adjReplace(o, offset, count, newLen) {
    if (o > offset + count) return o + newLen - count;
    if (o > offset) return offset;
    return o;
  }
  function onReplaceData(node, offset, count, newLen) {
    eachRange(function(st) {
      if (st.s === node) st.so = adjReplace(st.so, offset, count, newLen);
      if (st.e === node) st.eo = adjReplace(st.eo, offset, count, newLen);
    });
  }
  function onSplit(node, newNode, offset) {
    var parent = node.parentNode;
    if (!parent) return;
    var idx = indexOf(node);
    eachRange(function(st) {
      if (st.s === node && st.so > offset) { st.s = newNode; st.so -= offset; }
      if (st.e === node && st.eo > offset) { st.e = newNode; st.eo -= offset; }
      if (st.s === parent && st.so === idx + 1) st.so++;
      if (st.e === parent && st.eo === idx + 1) st.eo++;
    });
  }
  function onMerge(survivor, removed) {
    var parent = removed.parentNode;
    if (!parent) return;
    var idx = indexOf(removed);
    var len = survivor.length;
    eachRange(function(st) {
      if (st.s === removed) { st.s = survivor; st.so += len; }
      if (st.e === removed) { st.e = survivor; st.eo += len; }
      if (st.s === parent && st.so === idx) { st.s = survivor; st.so = len; }
      if (st.e === parent && st.eo === idx) { st.e = survivor; st.eo = len; }
    });
  }

  return {
    create: create,
    onInsert: onInsert,
    onRemove: onRemove,
    onReplaceData: onReplaceData,
    onSplit: onSplit,
    onMerge: onMerge,
    setFragmentParser: setFragmentParser
  };
})()`
