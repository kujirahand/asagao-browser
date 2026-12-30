//go:build asagao_js

package scripting

import (
	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
)

// HTML insertion methods (Issue #907, WPT domparsing): setHTML /
// appendHTML / prependHTML on elements (and shadow roots), and
// beforeHTML / afterHTML / replaceWithHTML on child nodes, each with an
// Unsafe variant. The safe variants sanitize the parsed fragment with
// options.sanitizer, or the "default" preset without one, and remove
// unsafe content whatever the configuration allows; the Unsafe
// variants sanitize only when given a sanitizer, with permissive
// defaults (Issue #953, sanitize_jswani.go). The safe variants also do
// nothing when the parsing context is a script element, and mark every
// parsed script already started so it never runs (their sanitizing
// removes scripts anyway; the marking stays as a second line). The
// Unsafe variants leave the scripts runnable only when
// options.runScripts is true.
//
// The parsed nodes enter the tree through insertChild (the appendChild
// path), carried by a temporary DocumentFragment so the insertion is a
// single childList record: that path registers inserted styles and
// runs connected scripts through docBinding.scriptHook, which skips
// scripts marked ScriptStarted. setHTML replaces the children through
// the innerHTML setter's path (replaceChildrenParsed), which runs
// connected scripts the same way.

// htmlInserter carries what the insertion methods need from
// installDocument: insert is its insertChild closure. symbolCheck is
// the streaming methods' lazily created Symbol test
// (streamhtml_jswani.go).
type htmlInserter struct {
	vm          *jswani.Runtime
	b           *docBinding
	insert      func(parent, c, before *dom.Node)
	symbolCheck jswani.Callable
}

// isHTMLHTMLElement reports whether n is an html element in the HTML
// namespace.
func isHTMLHTMLElement(n *dom.Node) bool {
	return n != nil && isElementNode(n) && n.Tag == "html" && (n.NS == nsXHTML || n.NS == "")
}

// hierarchyRequest throws the HierarchyRequestError DOMException.
func (h *htmlInserter) hierarchyRequest(method string) {
	panic(h.b.domExc("HierarchyRequestError", "Failed to execute '"+method+"': The operation would yield an incorrect node tree."))
}

// markupArg returns the required first argument stringified.
func (h *htmlInserter) markupArg(call jswani.FunctionCall, method string) string {
	if len(call.Arguments) < 1 {
		panic(h.vm.NewTypeError("Failed to execute '" + method + "': 1 argument required, but only 0 present."))
	}
	return call.Argument(0).String()
}

// runScripts reports whether an Unsafe variant's options ask for the
// parsed scripts to run. Read only after the hierarchy checks.
func runScriptsOption(opts jswani.Value) bool {
	o, ok := opts.AsObject()
	if !ok {
		return false
	}
	v := o.Get("runScripts")
	return !v.IsZero() && v.ToBoolean()
}

// contextTag is the fragment parsing context for inserting into
// target: an element parses as itself, a template's contents as a
// template, a shadow root as its host, any other fragment as body.
func (h *htmlInserter) contextTag(target *dom.Node) string {
	if isElementNode(target) {
		return target.Tag
	}
	if target.ShadowHost != nil && isElementNode(target.ShadowHost) {
		return target.ShadowHost.Tag
	}
	for _, f := range h.b.contents {
		if f == target {
			return "template"
		}
	}
	return "body"
}

// sanitizer returns the configuration a variant sanitizes its fragment
// with (nil for none), from the options argument of call. Read after
// the hierarchy checks and before runScripts, in the spec's order (the
// fragment parsing algorithm steps).
func (h *htmlInserter) sanitizer(call jswani.FunctionCall, unsafe bool, method string) *sanitizerConfig {
	if h.b.sanitizerOptions == nil {
		return nil
	}
	dict := "SetHTMLOptions"
	if unsafe {
		dict = "SetHTMLUnsafeOptions"
	}
	return h.b.sanitizerOptions(call.Argument(1), !unsafe, dict, "Failed to execute '"+method+"': ")
}

// parse parses markup in ctx and returns the nodes in a fragment
// holder, sanitized with cfg when it is non-nil, with scripts marked
// started unless run is set, declarative shadow roots attached and
// templates' content moved into their contents fragments.
func (h *htmlInserter) parse(ctx, markup string, run bool, cfg *sanitizerConfig) (*dom.Node, []string) {
	nodes, sheets, err := dom.ParseFragment(ctx, markup)
	if err != nil {
		nodes, sheets = nil, nil
	}
	frag := &dom.Node{Tag: fragmentTag, Attr: map[string]string{}}
	for _, c := range nodes {
		c.Parent = frag
	}
	frag.Children = nodes
	if cfg != nil {
		// Sanitizing comes first (Issue #953). The spec sanitizes while
		// the parser builds the tree, and the parser attaches a
		// declarative shadow root when it meets the template, so a
		// template the configuration removes, or one that loses its
		// shadowrootmode attribute, attaches nothing, and a shadow root
		// that is attached holds sanitized content (WPT
		// sethtml-with-declarative-shadow-root.html). It also runs
		// before the templates migrate, so template contents are still
		// children and get sanitized with the rest
		// (sethtml-tree-construction.sub.dat). Removed style elements
		// must not register sheets, so the list is rebuilt.
		sheets = cfg.sanitizeFragment(frag)
	}
	if !run {
		// Before the templates migrate, so scripts in template
		// content are reached too.
		markFragmentScriptsStarted(frag.Children)
	}
	h.b.attachDeclarativeShadowRoots(frag)
	h.b.migrateTemplates(frag.Children)
	return frag, sheets
}

// unsafeRun reports whether a variant runs scripts: never for the
// safe ones, per options.runScripts for the Unsafe ones.
func unsafeRun(unsafe bool, call jswani.FunctionCall) bool {
	return unsafe && runScriptsOption(call.Argument(1))
}

// installContainer installs setHTML / appendHTML / prependHTML (and
// their Unsafe variants) on o, the wrapper of an element or a shadow
// root n.
func (h *htmlInserter) installContainer(o *jswani.Object, n *dom.Node) {
	b := h.b
	// target is where the children go: a template's contents fragment
	// for a template element.
	target := func() *dom.Node {
		if isHTMLTemplate(n) && isElementNode(n) {
			return b.ensureContent(n)
		}
		return n
	}
	// iface is the interface the Trusted Types sink names use.
	iface := "Element"
	if n.Tag == fragmentTag && n.ShadowHost != nil {
		iface = "ShadowRoot"
	}
	// trusted runs the Trusted Types step (Issue #958) right after the
	// markup argument is read, before anything else can throw or
	// mutate. resolved reports that cfg and run are final.
	trusted := func(call jswani.FunctionCall, markup string, unsafe bool, name string) (string, *sanitizerConfig, bool, bool) {
		if b.ttHTML == nil {
			return markup, nil, false, false
		}
		return b.ttHTML(call, markup, unsafe, name, iface+" "+name)
	}
	for _, unsafe := range []bool{false, true} {
		suffix := ""
		if unsafe {
			suffix = "Unsafe"
		}
		setName, appendName, prependName := "setHTML"+suffix, "appendHTML"+suffix, "prependHTML"+suffix
		o.Set(setName, func(call jswani.FunctionCall) jswani.Value {
			markup, cfg, run, resolved := trusted(call, h.markupArg(call, setName), unsafe, setName)
			t := target()
			if !unsafe && isScriptContext(t) {
				return jswani.Undefined()
			}
			if !resolved {
				cfg = h.sanitizer(call, unsafe, setName)
				run = unsafeRun(unsafe, call)
			}
			// The html element parses with itself as the context, which
			// yields its head and body (completed by the parser when the
			// markup lacks them), so they replace the old ones.
			frag, sheets := h.parse(h.contextTag(t), markup, run, cfg)
			nodes := frag.Children
			frag.Children = nil
			b.replaceChildrenParsed(t, nodes, sheets)
			if isHTMLHTMLElement(t) && b.document != nil && t == b.root {
				// document.head / document.body are looked up in the
				// tree on access; the Go-side Document the layout reads
				// is repointed at the new body.
				resyncDocument(b.document, b.root)
			}
			return jswani.Undefined()
		})
		positional := func(name string, atStart bool) {
			o.Set(name, func(call jswani.FunctionCall) jswani.Value {
				markup, cfg, run, resolved := trusted(call, h.markupArg(call, name), unsafe, name)
				if isHTMLHTMLElement(n) {
					h.hierarchyRequest(name)
				}
				t := target()
				if !unsafe && isScriptContext(t) {
					return jswani.Undefined()
				}
				if !resolved {
					cfg = h.sanitizer(call, unsafe, name)
					run = unsafeRun(unsafe, call)
				}
				frag, _ := h.parse(h.contextTag(t), markup, run, cfg)
				var ref *dom.Node
				if atStart && len(t.Children) > 0 {
					ref = t.Children[0]
				}
				h.insert(t, frag, ref)
				return jswani.Undefined()
			})
		}
		positional(appendName, false)
		positional(prependName, true)
	}
}

// installChildNode installs beforeHTML / afterHTML / replaceWithHTML
// (and their Unsafe variants) on o, the wrapper of a non-doctype
// child node n.
func (h *htmlInserter) installChildNode(o *jswani.Object, n *dom.Node) {
	b := h.b
	type pos int
	const (
		before pos = iota
		after
		replace
	)
	for _, unsafe := range []bool{false, true} {
		suffix := ""
		if unsafe {
			suffix = "Unsafe"
		}
		install := func(name string, p pos) {
			o.Set(name, func(call jswani.FunctionCall) jswani.Value {
				markup := h.markupArg(call, name)
				// Trusted Types (Issue #958) come before the parent
				// checks: a policy's error wins over a hierarchy error.
				// resolved reports that cfg and run are final.
				var cfg *sanitizerConfig
				var run, resolved bool
				if b.ttHTML != nil {
					markup, cfg, run, resolved = b.ttHTML(call, markup, unsafe, name, "Node "+name)
				}
				parent := n.Parent
				if parent == nil {
					// A document-level child (the tree keeps the
					// document out of the parent chain) cannot get
					// HTML siblings.
					if _, isDocChild := b.docKids[n]; isDocChild {
						h.hierarchyRequest(name)
					}
					return jswani.Undefined()
				}
				if isHTMLHTMLElement(parent) {
					h.hierarchyRequest(name)
				}
				if !unsafe && isScriptContext(parent) {
					return jswani.Undefined()
				}
				if !resolved {
					cfg = h.sanitizer(call, unsafe, name)
					run = unsafeRun(unsafe, call)
				}
				frag, _ := h.parse(h.contextTag(parent), markup, run, cfg)
				switch p {
				case before:
					h.insert(parent, frag, n)
				case after:
					var ref *dom.Node
					if i := childIndex(parent, n); i >= 0 && i+1 < len(parent.Children) {
						ref = parent.Children[i+1]
					}
					h.insert(parent, frag, ref)
				case replace:
					h.insert(parent, frag, n)
					// A script run by the insertion may already have
					// moved the node; remove it only from where it was.
					if n.Parent == parent {
						detach(b, n)
					}
				}
				return jswani.Undefined()
			})
		}
		install("beforeHTML"+suffix, before)
		install("afterHTML"+suffix, after)
		install("replaceWithHTML"+suffix, replace)
	}
}
