package lint

import (
	"bytes"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/warn"
)

func countLines(b []byte) int { return bytes.Count(b, []byte("\n")) }

// A resolver maps an aggregated warning back to the source line of its
// first occurrence. Warnings are collected per (kind, key) without a
// position, so the line is recovered after the fact: exactly, from the
// DOM node the warning is about when there is one (Node.Line comes
// from the source mapping of Issue #144), or by finding the
// declaration in a <style> block or an inline style. Kinds that cannot
// be tied to a place (missing-glyph, warnings from linked stylesheets
// or the UA sheet) keep line 0, meaning unknown.
type resolver struct {
	doc    *dom.Document
	styles []styleText
	sheet  string // standalone stylesheet text (CheckCSS only), blanked

	indexed    bool
	attrLine   map[[2]string]int // (tag, attribute) -> first line
	urlLine    map[string]int    // src / href value -> first line
	inlineLine map[string]int    // property -> first line of an inline style declaring it
}

type styleText struct {
	text string // blanked copy (comments and strings emptied, offsets kept)
	base int    // document line of the first line of text
}

// docResolver builds the resolver for a parsed document. The <style>
// elements are not DOM nodes in this engine; their texts live in
// doc.Sheets, in document order. Each inline sheet is anchored to the
// <style> tag in the source whose content it verbatim matches (style
// is a raw-text element), which gives the line its text starts on; a
// sheet that matches no tag is skipped and its declarations keep
// line 0.
func docResolver(doc *dom.Document, src []byte) *resolver {
	r := &resolver{doc: doc}
	if doc == nil {
		return r
	}
	cands := styleTagTextStarts(src)
	ci := 0
	for _, s := range doc.Sheets {
		if s.Href != "" || s.Text == "" {
			continue
		}
		for ci < len(cands) {
			start := cands[ci]
			ci++
			if start+len(s.Text) <= len(src) && string(src[start:start+len(s.Text)]) == s.Text {
				r.styles = append(r.styles, styleText{blankCSS(s.Text), 1 + countLines(src[:start])})
				break
			}
		}
	}
	return r
}

// styleTagTextStarts returns the offsets at which <style> elements'
// text begins in src: just after the '>' of each <style ...> tag, in
// document order.
func styleTagTextStarts(src []byte) []int {
	var out []int
	lower := bytes.ToLower(src)
	for i := 0; i < len(lower); {
		j := bytes.Index(lower[i:], []byte("<style"))
		if j < 0 {
			break
		}
		j += i
		after := j + len("<style")
		if after < len(lower) && !isTagDelim(lower[after]) {
			i = after // e.g. <stylesheet> is not a style element
			continue
		}
		k := bytes.IndexByte(lower[after:], '>')
		if k < 0 {
			break
		}
		out = append(out, after+k+1)
		i = after + k + 1
	}
	return out
}

func isTagDelim(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '/' || c == '>'
}

// blankCSS replaces the contents of CSS comments and strings with
// spaces, keeping the length, the newlines and the delimiters, so
// offsets and lines in the result still refer to the original text.
// It keeps a declaration inside a comment or a string from being
// mistaken for a real one when searching.
func blankCSS(s string) string {
	b := []byte(s)
	const (
		normal = iota
		comment
		str
	)
	state := normal
	var quote byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch state {
		case normal:
			if c == '/' && i+1 < len(b) && b[i+1] == '*' {
				state = comment
				b[i], b[i+1] = ' ', ' '
				i++
			} else if c == '"' || c == '\'' {
				state, quote = str, c
			}
		case comment:
			if c == '*' && i+1 < len(b) && b[i+1] == '/' {
				b[i], b[i+1] = ' ', ' '
				i++
				state = normal
			} else if c != '\n' {
				b[i] = ' '
			}
		case str:
			if c == '\\' {
				b[i] = ' '
				if i+1 < len(b) && b[i+1] != '\n' {
					b[i+1] = ' '
					i++
				}
			} else if c == quote {
				state = normal
			} else if c == '\n' {
				state = normal // an unescaped newline ends the string
			} else {
				b[i] = ' '
			}
		}
	}
	return string(b)
}

func (r *resolver) eachElement(f func(*dom.Node)) {
	if r == nil || r.doc == nil || r.doc.Body == nil {
		return
	}
	root := r.doc.Body
	for root.Parent != nil {
		root = root.Parent
	}
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n == nil {
			return
		}
		if !n.IsText() {
			f(n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

// index builds the element-derived lookup tables once, so resolving
// many warnings does not re-walk the document for each of them.
func (r *resolver) index() {
	if r.indexed {
		return
	}
	r.indexed = true
	r.attrLine = map[[2]string]int{}
	r.urlLine = map[string]int{}
	r.inlineLine = map[string]int{}
	r.eachElement(func(n *dom.Node) {
		if n.Line == 0 {
			return
		}
		for a := range n.Attr {
			k := [2]string{n.Tag, a}
			if _, ok := r.attrLine[k]; !ok {
				r.attrLine[k] = n.Line
			}
		}
		for _, a := range []string{"src", "href"} {
			if v := n.Attr[a]; v != "" {
				if _, ok := r.urlLine[v]; !ok {
					r.urlLine[v] = n.Line
				}
			}
		}
		if s, ok := n.Attr["style"]; ok {
			for _, part := range strings.Split(s, ";") {
				i := strings.IndexByte(part, ':')
				if i < 0 {
					continue
				}
				prop := strings.ToLower(strings.TrimSpace(part[:i]))
				if prop != "" {
					if _, ok := r.inlineLine[prop]; !ok {
						r.inlineLine[prop] = n.Line
					}
				}
			}
		}
	})
}

// lineFor returns the source line of the first occurrence of the
// warning, or 0 when it cannot be determined.
func (r *resolver) lineFor(w warn.Warning) int {
	if r == nil {
		return 0
	}
	switch w.Kind {
	case "html-attribute":
		// The key is "tag[attr]".
		i := strings.IndexByte(w.Key, '[')
		if i < 0 || !strings.HasSuffix(w.Key, "]") {
			return 0
		}
		r.index()
		return r.attrLine[[2]string{w.Key[:i], w.Key[i+1 : len(w.Key)-1]}]
	case "remote-resource", "image-decode":
		if w.Key == "" {
			return 0
		}
		r.index()
		return r.urlLine[w.Key]
	case "css-property":
		return r.declLine(w.Key)
	case "css-value":
		prop := w.Key
		if i := strings.IndexByte(prop, ':'); i >= 0 {
			prop = strings.TrimSpace(prop[:i])
		}
		return r.declLine(prop)
	case "css-at-rule":
		return r.textLine(w.Key)
	}
	return 0
}

// declLine returns the line of the first declaration of prop in the
// document, looking at <style> blocks (and the standalone sheet) and at
// inline styles and keeping whichever comes first.
func (r *resolver) declLine(prop string) int {
	if prop == "" {
		return 0
	}
	best := 0
	keep := func(line int) {
		if line > 0 && (best == 0 || line < best) {
			best = line
		}
	}
	for _, st := range r.styles {
		if idx := findDecl(st.text, prop); idx >= 0 {
			keep(st.base + strings.Count(st.text[:idx], "\n"))
			break // style blocks are in document order
		}
	}
	if r.sheet != "" {
		if idx := findDecl(r.sheet, prop); idx >= 0 {
			keep(1 + strings.Count(r.sheet[:idx], "\n"))
		}
	}
	r.index()
	keep(r.inlineLine[prop])
	return best
}

// textLine finds the first occurrence of s (an at-rule keyword) in the
// <style> blocks or the standalone sheet.
func (r *resolver) textLine(s string) int {
	if s == "" {
		return 0
	}
	for _, st := range r.styles {
		if idx := strings.Index(st.text, s); idx >= 0 {
			return st.base + strings.Count(st.text[:idx], "\n")
		}
	}
	if r.sheet != "" {
		if idx := strings.Index(r.sheet, s); idx >= 0 {
			return 1 + strings.Count(r.sheet[:idx], "\n")
		}
	}
	return 0
}

// findDecl returns the offset of the first declaration of prop in a
// declaration list or stylesheet text: the property name at a word
// boundary (not preceded by a letter, digit, '-', '_' or '.'), followed
// by optional blanks and ':'. It returns -1 when there is none.
func findDecl(text, prop string) int {
	for from := 0; from+len(prop) <= len(text); {
		i := strings.Index(text[from:], prop)
		if i < 0 {
			return -1
		}
		i += from
		if i > 0 && isNameChar(text[i-1]) {
			from = i + 1
			continue
		}
		j := i + len(prop)
		for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\n' || text[j] == '\r' || text[j] == '\f') {
			j++
		}
		if j < len(text) && text[j] == ':' {
			return i
		}
		from = i + 1
	}
	return -1
}

func isNameChar(c byte) bool {
	return c == '-' || c == '_' || c == '.' ||
		('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}
