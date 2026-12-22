package dom

import (
	"bytes"
	"strings"
)

// This file works around an x/net/html tokenizer deviation: it
// expands character references in comment data, while the HTML
// standard keeps comment data — and therefore the data of the
// processing instructions built from "<?...>" bogus comments —
// verbatim (Issue #866, WPT dom/nodes
// processing-instruction-attributes.html: data is preserved
// verbatim, character references included).
//
// scanRawPIComments recovers the verbatim data of every "<?...>"
// bogus comment in the source, and fixRawPIs pairs the converted
// processing instruction nodes back up with it. The pairing is
// all-or-nothing: if the scan and the parse disagree about how
// many such comments exist (a construct the scan does not model,
// e.g. a "<?" inside a foreign-content CDATA section), the
// tokenizer's data is kept, so the fix-up can only ever restore
// data, never corrupt it.

// rawTextTags are the elements whose contents the tokenizer reads
// as raw text or RCDATA: markup-looking text inside them is not
// markup. (noscript is absent on purpose: Parse disables
// scripting, so its contents parse as ordinary markup.)
var rawTextTags = map[string]bool{
	"script": true, "style": true, "xmp": true, "iframe": true,
	"noembed": true, "noframes": true, "textarea": true, "title": true,
}

func isASCIIAlpha(c byte) bool {
	return ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

// scanRawPIComments returns the comment data of every "<?...>"
// bogus comment in src, in document order: the bytes from the "?"
// up to (not including) the closing ">", exactly as written.
func scanRawPIComments(src []byte) []string {
	var spans []string
	i := 0
	for i < len(src) {
		lt := bytes.IndexByte(src[i:], '<')
		if lt < 0 {
			break
		}
		i += lt
		rest := src[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			i += commentSpan(rest)
		case bytes.HasPrefix(rest, []byte("<?")):
			gt := bytes.IndexByte(rest, '>')
			if gt < 0 {
				spans = append(spans, string(rest[1:]))
				i = len(src)
			} else {
				spans = append(spans, string(rest[1:gt]))
				i += gt + 1
			}
		case bytes.HasPrefix(rest, []byte("<!")):
			// A doctype or a "<!x" bogus comment: both end at
			// the first ">".
			i += bogusSpan(rest)
		case bytes.HasPrefix(rest, []byte("</")) && len(rest) > 2 && rest[2] == '>':
			i += 3 // "</>" is dropped entirely
		case bytes.HasPrefix(rest, []byte("</")) && len(rest) > 2 && !isASCIIAlpha(rest[2]):
			// A "</ x" bogus comment.
			i += bogusSpan(rest)
		case len(rest) > 1 && isASCIIAlpha(rest[1]):
			name, adv := scanTag(rest)
			i += adv
			if name == "plaintext" {
				i = len(src)
			} else if rawTextTags[name] {
				end := rawTextEnd(src, i, name)
				if end < 0 {
					i = len(src)
				} else {
					i = end // the close tag is scanned next round
				}
			}
		case bytes.HasPrefix(rest, []byte("</")):
			// An ordinary end tag.
			_, adv := scanTag(rest)
			i += adv
		default:
			i++
		}
	}
	return spans
}

// commentSpan returns the length of the "<!--" comment starting at
// the beginning of rest: up to and including the first "-->" or
// "--!>", with the abrupt closings "<!-->" and "<!--->" handled.
func commentSpan(rest []byte) int {
	body := rest[4:]
	if bytes.HasPrefix(body, []byte(">")) {
		return 5
	}
	if bytes.HasPrefix(body, []byte("->")) {
		return 6
	}
	end := len(rest)
	if j := bytes.Index(body, []byte("-->")); j >= 0 && 4+j+3 < end {
		end = 4 + j + 3
	}
	if j := bytes.Index(body, []byte("--!>")); j >= 0 && 4+j+4 < end {
		end = 4 + j + 4
	}
	return end
}

// bogusSpan returns the length of the bogus comment (or doctype)
// starting at the beginning of rest: up to and including the
// first ">".
func bogusSpan(rest []byte) int {
	if gt := bytes.IndexByte(rest, '>'); gt >= 0 {
		return gt + 1
	}
	return len(rest)
}

// scanTag scans a tag starting at rest[0] == '<' and returns its
// lowercased name and the length up to and including the closing
// ">". Quoted attribute values may contain ">" and are skipped.
func scanTag(rest []byte) (string, int) {
	i := 1
	if i < len(rest) && rest[i] == '/' {
		i++
	}
	start := i
	for i < len(rest) {
		c := rest[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == '/' || c == '>' {
			break
		}
		i++
	}
	name := strings.ToLower(string(rest[start:i]))
	for i < len(rest) {
		switch rest[i] {
		case '>':
			return name, i + 1
		case '"', '\'':
			q := rest[i]
			i++
			for i < len(rest) && rest[i] != q {
				i++
			}
			if i < len(rest) {
				i++
			}
		default:
			i++
		}
	}
	return name, len(rest)
}

// rawTextEnd returns the index of the "<" of the appropriate end
// tag for a raw-text element ("</name" followed by whitespace,
// "/" or ">"), or -1 when the element never closes.
func rawTextEnd(src []byte, from int, name string) int {
	for i := from; i+1 < len(src); i++ {
		if src[i] != '<' || src[i+1] != '/' {
			continue
		}
		j := i + 2
		k := 0
		for k < len(name) && j+k < len(src) && lowerByte(src[j+k]) == name[k] {
			k++
		}
		if k != len(name) {
			continue
		}
		after := j + k
		if after >= len(src) {
			return i
		}
		switch src[after] {
		case ' ', '\t', '\n', '\f', '\r', '/', '>':
			return i
		}
	}
	return -1
}

func lowerByte(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// fixRawPIs rewrites the processing instruction nodes under roots
// (in document order) with the verbatim source data in spans, when
// the counts agree exactly; see the file comment.
func fixRawPIs(roots []*Node, spans []string) {
	if len(spans) == 0 {
		return
	}
	var pis []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		if n.Tag == piTagName {
			pis = append(pis, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	if len(pis) != len(spans) {
		return
	}
	for i, n := range pis {
		// The tokenizer replaces U+0000 with U+FFFD on the way
		// in (the input stream's preprocessing); the verbatim
		// data gets the same single substitution.
		raw := strings.ReplaceAll(spans[i], "\x00", "\uFFFD")
		if fixed, ok := bogusCommentPI(raw, n.Parent); ok {
			n.Text = fixed.Text
			n.Attr = fixed.Attr
		}
	}
}
