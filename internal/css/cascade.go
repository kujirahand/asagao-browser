package css

import (
	"os"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/syslocale"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// Computed maps document nodes to their computed styles.
type Computed struct {
	// cascader is the state of the cascade that produced this Computed.
	// It is kept so that the style of a subtree can be recomputed after
	// ComputeStyles returned: ResolveContainer re-styles a query
	// container's subtree during layout, so a Computed with @container
	// rules is NOT immutable once built (see ResolveContainer).
	cascader *cascader
	// cq is the @container state; nil when the document has no @container
	// rule, which keeps every cq code path off the cascade.
	cq *cqState
	// cqRewalks counts the nodes ResolveContainer re-styled.
	cqRewalks        int
	styles           map[*dom.Node]*Style
	origins          map[*dom.Node]map[string]DeclOrigin
	generated        map[*dom.Node][]*dom.Node
	generatedOrigins map[*dom.Node]*dom.Node
	// projected maps a shadow host to its shadow tree's children and a
	// <slot> with assigned nodes to those nodes (Issue #198).
	projected map[*dom.Node][]*dom.Node
	// defaultSummaries holds the summary nodes synthesized for <details>
	// elements without a summary child (not part of the DOM tree).
	defaultSummaries map[*dom.Node]bool
	// closedDetailsCache memoizes inClosedDetails per node.
	closedDetailsCache map[*dom.Node]bool
	// firstSummaryCache memoizes the first <summary> child of each <details>
	// (nil when it has none); firstSummarySeen marks the cached entries.
	firstSummaryCache map[*dom.Node]*dom.Node
	firstSummarySeen  map[*dom.Node]bool
	// viewport is the size viewport units resolve against for this
	// document, derived from ComputeOptions.Media.
	viewport Viewport
	// backdrops holds the ::backdrop background color of each dialog open
	// as a modal dialog.
	backdrops map[*dom.Node]*Color
	// Page is the merged unnamed @page rule from the author stylesheets.
	Page Page
	// zoom is the text zoom Style applies; zoomed memoizes the adjusted
	// copies by the style they were made from, so that Style keeps
	// returning one pointer per style.
	zoom   TextZoom
	zoomed map[*Style]*Style
	// NamedPages contains top-level page rules keyed by CSS page name.
	NamedPages map[string]Page
	// FontFaces are the applicable @font-face rules of the author stylesheets.
	FontFaces []FontFace
	// Keyframes are the names of the @keyframes rules of the author
	// stylesheets (Issue #896).
	Keyframes []string
}

// HasKeyframes reports whether a @keyframes rule named name exists.
func (c *Computed) HasKeyframes(name string) bool {
	if c == nil {
		return false
	}
	for _, k := range c.Keyframes {
		if k == name {
			return true
		}
	}
	return false
}

// Viewport returns the viewport this document's styles were
// computed against; layout resolves viewport units with it.
func (c *Computed) Viewport() Viewport {
	if c == nil || (c.viewport == Viewport{}) {
		return DefaultViewport()
	}
	return c.viewport
}

// Style returns the computed style of n. Nodes outside the computed tree get
// the initial style. The text zoom of ComputeOptions is applied here.
func (c *Computed) Style(n *dom.Node) *Style {
	s := c.cascadedStyle(n)
	if c == nil {
		return s
	}
	return c.applyZoom(s)
}

// cascadedStyle is Style without the text zoom.
func (c *Computed) cascadedStyle(n *dom.Node) *Style {
	if c != nil {
		if s, ok := c.styles[n]; ok {
			return s
		}
	}
	s := defaultStyle()
	s.finish()
	return s
}

// uaSheet is the user-agent stylesheet.
const uaSheet = `
head, style, script, title, meta, link, template, object, embed, colgroup, col { display: none }
body, div, p, h1, h2, h3, h4, h5, h6, blockquote, pre, center, section, article, header, footer, address, page-break { display: block }
main, nav, aside, search, hgroup, dl, dt, dd, figure, figcaption, fieldset, legend, form, details, summary { display: block }
ul, ol, menu { display: block }
iframe { display: block }
li { display: list-item }
table { display: table }
thead, tbody, tfoot { display: table-row-group }
tr { display: table-row }
td, th { display: table-cell }
caption { display: table-caption }
[hidden] { display: none }

body { margin: 8px }
hr { display: block; margin: 0.5em auto; border: 1px inset #808080 }
p, blockquote, dl { margin: 1em 0 }
dd { margin-left: 40px }
figure { margin: 1em 40px }
fieldset { margin: 0 2px; padding: 0.35em 0.75em 0.625em; border: 2px solid #808080 }
legend { padding: 0 2px }
summary { padding-left: 1em }
dialog { border: 2px solid #808080; padding: 1em; background-color: #ffffff }
h1 { font-size: 2em; font-weight: bold; margin: 0.67em 0 }
h2 { font-size: 1.5em; font-weight: bold; margin: 0.83em 0 }
h3 { font-size: 1.17em; font-weight: bold; margin: 1em 0 }
h4 { font-weight: bold; margin: 1.33em 0 }
h5 { font-size: 0.83em; font-weight: bold; margin: 1.67em 0 }
h6 { font-size: 0.67em; font-weight: bold; margin: 2.33em 0 }
h1, h2, h3, h4, h5, h6 { page-break-after: avoid; page-break-inside: avoid }
ul, ol, menu { margin: 1em 0; padding-left: 40px }
:is(ul, ol, menu) :is(ul, ol, menu) { margin: 0 }
ul, menu { list-style-type: disc }
ol { list-style-type: decimal }
:is(ul, ol, menu) :is(ul, menu) { list-style-type: circle }
:is(ul, ol, menu) :is(ul, ol, menu) :is(ul, menu) { list-style-type: square }
b, strong { font-weight: bold }
i, em, cite, dfn, var, address { font-style: italic }
u, ins { text-decoration: underline }
s, del, strike { text-decoration: line-through }
small, sub, sup { font-size: 0.83em }
sub { vertical-align: sub }
sup { vertical-align: super }
rt { font-size: 0.5em }
rp { display: none }
mark { background-color: #ffff00; color: #000000 }
a { color: blue; text-decoration: underline }
center { text-align: center }
th { font-weight: bold; text-align: center }
td, th { padding: 1px }
page-break { page-break-after: always }
code, kbd, samp, tt { font-family: monospace; background-color: #f0f0f0 }
pre { font-family: monospace }
button, input, select, textarea { color: #000 }
button { background-color: #f0f0f0 }
`

var uaRules = func() []rule {
	rs := parseSheet(uaSheet)
	for i := range rs {
		rs[i].ua = true
	}
	return rs
}()

// matched is a declaration block from a matching selector.
type matched struct {
	a, b, c, order int
	layer          int
	decls          []decl
	selText        string
	line           int
	sheet          int
	ua             bool
	// cq is the @container condition stack of the rule (all must hold).
	cq []*containerQuery
}

// uaIndex is the rule index of uaRules, built once and shared by all
// conversions, including concurrent ones; it is marked shared so its
// match allocates instead of reusing scratch buffers.
var uaIndex = func() *ruleIndex {
	ix := newRuleIndex(uaRules)
	ix.shared = true
	return ix
}()

// matchRules returns the declaration blocks of rules matching n, sorted by
// specificity and then source order. It scans every rule; the cascade uses
// a ruleIndex, and tests compare the two.
func matchRules(rules []rule, n *dom.Node, def definedFn) []matched {
	var out []matched
	for i, r := range rules {
		for j, sel := range r.sels {
			if sel.matchesDefined(n, def) {
				a, b, c := sel.specificity()
				if isGeneratedPseudo(sel.pseudoElem) && sel.parts[len(sel.parts)-1].pseudoElem == "" {
					c++ // matching compounds omit the pseudo-element
				}
				selText := ""
				if j < len(r.selTexts) {
					selText = r.selTexts[j]
				}
				out = append(out, matched{
					a: a, b: b, c: c, order: i,
					layer:   r.layer,
					decls:   r.decls,
					selText: selText,
					line:    r.line,
					sheet:   r.sheet,
					ua:      r.ua,
					cq:      r.cq,
				})
			}
		}
	}
	sortMatched(out)
	return out
}

// ComputeStyles runs the cascade over doc.Body and its descendants. The
// cascade order, lowest to highest, is: HTML attribute hints (width, height, bgcolor), user-agent
// stylesheet, author stylesheets (by specificity, then source order), and the
// inline style attribute.
func ComputeStyles(doc *dom.Document, stylesheetText []string) *Computed {
	return ComputeStylesW(doc, stylesheetText, nil)
}

func ComputeStylesW(doc *dom.Document, stylesheetText []string, w *warn.Collector) *Computed {
	return ComputeStylesOpts(doc, SheetsOf(stylesheetText), w, ComputeOptions{Media: DefaultMedia()})
}

// ComputeOptions carries the environment stylesheets are evaluated
// against.
type ComputeOptions struct {
	Media Media
	// Scripting is true when the document runs with scripting enabled; the
	// content of <noscript> is then not rendered.
	Scripting bool
	// Zoom is the reader's text size and line spacing.
	Zoom TextZoom
}

// ComputeStylesOpts is ComputeStylesW with resolved Sheets (each may
// carry a media attribute) and an explicit media environment. Sheets
// whose media attribute does not match the environment are skipped, and
// @media blocks are evaluated against it.
func ComputeStylesOpts(doc *dom.Document, sheets []Sheet, w *warn.Collector, opts ComputeOptions) *Computed {
	// The :defined checker of this cascade reads the custom element
	// names scripts registered on the document (Issue #571).
	var def definedFn
	if len(doc.DefinedCustomElements) > 0 {
		def = &MatchEnv{Defined: func(name string) bool { return doc.DefinedCustomElements[name] }}
	}
	c := &Computed{
		styles:   map[*dom.Node]*Style{},
		origins:  map[*dom.Node]map[string]DeclOrigin{},
		viewport: ViewportFromMedia(opts.Media),
		zoom:     opts.Zoom,
	}
	var author []rule
	st := newSheetState()
	for i, sh := range sheets {
		if !sh.MatchesMedia(opts.Media) {
			continue
		}
		firstFace := len(st.fontFaces)
		rules, pg := parseSheetCached(sh.Text, w, &opts.Media, st)
		for j := firstFace; j < len(st.fontFaces); j++ {
			st.fontFaces[j].BaseDir = sh.BaseDir
		}
		for j := range rules {
			rules[j].sheet = i + 1
		}
		author = append(author, rules...)
		c.Page.merge(pg)
	}
	st.rankLayers(author)
	for i := range author {
		if len(author[i].cq) > 0 {
			c.cq = newCQState()
			break
		}
	}
	c.FontFaces = st.fontFaces
	c.Keyframes = st.keyframes
	c.NamedPages = st.namedPages
	selection := selectionRules(author)
	var classFreq map[string]int
	if doc != nil && doc.Body != nil && hasMultiClassKey(author) {
		start := doc.Body
		for start.Parent != nil && !start.Parent.IsText() {
			start = start.Parent
		}
		classFreq = classFrequencies(start)
	}
	authorIndex := newRuleIndexFreq(author, classFreq)
	selectionIndex := newRuleIndex(selection)
	backdropIndex := newRuleIndex(backdropRules(author))
	beforeIndex := newRuleIndex(generatedRules(author, "before"))
	afterIndex := newRuleIndex(generatedRules(author, "after"))
	root := defaultStyle()
	root.vp = c.viewport
	root.finish()
	cs := &cascader{
		c:              c,
		w:              w,
		st:             st,
		def:            def,
		opts:           opts,
		selection:      selection,
		authorIndex:    authorIndex,
		selectionIndex: selectionIndex,
		backdropIndex:  backdropIndex,
		beforeIndex:    beforeIndex,
		afterIndex:     afterIndex,
		contentCache:   map[string]contentValue{},
	}
	c.cascader = cs
	if doc != nil && doc.Body != nil {
		// Start at the document element, not at body, so :root rules and
		// custom properties declared on html reach the whole tree.
		start := doc.Body
		for start.Parent != nil && !start.Parent.IsText() {
			start = start.Parent
		}
		cs.walk(start, root)
		c.computeProjections(start)
	}
	return c
}

// contentValue is a decoded `content` literal. Repeated literals are
// decoded once, without retaining attribute or variable expansions; even a
// long literal can share one backing string.
type contentValue struct {
	value *string
	valid bool
}

// cascader holds the state of one cascade so that the style of a subtree
// can be computed from its root node and its parent's Style.
type cascader struct {
	// rootFS is the document root element's computed font-size (pt),
	// recorded by the first walk of an element (Issue #756).
	rootFS   float64
	rootDone bool
	c        *Computed
	w        *warn.Collector
	st       *sheetState
	def      definedFn
	opts     ComputeOptions

	selection      []rule
	authorIndex    *ruleIndex
	selectionIndex *ruleIndex
	backdropIndex  *ruleIndex
	beforeIndex    *ruleIndex
	afterIndex     *ruleIndex

	contentCache map[string]contentValue

	// styled counts the nodes styleNode has computed; ResolveContainer
	// reports the difference around a re-walk as the re-styled node count.
	styled int
}

// styleNode computes the Style of n (a pseudo-element when owner is its
// originating element) and records it in the Computed.
func (cs *cascader) styleNode(n, owner *dom.Node, parent *Style, authorMatches []matched) *Style {
	c, w, st, def, opts := cs.c, cs.w, cs.st, cs.def, cs.opts
	selection, selectionIndex, backdropIndex, contentCache := cs.selection, cs.selectionIndex, cs.backdropIndex, cs.contentCache
	cs.styled++
	s := inheritFrom(parent)
	if n.IsText() || n.IsComment() {
		s.finish()
		c.styles[n] = s
		return s
	}
	if owner == nil {
		checkAttrs(n, w)
	}
	pfs := parent.FontSize.Value
	// A <canvas> takes its size from its bitmap dimensions in the
	// layout's replaced-element sizing, which scales one CSS side by
	// the aspect ratio. Feeding the attributes in as hints here too
	// would pin the other side to the attribute value instead.
	if v, ok := n.Attr["width"]; ok && n.Tag != "canvas" {
		// HTML attributes are not CSS: calc() is not accepted here.
		if l, ok := ParseLength(v); ok && l.Value >= 0 && !isCalcValue(v) {
			if l.Unit == UnitNone {
				l.Unit = UnitPX
			}
			s.Width = &l
		}
	}
	if v, ok := n.Attr["height"]; ok && n.Tag != "canvas" {
		// A percentage has no definite parent height to refer to, so
		// only plain pixel numbers are hints.
		if l, ok := ParseLength(v); ok && l.Value >= 0 && l.Unit == UnitNone && !isCalcValue(v) {
			l.Unit = UnitPX
			s.Height = &l
		}
	}
	// HTML presentational hint: bgcolor maps to background-color at
	// the same lowest priority as the width/height hints above, so
	// any UA, author or inline background-color overrides it.
	if v, ok := n.Attr["bgcolor"]; ok && bgcolorHintTag(n.Tag) {
		if col, ok := parseBgcolor(v); ok {
			s.BackgroundColor = &col
		}
	}
	var uaMatches []matched
	if owner == nil {
		uaMatches = uaIndex.match(n, def)
	}
	var inlineDecls []decl
	if inline, ok := n.Attr["style"]; ok {
		inlineDecls = parseDecls(strings.TrimSpace(inline))
		for _, d := range inlineDecls {
			checkDecl(d, w)
		}
	}
	declTotal := len(inlineDecls)
	for _, m := range uaMatches {
		declTotal += len(m.decls)
	}
	for _, m := range authorMatches {
		declTotal += len(m.decls)
	}
	ds := cascadeBlock(make([]cascadeDecl, 0, 2*declTotal), uaMatches, cascadeUA, false)
	uaNormal := len(ds)
	ds = cascadeBlock(ds, authorMatches, cascadeAuthor, false)
	ds = inlineBlock(ds, inlineDecls, false)
	ds = cascadeBlock(ds, authorMatches, cascadeAuthor, true)
	ds = inlineBlock(ds, inlineDecls, true)
	ds = cascadeBlock(ds, uaMatches, cascadeUA, true)
	s.customs = resolveCustomsReg(parent.customs, layerCustoms(ds), st.props)
	// invalid tracks longhands whose current winning declaration
	// failed var() substitution: such a declaration is "invalid at
	// computed-value time", so the property falls to its unset
	// value (inherited or initial) instead of keeping an earlier
	// declaration. A later successful declaration clears the mark.
	var invalid map[string]bool
	var nodeOrigins map[string]DeclOrigin
	// uaSnap is the style after the user-agent origin; `revert` in
	// the author and inline origins returns to it.
	var uaSnap *Style
	type resolvedValue struct {
		value string
		valid bool
	}
	vals := make([]resolvedValue, len(ds))
	for i, d := range ds {
		if strings.HasPrefix(d.prop, "--") || owner == nil && d.prop == "content" {
			continue
		}
		v := d.val
		// Substitute var() and attr()/env() in turns until neither
		// remains: an attr() fallback can itself contain a var()
		// (attr(data-w px, var(--fb))), which only appears once the
		// attr() substitution has run, and a var() value can in
		// turn hold an attr(). The passes are bounded like nested
		// substitution itself.
		valid := true
		for pass := 0; pass < maxVarDepth; pass++ {
			if indexVarFunc(v) >= 0 {
				nv, ok := substituteVars(v, func(name string) (string, bool) {
					val, ok := s.customs[name]
					if !ok {
						if reg, found := st.props[name]; found && reg.HasInitial {
							return reg.Initial, true
						}
					}
					return val, ok
				}, 0)
				if !ok {
					valid = false
					break
				}
				v = nv
			}
			if hasAttrEnv(v) {
				attrNode := n
				if owner != nil {
					attrNode = owner
				}
				nv, ok := substituteAttrEnvMode(v, func(name string) (string, bool) {
					val, ok := attrNode.Attr[name]
					return val, ok
				}, 0, d.prop == "content")
				if !ok {
					valid = false
					break
				}
				v = nv
			}
			if indexVarFunc(v) < 0 && !hasAttrEnv(v) {
				break
			}
			if pass == maxVarDepth-1 {
				valid = false
			}
		}
		vals[i] = resolvedValue{v, valid}
	}
	excluded := layerExclusions(ds, func(i int) bool {
		return vals[i].valid && isLayerRollback(vals[i].value)
	})
	applyDecls := func(start, stop int) {
		for i := start; i < stop; i++ {
			d, value := ds[i], vals[i]
			if strings.HasPrefix(d.prop, "--") || owner == nil && d.prop == "content" {
				continue
			}
			longhands := expandProp(d.prop)
			skip := excluded[i]
			if len(skip) == len(longhands) {
				continue
			}
			keyword := isCSSWideKeyword(value.value)
			var content *string
			if d.prop == "content" && value.valid && !keyword {
				entry, cached := contentCache[value.value]
				if !cached {
					entry.value, entry.valid = parseGeneratedContent(value.value)
					if value.value == d.val {
						contentCache[value.value] = entry
					}
				}
				if !entry.valid && value.value == d.val {
					continue // unsupported before substitution
				}
				content, value.valid = entry.value, entry.valid
			}
			if nodeOrigins == nil && value.valid {
				nodeOrigins = map[string]DeclOrigin{}
			}
			for _, lh := range longhands {
				if skip[lh] {
					continue
				}
				if !value.valid {
					if invalid == nil {
						invalid = map[string]bool{}
					}
					invalid[lh] = true
				} else if invalid != nil {
					delete(invalid, lh)
				}
				if value.valid {
					nodeOrigins[lh] = d.origin
				} else {
					delete(nodeOrigins, lh)
				}
			}
			if !value.valid {
				delete(nodeOrigins, d.prop)
				continue
			}
			nodeOrigins[d.prop] = d.origin
			target := s
			if len(skip) != 0 {
				copy := *s
				target = &copy
			}
			switch {
			case keyword:
				target.applyKeyword(strings.ToLower(strings.TrimSpace(value.value)), d.prop, parent, uaSnap)
			case d.prop == "content":
				target.Content = content
			default:
				target.apply(d.prop, value.value, pfs)
			}
			if target != s {
				for _, lh := range longhands {
					if !skip[lh] {
						s.copyLonghand(target, lh)
					}
				}
			}
		}
	}
	applyDecls(0, uaNormal)
	// HTML UA rule: dialog:not([open]) { display: none }, dialog[open] { display: block }.
	if n.Tag == "dialog" {
		if _, open := n.Attr["open"]; open {
			s.Display = "block"
			if n.DialogModal && owner == nil {
				// HTML UA rule: dialog:modal { position: fixed;
				// inset: 0; margin: auto } (the top layer). Layout
				// centers the box where the insets are zero and the
				// margins auto; author CSS still overrides these.
				s.Position = "fixed"
				zero := Length{}
				for i := range s.Inset {
					l := zero
					s.Inset[i] = &l
					s.MarginAuto[i] = true
				}
			}
		} else {
			s.Display = "none"
		}
	}
	// HTML UA rule: the content of a closed <details> is not rendered.
	if c.inClosedDetails(n) {
		s.Display = "none"
	}
	// HTML UA rule: button-like inputs default to a light gray background.
	if n.Tag == "input" {
		switch strings.ToLower(strings.TrimSpace(n.Attr["type"])) {
		case "submit", "reset", "button", "image":
			c := rgb8(0xf0, 0xf0, 0xf0)
			s.BackgroundColor = &c
		}
	}
	snap := *s
	uaSnap = &snap
	// HTML presentational hint: type attribute on <ol>, <ul>, <li>.
	if t, ok := n.Attr["type"]; ok {
		if kw, ok := htmlListTypeHint(n.Tag, t); ok {
			s.ListStyleType = kw
			s.ListStyleString = false
		}
	}
	applyDecls(uaNormal, len(ds))
	// Restore the unset value of every property whose winning
	// declaration was invalid at computed-value time.
	unset := false
	for _, bad := range invalid {
		if bad {
			unset = true
			break
		}
	}
	if unset {
		inh := inheritFrom(parent)
		var def *Style
		for lh, bad := range invalid {
			if !bad {
				continue
			}
			if inheritedProp(lh) {
				s.copyLonghand(inh, lh)
			} else {
				if def == nil {
					def = defaultStyle()
				}
				s.copyLonghand(def, lh)
			}
		}
	}
	if s.UserSelect == "auto" && parent.UserSelect == "none" {
		s.UserSelect = "none"
	}
	// With scripting enabled a browser does not render <noscript>. Force
	// it after the cascade so that author styles and inline styles cannot
	// bring it back, while the element itself stays in the DOM.
	if opts.Scripting && n.Tag == "noscript" {
		s.Display = "none"
	}
	s.resolveCurrentColor(parent.Color)
	if len(selection) > 0 && owner == nil {
		s.Selection = computeSelection(selectionIndex, n, s, parent.Selection, def)
	}
	if n.Tag == "dialog" && n.DialogModal && owner == nil {
		if _, open := n.Attr["open"]; open {
			if bd := computeBackdropColor(backdropIndex, n, s, def); bd != nil {
				if c.backdrops == nil {
					c.backdrops = map[*dom.Node]*Color{}
				}
				c.backdrops[n] = bd
			}
		}
	}
	s.finish()
	c.styles[n] = s
	if len(nodeOrigins) > 0 {
		c.origins[n] = nodeOrigins
	}
	return s
}

// makePseudo creates and styles the ::before/::after box of n, or returns
// nil when no generated content results.
func (cs *cascader) makePseudo(n *dom.Node, parent *Style, name string, ix *ruleIndex) *dom.Node {
	c := cs.c
	// The container of a pseudo-element is searched from its originating
	// element n, which is the pseudo-element's parent.
	matches := cs.filterContainer(n, ix.match(n, cs.def))
	if len(matches) == 0 {
		return nil
	}
	pseudo := &dom.Node{Tag: "::" + name, Parent: n, Line: n.Line}
	st := cs.styleNode(pseudo, n, parent, matches)
	if st.Content == nil || st.Display == "none" {
		delete(c.styles, pseudo)
		delete(c.origins, pseudo)
		return nil
	}
	if *st.Content != "" {
		t := &dom.Node{Text: *st.Content, Parent: pseudo, Line: n.Line}
		pseudo.Children = []*dom.Node{t}
		cs.styleNode(t, nil, st, nil)
	}
	if c.generatedOrigins == nil {
		c.generatedOrigins = map[*dom.Node]*dom.Node{}
	}
	c.generatedOrigins[pseudo] = n
	return pseudo
}

// walk styles n and its subtree given the computed style of n's parent.
func (cs *cascader) walk(n *dom.Node, parent *Style) {
	c := cs.c
	if n.IsText() || n.IsComment() {
		cs.styleNode(n, nil, parent, nil)
		return
	}
	s := cs.styleNode(n, nil, parent, cs.filterContainer(n.Parent, cs.authorIndex.match(n, cs.def)))
	if !cs.rootDone {
		// The first element is the document root; rem units resolve
		// against its computed font-size (Issue #756).
		cs.rootDone = true
		cs.rootFS = s.FontSize.Value
		s.rootFS = cs.rootFS
	}
	if c.cq != nil && c.ContainerEligible(n, s) {
		cs.approxFrame(n, s)
	}
	cs.walkChildren(n, s)
}

// walkChildren styles the generated content and the children of n, whose
// computed style is s. ResolveContainer calls it to re-style a subtree.
func (cs *cascader) walkChildren(n *dom.Node, s *Style) {
	c := cs.c
	if s.Display != "none" && allowsGeneratedChildren(n) {
		before, after := cs.makePseudo(n, s, "before", cs.beforeIndex), cs.makePseudo(n, s, "after", cs.afterIndex)
		var defSummary *dom.Node
		if n.Tag == "details" && !hasSummaryChild(n) {
			// Register before styling: styleNode consults
			// inClosedDetails for the summary and its text.
			defSummary = &dom.Node{Tag: "summary", Parent: n, Line: n.Line}
			label := &dom.Node{Text: defaultSummaryLabel(), Parent: defSummary, Line: n.Line}
			defSummary.Children = []*dom.Node{label}
			if c.defaultSummaries == nil {
				c.defaultSummaries = map[*dom.Node]bool{}
			}
			c.defaultSummaries[defSummary] = true
			ss := cs.styleNode(defSummary, nil, s, nil)
			cs.styleNode(label, nil, ss, nil)
		}
		if before != nil || after != nil || defSummary != nil {
			children := make([]*dom.Node, 0, len(n.Children)+3)
			if before != nil {
				children = append(children, before)
			}
			if defSummary != nil {
				children = append(children, defSummary)
			}
			children = append(children, n.Children...)
			if after != nil {
				children = append(children, after)
			}
			if c.generated == nil {
				c.generated = map[*dom.Node][]*dom.Node{}
			}
			c.generated[n] = children
		}
	}
	for _, ch := range n.Children {
		cs.walk(ch, s)
	}
	if n.ShadowRoot != nil {
		for _, ch := range n.ShadowRoot.Children {
			cs.walk(ch, s)
		}
	}
}

// IsDefaultSummary reports whether n is the summary synthesized for a
// <details> without a summary child.
func (c *Computed) IsDefaultSummary(n *dom.Node) bool {
	return c != nil && c.defaultSummaries[n]
}

func hasSummaryChild(details *dom.Node) bool {
	for _, c := range details.Children {
		if !c.IsText() && c.Tag == "summary" {
			return true
		}
	}
	return false
}

// defaultSummaryLabel is the label of a synthesized summary: "詳細" for a
// Japanese environment locale (LC_ALL, LC_CTYPE, LANG; first non-empty
// wins), "Details" otherwise. It is evaluated on every cascade.
// It classifies from the environment only, following the rendering layer
// (internal/text's monospace-font and locale classification deliberately
// avoids OS APIs). The cascade has no explicit-locale input, and
// syslocale.Detect may hit an OS API (a subprocess on macOS), which is too
// costly to call on every relayout.
func defaultSummaryLabel() string {
	raw := ""
	for _, key := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			raw = v
			break
		}
	}
	if syslocale.Key(syslocale.Normalize(raw)) == "ja" {
		return "詳細"
	}
	return "Details"
}

// firstSummaryChild returns the first <summary> child of p, or nil when it has
// none. Results are memoized per node, so a <details> with many descendants
// scans its children only once.
func (c *Computed) firstSummaryChild(p *dom.Node) *dom.Node {
	if c.firstSummarySeen[p] {
		return c.firstSummaryCache[p]
	}
	var first *dom.Node
	for _, ch := range p.Children {
		if !ch.IsText() && ch.Tag == "summary" {
			first = ch
			break
		}
	}
	if c.firstSummarySeen == nil {
		c.firstSummarySeen = map[*dom.Node]bool{}
		c.firstSummaryCache = map[*dom.Node]*dom.Node{}
	}
	c.firstSummarySeen[p] = true
	c.firstSummaryCache[p] = first
	return first
}

// bgcolorHintTag reports whether the HTML bgcolor attribute is defined
// for tag. col and colgroup are excluded: their background would need
// the table column painting path, which this hint does not reach.
func bgcolorHintTag(tag string) bool {
	switch tag {
	case "body", "table", "thead", "tbody", "tfoot", "tr", "td", "th":
		return true
	}
	return false
}

// parseBgcolor parses a bgcolor attribute value. It accepts everything
// ParseColor accepts (hex with '#', color names, and so on), plus the
// common legacy form of a bare 3- or 6-digit hex string without '#'.
// The full HTML legacy color parsing (hashing arbitrary strings into
// colors) is deliberately not implemented.
func parseBgcolor(v string) (Color, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return Color{}, false
	}
	if c, ok := ParseColor(v); ok && !c.IsCurrentColor() {
		return c, true
	}
	if (len(v) == 3 || len(v) == 6) && isHexDigits(v) {
		return ParseColor("#" + v)
	}
	return Color{}, false
}

func isHexDigits(v string) bool {
	for i := 0; i < len(v); i++ {
		b := v[i]
		if !('0' <= b && b <= '9' || 'a' <= b && b <= 'f' || 'A' <= b && b <= 'F') {
			return false
		}
	}
	return len(v) > 0
}

// inClosedDetails reports whether n sits inside a <details> without the open
// attribute, other than within that details' first <summary> child (the
// synthesized default summary when there is no real one). It is computed as a
// memoized recurrence on the parent, so each node costs O(1) amortized instead
// of a walk over all its ancestors.
func (c *Computed) inClosedDetails(n *dom.Node) bool {
	p := n.Parent
	if p == nil {
		return false
	}
	if v, ok := c.closedDetailsCache[n]; ok {
		return v
	}
	var result bool
	closed := false
	if p.Tag == "details" {
		_, open := p.Attr["open"]
		closed = !open
	}
	if closed {
		if first := c.firstSummaryChild(p); first != nil {
			result = n != first
		} else {
			result = !c.defaultSummaries[n]
		}
		if !result {
			result = c.inClosedDetails(p)
		}
	} else {
		result = c.inClosedDetails(p)
	}
	if c.closedDetailsCache == nil {
		c.closedDetailsCache = map[*dom.Node]bool{}
	}
	c.closedDetailsCache[n] = result
	return result
}
