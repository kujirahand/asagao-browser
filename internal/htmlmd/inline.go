package htmlmd

import (
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// plainText is the concatenated character data of n and its descendants,
// skipping subtrees the converter excludes (hidden elements, scripts
// restored into the tree, and so on).
func (c *converter) plainText(n *dom.Node) string {
	var b strings.Builder
	var rec func(n *dom.Node)
	rec = func(n *dom.Node) {
		if n.IsText() {
			b.WriteString(c.text(n))
			return
		}
		if n.Tag == "br" {
			b.WriteByte('\n')
			return
		}
		for _, ch := range n.Children {
			if ch.IsComment() || c.excluded(ch) {
				continue
			}
			rec(ch)
		}
	}
	rec(n)
	return b.String()
}

// inlineChildren renders the children of n as inline Markdown fragments.
// Whitespace is left raw here; finalizeInline collapses it at block level.
func (c *converter) inlineChildren(n *dom.Node) string {
	var b strings.Builder
	for _, ch := range n.Children {
		b.WriteString(c.inline(ch))
	}
	return b.String()
}

// inline renders one node in an inline context.
func (c *converter) inline(n *dom.Node) string {
	if n.IsText() {
		return escapeText(c.text(n))
	}
	if n.IsComment() || c.excluded(n) {
		return ""
	}
	switch n.Tag {
	case "strong", "b":
		return wrap(c.inlineChildren(n), "**")
	case "em", "i":
		return wrap(c.inlineChildren(n), "*")
	case "del", "s", "strike":
		return wrap(c.inlineChildren(n), "~~")
	case "code", "kbd", "samp":
		return c.inlineCode(n)
	case "a":
		return c.link(n)
	case "img":
		return c.image(n)
	case "button":
		// A button's label is page text (Issue #681); the spaces keep
		// adjacent buttons apart.
		if s := c.inlineChildren(n); strings.TrimSpace(s) != "" {
			return " " + s + " "
		}
		return ""
	case "br":
		return brMark
	case "wbr":
		return ""
	default:
		// Inline elements, unknown elements and stray blocks all render
		// their children inline in this context.
		return c.inlineChildren(n)
	}
}

// wrap surrounds inner with mark, unless inner is only whitespace.
// Whitespace at the edges stays outside the markers: "**x **" would
// not parse as emphasis.
func wrap(inner, mark string) string {
	core := strings.TrimSpace(inner)
	if core == "" {
		return inner
	}
	lead := inner[:len(inner)-len(strings.TrimLeft(inner, " \t\n\r\f"))]
	trail := inner[len(strings.TrimRight(inner, " \t\n\r\f")):]
	return lead + mark + core + mark + trail
}

// inlineCode renders a code span whose fence is longer than any backtick
// run inside it.
func (c *converter) inlineCode(n *dom.Node) string {
	text := strings.NewReplacer("\n", " ", "\r", " ").Replace(c.plainText(n))
	fence := strings.Repeat("`", longestBacktickRun(text)+1)
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		text = " " + text + " "
	}
	return fence + text + fence
}

// linkDest formats a link destination, using the <...> form when the URL
// contains a space or parentheses, and appends the title when present.
func linkDest(url, title string) string {
	dest := url
	if strings.ContainsAny(url, " ()") {
		dest = "<" + url + ">"
	}
	if title != "" {
		title = strings.NewReplacer("\\", "\\\\", "\n", " ", "\r", " ").Replace(title)
		dest += " \"" + strings.ReplaceAll(title, "\"", "\\\"") + "\""
	}
	return dest
}

func (c *converter) resolve(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || c.opt.Resolve == nil {
		return ref
	}
	return c.opt.Resolve(ref)
}

// link renders an <a> element.
func (c *converter) link(n *dom.Node) string {
	href := strings.TrimSpace(n.Attr["href"])
	text := c.inlineChildren(n)
	// Browsers strip tabs and newlines inside the scheme and ignore
	// leading controls, so "java\tscript:" still runs; check the
	// cleaned form.
	cleaned := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, href)
	cleaned = strings.TrimLeftFunc(cleaned, func(r rune) bool { return r <= ' ' })
	if href == "" || strings.HasPrefix(strings.ToLower(cleaned), "javascript:") {
		return text
	}
	// An image as the only meaningful child becomes a linked image.
	if img, ok := soleImageChild(n); ok {
		if s := c.image(img); strings.HasPrefix(s, "![") {
			return "[" + s + "](" + linkDest(c.resolve(href), n.Attr["title"]) + ")"
		}
	}
	if strings.TrimSpace(text) == "" {
		if c.invisible(n) {
			return ""
		}
		// An icon-only link takes its accessible name (Issue #680).
		if label := strings.TrimSpace(n.Attr["aria-label"]); label != "" {
			return "[" + escapeText(label) + "](" + linkDest(c.resolve(href), n.Attr["title"]) + ")"
		}
		if title := strings.TrimSpace(n.Attr["title"]); title != "" {
			return "[" + escapeText(title) + "](" + linkDest(c.resolve(href), "") + ")"
		}
		u := c.resolve(href)
		if strings.Contains(u, "://") || strings.HasPrefix(u, "mailto:") {
			return "<" + u + ">"
		}
		// An autolink needs a scheme; a relative reference uses the
		// empty-text link form instead.
		return "[](" + linkDest(u, "") + ")"
	}
	return "[" + text + "](" + linkDest(c.resolve(href), n.Attr["title"]) + ")"
}

// soleImageChild returns the single <img> child of n when every other
// child is whitespace text.
func soleImageChild(n *dom.Node) (*dom.Node, bool) {
	var img *dom.Node
	for _, ch := range n.Children {
		if ch.IsText() && strings.TrimSpace(ch.Text) == "" {
			continue
		}
		if ch.Tag == "img" && img == nil {
			img = ch
			continue
		}
		return nil, false
	}
	return img, img != nil
}

// image renders an <img> element. An image with no usable source degrades
// to its alt text.
func (c *converter) image(n *dom.Node) string {
	if c.invisible(n) {
		return ""
	}
	src := strings.TrimSpace(n.Attr["data-asagao-lazy-src"])
	if src == "" {
		src = strings.TrimSpace(n.Attr["src"])
	}
	alt := n.Attr["alt"]
	if src == "" || strings.HasPrefix(strings.ToLower(src), "data:") {
		return escapeText(alt)
	}
	return "![" + escapeText(alt) + "](" + linkDest(c.resolve(src), n.Attr["title"]) + ")"
}
