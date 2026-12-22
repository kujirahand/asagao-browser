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
			out = append(out, cssDecl{
				strings.ToLower(strings.TrimSpace(seg[:i])),
				strings.TrimSpace(seg[i+1:]),
			})
		} else {
			out = append(out, cssDecl{"", seg})
		}
	}
	return out
}

func serializeStyle(decls []cssDecl) string {
	parts := make([]string, len(decls))
	for i, d := range decls {
		if d.name == "" {
			parts[i] = d.value
		} else {
			parts[i] = d.name + ": " + d.value
		}
	}
	return strings.Join(parts, "; ")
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
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(n.Attr["style"]) }),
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
	if len(toks) == 0 {
		// The DOMTokenList update steps: an empty token set sets
		// a present class attribute to the empty string rather
		// than removing it; an absent attribute stays absent
		// (Issue #866).
		if _, has := n.Attr["class"]; has {
			b.setAttrMutating(n, "class", "")
		}
		return
	}
	b.setAttrMutating(n, "class", strings.Join(toks, " "))
}

// newClassListObject builds el.classList for n. domErr builds the named
// DOMException-style error that token validation throws. The
// returned sync function refreshes the list's indexed own
// properties (classList[0], ...) from the current tokens; the
// classList getter calls it on every access so changes made
// through the class attribute are reflected too (Issue #866).
func newClassListObject(vm *jswani.Runtime, b *docBinding, n *dom.Node, domErr func(name, msg string) *jswani.Object) (jswani.Value, func()) {
	o := vm.NewObject()
	indexed := 0
	syncIndexes := func() {
		toks := classTokens(n)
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
		toks := classTokens(n)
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
		setClassTokens(b, n, toks)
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
		for _, t := range classTokens(n) {
			if !drop[t] {
				toks = append(toks, t)
			}
		}
		setClassTokens(b, n, toks)
		syncIndexes()
		return jswani.Undefined()
	})
	o.Set("toggle", func(call jswani.FunctionCall) jswani.Value {
		name := call.Argument(0).String()
		validate(name)
		toks := classTokens(n)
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
			setClassTokens(b, n, toks)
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
			setClassTokens(b, n, toks)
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
		toks := classTokens(n)
		at := slices.Index(toks, old)
		if at < 0 {
			return vm.ToValue(false)
		}
		toks[at] = repl
		setClassTokens(b, n, classTokensOf(strings.Join(toks, " ")))
		syncIndexes()
		return vm.ToValue(true)
	})
	o.Set("contains", func(call jswani.FunctionCall) jswani.Value {
		// The argument converts like a WebIDL DOMString
		// (null -> "null"), which the Go string conversion
		// does not do, so read it from the call (Issue #866).
		name := call.Argument(0).String()
		for _, t := range classTokens(n) {
			if t == name {
				return vm.ToValue(true)
			}
		}
		return vm.ToValue(false)
	})
	o.Set("item", func(i int) jswani.Value {
		toks := classTokens(n)
		if i >= 0 && i < len(toks) {
			return vm.ToValue(toks[i])
		}
		return jswani.Null()
	})
	// DOMTokenList is iterable and has the usual collection views
	// (Issue #266): keys are indices, values are the tokens, entries
	// are [index, token] pairs, and [Symbol.iterator] is values.
	keys := func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			toks := classTokens(n)
			out := make([]jswani.Value, len(toks))
			for i := range toks {
				out[i] = vm.ToValue(i)
			}
			return out
		})
	}
	values := func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			toks := classTokens(n)
			out := make([]jswani.Value, len(toks))
			for i, tok := range toks {
				out[i] = vm.ToValue(tok)
			}
			return out
		})
	}
	entries := func() *jswani.Object {
		return newLiveIterator(vm, func() []jswani.Value {
			toks := classTokens(n)
			out := make([]jswani.Value, len(toks))
			for i, tok := range toks {
				out[i] = vm.NewArray(i, tok).Val()
			}
			return out
		})
	}
	o.Set("keys", keys)
	// [Symbol.iterator] must be the same function object as values
	// (Web IDL iterable), so convert once and share it.
	valuesFn := vm.ToValue(values)
	o.Set("values", valuesFn)
	o.Set("entries", entries)
	o.SetSymbol(jswani.SymIterator, valuesFn)
	o.Set("forEach", func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("classList.forEach: callback is not a function"))
		}
		thisArg := call.Argument(1)
		for i, tok := range classTokens(n) {
			if _, err := fn(thisArg, vm.ToValue(tok), vm.ToValue(i), o.Val()); err != nil {
				panic(err)
			}
		}
		return jswani.Undefined()
	})
	o.Set("toString", func() string { return n.Attr["class"] })
	if err := o.DefineAccessorProperty("length",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(len(classTokens(n))) }),
		jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_FALSE); err != nil {
		panic(err)
	}
	if err := o.DefineAccessorProperty("value",
		vm.ToValue(func(jswani.FunctionCall) jswani.Value { return vm.ToValue(n.Attr["class"]) }),
		vm.ToValue(func(v string) {
			setClassTokens(b, n, classTokensOf(v))
			syncIndexes()
		}),
		jswani.FLAG_TRUE, jswani.FLAG_TRUE); err != nil {
		panic(err)
	}
	syncIndexes()
	return o.Val(), syncIndexes
}
