//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// slotchange delivery (Issue #956). docBinding.checkSlotSignals and
// noteSlotChange detect slot changes and call slotChanged
// (signalSlotChange), which adds the slot to the signal slots: an
// ordered list (slotSignalOrder) with a set (slotSignalSet) for
// deduplication. The signals are fired as in the DOM's "notify
// mutation observers" (deliverMutationObservers): the notify swaps
// the list and set out as a whole before running any observer
// callback and fires slotchange for the taken slots after all
// callbacks, so slots signalled by a callback wait for the next
// notify, and each notify round delivers in that round's signal
// order. signalSlotChange queues that same notify microtask, so
// slotchange also fires on pages with no MutationObserver at all.
// Each firing sends one slotchange event per signalled slot, so
// several changes inside one task coalesce into one event.

// signalSlotChange is docBinding.slotChanged: it appends slot to the
// signal slots (once per round) and makes sure the notify microtask
// is queued.
func (s *jswaniSession) signalSlotChange(slot *dom.Node) {
	if s.slotSignalSet == nil {
		s.slotSignalSet = map[*dom.Node]bool{}
	}
	if !s.slotSignalSet[slot] {
		s.slotSignalSet[slot] = true
		s.slotSignalOrder = append(s.slotSignalOrder, slot)
	}
	s.queueMutationNotify()
}

// takeSlotSignals returns the signal slots in signal order and starts
// a fresh list and set, so signals raised by callbacks during delivery
// start a new round and delivered slots leave no reference behind.
func (s *jswaniSession) takeSlotSignals() []*dom.Node {
	batch := s.slotSignalOrder
	s.slotSignalOrder = nil
	s.slotSignalSet = map[*dom.Node]bool{}
	return batch
}

// fireSlotChanges fires slotchange at each slot of batch, in the
// order the slots were signalled this round (the DOM's signal slot
// list order). The event bubbles, is not composed and is not
// cancelable.
func (s *jswaniSession) fireSlotChanges(batch []*dom.Node) {
	for _, slot := range batch {
		ev, st := s.newEvent(nil, "slotchange", true, false, nil, nil)
		st.trusted = true
		var ran, prevented bool
		s.dispatchEventInternal(ev, st, slot, &ran, &prevented)
	}
}
