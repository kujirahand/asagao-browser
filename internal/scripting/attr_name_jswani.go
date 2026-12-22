//go:build asagao_js

package scripting

// asciiLowerAttrName lowercases only ASCII A-Z, as the DOM does for
// attribute names in HTML documents.
func asciiLowerAttrName(name string) string {
	b := []byte(name)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// asciiUpperName uppercases only ASCII a-z, as the DOM does for the
// tagName of HTML-namespace elements in HTML documents.
func asciiUpperName(name string) string {
	b := []byte(name)
	for i, c := range b {
		if c >= 'a' && c <= 'z' {
			b[i] = c - ('a' - 'A')
		}
	}
	return string(b)
}

// validAttrName reports whether name is usable as an attribute name:
// non-empty, with no whitespace, control characters or / > = <.
// Quotes are allowed: WPT's productions.js counts "'" and "\"" as
// valid attribute names for setAttribute / createAttribute.
func validAttrName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c <= 0x1F || c == 0x7F {
			return false
		}
		switch c {
		case ' ', '/', '>', '=', '<':
			return false
		}
	}
	return true
}
