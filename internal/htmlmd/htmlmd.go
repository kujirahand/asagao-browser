// Package htmlmd converts a parsed HTML document into GitHub-flavored
// Markdown (Issue #649). It is the reverse of internal/mdhtml: it walks
// the DOM after scripts have run and writes the body as Markdown, keeping
// headings, lists, tables, links and code blocks. The conversion is
// deterministic: it does not guess at the "main content" and never looks
// at class or id attributes. Elements that are never rendered (script,
// style, template, hidden, closed dialogs, form controls, ...) are
// dropped, and so is content that CSS hides when styles are given.
package htmlmd

import (
	"strconv"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Options controls Convert.
type Options struct {
	// Resolve turns a link or image reference into an absolute one.
	// Nil leaves references as written.
	Resolve func(ref string) string
	// ScriptingEnabled reports that the document was read with
	// scripting on, so <noscript> content is not part of the page.
	ScriptingEnabled bool
	// Styles are the computed styles of the document. When set, content
	// that CSS hides (display: none, visibility: hidden) is left out
	// (Issue #682). Nil keeps it.
	Styles *css.Computed
}

type converter struct {
	opt Options
}

// Convert renders doc.Body as Markdown. The result ends with exactly
// one newline, or is empty when the body has no visible content.
func Convert(doc *dom.Document, opt Options) string {
	if doc == nil || doc.Body == nil {
		return ""
	}
	c := &converter{opt: opt}
	if c.excluded(doc.Body) {
		return ""
	}
	blocks := c.blocks(doc.Body)
	if len(blocks) == 0 {
		return ""
	}
	return strings.Join(blocks, "\n\n") + "\n"
}

// skipTags are never rendered as page content.
var skipTags = map[string]bool{
	"script": true, "style": true, "template": true, "title": true,
	"meta": true, "link": true, "object": true, "embed": true,
	"colgroup": true, "col": true, "head": true, "svg": true,
	"canvas": true, "iframe": true, "video": true, "audio": true,
	"source": true, "select": true, "textarea": true,
	"datalist": true,
	"noscript": false, // handled in excluded: only skipped with scripting
}

// invisible reports that CSS makes n itself not visible.
func (c *converter) invisible(n *dom.Node) bool {
	if c.opt.Styles == nil {
		return false
	}
	v := c.opt.Styles.Style(n).Visibility
	return v == "hidden" || v == "collapse"
}

// text returns the character data of a text node, or "" when hidden.
func (c *converter) text(n *dom.Node) string {
	if c.invisible(n) {
		return ""
	}
	return n.Text
}

// excluded reports whether n and its subtree produce no output.
func (c *converter) excluded(n *dom.Node) bool {
	if _, ok := n.Attr["hidden"]; ok {
		return true
	}
	if n.Tag == "noscript" {
		return c.opt.ScriptingEnabled
	}
	if n.Tag == "dialog" {
		_, open := n.Attr["open"]
		return !open
	}
	if n.Tag == "input" {
		return true // a checkbox is consumed by its <li>, never inline
	}
	// visibility: hidden is not a subtree property (a child may be
	// visible again), so it is checked on the content: see invisible.
	if c.opt.Styles != nil && c.opt.Styles.Style(n).Display == "none" {
		return true
	}
	return skipTags[n.Tag]
}

var blockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"center": true, "details": true, "div": true, "dl": true, "dt": true,
	"dd": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true,
	"h4": true, "h5": true, "h6": true, "header": true, "hr": true,
	"li": true, "main": true, "nav": true, "ol": true, "ul": true,
	"p": true, "pre": true, "section": true, "summary": true,
	"table": true,
}

var inlineTags = map[string]bool{
	"a": true, "abbr": true, "b": true, "button": true, "bdi": true, "bdo": true,
	"big": true, "br": true, "cite": true, "code": true, "data": true,
	"del": true, "dfn": true, "em": true, "font": true, "i": true,
	"img": true, "ins": true, "kbd": true, "label": true, "mark": true,
	"q": true, "rp": true, "rt": true, "ruby": true, "s": true,
	"samp": true, "small": true, "span": true, "strike": true,
	"strong": true, "sub": true, "sup": true, "time": true, "tt": true,
	"u": true, "var": true, "wbr": true,
}

func isBlockTag(tag string) bool { return blockTags[tag] }

// isBlock decides whether n starts a block in its parent's flow. Unknown
// elements are blocks when they contain a block child, inline otherwise.
func isBlock(n *dom.Node) bool {
	if blockTags[n.Tag] {
		return true
	}
	if inlineTags[n.Tag] || n.Tag == "input" {
		return false
	}
	for _, ch := range n.Children {
		if !ch.IsText() && !ch.IsComment() && isBlock(ch) {
			return true
		}
	}
	return false
}

// blocks renders the children of a container node as a list of block
// strings (each may contain newlines, none has leading/trailing blanks).
func (c *converter) blocks(n *dom.Node) []string {
	var out []string
	var inline strings.Builder
	flush := func() {
		if s := finalizeInline(inline.String()); s != "" {
			out = append(out, s)
		}
		inline.Reset()
	}
	for _, ch := range n.Children {
		if ch.IsText() {
			inline.WriteString(escapeText(c.text(ch)))
			continue
		}
		if ch.IsComment() || c.excluded(ch) {
			continue
		}
		if isBlock(ch) {
			flush()
			out = append(out, c.block(ch)...)
			continue
		}
		inline.WriteString(c.inline(ch))
	}
	flush()
	return out
}

// block renders one block-level element as zero or more blocks.
func (c *converter) block(n *dom.Node) []string {
	switch n.Tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		level := int(n.Tag[1] - '0')
		if s := finalizeInline(c.inlineChildren(n)); s != "" {
			return []string{strings.Repeat("#", level) + " " + strings.ReplaceAll(s, "\\\n", " ")}
		}
		return nil
	case "p":
		if s := finalizeInline(c.inlineChildren(n)); s != "" {
			return []string{s}
		}
		return nil
	case "hr":
		if c.invisible(n) {
			return nil
		}
		return []string{"---"}
	case "pre":
		if s := c.pre(n); s != "" {
			return []string{s}
		}
		return nil
	case "ul", "ol":
		if s := c.list(n, ""); s != "" {
			return []string{s}
		}
		return nil
	case "blockquote":
		inner := c.blocks(n)
		if len(inner) == 0 {
			return nil
		}
		joined := strings.Join(inner, "\n\n")
		lines := strings.Split(joined, "\n")
		for i, ln := range lines {
			if ln == "" {
				lines[i] = ">"
			} else {
				lines[i] = "> " + ln
			}
		}
		return []string{strings.Join(lines, "\n")}
	case "table":
		s := c.renderTable(n)
		if s == "" {
			return nil
		}
		if cap := firstChildTag(n, "caption"); cap != nil {
			if text := finalizeInline(c.inlineChildren(cap)); text != "" {
				return []string{text, s}
			}
		}
		return []string{s}
	case "dl":
		return c.defList(n)
	case "dt":
		if s := finalizeInline(c.inlineChildren(n)); s != "" {
			return []string{"**" + s + "**"}
		}
		return nil
	case "dd":
		return c.blocks(n)
	default:
		// Container blocks (div, section, form, details, li outside a
		// list, unknown elements, ...) render their children as blocks.
		return c.blocks(n)
	}
}

// defList renders a <dl>: terms as bold paragraphs, definitions as
// ordinary blocks.
func (c *converter) defList(n *dom.Node) []string {
	var out []string
	for _, ch := range n.Children {
		if ch.IsText() || ch.IsComment() || c.excluded(ch) {
			continue
		}
		out = append(out, c.block(ch)...)
	}
	return out
}

// pre renders a <pre> as a fenced code block, keeping its whitespace.
func (c *converter) pre(n *dom.Node) string {
	text := c.plainText(n)
	text = strings.TrimPrefix(text, "\n")
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return ""
	}
	fence := strings.Repeat("`", max(3, longestBacktickRun(text)+1))
	lang := codeLang(n)
	if lang == "" {
		if code := firstChildTag(n, "code"); code != nil {
			lang = codeLang(code)
		}
	}
	return fence + lang + "\n" + text + "\n" + fence
}

// codeLang extracts a language-xxx / lang-xxx class token.
func codeLang(n *dom.Node) string {
	for _, tok := range strings.Fields(n.Attr["class"]) {
		for _, p := range []string{"language-", "lang-"} {
			if strings.HasPrefix(tok, p) && len(tok) > len(p) {
				return tok[len(p):]
			}
		}
	}
	return ""
}

func firstChildTag(n *dom.Node, tag string) *dom.Node {
	for _, ch := range n.Children {
		if ch.Tag == tag {
			return ch
		}
	}
	return nil
}

// list renders a <ul> or <ol> at the given indent. Every returned line
// starts with indent.
func (c *converter) list(n *dom.Node, indent string) string {
	ordered := n.Tag == "ol"
	num := 1
	if ordered {
		if v, err := strconv.Atoi(strings.TrimSpace(n.Attr["start"])); err == nil {
			num = v
		}
	}
	var lines []string
	for _, li := range n.Children {
		if li.Tag != "li" || c.excluded(li) {
			continue
		}
		marker := "- "
		if ordered {
			marker = strconv.Itoa(num) + ". "
			num++
		}
		content := li
		if cb, checked, ok := leadingCheckbox(li); ok {
			if checked {
				marker += "[x] "
			} else {
				marker += "[ ] "
			}
			content = withoutChild(li, cb)
		}
		itemBlocks := c.blocks(content)
		if len(itemBlocks) == 0 {
			// An empty item is dropped (Issue #687), such as a spacer
			// <li></li>. A task item keeps its checkbox, and an ordered
			// item that is really empty keeps its number.
			task := strings.Contains(marker, "[")
			hidden := c.invisible(li) || !task && c.opt.Styles != nil && len(li.Children) > 0
			if !hidden && (task || ordered) {
				lines = append(lines, strings.TrimRight(indent+marker, " "))
			}
			continue
		}
		joined := itemBlocks[0]
		for _, b := range itemBlocks[1:] {
			if strings.HasPrefix(b, "- ") || isOrderedMarker(b) {
				joined += "\n" + b // a nested list stays tight
			} else {
				joined += "\n\n" + b
			}
		}
		itemLines := strings.Split(joined, "\n")
		cont := indent + strings.Repeat(" ", len(marker))
		for i, ln := range itemLines {
			switch {
			case i == 0:
				lines = append(lines, indent+marker+ln)
			case ln == "":
				lines = append(lines, "")
			default:
				lines = append(lines, cont+ln)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// isOrderedMarker reports whether a block starts with an ordered list
// marker such as "1. ".
func isOrderedMarker(b string) bool {
	i := 0
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	return i > 0 && i+2 < len(b) && b[i] == '.' && b[i+1] == ' '
}

// leadingCheckbox finds an <input type=checkbox> as the first meaningful
// child of an <li> and reports its state: the live FormChecked value
// wins over the checked attribute.
func leadingCheckbox(li *dom.Node) (cb *dom.Node, checked bool, ok bool) {
	for _, ch := range li.Children {
		if ch.IsText() && strings.TrimSpace(ch.Text) == "" || ch.IsComment() {
			continue
		}
		if ch.Tag != "input" || !strings.EqualFold(strings.TrimSpace(ch.Attr["type"]), "checkbox") {
			return nil, false, false
		}
		if _, hidden := ch.Attr["hidden"]; hidden {
			return nil, false, false
		}
		if ch.FormChecked != nil {
			return ch, *ch.FormChecked, true
		}
		_, has := ch.Attr["checked"]
		return ch, has, true
	}
	return nil, false, false
}

// withoutChild returns a shallow copy of n with child removed, so the
// checkbox input is not rendered again as content.
func withoutChild(n *dom.Node, child *dom.Node) *dom.Node {
	cp := *n
	cp.Children = nil
	for _, ch := range n.Children {
		if ch != child {
			cp.Children = append(cp.Children, ch)
		}
	}
	return &cp
}
