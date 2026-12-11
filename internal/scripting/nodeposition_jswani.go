//go:build asagao_js

package scripting

import (
	"reflect"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Document position bitmask values for Node.compareDocumentPosition.
const (
	docPosDisconnected           = 1
	docPosPreceding              = 2
	docPosFollowing              = 4
	docPosContains               = 8
	docPosContainedBy            = 16
	docPosImplementationSpecific = 32
)

// disconnectedPosition is the bitmask for nodes in different
// trees. The spec leaves the order bit implementation-defined, but
// it must be consistent: the reverse call must report the opposite
// direction. Pointer order gives a stable, antisymmetric choice
// (Sol review, Issue #490).
func disconnectedPosition(n, other *dom.Node) int {
	if reflect.ValueOf(other).Pointer() < reflect.ValueOf(n).Pointer() {
		return docPosDisconnected | docPosImplementationSpecific | docPosPreceding
	}
	return docPosDisconnected | docPosImplementationSpecific | docPosFollowing
}

// compareDocumentPosition returns the spec bitmask describing how
// other sits relative to n: 0 for the same node, CONTAINS|PRECEDING
// for an ancestor, CONTAINED_BY|FOLLOWING for a descendant, and
// PRECEDING / FOLLOWING by document order otherwise.
func compareDocumentPosition(n, other *dom.Node) int {
	if n == other {
		return 0
	}
	for a := n; a != nil; a = a.Parent {
		if a == other {
			return docPosContains | docPosPreceding
		}
	}
	for a := other; a != nil; a = a.Parent {
		if a == n {
			return docPosContainedBy | docPosFollowing
		}
	}
	path := func(x *dom.Node) []*dom.Node {
		var out []*dom.Node
		for a := x; a != nil; a = a.Parent {
			out = append(out, a)
		}
		// Reverse into root-first order.
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return out
	}
	pn, po := path(n), path(other)
	if len(pn) == 0 || len(po) == 0 || pn[0] != po[0] {
		return disconnectedPosition(n, other)
	}
	// Find the first divergence; the child indices there decide
	// the order. One path is not a prefix of the other here (the
	// ancestor cases returned above).
	i := 0
	for i < len(pn) && i < len(po) && pn[i] == po[i] {
		i++
	}
	if i >= len(pn) || i >= len(po) {
		return disconnectedPosition(n, other)
	}
	parent := pn[i-1]
	var in, io int
	for j, c := range parent.Children {
		if c == pn[i] {
			in = j
		}
		if c == po[i] {
			io = j
		}
	}
	if io < in {
		return docPosPreceding
	}
	return docPosFollowing
}
