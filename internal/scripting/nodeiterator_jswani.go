//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// nodeIteratorFactory bundles the two entry points defined by
// installNodeIterator: the factory behind document.createNodeIterator
// and the pre-remove dispatcher the Go mutation paths call before a
// node is detached.
type nodeIteratorFactory struct {
	create    jswani.Callable
	preRemove jswani.Callable
}

// installNodeIterator defines the NodeIterator global (Issue #860) and
// returns the factory behind document.createNodeIterator:
// factory(document, root, whatToShow, filter). Like TreeWalker, the
// iterator is written in JavaScript over the node wrappers' own
// properties, so filter callbacks run as ordinary script code and
// every traversal recomputes its answer from the live tree.
//
// Removal handling follows the DOM spec's NodeIterator pre-remove
// steps: every iterator registers an adjuster in a per-runtime set,
// and the Go side calls the returned preRemove dispatcher with a node
// just before it is detached (see detach and docBinding.preRemove).
// The adjuster retargets the iterator's reference and candidate
// reference pointers, which is what lets a filter that removes nodes
// mid-traversal (WPT NodeIterator-removal-during-filtering) behave
// per spec. Iterators are never unregistered: detach() is a spec
// no-op, and a session's iterators die with its runtime.
func installNodeIterator(vm *jswani.Runtime) nodeIteratorFactory {
	v, err := vm.RunScript("DOM NodeIterator", `(function(global) {
  function NodeIterator() { throw new TypeError("Illegal constructor"); }
  global.NodeIterator = NodeIterator;
  // Iterators are plain objects made by the factory below, so the
  // prototype needs the tag explicitly for "[object NodeIterator]"
  // (Issue #862), in the same style as the interface prototypes.
  Object.defineProperty(NodeIterator.prototype, Symbol.toStringTag,
    { value: "NodeIterator", configurable: true });

  const live = new Set();
  function preRemoveAll(node) {
    for (const adjust of Array.from(live)) adjust(node);
  }

  // Tree helpers, mirroring treewalker_jswani.go. Documents carry a
  // real child list since Issue #862; the documentElement fallback
  // covers document objects without one.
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
  function lastInclusiveDescendant(n) {
    let d = n;
    while (lastOf(d)) d = lastOf(d);
    return d;
  }

  function create(doc, root, whatToShow, filter) {
    if (root === null || root === undefined || typeof root.nodeType !== "number") {
      throw new TypeError("Failed to execute 'createNodeIterator' on 'Document': parameter 1 is not of type 'Node'.");
    }
    const mask = whatToShow === undefined ? 0xFFFFFFFF : (whatToShow >>> 0);
    const flt = filter === undefined ? null : filter;

    // The iterator's reference pointer (a node plus a
    // pointer-before flag) and, while a traversal is in flight, its
    // candidate reference pointer.
    let refNode = root;
    let refBefore = true;
    let candidate = null;

    function isInclusiveAncestor(a, n) {
      for (let x = n; x !== null; x = parentOf(x, doc)) {
        if (x === a) return true;
      }
      return false;
    }
    function isInRoot(n) { return isInclusiveAncestor(root, n); }

    // First node following node in tree order within root's subtree,
    // or null. node is assumed to be in root's subtree.
    function following(node) {
      const f = firstOf(node);
      if (f) return f;
      for (let t = node; t !== null && t !== root; t = parentOf(t, doc)) {
        const sib = nextSib(t, doc);
        if (sib) return sib;
      }
      return null;
    }
    // First node preceding node in tree order within root's subtree,
    // or null.
    function preceding(node) {
      if (node === root || !isInRoot(node)) return null;
      const sib = prevSib(node, doc);
      if (sib) return lastInclusiveDescendant(sib);
      return parentOf(node, doc);
    }
    // First node following node without descending into it.
    function followingSkipChildren(node) {
      for (let t = node; t !== null; t = parentOf(t, doc)) {
        const sib = nextSib(t, doc);
        if (sib) return sib;
      }
      return null;
    }

    // The spec's "adjust a node pointer" steps, given the node about
    // to be removed. Returns [node, pointerBefore].
    function adjust(node, before, toBeRemoved) {
      if (!isInclusiveAncestor(toBeRemoved, node) ||
          isInclusiveAncestor(toBeRemoved, root)) {
        return [node, before];
      }
      if (before) {
        let cand = followingSkipChildren(toBeRemoved);
        while (cand !== null) {
          if (isInRoot(cand) && !isInclusiveAncestor(toBeRemoved, cand)) {
            return [cand, true];
          }
          cand = followingSkipChildren(cand);
        }
      }
      const prev = prevSib(toBeRemoved, doc);
      const newNode = prev === null ? parentOf(toBeRemoved, doc)
                                    : lastInclusiveDescendant(prev);
      return [newNode, false];
    }

    // The NodeIterator pre-remove steps for this iterator.
    function preRemove(toBeRemoved) {
      const r = adjust(refNode, refBefore, toBeRemoved);
      refNode = r[0]; refBefore = r[1];
      if (candidate !== null) {
        const c = adjust(candidate.node, candidate.before, toBeRemoved);
        candidate = { node: c[0], before: c[1] };
      }
    }

    // filter(node) with the traverser "filter a node" steps: types
    // outside whatToShow are skipped, the active flag turns a
    // re-entrant filter call into an InvalidStateError, and the
    // callback's return is read as a WebIDL unsigned short. For a
    // NodeIterator only FILTER_ACCEPT matters to traversal; REJECT
    // and SKIP are equivalent.
    let active = false;
    function filterNode(node) {
      if ((mask & (1 << (node.nodeType - 1))) === 0) return 3;
      if (flt === null) return 1;
      if (active) {
        // A real DOMException (name and legacy code), as
        // assert_throws_dom in WPT checks both.
        if (typeof DOMException === "function") {
          throw new DOMException("Failed to execute 'acceptNode' on 'NodeFilter': The NodeIterator is already active.", "InvalidStateError");
        }
        const e = new Error("Failed to execute 'acceptNode' on 'NodeFilter': The NodeIterator is already active.");
        e.name = "InvalidStateError";
        throw e;
      }
      active = true;
      let r;
      try {
        r = typeof flt === "function" ? flt(node) : flt.acceptNode(node);
      } finally {
        active = false;
      }
      // The raw WebIDL unsigned short (ToUint16): only FILTER_ACCEPT
      // (1) accepts; REJECT, SKIP and 0 (a callback returning false
      // or undefined) are all equivalent for a NodeIterator.
      r = Number(r);
      r = isFinite(r) ? ((Math.trunc(r) % 65536) + 65536) % 65536 : 0;
      return r;
    }

    // The spec's traverse steps. The candidate pointer is kept in
    // locals as well as in the candidate field (which pre-remove
    // adjusts), so a filter callback that re-enters this iterator
    // and clobbers the field cannot corrupt the in-flight walk.
    function traverse(type) {
      let candNode = refNode;
      let candBefore = refBefore;
      candidate = { node: candNode, before: candBefore };
      let result = null;
      try {
        for (;;) {
          if (type === "next") {
            if (!candBefore) {
              const f = following(candNode);
              if (f === null) break;
              candNode = f;
            }
            candBefore = false;
          } else {
            if (candBefore) {
              const p = preceding(candNode);
              if (p === null) break;
              candNode = p;
            }
            candBefore = true;
          }
          candidate = { node: candNode, before: candBefore };
          const fr = filterNode(candNode);
          if (candidate === null) {
            candidate = { node: candNode, before: candBefore };
          }
          if (fr === 1) {
            // The reference becomes the (possibly pre-remove
            // adjusted) candidate pointer, while the return value
            // is the node that was filtered.
            refNode = candidate.node;
            refBefore = candidate.before;
            result = candNode;
            break;
          }
          candNode = candidate.node;
          candBefore = candidate.before;
        }
      } catch (e) {
        candidate = null;
        throw e;
      }
      candidate = null;
      return result;
    }

    const it = Object.create(NodeIterator.prototype);
    Object.defineProperties(it, {
      root: { value: root, enumerable: true },
      whatToShow: { value: mask, enumerable: true },
      filter: { value: flt, enumerable: true },
      referenceNode: {
        get() { return refNode; },
        enumerable: true
      },
      pointerBeforeReferenceNode: {
        get() { return refBefore; },
        enumerable: true
      }
    });
    const define = function(name, fn) {
      Object.defineProperty(it, name, { value: fn, enumerable: true, writable: true, configurable: true });
    };
    define("nextNode", function() { return traverse("next"); });
    define("previousNode", function() { return traverse("previous"); });
    define("detach", function() { /* The spec's detach() is a no-op. */ });
    live.add(preRemove);
    return it;
  }
  return { create: create, preRemove: preRemoveAll };
})(this)`)
	if err != nil {
		panic(err)
	}
	obj := v.ToObject(vm)
	createFn, ok := jswani.AssertFunction(obj.Get("create"))
	if !ok {
		panic("nodeiterator: factory is not a function")
	}
	preRemoveFn, ok := jswani.AssertFunction(obj.Get("preRemove"))
	if !ok {
		panic("nodeiterator: preRemove is not a function")
	}
	return nodeIteratorFactory{create: createFn, preRemove: preRemoveFn}
}
