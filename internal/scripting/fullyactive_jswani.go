//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Fully active documents (Issue #881). The DOM inner invoke step skips
// a listener when the document of the event's target, or the document
// the callback belongs to, is not fully active: its browsing context
// was removed (the iframe left its document) or navigated away. A
// frame sub-session knows its parent session and the iframe element
// it runs for (frameParent / frameEl, set by runFrame), which is the
// lineage these checks walk up. The checks read the state at the
// moment each listener is about to run, so an adoption or a frame
// removal during the dispatch applies to the listeners after it.

// docFullyActive reports whether this session's own document is fully
// active: a top-level document always is; a frame document is while
// its frame still shows it (the parent's frameState for frameEl still
// runs this session) and the iframe is in a fully active tree of the
// parent.
func (s *jswaniSession) docFullyActive() bool {
	p := s.frameParent
	if p == nil {
		return true
	}
	p.framesMu.Lock()
	fr := p.frames[s.frameEl]
	p.framesMu.Unlock()
	if fr == nil || fr.sub != s {
		// The frame navigated (or was rebuilt) to another document.
		return false
	}
	return p.treeActive(s.frameEl)
}

// frameDocActive reports whether the document of frame fr (as seen
// from this session: its contentDocument view and window) is fully
// active: fr is still the current state of its element, and the
// element is in a fully active tree.
func (s *jswaniSession) frameDocActive(fr *frameState) bool {
	s.framesMu.Lock()
	cur := s.frames[fr.el]
	s.framesMu.Unlock()
	if cur != fr {
		// This frame state was dropped and rebuilt (navigation).
		return false
	}
	return s.treeActive(fr.el)
}

// treeActive reports whether node n sits in a fully active tree of
// this session: the main document's tree, or the tree of a frame
// document whose frame is fully active. A node whose tree is neither
// (a detached subtree) is not.
func (s *jswaniSession) treeActive(n *dom.Node) bool {
	root := dom.RootOf(n)
	if root == s.b.root {
		return s.docFullyActive()
	}
	s.framesMu.Lock()
	fr := s.frameRoots[root]
	s.framesMu.Unlock()
	if fr != nil {
		return s.frameDocActive(fr)
	}
	return false
}

// docActive reports whether the document object d is fully active.
// A document that is not tied to a browsing context of this session
// (a detached document) follows this session's own document.
func (s *jswaniSession) docActive(d *jswani.Object) bool {
	if d == nil || d == s.b.doc {
		return s.docFullyActive()
	}
	if sub, ok := s.translatedDocs[d]; ok {
		return sub.docFullyActive()
	}
	// A frame document is checked before the listener-table
	// stand-ins: a contentDocument that got a listener also has a
	// stand-in, but its activity is its frame's.
	if fr, ok := s.frameDocs[d]; ok {
		return s.frameDocActive(fr)
	}
	if _, ok := s.docStandins[d]; ok {
		return s.docFullyActive()
	}
	return true
}

// targetActiveNow reports whether the document of the target of the
// event st is dispatching is fully active right now.
func (s *jswaniSession) targetActiveNow(st *eventState) bool {
	t := st.targetNode
	if t == nil {
		// Standalone targets are checked by their own dispatch path.
		return true
	}
	if t == s.winNode || t == s.docNode {
		return s.docFullyActive()
	}
	if v, ok := s.standinWins[t]; ok {
		if o, ok := v.AsObject(); ok {
			if fr := s.winStandins[o]; fr != nil {
				return s.frameDocActive(fr)
			}
		}
		return true
	}
	if d, ok := s.standinDocs[t]; ok {
		return s.docActive(d)
	}
	return s.docActive(s.b.ownerDocOf(t))
}

// valueHome returns the session a callback value was created in when
// it came from another session (a proxy registered in remoteHome), or
// nil when it belongs to this session.
func (s *jswaniSession) valueHome(v jswani.Value) *jswaniSession {
	o, ok := v.AsObject()
	if !ok || o == nil {
		return nil
	}
	return s.remoteHome[o]
}

// winStandinFor returns the listener-table key standing for frame
// fr's window object, creating it on first use, so listeners added
// on a frame's window are kept apart from the top-level window's.
func (s *jswaniSession) winStandinFor(fr *frameState) *dom.Node {
	if fr.winStandin != nil {
		return fr.winStandin
	}
	if prev, ok := s.winStandins[fr.win]; ok && prev.winStandin != nil {
		fr.winStandin = prev.winStandin
		return fr.winStandin
	}
	n := &dom.Node{}
	fr.winStandin = n
	s.winStandins[fr.win] = fr
	s.standinWins[n] = fr.win.Val()
	return n
}
