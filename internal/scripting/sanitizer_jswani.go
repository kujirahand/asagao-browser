//go:build asagao_js

package scripting

import (
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/kujirahand/jswani-go/jswani"
)

// Sanitizer (Issue #953, part 1): the Sanitizer interface of the HTML
// Standard's Sanitizer API. A Sanitizer holds a canonical, valid
// SanitizerConfig as a Go value (sanitizerConfig) behind its handle;
// the constructor converts and canonicalizes a dictionary (or takes
// the built-in safe default configuration), get() hands out a sorted
// copy, and the modifier methods edit the Go value following the
// spec's steps, reporting whether anything changed.
//
// Sanitizing itself (setHTML, Document.parseHTML) is part 2, in
// sanitize_jswani.go; it takes its configuration from
// sanitizerConfigFrom, which accepts a Sanitizer, a SanitizerConfig
// dictionary or the "default" preset, and runs removeUnsafe on the copy
// it gets for the safe methods.
//
// Canonicalization keeps names as given: the spec does not lowercase
// element or attribute names, and the WPT expectations keep mixed-case
// names such as foreignObject and viewBox.

// sanOpt is a dictionary member that may be absent, so an absent
// list or boolean is distinguishable from an empty list or false.
type sanOpt[T any] struct {
	ok bool
	v  T
}

func sanSome[T any](v T) sanOpt[T] { return sanOpt[T]{ok: true, v: v} }

// sanitizerName is a canonical SanitizerElementNamespace or
// SanitizerAttributeNamespace. Canonicalization turns an empty
// namespace into null, so ns == "" stands for the null namespace.
type sanitizerName struct {
	name string
	ns   string
}

// sanitizerElement is a canonical SanitizerElementNamespaceWithAttributes:
// an element with its optional per-element attribute lists.
type sanitizerElement struct {
	sanitizerName
	attributes       sanOpt[[]sanitizerName]
	removeAttributes sanOpt[[]sanitizerName]
}

// sanitizerConfig is a SanitizerConfig. Processing instructions are
// kept by target.
type sanitizerConfig struct {
	elements                     sanOpt[[]sanitizerElement]
	removeElements               sanOpt[[]sanitizerName]
	replaceWithChildrenElements  sanOpt[[]sanitizerName]
	processingInstructions       sanOpt[[]string]
	removeProcessingInstructions sanOpt[[]string]
	attributes                   sanOpt[[]sanitizerName]
	removeAttributes             sanOpt[[]sanitizerName]
	comments                     sanOpt[bool]
	dataAttributes               sanOpt[bool]
	javascriptURLs               sanOpt[bool]
}

// --- name lists ---------------------------------------------------

func indexName(list []sanitizerName, n sanitizerName) int {
	for i, x := range list {
		if x == n {
			return i
		}
	}
	return -1
}

func containsName(list []sanitizerName, n sanitizerName) bool { return indexName(list, n) >= 0 }

// removeName removes n from *list and reports whether it was there.
// A valid list has no duplicates, so the first match is the only one.
func removeName(list *[]sanitizerName, n sanitizerName) bool {
	i := indexName(*list, n)
	if i < 0 {
		return false
	}
	*list = append((*list)[:i:i], (*list)[i+1:]...)
	return true
}

// removeOptName removes n from an optional list; an absent list has
// nothing to remove.
func removeOptName(o *sanOpt[[]sanitizerName], n sanitizerName) bool {
	return o.ok && removeName(&o.v, n)
}

func hasDuplicateNames(list []sanitizerName) bool {
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			if list[i] == list[j] {
				return true
			}
		}
	}
	return false
}

func namesIntersect(a, b []sanitizerName) bool {
	for _, x := range a {
		if containsName(b, x) {
			return true
		}
	}
	return false
}

func namesSubset(sub, super []sanitizerName) bool {
	for _, x := range sub {
		if !containsName(super, x) {
			return false
		}
	}
	return true
}

func dedupeNames(list []sanitizerName) []sanitizerName {
	out := []sanitizerName{}
	for _, x := range list {
		if !containsName(out, x) {
			out = append(out, x)
		}
	}
	return out
}

// namesDifference is the items of a not in b, in a's order.
func namesDifference(a, b []sanitizerName) []sanitizerName {
	out := []sanitizerName{}
	for _, x := range a {
		if !containsName(b, x) {
			out = append(out, x)
		}
	}
	return out
}

// namesIntersection is the items of a also in b, in a's order.
func namesIntersection(a, b []sanitizerName) []sanitizerName {
	out := []sanitizerName{}
	for _, x := range a {
		if containsName(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func namesEqual(a, b sanOpt[[]sanitizerName]) bool {
	if a.ok != b.ok || len(a.v) != len(b.v) {
		return false
	}
	for i := range a.v {
		if a.v[i] != b.v[i] {
			return false
		}
	}
	return true
}

func cloneNames(o sanOpt[[]sanitizerName]) sanOpt[[]sanitizerName] {
	if !o.ok {
		return o
	}
	return sanSome(append([]sanitizerName{}, o.v...))
}

func cloneStrings(o sanOpt[[]string]) sanOpt[[]string] {
	if !o.ok {
		return o
	}
	return sanSome(append([]string{}, o.v...))
}

func indexString(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

func hasDuplicateStrings(list []string) bool {
	for i := range list {
		if indexString(list[i+1:], list[i]) >= 0 {
			return true
		}
	}
	return false
}

// isCustomDataAttribute reports whether n is a custom data attribute:
// in no namespace, named "data-" plus at least one character, with no
// ASCII upper alpha.
func isCustomDataAttribute(n sanitizerName) bool {
	if n.ns != "" || len(n.name) <= len("data-") || !strings.HasPrefix(n.name, "data-") {
		return false
	}
	for i := 0; i < len(n.name); i++ {
		if c := n.name[i]; 'A' <= c && c <= 'Z' {
			return false
		}
	}
	return true
}

func removeDataAttributes(list []sanitizerName) []sanitizerName {
	out := []sanitizerName{}
	for _, x := range list {
		if !isCustomDataAttribute(x) {
			out = append(out, x)
		}
	}
	return out
}

// --- element lists ------------------------------------------------

func indexElement(list []sanitizerElement, n sanitizerName) int {
	for i, e := range list {
		if e.sanitizerName == n {
			return i
		}
	}
	return -1
}

func elementNames(list []sanitizerElement) []sanitizerName {
	out := make([]sanitizerName, len(list))
	for i, e := range list {
		out[i] = e.sanitizerName
	}
	return out
}

func (e sanitizerElement) clone() sanitizerElement {
	e.attributes = cloneNames(e.attributes)
	e.removeAttributes = cloneNames(e.removeAttributes)
	return e
}

func (e sanitizerElement) equal(o sanitizerElement) bool {
	return e.sanitizerName == o.sanitizerName &&
		namesEqual(e.attributes, o.attributes) && namesEqual(e.removeAttributes, o.removeAttributes)
}

// clone is a deep copy: a Sanitizer's configuration, the built-in
// configurations and the copies handed to part 2 never share lists.
func (c *sanitizerConfig) clone() *sanitizerConfig {
	d := *c
	if c.elements.ok {
		els := make([]sanitizerElement, len(c.elements.v))
		for i, e := range c.elements.v {
			els[i] = e.clone()
		}
		d.elements = sanSome(els)
	}
	d.removeElements = cloneNames(c.removeElements)
	d.replaceWithChildrenElements = cloneNames(c.replaceWithChildrenElements)
	d.processingInstructions = cloneStrings(c.processingInstructions)
	d.removeProcessingInstructions = cloneStrings(c.removeProcessingInstructions)
	d.attributes = cloneNames(c.attributes)
	d.removeAttributes = cloneNames(c.removeAttributes)
	return &d
}

// --- canonicalize and validate --------------------------------------

// canonicalize fills in the members a canonical configuration always
// has ("canonicalize the configuration"); the items themselves were
// canonicalized when they were read. allow is the
// allowCommentsPIsAndDataAttributes flag: true for the Sanitizer
// constructor and the unsafe entry points, false for the safe ones.
func (c *sanitizerConfig) canonicalize(allow bool) {
	if !c.elements.ok && !c.removeElements.ok {
		c.removeElements = sanSome([]sanitizerName{})
	}
	if !c.processingInstructions.ok && !c.removeProcessingInstructions.ok {
		if allow {
			c.removeProcessingInstructions = sanSome([]string{})
		} else {
			c.processingInstructions = sanSome([]string{})
		}
	}
	if !c.attributes.ok && !c.removeAttributes.ok {
		c.removeAttributes = sanSome([]sanitizerName{})
	}
	if !c.comments.ok {
		c.comments = sanSome(allow)
	}
	// dataAttributes only goes with an attribute allow-list; next to
	// removeAttributes it stays absent (and is invalid if given).
	if c.attributes.ok && !c.dataAttributes.ok {
		c.dataAttributes = sanSome(allow)
	}
	if !c.javascriptURLs.ok {
		c.javascriptURLs = sanSome(true)
	}
}

// sanitizerNonReplaceable is the built-in non-replaceable elements
// list: replaceWithChildrenElements may not contain them.
var sanitizerNonReplaceable = []sanitizerName{
	{"html", nsXHTML}, {"svg", nsSVG}, {"math", nsMathML},
}

// valid reports whether a canonical configuration is valid.
func (c *sanitizerConfig) valid() bool {
	if c.elements.ok == c.removeElements.ok ||
		c.processingInstructions.ok == c.removeProcessingInstructions.ok ||
		c.attributes.ok == c.removeAttributes.ok {
		return false
	}
	if c.elements.ok {
		if hasDuplicateNames(elementNames(c.elements.v)) {
			return false
		}
	} else if hasDuplicateNames(c.removeElements.v) {
		return false
	}
	if c.replaceWithChildrenElements.ok {
		rwc := c.replaceWithChildrenElements.v
		if hasDuplicateNames(rwc) || namesIntersect(rwc, sanitizerNonReplaceable) {
			return false
		}
		if c.elements.ok {
			if namesIntersect(elementNames(c.elements.v), rwc) {
				return false
			}
		} else if namesIntersect(c.removeElements.v, rwc) {
			return false
		}
	}
	if c.processingInstructions.ok {
		if hasDuplicateStrings(c.processingInstructions.v) {
			return false
		}
	} else if hasDuplicateStrings(c.removeProcessingInstructions.v) {
		return false
	}
	if c.attributes.ok {
		if hasDuplicateNames(c.attributes.v) || !c.dataAttributes.ok {
			return false
		}
		data := c.dataAttributes.v
		if c.elements.ok {
			for _, e := range c.elements.v {
				if hasDuplicateNames(e.attributes.v) || hasDuplicateNames(e.removeAttributes.v) ||
					namesIntersect(c.attributes.v, e.attributes.v) ||
					!namesSubset(e.removeAttributes.v, c.attributes.v) {
					return false
				}
				if data && len(removeDataAttributes(e.attributes.v)) != len(e.attributes.v) {
					return false
				}
			}
		}
		if data && len(removeDataAttributes(c.attributes.v)) != len(c.attributes.v) {
			return false
		}
		return true
	}
	if hasDuplicateNames(c.removeAttributes.v) {
		return false
	}
	if c.elements.ok {
		for _, e := range c.elements.v {
			if (e.attributes.ok && e.removeAttributes.ok) ||
				hasDuplicateNames(e.attributes.v) || hasDuplicateNames(e.removeAttributes.v) ||
				namesIntersect(c.removeAttributes.v, e.attributes.v) ||
				namesIntersect(c.removeAttributes.v, e.removeAttributes.v) {
				return false
			}
		}
	}
	return !c.dataAttributes.ok
}

// set canonicalizes c and reports whether it is then valid ("set a
// configuration").
func (c *sanitizerConfig) set(allow bool) bool {
	c.canonicalize(allow)
	return c.valid()
}

// --- modifiers ----------------------------------------------------

// allowElement is allowElement(): e is canonical.
func (c *sanitizerConfig) allowElement(e sanitizerElement) bool {
	e = e.clone()
	if c.elements.ok {
		modified := removeOptName(&c.replaceWithChildrenElements, e.sanitizerName)
		// Keep the per-element lists from overlapping the global ones.
		if c.attributes.ok {
			if e.attributes.ok {
				attrs := namesDifference(dedupeNames(e.attributes.v), c.attributes.v)
				if c.dataAttributes.v {
					attrs = removeDataAttributes(attrs)
				}
				e.attributes = sanSome(attrs)
			}
			if e.removeAttributes.ok {
				e.removeAttributes = sanSome(namesIntersection(dedupeNames(e.removeAttributes.v), c.attributes.v))
			}
		} else {
			if e.attributes.ok {
				attrs := namesDifference(dedupeNames(e.attributes.v), e.removeAttributes.v)
				e.removeAttributes = sanOpt[[]sanitizerName]{}
				e.attributes = sanSome(namesDifference(attrs, c.removeAttributes.v))
			}
			if e.removeAttributes.ok {
				e.removeAttributes = sanSome(namesDifference(dedupeNames(e.removeAttributes.v), c.removeAttributes.v))
			}
		}
		i := indexElement(c.elements.v, e.sanitizerName)
		if i < 0 {
			c.elements.v = append(c.elements.v, e)
			return true
		}
		if c.elements.v[i].equal(e) {
			return modified
		}
		c.elements.v = append(append(c.elements.v[:i:i], c.elements.v[i+1:]...), e)
		return true
	}
	// A global remove-list has no per-element attribute lists.
	if e.attributes.ok || len(e.removeAttributes.v) > 0 {
		return false
	}
	modified := removeOptName(&c.replaceWithChildrenElements, e.sanitizerName)
	if !removeOptName(&c.removeElements, e.sanitizerName) {
		return modified
	}
	return true
}

// removeElement is removeElement(): n is canonical.
func (c *sanitizerConfig) removeElement(n sanitizerName) bool {
	modified := removeOptName(&c.replaceWithChildrenElements, n)
	if c.elements.ok {
		i := indexElement(c.elements.v, n)
		if i < 0 {
			return modified
		}
		c.elements.v = append(c.elements.v[:i:i], c.elements.v[i+1:]...)
		return true
	}
	if containsName(c.removeElements.v, n) {
		return modified
	}
	c.removeElements = sanSome(append(c.removeElements.v, n))
	return true
}

// replaceElementWithChildren is replaceElementWithChildren(): n is
// canonical.
func (c *sanitizerConfig) replaceElementWithChildren(n sanitizerName) bool {
	if containsName(sanitizerNonReplaceable, n) || containsName(c.replaceWithChildrenElements.v, n) {
		return false
	}
	removeOptName(&c.removeElements, n)
	if c.elements.ok {
		if i := indexElement(c.elements.v, n); i >= 0 {
			c.elements.v = append(c.elements.v[:i:i], c.elements.v[i+1:]...)
		}
	}
	c.replaceWithChildrenElements = sanSome(append(c.replaceWithChildrenElements.v, n))
	return true
}

// allowProcessingInstruction is allowProcessingInstruction() for the
// target t.
func (c *sanitizerConfig) allowProcessingInstruction(t string) bool {
	if c.processingInstructions.ok {
		if indexString(c.processingInstructions.v, t) >= 0 {
			return false
		}
		c.processingInstructions.v = append(c.processingInstructions.v, t)
		return true
	}
	list := c.removeProcessingInstructions.v
	i := indexString(list, t)
	if i < 0 {
		return false
	}
	c.removeProcessingInstructions.v = append(list[:i:i], list[i+1:]...)
	return true
}

// removeProcessingInstruction is removeProcessingInstruction() for the
// target t.
func (c *sanitizerConfig) removeProcessingInstruction(t string) bool {
	if c.processingInstructions.ok {
		list := c.processingInstructions.v
		i := indexString(list, t)
		if i < 0 {
			return false
		}
		c.processingInstructions.v = append(list[:i:i], list[i+1:]...)
		return true
	}
	if indexString(c.removeProcessingInstructions.v, t) >= 0 {
		return false
	}
	c.removeProcessingInstructions = sanSome(append(c.removeProcessingInstructions.v, t))
	return true
}

// allowAttribute is allowAttribute(): n is canonical.
func (c *sanitizerConfig) allowAttribute(n sanitizerName) bool {
	if c.attributes.ok {
		if c.dataAttributes.v && isCustomDataAttribute(n) {
			return false
		}
		if containsName(c.attributes.v, n) {
			return false
		}
		// The per-element allow-lists must not repeat a global entry.
		if c.elements.ok {
			for i := range c.elements.v {
				removeOptName(&c.elements.v[i].attributes, n)
			}
		}
		c.attributes.v = append(c.attributes.v, n)
		return true
	}
	return removeOptName(&c.removeAttributes, n)
}

// removeAttribute is removeAttribute(): n is canonical.
func (c *sanitizerConfig) removeAttribute(n sanitizerName) bool {
	if c.attributes.ok {
		modified := removeName(&c.attributes.v, n)
		if c.elements.ok {
			for i := range c.elements.v {
				e := &c.elements.v[i]
				if removeOptName(&e.attributes, n) {
					modified = true
				}
				if removeOptName(&e.removeAttributes, n) {
					modified = true
				}
			}
		}
		return modified
	}
	if containsName(c.removeAttributes.v, n) {
		return false
	}
	if c.elements.ok {
		for i := range c.elements.v {
			e := &c.elements.v[i]
			removeOptName(&e.attributes, n)
			removeOptName(&e.removeAttributes, n)
		}
	}
	c.removeAttributes = sanSome(append(c.removeAttributes.v, n))
	return true
}

func setSanBool(o *sanOpt[bool], allow bool) bool {
	if o.ok && o.v == allow {
		return false
	}
	*o = sanSome(allow)
	return true
}

func (c *sanitizerConfig) setComments(allow bool) bool { return setSanBool(&c.comments, allow) }

func (c *sanitizerConfig) setJavascriptURLs(allow bool) bool {
	return setSanBool(&c.javascriptURLs, allow)
}

// setDataAttributes is setDataAttributes(): it only applies next to an
// attribute allow-list, and allowing data attributes drops the
// now-redundant data-* entries from the allow-lists.
func (c *sanitizerConfig) setDataAttributes(allow bool) bool {
	if !c.attributes.ok || (c.dataAttributes.ok && c.dataAttributes.v == allow) {
		return false
	}
	if allow {
		c.attributes.v = removeDataAttributes(c.attributes.v)
		if c.elements.ok {
			for i := range c.elements.v {
				if e := &c.elements.v[i]; e.attributes.ok {
					e.attributes.v = removeDataAttributes(e.attributes.v)
				}
			}
		}
	}
	c.dataAttributes = sanSome(allow)
	return true
}

// removeUnsafe is "remove unsafe": it removes the built-in safe
// baseline configuration's elements and the event handler content
// attributes, and disallows javascript: URLs. The baseline's
// removeAttributes list is empty, so only the event handlers are
// removed as attributes.
func (c *sanitizerConfig) removeUnsafe() bool {
	changed := false
	for _, n := range sanitizerBaselineRemoveElements {
		if c.removeElement(n) {
			changed = true
		}
	}
	for _, a := range strings.Fields(sanitizerEventHandlerAttributes) {
		if c.removeAttribute(sanitizerName{name: a}) {
			changed = true
		}
	}
	if c.setJavascriptURLs(false) {
		changed = true
	}
	return changed
}

// --- built-in configurations ----------------------------------------

// sanitizerBaselineRemoveElements is the removeElements list of the
// built-in safe baseline configuration. It is namespace specific: an
// HTML "use" or a MathML "script" is not in it.
var sanitizerBaselineRemoveElements = []sanitizerName{
	{"base", nsXHTML}, {"embed", nsXHTML}, {"frame", nsXHTML}, {"iframe", nsXHTML},
	{"object", nsXHTML}, {"script", nsXHTML}, {"script", nsSVG}, {"use", nsSVG},
}

// sanitizerEventHandlerAttributes is the implementation-defined list of
// event handler content attributes removeUnsafe drops: those of
// GlobalEventHandlers, WindowEventHandlers and
// DocumentAndElementEventHandlers, plus the animation, transition,
// pointer and touch event handlers browsers support.
const sanitizerEventHandlerAttributes = `
onabort onafterprint onanimationcancel onanimationend onanimationiteration
onanimationstart onauxclick onbeforecopy onbeforecut onbeforeinput
onbeforematch onbeforepaste onbeforeprint onbeforetoggle onbeforeunload
onblur oncancel oncanplay oncanplaythrough onchange onclick onclose
oncommand oncontentvisibilityautostatechange oncontextlost oncontextmenu
oncontextrestored oncopy oncuechange oncut ondblclick ondrag ondragend
ondragenter ondragleave ondragover ondragstart ondrop ondurationchange
onemptied onended onerror onfocus onfocusin onfocusout onformdata
ongotpointercapture onhashchange oninput oninvalid onkeydown onkeypress
onkeyup onlanguagechange onload onloadeddata onloadedmetadata onloadstart
onlostpointercapture onmessage onmessageerror onmousedown onmouseenter
onmouseleave onmousemove onmouseout onmouseover onmouseup onoffline ononline
onpagehide onpagereveal onpageshow onpageswap onpaste onpause onplay
onplaying onpointercancel onpointerdown onpointerenter onpointerleave
onpointermove onpointerout onpointerover onpointerrawupdate onpointerup
onpopstate onprogress onratechange onrejectionhandled onreset onresize
onscroll onscrollend onscrollsnapchange onscrollsnapchanging
onsecuritypolicyviolation onseeked onseeking onselect onselectionchange
onselectstart onslotchange onstalled onstorage onsubmit onsuspend
ontimeupdate ontoggle ontouchcancel ontouchend ontouchmove ontouchstart
ontransitioncancel ontransitionend ontransitionrun ontransitionstart
onunhandledrejection onunload onvolumechange onwaiting
onwebkitanimationend onwebkitanimationiteration onwebkitanimationstart
onwebkittransitionend onwheel
`

// sanitizerDefaultElementTable is the elements list of the built-in
// safe default configuration, one element per line followed by its
// per-element attribute allow-list (sanitizer-default-config.html).
var sanitizerDefaultElementTable = []struct{ ns, list string }{
	{nsMathML, `
a href hreflang type
math
merror
mfrac
mi
mmultiscripts
mn
mo fence form largeop lspace maxsize minsize movablelimits rspace separator stretchy symmetric
mover accent
mpadded depth height lspace voffset width
mphantom
mprescripts
mroot
mrow
ms
mspace depth height width
msqrt
mstyle
msub
msubsup
msup
mtable
mtd columnspan rowspan
mtext
mtr
munder accentunder
munderover accent accentunder
semantics`},
	{nsXHTML, `
a href hreflang type
abbr
address
article
aside
b
bdi
bdo
blockquote cite
body
br
caption
cite
code
col span
colgroup span
data value
dd
del cite datetime
dfn
div
dl
dt
em
figcaption
figure
footer
h1
h2
h3
h4
h5
h6
head
header
hgroup
hr
html
i
ins cite datetime
kbd
li value
main
mark
menu
nav
ol reversed start type
p
pre
q
rp
rt
ruby
s
samp
search
section
small
span
strong
sub
sup
table
tbody
td colspan headers rowspan
tfoot
th abbr colspan headers rowspan scope
thead
time datetime
title
tr
u
ul
var
wbr`},
	{nsSVG, `
a href hreflang type
circle cx cy pathLength r
defs
desc
ellipse cx cy pathLength rx ry
foreignObject height width x y
g
line pathLength x1 x2 y1 y2
marker markerHeight markerUnits markerWidth orient preserveAspectRatio refX refY viewBox
metadata
path d pathLength
polygon pathLength points
polyline pathLength points
rect height pathLength rx ry width x y
svg height preserveAspectRatio viewBox width x y
text dx dy lengthAdjust rotate textLength x y
textPath lengthAdjust method path side spacing startOffset textLength
title
tspan dx dy lengthAdjust rotate textLength x y`},
}

// sanitizerDefaultAttributes is the global attribute allow-list of the
// built-in safe default configuration.
const sanitizerDefaultAttributes = `
alignment-baseline baseline-shift clip-path clip-rule color
color-interpolation cursor dir direction display displaystyle
dominant-baseline fill fill-opacity fill-rule font-family font-size
font-size-adjust font-stretch font-style font-variant font-weight lang
letter-spacing marker-end marker-mid marker-start mathbackground mathcolor
mathsize opacity paint-order pointer-events scriptlevel shape-rendering
stop-color stop-opacity stroke stroke-dasharray stroke-dashoffset
stroke-linecap stroke-linejoin stroke-miterlimit stroke-opacity stroke-width
text-anchor text-decoration text-overflow text-rendering title transform
transform-origin unicode-bidi vector-effect visibility white-space
word-spacing writing-mode
`

var sanitizerDefaultTemplate = buildSanitizerDefault()

func buildSanitizerDefault() *sanitizerConfig {
	var els []sanitizerElement
	for _, t := range sanitizerDefaultElementTable {
		for _, line := range strings.Split(t.list, "\n") {
			f := strings.Fields(line)
			if len(f) == 0 {
				continue
			}
			attrs := []sanitizerName{}
			for _, a := range f[1:] {
				attrs = append(attrs, sanitizerName{name: a})
			}
			els = append(els, sanitizerElement{
				sanitizerName: sanitizerName{name: f[0], ns: t.ns},
				attributes:    sanSome(attrs),
			})
		}
	}
	attrs := []sanitizerName{}
	for _, a := range strings.Fields(sanitizerDefaultAttributes) {
		attrs = append(attrs, sanitizerName{name: a})
	}
	return &sanitizerConfig{
		elements:               sanSome(els),
		processingInstructions: sanSome([]string{}),
		attributes:             sanSome(attrs),
		comments:               sanSome(false),
		dataAttributes:         sanSome(false),
		javascriptURLs:         sanSome(false),
	}
}

// sanitizerDefaultConfig returns a fresh copy of the built-in safe
// default configuration, so editing it never changes the built-in one.
func sanitizerDefaultConfig() *sanitizerConfig { return sanitizerDefaultTemplate.clone() }

// --- reading from JavaScript ----------------------------------------

func sanAbsent(v jswani.Value) bool { return v.IsZero() || jswani.IsUndefined(v) }

// sanIsPrimitive reports whether v is neither undefined, null nor an
// object: the value a (DOMString or dictionary) union converts to a
// string.
func sanIsPrimitive(v jswani.Value) bool {
	if sanAbsent(v) || jswani.IsNull(v) {
		return false
	}
	_, ok := v.AsObject()
	return !ok
}

// sanitizerReader converts the Sanitizer API's IDL values, with ctx as
// the prefix of its TypeError messages.
type sanitizerReader struct {
	s   *jswaniSession
	ctx string
}

func (r sanitizerReader) fail(msg string) {
	panic(r.s.vm.NewTypeError("%s", r.ctx+msg))
}

// dict returns the object a dictionary is read from, or nil for
// undefined and null (an empty dictionary).
func (r sanitizerReader) dict(v jswani.Value, dict string) *jswani.Object {
	if sanAbsent(v) || jswani.IsNull(v) {
		return nil
	}
	o, ok := v.AsObject()
	if !ok {
		r.fail("The provided value is not of type '" + dict + "'.")
	}
	return o
}

func sanMember(o *jswani.Object, key string) jswani.Value {
	if o == nil {
		return jswani.Undefined()
	}
	return o.Get(key)
}

// sequence converts v to an IDL sequence: an iterable is required and
// iterated (through the session's sanitizerSeq helper), as WebIDL does.
func (r sanitizerReader) sequence(v jswani.Value, member, dict string) []jswani.Value {
	res, err := r.s.sanitizerSeq(jswani.Undefined(), v)
	if err != nil {
		panic(err)
	}
	if sanAbsent(res) || jswani.IsNull(res) {
		r.fail("Failed to read the '" + member + "' property from '" + dict + "': The provided value cannot be converted to a sequence.")
	}
	arr := mustObject(res)
	out := make([]jswani.Value, int(arr.Get("length").ToInteger()))
	for i := range out {
		out[i] = arr.Get(itoa(i))
	}
	return out
}

// nameFromDict reads a SanitizerElementNamespace (defaultNS XHTML) or
// SanitizerAttributeNamespace (defaultNS null) and canonicalizes it:
// an empty namespace becomes null.
func (r sanitizerReader) nameFromDict(o *jswani.Object, defaultNS, dict string) sanitizerName {
	nv := sanMember(o, "name")
	if sanAbsent(nv) {
		r.fail("Failed to read the 'name' property from '" + dict + "': Required member is undefined.")
	}
	n := sanitizerName{name: nv.String(), ns: defaultNS}
	if ns := sanMember(o, "namespace"); !sanAbsent(ns) {
		if jswani.IsNull(ns) {
			n.ns = ""
		} else {
			n.ns = ns.String()
		}
	}
	return n
}

// element reads a SanitizerElement (a string is a name in the HTML
// namespace) as a canonical name.
func (r sanitizerReader) element(v jswani.Value) sanitizerName {
	if sanIsPrimitive(v) {
		return sanitizerName{name: v.String(), ns: nsXHTML}
	}
	return r.nameFromDict(r.dict(v, "SanitizerElementNamespace"), nsXHTML, "SanitizerElementNamespace")
}

// attribute reads a SanitizerAttribute (a string is a name in no
// namespace) as a canonical name.
func (r sanitizerReader) attribute(v jswani.Value) sanitizerName {
	if sanIsPrimitive(v) {
		return sanitizerName{name: v.String()}
	}
	return r.nameFromDict(r.dict(v, "SanitizerAttributeNamespace"), "", "SanitizerAttributeNamespace")
}

// processingInstruction reads a SanitizerPI as its target.
func (r sanitizerReader) processingInstruction(v jswani.Value) string {
	if sanIsPrimitive(v) {
		return v.String()
	}
	t := sanMember(r.dict(v, "SanitizerProcessingInstruction"), "target")
	if sanAbsent(t) {
		r.fail("Failed to read the 'target' property from 'SanitizerProcessingInstruction': Required member is undefined.")
	}
	return t.String()
}

// elementWithAttributes reads a SanitizerElementWithAttributes and
// canonicalizes it: with neither per-element list given, it gets an
// empty removeAttributes list.
func (r sanitizerReader) elementWithAttributes(v jswani.Value) sanitizerElement {
	const dict = "SanitizerElementNamespaceWithAttributes"
	var e sanitizerElement
	if sanIsPrimitive(v) {
		e.sanitizerName = sanitizerName{name: v.String(), ns: nsXHTML}
	} else {
		o := r.dict(v, dict)
		e.sanitizerName = r.nameFromDict(o, nsXHTML, dict)
		if a := sanMember(o, "attributes"); !sanAbsent(a) {
			e.attributes = sanSome(r.attributeList(a, "attributes", dict))
		}
		if a := sanMember(o, "removeAttributes"); !sanAbsent(a) {
			e.removeAttributes = sanSome(r.attributeList(a, "removeAttributes", dict))
		}
	}
	if !e.attributes.ok && !e.removeAttributes.ok {
		e.removeAttributes = sanSome([]sanitizerName{})
	}
	return e
}

func (r sanitizerReader) attributeList(v jswani.Value, member, dict string) []sanitizerName {
	out := []sanitizerName{}
	for _, item := range r.sequence(v, member, dict) {
		out = append(out, r.attribute(item))
	}
	return out
}

func (r sanitizerReader) elementList(v jswani.Value, member string) []sanitizerName {
	out := []sanitizerName{}
	for _, item := range r.sequence(v, member, "SanitizerConfig") {
		out = append(out, r.element(item))
	}
	return out
}

func (r sanitizerReader) piList(v jswani.Value, member string) []string {
	out := []string{}
	for _, item := range r.sequence(v, member, "SanitizerConfig") {
		out = append(out, r.processingInstruction(item))
	}
	return out
}

// config reads a SanitizerConfig dictionary, its members in WebIDL's
// lexicographic order; unknown members are ignored. The result still
// needs set() to be canonical and checked.
func (r sanitizerReader) config(v jswani.Value) *sanitizerConfig {
	const dict = "SanitizerConfig"
	o := r.dict(v, dict)
	c := &sanitizerConfig{}
	boolean := func(key string) sanOpt[bool] {
		if b := sanMember(o, key); !sanAbsent(b) {
			return sanSome(b.ToBoolean())
		}
		return sanOpt[bool]{}
	}
	if a := sanMember(o, "attributes"); !sanAbsent(a) {
		c.attributes = sanSome(r.attributeList(a, "attributes", dict))
	}
	c.comments = boolean("comments")
	c.dataAttributes = boolean("dataAttributes")
	if a := sanMember(o, "elements"); !sanAbsent(a) {
		els := []sanitizerElement{}
		for _, item := range r.sequence(a, "elements", dict) {
			els = append(els, r.elementWithAttributes(item))
		}
		c.elements = sanSome(els)
	}
	c.javascriptURLs = boolean("javascriptURLs")
	if a := sanMember(o, "processingInstructions"); !sanAbsent(a) {
		c.processingInstructions = sanSome(r.piList(a, "processingInstructions"))
	}
	if a := sanMember(o, "removeAttributes"); !sanAbsent(a) {
		c.removeAttributes = sanSome(r.attributeList(a, "removeAttributes", dict))
	}
	if a := sanMember(o, "removeElements"); !sanAbsent(a) {
		c.removeElements = sanSome(r.elementList(a, "removeElements"))
	}
	if a := sanMember(o, "removeProcessingInstructions"); !sanAbsent(a) {
		c.removeProcessingInstructions = sanSome(r.piList(a, "removeProcessingInstructions"))
	}
	if a := sanMember(o, "replaceWithChildrenElements"); !sanAbsent(a) {
		c.replaceWithChildrenElements = sanSome(r.elementList(a, "replaceWithChildrenElements"))
	}
	return c
}

// configOrPreset reads a (SanitizerConfig or SanitizerPresets) value,
// undefined being the "default" preset, and returns it set: canonical
// and valid, or a TypeError.
func (r sanitizerReader) configOrPreset(v jswani.Value, allow bool) *sanitizerConfig {
	var c *sanitizerConfig
	switch {
	case sanAbsent(v):
		c = sanitizerDefaultConfig()
	case sanIsPrimitive(v):
		if p := v.String(); p != "default" {
			r.fail("The provided value '" + p + "' is not a valid enum value of type SanitizerPresets.")
		}
		c = sanitizerDefaultConfig()
	default:
		c = r.config(v)
	}
	if !c.set(allow) {
		r.fail("The configuration is invalid.")
	}
	return c
}

// sanitizerConfigFrom returns a copy of the configuration spec stands
// for, for the sanitizing entry points (Issue #953, part 2): a Sanitizer
// instance's configuration, or a SanitizerConfig dictionary or the
// "default" preset (also undefined) set with
// allowCommentsPIsAndDataAttributes = allow. An invalid dictionary
// throws a TypeError prefixed with ctx. The copy is the caller's to
// change (removeUnsafe for the safe methods) without touching spec.
func (s *jswaniSession) sanitizerConfigFrom(spec jswani.Value, allow bool, ctx string) *sanitizerConfig {
	if c, ok := s.handleOf(spec).(*sanitizerConfig); ok {
		return c.clone()
	}
	return sanitizerReader{s: s, ctx: ctx}.configOrPreset(spec, allow)
}

// --- get() ----------------------------------------------------------

// sanitizerCodeUnitLess compares strings by UTF-16 code units, as the
// spec's "code unit less than" does.
func sanitizerCodeUnitLess(a, b string) bool {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}
	return len(ua) < len(ub)
}

// sanitizerNameLess is get()'s "less than item": the null namespace
// sorts first, then namespaces and finally names in code unit order.
func sanitizerNameLess(a, b sanitizerName) bool {
	if a.ns != b.ns {
		if a.ns == "" || b.ns == "" {
			return a.ns == ""
		}
		return sanitizerCodeUnitLess(a.ns, b.ns)
	}
	return sanitizerCodeUnitLess(a.name, b.name)
}

func (s *jswaniSession) sanitizerNameObject(n sanitizerName) *jswani.Object {
	o := s.vm.NewObject()
	_ = o.Set("name", n.name)
	if n.ns == "" {
		_ = o.Set("namespace", jswani.Null())
	} else {
		_ = o.Set("namespace", n.ns)
	}
	return o
}

func (s *jswaniSession) sanitizerNamesArray(list []sanitizerName) *jswani.Object {
	sorted := append([]sanitizerName(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool { return sanitizerNameLess(sorted[i], sorted[j]) })
	vals := make([]any, len(sorted))
	for i, n := range sorted {
		vals[i] = s.sanitizerNameObject(n).Val()
	}
	return s.vm.NewArray(vals...)
}

func (s *jswaniSession) sanitizerPIArray(list []string) *jswani.Object {
	sorted := append([]string(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool { return sanitizerCodeUnitLess(sorted[i], sorted[j]) })
	vals := make([]any, len(sorted))
	for i, t := range sorted {
		o := s.vm.NewObject()
		_ = o.Set("target", t)
		vals[i] = o.Val()
	}
	return s.vm.NewArray(vals...)
}

// sanitizerConfigValue is get(): a fresh SanitizerConfig dictionary
// with every list sorted, its members in WebIDL's lexicographic order.
// The stored configuration itself is left as it is.
func (s *jswaniSession) sanitizerConfigValue(c *sanitizerConfig) jswani.Value {
	vm := s.vm
	o := vm.NewObject()
	if c.attributes.ok {
		_ = o.Set("attributes", s.sanitizerNamesArray(c.attributes.v))
	}
	if c.comments.ok {
		_ = o.Set("comments", vm.ToValue(c.comments.v))
	}
	if c.dataAttributes.ok {
		_ = o.Set("dataAttributes", vm.ToValue(c.dataAttributes.v))
	}
	if c.elements.ok {
		els := append([]sanitizerElement(nil), c.elements.v...)
		sort.SliceStable(els, func(i, j int) bool { return sanitizerNameLess(els[i].sanitizerName, els[j].sanitizerName) })
		vals := make([]any, len(els))
		for i, e := range els {
			eo := s.sanitizerNameObject(e.sanitizerName)
			if e.attributes.ok {
				_ = eo.Set("attributes", s.sanitizerNamesArray(e.attributes.v))
			}
			if e.removeAttributes.ok {
				_ = eo.Set("removeAttributes", s.sanitizerNamesArray(e.removeAttributes.v))
			}
			vals[i] = eo.Val()
		}
		_ = o.Set("elements", vm.NewArray(vals...))
	}
	if c.javascriptURLs.ok {
		_ = o.Set("javascriptURLs", vm.ToValue(c.javascriptURLs.v))
	}
	if c.processingInstructions.ok {
		_ = o.Set("processingInstructions", s.sanitizerPIArray(c.processingInstructions.v))
	}
	if c.removeAttributes.ok {
		_ = o.Set("removeAttributes", s.sanitizerNamesArray(c.removeAttributes.v))
	}
	if c.removeElements.ok {
		_ = o.Set("removeElements", s.sanitizerNamesArray(c.removeElements.v))
	}
	if c.removeProcessingInstructions.ok {
		_ = o.Set("removeProcessingInstructions", s.sanitizerPIArray(c.removeProcessingInstructions.v))
	}
	if c.replaceWithChildrenElements.ok {
		_ = o.Set("replaceWithChildrenElements", s.sanitizerNamesArray(c.replaceWithChildrenElements.v))
	}
	return o.Val()
}

// --- the interface --------------------------------------------------

// installSanitizer defines the Sanitizer global (Issue #953).
func (s *jswaniSession) installSanitizer() {
	vm := s.vm
	// IDL sequence conversion: Array.from over the value's iterator,
	// null for a value that is not iterable. Array.from and Array are
	// captured now, so page scripts replacing them change nothing.
	seq, err := vm.RunString(`(function (from, A) {
  return function (v) {
    if (v === null || (typeof v !== "object" && typeof v !== "function") ||
        typeof v[Symbol.iterator] !== "function") return null;
    return from.call(A, v);
  };
})(Array.from, Array)`)
	if err != nil {
		panic(err)
	}
	s.sanitizerSeq, _ = jswani.AssertFunction(seq)
	// The HTML insertion methods read their sanitizer option through
	// the document binding (Issue #953, part 2).
	s.b.sanitizerOptions = s.sanitizerConfigFromOptions

	ctor := s.constructible("Sanitizer", func(this *jswani.Object, argc int, a, _ jswani.Value) {
		r := sanitizerReader{s: s, ctx: "Failed to construct 'Sanitizer': "}
		if argc == 0 {
			a = jswani.Undefined()
		}
		// null is an empty dictionary, not the "default" preset.
		s.setHandle(this, r.configOrPreset(a, true))
	})
	proto := mustObject(ctor.Get("prototype"))
	method := func(name string, needsArg bool, fn func(c *sanitizerConfig, r sanitizerReader, arg jswani.Value) jswani.Value) {
		_ = proto.Set(name, func(call jswani.FunctionCall) jswani.Value {
			c, _ := s.handleOf(call.This).(*sanitizerConfig)
			if c == nil {
				panic(vm.NewTypeError("Illegal invocation"))
			}
			r := sanitizerReader{s: s, ctx: "Failed to execute '" + name + "' on 'Sanitizer': "}
			if needsArg && len(call.Arguments) < 1 {
				r.fail("1 argument required, but only 0 present.")
			}
			return fn(c, r, call.Argument(0))
		})
	}
	boolean := func(b bool) jswani.Value { return vm.ToValue(b) }
	method("get", false, func(c *sanitizerConfig, _ sanitizerReader, _ jswani.Value) jswani.Value {
		return s.sanitizerConfigValue(c)
	})
	method("allowElement", true, func(c *sanitizerConfig, r sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.allowElement(r.elementWithAttributes(v)))
	})
	method("removeElement", true, func(c *sanitizerConfig, r sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.removeElement(r.element(v)))
	})
	method("replaceElementWithChildren", true, func(c *sanitizerConfig, r sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.replaceElementWithChildren(r.element(v)))
	})
	method("allowProcessingInstruction", true, func(c *sanitizerConfig, r sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.allowProcessingInstruction(r.processingInstruction(v)))
	})
	method("removeProcessingInstruction", true, func(c *sanitizerConfig, r sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.removeProcessingInstruction(r.processingInstruction(v)))
	})
	method("allowAttribute", true, func(c *sanitizerConfig, r sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.allowAttribute(r.attribute(v)))
	})
	method("removeAttribute", true, func(c *sanitizerConfig, r sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.removeAttribute(r.attribute(v)))
	})
	method("setComments", true, func(c *sanitizerConfig, _ sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.setComments(v.ToBoolean()))
	})
	method("setDataAttributes", true, func(c *sanitizerConfig, _ sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.setDataAttributes(v.ToBoolean()))
	})
	method("setJavascriptURLs", true, func(c *sanitizerConfig, _ sanitizerReader, v jswani.Value) jswani.Value {
		return boolean(c.setJavascriptURLs(v.ToBoolean()))
	})
	method("removeUnsafe", false, func(c *sanitizerConfig, _ sanitizerReader, _ jswani.Value) jswani.Value {
		return boolean(c.removeUnsafe())
	})
}
