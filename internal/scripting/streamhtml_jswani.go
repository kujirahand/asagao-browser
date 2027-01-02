//go:build asagao_js

package scripting

import (
	"regexp"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// HTML streaming insertion methods (Issue #972, WPT domparsing
// stream-*): streamHTML / streamAppendHTML / streamPrependHTML on
// elements and shadow roots, streamBeforeHTML / streamAfterHTML /
// streamReplaceWithHTML on child nodes, each with an Unsafe variant.
// Each returns a WritableStream whose chunks are converted to
// DOMString and parsed in the target's context, with the same
// sanitizing and script rules as the setHTML family
// (htmlinsertion_jswani.go).
//
// There is no incremental parser: every write re-parses the whole
// accumulated input (minus a suffix a tokenizer would still hold back,
// such as a partial tag or character reference) and reconciles the
// result with the nodes the stream rendered before. The longest
// compatible prefix is kept in place (text and comment data patched,
// matching elements reconciled recursively), so kept nodes keep their
// identity and their scripts and custom element reactions never run
// twice; the rest is replaced. The insertion point is fixed when the
// stream is created.

// streamMode is the insertion geometry of a stream method.
type streamMode int

const (
	streamSet streamMode = iota
	streamAppend
	streamPrepend
	streamBefore
	streamAfter
	streamReplace
)

// htmlStream is the state of one stream: where it inserts, how it
// parses, the input so far and the nodes it currently owns in the
// tree.
type htmlStream struct {
	h       *htmlInserter
	parent  *dom.Node // nil in discard mode
	ref     *dom.Node // insert before this child of parent (nil: at the end)
	ctx     string
	cfg     *sanitizerConfig
	run     bool
	discard bool

	buf       string
	lastInput string
	parsed    bool // lastInput has been rendered
	rendered  []*dom.Node
	closed    bool
	aborted   bool
}

// streamCharRef matches a trailing character reference that could
// still grow.
var streamCharRef = regexp.MustCompile(`^&(#\d*|#[xX][0-9a-fA-F]*|[a-zA-Z][a-zA-Z0-9]*)?$`)

// streamTagTail matches an unterminated construct from the last '<':
// a partial start or end tag, a bare "<", "</", "<!", "<?", a partial
// doctype or bogus comment.
var streamTagTail = regexp.MustCompile(`(?s)^(</?[a-zA-Z][^>]*|<[/!?]?|<![^>]*|<\?[^>]*)$`)

// streamPendingStart returns where the suffix of buf a tokenizer would
// still be holding back starts (len(buf) when nothing is held back).
// run makes an unclosed script element wait for its end tag, so it is
// inserted (and run) only once it is complete.
func streamPendingStart(buf, ctx string, run bool) int {
	cut := len(buf)
	if ctx == "plaintext" {
		return cut // neither references nor tags are recognized there
	}
	if i := strings.LastIndexByte(buf, '&'); i >= 0 && streamCharRef.MatchString(buf[i:]) {
		cut = i
	}
	pre := buf[:cut]
	// The first comment the input leaves open: comments do not nest,
	// so scan for one whose closer ("-->" or "--!>") never comes.
	for from := 0; ; {
		i := strings.Index(pre[from:], "<!--")
		if i < 0 {
			break
		}
		i += from
		rest := pre[i+4:]
		end := strings.Index(rest, "-->")
		if e := strings.Index(rest, "--!>"); e >= 0 && (end < 0 || e < end) {
			end = e
		}
		if end < 0 {
			cut = i
			break
		}
		from = i + 4 + end + 3
	}
	pre = buf[:cut]
	if i := strings.LastIndexByte(pre, '<'); i >= 0 {
		if tail := pre[i:]; !strings.Contains(tail, ">") && streamTagTail.MatchString(tail) {
			cut = i
		}
	}
	if run {
		pre = buf[:cut]
		if start := streamTagIndex(pre, "script", false); start >= 0 &&
			streamTagIndex(pre[start:], "script", true) < 0 {
			cut = start
		}
	}
	return cut
}

// streamTagIndex returns the last index in s of a start tag (closing
// false) or end tag (closing true) for the given ASCII tag name, or
// -1. The name match is ASCII case-insensitive and must end at a
// tag-name boundary (whitespace, '/', '>' or the end of s), so
// "</scriptx>" does not close a script and "<scriptx>" does not open
// one. Byte offsets stay valid for s itself: no case folding of the
// whole string is involved.
func streamTagIndex(s, name string, closing bool) int {
	last := -1
	for i := 0; i < len(s); i++ {
		if s[i] != '<' {
			continue
		}
		j := i + 1
		if closing {
			if j >= len(s) || s[j] != '/' {
				continue
			}
			j++
		}
		if j+len(name) > len(s) || asciiLower(s[j:j+len(name)]) != name {
			continue
		}
		if b := j + len(name); b < len(s) {
			switch s[b] {
			case '\t', '\n', '\f', '\r', ' ', '/', '>':
			default:
				continue
			}
		}
		last = i
	}
	return last
}


// isSymbol reports whether v is a Symbol, through a JS helper created
// on first use: Value.String does not throw for symbols.
func (h *htmlInserter) isSymbol(v jswani.Value) bool {
	if h.symbolCheck == nil {
		f, err := h.vm.RunString(`(function (v) { return typeof v === "symbol"; })`)
		if err != nil {
			return false
		}
		fn, ok := jswani.AssertFunction(f)
		if !ok {
			return false
		}
		h.symbolCheck = fn
	}
	r, err := h.symbolCheck(jswani.Undefined(), v)
	return err == nil && r.ToBoolean()
}

// chunkString converts a written chunk with DOMString semantics.
func (h *htmlInserter) chunkString(v jswani.Value) string {
	if h.isSymbol(v) {
		panic(h.vm.NewTypeError("Cannot convert a Symbol value to a string"))
	}
	return v.String()
}

// newStream builds the WritableStream around st.
func (h *htmlInserter) newStream(st *htmlStream) jswani.Value {
	vm := h.vm
	sink := vm.NewObject()
	_ = sink.Set("write", func(call jswani.FunctionCall) jswani.Value {
		s := h.chunkString(call.Argument(0))
		if st.discard || st.closed || st.aborted {
			return jswani.Undefined()
		}
		st.buf += s
		st.render(false)
		return jswani.Undefined()
	})
	_ = sink.Set("close", func(jswani.FunctionCall) jswani.Value {
		if !st.discard && !st.aborted {
			st.render(true)
		}
		st.closed = true
		return jswani.Undefined()
	})
	_ = sink.Set("abort", func(jswani.FunctionCall) jswani.Value {
		st.aborted = true
		return jswani.Undefined()
	})
	if h.b.newWritableStream == nil {
		return jswani.Undefined()
	}
	return h.b.newWritableStream(sink)
}

// render parses the input so far (all of it when final) and
// reconciles the stream's region with the result.
func (st *htmlStream) render(final bool) {
	input := st.buf
	if !final {
		input = input[:streamPendingStart(input, st.ctx, st.run)]
	}
	// An unchanged input renders nothing new; close still parses an
	// input that never rendered (an html element context yields a
	// head and a body even for no markup).
	if input == st.lastInput && (st.parsed || !final) {
		return
	}
	st.lastInput, st.parsed = input, true
	frag, _ := st.h.parse(st.ctx, input, st.run, st.cfg)
	nodes := frag.Children
	frag.Children = nil
	markStreamedScripts(nodes)
	ref := st.ref
	if ref != nil && ref.Parent != st.parent {
		ref = nil
	}
	st.rendered = st.h.reconcile(st.parent, st.rendered, nodes, ref)
	b := st.h.b
	if st.parent != nil && b.document != nil && st.parent == b.root && isHTMLHTMLElement(st.parent) {
		resyncDocument(b.document, b.root)
	}
}

// markStreamedScripts gives the scripts of a streamed parse the flags
// the document parser gives its own (Issue #907): unlike a fragment
// parse's, they are not forced async, and one without an async or
// defer attribute blocks the parser.
func markStreamedScripts(nodes []*dom.Node) {
	for _, n := range nodes {
		if isScriptElement(n) {
			n.ScriptNotForceAsync = true
			_, async := n.Attr["async"]
			_, deferred := n.Attr["defer"]
			n.ScriptParserBlocking = !async && !deferred
		}
		markStreamedScripts(n.Children)
	}
}

// reconcile replaces old, the nodes a stream owns among parent's
// children, with nodes: the longest compatible prefix stays (patched
// in place), the rest of old is removed and the rest of nodes is
// inserted before ref. It returns the nodes now owned.
//
// A script element the stream already rendered is an anchor: when a
// re-parse diverges before it (the script itself may have mutated the
// document while running), the segments around it are replaced but
// the script is kept, so it never runs twice.
func (h *htmlInserter) reconcile(parent *dom.Node, old, nodes []*dom.Node, ref *dom.Node) []*dom.Node {
	out := make([]*dom.Node, 0, len(nodes))
	i, j := 0, 0
	for {
		for i < len(old) && j < len(nodes) && old[i].Parent == parent && h.reconcileNode(old[i], nodes[j]) {
			out = append(out, old[i])
			i++
			j++
		}
		if i >= len(old) || j >= len(nodes) {
			break
		}
		ai, aj := h.scriptAnchor(parent, old[i:], nodes[j:])
		if ai < 0 {
			break
		}
		ai += i
		aj += j
		h.replaceSegment(parent, old[i:ai], nodes[j:aj], old[ai])
		out = append(out, nodes[j:aj]...)
		out = append(out, old[ai])
		i, j = ai+1, aj+1
	}
	h.replaceSegment(parent, old[i:], nodes[j:], ref)
	return append(out, nodes[j:]...)
}

// scriptAnchor finds the next pair of script elements, one in old and
// one in nodes, with the same attributes and text: the old one has
// already been inserted (and run, when scripts run), so the new one
// must not replace it. It returns their offsets within the slices,
// or -1.
func (h *htmlInserter) scriptAnchor(parent *dom.Node, old, nodes []*dom.Node) (int, int) {
	for x, o := range old {
		if o.Parent != parent || !isScriptElement(o) {
			continue
		}
		for y, n := range nodes {
			if isScriptElement(n) && sameAttrs(o, n) && textContent(o) == textContent(n) {
				return x, y
			}
		}
	}
	return -1, -1
}

// isScriptElement reports whether n is a script element.
func isScriptElement(n *dom.Node) bool {
	return isElementNode(n) && n.Tag == "script"
}

// replaceSegment removes old (the part of it still under parent) and
// inserts nodes before ref instead.
func (h *htmlInserter) replaceSegment(parent *dom.Node, old, nodes []*dom.Node, ref *dom.Node) {
	if parent == nil {
		return
	}
	for _, x := range old {
		if x.Parent == parent {
			detach(h.b, x)
		}
	}
	if len(nodes) == 0 {
		return
	}
	holder := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
	for _, c := range nodes {
		c.Parent = holder
	}
	holder.Children = append([]*dom.Node(nil), nodes...)
	h.insert(parent, holder, ref)
}

// reconcileNode reports whether the rendered node o can stay for the
// freshly parsed n, patching it to match: text and comment data is
// updated, and an element with the same name and attributes has its
// children reconciled.
func (h *htmlInserter) reconcileNode(o, n *dom.Node) bool {
	b := h.b
	switch {
	case o.IsText() && n.IsText(), o.Tag == commentTag && n.Tag == commentTag:
		if o.Text != n.Text {
			b.setCharacterDataMutating(o, n.Text)
			h.refreshStyle(o.Parent)
		}
		return true
	case isElementNode(o) && isElementNode(n) && o.Tag == n.Tag && o.NS == n.NS && sameAttrs(o, n):
		if (o.ShadowRoot == nil) != (n.ShadowRoot == nil) {
			// A declarative shadow root appeared or vanished: the
			// host cannot stay.
			return false
		}
		kids := n.Children
		n.Children = nil
		h.reconcile(o, append([]*dom.Node(nil), o.Children...), kids, nil)
		if isHTMLTemplate(o) && isHTMLTemplate(n) {
			// A template's children live in its content fragment,
			// outside Children: reconcile those too, or a kept
			// template would never gain later chunks.
			oc, nc := b.ensureContent(o), b.ensureContent(n)
			ck := nc.Children
			nc.Children = nil
			h.reconcile(oc, append([]*dom.Node(nil), oc.Children...), ck, nil)
		}
		if o.ShadowRoot != nil {
			// Same for a kept host's shadow tree.
			sr := o.ShadowRoot
			sk := n.ShadowRoot.Children
			n.ShadowRoot.Children = nil
			h.reconcile(sr, append([]*dom.Node(nil), sr.Children...), sk, nil)
		}
		h.refreshStyle(o)
		return true
	}
	return false
}

// refreshStyle updates the applied sheet of a registered style element
// after its text changed.
func (h *htmlInserter) refreshStyle(n *dom.Node) {
	b := h.b
	if n == nil || n.Tag != "style" || b.document == nil {
		return
	}
	if idx, ok := b.sheetRefOf[n]; ok && idx < len(b.document.Sheets) {
		b.document.Sheets[idx].Text = textContent(n)
	}
}

// sameAttrs reports whether a and b have the same attributes.
func sameAttrs(a, b *dom.Node) bool {
	if len(a.Attr) != len(b.Attr) || len(a.AttrNS) != len(b.AttrNS) {
		return false
	}
	for k, v := range a.Attr {
		if w, ok := b.Attr[k]; !ok || w != v {
			return false
		}
	}
	for k, v := range a.AttrNS {
		if w, ok := b.AttrNS[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// streamTrusted runs the Trusted Types step of a stream method: it
// reports the final configuration when the options resolved to a
// TrustedHTMLParserOptions.
func (h *htmlInserter) streamTrusted(call jswani.FunctionCall, unsafe bool, name, sink string) (*sanitizerConfig, bool, bool) {
	if h.b.ttStream == nil {
		return nil, false, false
	}
	return h.b.ttStream(call, unsafe, name, sink)
}

// streamOptions reads the sanitizer configuration and runScripts of a
// stream method's options argument.
func (h *htmlInserter) streamOptions(call jswani.FunctionCall, unsafe bool, name string) (*sanitizerConfig, bool) {
	var cfg *sanitizerConfig
	if h.b.sanitizerOptions != nil {
		dict := "StreamHTMLOptions"
		if unsafe {
			dict = "StreamHTMLUnsafeOptions"
		}
		cfg = h.b.sanitizerOptions(call.Argument(0), !unsafe, dict, "Failed to execute '"+name+"': ")
	}
	return cfg, unsafe && runScriptsOption(call.Argument(0))
}

// installStreamContainer installs streamHTML / streamAppendHTML /
// streamPrependHTML (and their Unsafe variants) on o, the wrapper of
// an element or a shadow root n.
func (h *htmlInserter) installStreamContainer(o *jswani.Object, n *dom.Node) {
	b := h.b
	iface := "Element"
	if n.Tag == fragmentTag && n.ShadowHost != nil {
		iface = "ShadowRoot"
	}
	for _, unsafe := range []bool{false, true} {
		suffix := ""
		if unsafe {
			suffix = "Unsafe"
		}
		install := func(name string, mode streamMode) {
			o.Set(name, func(call jswani.FunctionCall) jswani.Value {
				cfg, run, resolved := h.streamTrusted(call, unsafe, name, iface+" "+name)
				t := n
				if isHTMLTemplate(n) && isElementNode(n) {
					t = b.ensureContent(n)
				}
				if mode != streamSet && isHTMLHTMLElement(n) {
					h.hierarchyRequest(name)
				}
				if !resolved {
					cfg, run = h.streamOptions(call, unsafe, name)
				}
				st := &htmlStream{h: h, parent: t, ctx: h.contextTag(t), cfg: cfg, run: run}
				if !unsafe && isScriptContext(t) {
					st.discard = true
					st.parent = nil
					return h.newStream(st)
				}
				switch mode {
				case streamSet:
					b.replaceChildrenParsed(t, nil, nil)
					if isHTMLHTMLElement(t) && b.document != nil && t == b.root {
						resyncDocument(b.document, b.root)
					}
				case streamPrepend:
					if len(t.Children) > 0 {
						st.ref = t.Children[0]
					}
				}
				return h.newStream(st)
			})
		}
		install("streamHTML"+suffix, streamSet)
		install("streamAppendHTML"+suffix, streamAppend)
		install("streamPrependHTML"+suffix, streamPrepend)
	}
}

// installStreamChildNode installs streamBeforeHTML / streamAfterHTML /
// streamReplaceWithHTML (and their Unsafe variants) on o, the wrapper
// of a non-doctype child node n.
func (h *htmlInserter) installStreamChildNode(o *jswani.Object, n *dom.Node) {
	b := h.b
	for _, unsafe := range []bool{false, true} {
		suffix := ""
		if unsafe {
			suffix = "Unsafe"
		}
		install := func(name string, mode streamMode) {
			o.Set(name, func(call jswani.FunctionCall) jswani.Value {
				cfg, run, resolved := h.streamTrusted(call, unsafe, name, "Node "+name)
				parent := n.Parent
				if parent == nil {
					// A document-level child cannot get HTML siblings;
					// a parentless node streams into the void.
					if _, isDocChild := b.docKids[n]; isDocChild {
						h.hierarchyRequest(name)
					}
					return h.newStream(&htmlStream{h: h, discard: true})
				}
				if isHTMLHTMLElement(parent) {
					h.hierarchyRequest(name)
				}
				if !resolved {
					cfg, run = h.streamOptions(call, unsafe, name)
				}
				st := &htmlStream{h: h, parent: parent, ctx: h.contextTag(parent), cfg: cfg, run: run}
				if !unsafe && isScriptContext(parent) {
					st.discard = true
					st.parent = nil
					return h.newStream(st)
				}
				var next *dom.Node
				if i := childIndex(parent, n); i >= 0 && i+1 < len(parent.Children) {
					next = parent.Children[i+1]
				}
				switch mode {
				case streamBefore:
					st.ref = n
				case streamAfter:
					st.ref = next
				case streamReplace:
					st.ref = next
					detach(b, n)
				}
				return h.newStream(st)
			})
		}
		install("streamBeforeHTML"+suffix, streamBefore)
		install("streamAfterHTML"+suffix, streamAfter)
		install("streamReplaceWithHTML"+suffix, streamReplace)
	}
}
