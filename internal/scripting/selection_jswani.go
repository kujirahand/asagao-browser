//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// installDOMSelection provides the script-facing Selection object,
// independently of the viewer's pointer selection. Ranges themselves
// are the full implementation in domrange_jswani.go (installed per
// document as createRange); the Selection here just holds one.
func installDOMSelection(vm *jswani.Runtime, document, window *jswani.Object) {
	_, err := vm.RunScript("DOM selection", `(function(document, window) {
  let range = null;
  const selection = {
    get rangeCount() { return range === null ? 0 : 1; },
    get isCollapsed() { return range === null || range.collapsed; },
    removeAllRanges() { range = null; },
    addRange(value) { if (range === null) range = value; },
    getRangeAt(index) {
      if (index !== 0 || range === null) throw new RangeError("Selection has no range at that index");
      return range;
    },
    // setBaseAndExtent replaces the held range with a new one from
    // anchor to focus (Issue #902). The earlier point becomes the
    // start, so a backward selection (focus before anchor) still spans
    // both points. Points in different roots go through Range's
    // setStart / setEnd, which collapse the range to one of them, as
    // the Selection API specifies.
    setBaseAndExtent(anchorNode, anchorOffset, focusNode, focusOffset) {
      anchorOffset = anchorOffset >>> 0;
      focusOffset = focusOffset >>> 0;
      const lengthOf = function(n) {
        const t = n.nodeType;
        return (t === 3 || t === 4 || t === 7 || t === 8) ? n.length : n.childNodes.length;
      };
      if (anchorOffset > lengthOf(anchorNode) || focusOffset > lengthOf(focusNode))
        throw new DOMException("Failed to execute 'setBaseAndExtent' on 'Selection': The offset is out of bounds.", "IndexSizeError");
      let focusFirst = false;
      try {
        const probe = document.createRange();
        probe.setStart(anchorNode, anchorOffset);
        focusFirst = probe.comparePoint(focusNode, focusOffset) === -1;
      } catch (e) {
        // Different tree or doctype point: keep anchor-first order.
      }
      const r = document.createRange();
      if (focusFirst) {
        r.setStart(focusNode, focusOffset);
        r.setEnd(anchorNode, anchorOffset);
      } else {
        r.setStart(anchorNode, anchorOffset);
        r.setEnd(focusNode, focusOffset);
      }
      range = r;
    }
  };
  window.getSelection = document.getSelection = function() { return selection; };
})(document, window);`)
	if err != nil {
		panic(err)
	}
}
