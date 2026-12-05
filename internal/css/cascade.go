package css

import (
	"sort"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

// Computed maps document nodes to their computed styles.
type Computed struct {
	styles  map[*dom.Node]*Style
	origins map[*dom.Node]map[string]DeclOrigin
	// viewport is the size viewport units resolve against for this
	// document, derived from ComputeOptions.Media.
	viewport Viewport
	// Page is the merged unnamed @page rule from the author stylesheets.
	Page Page
	// FontFaces are the @font-face rules of the author stylesheets. They
	// are recorded but not loaded: the engine keeps using its normal font
	// selection for the family names.
	FontFaces []FontFace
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
// the initial style.
func (c *Computed) Style(n *dom.Node) *Style {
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
}

// matchRules returns the declaration blocks of rules matching n, sorted by
// specificity and then source order.
func matchRules(rules []rule, n *dom.Node) []matched {
	var out []matched
	for i, r := range rules {
		for j, sel := range r.sels {
			if sel.matches(n) {
				a, b, c := sel.specificity()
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
				})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		// A later layer beats an earlier one, and unlayered rules beat
		// every layer, whatever the specificity (normal declarations).
		if x.layer != y.layer {
			return x.layer < y.layer
		}
		if x.a != y.a {
			return x.a < y.a
		}
		if x.b != y.b {
			return x.b < y.b
		}
		if x.c != y.c {
			return x.c < y.c
		}
		return x.order < y.order
	})
	return out
}

// ComputeStyles runs the cascade over doc.Body and its descendants. The
// cascade order, lowest to highest, is: HTML width and height attribute hints, user-agent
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
}

// ComputeStylesOpts is ComputeStylesW with resolved Sheets (each may
// carry a media attribute) and an explicit media environment. Sheets
// whose media attribute does not match the environment are skipped, and
// @media blocks are evaluated against it.
func ComputeStylesOpts(doc *dom.Document, sheets []Sheet, w *warn.Collector, opts ComputeOptions) *Computed {
	c := &Computed{
		styles:   map[*dom.Node]*Style{},
		origins:  map[*dom.Node]map[string]DeclOrigin{},
		viewport: ViewportFromMedia(opts.Media),
	}
	var author []rule
	st := newSheetState()
	for i, sh := range sheets {
		if !sh.MatchesMedia(opts.Media) {
			continue
		}
		rules, pg := parseSheetState(stripComments(sh.Text), w, &opts.Media, 1, st, parseCtx{})
		for j := range rules {
			rules[j].sheet = i + 1
		}
		author = append(author, rules...)
		c.Page.merge(pg)
	}
	c.FontFaces = st.fontFaces
	selection := selectionRules(author)
	root := defaultStyle()
	root.vp = c.viewport
	root.finish()
	var walk func(n *dom.Node, parent *Style)
	walk = func(n *dom.Node, parent *Style) {
		s := inheritFrom(parent)
		if n.IsText() {
			s.finish()
			c.styles[n] = s
			return
		}
		checkAttrs(n, w)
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
		var uaDecls, authorDecls, inlineDecls []decl
		var uaOrigins, authorOrigins, inlineOrigins []DeclOrigin
		for _, m := range matchRules(uaRules, n) {
			orig := DeclOrigin{Selector: m.selText, Line: m.line, UA: m.ua}
			for _, d := range m.decls {
				uaDecls = append(uaDecls, d)
				uaOrigins = append(uaOrigins, orig)
			}
		}
		for _, m := range matchRules(author, n) {
			orig := DeclOrigin{Selector: m.selText, Sheet: m.sheet, Line: m.line}
			for _, d := range m.decls {
				authorDecls = append(authorDecls, d)
				authorOrigins = append(authorOrigins, orig)
			}
		}
		if inline, ok := n.Attr["style"]; ok {
			inlineDecls = parseDecls(strings.TrimSpace(inline))
			inlineOrig := DeclOrigin{Inline: true}
			inlineOrigins = make([]DeclOrigin, len(inlineDecls))
			for i, d := range inlineDecls {
				checkDecl(d, w)
				inlineOrigins[i] = inlineOrig
			}
		}
		// Custom properties resolve first, against the node's full map,
		// so ordinary declarations can substitute var() against the
		// final values regardless of declaration order.
		// Cascade order, lowest to highest: UA normal, author normal,
		// inline normal, author important, inline important, UA important.
		var own []decl
		for _, g := range [...]struct {
			ds  []decl
			imp bool
		}{{uaDecls, false}, {authorDecls, false}, {inlineDecls, false}, {authorDecls, true}, {inlineDecls, true}, {uaDecls, true}} {
			for _, d := range g.ds {
				if d.important == g.imp && strings.HasPrefix(d.prop, "--") {
					own = append(own, d)
				}
			}
		}
		s.customs = resolveCustomsReg(parent.customs, own, st.props)
		// invalid tracks longhands whose current winning declaration
		// failed var() substitution: such a declaration is "invalid at
		// computed-value time", so the property falls to its unset
		// value (inherited or initial) instead of keeping an earlier
		// declaration. A later successful declaration clears the mark.
		invalid := map[string]bool{}
		var nodeOrigins map[string]DeclOrigin
		// uaSnap is the style after the user-agent origin; `revert` in
		// the author and inline origins returns to it.
		var uaSnap *Style
		markInvalid := func(prop string) {
			for _, lh := range expandProp(prop) {
				invalid[lh] = true
				delete(nodeOrigins, lh)
			}
			delete(nodeOrigins, prop)
		}
		applyDecls := func(ds []decl, os []DeclOrigin, imp bool) {
			for i, d := range ds {
				if d.important != imp || strings.HasPrefix(d.prop, "--") {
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
						nv, ok := substituteAttrEnv(v, func(name string) (string, bool) {
							val, ok := n.Attr[name]
							return val, ok
						}, 0)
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
				if !valid {
					markInvalid(d.prop)
					continue
				}
				if nodeOrigins == nil {
					nodeOrigins = map[string]DeclOrigin{}
				}
				orig := os[i]
				for _, lh := range expandProp(d.prop) {
					invalid[lh] = false
					nodeOrigins[lh] = orig
				}
				nodeOrigins[d.prop] = orig
				if isCSSWideKeyword(v) {
					s.applyKeyword(strings.ToLower(strings.TrimSpace(v)), d.prop, parent, uaSnap)
					continue
				}
				s.apply(d.prop, v, pfs)
			}
		}
		applyDecls(uaDecls, uaOrigins, false)
		// HTML UA rule: dialog:not([open]) { display: none }, dialog[open] { display: block }.
		if n.Tag == "dialog" {
			if _, open := n.Attr["open"]; open {
				s.Display = "block"
			} else {
				s.Display = "none"
			}
		}
		// HTML UA rule: the content of a closed <details> is not rendered.
		if inClosedDetails(n) {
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
		applyDecls(authorDecls, authorOrigins, false)
		applyDecls(inlineDecls, inlineOrigins, false)
		applyDecls(authorDecls, authorOrigins, true)
		applyDecls(inlineDecls, inlineOrigins, true)
		applyDecls(uaDecls, uaOrigins, true)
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
		s.resolveCurrentColor(parent.Color)
		if len(selection) > 0 {
			s.Selection = computeSelection(selection, n, s, parent.Selection)
		}
		s.finish()
		c.styles[n] = s
		if len(nodeOrigins) > 0 {
			c.origins[n] = nodeOrigins
		}
		for _, ch := range n.Children {
			walk(ch, s)
		}
	}
	if doc != nil && doc.Body != nil {
		// Start at the document element, not at body, so :root rules and
		// custom properties declared on html reach the whole tree.
		start := doc.Body
		for start.Parent != nil && !start.Parent.IsText() {
			start = start.Parent
		}
		walk(start, root)
	}
	return c
}

// inClosedDetails reports whether n sits inside a <details> without the open
// attribute, other than within that details' first <summary> child.
func inClosedDetails(n *dom.Node) bool {
	child := n
	for p := n.Parent; p != nil; child, p = p, p.Parent {
		if p.Tag != "details" {
			continue
		}
		if _, open := p.Attr["open"]; open {
			continue
		}
		var first *dom.Node
		for _, c := range p.Children {
			if !c.IsText() && c.Tag == "summary" {
				first = c
				break
			}
		}
		if first == nil {
			// A details without a summary has nothing to disclose
			// with; browsers synthesize a default label, this engine
			// instead renders the contents expanded.
			continue
		}
		if child != first {
			return true
		}
	}
	return false
}
