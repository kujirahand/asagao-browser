package browser

import (
	"fmt"
	"math"
	"net/url"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/giobackend"
	"github.com/kujirahand/asagao-browser/internal/htmlmd"
	"github.com/kujirahand/asagao-browser/internal/pagemeta"
	"github.com/kujirahand/asagao-browser/internal/scripting"
)

// QueryBox is the layout rectangle of one element, in points, on page Page.
type QueryBox struct {
	Page   int     `json:"page"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// QueryMatch is one element matched by a CSS selector, carrying its DOM
// fields and the border box produced by layout (BoxGeometry).
type QueryMatch struct {
	Index         int               `json:"index"`
	Tag           string            `json:"tag"`
	ID            string            `json:"id,omitempty"`
	Class         string            `json:"class,omitempty"`
	Attributes    map[string]string `json:"attributes,omitempty"`
	Text          string            `json:"text"`
	HTML          string            `json:"html"`
	HTMLTruncated bool              `json:"htmlTruncated,omitempty"`
	Line          int               `json:"line"`
	Path          string            `json:"path"`
	Box           *QueryBox         `json:"box,omitempty"`
}

// maxQueryHTML and maxQueryText cap per-match fields so container queries
// stay bounded, matching "asagao query".
const (
	maxQueryHTML  = 4000
	maxQueryText  = 500
	queryEllipsis = '…'
)

// QueryParsed collects every element matching matcher in p along with its
// layout BoxGeometry (falling back to the union of painted items when the
// geometry pass has no box for an element). Callers must run it inside
// p.Session.Sync.
func QueryParsed(r *giobackend.Renderer, p *giobackend.Parsed, matcher *css.Matcher) []QueryMatch {
	if p == nil || p.Doc == nil || p.Doc.Body == nil || matcher == nil {
		return []QueryMatch{}
	}
	if r == nil {
		r = giobackend.NewRenderer()
	}
	nodes := findQueryMatches(dom.RootOf(p.Doc.Body), matcher)
	boxes := queryElementBoxes(r, p, nodes)
	out := make([]QueryMatch, 0, len(nodes))
	for i, n := range nodes {
		out = append(out, buildQueryMatch(i, n, boxes))
	}
	return out
}

// Query evaluates a CSS selector against the tab's current document and
// returns the matched elements with their layout BoxGeometry.
func (t *Tab) Query(selector string) ([]QueryMatch, error) {
	matcher, ok := css.CompileSelector(selector)
	if !ok {
		return nil, fmt.Errorf("browser: unsupported or invalid selector %q", selector)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil, fmt.Errorf("browser: no page loaded")
	}
	r := t.getRenderer()
	var matches []QueryMatch
	t.parsed.Session.Sync(func() {
		matches = QueryParsed(r, t.parsed, matcher)
	})
	return matches, nil
}

// Text returns the readable visible text of the current document's body, or
// of the first element matching selector when selector is non-empty.
// Non-content elements (script, style, template, hidden, display:none,
// visibility:hidden) are omitted.
func (t *Tab) Text(selector string) (string, error) {
	var matcher *css.Matcher
	if strings.TrimSpace(selector) != "" {
		var ok bool
		matcher, ok = css.CompileSelector(selector)
		if !ok {
			return "", fmt.Errorf("browser: unsupported or invalid selector %q", selector)
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return "", fmt.Errorf("browser: no page loaded")
	}
	jsOn := scripting.New().Enabled()
	var (
		out      string
		notFound bool
	)
	t.parsed.Session.Sync(func() {
		if t.parsed.Doc == nil || t.parsed.Doc.Body == nil {
			if matcher != nil {
				notFound = true
			}
			return
		}
		target := t.parsed.Doc.Body
		if matcher != nil {
			matches := findQueryMatches(dom.RootOf(t.parsed.Doc.Body), matcher)
			if len(matches) == 0 {
				notFound = true
				return
			}
			target = matches[0]
		}
		styles, _ := giobackend.ComputeStyles(t.parsed)
		out = extractVisibleText(target, styles, jsOn)
	})
	if notFound {
		return "", fmt.Errorf("browser: no element matching selector %q", selector)
	}
	return out, nil
}

// Markdown converts the current page body to GitHub-flavored Markdown,
// mirroring "asagao render -format markdown" without mutating the live DOM.
func (t *Tab) Markdown() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return "", fmt.Errorf("browser: no page loaded")
	}
	jsOn := scripting.New().Enabled()
	var (
		md       string
		styleErr error
	)
	t.parsed.Session.Sync(func() {
		// Collapsed <details> content is still part of the document, so style
		// it as open for the conversion and restore the live attributes right
		// after so subsequent interactions see the original DOM.
		opened := openDetailsTemporary(t.parsed.Doc.Body)
		defer restoreDetails(opened)

		var styles *css.Computed
		if styles, styleErr = giobackend.ComputeStyles(t.parsed); styleErr != nil {
			return
		}
		md = htmlmd.Convert(t.parsed.Doc, htmlmd.Options{
			Resolve:          newResolverWithOrigins(t.parsed.Doc, t.base, t.origins),
			ScriptingEnabled: jsOn,
			Styles:           styles,
		})
	})
	if styleErr != nil {
		return "", styleErr
	}
	return md, nil
}

// Structured extracts page metadata (title, description, Open Graph, Twitter
// tags, links, JSON-LD) from the current document.
func (t *Tab) Structured() (*pagemeta.Meta, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.parsed == nil {
		return nil, fmt.Errorf("browser: no page loaded")
	}
	jsOn := scripting.New().Enabled()
	var meta *pagemeta.Meta
	pageURL := ""
	if t.base != nil {
		pageURL = t.curURLValue()
	}
	t.parsed.Session.Sync(func() {
		meta = pagemeta.Extract(t.parsed.Doc, pagemeta.Options{
			Resolve:       newResolver(t.parsed.Doc, t.base),
			ScriptsInTree: jsOn,
			URL:           pageURL,
		})
	})
	return meta, nil
}

func openDetailsTemporary(root *dom.Node) []*dom.Node {
	var opened []*dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n == nil {
			return
		}
		if n.Tag == "details" {
			if _, ok := n.Attr["open"]; !ok {
				if n.Attr == nil {
					n.Attr = map[string]string{}
				}
				n.Attr["open"] = ""
				opened = append(opened, n)
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	return opened
}

func restoreDetails(opened []*dom.Node) {
	for _, n := range opened {
		delete(n.Attr, "open")
	}
}

func newResolver(doc *dom.Document, pageURL *url.URL) func(string) string {
	var base *url.URL
	if pageURL != nil {
		base = pageURL
		if bh := doc.BaseHref(); bh != "" {
			if b, err := pageURL.Parse(bh); err == nil {
				base = b
			}
		}
		if base.Scheme != "http" && base.Scheme != "https" {
			base = nil
		}
	}
	return func(ref string) string {
		ref = strings.TrimSpace(ref)
		if ref == "" || base == nil {
			return ref
		}
		u, err := base.Parse(ref)
		if err != nil {
			return ref
		}
		return u.String()
	}
}

func newResolverWithOrigins(doc *dom.Document, pageURL *url.URL, origins map[string]string) func(string) string {
	base := newResolver(doc, pageURL)
	return func(ref string) string {
		if orig, ok := origins[strings.TrimSpace(ref)]; ok {
			return orig
		}
		return base(ref)
	}
}

func findQueryMatches(root *dom.Node, matcher *css.Matcher) []*dom.Node {
	var out []*dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n == nil {
			return
		}
		if !n.IsText() && matcher.Matches(n) {
			out = append(out, n)
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	return out
}

func buildQueryMatch(i int, n *dom.Node, boxes map[*dom.Node]*QueryBox) QueryMatch {
	rawHTML := dom.Serialize(n)
	truncated := false
	if r := []rune(rawHTML); len(r) > maxQueryHTML {
		rawHTML = string(r[:maxQueryHTML]) + string(queryEllipsis)
		truncated = true
	}
	attrs := make(map[string]string, len(n.Attr))
	for _, e := range n.AttrEntries() {
		attrs[e.Name] = e.Value
	}
	return QueryMatch{
		Index:         i,
		Tag:           n.Tag,
		ID:            n.Attr["id"],
		Class:         n.Attr["class"],
		Attributes:    attrs,
		Text:          queryNodeText(n),
		HTML:          rawHTML,
		HTMLTruncated: truncated,
		Line:          n.Line,
		Path:          dom.NodePath(n),
		Box:           boxes[n],
	}
}

func queryNodeText(n *dom.Node) string {
	var sb strings.Builder
	var walk func(x *dom.Node)
	walk = func(x *dom.Node) {
		if x.IsText() {
			sb.WriteString(x.Text)
			sb.WriteByte(' ')
			return
		}
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	walk(n)
	s := strings.Join(strings.Fields(sb.String()), " ")
	if r := []rune(s); len(r) > maxQueryText {
		s = string(r[:maxQueryText]) + string(queryEllipsis)
	}
	return s
}

func queryElementBoxes(r *giobackend.Renderer, p *giobackend.Parsed, nodes []*dom.Node) map[*dom.Node]*QueryBox {
	out := make(map[*dom.Node]*QueryBox)
	geo, err := r.LayoutBoxes(p)
	if err != nil {
		return out
	}
	var missing []*dom.Node
	for _, n := range nodes {
		if g, ok := geo[n]; ok {
			out[n] = &QueryBox{Page: 0, X: round2(g.X), Y: round2(g.Y), Width: round2(g.Width), Height: round2(g.Height)}
		} else {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		for n, b := range queryItemUnionBoxes(r, p, missing) {
			out[n] = b
		}
	}
	return out
}

func queryItemUnionBoxes(r *giobackend.Renderer, p *giobackend.Parsed, nodes []*dom.Node) map[*dom.Node]*QueryBox {
	want := make(map[string]*dom.Node, len(nodes))
	for _, n := range nodes {
		want[dom.NodePath(n)] = n
	}
	owner := func(path string) *dom.Node {
		var best *dom.Node
		bestLen := -1
		for wp, n := range want {
			if path == wp || hasPathPrefix(path, wp) {
				if len(wp) > bestLen {
					best, bestLen = n, len(wp)
				}
			}
		}
		return best
	}
	out := make(map[*dom.Node]*QueryBox)
	pages, err := r.LayoutPages(p)
	if err != nil {
		return out
	}
	for pi, page := range pages {
		for _, it := range page.Items {
			src := itemSource(it)
			if src.Path == "" {
				continue
			}
			n := owner(src.Path)
			if n == nil {
				continue
			}
			x, y, w, h, ok := itemRect(it)
			if !ok {
				continue
			}
			b := out[n]
			if b == nil {
				out[n] = &QueryBox{Page: pi, X: round2(x), Y: round2(y), Width: round2(w), Height: round2(h)}
				continue
			}
			if b.Page != pi {
				continue
			}
			x2 := math.Max(b.X+b.Width, x+w)
			y2 := math.Max(b.Y+b.Height, y+h)
			b.X = math.Min(b.X, x)
			b.Y = math.Min(b.Y, y)
			b.Width = round2(x2 - b.X)
			b.Height = round2(y2 - b.Y)
			b.X = round2(b.X)
			b.Y = round2(b.Y)
		}
	}
	return out
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

// extractVisibleText collects readable text from root, omitting non-rendered
// elements and preserving line breaks across block elements and <br>.
func extractVisibleText(root *dom.Node, styles *css.Computed, scriptingEnabled bool) string {
	var lines []string
	var cur strings.Builder
	flushLine := func() {
		s := strings.Join(strings.Fields(cur.String()), " ")
		cur.Reset()
		if s != "" {
			lines = append(lines, s)
		}
	}
	isExcluded := func(n *dom.Node) bool {
		if _, ok := n.Attr["hidden"]; ok {
			return true
		}
		switch n.Tag {
		case "script", "style", "template", "head", "meta", "link", "title":
			return true
		case "noscript":
			return scriptingEnabled
		case "dialog":
			_, open := n.Attr["open"]
			return !open
		}
		if styles != nil && styles.Style(n).Display == "none" {
			return true
		}
		return false
	}
	isBlock := func(n *dom.Node) bool {
		if styles != nil {
			switch styles.Style(n).Display {
			case "block", "flex", "grid", "list-item", "table", "table-row", "table-caption":
				return true
			case "inline", "inline-block", "inline-flex", "inline-grid", "table-cell":
				return false
			}
		}
		switch n.Tag {
		case "address", "article", "aside", "blockquote", "dd", "details", "div", "dl", "dt",
			"fieldset", "figcaption", "figure", "footer", "form", "h1", "h2", "h3", "h4", "h5", "h6",
			"header", "hr", "li", "main", "nav", "ol", "p", "pre", "section", "summary", "table", "tr", "ul":
			return true
		}
		return false
	}
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n == nil {
			return
		}
		if n.IsText() {
			if styles != nil {
				v := styles.Style(n).Visibility
				if v == "hidden" || v == "collapse" {
					return
				}
			}
			cur.WriteString(n.Text)
			cur.WriteByte(' ')
			return
		}
		if isExcluded(n) {
			return
		}
		if n.Tag == "br" {
			flushLine()
			return
		}
		block := isBlock(n)
		if block {
			flushLine()
		}
		for _, ch := range n.Children {
			walk(ch)
		}
		if block {
			flushLine()
		}
	}
	walk(root)
	flushLine()
	return strings.Join(lines, "\n")
}
