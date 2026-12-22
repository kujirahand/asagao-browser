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
    }
  };
  window.getSelection = document.getSelection = function() { return selection; };
})(document, window);`)
	if err != nil {
		panic(err)
	}
}
