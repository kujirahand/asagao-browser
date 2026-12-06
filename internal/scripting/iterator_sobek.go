//go:build asagao_js

package scripting

import "github.com/grafana/sobek"

// newLiveIterator returns an iterator that reads the latest snapshot on
// every next() call, so elements added while iterating become visible,
// matching the URLSearchParams iterator (Issue #266). The iterator is
// itself iterable: its [Symbol.iterator] returns itself.
func newLiveIterator(vm *sobek.Runtime, snapshot func() []sobek.Value) *sobek.Object {
	it := vm.NewObject()
	index := 0
	done := false

	_ = it.Set("next", func() *sobek.Object {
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
		_ = result.Set("value", sobek.Undefined())
		_ = result.Set("done", true)
		return result
	})
	_ = it.SetSymbol(sobek.SymIterator, func() *sobek.Object { return it })
	return it
}
