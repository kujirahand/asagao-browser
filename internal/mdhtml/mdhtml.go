// Package mdhtml turns Markdown into the HTML document that the engine
// renders: goldmark output wrapped in a page with a stylesheet, with <pre>
// whitespace preserved and task-list checkboxes replaced by text markers.
package mdhtml

import (
	"bytes"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
	stdhtml "golang.org/x/net/html"
)

// Document renders src as an HTML document whose stylesheet is baseCSS
// followed by extraCSS.
func Document(src []byte, baseCSS, extraCSS string) ([]byte, error) {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)
	var body bytes.Buffer
	if err := md.Convert(src, &body); err != nil {
		return nil, err
	}

	var doc bytes.Buffer
	doc.WriteString("<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n<style>")
	doc.WriteString(baseCSS)
	if extraCSS != "" {
		doc.WriteString("\n")
		doc.WriteString(extraCSS)
	}
	doc.WriteString("</style>\n</head>\n<body>\n")
	doc.Write(replaceTaskListChecks(PreservePreBlocks(body.Bytes())))
	doc.WriteString("</body>\n</html>\n")
	return doc.Bytes(), nil
}

// replaceTaskListChecks rewrites GFM task-list checkboxes as text markers,
// because the engine does not render form controls: without this, checked
// and unchecked items would look exactly the same in the PDF.
func replaceTaskListChecks(htmlSrc []byte) []byte {
	s := string(htmlSrc)
	s = strings.ReplaceAll(s, `<input checked="" disabled="" type="checkbox">`, "[x]")
	s = strings.ReplaceAll(s, `<input disabled="" type="checkbox">`, "[ ]")
	return []byte(s)
}

// indexFold returns the index of the first ASCII case-insensitive match of
// sub in s at or after from, or -1.
func indexFold(s, sub string, from int) int {
	for i := from; i+len(sub) <= len(s); i++ {
		ok := true
		for j := 0; j < len(sub); j++ {
			a, b := s[i+j], sub[j]
			if 'A' <= a && a <= 'Z' {
				a += 'a' - 'A'
			}
			if 'A' <= b && b <= 'Z' {
				b += 'a' - 'A'
			}
			if a != b {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

// tagEndIndex returns the index of the '>' that closes the tag starting at
// or before from, skipping '>' inside quoted attribute values, or -1.
func tagEndIndex(s string, from int) int {
	var quote byte
	for i := from; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
		} else if c == '>' {
			return i
		}
	}
	return -1
}

// PreservePreBlocks rewrites every <pre>...</pre> block so that its line
// breaks and spaces survive the layout engine, which collapses whitespace:
// lines are joined with <br>, tabs become four spaces and every space becomes
// &nbsp;. Empty lines become a lone &nbsp; so that they keep their height.
func PreservePreBlocks(htmlSrc []byte) []byte {
	const (
		preOpen   = "<pre"
		preClose  = "</pre>"
		codeOpen  = "<code"
		codeClose = "</code>"
	)
	s := string(htmlSrc)
	var out strings.Builder
	for {
		start := indexFold(s, preOpen, 0)
		if start < 0 {
			break
		}
		// The tag must be exactly <pre> or <pre ...>, not e.g. <prefix>.
		tagEnd := tagEndIndex(s, start)
		if tagEnd < 0 {
			break
		}
		if name := s[start+len(preOpen) : tagEnd]; name != "" && name[0] != ' ' && name[0] != '\n' && name[0] != '\t' && name[0] != '\r' {
			out.WriteString(s[:tagEnd+1])
			s = s[tagEnd+1:]
			continue
		}
		end := indexFold(s, preClose, tagEnd)
		if end < 0 {
			break
		}

		inner := s[tagEnd+1 : end]
		if indexFold(inner, codeOpen, 0) == 0 {
			if i := tagEndIndex(inner, 0); i >= 0 {
				inner = inner[i+1:]
			}
		}
		if len(inner) >= len(codeClose) && indexFold(inner[len(inner)-len(codeClose):], codeClose, 0) == 0 {
			inner = inner[:len(inner)-len(codeClose)]
		}
		inner = strings.ReplaceAll(inner, "\r", "")

		lines := strings.Split(inner, "\n")
		if len(lines) > 1 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		for i, line := range lines {
			line = strings.ReplaceAll(line, "\t", "    ")
			line = strings.ReplaceAll(line, " ", "&nbsp;")
			if line == "" {
				line = "&nbsp;"
			}
			lines[i] = line
		}

		out.WriteString(s[:tagEnd+1])
		out.WriteString(strings.Join(lines, "<br>"))
		out.WriteString(preClose)
		s = s[end+len(preClose):]
	}
	out.WriteString(s)
	return []byte(out.String())
}

// ConversionDocument is Document plus a <title> taken from the first h1.
// The title is added only for the conversion path.
func ConversionDocument(src []byte, baseCSS, extraCSS string) ([]byte, error) {
	doc, err := Document(src, baseCSS, extraCSS)
	if err != nil {
		return nil, err
	}
	parsed, err := dom.Parse(bytes.NewReader(doc))
	if err != nil {
		return nil, err
	}
	var find func(*dom.Node) *dom.Node
	find = func(n *dom.Node) *dom.Node {
		if n.Tag == "h1" {
			return n
		}
		for _, c := range n.Children {
			if h := find(c); h != nil {
				return h
			}
		}
		return nil
	}
	var content func(*dom.Node) string
	content = func(n *dom.Node) string {
		if n.IsText() {
			return n.Text
		}
		var b strings.Builder
		for _, c := range n.Children {
			b.WriteString(content(c))
		}
		return b.String()
	}
	if h := find(parsed.Body); h != nil {
		doc = bytes.Replace(doc, []byte("<head>"), []byte("<head><title>"+stdhtml.EscapeString(content(h))+"</title>"), 1)
	}
	return doc, nil
}
