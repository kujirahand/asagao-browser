//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// installTreeWalker defines the NodeFilter and TreeWalker globals (Issue
// #828) and returns the factory behind document.createTreeWalker:
// factory(document, root, whatToShow, filter). The walker is written in
// JavaScript over the node wrappers' own properties, so filter callbacks
// (and the exceptions they throw) run as ordinary script code, and every
// call recomputes its answer from the live tree. NodeIterator is
// provided separately, in nodeiterator_jswani.go (Issue #860).
func installTreeWalker(vm *jswani.Runtime) jswani.Callable {
	v, err := vm.RunScript("DOM TreeWalker", `(function(global) {
  const NodeFilter = {
    FILTER_ACCEPT: 1, FILTER_REJECT: 2, FILTER_SKIP: 3,
    SHOW_ALL: 0xFFFFFFFF, SHOW_ELEMENT: 0x1, SHOW_ATTRIBUTE: 0x2, SHOW_TEXT: 0x4,
    SHOW_CDATA_SECTION: 0x8, SHOW_ENTITY_REFERENCE: 0x10, SHOW_ENTITY: 0x20,
    SHOW_PROCESSING_INSTRUCTION: 0x40, SHOW_COMMENT: 0x80, SHOW_DOCUMENT: 0x100,
    SHOW_DOCUMENT_TYPE: 0x200, SHOW_DOCUMENT_FRAGMENT: 0x400, SHOW_NOTATION: 0x800
  };
  global.NodeFilter = NodeFilter;
  function TreeWalker() { throw new TypeError("Illegal constructor"); }
  global.TreeWalker = TreeWalker;
  // Walkers are plain objects made by the factory below, so the
  // prototype needs the tag explicitly for "[object TreeWalker]"
  // (Issue #862), in the same style as the interface prototypes.
  Object.defineProperty(TreeWalker.prototype, Symbol.toStringTag,
    { value: "TreeWalker", configurable: true });

  // The re-entrancy error must be a real DOMException (name and
  // legacy code), as assert_throws_dom in WPT checks both.
  function invalidState(msg) {
    if (typeof DOMException === "function") return new DOMException(msg, "InvalidStateError");
    const e = new Error(msg); e.name = "InvalidStateError"; return e;
  }

  // Documents carry a real child list (childNodes / parentNode on
  // the document object, Issue #862), so traversal can use the same
  // accessors as for every other node; the fallbacks cover document
  // objects without one.
  function isDoc(n) { return n.nodeType === 9; }
  function kids(n) {
    if (isDoc(n) && !n.childNodes) return n.documentElement ? [n.documentElement] : [];
    return n.childNodes || [];
  }
  function parentOf(n, doc) {
    if (isDoc(n)) return null;
    if (n === doc.documentElement) return doc;
    return n.parentNode;
  }
  function nextSib(n, doc) {
    if (isDoc(n)) return null;
    return n.nextSibling;
  }
  function prevSib(n, doc) {
    if (isDoc(n)) return null;
    return n.previousSibling;
  }
  function firstOf(n) { const k = kids(n); return k.length ? k[0] : null; }
  function lastOf(n) { const k = kids(n); return k.length ? k[k.length - 1] : null; }

  // Each walker keeps its state in the closure of create(); the methods are
  // own properties of the walker so they can reach it.
  function create(doc, root, whatToShow, filter) {
    if (root === null || root === undefined || typeof root.nodeType !== "number") {
      throw new TypeError("Failed to execute 'createTreeWalker' on 'Document': parameter 1 is not of type 'Node'.");
    }
    const mask = whatToShow === undefined ? 0xFFFFFFFF : (whatToShow >>> 0);
    const flt = filter === undefined ? null : filter;
    let current = root;

    // filter(node) -> 1 accept, 2 reject, 3 skip. Types outside whatToShow
    // are skipped; the filter's own exceptions propagate. While the filter
    // runs the walker is active: a filter that re-enters this walker's
    // filtering (by calling one of its methods) gets an InvalidStateError,
    // as the DOM spec's "filter a node" steps require.
    let active = false;
    function accept(node) {
      if ((mask & (1 << (node.nodeType - 1))) === 0) return 3;
      if (flt === null) return 1;
      if (active) {
        throw invalidState("Failed to execute 'acceptNode' on 'NodeFilter': The TreeWalker is already active.");
      }
      active = true;
      let r;
      try {
        r = typeof flt === "function" ? flt(node) : flt.acceptNode(node);
      } finally {
        active = false;
      }
      // The callback's return is a WebIDL unsigned short (ToUint16),
      // returned raw: the traversal steps compare it against the
      // FILTER_* constants themselves, and a value that is none of
      // them (0, from a callback returning false or undefined) is
      // not interchangeable with REJECT — "traverse siblings"
      // descends into such a node while "traverse children" moves
      // sideways, as the WPT reference implementations spell out.
      r = Number(r);
      r = isFinite(r) ? ((Math.trunc(r) % 65536) + 65536) % 65536 : 0;
      return r;
    }
    const w = Object.create(TreeWalker.prototype);
    Object.defineProperties(w, {
      root: { value: root, enumerable: true },
      whatToShow: { value: mask, enumerable: true },
      filter: { value: flt, enumerable: true },
      currentNode: {
        get() { return current; },
        set(v) {
          if (v === null || v === undefined || typeof v.nodeType !== "number") {
            throw new TypeError("Failed to set the 'currentNode' property on 'TreeWalker': The provided value is not of type 'Node'.");
          }
          current = v;
        },
        enumerable: true
      }
    });
    const define = function(name, fn) {
      Object.defineProperty(w, name, { value: fn, enumerable: true, writable: true, configurable: true });
    };

    define("nextNode", function() {
      let node = current;
      let result = 1;
      for (;;) {
        // Descend into accepted/skipped nodes; a rejected one is pruned.
        while (result !== 2 && firstOf(node)) {
          node = firstOf(node);
          result = accept(node);
          if (result === 1) { current = node; return node; }
        }
        // No more descent: continue with the following sibling/ancestor sibling.
        let sib = null;
        for (let t = node; t !== null && t !== root; t = parentOf(t, doc)) {
          sib = nextSib(t, doc);
          if (sib) break;
        }
        if (!sib) return null;
        node = sib;
        result = accept(node);
        if (result === 1) { current = node; return node; }
      }
    });

    define("previousNode", function() {
      let node = current;
      while (node !== root) {
        let sib = prevSib(node, doc);
        while (sib) {
          node = sib;
          let result = accept(node);
          // Descend to the deepest last child unless the subtree is pruned.
          while (result !== 2 && lastOf(node)) {
            node = lastOf(node);
            result = accept(node);
          }
          if (result === 1) { current = node; return node; }
          sib = prevSib(node, doc);
        }
        if (node === root) return null;
        node = parentOf(node, doc);
        if (node === null) return null;
        // The parent may be root itself: root is filtered like any
        // other node here and returned when accepted (DOM spec,
        // previousNode steps 4-5); when it is not accepted the walk
        // is over, as root's own ancestors are out of scope.
        if (accept(node) === 1) { current = node; return node; }
        if (node === root) return null;
      }
      return null;
    });

    define("parentNode", function() {
      let node = current;
      while (node !== null && node !== root) {
        node = parentOf(node, doc);
        if (node !== null && accept(node) === 1) { current = node; return node; }
      }
      return null;
    });

    // First/last accepted node within a subtree, descending through skipped
    // nodes and pruning rejected ones.
    function child(first) {
      const pick = first ? firstOf : lastOf;
      const side = first ? nextSib : prevSib;
      let node = pick(current);
      while (node) {
        const result = accept(node);
        if (result === 1) { current = node; return node; }
        if (result === 3 && pick(node)) { node = pick(node); continue; }
        // Rejected, or a skipped leaf: move sideways, climbing out of
        // skipped parents until something is left to try.
        for (;;) {
          const s = side(node, doc);
          if (s) { node = s; break; }
          const p = parentOf(node, doc);
          if (p === null || p === root || p === current) return null;
          node = p;
        }
      }
      return null;
    }
    define("firstChild", function() { return child(true); });
    define("lastChild", function() { return child(false); });

    function sibling(next) {
      let node = current;
      if (node === root) return null;
      const side = next ? nextSib : prevSib;
      const pick = next ? firstOf : lastOf;
      for (;;) {
        let sib = side(node, doc);
        while (sib) {
          node = sib;
          const result = accept(node);
          if (result === 1) { current = node; return node; }
          sib = pick(node);
          if (result === 2 || !sib) sib = side(node, doc);
        }
        node = parentOf(node, doc);
        if (node === null || node === root) return null;
        if (accept(node) === 1) return null;
      }
    }
    define("nextSibling", function() { return sibling(true); });
    define("previousSibling", function() { return sibling(false); });
    return w;
  }
  return create;
})(this)`)
	if err != nil {
		panic(err)
	}
	fn, ok := jswani.AssertFunction(v)
	if !ok {
		panic("treewalker: factory is not a function")
	}
	return fn
}
