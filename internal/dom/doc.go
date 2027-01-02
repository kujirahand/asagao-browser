// Package dom parses HTML into a small node tree built on golang.org/x/net/html.
package dom

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"net/http"
	"sort"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/unicode"
)

// Node is an element, text, or comment node. A comment node has Tag
// "#comment" and Text holding the comment body without the "<!--" and
// "-->" delimiters.
type Node struct {
	// Tag is the lower-case element name; empty for text nodes and
	// "#comment" for comment nodes.
	Tag      string
	Attr     map[string]string
	Children []*Node
	Parent   *Node
	// Text is the character data of a text node.
	Text string
	// CDATA marks a text node as a CDATA section (created by
	// document.createCDATASection in the scripting layer): it carries
	// character data exactly like a text node, but reports nodeType 4
	// and nodeName "#cdata-section" to scripts.
	CDATA bool
	// Line is the source line (1-based) of the element's start tag; a text
	// node has the line of its parent. 0 means unknown, as for nodes the
	// parser added or a script created.
	Line int
	// FormValue is the current value of an edited input or textarea. A nil
	// pointer means the current value still follows the markup default.
	FormValue *string
	// FormSelected and FormChecked override the corresponding markup defaults.
	FormSelected *bool
	FormChecked  *bool
	// DialogModal reports whether a <dialog> is currently open as a modal
	// dialog (showModal()). Scripting maintains it; the cascade and layout
	// read it to position the dialog in the viewport and draw its
	// ::backdrop. It is false for a closed dialog and for one opened with
	// show().
	DialogModal bool
	// DialogModalSeq orders modal dialogs by when they were opened with
	// showModal(): a larger value was opened later and sits higher in
	// the top layer. Scripting assigns it from a global counter; it is
	// 0 for a dialog that is not modal.
	DialogModalSeq int64
	// ScriptStarted is a <script> element's "already started" flag
	// as far as it outlives the session's own bookkeeping: scripting
	// sets it on the scripts of a DOMParser document and cloning
	// copies it, so such a script never runs, even after it is
	// imported, adopted or cloned into the main document (Issue
	// #907). It is false for every other node.
	ScriptStarted bool
	// ScriptNotForceAsync records that a <script> element's "force
	// async" flag is unset: the document parser created it, or its
	// async attribute or property has been set. The zero value is the
	// flag's initial state, so a script a page creates, or one a
	// fragment parse makes, reports async = true (Issue #907).
	ScriptNotForceAsync bool
	// ScriptParserBlocking marks a <script> element a streaming parse
	// (streamHTML and relatives) inserted without an async or defer
	// attribute: parsing waits for it, so scripting runs it at the
	// insertion when its code is at hand (Issue #907).
	ScriptParserBlocking bool
	// ShadowRoot is the shadow root attached to this element by
	// attachShadow, or nil. It is not part of Children: the cascade
	// renders the shadow tree in place of the element's light children,
	// projecting light children into <slot> elements (Issue #198).
	ShadowRoot *Node
	// ShadowHost is set on a shadow root node and points back to its
	// host element.
	ShadowHost *Node
	// SlotAssignment is set on a shadow root node: "manual" for a root
	// attached with slotAssignment: "manual", "" (named) otherwise
	// (Issue #956).
	SlotAssignment string
	// ManualAssigned is set on a <slot> element: the ordered nodes given
	// to slot.assign(), or nil when the slot was never assigned. Only
	// entries whose parent is the slot's host are assigned (Issue #956).
	ManualAssigned []*Node
	// NS is the namespace URI of an element ("" means the null
	// namespace). Set by the parser from the x/net/html namespace and
	// by the scripting layer's createElement / createElementNS.
	NS string
	// Prefix is the element's namespace prefix ("" means null).
	Prefix string
	// AttrNS records, per storage key, the namespace info of
	// attributes that have one (set via setAttributeNS or parsed
	// from foreign content). Attributes whose storage key is plain
	// (see AttrKeyFor) are in the null namespace with no prefix and
	// a local name equal to their qualified name. Nil when no
	// attribute has a namespace.
	AttrNS map[string]AttrNSInfo
	// AttrOrder lists the storage keys of Attr in insertion order:
	// the DOM attribute list order the scripting layer reports
	// through element.attributes and getAttributeNames. Writes that
	// bypass the ordered setters may leave a key unlisted;
	// AttrEntries appends such keys at the end rather than dropping
	// them, so the list is a refinement, never a filter.
	AttrOrder []string
}

// AttrNSInfo is the namespace URI and prefix of one attribute.
type AttrNSInfo struct {
	NS     string
	Prefix string
}

// AttrKeyFor returns the storage key of the attribute with the
// given namespace, prefix and local name. An attribute in the null
// namespace with no prefix is keyed by its local name, which is
// also its qualified name — the form every plain Attr["id"]-style
// lookup in the engine expects. Any other attribute (a namespace,
// or a prefix in the null namespace) gets an encoded key, so two
// attributes that share a qualified name but differ in namespace
// or local name never collide in the Attr map, and a namespaced
// attribute never leaks into a plain-name lookup.
func AttrKeyFor(ns, prefix, local string) string {
	if ns == "" && prefix == "" {
		return local
	}
	return "\x00" + ns + "\x01" + local
}

// attrKeyParts decodes a storage key into namespace and local
// name; the prefix lives in AttrNS, keyed by the same key.
func attrKeyParts(key string) (ns, local string, encoded bool) {
	if !strings.HasPrefix(key, "\x00") {
		return "", key, false
	}
	rest := key[1:]
	if i := strings.IndexByte(rest, '\x01'); i >= 0 {
		return rest[:i], rest[i+1:], true
	}
	return "", key, false
}

// AttrNamespace returns the namespace URI of the attribute with
// the given storage key ("" for the null namespace).
func (n *Node) AttrNamespace(key string) string {
	if n == nil {
		return ""
	}
	if ns, _, encoded := attrKeyParts(key); encoded {
		return ns
	}
	return n.AttrNS[key].NS
}

// AttrPrefix returns the prefix of the attribute with the given
// storage key ("" for null).
func (n *Node) AttrPrefix(key string) string {
	if n == nil {
		return ""
	}
	return n.AttrNS[key].Prefix
}

// AttrLocalName returns the local name of the attribute with the
// given storage key.
func (n *Node) AttrLocalName(key string) string {
	_, local, _ := attrKeyParts(key)
	return local
}

// AttrEntry is one attribute of a node, in attribute list order.
type AttrEntry struct {
	Key    string // storage key in Attr / AttrNS
	Name   string // qualified name
	NS     string // namespace URI, "" for the null namespace
	Prefix string // "" for null
	Local  string
	Value  string
}

// attrEntry builds the AttrEntry for one storage key and value.
func (n *Node) attrEntry(key, value string) AttrEntry {
	ns, local, _ := attrKeyParts(key)
	e := AttrEntry{Key: key, NS: ns, Prefix: n.AttrNS[key].Prefix, Local: local, Value: value}
	if e.Prefix != "" {
		e.Name = e.Prefix + ":" + e.Local
	} else {
		e.Name = e.Local
	}
	return e
}

// AttrEntries returns the node's attributes as an ordered list:
// AttrOrder first, then any unlisted keys in sorted order (writes
// that bypassed the ordered setters), so the result always covers
// exactly the Attr map.
func (n *Node) AttrEntries() []AttrEntry {
	if n == nil || len(n.Attr) == 0 {
		return nil
	}
	out := make([]AttrEntry, 0, len(n.Attr))
	seen := make(map[string]bool, len(n.Attr))
	add := func(key string) {
		if seen[key] {
			return
		}
		if v, ok := n.Attr[key]; ok {
			seen[key] = true
			out = append(out, n.attrEntry(key, v))
		}
	}
	for _, k := range n.AttrOrder {
		add(k)
	}
	if len(out) < len(n.Attr) {
		rest := make([]string, 0, len(n.Attr)-len(out))
		for k := range n.Attr {
			if !seen[k] {
				rest = append(rest, k)
			}
		}
		sort.Strings(rest)
		for _, k := range rest {
			add(k)
		}
	}
	return out
}

// SetAttrEntry stores value under the storage key, allocating the
// map and recording the key's position in the attribute order.
func (n *Node) SetAttrEntry(key, value string) {
	if n.Attr == nil {
		n.Attr = map[string]string{}
	}
	if _, ok := n.Attr[key]; !ok {
		n.AttrOrder = append(n.AttrOrder, key)
	}
	n.Attr[key] = value
}

// DeleteAttrEntry removes the attribute with the storage key,
// including its namespace info and order entry.
func (n *Node) DeleteAttrEntry(key string) {
	if _, ok := n.Attr[key]; !ok {
		return
	}
	delete(n.Attr, key)
	delete(n.AttrNS, key)
	for i, k := range n.AttrOrder {
		if k == key {
			n.AttrOrder = append(n.AttrOrder[:i], n.AttrOrder[i+1:]...)
			break
		}
	}
}

// SetAttrNS records namespace info for an attribute's storage
// key; an empty ns and empty prefix clear the entry (the
// null-namespace default).
func (n *Node) SetAttrNS(key, ns, prefix string) {
	if ns == "" && prefix == "" {
		delete(n.AttrNS, key)
		return
	}
	if n.AttrNS == nil {
		n.AttrNS = map[string]AttrNSInfo{}
	}
	n.AttrNS[key] = AttrNSInfo{NS: ns, Prefix: prefix}
}

// DeleteAttrNS drops any namespace info recorded for the key.
func (n *Node) DeleteAttrNS(key string) { delete(n.AttrNS, key) }

// elementNSURI maps an x/net/html element namespace ("", "svg",
// "math") to its namespace URI.
func elementNSURI(ns string) string {
	switch ns {
	case "svg":
		return "http://www.w3.org/2000/svg"
	case "math":
		return "http://www.w3.org/1998/Math/MathML"
	}
	return "http://www.w3.org/1999/xhtml"
}

// attrNSURI maps an x/net/html foreign-attribute namespace key
// ("xlink", "xml", "xmlns") to its namespace URI.
func attrNSURI(ns string) string {
	switch ns {
	case "xlink":
		return "http://www.w3.org/1999/xlink"
	case "xml":
		return "http://www.w3.org/XML/1998/namespace"
	case "xmlns":
		return "http://www.w3.org/2000/xmlns/"
	}
	return ""
}

// setHTMLAttr stores one parsed attribute on n: for foreign
// content x/net/html reports the namespace key separately and the
// key is the local name, so the attribute is stored under its
// (namespace, local name) storage key with the prefix recorded.
func setHTMLAttr(n *Node, a html.Attribute) {
	local := strings.ToLower(a.Key)
	if a.Namespace != "" {
		ns := attrNSURI(a.Namespace)
		key := AttrKeyFor(ns, a.Namespace, local)
		n.SetAttrNS(key, ns, a.Namespace)
		n.SetAttrEntry(key, a.Val)
		return
	}
	n.SetAttrEntry(local, a.Val)
}

// piTagName is the Tag of a processing instruction node: its
// target is in Attr["target"] and its data in Text. The constant is
// duplicated in the scripting layer (piTag), which builds the same
// node shape for document.createProcessingInstruction.
const piTagName = "#processing-instruction"

// bogusCommentPI converts the data of an HTML bogus comment that
// came from "<?...>" markup into a processing instruction node:
// the tokenizer reports the comment data as "?target data?" (the
// leading "?" is the reconsumed character, and a "?" immediately
// before the closing ">" belongs to the "?>" terminator). Comments
// whose data does not start with "?" (from "</x" or "<!x" markup,
// and ordinary <!-- --> comments) stay comments. ok is false for
// those.
func bogusCommentPI(data string, parent *Node) (n *Node, ok bool) {
	if !strings.HasPrefix(data, "?") {
		return nil, false
	}
	s := strings.TrimSuffix(data[1:], "?")
	target, pdata := s, ""
	if i := strings.IndexAny(s, " \t\n\f\r"); i >= 0 {
		target, pdata = s[:i], s[i+1:]
	}
	return &Node{Tag: piTagName, Text: pdata, Attr: map[string]string{"target": target}, Parent: parent}, true
}

// commentOrPI builds the node for one HTML comment token: a
// processing instruction when the comment is a "<?...>" bogus
// comment, a #comment node otherwise.
func commentOrPI(data string, parent *Node) *Node {
	if n, ok := bogusCommentPI(data, parent); ok {
		return n
	}
	return &Node{Tag: "#comment", Text: data, Parent: parent}
}

// IsText reports whether n is a text node.
func (n *Node) IsText() bool { return n.Tag == "" }

// IsComment reports whether n is a comment node.
func (n *Node) IsComment() bool { return n.Tag == "#comment" }

// IsCDATA reports whether n is a CDATA section node (a text node with
// the CDATA flag set).
func (n *Node) IsCDATA() bool { return n.IsText() && n.CDATA }

// SheetRef is one stylesheet source: a <style> element or a <link
// rel="stylesheet">.
type SheetRef struct {
	// Href is the link target; empty for a <style> element.
	Href string
	// Text is the contents of a <style> element; empty for a link.
	Text string
	// Media is the media attribute; empty means all media.
	Media string
	// InNoscript is true when the element sits inside <noscript>. A
	// script-enabled viewer ignores such sheets.
	InNoscript bool
}

// inNoscript reports whether n or one of its ancestors is a <noscript>.
func inNoscript(n *Node) bool {
	for ; n != nil; n = n.Parent {
		if n.Tag == "noscript" {
			return true
		}
	}
	return false
}

// ScriptRef is one <script> element, recorded in document order. Script
// elements are not part of the node tree; Parent and Prev record where
// the element sat, so the scripting layer can place a node for it at
// the original position (a script's parent and siblings are observable,
// and React hydration claims script elements where the SSR markup put
// them — Issue #496).
type ScriptRef struct {
	// Type is the type attribute; HasType tells whether it was present.
	Type    string
	HasType bool
	// Src is the src attribute (trimmed); empty for an inline script.
	Src string
	// OrigSrc is the data-asagao-src attribute: the original absolute URL
	// when the loader rewrote Src to a local file name. Empty otherwise.
	OrigSrc string
	// Text is the element's text content.
	Text string
	// Attr holds every other attribute (lower-case names), such as id and
	// data-*, so scripts can find their own element.
	Attr map[string]string
	// Parent is the element the script sat in; nil when unknown (a
	// ScriptRef built by hand rather than by Parse).
	Parent *Node
	// Prev is the sibling node the parser kept in the tree immediately
	// before the script (an element or a text node); nil when the script
	// was the first kept child of Parent.
	Prev *Node
}

// Document is a parsed HTML document.
type Document struct {
	// DynamicMask is the host resolver for external CSS masks.
	DynamicMask func(string) string
	// ScriptingEnabled is true when the document was read with scripting on.
	// <noscript> then stays in the DOM, but it is not rendered.
	ScriptingEnabled bool
	// DefinedCustomElements records the custom element names a script
	// registered with customElements.define(), so the CSS cascade can
	// evaluate :defined against the registry (Issue #571). Nil when no
	// script registered anything.
	DefinedCustomElements map[string]bool
	// Scripts lists the <script> elements in document order.
	Scripts []ScriptRef
	// Doctype is the document's doctype node (Tag "#doctype", name
	// in Text, publicId / systemId in Attr), or nil. It is not part
	// of the element tree; the scripting layer exposes it as
	// document.doctype and as the document's first child.
	Doctype *Node
	// DocChildren, when non-nil, is the document's full ordered
	// child list (doctype, prolog processing instructions and
	// comments, the root element, epilog nodes). ParseXML fills it;
	// HTML documents leave it nil and the scripting layer derives
	// the list from Doctype and the root element instead.
	DocChildren []*Node
	// ContentType is the document's MIME type when a maker needs
	// one other than the default (an HTML document is "text/html",
	// any other parsed document "application/xml"). ParseXML
	// records the type DOMParser was asked for, so an XHTML
	// document keeps "application/xhtml+xml".
	ContentType string
	Body        *Node
	// Title is the text of the first title element.
	Title string
	// Author, Subject and Keywords come from <meta name="author">,
	// <meta name="description"> and <meta name="keywords">.
	Author, Subject, Keywords string
	// MetaRefreshes lists syntactically valid refresh directives in document order.
	MetaRefreshes []MetaRefresh
	// Frameset is the first <frameset> element, or nil for a normal document.
	Frameset *Node
	// StylesheetText holds the contents of all <style> elements in document order.
	StylesheetText []string
	// Sheets lists the <style> elements and stylesheet <link> elements in
	// document order.
	Sheets []SheetRef
}

// isStylesheetLink reports whether attr describes a <link> that loads an
// author stylesheet: rel contains "stylesheet" but not "alternate", and href
// is present.
func isStylesheetLink(attr map[string]string) bool {
	if strings.TrimSpace(attr["href"]) == "" {
		return false
	}
	var sheet, alt bool
	for _, tok := range strings.Fields(strings.ToLower(attr["rel"])) {
		switch tok {
		case "stylesheet":
			sheet = true
		case "alternate":
			alt = true
		}
	}
	return sheet && !alt
}

// checkHTMLContent sniffs the head of data and rejects content that is clearly
// not a text document (executables, images, archives, ...), so that binary
// input gets a clear error instead of a parser-internal one. Only text/* and
// application/xhtml+xml pass. DetectContentType trusts a UTF-16 BOM on its
// own, so BOM'd input is decoded and the decoded text is checked instead of
// exempting it (Codex SOL review, Issue #503).
func checkHTMLContent(data []byte) error {
	if enc := utf16Encoding(data); enc != nil {
		decoded, err := enc.NewDecoder().Bytes(data)
		if err != nil {
			return fmt.Errorf("not an HTML document (invalid UTF-16 content)")
		}
		data = decoded
	}
	ct := http.DetectContentType(data)
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil {
		mt = strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	}
	if strings.HasPrefix(mt, "text/") || mt == "application/xhtml+xml" {
		return nil
	}
	return fmt.Errorf("not an HTML document (content type detected as %s)", mt)
}

// utf16Encoding returns the UTF-16 encoding indicated by a leading
// byte order mark, or nil when there is none.
func utf16Encoding(data []byte) encoding.Encoding {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return unicode.UTF16(unicode.BigEndian, unicode.UseBOM)
	}
	return nil
}

// Parse reads HTML from r and builds a Document. Comments inside the
// document are kept as #comment nodes; comments outside the root
// element (before <html> or after </html>) are dropped, as the tree
// starts at the root element.
func Parse(r io.Reader) (*Document, error) {
	// Parse as if scripting were off so that <noscript> content becomes
	// elements; whether it shows is decided by style (see giobackend).
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if err := checkHTMLContent(data); err != nil {
		return nil, err
	}
	root, err := html.ParseWithOptions(bytes.NewReader(data), html.ParseOptionEnableScripting(false))
	if err != nil {
		return nil, fmt.Errorf("cannot parse as HTML: %w", err)
	}
	doc := &Document{}
	var elems []*Node // elements in document order, for assignLines
	titleFound := false
	var walk func(h *html.Node, parent *Node)
	// docKids collects the document-level children (comments,
	// the doctype, the root element) in document order, so the
	// script layer can expose them as the document's child list
	// in source order (Issue #866: a comment before the doctype
	// precedes it in childNodes).
	var docKids []*Node
	walk = func(h *html.Node, parent *Node) {
		for c := h.FirstChild; c != nil; c = c.NextSibling {
			switch c.Type {
			case html.TextNode:
				if parent != nil {
					parent.Children = append(parent.Children, &Node{Text: c.Data, Parent: parent})
				}
			case html.ElementNode:
				switch c.Data {
				case "title":
					if !titleFound {
						titleFound = true
						for t := c.FirstChild; t != nil; t = t.NextSibling {
							if t.Type == html.TextNode {
								doc.Title += t.Data
							}
						}
					}
				case "meta":
					var name, content string
					for _, a := range c.Attr {
						switch strings.ToLower(a.Key) {
						case "name":
							name = strings.ToLower(strings.TrimSpace(a.Val))
						case "content":
							content = a.Val
						}
					}
					switch name {
					case "author":
						if doc.Author == "" {
							doc.Author = content
						}
					case "description":
						if doc.Subject == "" {
							doc.Subject = content
						}
					case "keywords":
						if doc.Keywords == "" {
							doc.Keywords = content
						}
					}
				case "style":
					var sb strings.Builder
					for t := c.FirstChild; t != nil; t = t.NextSibling {
						if t.Type == html.TextNode {
							sb.WriteString(t.Data)
						}
					}
					doc.StylesheetText = append(doc.StylesheetText, sb.String())
					ref := SheetRef{Text: sb.String(), InNoscript: inNoscript(parent)}
					for _, a := range c.Attr {
						if strings.ToLower(a.Key) == "media" {
							ref.Media = strings.TrimSpace(a.Val)
						}
					}
					doc.Sheets = append(doc.Sheets, ref)
					continue
				case "script":
					// A script inside template contents is
					// inert: it stays in the tree as an element
					// and runs only when the contents are
					// cloned into a document, so it is not
					// extracted into doc.Scripts (Issue #866).
					inTpl := false
					for a := c.Parent; a != nil; a = a.Parent {
						if a.Data == "template" && a.Namespace == "" {
							inTpl = true
							break
						}
					}
					if inTpl {
						break
					}
					ref := ScriptRef{Attr: map[string]string{}, Parent: parent}
					if parent != nil && len(parent.Children) > 0 {
						ref.Prev = parent.Children[len(parent.Children)-1]
					}
					for _, a := range c.Attr {
						ref.Attr[strings.ToLower(a.Key)] = a.Val
						switch strings.ToLower(a.Key) {
						case "type":
							ref.Type, ref.HasType = a.Val, true
						case "src":
							ref.Src = strings.TrimSpace(a.Val)
						case "data-asagao-src":
							ref.OrigSrc = strings.TrimSpace(a.Val)
						}
					}
					var sb strings.Builder
					for t := c.FirstChild; t != nil; t = t.NextSibling {
						if t.Type == html.TextNode {
							sb.WriteString(t.Data)
						}
					}
					ref.Text = sb.String()
					doc.Scripts = append(doc.Scripts, ref)
					continue
				}
				n := &Node{Tag: c.Data, Attr: map[string]string{}, Parent: parent, NS: elementNSURI(c.Namespace)}
				for _, a := range c.Attr {
					setHTMLAttr(n, a)
				}
				if c.Data == "meta" && c.Namespace == "" && strings.EqualFold(n.Attr["http-equiv"], "refresh") {
					if refresh, ok := parseMetaRefresh(n.Attr["content"]); ok {
						inTemplate := false
						for a := c.Parent; a != nil; a = a.Parent {
							if a.Data == "template" && a.Namespace == "" {
								inTemplate = true
								break
							}
						}
						if !inTemplate {
							refresh.InNoscript = inNoscript(parent)
							doc.MetaRefreshes = append(doc.MetaRefreshes, refresh)
						}
					}
				}
				if c.Data == "body" && doc.Body == nil {
					doc.Body = n
				}
				if c.Data == "frameset" && doc.Frameset == nil {
					doc.Frameset = n
				}
				if c.Data == "link" && isStylesheetLink(n.Attr) {
					doc.Sheets = append(doc.Sheets, SheetRef{Href: strings.TrimSpace(n.Attr["href"]), Media: strings.TrimSpace(n.Attr["media"]), InNoscript: inNoscript(parent)})
				}
				if parent != nil {
					parent.Children = append(parent.Children, n)
				} else {
					docKids = append(docKids, n)
				}
				elems = append(elems, n)
				walk(c, n)
			case html.CommentNode:
				if parent != nil {
					parent.Children = append(parent.Children, commentOrPI(c.Data, parent))
				} else {
					docKids = append(docKids, commentOrPI(c.Data, nil))
				}
			case html.DoctypeNode:
				// Kept out of the tree, on the Document itself
				// (see the Doctype field).
				if doc.Doctype == nil {
					dt := &Node{Tag: "#doctype", Text: c.Data, Attr: map[string]string{}}
					for _, a := range c.Attr {
						switch a.Key {
						case "public":
							dt.Attr["publicId"] = a.Val
						case "system":
							dt.Attr["systemId"] = a.Val
						}
					}
					doc.Doctype = dt
					if parent == nil {
						docKids = append(docKids, dt)
					}
				}
			}
			// Other node types are dropped.
		}
	}
	walk(root, nil)
	// The tokenizer expanded any character references in "<?...>"
	// bogus comments; restore the verbatim source data on the
	// processing instructions converted from them (see boguspi.go).
	fixRawPIs(docKids, scanRawPIComments(data))
	if len(docKids) > 0 {
		doc.DocChildren = docKids
	}
	assignLines(elems, data)
	if doc.Body == nil {
		doc.Body = &Node{Tag: "body", Attr: map[string]string{}, NS: "http://www.w3.org/1999/xhtml"}
	}
	hoistPageBreakChildren(doc.Body)
	return doc, nil
}

// ParseFragment parses s as an HTML fragment in the context of
// an element with the given tag (the element the fragment would
// become the children of), following the HTML fragment parsing
// algorithm: a fragment for a "table" context gains its tbody
// wrapper, one for "script" is raw text, and so on. Scripting is
// disabled during the parse, as in Parse.
//
// Unlike Parse, script and style elements stay in the returned
// tree (as nodes whose text child holds their content), so a
// caller grafting the fragment can run inserted scripts the way
// it runs appendChild-inserted ones. The style elements' texts
// are also returned, in document order, so the caller can
// register them as document sheets; Parse's extraction into
// Document.Sheets is the caller's job here.
func ParseFragment(contextTag, s string) ([]*Node, []string, error) {
	ctx := &html.Node{Type: html.ElementNode, Data: contextTag, DataAtom: atom.Lookup([]byte(contextTag))}
	roots, err := html.ParseFragmentWithOptions(strings.NewReader(s), ctx,
		html.ParseOptionEnableScripting(false))
	if err != nil {
		return nil, nil, err
	}
	var sheets []string
	var conv func(h *html.Node, parent *Node) *Node
	conv = func(h *html.Node, parent *Node) *Node {
		switch h.Type {
		case html.TextNode:
			return &Node{Text: h.Data, Parent: parent}
		case html.ElementNode:
			n := &Node{Tag: h.Data, Attr: map[string]string{}, Parent: parent, NS: elementNSURI(h.Namespace)}
			for _, a := range h.Attr {
				setHTMLAttr(n, a)
			}
			for c := h.FirstChild; c != nil; c = c.NextSibling {
				if cn := conv(c, n); cn != nil {
					n.Children = append(n.Children, cn)
				}
			}
			if n.Tag == "style" {
				var sb strings.Builder
				for _, c := range n.Children {
					if c.IsText() {
						sb.WriteString(c.Text)
					}
				}
				sheets = append(sheets, sb.String())
			}
			return n
		case html.CommentNode:
			return commentOrPI(h.Data, parent)
		}
		return nil // doctypes and other node types are dropped, as in Parse
	}
	var out []*Node
	for _, r := range roots {
		if n := conv(r, nil); n != nil {
			out = append(out, n)
		}
	}
	// Restore verbatim "<?...>" data, as in Parse (see boguspi.go).
	fixRawPIs(out, scanRawPIComments([]byte(s)))
	markUnclosedScript(out, s)
	return out, sheets, nil
}

// markUnclosedScript sets ScriptStarted on a script element the
// fragment input leaves open at EOF: the HTML fragment parsing rules
// mark such a script already started, so it never runs (Issue #907).
// The check is textual — the input's last "<script" (in any case) has
// no "</script" after it — and the flag goes to the last script
// element in document order, the one that start tag opened.
func markUnclosedScript(roots []*Node, s string) {
	lower := strings.ToLower(s)
	i := strings.LastIndex(lower, "<script")
	if i < 0 || strings.Contains(lower[i:], "</script") {
		return
	}
	var last *Node
	var walk func(ns []*Node)
	walk = func(ns []*Node) {
		for _, n := range ns {
			if n.Tag == "script" {
				last = n
			}
			walk(n.Children)
		}
	}
	walk(roots)
	if last != nil {
		last.ScriptStarted = true
	}
}

// hoistPageBreakChildren moves the children of every <page-break> element
// to just after it, keeping their order. The HTML parser treats the unknown
// element as a container, so <page-break><p>b</p> would otherwise nest the
// paragraph inside it; hoisting makes the element behave as if it were void.
func hoistPageBreakChildren(n *Node) {
	for i := 0; i < len(n.Children); i++ {
		c := n.Children[i]
		if c.Tag == "page-break" && len(c.Children) > 0 {
			moved := c.Children
			c.Children = nil
			rest := append([]*Node{}, n.Children[i+1:]...)
			n.Children = append(append(n.Children[:i+1], moved...), rest...)
			for _, m := range moved {
				m.Parent = n
			}
		}
	}
	for _, c := range n.Children {
		hoistPageBreakChildren(c)
	}
}
