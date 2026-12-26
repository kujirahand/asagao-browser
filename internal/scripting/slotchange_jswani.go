//go:build asagao_js

package scripting

import (
	"sort"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// slotchange delivery (Issue #956). docBinding.checkSlotSignals and
// noteSlotChange detect slot changes and call slotChanged
// (signalSlotChange), which adds the slot to the signal slots
// (slotPending). The signals are fired as in the DOM's "notify
// mutation observers" (deliverMutationObservers): the notify takes the
// pending signal slots before running any observer callback and fires
// slotchange for them after all callbacks, so slots signalled by a
// callback wait for the next notify. signalSlotChange queues that same
// notify microtask, so slotchange also fires on pages with no
// MutationObserver at all. Each firing sends one slotchange event per
// signalled slot, in the order the slots were signalled, so several changes
// inside one task coalesce into one event.

// signalSlotChange is docBinding.slotChanged: it adds slot to the
// signal slots and makes sure the notify microtask is queued.
func (s *jswaniSession) signalSlotChange(slot *dom.Node) {
	if s.slotSignalSeq == nil {
		s.slotSignalSeq = map[*dom.Node]int64{}
	}
	if _, ok := s.slotSignalSeq[slot]; !ok {
		s.slotSeq++
		s.slotSignalSeq[slot] = s.slotSeq
	}
	if s.slotPending == nil {
		s.slotPending = map[*dom.Node]bool{}
	}
	s.slotPending[slot] = true
	s.queueMutationNotify()
}

// takeSlotSignals returns the pending signal slots and starts a fresh
// set for signals raised from now on.
func (s *jswaniSession) takeSlotSignals() map[*dom.Node]bool {
	batch := s.slotPending
	s.slotPending = map[*dom.Node]bool{}
	return batch
}

// fireSlotChanges fires slotchange at each slot of batch, in the
// order the slots were signalled (the DOM's signal slot list order).
// The event bubbles, is not composed and is not cancelable.
func (s *jswaniSession) fireSlotChanges(batch map[*dom.Node]bool) {
	if len(batch) == 0 {
		return
	}
	slots := make([]*dom.Node, 0, len(batch))
	for slot := range batch {
		slots = append(slots, slot)
	}
	sort.SliceStable(slots, func(i, j int) bool {
		return s.slotSignalSeq[slots[i]] < s.slotSignalSeq[slots[j]]
	})
	for _, slot := range slots {
		ev, st := s.newEvent(nil, "slotchange", true, false, nil, nil)
		st.trusted = true
		var ran, prevented bool
		s.dispatchEventInternal(ev, st, slot, &ran, &prevented)
	}
}
