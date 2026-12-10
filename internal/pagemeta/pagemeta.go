// Package pagemeta extracts the structured metadata of a page (title, meta
// tags, Open Graph, Twitter cards, links and JSON-LD) from a parsed DOM
// (Issue #649). It reads the tree only: no layout, no network. The JSON
// encoding policy belongs to the caller; this package defines the types.
package pagemeta

import (
	"encoding/json"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Options controls Extract.
type Options struct {
	// Resolve turns a reference (canonical, link href) into an absolute
	// one. Nil means identity.
	Resolve func(ref string) string
	// ScriptsInTree reads <script> elements from the node tree (a
	// scripting build keeps them there). When false they come from
	// doc.Scripts.
	ScriptsInTree bool
	// URL is the page URL; it may be empty.
	URL string
}

// Link is one <link> element other than a stylesheet.
type Link struct {
	Rel      string `json:"rel,omitempty"`
	Href     string `json:"href,omitempty"`
	Hreflang string `json:"hreflang,omitempty"`
	Type     string `json:"type,omitempty"`
	Title    string `json:"title,omitempty"`
	Sizes    string `json:"sizes,omitempty"`
	Media    string `json:"media,omitempty"`
}

// JSONLdError describes a JSON-LD block that is not valid JSON.
type JSONLdError struct {
	Error string `json:"error"`
	Raw   string `json:"raw"`
}

// Meta is the fixed-schema result; empty values are "", [] or {}.
type Meta struct {
	URL          string              `json:"url"`
	Lang         string              `json:"lang"`
	Title        string              `json:"title"`
	Description  string              `json:"description"`
	Canonical    string              `json:"canonical"`
	Author       string              `json:"author"`
	Keywords     []string            `json:"keywords"`
	OpenGraph    map[string][]string `json:"openGraph"`
	Twitter      map[string][]string `json:"twitter"`
	Meta         map[string][]string `json:"meta"`
	Links        []Link              `json:"links"`
	JSONLd       []json.RawMessage   `json:"jsonLd"`
	JSONLdErrors []JSONLdError       `json:"jsonLdErrors"`
}

var ogPrefixes = []string{"og:", "article:", "book:", "profile:", "music:", "video:", "fb:"}

// Extract reads the metadata of doc.
func Extract(doc *dom.Document, opt Options) *Meta {
	m := &Meta{
		URL:          opt.URL,
		Keywords:     []string{},
		OpenGraph:    map[string][]string{},
		Twitter:      map[string][]string{},
		Meta:         map[string][]string{},
		Links:        []Link{},
		JSONLd:       []json.RawMessage{},
		JSONLdErrors: []JSONLdError{},
	}
	if doc == nil {
		return m
	}
	resolve := opt.Resolve
	if resolve == nil {
		resolve = func(s string) string { return s }
	}
	root := dom.RootOf(doc.Body)
	var titleFound bool
	var st metaState
	var svgTitle string
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n == nil || n.IsText() || n.IsComment() {
			return
		}
		if n.Tag == "svg" {
			// Foreign content carries no page metadata. Remember an
			// SVG <title> so the doc.Title fallback below can tell it
			// apart from the page title (dom.Parse takes the first
			// <title> anywhere, SVG included).
			if svgTitle == "" {
				if t := firstDescendant(n, "title"); t != nil {
					svgTitle = normalizeSpace(textOf(t))
				}
			}
			return
		}
		switch n.Tag {
		case "html":
			if m.Lang == "" {
				m.Lang = strings.TrimSpace(n.Attr["lang"])
			}
		case "title":
			if !titleFound {
				titleFound = true
				m.Title = normalizeSpace(textOf(n))
			}
		case "meta":
			m.addMeta(n.Attr, &st)
		case "link":
			m.addLink(n.Attr, resolve, &st)
		case "script":
			if opt.ScriptsInTree {
				m.addScript(n.Attr["type"], textOf(n))
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	if !titleFound {
		if dt := normalizeSpace(doc.Title); dt != "" && dt != svgTitle {
			m.Title = dt
		}
	}
	if !opt.ScriptsInTree {
		for _, s := range doc.Scripts {
			m.addScript(s.Type, s.Text)
		}
	}
	return m
}

// firstDescendant returns the first descendant of n with the given
// tag, in document order.
func firstDescendant(n *dom.Node, tag string) *dom.Node {
	for _, c := range n.Children {
		if c.Tag == tag {
			return c
		}
		if found := firstDescendant(c, tag); found != nil {
			return found
		}
	}
	return nil
}

// metaState records which first-wins fields have already appeared, so an
// empty first value still wins over a later non-empty one.
type metaState struct {
	keywords, description, author, canonical bool
}

func (m *Meta) addMeta(attr map[string]string, st *metaState) {
	content, hasContent := attr["content"]
	if !hasContent {
		return
	}
	// The classification key is the first non-empty of name, property
	// and itemprop; one <meta> is registered under that key only.
	key, fromName := "", false
	for _, k := range []string{"name", "property", "itemprop"} {
		if v := strings.ToLower(strings.TrimSpace(attr[k])); v != "" {
			key, fromName = v, k == "name"
			break
		}
	}
	if key == "" {
		return
	}
	switch {
	case hasPrefix(key, ogPrefixes):
		m.OpenGraph[key] = append(m.OpenGraph[key], content)
	case strings.HasPrefix(key, "twitter:"):
		m.Twitter[key] = append(m.Twitter[key], content)
	default:
		m.Meta[key] = append(m.Meta[key], content)
		if !fromName {
			return
		}
		switch key {
		case "description":
			if !st.description {
				st.description = true
				m.Description = content
			}
		case "author":
			if !st.author {
				st.author = true
				m.Author = content
			}
		case "keywords":
			if !st.keywords {
				st.keywords = true
				for _, part := range strings.Split(content, ",") {
					if part = strings.TrimSpace(part); part != "" {
						m.Keywords = append(m.Keywords, part)
					}
				}
			}
		}
	}
}

func (m *Meta) addLink(attr map[string]string, resolve func(string) string, st *metaState) {
	rel := strings.TrimSpace(attr["rel"])
	toks := strings.Fields(strings.ToLower(rel))
	for _, t := range toks {
		if t == "stylesheet" {
			return
		}
	}
	href := strings.TrimSpace(attr["href"])
	if href != "" {
		href = resolve(href)
	}
	// A canonical link claims the canonical slot even with an empty
	// href (first wins), but only a link with an href is listed.
	if !st.canonical {
		for _, t := range toks {
			if t == "canonical" {
				st.canonical = true
				m.Canonical = href
			}
		}
	}
	if href == "" {
		return
	}
	m.Links = append(m.Links, Link{
		Rel:      rel,
		Href:     href,
		Hreflang: strings.TrimSpace(attr["hreflang"]),
		Type:     strings.TrimSpace(attr["type"]),
		Title:    strings.TrimSpace(attr["title"]),
		Sizes:    strings.TrimSpace(attr["sizes"]),
		Media:    strings.TrimSpace(attr["media"]),
	})
}

func (m *Meta) addScript(typ, text string) {
	if i := strings.IndexByte(typ, ';'); i >= 0 {
		typ = typ[:i]
	}
	if !strings.EqualFold(strings.TrimSpace(typ), "application/ld+json") {
		return
	}
	raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "\uFEFF"))
	if json.Valid([]byte(raw)) {
		m.JSONLd = append(m.JSONLd, json.RawMessage(raw))
		return
	}
	var v any
	msg := "invalid JSON"
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		msg = err.Error()
	}
	m.JSONLdErrors = append(m.JSONLdErrors, JSONLdError{Error: msg, Raw: raw})
}

func hasPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func textOf(n *dom.Node) string {
	var sb strings.Builder
	var rec func(n *dom.Node)
	rec = func(n *dom.Node) {
		if n.IsText() {
			sb.WriteString(n.Text)
			return
		}
		for _, c := range n.Children {
			rec(c)
		}
	}
	rec(n)
	return sb.String()
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
