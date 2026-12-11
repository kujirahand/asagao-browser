//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// installDOMSelection provides script-managed ranges independently of the
// viewer's pointer selection. Range geometry and live mutation are unsupported.
func installDOMSelection(vm *jswani.Runtime, document, window *jswani.Object) {
	_, err := vm.RunScript("DOM selection", `(function(document, window) {
  document.createRange = function() {
    return {
      startContainer: document, startOffset: 0,
      endContainer: document, endOffset: 0,
      get collapsed() {
        return this.startContainer === this.endContainer && this.startOffset === this.endOffset;
      },
      get commonAncestorContainer() {
        for (let n = this.startContainer; n; n = n.parentNode) {
          if (n.contains(this.endContainer)) return n;
        }
        return document;
      },
      selectNodeContents(node) {
        this.startContainer = this.endContainer = node;
        this.startOffset = 0;
        this.endOffset = node.nodeType === 3 ? node.textContent.length : node.childNodes.length;
      },
      collapse(toStart) {
        if (toStart) {
          this.endContainer = this.startContainer;
          this.endOffset = this.startOffset;
        } else {
          this.startContainer = this.endContainer;
          this.startOffset = this.endOffset;
        }
      }
    };
  };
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
