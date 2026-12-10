package svgimg

import (
	"bytes"
	"strings"
)

// pathParamCount returns the number of parameters one repetition of the
// path command takes, or -1 if c is not a path command.
func pathParamCount(c byte) int {
	switch c {
	case 'M', 'm', 'L', 'l', 'T', 't':
		return 2
	case 'H', 'h', 'V', 'v':
		return 1
	case 'C', 'c':
		return 6
	case 'S', 's', 'Q', 'q':
		return 4
	case 'A', 'a':
		return 7
	case 'Z', 'z':
		return 0
	}
	return -1
}

func isPathWsp(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// scanPathNumber returns the end index of the SVG number starting at i, or
// -1 if there is no valid number there.
func scanPathNumber(d string, i int) int {
	n := len(d)
	if i < n && (d[i] == '+' || d[i] == '-') {
		i++
	}
	digits := 0
	for i < n && isDigit(d[i]) {
		i++
		digits++
	}
	if i < n && d[i] == '.' {
		i++
		for i < n && isDigit(d[i]) {
			i++
			digits++
		}
	}
	if digits == 0 {
		return -1
	}
	if i < n && (d[i] == 'e' || d[i] == 'E') {
		j := i + 1
		if j < n && (d[j] == '+' || d[j] == '-') {
			j++
		}
		if j < n && isDigit(d[j]) {
			for j < n && isDigit(d[j]) {
				j++
			}
			i = j
		}
	}
	return i
}

// normalizePathData rewrites SVG path data so that every command and
// parameter is a separate space-delimited token. Arc flags are read as
// exactly one character, so compact forms such as "a20 20 0 0020 20" are
// split correctly. Input that cannot be parsed (including misplaced
// commas: at most one comma, only between two parameters) is returned
// unchanged.
func normalizePathData(d string) string {
	var out []string
	var cmd byte
	need, count := 0, 0
	lastParam := false    // the previous token was a parameter value
	commaPending := false // a comma separator awaits its right-hand value
	incomplete := func() bool { return need > 0 && (count == 0 || count%need != 0) }
	for i := 0; i < len(d); {
		c := d[i]
		if isPathWsp(c) {
			i++
			continue
		}
		if c == ',' {
			if !lastParam || commaPending {
				return d
			}
			commaPending = true
			i++
			continue
		}
		if p := pathParamCount(c); p >= 0 {
			if incomplete() || commaPending || (cmd == 0 && c != 'M' && c != 'm') {
				return d
			}
			cmd, need, count = c, p, 0
			out = append(out, string(c))
			lastParam = false
			i++
			continue
		}
		if cmd == 0 || need == 0 {
			return d
		}
		end := i + 1
		if (cmd == 'A' || cmd == 'a') && (count%7 == 3 || count%7 == 4) {
			if c != '0' && c != '1' {
				return d
			}
		} else if end = scanPathNumber(d, i); end < 0 {
			return d
		}
		out = append(out, d[i:end])
		count++
		lastParam = true
		commaPending = false
		i = end
	}
	if incomplete() || commaPending || len(out) == 0 {
		return d
	}
	return strings.Join(out, " ")
}

// normalizeSVGPaths applies normalizePathData to the value of every
// attribute named exactly "d" in the SVG source. The scan is a small
// XML-aware state machine: only attribute values inside start tags are
// considered, so text content, comments, CDATA sections, processing
// instructions and the raw content of <script> / <style> elements are
// never rewritten. It returns data itself when nothing changes.
func normalizeSVGPaths(data []byte) []byte {
	type span struct{ start, end int }
	var spans []span
	var vals []string
	record := func(start, end int) {
		old := string(data[start:end])
		if nd := normalizePathData(old); nd != old {
			spans = append(spans, span{start, end})
			vals = append(vals, nd)
		}
	}
	i := 0
	for i < len(data) {
		if data[i] != '<' {
			i++
			continue
		}
		rest := data[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			j := bytes.Index(rest[4:], []byte("-->"))
			if j < 0 {
				return data
			}
			i += 4 + j + 3
		case bytes.HasPrefix(rest, []byte("<![CDATA[")):
			j := bytes.Index(rest[9:], []byte("]]>"))
			if j < 0 {
				return data
			}
			i += 9 + j + 3
		case bytes.HasPrefix(rest, []byte("<?")):
			j := bytes.Index(rest[2:], []byte("?>"))
			if j < 0 {
				return data
			}
			i += 2 + j + 2
		case bytes.HasPrefix(rest, []byte("<!")):
			j := bytes.IndexByte(rest, '>')
			if j < 0 {
				return data
			}
			i += j + 1
		case bytes.HasPrefix(rest, []byte("</")):
			j := bytes.IndexByte(rest, '>')
			if j < 0 {
				return data
			}
			i += j + 1
		default:
			// A start tag: parse the tag name, then its attributes.
			j := i + 1
			nameStart := j
			for j < len(data) && !isPathWsp(data[j]) && data[j] != '>' && data[j] != '/' {
				j++
			}
			tagName := string(data[nameStart:j])
			selfClosing := false
			for j < len(data) {
				j = skipSpaces(data, j)
				if j >= len(data) {
					break
				}
				if data[j] == '>' {
					j++
					break
				}
				if data[j] == '/' {
					selfClosing = true
					j++
					continue
				}
				// Attribute name.
				aStart := j
				for j < len(data) && !isPathWsp(data[j]) && data[j] != '=' && data[j] != '>' && data[j] != '/' {
					j++
				}
				aName := string(data[aStart:j])
				j = skipSpaces(data, j)
				if j >= len(data) || data[j] != '=' {
					continue // a valueless attribute
				}
				j = skipSpaces(data, j+1)
				if j >= len(data) {
					break
				}
				if data[j] == '"' || data[j] == '\'' {
					q := data[j]
					vStart := j + 1
					e := bytes.IndexByte(data[vStart:], q)
					if e < 0 {
						return data
					}
					if aName == "d" {
						record(vStart, vStart+e)
					}
					j = vStart + e + 1
				} else {
					// An unquoted value runs to whitespace or '>'.
					for j < len(data) && !isPathWsp(data[j]) && data[j] != '>' {
						j++
					}
				}
			}
			i = j
			// The content of script/style is raw text: skip it whole so
			// a d="..." string inside it is never touched.
			if !selfClosing && (tagName == "script" || tagName == "style") {
				closeTag := []byte("</" + tagName)
				k := bytes.Index(data[i:], closeTag)
				if k < 0 {
					return data
				}
				i += k
			}
		}
	}
	if len(spans) == 0 {
		return data
	}
	out := make([]byte, 0, len(data)+len(data)/8)
	last := 0
	for idx, sp := range spans {
		out = append(out, data[last:sp.start]...)
		out = append(out, vals[idx]...)
		last = sp.end
	}
	return append(out, data[last:]...)
}

func skipSpaces(data []byte, i int) int {
	for i < len(data) && isPathWsp(data[i]) {
		i++
	}
	return i
}
