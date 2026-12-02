package dom

import (
	"bytes"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// lineWindow bounds how far ahead in the element list a start tag looks for
// its element. The parser adds only a few elements of its own in a row
// (html, head, body, tbody, ...), and a token whose element the parser
// dropped must not latch onto a distant element of the same name.
const lineWindow = 16

// assignLines sets Node.Line on elems (the elements of the tree in document
// order, without style and script) from a second tokenizer pass over src. The
// match is best-effort: an element the tokenizer cannot be paired with keeps
// Line 0. Text children take the line of their parent element.
func assignLines(elems []*Node, src []byte) {
	z := html.NewTokenizer(bytes.NewReader(src))
	line := 1
	next := 0 // first element of elems not yet paired
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		start := line
		line += bytes.Count(z.Raw(), []byte{'\n'})
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		nameB, _ := z.TagName()
		name := string(nameB)
		if name == "noscript" {
			// The parser runs with scripting off, so <noscript> holds elements.
			z.NextIsNotRawText()
		}
		if name == "script" || name == "style" {
			continue // not in the tree
		}
		for i := next; i < len(elems) && i < next+lineWindow; i++ {
			if elems[i].Tag == name {
				elems[i].Line = start
				next = i + 1
				break
			}
		}
	}
	for _, e := range elems {
		for _, c := range e.Children {
			if c.IsText() {
				c.Line = e.Line
			}
		}
	}
}

// NodePath returns the position of n in the tree as a path such as
// /html/body/div[1]/p[2]. The number counts the element among the siblings
// with the same tag, starting at 1; html, head and body, which occur once,
// carry none. A text node yields the path of its parent element.
func NodePath(n *Node) string {
	if n != nil && n.IsText() {
		n = n.Parent
	}
	if n == nil {
		return ""
	}
	var parts []string
	for ; n != nil; n = n.Parent {
		if n.IsText() {
			continue
		}
		switch n.Tag {
		case "html", "head", "body":
			parts = append(parts, n.Tag)
			continue
		}
		k := 1
		if n.Parent != nil {
			k = 0
			for _, s := range n.Parent.Children {
				if !s.IsText() && s.Tag == n.Tag {
					k++
				}
				if s == n {
					break
				}
			}
		}
		parts = append(parts, n.Tag+"["+strconv.Itoa(k)+"]")
	}
	var sb strings.Builder
	for i := len(parts) - 1; i >= 0; i-- {
		sb.WriteByte('/')
		sb.WriteString(parts[i])
	}
	return sb.String()
}
