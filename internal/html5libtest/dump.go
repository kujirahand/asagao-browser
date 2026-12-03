//go:build html5lib

package html5libtest

import (
	"sort"
	"strings"

	"golang.org/x/net/html"
)

// dumpNodes renders sibling nodes (first level at depth 0) in the html5lib
// "#document" format.
func dumpNodes(first *html.Node) string {
	var sb strings.Builder
	for n := first; n != nil; n = n.NextSibling {
		dumpNode(&sb, n, 0)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func dumpList(nodes []*html.Node) string {
	var sb strings.Builder
	for _, n := range nodes {
		dumpNode(&sb, n, 0)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func emit(sb *strings.Builder, depth int, s string) {
	sb.WriteString("| ")
	sb.WriteString(strings.Repeat("  ", depth))
	sb.WriteString(s)
	sb.WriteByte('\n')
}

func dumpNode(sb *strings.Builder, n *html.Node, depth int) {
	switch n.Type {
	case html.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			dumpNode(sb, c, depth)
		}
	case html.DoctypeNode:
		var pub, sys string
		for _, a := range n.Attr {
			switch a.Key {
			case "public":
				pub = a.Val
			case "system":
				sys = a.Val
			}
		}
		if pub == "" && sys == "" {
			emit(sb, depth, "<!DOCTYPE "+n.Data+">")
		} else {
			emit(sb, depth, "<!DOCTYPE "+n.Data+` "`+pub+`" "`+sys+`">`)
		}
	case html.CommentNode:
		emit(sb, depth, "<!-- "+n.Data+" -->")
	case html.TextNode:
		emit(sb, depth, `"`+n.Data+`"`)
	case html.ElementNode:
		name := n.Data
		if n.Namespace == "svg" || n.Namespace == "math" {
			name = n.Namespace + " " + name
		}
		emit(sb, depth, "<"+name+">")
		type attr struct{ name, val string }
		attrs := make([]attr, 0, len(n.Attr))
		for _, a := range n.Attr {
			k := a.Key
			if a.Namespace != "" {
				k = a.Namespace + " " + k
			}
			attrs = append(attrs, attr{k, a.Val})
		}
		sort.SliceStable(attrs, func(i, j int) bool { return attrs[i].name < attrs[j].name })
		for _, a := range attrs {
			emit(sb, depth+1, a.name+`="`+a.val+`"`)
		}
		// x/net keeps a template's contents as ordinary children; html5lib
		// hangs them under a "content" pseudo-node, which is present even
		// when the template is empty.
		if n.Namespace == "" && n.Data == "template" {
			emit(sb, depth+1, "content")
			depth++
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			dumpNode(sb, c, depth+1)
		}
	}
}
