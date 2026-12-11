//go:build asagao_js

package scripting

import "github.com/kujirahand/jswani-go/jswani"

// newLiveIterator returns an iterator that reads the latest snapshot on
// every next() call, so elements added while iterating become visible,
// matching the URLSearchParams iterator (Issue #266). The iterator is
// itself iterable: its [Symbol.iterator] returns itself.
func newLiveIterator(vm *jswani.Runtime, snapshot func() []jswani.Value) *jswani.Object {
	it := vm.NewObject()
	index := 0
	done := false

	_ = it.Set("next", func() *jswani.Object {
		result := vm.NewObject()
		if !done {
			values := snapshot()
			if index < len(values) {
				_ = result.Set("value", values[index])
				index++
				_ = result.Set("done", false)
				return result
			}
			done = true
		}
		_ = result.Set("value", jswani.Undefined())
		_ = result.Set("done", true)
		return result
	})
	_ = it.SetSymbol(jswani.SymIterator, func() *jswani.Object { return it })
	return it
}
