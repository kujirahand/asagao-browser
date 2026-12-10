package htmlmd

import (
	"strings"
	"unicode/utf8"
)

// Placeholders protect hard breaks and non-breaking spaces from the
// whitespace collapsing pass. They are private-use code points that the
// escaping pass never produces.
const (
	brMark   = "\ue001"
	nbspMark = "\ue002"
)

// escapeText escapes the Markdown-significant characters of a text node.
// '&' is escaped only when it would start an entity reference, so plain
// ampersands stay readable. U+00A0 becomes nbspMark, which the caller
// turns into a plain space after whitespace collapsing (so it is shown
// as a space but never merged with neighbouring whitespace).
func escapeText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '\\', '`', '*', '_', '[', ']', '<':
			b.WriteByte('\\')
			b.WriteRune(r)
			i += size
		case '\ue001', '\ue002':
			// The converter's own placeholders: a literal U+E001 /
			// U+E002 in the page (icon fonts use the private use
			// area) must not turn into a hard break or a space.
			i += size
		case '~':
			if i+1 < len(s) && s[i+1] == '~' {
				b.WriteString("\\~\\~")
				i += 2
			} else {
				b.WriteByte('~')
				i++
			}
		case '&':
			if isEntityAt(s, i) {
				b.WriteString("&amp;")
			} else {
				b.WriteByte('&')
			}
			i++
		case '\u00a0':
			b.WriteString(nbspMark)
			i += size
		default:
			b.WriteString(s[i : i+size])
			i += size
		}
	}
	return b.String()
}

// isEntityAt reports whether s[i:] starts with "&name;" or "&#123;" /
// "&#x1f;" shaped text.
func isEntityAt(s string, i int) bool {
	j := i + 1
	if j < len(s) && s[j] == '#' {
		j++
	}
	start := j
	for j < len(s) && j-start < 10 && isAlnum(s[j]) {
		j++
	}
	return j > start && j < len(s) && s[j] == ';'
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// collapseWS folds runs of HTML whitespace into one space. brMark and
// nbspMark survive; the caller restores them afterwards.
func collapseWS(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r', '\f':
			space = true
		default:
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		}
	}
	return b.String()
}

// finalizeInline turns accumulated inline output into a finished block of
// text: whitespace is collapsed, hard breaks become "\\\n", non-breaking
// spaces become plain spaces, and each line that Markdown would misread
// at its start is escaped.
func finalizeInline(s string) string {
	s = collapseWS(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, brMark)
	for i, ln := range lines {
		lines[i] = strings.TrimSpace(strings.ReplaceAll(ln, nbspMark, " "))
	}
	// A <br> at the very start or end leaves an empty line; drop it
	// rather than emitting a stray backslash.
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, ln := range lines {
		lines[i] = escapeLineStart(ln)
	}
	return strings.Join(lines, "\\\n")
}

// escapeLineStart escapes a leading character that Markdown would read
// as a heading, quote, list marker, ordered marker or thematic break.
func escapeLineStart(ln string) string {
	if ln == "" {
		return ln
	}
	switch ln[0] {
	case '#', '>':
		return "\\" + ln
	case '-', '+', '*':
		if len(ln) > 1 && ln[1] == ' ' || isAll(ln, '-') && len(ln) >= 3 {
			return "\\" + ln
		}
	case '=':
		if isAll(ln, '=') && len(ln) >= 3 {
			return "\\" + ln
		}
	}
	// "1. " or "1) " at the start would become an ordered list.
	i := 0
	for i < len(ln) && ln[i] >= '0' && ln[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(ln) && (ln[i] == '.' || ln[i] == ')') && ln[i+1] == ' ' {
		return ln[:i] + "\\" + ln[i:]
	}
	return ln
}

func isAll(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != c {
			return false
		}
	}
	return len(s) > 0
}

// longestBacktickRun is the longest run of '`' in s.
func longestBacktickRun(s string) int {
	best, cur := 0, 0
	for _, r := range s {
		if r == '`' {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 0
		}
	}
	return best
}
