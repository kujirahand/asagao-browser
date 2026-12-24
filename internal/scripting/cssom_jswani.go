//go:build asagao_js

package scripting

import (
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// This file implements the slice of CSSOM that CSS-in-JS libraries
// reach for first (Issue #490): document.styleSheets, the sheet
// property of <style> and <link> elements, and a CSSStyleSheet with
// cssRules / insertRule / deleteRule. Yahoo! News' article bundle
// (styled-components) looks its generated <style> element up in
// document.styleSheets when element.sheet is missing, and read
// ".length" of the undefined value, which killed React hydration and
// left the article body unrendered.
//
// Sheets are backed by text, like the rest of asagao's style
// handling: a <style> element's rules are the top-level rules of its
// text content, a parsed document sheet's rules are the rules of its
// SheetRef text, and insertRule / deleteRule rewrite that text, so
// the next layout sees the change through doc.Sheets. Rules keep
// their raw source text, so cssText round-trips byte for byte
// (comments and unknown at-rules included).

// splitCSSRules splits stylesheet text into its top-level rules,
// each trimmed, keeping the raw text of every rule. Braces inside
// strings and comments do not count toward the nesting depth, a
// statement without a block (@import, @charset) ends at its
// semicolon, and trailing text that never opens a block is kept as
// a final rule so nothing is silently dropped.
func splitCSSRules(text string) []string {
	var rules []string
	depth := 0
	start := -1 // start of the current rule, -1 between rules
	i := 0
	for i < len(text) {
		c := text[i]
		if start < 0 {
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
				i++
				continue
			}
			start = i
		}
		switch c {
		case '/':
			if i+1 < len(text) && text[i+1] == '*' {
				if end := strings.Index(text[i+2:], "*/"); end >= 0 {
					i += 2 + end + 2
				} else {
					i = len(text)
				}
				continue
			}
			i++
		case '"', '\'':
			i++
			for i < len(text) {
				if text[i] == '\\' {
					i += 2
					continue
				}
				if text[i] == c {
					i++
					break
				}
				i++
			}
		case '{':
			depth++
			i++
		case '}':
			depth--
			i++
			if depth <= 0 {
				depth = 0
				rules = append(rules, strings.TrimSpace(text[start:i]))
				start = -1
			}
		case ';':
			i++
			if depth == 0 {
				rules = append(rules, strings.TrimSpace(text[start:i]))
				start = -1
			}
		default:
			i++
		}
	}
	if start >= 0 {
		if rest := strings.TrimSpace(text[start:]); rest != "" {
			rules = append(rules, rest)
		}
	}
	return rules
}

// cssSheet is the backing state of one CSSStyleSheet object. A sheet
// is backed either by an in-tree element (node: a <style> or <link>
// created by the parser or by a script) or by a parsed document
// sheet (refIdx into doc.Sheets; parsed <style> elements are not
// part of the node tree, so they have no node).
type cssSheet struct {
	vm       *jswani.Runtime
	b        *docBinding
	doc      *dom.Document
	node     *dom.Node
	refIdx   int // -1 when node-backed
	disabled bool
	extra    []string // rules held in memory (link sheets, constructed sheets)
	media    string   // mediaText of a detached (constructed) sheet
	syncIdx  int      // doc.Sheets entry mirroring a node-backed <style>, -1 until first write
	obj      *jswani.Object
}

func (sh *cssSheet) rules() []string {
	if sh.node != nil {
		if sh.node.Tag == "style" {
			return splitCSSRules(textContent(sh.node))
		}
		return sh.extra
	}
	if sh.refIdx >= 0 && sh.refIdx < len(sh.doc.Sheets) {
		ref := sh.doc.Sheets[sh.refIdx]
		if ref.Href == "" {
			return splitCSSRules(ref.Text)
		}
	}
	return sh.extra
}

func (sh *cssSheet) setRules(rules []string) {
	text := strings.Join(rules, "\n")
	switch {
	case sh.node != nil && sh.node.Tag == "style":
		sh.b.setTextContentMutating(sh.node, text)
		// Layout reads doc.Sheets, whose entry for a script-made
		// <style> is a snapshot taken when the element was
		// inserted; keep that entry (or a dedicated mirror entry
		// for a sheet whose element was never inserted) current
		// so inserted rules actually take effect.
		if sh.refIdx >= 0 && sh.refIdx < len(sh.doc.Sheets) {
			sh.doc.Sheets[sh.refIdx].Text = text
		} else if sh.syncIdx >= 0 {
			sh.doc.Sheets[sh.syncIdx].Text = text
		} else if sh.b.root != nil && connectedTo(sh.node, sh.b.root) {
			// A connected <style> with no registered entry (it
			// was in the parsed tree, whose styles the parser
			// recorded without nodes) gets a mirror entry. A
			// detached element must NOT register: its rules
			// apply only once it is inserted, and the insertion
			// hook then snapshots its text (Sol review,
			// Issue #490).
			sh.doc.Sheets = append(sh.doc.Sheets, dom.SheetRef{Text: text})
			sh.syncIdx = len(sh.doc.Sheets) - 1
		}
	case sh.node != nil:
		sh.extra = rules
	case sh.refIdx >= 0 && sh.refIdx < len(sh.doc.Sheets) && sh.doc.Sheets[sh.refIdx].Href == "":
		sh.doc.Sheets[sh.refIdx].Text = text
	default:
		sh.extra = rules
	}
}

func (sh *cssSheet) href() jswani.Value {
	if sh.node != nil {
		if sh.node.Tag == "link" {
			return sh.vm.ToValue(sh.node.Attr["href"])
		}
		return jswani.Null()
	}
	if sh.refIdx >= 0 && sh.refIdx < len(sh.doc.Sheets) && sh.doc.Sheets[sh.refIdx].Href != "" {
		return sh.vm.ToValue(sh.doc.Sheets[sh.refIdx].Href)
	}
	return jswani.Null()
}

func (sh *cssSheet) mediaText() string {
	if sh.node != nil {
		return sh.node.Attr["media"]
	}
	if sh.refIdx >= 0 && sh.refIdx < len(sh.doc.Sheets) {
		return sh.doc.Sheets[sh.refIdx].Media
	}
	return sh.media
}

// ownerNode resolves the element a sheet belongs to. Node-backed
// sheets answer their element directly; a parsed <link> sheet finds
// its element by order among the tree's stylesheet links (the parser
// records sheets and links in the same document order). A parsed
// <style> sheet has no element in the tree and answers null.
func (sh *cssSheet) ownerNode() jswani.Value {
	if sh.node != nil {
		return sh.b.wrap(sh.node)
	}
	if n := sh.b.linkNodeForRef(sh.doc, sh.refIdx); n != nil {
		return sh.b.wrap(n)
	}
	return jswani.Null()
}

// isStylesheetLinkAttrs mirrors dom.isStylesheetLink for an
// attribute map (the dom version is unexported).
func isStylesheetLinkAttrs(attr map[string]string) bool {
	if strings.TrimSpace(attr["href"]) == "" {
		return false
	}
	var sheet, alt bool
	for _, tok := range strings.Fields(strings.ToLower(attr["rel"])) {
		switch tok {
		case "stylesheet":
			sheet = true
		case "alternate":
			alt = true
		}
	}
	return sheet && !alt
}

// newMediaList builds a MediaList for a media attribute value.
func (sh *cssSheet) newMediaList() jswani.Value {
	text := sh.mediaText()
	var parts []string
	for _, p := range strings.Split(text, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	vals := make([]interface{}, len(parts))
	for i, p := range parts {
		vals[i] = p
	}
	arr := sh.vm.NewArray(vals...)
	_ = arr.Set("mediaText", text)
	_ = arr.Set("item", func(i int) jswani.Value {
		if i >= 0 && i < len(parts) {
			return sh.vm.ToValue(parts[i])
		}
		return jswani.Null()
	})
	return arr.Val()
}

// newRuleObject builds one CSSRule for a raw rule text.
func (sh *cssSheet) newRuleObject(text string) jswani.Value {
	vm := sh.vm
	o := vm.NewObject()
	_ = o.Set("cssText", text)
	typ := 1 // CSSRule.STYLE_RULE
	selector, decls := "", ""
	if strings.HasPrefix(text, "@") {
		switch {
		case strings.HasPrefix(text, "@media"), strings.HasPrefix(text, "@supports"):
			typ = 4 // MEDIA_RULE (supports reports as media; close enough for readers)
		case strings.HasPrefix(text, "@import"):
			typ = 3 // IMPORT_RULE
		case strings.HasPrefix(text, "@font-face"):
			typ = 5 // FONT_FACE_RULE
		case strings.HasPrefix(text, "@keyframes"), strings.HasPrefix(text, "@-webkit-keyframes"):
			typ = 7 // KEYFRAMES_RULE
		default:
			typ = 0
		}
	} else if i := strings.Index(text, "{"); i >= 0 {
		selector = strings.TrimSpace(text[:i])
		decls = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text[i+1:]), "}"))
		_ = o.Set("selectorText", selector)
	}
	_ = o.Set("type", typ)
	_ = o.Set("parentStyleSheet", sh.obj)
	// rule.style is a read view over the declarations: libraries
	// mostly read cssText / getPropertyValue from it.
	st := vm.NewObject()
	parsed := parseStyle(decls)
	_ = st.Set("cssText", decls)
	_ = st.Set("length", len(parsed))
	_ = st.Set("getPropertyValue", func(name string) string {
		prop := camelToKebab(strings.TrimSpace(name))
		for _, d := range parsed {
			if d.name == prop {
				return d.value
			}
		}
		return ""
	})
	_ = st.Set("item", func(i int) jswani.Value {
		if i >= 0 && i < len(parsed) {
			return vm.ToValue(parsed[i].name)
		}
		return vm.ToValue("")
	})
	_ = o.Set("style", st)
	return o.Val()
}

// newRulesList builds a CSSRuleList snapshot for the sheet's
// current rules.
func (sh *cssSheet) newRulesList() jswani.Value {
	rules := sh.rules()
	vals := make([]interface{}, len(rules))
	for i, r := range rules {
		vals[i] = sh.newRuleObject(r)
	}
	arr := sh.vm.NewArray(vals...)
	_ = arr.Set("item", func(i int) jswani.Value {
		if i >= 0 && i < len(rules) {
			return sh.newRuleObject(rules[i])
		}
		return jswani.Null()
	})
	return arr.Val()
}

type cssomIndexError struct{ msg string }

func (e *cssomIndexError) Error() string { return e.msg }

// buildSheetObject creates the CSSStyleSheet JS object for sh.
func buildSheetObject(sh *cssSheet) *jswani.Object {
	vm := sh.vm
	o := vm.NewObject()
	sh.obj = o
	if sh.b != nil {
		if sh.b.cssSheetProto != nil {
			o.SetPrototype(sh.b.cssSheetProto)
		}
		if sh.b.sheetStates == nil {
			sh.b.sheetStates = map[*jswani.Object]*cssSheet{}
		}
		sh.b.sheetStates[o] = sh
	}
	_ = o.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("CSSStyleSheet"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.DefineAccessorProperty("ownerNode",
		vm.ToValue(func() jswani.Value { return sh.ownerNode() }), jswani.Value{},
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.DefineAccessorProperty("href",
		vm.ToValue(func() jswani.Value { return sh.href() }), jswani.Value{},
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.Set("type", "text/css")
	// Only @import sheets have an owner rule; every other sheet answers null.
	_ = o.DefineDataProperty("ownerRule", jswani.Null(), jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.DefineAccessorProperty("disabled",
		vm.ToValue(func() bool { return sh.disabled }),
		vm.ToValue(func(v bool) { sh.disabled = v }),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.DefineAccessorProperty("media",
		vm.ToValue(func() jswani.Value { return sh.newMediaList() }), jswani.Value{},
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.DefineAccessorProperty("cssRules",
		vm.ToValue(func() jswani.Value { return sh.newRulesList() }), jswani.Value{},
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// rules is the legacy alias of cssRules.
	_ = o.DefineAccessorProperty("rules",
		vm.ToValue(func() jswani.Value { return sh.newRulesList() }), jswani.Value{},
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = o.Set("insertRule", func(call jswani.FunctionCall) jswani.Value {
		text := call.Argument(0).String()
		parsed := splitCSSRules(text)
		if len(parsed) != 1 || (!strings.Contains(parsed[0], "{") && !strings.HasSuffix(parsed[0], ";")) {
			panic(vm.NewGoError(&cssomIndexError{"SyntaxError: insertRule requires a single rule"}))
		}
		rules := sh.rules()
		index := 0
		if len(call.Arguments) > 1 {
			index = int(call.Argument(1).ToInteger())
		}
		if index < 0 || index > len(rules) {
			panic(vm.NewGoError(&cssomIndexError{"IndexSizeError: insertRule index out of range"}))
		}
		rules = append(rules, "")
		copy(rules[index+1:], rules[index:])
		rules[index] = parsed[0]
		sh.setRules(rules)
		return vm.ToValue(index)
	})
	_ = o.Set("deleteRule", func(call jswani.FunctionCall) jswani.Value {
		rules := sh.rules()
		index := int(call.Argument(0).ToInteger())
		if index < 0 || index >= len(rules) {
			panic(vm.NewGoError(&cssomIndexError{"IndexSizeError: deleteRule index out of range"}))
		}
		sh.setRules(append(rules[:index:index], rules[index+1:]...))
		return jswani.Undefined()
	})
	// addRule / removeRule are the legacy IE aliases some libraries
	// still feature-test for.
	_ = o.Set("addRule", func(call jswani.FunctionCall) jswani.Value {
		rule := call.Argument(0).String() + " { " + call.Argument(1).String() + " }"
		rules := sh.rules()
		index := len(rules)
		if len(call.Arguments) > 2 && !jswani.IsUndefined(call.Argument(2)) {
			index = int(call.Argument(2).ToInteger())
		}
		if index < 0 || index > len(rules) {
			panic(vm.NewGoError(&cssomIndexError{"IndexSizeError: addRule index out of range"}))
		}
		rules = append(rules, "")
		copy(rules[index+1:], rules[index:])
		rules[index] = rule
		sh.setRules(rules)
		return vm.ToValue(index)
	})
	_ = o.Set("removeRule", func(call jswani.FunctionCall) jswani.Value {
		rules := sh.rules()
		index := int(call.Argument(0).ToInteger())
		if index < 0 || index >= len(rules) {
			panic(vm.NewGoError(&cssomIndexError{"IndexSizeError: removeRule index out of range"}))
		}
		sh.setRules(append(rules[:index:index], rules[index+1:]...))
		return jswani.Undefined()
	})
	return o
}

// installCSSStyleSheet registers the global CSSStyleSheet constructor
// (Issue #570). Constructed sheets are detached cssSheets whose rules
// live in memory; replaceSync / replace swap them wholesale.
// document.adoptedStyleSheets is only stored, not applied to layout.
func (s *jswaniSession) installCSSStyleSheet() {
	vm := s.vm
	resolved, _ := jswani.AssertFunction(ceRun(vm, `(function(v) { return Promise.resolve(v); })`))
	create := func(call jswani.FunctionCall) jswani.Value {
		sh := &cssSheet{vm: vm, b: s.b, doc: s.doc, refIdx: -1, syncIdx: -1}
		if opts, ok := call.Argument(0).AsObject(); ok {
			if m := opts.Get("media"); !m.IsZero() && !jswani.IsUndefined(m) {
				sh.media = m.String()
			}
			if d := opts.Get("disabled"); !d.IsZero() && !jswani.IsUndefined(d) {
				sh.disabled = d.ToBoolean()
			}
		}
		return buildSheetObject(sh).Val()
	}
	ctor, _ := jswani.AssertFunction(ceRun(vm, `(function(create) {
		function CSSStyleSheet(options) {
			if (!new.target) throw new TypeError("Failed to construct 'CSSStyleSheet': Please use the 'new' operator");
			var sheet = create(options);
			Object.setPrototypeOf(sheet, new.target.prototype);
			return sheet;
		}
		Object.defineProperty(CSSStyleSheet.prototype, Symbol.toStringTag,
			{ value: "CSSStyleSheet", configurable: true });
		return CSSStyleSheet;
	})`))
	c, err := ctor(jswani.Undefined(), vm.ToValue(create))
	if err != nil {
		panic(err)
	}
	_ = vm.GlobalObject().DefineDataProperty("CSSStyleSheet", c, jswani.FLAG_TRUE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// The prototype is shared by every sheet object (parsed sheets
	// included, via buildSheetObject), so replace / replaceSync live
	// here and find their sheet through the binding's brand map.
	if proto, ok := mustObject(c).Get("prototype").AsObject(); ok {
		s.b.cssSheetProto = proto
		stateOf := func(call jswani.FunctionCall) *cssSheet {
			if o, ok := call.This.AsObject(); ok {
				if sh := s.b.sheetStates[o]; sh != nil {
					return sh
				}
			}
			panic(vm.NewTypeError("Failed to execute on 'CSSStyleSheet': illegal invocation"))
		}
		_ = proto.Set("replaceSync", func(call jswani.FunctionCall) jswani.Value {
			stateOf(call).setRules(splitCSSRules(call.Argument(0).String()))
			return jswani.Undefined()
		})
		_ = proto.Set("replace", func(call jswani.FunctionCall) jswani.Value {
			sh := stateOf(call)
			sh.setRules(splitCSSRules(call.Argument(0).String()))
			p, _ := resolved(jswani.Undefined(), sh.obj.Val())
			return p
		})
	}
}

// linkNodeForRef returns the tree element of the parsed <link>
// sheet doc.Sheets[idx], matched by order among stylesheet links,
// or nil when the tree has no such link.
func (b *docBinding) linkNodeForRef(doc *dom.Document, idx int) *dom.Node {
	if b.root == nil || idx < 0 || idx >= len(doc.Sheets) || doc.Sheets[idx].Href == "" {
		return nil
	}
	for n, ref := range b.linkRefOf {
		if ref == idx {
			return n
		}
	}
	ordinal := 0
	for i := 0; i < idx; i++ {
		if doc.Sheets[i].Href != "" {
			ordinal++
		}
	}
	seen := 0
	var found *dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if found != nil {
			return
		}
		if n.Tag == "link" && isStylesheetLinkAttrs(n.Attr) {
			if seen == ordinal {
				found = n
				return
			}
			seen++
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(b.root)
	return found
}

// refIdxForLinkNode is linkNodeForRef's inverse: the doc.Sheets
// index of the parsed sheet for a tree <link>, or -1.
func (b *docBinding) refIdxForLinkNode(doc *dom.Document, node *dom.Node) int {
	if b.root == nil {
		return -1
	}
	if idx, ok := b.linkRefOf[node]; ok {
		return idx
	}
	ordinal, seen := -1, 0
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if ordinal >= 0 {
			return
		}
		if n.Tag == "link" && isStylesheetLinkAttrs(n.Attr) {
			if n == node {
				ordinal = seen
				return
			}
			seen++
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(b.root)
	if ordinal < 0 {
		return -1
	}
	count := 0
	for i := range doc.Sheets {
		if doc.Sheets[i].Href != "" {
			if count == ordinal {
				if b.linkRefOf == nil {
					b.linkRefOf = map[*dom.Node]int{}
				}
				b.linkRefOf[node] = i
				return i
			}
			count++
		}
	}
	return -1
}

// sheetForNode returns the (cached) CSSStyleSheet of an in-tree
// <style> or <link> element. A <style> element whose insertion
// registered a doc.Sheets entry (sheetRefOf) shares that entry, so
// document.styleSheets and element.sheet are the same object.
func (b *docBinding) sheetForNode(vm *jswani.Runtime, doc *dom.Document, n *dom.Node) jswani.Value {
	if b.nodeSheets == nil {
		b.nodeSheets = map[*dom.Node]*jswani.Object{}
	}
	if o, ok := b.nodeSheets[n]; ok {
		return o.Val()
	}
	refIdx := -1
	if idx, ok := b.sheetRefOf[n]; ok {
		refIdx = idx
	} else if n.Tag == "link" {
		refIdx = b.refIdxForLinkNode(doc, n)
	}
	sh := &cssSheet{vm: vm, b: b, doc: doc, node: n, refIdx: refIdx, syncIdx: -1}
	o := buildSheetObject(sh)
	b.nodeSheets[n] = o
	if refIdx >= 0 {
		if b.refSheets == nil {
			b.refSheets = map[int]*jswani.Object{}
		}
		b.refSheets[refIdx] = o
	}
	return o.Val()
}

// sheetForRef returns the (cached) CSSStyleSheet of doc.Sheets[idx].
func (b *docBinding) sheetForRef(vm *jswani.Runtime, doc *dom.Document, idx int) jswani.Value {
	if b.refSheets == nil {
		b.refSheets = map[int]*jswani.Object{}
	}
	if o, ok := b.refSheets[idx]; ok {
		return o.Val()
	}
	// A sheet a script inserted through an element shares the
	// element's sheet object.
	for n, ref := range b.sheetRefOf {
		if ref == idx {
			return b.sheetForNode(vm, doc, n)
		}
	}
	// A parsed <link> sheet shares its element's sheet object.
	if n := b.linkNodeForRef(doc, idx); n != nil {
		return b.sheetForNode(vm, doc, n)
	}
	sh := &cssSheet{vm: vm, b: b, doc: doc, refIdx: idx, syncIdx: -1}
	o := buildSheetObject(sh)
	b.refSheets[idx] = o
	return o.Val()
}

// detachedSheetForRef is sheetForRef for a detached document
// (Issue #907): the (cached) CSSStyleSheet of ddoc.Sheets[idx], kept
// in a per-document cache because refSheets is keyed by index into
// the main document's doc.Sheets. The sheet reads and writes ddoc's
// own entry, so edits through it never touch the main document.
func (b *docBinding) detachedSheetForRef(vm *jswani.Runtime, ddoc *dom.Document, idx int) jswani.Value {
	if b.docRefSheets == nil {
		b.docRefSheets = map[*dom.Document]map[int]*jswani.Object{}
	}
	cache := b.docRefSheets[ddoc]
	if cache == nil {
		cache = map[int]*jswani.Object{}
		b.docRefSheets[ddoc] = cache
	}
	if o, ok := cache[idx]; ok {
		return o.Val()
	}
	sh := &cssSheet{vm: vm, b: b, doc: ddoc, refIdx: idx, syncIdx: -1}
	o := buildSheetObject(sh)
	cache[idx] = o
	return o.Val()
}

// detachedStyleSheetsList builds document.styleSheets for a
// detached document (Issue #907): the <style> sheets the parser
// recorded in the document's own ddoc.Sheets (parsed <style>
// elements never stay in the tree), then the sheets of <style>
// elements a script put into its tree. Stylesheet links are left
// out: without a browsing context they are never fetched. The
// tree sheets are node-backed, so each is the same object as its
// element's sheet; a detached element never registers a
// doc.Sheets entry, so edits through it stay off the main document.
func (b *docBinding) detachedStyleSheetsList(vm *jswani.Runtime, ddoc *dom.Document, styles []*dom.Node) jswani.Value {
	vals := make([]interface{}, 0, len(ddoc.Sheets)+len(styles))
	for i, ref := range ddoc.Sheets {
		if ref.Href != "" || (ref.InNoscript && ddoc.ScriptingEnabled) {
			continue
		}
		vals = append(vals, b.detachedSheetForRef(vm, ddoc, i))
	}
	for _, n := range styles {
		vals = append(vals, b.sheetForNode(vm, b.document, n))
	}
	arr := vm.NewArray(vals...)
	_ = arr.Set("item", func(i int) jswani.Value {
		if i >= 0 && i < len(vals) {
			return vals[i].(jswani.Value)
		}
		return jswani.Null()
	})
	return arr.Val()
}

// styleSheetsList builds document.styleSheets: the parsed sheets in
// document order (skipping <noscript> sheets, which a script-enabled
// browser does not apply), plus sheets for stylesheet <link>
// elements a script added, which the parser never recorded. Like
// the other collections here, the result is a snapshot array with
// an item() method.
func (b *docBinding) styleSheetsList(vm *jswani.Runtime, doc *dom.Document, root *dom.Node) jswani.Value {
	var vals []interface{}
	linkRefs := 0
	for i := range doc.Sheets {
		if doc.Sheets[i].InNoscript {
			continue
		}
		if doc.Sheets[i].Href != "" {
			linkRefs++
		}
		vals = append(vals, b.sheetForRef(vm, doc, i))
	}
	if root != nil {
		var links []*dom.Node
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			if n.Tag == "link" && isStylesheetLinkAttrs(n.Attr) {
				links = append(links, n)
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(root)
		// The parser recorded the first linkRefs stylesheet links;
		// any beyond that were added by scripts.
		for _, n := range links[min(linkRefs, len(links)):] {
			vals = append(vals, b.sheetForNode(vm, doc, n))
		}
	}
	arr := vm.NewArray(vals...)
	_ = arr.Set("item", func(i int) jswani.Value {
		if i >= 0 && i < len(vals) {
			return vals[i].(jswani.Value)
		}
		return jswani.Null()
	})
	return arr.Val()
}
