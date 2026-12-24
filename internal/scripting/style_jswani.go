//go:build asagao_js

package scripting

import (
	"slices"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// This file adds the two element APIs page scripts reach for first
// when showing and hiding content (Issue #66): el.style and
// el.classList. Both are backed by the element's attributes, so a
// write is a DOM mutation like setAttribute and the next layout
// picks it up.
//
// style is a CSSStyleDeclaration in miniature: named properties in
// camelCase (el.style.display, el.style.backgroundColor),
// getPropertyValue / setProperty / removeProperty with kebab-case
// names, cssText, length and item(). classList is a DOMTokenList in
// miniature: add / remove / toggle / contains, length and item().

// cssDecl is one declaration of a style attribute. A segment that
// does not parse as name:value keeps name "" and its raw text in
// value, so serializing restores it byte for byte (data URIs in
// url() contain ';' and must survive a round trip).
type cssDecl struct{ name, value string }

func parseStyle(attr string) []cssDecl {
	var out []cssDecl
	for _, seg := range strings.Split(attr, ";") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		if i := strings.Index(seg, ":"); i > 0 {
			name := strings.ToLower(strings.TrimSpace(seg[:i]))
			value := strings.TrimSpace(seg[i+1:])
			// A declaration whose value is empty or starts with a
			// colon ("color:: invalid") is invalid and drops out of
			// the declaration block, as in browsers' CSSOM parsing
			// (Issue #907). Custom properties keep any value.
			if !strings.HasPrefix(name, "--") &&
				(value == "" || strings.HasPrefix(value, ":")) {
				continue
			}
			out = append(out, cssDecl{name, value})
		} else {
			out = append(out, cssDecl{"", seg})
		}
	}
	return out
}

// serializeStyle renders a declaration block the CSSOM way: each
// declaration as "name: value;" joined with a single space, so a
// block ends with a semicolon (Issue #907).
func serializeStyle(decls []cssDecl) string {
	parts := make([]string, len(decls))
	for i, d := range decls {
		if d.name == "" {
			parts[i] = d.value
		} else {
			parts[i] = d.name + ": " + d.value + ";"
		}
	}
	return strings.Join(parts, " ")
}

// styleValue reads one property (kebab-case) from n's style
// attribute; "" when absent.
func styleValue(n *dom.Node, prop string) string {
	for _, d := range parseStyle(n.Attr["style"]) {
		if d.name == prop {
			return d.value
		}
	}
	return ""
}

// setStyleValue writes one property (kebab-case) in n's style
// attribute, removing it when value is empty.
func setStyleValue(b *docBinding, n *dom.Node, prop, value string) {
	decls := parseStyle(n.Attr["style"])
	out := decls[:0]
	found := false
	for _, d := range decls {
		if d.name == prop {
			found = true
			if value != "" {
				out = append(out, cssDecl{prop, value})
			}
			continue
		}
		out = append(out, d)
	}
	if !found && value != "" {
		out = append(out, cssDecl{prop, value})
	}
	if len(out) == 0 {
		b.deleteAttrMutating(n, "style")
		return
	}
	b.setAttrMutating(n, "style", serializeStyle(out))
}

// camelToKebab maps a CSSOM property name to its CSS name:
// backgroundColor → background-color, cssFloat → float.
func camelToKebab(s string) string {
	if s == "cssFloat" {
		return "float"
	}
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r - 'A' + 'a')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// kebabToCamel is the inverse of camelToKebab.
func kebabToCamel(s string) string {
	if s == "float" {
		return "cssFloat"
	}
	var b strings.Builder
	up := false
	for _, r := range s {
		if r == '-' {
			up = true
			continue
		}
		if up && r >= 'a' && r <= 'z' {
			r = r - 'a' + 'A'
		}
		up = false
		b.WriteRune(r)
	}
	return b.String()
}

// newStyleObject builds el.style for n.
func newStyleObject(vm *jswani.Runtime, b *docBinding, n *dom.Node) jswani.Value {
	target := vm.NewObject()
	target.Set("getPropertyValue", func(name string) string {
		return styleValue(n, camelToKebab(strings.TrimSpace(name)))
	})
	target.Set("setProperty", func(name, value string) {
		setStyleValue(b, n, camelToKebab(strings.TrimSpace(name)), strings.TrimSpace(value))
	})
	target.Set("removeProperty", func(name string) string {
		prop := camelToKebab(strings.TrimSpace(name))
		old := styleValue(n, prop)
		setStyleValue(b, n, prop, "")
		return old
	})
	target.Set("item", func(i int) jswani.Value {
		decls := parseStyle(n.Attr["style"])
		names := make([]string, 0, len(decls))
		for _, d := range decls {
			if d.name != "" {
				names = append(names, d.name)
			}
		}
		if i >= 0 && i < len(names) {
			return vm.ToValue(names[i])
		}
		return vm.ToValue("")
	})
	// CSSStyleDeclaration is iterable over its property names, in the
	// same order item() reports them (Issue #266). The Proxy get trap
	// forwards symbol lookups to the target, so SetSymbol is enough.
	target.SetSymbol(jswani.SymIterator, func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			var out []jswani.Value
			for _, d := range parseStyle(n.Attr["style"]) {
				if d.name != "" {
					out = append(out, vm.ToValue(d.name))
				}
			}
			return out
		})
	})
	if err := target.DefineAccessorProperty("length",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value {
			c := 0
			for _, d := range parseStyle(n.Attr["style"]) {
				if d.name != "" {
					c++
				}
			}
			return vm.ToValue(c)
		}), jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_FALSE); err != nil {
		panic(err)
	}
	if err := target.DefineAccessorProperty("cssText",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value {
			// The getter serializes the parsed declaration block
			// rather than echoing the raw attribute (Issue #907).
			return vm.ToValue(serializeStyle(parseStyle(n.Attr["style"])))
		}),
		vm.ToValue(func(v string) {
			if v = strings.TrimSpace(v); v == "" {
				b.deleteAttrMutating(n, "style")
			} else {
				b.setAttrMutating(n, "style", v)
			}
		}), jswani.FLAG_TRUE, jswani.FLAG_TRUE); err != nil {
		panic(err)
	}

	handler := vm.NewObject()
	members := map[string]bool{
		"getPropertyValue": true, "setProperty": true,
		"removeProperty": true, "item": true,
		"length": true, "cssText": true,
	}
	handler.Set("get", func(call jswani.FunctionCall) jswani.Value {
		t := call.Argument(0).ToObject(vm)
		if sym, ok := resolveSymbolKey(vm, t, call.Argument(1)); ok {
			if sym != nil {
				if v := t.GetSymbol(sym); !v.IsZero() {
					return v
				}
			}
			return jswani.Undefined()
		}
		prop := call.Argument(1).String()
		if members[prop] {
			return t.Get(prop)
		}
		if v := styleValue(n, camelToKebab(prop)); v != "" {
			return vm.ToValue(v)
		}
		if v := t.Get(prop); !v.IsZero() {
			return v
		}
		return vm.ToValue("")
	})
	handler.Set("set", func(call jswani.FunctionCall) jswani.Value {
		if isSymbolKey(call.Argument(1)) {
			return vm.ToValue(false)
		}
		prop := call.Argument(1).String()
		if prop == "cssText" || members[prop] {
			t := call.Argument(0).ToObject(vm)
			t.Set(prop, call.Argument(2))
			return vm.ToValue(true)
		}
		setStyleValue(b, n, camelToKebab(prop), call.Argument(2).String())
		return vm.ToValue(true)
	})
	handler.Set("deleteProperty", func(call jswani.FunctionCall) jswani.Value {
		if isSymbolKey(call.Argument(1)) {
			return vm.ToValue(true)
		}
		setStyleValue(b, n, camelToKebab(call.Argument(1).String()), "")
		return vm.ToValue(true)
	})
	handler.Set("has", func(call jswani.FunctionCall) jswani.Value {
		t := call.Argument(0).ToObject(vm)
		if sym, ok := resolveSymbolKey(vm, t, call.Argument(1)); ok {
			return vm.ToValue(sym != nil && !t.GetSymbol(sym).IsZero())
		}
		prop := call.Argument(1).String()
		return vm.ToValue(members[prop] || styleValue(n, camelToKebab(prop)) != "" || !t.Get(prop).IsZero())
	})
	handler.Set("ownKeys", func(jswani.FunctionCall) jswani.Value {
		var keys []any
		for _, d := range parseStyle(n.Attr["style"]) {
			if d.name != "" {
				keys = append(keys, kebabToCamel(d.name))
			}
		}
		return vm.ToValue(keys)
	})
	handler.Set("getOwnPropertyDescriptor", func(call jswani.FunctionCall) jswani.Value {
		if isSymbolKey(call.Argument(1)) {
			return jswani.Undefined()
		}
		prop := call.Argument(1).String()
		if v := styleValue(n, camelToKebab(prop)); v != "" {
			d := vm.NewObject()
			d.Set("value", v)
			d.Set("writable", true)
			d.Set("enumerable", true)
			d.Set("configurable", true)
			return d.Val()
		}
		return jswani.Undefined()
	})

	ctor, ok := jswani.AssertConstructor(vm.Get("Proxy"))
	if !ok {
		return target.Val()
	}
	proxy, err := ctor(nil, target.Val(), handler.Val())
	if err != nil {
		return target.Val()
	}
	return proxy.Val()
}

// splitASCIIWhitespace splits s on runs of ASCII whitespace
// (TAB, LF, FF, CR, SPACE) — the DOM "split a string on ASCII
// whitespace" algorithm. Unlike strings.Fields it does not treat
// VT or Unicode spaces as separators, so a class token can
// contain those (Issue #866).
func splitASCIIWhitespace(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && isASCIIWhitespace(rune(s[i])) {
			i++
		}
		if i >= len(s) {
			break
		}
		j := i
		for j < len(s) && !isASCIIWhitespace(rune(s[j])) {
			j++
		}
		out = append(out, s[i:j])
		i = j
	}
	return out
}

// classTokensOf parses a class attribute value into an ordered,
// duplicate-free token list.
func classTokensOf(attr string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range splitASCIIWhitespace(attr) {
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// classTokens returns n's class list in order, without duplicates.
func classTokens(n *dom.Node) []string { return classTokensOf(n.Attr["class"]) }

func setClassTokens(b *docBinding, n *dom.Node, toks []string) {
	setTokenListTokens(b, n, "class", toks)
}

// setTokenListTokens writes a DOMTokenList's token set back to the
// attribute attr of n, following the DOMTokenList update steps.
func setTokenListTokens(b *docBinding, n *dom.Node, attr string, toks []string) {
	if len(toks) == 0 {
		// The DOMTokenList update steps: an empty token set sets
		// a present attribute to the empty string rather than
		// removing it; an absent attribute stays absent
		// (Issue #866).
		if _, has := n.Attr[attr]; has {
			b.setAttrMutating(n, attr, "")
		}
		return
	}
	b.setAttrMutating(n, attr, strings.Join(toks, " "))
}

// newTokenListObject builds a DOMTokenList for n backed by the
// attribute attr (el.classList, a.relList, output.htmlFor, ...).
// domErr builds the named DOMException-style error that token
// validation throws. The returned sync function refreshes the list's
// indexed own properties (list[0], ...) from the current tokens; the
// reflecting getter calls it on every access so changes made through
// the attribute are reflected too (Issue #866, Issue #905).
func newTokenListObject(vm *jswani.Runtime, b *docBinding, n *dom.Node, attr string, domErr func(name, msg string) *jswani.Object) (jswani.Value, func()) {
	o := vm.NewObject()
	tokens := func() []string { return classTokensOf(n.Attr[attr]) }
	setTokens := func(toks []string) { setTokenListTokens(b, n, attr, toks) }
	indexed := 0
	syncIndexes := func() {
		toks := tokens()
		for i, tok := range toks {
			o.Set(strconv.Itoa(i), tok)
		}
		for i := len(toks); i < indexed; i++ {
			_ = o.Delete(strconv.Itoa(i))
		}
		indexed = len(toks)
	}
	// validate throws SyntaxError for an empty token and
	// InvalidCharacterError for one containing ASCII whitespace.
	validate := func(tok string) {
		if tok == "" {
			panic(domErr("SyntaxError", "The token provided must not be empty."))
		}
		if strings.ContainsAny(tok, " \t\n\f\r") {
			panic(domErr("InvalidCharacterError", "The token provided ('"+tok+"') contains HTML space characters, which are not valid in tokens."))
		}
	}
	o.Set("add", func(call jswani.FunctionCall) jswani.Value {
		for _, a := range call.Arguments {
			validate(a.String())
		}
		toks := tokens()
		have := map[string]bool{}
		for _, t := range toks {
			have[t] = true
		}
		for _, a := range call.Arguments {
			if name := a.String(); !have[name] {
				have[name] = true
				toks = append(toks, name)
			}
		}
		setTokens(toks)
		syncIndexes()
		return jswani.Undefined()
	})
	o.Set("remove", func(call jswani.FunctionCall) jswani.Value {
		for _, a := range call.Arguments {
			validate(a.String())
		}
		drop := map[string]bool{}
		for _, a := range call.Arguments {
			drop[a.String()] = true
		}
		var toks []string
		for _, t := range tokens() {
			if !drop[t] {
				toks = append(toks, t)
			}
		}
		setTokens(toks)
		syncIndexes()
		return jswani.Undefined()
	})
	o.Set("toggle", func(call jswani.FunctionCall) jswani.Value {
		name := call.Argument(0).String()
		validate(name)
		toks := tokens()
		present := false
		for _, t := range toks {
			if t == name {
				present = true
			}
		}
		want := !present
		if len(call.Arguments) > 1 {
			want = call.Argument(1).ToBoolean()
		}
		// The spec's toggle returns without running the update
		// steps when the token set would not change (present with
		// force true, absent with force false): no attribute
		// write happens, so no mutation record is queued either
		// (Issue #866). add / remove have no such early return
		// and always write.
		if want && !present {
			toks = append(toks, name)
			setTokens(toks)
			syncIndexes()
		}
		if !want && present {
			out := toks[:0]
			for _, t := range toks {
				if t != name {
					out = append(out, t)
				}
			}
			toks = out
			setTokens(toks)
			syncIndexes()
		}
		return vm.ToValue(want)
	})
	o.Set("replace", func(call jswani.FunctionCall) jswani.Value {
		old, repl := call.Argument(0).String(), call.Argument(1).String()
		// replace validates both tokens' emptiness before
		// either's whitespace (Issue #866): (" ", "") is a
		// SyntaxError, not an InvalidCharacterError.
		if old == "" || repl == "" {
			panic(domErr("SyntaxError", "The token provided must not be empty."))
		}
		validate(old)
		validate(repl)
		toks := tokens()
		at := slices.Index(toks, old)
		if at < 0 {
			return vm.ToValue(false)
		}
		toks[at] = repl
		setTokens(classTokensOf(strings.Join(toks, " ")))
		syncIndexes()
		return vm.ToValue(true)
	})
	o.Set("contains", func(call jswani.FunctionCall) jswani.Value {
		// The argument converts like a WebIDL DOMString
		// (null -> "null"), which the Go string conversion
		// does not do, so read it from the call (Issue #866).
		name := call.Argument(0).String()
		for _, t := range tokens() {
			if t == name {
				return vm.ToValue(true)
			}
		}
		return vm.ToValue(false)
	})
	o.Set("item", func(i int) jswani.Value {
		toks := tokens()
		if i >= 0 && i < len(toks) {
			return vm.ToValue(toks[i])
		}
		return jswani.Null()
	})
	_ = o.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("DOMTokenList"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// DOMTokenList is a value iterable (Issue #266). Web IDL requires
	// keys / values / entries / forEach and [Symbol.iterator] to be
	// the very Array.prototype functions (Issue #905); they stay live
	// because length and the indexed own properties are kept in sync.
	arrayProto := mustObject(mustObject(vm.GlobalObject().Get("Array")).Get("prototype"))
	o.Set("keys", arrayProto.Get("keys"))
	valuesFn := arrayProto.Get("values")
	o.Set("values", valuesFn)
	o.Set("entries", arrayProto.Get("entries"))
	o.Set("forEach", arrayProto.Get("forEach"))
	o.SetSymbol(jswani.SymIterator, arrayProto.GetSymbol(jswani.SymIterator))
	o.Set("toString", func() string { return n.Attr[attr] })
	if err := o.DefineAccessorProperty("length",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(len(tokens())) }),
		jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_FALSE); err != nil {
		panic(err)
	}
	// The value setter sets the attribute verbatim, without
	// tokenizing and re-serializing it (Issue #905).
	if err := o.DefineAccessorProperty("value",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(n.Attr[attr]) }),
		vm.ToValue(func(v string) {
			b.setAttrMutating(n, attr, v)
			syncIndexes()
		}),
		jswani.FLAG_TRUE, jswani.FLAG_TRUE); err != nil {
		panic(err)
	}
	syncIndexes()
	return o.Val(), syncIndexes
}
