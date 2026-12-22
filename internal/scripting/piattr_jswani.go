//go:build asagao_js

package scripting

import (
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// Processing instruction attributes (Issue #866 stage 2): a
// processing instruction's data is a list of pseudo-attributes in
// the sense of the XML stylesheet specification, and the DOM
// exposes them through the Element-like attribute interface
// (getAttribute, setAttribute, toggleAttribute, ...). The list is
// derived from the data on every access — the DOM's "update
// attributes from data" — so the data is preserved verbatim until
// an attribute mutation rewrites it from the list ("update data
// from attributes"). A data string that does not match the
// PseudoAtts production as a whole yields no attributes at all.
// Attribute mutations surface as characterData mutation records,
// because what observably changes is the data.

type piAttr struct{ name, value string }

func isXMLSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

// parsePseudoAttrs parses data as PseudoAtts: a sequence of
// Name Eq AttValue pairs separated by whitespace, with optional
// leading and trailing whitespace. References in values resolve
// through the Reference production (character references and the
// five predefined entities only). ok is false when the whole
// string does not match, including when a name appears twice.
func parsePseudoAttrs(data string) (list []piAttr, ok bool) {
	s := []rune(data)
	i := 0
	skipS := func() {
		for i < len(s) && isXMLSpace(s[i]) {
			i++
		}
	}
	skipS()
	if i == len(s) {
		return nil, true
	}
	seen := map[string]bool{}
	for {
		// Name
		if !dom.IsXMLNameStartChar(s[i]) {
			return nil, false
		}
		start := i
		i++
		for i < len(s) && dom.IsXMLNameChar(s[i]) {
			i++
		}
		name := string(s[start:i])
		if seen[name] {
			return nil, false
		}
		seen[name] = true
		skipS()
		if i >= len(s) || s[i] != '=' {
			return nil, false
		}
		i++
		skipS()
		if i >= len(s) || (s[i] != '"' && s[i] != '\'') {
			return nil, false
		}
		quote := s[i]
		i++
		var value strings.Builder
		for {
			if i >= len(s) {
				return nil, false
			}
			c := s[i]
			if c == quote {
				i++
				break
			}
			switch {
			case c == '<':
				return nil, false
			case c == '&':
				v, n, rok := parsePIReference(s[i:])
				if !rok {
					return nil, false
				}
				value.WriteString(v)
				i += n
			case !dom.IsXMLChar(c):
				return nil, false
			default:
				value.WriteRune(c)
				i++
			}
		}
		list = append(list, piAttr{name, value.String()})
		if i == len(s) {
			return list, true
		}
		if !isXMLSpace(s[i]) {
			return nil, false
		}
		skipS()
		if i == len(s) {
			return list, true
		}
	}
}

// parsePIReference parses one Reference at the start of s (which
// begins with '&') and returns the referenced text and the number
// of runes consumed.
func parsePIReference(s []rune) (string, int, bool) {
	if len(s) > 1 && s[1] == '#' {
		j := 2
		base := 10
		if j < len(s) && s[j] == 'x' {
			base = 16
			j++
		}
		start := j
		for j < len(s) && s[j] != ';' {
			c := s[j]
			if base == 10 && (c < '0' || c > '9') ||
				base == 16 && !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return "", 0, false
			}
			j++
		}
		if j >= len(s) || j == start {
			return "", 0, false
		}
		v, err := strconv.ParseInt(string(s[start:j]), base, 32)
		if err != nil || !dom.IsXMLChar(rune(v)) {
			return "", 0, false
		}
		return string(rune(v)), j + 1, true
	}
	j := 1
	for j < len(s) && s[j] != ';' {
		j++
	}
	if j >= len(s) {
		return "", 0, false
	}
	switch string(s[1:j]) {
	case "amp":
		return "&", j + 1, true
	case "lt":
		return "<", j + 1, true
	case "gt":
		return ">", j + 1, true
	case "quot":
		return "\"", j + 1, true
	case "apos":
		return "'", j + 1, true
	}
	return "", 0, false
}

// piAttrEscaper is the escaping of "update data from attributes":
// exactly &, ", < and > are replaced; tab, newline and the other
// characters an XML attribute would escape stay literal.
var piAttrEscaper = strings.NewReplacer(
	"&", "&amp;", "\"", "&quot;", "<", "&lt;", ">", "&gt;")

// serializePseudoAttrs renders an attribute list as PI data.
func serializePseudoAttrs(list []piAttr) string {
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = a.name + "=\"" + piAttrEscaper.Replace(a.value) + "\""
	}
	return strings.Join(parts, " ")
}

// decodeUnits joins UTF-16 surrogate pairs into runes; ok is
// false when a surrogate is lone (its Go string form would have
// silently become U+FFFD, a valid XML character, so the units are
// the only place the error is still visible).
func decodeUnits(u []uint16) ([]rune, bool) {
	out := make([]rune, 0, len(u))
	for i := 0; i < len(u); i++ {
		c := u[i]
		switch {
		case c >= 0xD800 && c <= 0xDBFF:
			if i+1 >= len(u) || u[i+1] < 0xDC00 || u[i+1] > 0xDFFF {
				return nil, false
			}
			out = append(out, 0x10000+((rune(c)-0xD800)<<10)+(rune(u[i+1])-0xDC00))
			i++
		case c >= 0xDC00 && c <= 0xDFFF:
			return nil, false
		default:
			out = append(out, rune(c))
		}
	}
	return out, true
}

// validPINameValue reports whether v, read as UTF-16 code units,
// matches the XML Name production.
func (b *docBinding) validPINameValue(v jswani.Value) bool {
	if b.unitsOf != nil {
		runes, ok := decodeUnits(b.unitsOf(v))
		return ok && dom.ValidXMLName(string(runes))
	}
	return dom.ValidXMLName(v.String())
}

// validPIValueValue reports whether every character of v matches
// the XML Char production.
func (b *docBinding) validPIValueValue(v jswani.Value) bool {
	if b.unitsOf != nil {
		runes, ok := decodeUnits(b.unitsOf(v))
		if !ok {
			return false
		}
		for _, r := range runes {
			if !dom.IsXMLChar(r) {
				return false
			}
		}
		return true
	}
	for _, r := range v.String() {
		if !dom.IsXMLChar(r) {
			return false
		}
	}
	return true
}

// piAttrs returns the node's current pseudo-attribute list
// (empty when the data is malformed).
func (b *docBinding) piAttrs(n *dom.Node) []piAttr {
	list, _ := parsePseudoAttrs(n.Text)
	return list
}

// piUpdateAttrs writes an attribute list back into the node's
// data, queueing the characterData mutation that implies. For
// live ranges it is a replace data (0, length, newData), as the
// DOM Standard's processing-instruction attribute update steps
// require (Issue #866).
func (b *docBinding) piUpdateAttrs(n *dom.Node, list []piAttr) {
	s := serializePseudoAttrs(list)
	if b.rangeReplaceData != nil {
		b.rangeReplaceData(n, 0, utf16Len(n.Text), utf16Len(s))
	}
	b.setCharacterDataMutating(n, s)
}

// installPIAttributes defines the attribute interface of a
// processing instruction wrapper, replacing the element versions
// (which read the node's attribute map, where a PI keeps only its
// target).
func (b *docBinding) installPIAttributes(vm *jswani.Runtime, o *jswani.Object, n *dom.Node) {
	find := func(list []piAttr, name string) int {
		for i, a := range list {
			if a.name == name {
				return i
			}
		}
		return -1
	}
	o.Set("hasAttributes", func() bool { return len(b.piAttrs(n)) > 0 })
	o.Set("getAttributeNames", func() jswani.Value {
		list := b.piAttrs(n)
		values := make([]interface{}, len(list))
		for i, a := range list {
			values[i] = a.name
		}
		return vm.NewArray(values...).Val()
	})
	o.Set("getAttribute", func(name string) jswani.Value {
		list := b.piAttrs(n)
		if i := find(list, name); i >= 0 {
			return vm.ToValue(list[i].value)
		}
		return jswani.Null()
	})
	o.Set("hasAttribute", func(name string) bool {
		return find(b.piAttrs(n), name) >= 0
	})
	invalid := func(what, s string) {
		panic(b.domExc("InvalidCharacterError", "Failed to execute '"+what+"' on 'ProcessingInstruction': "+s))
	}
	o.Set("setAttribute", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewTypeError("Failed to execute 'setAttribute' on 'ProcessingInstruction': 2 arguments required, but only %d present.", len(call.Arguments)))
		}
		if !b.validPINameValue(call.Argument(0)) {
			invalid("setAttribute", "'"+call.Argument(0).String()+"' is not a valid attribute name")
		}
		if !b.validPIValueValue(call.Argument(1)) {
			invalid("setAttribute", "the value contains characters that are not valid in XML")
		}
		name, value := call.Argument(0).String(), call.Argument(1).String()
		list := b.piAttrs(n)
		if i := find(list, name); i >= 0 {
			list[i].value = value
		} else {
			list = append(list, piAttr{name, value})
		}
		b.piUpdateAttrs(n, list)
		return jswani.Undefined()
	})
	o.Set("removeAttribute", func(name string) {
		list := b.piAttrs(n)
		if i := find(list, name); i >= 0 {
			b.piUpdateAttrs(n, append(list[:i], list[i+1:]...))
		}
	})
	o.Set("toggleAttribute", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) == 0 {
			panic(vm.NewTypeError("Failed to execute 'toggleAttribute' on 'ProcessingInstruction': 1 argument required, but only 0 present."))
		}
		if !b.validPINameValue(call.Argument(0)) {
			invalid("toggleAttribute", "'"+call.Argument(0).String()+"' is not a valid attribute name")
		}
		name := call.Argument(0).String()
		list := b.piAttrs(n)
		i := find(list, name)
		present := i >= 0
		want := !present
		if len(call.Arguments) > 1 && !jswani.IsUndefined(call.Argument(1)) {
			want = call.Argument(1).ToBoolean()
		}
		switch {
		case want && !present:
			b.piUpdateAttrs(n, append(list, piAttr{name, ""}))
			return vm.ToValue(true)
		case !want && present:
			b.piUpdateAttrs(n, append(list[:i], list[i+1:]...))
			return vm.ToValue(false)
		}
		return vm.ToValue(present)
	})
}
