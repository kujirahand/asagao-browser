//go:build browser

package viewer

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
)

// resolveTargetName returns the effective browsing-context target
// for a link or form submission (Issue #176): the element's own
// target (formtarget for a submit button) when the attribute is
// present — an explicitly empty value counts and means the current
// tab — then the document's <base target>, then "" (the current
// tab).
func resolveTargetName(own string, ownPresent bool, baseTarget string) string {
	if ownPresent {
		return strings.TrimSpace(own)
	}
	return strings.TrimSpace(baseTarget)
}

// targetOpensNewTab reports whether an effective target opens a
// new tab. _self, _parent and _top all mean the current tab (the
// viewer has no frames); _blank and any named target open a new
// tab. Unlike real browsers, a named target is not reused: every
// activation opens a fresh tab.
func targetOpensNewTab(target string) bool {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "", "_self", "_parent", "_top":
		return false
	}
	return true
}

// targetIsInPageFrame reports whether target names an <iframe> or <frame>
// of the current document. Such a submission is meant for that frame.
// Loading into frames belongs to Issue #787 stage 2 (iframes with src),
// so the viewer drops the submission rather than navigating the top page
// or opening a tab (Issue #806: Rakuten Tag Manager's beacon form posts
// into a hidden iframe).
func (st *browserState) targetIsInPageFrame(target string) bool {
	if st.page.parsed != nil && st.page.parsed.Doc != nil {
		return st.page.parsed.Doc.InPageFrameTarget(target)
	}
	if st.page.doc != nil && st.page.doc.DOM != nil {
		return st.page.doc.DOM.InPageFrameTarget(target)
	}
	return false
}

// submitDisp says what to do with a built form submission.
type submitDisp int

const (
	submitSameTab   submitDisp = iota // navigate the current tab
	submitNewTab                      // open it in a new tab
	submitSkipFrame                   // aimed at an in-page frame: drop it
)

// submitDisposition decides how a submission with the given effective
// target is carried out. The in-page frame check comes first, so a name
// that matches an iframe never opens a tab.
func (st *browserState) submitDisposition(target string) submitDisp {
	switch {
	case st.targetIsInPageFrame(target):
		return submitSkipFrame
	case targetOpensNewTab(target):
		return submitNewTab
	}
	return submitSameTab
}

// baseTarget returns the current page's <base target>, or "".
func (st *browserState) baseTarget() string {
	if st.page.parsed != nil {
		return st.page.parsed.Doc.BaseTarget()
	}
	if st.page.doc != nil {
		return st.page.doc.DOM.BaseTarget()
	}
	return ""
}

// linkTargetName returns the effective target of a link node.
func (st *browserState) linkTargetName(a *dom.Node) string {
	own, present := a.Attr["target"]
	return resolveTargetName(own, present, st.baseTarget())
}

// formTargetName returns the effective target of a submission of f without
// a submitter: the form's target, then <base target>.
func (st *browserState) formTargetName(f *dom.Node) string {
	if own, present := f.Attr["target"]; present {
		return resolveTargetName(own, true, "")
	}
	return st.baseTarget()
}

// submitTargetName returns the effective target of the submission
// started by button btn: its formtarget, then the form's target,
// then <base target>.
func (st *browserState) submitTargetName(btn *dom.Node) string {
	if own, present := btn.Attr["formtarget"]; present {
		return resolveTargetName(own, true, "")
	}
	if f := form.Owner(st.page.doc.DOM, btn); f != nil {
		if own, present := f.Attr["target"]; present {
			return resolveTargetName(own, true, "")
		}
	}
	return st.baseTarget()
}
