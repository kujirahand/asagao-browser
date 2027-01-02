//go:build asagao_js

package scripting

import (
	"context"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/filex"
)

// iframe contentWindow / contentDocument (Issue #787, stage 1).
//
// Each iframe element gets, on first access, its own document tree (empty,
// or parsed from srcdoc), a Document object over it and a Window-like
// object. There is no separate realm: the frame's scripts run in the main
// realm, with only the identifiers window / document / self / parent / top
// / frameElement / location / navigator / console replaced by the frame's
// objects (see runInFrame).

// frameState is the per-iframe state.
type frameState struct {
	el   *dom.Node      // the iframe/frame element in the parent document
	root *dom.Node      // root (html element) of the frame's own document tree
	doc  *jswani.Object // the frame's Document object
	win  *jswani.Object // the frame's Window-like object

	loc     *jswani.Object // the frame's location stub
	nav     jswani.Value   // navigator seen by the frame's scripts
	console jswani.Value   // console seen by the frame's scripts

	docParsed *dom.Document // the frame's parsed document (scripts and sheets)
	href      string        // the frame document's URL: about:blank, about:srcdoc or a real URL
	// fromFile is set when the document was read from the local file the
	// loader saved for the frame's src (not an empty fallback).
	fromFile bool
	// ran is set once runInitialFrames has processed the frame.
	ran bool
	// sub is the frame document's own session, started by runFrame over
	// its own parse of the document (subRoot), separate from the tree
	// above: the parent's contentDocument view and the frame's live
	// document never share nodes, so the two session loops cannot race
	// on one tree.
	sub     *jswaniSession
	subRoot *dom.Node
	// winStandin is the listener-table key standing for win
	// (winStandinFor, Issue #881).
	winStandin *dom.Node
	// handlers holds the frame window's own WindowEventHandlers slots
	// (frameHandlerSlot), and eventReplaced / eventReplacedVal the
	// value a script assigned to its window.event, so the frame window
	// does not share the top-level window's (Issue #881).
	handlers         map[string]*windowHandlerSlot
	eventReplaced    bool
	eventReplacedVal jswani.Value
}

// frameHandlerSlot returns frame fr's slot of the WindowEventHandlers
// property prop, creating it on first use (the frame counterpart of
// windowHandlerSlot, Issue #881).
func frameHandlerSlot(fr *frameState, prop string) *windowHandlerSlot {
	if fr.handlers == nil {
		fr.handlers = make(map[string]*windowHandlerSlot)
	}
	slot, ok := fr.handlers[prop]
	if !ok {
		slot = &windowHandlerSlot{value: jswani.Null()}
		fr.handlers[prop] = slot
	}
	return slot
}

const emptyFrameDocument = "<!DOCTYPE html><html><head></head><body></body></html>"

const (
	// maxFrameFileSize bounds a frame document read from disk.
	maxFrameFileSize = 16 << 20
	// maxInitialFrames caps the frames runInitialFrames processes.
	maxInitialFrames = 16
	// maxFrameNesting is the frame depth runInitialFrames descends to; it
	// matches layout's maxFrameDepth.
	maxFrameNesting = 8
)

// readFrameSrc reads the document the loader saved locally for el's src. It
// reports false when src is absent, a URL or about: reference, escapes the
// base directory, or cannot be read.
func (s *jswaniSession) readFrameSrc(el *dom.Node) (string, bool) {
	src := strings.TrimSpace(el.Attr["src"])
	if src == "" || s.baseDir == "" {
		return "", false
	}
	// Like giobackend's localScript: src is a URL reference, so use only
	// its path (no query or fragment) as the file path.
	u, err := url.Parse(src)
	if err != nil {
		return "", false
	}
	if u.Scheme == "file" {
		// A file: URL is read only when its path lies under the base
		// directory; ReadUnder keeps the confinement (Issue #881).
		if u.Host != "" && u.Host != "localhost" {
			return "", false
		}
		p := filepath.FromSlash(u.Path)
		if p == "" || filex.IsNetworkPath(p) {
			return "", false
		}
		rel, err := filepath.Rel(s.baseDir, p)
		if err != nil || strings.HasPrefix(rel, "..") {
			return "", false
		}
		data, err := filex.ReadUnder(s.baseDir, p, maxFrameFileSize, false)
		if err != nil {
			return "", false
		}
		return string(data), true
	}
	if u.Scheme != "" || u.Host != "" {
		return "", false
	}
	p := u.Path
	if p == "" || filex.IsNetworkPath(p) {
		return "", false
	}
	// A root-relative path resolves against the base directory,
	// like a document root. A relative path resolves against the
	// document's own directory when the document has a file: URL
	// (a file page, or a host serving files from a tree), and
	// against the base directory otherwise. Either way ReadUnder
	// confines the result to the base directory.
	base := s.baseDir
	if !strings.HasPrefix(p, "/") && s.pageURL != nil && s.pageURL.Scheme == "file" {
		dir := filepath.Dir(filepath.FromSlash(s.pageURL.Path))
		if rel, err := filepath.Rel(s.baseDir, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			base = dir
		} else if s.frameParent != nil {
			// A frame document reached through a root-relative
			// reference has a URL relative to the document root, which
			// the base directory stands for (Issue #907).
			base = filepath.Join(s.baseDir, dir)
		} else {
			base = dir
		}
	}
	data, err := filex.ReadUnder(s.baseDir, filepath.Join(base, p), maxFrameFileSize, false)
	if err != nil {
		return "", false
	}
	return string(data), true
}

// frameContentType reports the MIME type of a fetched frame
// document, from the extension of the reference the loader kept
// (data-asagao-src) or of src itself: a frame pointing at an XML
// or XHTML file holds an XML document in a browser, not an HTML
// one (Issue #876).
func frameContentType(el *dom.Node) string {
	ref := el.Attr["data-asagao-src"]
	if ref == "" {
		ref = el.Attr["src"]
	}
	if u, err := url.Parse(ref); err == nil {
		ref = u.Path
	}
	switch strings.ToLower(filepath.Ext(ref)) {
	case ".xhtml", ".xht":
		return "application/xhtml+xml"
	case ".xml":
		return "application/xml"
	}
	return "text/html"
}

// frameHref returns the URL a frame document reports as its location.
func (s *jswaniSession) frameHref(el *dom.Node, hasSrcdoc, fromFile bool) string {
	switch {
	case hasSrcdoc:
		return "about:srcdoc"
	case fromFile:
		if v := strings.TrimSpace(el.Attr["data-asagao-src"]); v != "" {
			// The loader records an absolute URL, but a navigation a
			// script started records the reference as written; a
			// document URL is always absolute (Issue #907).
			if s.pageURL != nil {
				if u, err := s.pageURL.Parse(v); err == nil {
					return u.String()
				}
			}
			return v
		}
		if s.pageURL != nil {
			if u, err := s.pageURL.Parse(strings.TrimSpace(el.Attr["src"])); err == nil {
				return u.String()
			}
		}
	default:
		// A frame whose document was not fetched keeps its absolute src.
		src := strings.TrimSpace(el.Attr["src"])
		if u, err := url.Parse(src); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return u.String()
		}
	}
	return "about:blank"
}

// frameFor returns the state of iframe/frame element el, creating the
// frame's document and window on first use.
func (s *jswaniSession) frameFor(el *dom.Node) *frameState {
	s.framesMu.Lock()
	existing := s.frames[el]
	s.framesMu.Unlock()
	if existing != nil {
		return existing
	}
	vm := s.vm
	src := emptyFrameDocument
	srcdoc, hasSrcdoc := el.Attr["srcdoc"]
	fromFile := false
	if hasSrcdoc {
		src = srcdoc
	} else if _, remote := el.Attr["data-asagao-src"]; remote {
		// Only a document the loader fetched for a remote frame (it
		// marks those with data-asagao-src) is read back here. A local
		// file frame keeps the stage-1 empty document: layout loads it
		// from its own directory, and rebasing it onto the page's
		// directory would break its relative references.
		if code, ok := s.readFrameSrc(el); ok {
			src, fromFile = code, true
		}
	}
	// Any other src (an unfetched URL) gives an empty document, as
	// about:blank does.
	//
	// A fetched XML / XHTML document parses as XML (Issue #876):
	// its document has no body, its createElement keeps the name's
	// case, and a well-formedness error becomes a parsererror
	// document, as with DOMParser.
	var parsed *dom.Document
	var root *dom.Node
	if frameType := frameContentType(el); fromFile && frameType != "text/html" {
		xdoc, err := dom.ParseXML(strings.NewReader(src))
		if err != nil {
			eroot := &dom.Node{Tag: "parsererror", NS: parserErrorNS, Attr: map[string]string{}}
			eroot.Children = []*dom.Node{{Text: err.Error(), Parent: eroot}}
			xdoc = &dom.Document{ContentType: frameType, DocChildren: []*dom.Node{eroot}}
			root = eroot
		} else {
			xdoc.ContentType = frameType
			root = xdoc.DocumentElement()
		}
		if root == nil {
			// An XML document always has a root element here (the
			// parsererror above covers the error case); be safe.
			fromFile = false
		} else {
			for root.Parent != nil {
				root = root.Parent
			}
			parsed = xdoc
		}
	}
	if parsed == nil {
		p, err := dom.Parse(strings.NewReader(src))
		if err != nil || p.Body == nil {
			fromFile = false
			p, err = dom.Parse(strings.NewReader(emptyFrameDocument))
			if err != nil || p.Body == nil {
				panic(vm.NewTypeError("iframe: cannot create document"))
			}
		}
		parsed = p
		root = p.Body
		for root.Parent != nil {
			root = root.Parent
		}
	}
	docObj := s.b.newDocument(root, parsed)
	global := vm.GlobalObject()
	win := vm.NewObject()
	// A real frame's Window exposes the same constructors and functions
	// (fetch, MutationObserver, TextEncoder, ...) as its parent. With no
	// separate realm, approximate that by inheriting from the main global
	// object; the own properties set below still take precedence.
	win.SetPrototype(global)
	fr := &frameState{el: el, root: root, doc: docObj, win: win, docParsed: parsed, fromFile: fromFile}
	// The frame's window is an event target of its own: its
	// listeners live under a stand-in key rather than the top-level
	// window's, so the fully active checks can tell them apart
	// (Issue #881). Only dispatchEvent of addDispatchMethods applies
	// to a window (no click / focus / blur).
	standin := s.winStandinFor(fr)
	s.addEventMethods(win, standin)
	win.Set("dispatchEvent", func(call jswani.FunctionCall) jswani.Value {
		evObj, ok := call.Argument(0).AsObject()
		if !ok || evObj == nil {
			panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
		}
		st := eventStateOf(evObj)
		if st == nil {
			panic(vm.NewTypeError("dispatchEvent: argument is not an Event"))
		}
		s.checkEventDispatchable(st)
		ran, prevented := false, false
		s.dispatchEventInternal(evObj, st, standin, &ran, &prevented)
		return vm.ToValue(!st.prevented)
	})

	// The frame document's defaultView is its window, as the main
	// document's is the global object (Issue #876).
	docObj.Set("defaultView", win.Val())
	win.Set("window", win.Val())
	win.Set("self", win.Val())
	win.Set("frames", win.Val())
	win.Set("parent", global.Val())
	win.Set("top", global.Val())
	win.Set("frameElement", s.b.wrap(el))
	win.Set("document", docObj.Val())

	href := s.frameHref(el, hasSrcdoc, fromFile)
	fr.href = href
	s.defineFrameDocURL(docObj, fr)
	protocol, host, hostname, port, search, hash, pathname, origin := "about:", "", "", "", "", "", "blank", "null"
	if hasSrcdoc {
		pathname = "srcdoc"
	}
	if u, err := url.Parse(href); err == nil && u.Scheme != "" && u.Scheme != "about" {
		protocol, host, hostname, port = u.Scheme+":", u.Host, u.Hostname(), u.Port()
		pathname = u.EscapedPath()
		if u.RawQuery != "" {
			search = "?" + u.RawQuery
		}
		if u.Fragment != "" {
			hash = "#" + u.Fragment
		}
		if u.Scheme == "http" || u.Scheme == "https" {
			origin = u.Scheme + "://" + u.Host
			if pathname == "" {
				pathname = "/"
			}
		}
	}
	loc := vm.NewObject()
	// href is an accessor: assigning it navigates the frame
	// (navigateFrameLocation, Issue #881).
	loc.DefineAccessorProperty("href", vm.ToValue(func() jswani.Value { return vm.ToValue(fr.href) }),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			s.navigateFrameLocation(fr, call.Argument(0).String())
			return jswani.Undefined()
		}), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	loc.Set("protocol", protocol)
	loc.Set("host", host)
	loc.Set("hostname", hostname)
	loc.Set("port", port)
	loc.Set("search", search)
	loc.Set("hash", hash)
	loc.Set("pathname", pathname)
	loc.Set("origin", origin)
	loc.Set("toString", func(call jswani.FunctionCall) jswani.Value { return vm.ToValue(href) })
	fr.loc = loc
	// location must be an own data property: the main global's location
	// is an accessor with a navigation setter, and a plain Set on win
	// would invoke that setter (through the prototype chain) instead of
	// shadowing it.
	win.DefineDataProperty("location", loc.Val(), jswani.FLAG_TRUE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)

	fr.nav, fr.console = jswani.Undefined(), jswani.Undefined()
	if v := vm.Get("navigator"); !v.IsZero() && !jswani.IsUndefined(v) {
		fr.nav = v
		win.Set("navigator", v)
	}
	if v := vm.Get("console"); !v.IsZero() && !jswani.IsUndefined(v) {
		fr.console = v
		win.Set("console", v)
	}
	for _, name := range []string{"setTimeout", "clearTimeout", "setInterval", "clearInterval"} {
		if v := global.Get(name); !v.IsZero() && !jswani.IsUndefined(v) {
			win.Set(name, v)
		}
	}
	win.Set("name", "")
	s.installFrameWindowSurface(fr, standin)
	// Indexed access to this window's own frames (frames[0] and
	// friends), in document order, like the top-level window's
	// (Issue #876). The own accessors also shadow the top-level
	// window's, which this object inherits through its prototype.
	for i := 0; i < maxInitialFrames; i++ {
		idx := i
		win.DefineAccessorProperty(strconv.Itoa(idx), vm.ToValue(func() jswani.Value {
			frames := framesIn(fr.root)
			if idx >= len(frames) {
				return jswani.Undefined()
			}
			return s.frameFor(frames[idx]).win.Val()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}

	s.framesMu.Lock()
	s.frames[el] = fr
	s.frameRoots[root] = fr
	s.framesMu.Unlock()
	// docActive judges the frame's Document object by its frame
	// (Issue #881).
	s.frameDocs[docObj] = fr
	return fr
}

// frameDocURL is the current URL of frame fr's document: the URL the
// frame's own session reports, which follows history.pushState and
// fragment navigations there, or the URL it was loaded from when the
// frame runs no session of its own. An about: document's session runs
// against the page's URL (startFrameSub), so it keeps its about: URL.
func (s *jswaniSession) frameDocURL(fr *frameState) string {
	if fr.sub == nil || strings.HasPrefix(fr.href, "about:") {
		return fr.href
	}
	return s.docURLOf(fr.sub)
}

// defineFrameDocURL makes d, this session's view of frame fr's
// document, report the frame document's URL instead of a detached
// document's about:blank (Issue #907).
func (s *jswaniSession) defineFrameDocURL(d *jswani.Object, fr *frameState) {
	href := s.vm.ToValue(func() string { return s.frameDocURL(fr) })
	for _, prop := range []string{"URL", "documentURI"} {
		_ = d.DefineAccessorProperty(prop, href, jswani.Value{}, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
}

// installFrameWindowSurface gives frame fr's window its own
// window.event and WindowEventHandlers properties (Issue #881). The
// window inherits from another global, whose accessors would read and
// write that global's state; the own accessors keep the frame's apart.
// window.event shows the frame realm's current event when the frame
// runs in a sub-session, and onload / onerror register a wrapper
// listener on the frame window's stand-in, like installWindowHandler.
func (s *jswaniSession) installFrameWindowSurface(fr *frameState, standin *dom.Node) {
	vm := s.vm
	win := fr.win
	eventGetter := func() jswani.Value {
		if fr.eventReplaced {
			return fr.eventReplacedVal
		}
		if sub := fr.sub; sub != nil && sub.bridge != nil {
			v := sub.curEvent
			if sub.eventReplaced {
				v = sub.eventReplacedVal
			}
			if v.IsZero() {
				return jswani.Undefined()
			}
			return sub.bridge.toParentValue(v)
		}
		if s.eventReplaced {
			return s.eventReplacedVal
		}
		if s.curEvent.IsZero() {
			return jswani.Undefined()
		}
		return s.curEvent
	}
	eventSetter := func(v jswani.Value) {
		fr.eventReplaced = true
		fr.eventReplacedVal = v
	}
	_ = win.DefineAccessorProperty("event", vm.ToValue(eventGetter), vm.ToValue(eventSetter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)

	for _, prop := range windowEventHandlerProps {
		prop := prop
		slot := frameHandlerSlot(fr, prop)
		getter := func() jswani.Value { return slot.value }
		setter := func(v jswani.Value) {
			if _, ok := jswani.AssertFunction(v); ok {
				slot.value = v
			} else {
				slot.value = jswani.Null()
			}
			slot.fromProperty = true
			if prop != "onload" && prop != "onerror" {
				return
			}
			if jswani.IsNull(slot.value) || slot.registered {
				return
			}
			slot.registered = true
			s.listeners[standin] = append(s.listeners[standin], s.windowHandlerListener(prop, prop[2:], slot, win.Val()))
		}
		_ = win.DefineAccessorProperty(prop, vm.ToValue(getter), vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
}

// ownerFrame returns the frame whose own document tree n belongs to, or nil
// when n is not in a frame document (including the main document).
func (s *jswaniSession) ownerFrame(n *dom.Node) *frameState {
	s.framesMu.Lock()
	defer s.framesMu.Unlock()
	if len(s.frameRoots) == 0 {
		return nil
	}
	for x := n; x != nil; x = x.Parent {
		if fr, ok := s.frameRoots[x]; ok {
			return fr
		}
	}
	return nil
}

// runInFrame runs code as a script of frame fr. It is an approximation: no
// separate realm exists, so the code is wrapped in a function whose
// parameters shadow window / document / self / parent / top / frameElement /
// location / navigator / console with the frame's objects, and `this` is the
// frame's window. Globals the script declares with var therefore stay local
// to the wrapper instead of landing on the frame's window.
func (s *jswaniSession) runInFrame(fr *frameState, name, code string) error {
	wrapped := "(function(window, document, self, parent, top, frameElement, location, navigator, console) {" +
		code + "\n})"
	v, err := s.vm.RunScript(name, wrapped)
	if err != nil {
		return err
	}
	fn, ok := jswani.AssertFunction(v)
	if !ok {
		return nil
	}
	global := s.vm.GlobalObject().Val()
	_, err = fn(fr.win.Val(),
		fr.win.Val(), fr.doc.Val(), fr.win.Val(), global, global,
		s.b.wrap(fr.el), fr.loc.Val(), fr.nav, fr.console)
	return err
}

// frameScriptResolver returns the resolver for the src of scripts in a frame
// document: files under the base directory only, like giobackend's
// localScript. URLs, absolute paths and network paths are refused.
func (s *jswaniSession) frameScriptResolver() func(src string) (string, bool) {
	return func(src string) (string, bool) {
		if s.baseDir == "" {
			return "", false
		}
		u, err := url.Parse(src)
		if err != nil || u.Scheme != "" || u.Host != "" {
			return "", false
		}
		p := u.Path
		if p == "" || filepath.IsAbs(p) || filex.IsNetworkPath(p) {
			return "", false
		}
		data, err := filex.ReadUnder(s.baseDir, filepath.Join(s.baseDir, p), 8<<20, false)
		if err != nil {
			return "", false
		}
		return string(data), true
	}
}

// framesIn returns the iframe / frame elements under root in document order.
func framesIn(root *dom.Node) []*dom.Node {
	var out []*dom.Node
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if n.Tag == "iframe" || n.Tag == "frame" {
			out = append(out, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

// runInitialFrames runs the documents the loader saved for src frames
// (Issue #817). Each frame document gets its own session — its own realm,
// like a cross-origin frame in a browser — so its scripts share one
// global scope among themselves, see their own document and location,
// and fire their own DOMContentLoaded. It runs inside the initial job,
// after the main document's scripts and before its DOMContentLoaded;
// frames nested in a frame document are run by that frame session's own
// runInitialFrames. When a frame's initial scripts finish, its tree is
// published as the srcdoc of its element, so layout draws the executed
// document through the existing srcdoc path. A srcdoc frame keeps the
// stage-1 behavior (no automatic script run), and a frame whose
// document could not be loaded keeps its empty document.
func (s *jswaniSession) runInitialFrames(ctx context.Context) {
	if s.frameDepth >= maxFrameNesting {
		return
	}
	count := 0
	for _, el := range framesIn(s.b.root) {
		if count >= maxInitialFrames {
			return
		}
		if ctx.Err() != nil || s.closing.Load() {
			return
		}
		if s.runFrame(ctx, el) {
			count++
		}
	}
}

// runFrame starts the sub-session of one src frame element and runs its
// initial scripts. It reports whether the frame was loaded from a file
// (and so counts against maxInitialFrames).
func (s *jswaniSession) runFrame(ctx context.Context, el *dom.Node) bool {
	if el.Tag != "iframe" {
		// A frameset <frame> is drawn by layout from its src file;
		// layout's frameset path has no srcdoc, so there is nothing to
		// publish an executed tree into.
		return false
	}
	if _, has := el.Attr["srcdoc"]; has {
		return false
	}
	if ctx.Err() != nil || s.closing.Load() {
		return false
	}
	fr := s.frameFor(el)
	if !fr.fromFile || fr.ran {
		// An empty fallback (the document could not be loaded) is not
		// published: the frame stays as it was.
		return false
	}
	data, ok := s.readFrameSrc(el)
	if !ok {
		return false
	}
	// The sub-session runs over its own parse of the document, not the
	// tree frameFor wrapped for contentDocument: the two loops must
	// never share nodes.
	parsed, err := dom.Parse(strings.NewReader(data))
	if err != nil || parsed.Body == nil {
		return false
	}
	root := parsed.Body
	for root.Parent != nil {
		root = root.Parent
	}
	return s.startFrameSub(ctx, el, fr, parsed, root, fr.href)
}

// startFrameSub starts the sub-session of frame el over the parsed
// document parsed (tree root root) and runs its initial scripts, then
// publishes the result into el's srcdoc. href is the frame document's
// URL; an about: URL runs against the page's URL. It is shared by
// runFrame and runSrcdocFrame (Issue #881).
func (s *jswaniSession) startFrameSub(ctx context.Context, el *dom.Node, fr *frameState, parsed *dom.Document, root *dom.Node, href string) bool {
	fr.ran = true
	fr.subRoot = root
	u, err := url.Parse(href)
	if err != nil || u.Scheme == "about" {
		u = s.pageURL
	}
	sub := startSession(parsed, u, s.store, s.log, s.clk, s.timeLimit, s.memLimit)
	// The frame's tree is owned by the sub-session; wrappers this
	// session makes for its nodes are foreign (Issue #881).
	s.foreignRoots[fr.subRoot] = sub
	// The sub-session's lineage, for its fully active checks
	// (Issue #881).
	sub.frameParent = s
	sub.frameEl = el
	fr.sub = sub
	s.cbMu.Lock()
	onJobDone := s.onJobDone
	s.cbMu.Unlock()
	if onJobDone != nil {
		sub.setOnJobDone(onJobDone)
	}
	sub.baseDir = s.baseDir
	sub.frameDepth = s.frameDepth + 1
	if c := s.getHTTPClient(); c != nil {
		sub.setHTTPClient(c)
	}
	sub.setUserAgent(s.ua())
	if langs := s.languages(); len(langs) > 0 {
		sub.setLanguages(langs)
	}
	s.subsMu.Lock()
	s.subSessions = append(s.subSessions, sub)
	s.subsMu.Unlock()
	if s.interruptFlag.Load() {
		sub.interrupt()
	}
	// The framed document can postMessage to this window through
	// its window.parent proxy (Issue #866), and read and write the
	// parent window across the bridge (Issue #881).
	sub.adoptParentWindow(s, fr.win.Val())
	// The frame's window now inherits from the frame realm's global
	// (through the bridge) instead of this one, so w.Object, w.Error
	// and the names the frame's scripts define are the frame's own
	// (Issue #881).
	if sub.bridge != nil {
		if gp, ok := sub.bridge.globalProxyValue().AsObject(); ok && gp != nil {
			_ = fr.win.SetPrototype(gp)
		}
	}
	// This loop waits on the sub-session's initial run, which tells
	// the bridge this VM is free meanwhile (Issue #881).
	s.syncWait.Add(1)
	sub.runContext(ctx, Collect(parsed, sub.frameScriptResolver()))
	s.syncWait.Add(-1)
	s.publishFrame(el, fr)
	return true
}

// runSrcdocFrame runs the document of srcdoc frame el in its own
// sub-session, over the tree frameFor parsed from the current srcdoc
// (Issue #881). It reports false when the frame already ran.
func (s *jswaniSession) runSrcdocFrame(ctx context.Context, el *dom.Node, srcdoc string) bool {
	if ctx.Err() != nil || s.closing.Load() || s.frameDepth >= maxFrameNesting {
		return false
	}
	fr := s.frameFor(el)
	if fr.ran {
		return false
	}
	return s.startFrameSub(ctx, el, fr, fr.docParsed, fr.root, "about:srcdoc")
}

// Dynamic frame navigation (Issue #866): an iframe a script inserts
// into the document, or whose src a script changes while it is
// connected, navigates to the document its src resolves to — the
// same load a parser-inserted frame gets from the loader — and
// fires its load event. Only documents the session can read locally
// (under its base directory: file pages, and the files a host such
// as the WPT harness serves) navigate this way; a remote URL keeps
// the netload path, where a fetched frame arrives already marked
// data-asagao-src, and anything else keeps its empty document.

// noteFrameNav inspects one mutation event for navigation triggers:
// iframes in an inserted subtree, and src or srcdoc changes on an
// iframe (srcdoc navigations, Issue #881). It
// is called from recordMutation, the funnel every DOM mutation in
// this session passes through.
func (s *jswaniSession) noteFrameNav(ev *mutationEvent) {
	switch ev.Type {
	case "childList":
		for _, added := range ev.Added {
			var walk func(n *dom.Node)
			walk = func(n *dom.Node) {
				if n.Tag == "iframe" {
					// srcdoc takes precedence over src (Issue
					// #881). A srcdoc publishFrame wrote for a
					// src frame is a snapshot, not a srcdoc.
					if _, ok := n.Attr["srcdoc"]; ok && !s.publishedSrcdoc(n) {
						s.queueSrcdocNav(n)
					} else if _, ok := n.Attr["srcdoc"]; !ok && blankFrameSrc(n) {
						// No document to fetch: the frame
						// loads about:blank (Issue #881).
						s.queueBlankNav(n)
					} else {
						s.maybeNavigateFrame(n)
					}
				}
				for _, c := range n.Children {
					walk(c)
				}
			}
			walk(added)
		}
	case "attributes":
		if ev.AttrNS == "" && ev.Target.Tag == "iframe" {
			switch ev.AttrName {
			case "src":
				if _, ok := ev.Target.Attr["srcdoc"]; ok && !s.publishedSrcdoc(ev.Target) {
					// srcdoc takes precedence over src (Issue #881).
					return
				}
				if blankFrameSrc(ev.Target) {
					// A src set to "" or about:blank loads
					// about:blank (Issue #881).
					if _, has := ev.Target.Attr["src"]; has {
						s.queueBlankNav(ev.Target)
					}
					return
				}
				s.maybeNavigateFrame(ev.Target)
			case "srcdoc":
				s.queueSrcdocNav(ev.Target)
			}
		}
	}
}

// publishedSrcdoc reports whether el's srcdoc attribute is the
// snapshot publishFrame wrote for a frame that ran from its src,
// rather than a srcdoc of its own (Issue #881).
func (s *jswaniSession) publishedSrcdoc(el *dom.Node) bool {
	s.framesMu.Lock()
	fr := s.frames[el]
	s.framesMu.Unlock()
	return fr != nil && fr.ran && fr.href != "about:srcdoc"
}

// frameNavConnected reports whether el belongs to a tree this session
// manages: the main document or one of its frame documents. A frame
// nested inside a frame's contentDocument has its tree root in
// frameRoots, not s.b.root, and must still navigate (Issue #881).
func (s *jswaniSession) frameNavConnected(el *dom.Node) bool {
	root := dom.RootOf(el)
	if root == s.b.root {
		return true
	}
	s.framesMu.Lock()
	defer s.framesMu.Unlock()
	return s.frameRoots[root] != nil
}

// queueSrcdocNav queues a srcdoc navigation of el when el is
// connected to this session's document (Issue #881). As with src,
// the navigation is a separate task.
func (s *jswaniSession) queueSrcdocNav(el *dom.Node) {
	if !s.frameNavConnected(el) {
		return
	}
	s.enqueueTaskNamed("framenav", func() { s.maybeNavigateSrcdoc(el) })
}

// maybeNavigateSrcdoc runs one queued srcdoc navigation: the frame's
// document is rebuilt from its current srcdoc, its scripts run in its
// own sub-session (runSrcdocFrame) and the load event fires at the
// element, as navigateFrame does for src (Issue #881). A frame
// already showing that srcdoc, or whose element has left the
// document, does nothing.
func (s *jswaniSession) maybeNavigateSrcdoc(el *dom.Node) {
	srcdoc, ok := el.Attr["srcdoc"]
	if !ok || !s.frameNavConnected(el) {
		return
	}
	s.framesMu.Lock()
	cur := s.frames[el]
	s.framesMu.Unlock()
	if s.frameNavDoc[el] == srcdoc && cur != nil && cur.ran {
		return
	}
	s.frameNavDoc[el] = srcdoc
	s.framesMu.Lock()
	if old := s.frames[el]; old != nil {
		delete(s.frameRoots, old.root)
		delete(s.frames, el)
	}
	s.framesMu.Unlock()
	if s.runSrcdocFrame(s.ctx, el, srcdoc) {
		var ran, prevented bool
		s.fireOpts("load", el, &ran, &prevented, false)
	}
}

// blankFrameSrc reports whether iframe el's src gives no document to
// navigate to: no src attribute, an empty one, or about:blank
// (Issue #881).
func blankFrameSrc(el *dom.Node) bool {
	src := strings.TrimSpace(el.Attr["src"])
	return src == "" || strings.EqualFold(src, "about:blank")
}

// queueBlankNav queues the about:blank load of iframe el when el is
// connected to this session's document (Issue #881): an inserted
// frame without a document still fires load, in a task of its own.
func (s *jswaniSession) queueBlankNav(el *dom.Node) {
	if !s.frameNavConnected(el) {
		return
	}
	s.enqueueTaskNamed("framenav", func() { s.maybeNavigateBlank(el) })
}

// maybeNavigateBlank runs one queued about:blank load: load fires at the
// element (Issue #881). A frame still on its initial about:blank document
// keeps it, as in browsers: a script may already hold contentDocument and
// have put content there, which a rebuilt document would leave behind in
// an inactive one. Any other state is rebuilt as an empty document. A frame whose element has left the document, or whose
// current state has already run, does nothing.
func (s *jswaniSession) maybeNavigateBlank(el *dom.Node) {
	if !s.frameNavConnected(el) {
		return
	}
	s.framesMu.Lock()
	cur := s.frames[el]
	if cur != nil && cur.ran {
		s.framesMu.Unlock()
		return
	}
	if cur != nil && cur.href != "about:blank" {
		delete(s.frameRoots, cur.root)
		delete(s.frames, el)
	}
	s.framesMu.Unlock()
	fr := s.frameFor(el)
	fr.ran = true
	var ran, prevented bool
	s.fireOpts("load", el, &ran, &prevented, false)
}

// navigateFrameLocation navigates frame fr to v, for an assignment to
// its location.href (Issue #881). beforeunload fires in the frame's
// realm first; a locally readable document then loads through the src
// navigation, and anything else rebuilds the frame as about:blank and
// fires load at the element.
func (s *jswaniSession) navigateFrameLocation(fr *frameState, v string) {
	el := fr.el
	if sub := fr.sub; sub != nil {
		// This loop waits on the sub-session, which tells the bridge
		// this VM is free meanwhile.
		s.syncWait.Add(1)
		sub.submit(func() { sub.dispatchBeforeUnload() })
		s.syncWait.Add(-1)
	}
	target := strings.TrimSpace(v)
	if target != "" && !strings.EqualFold(target, "about:blank") {
		prev, had := el.Attr["src"]
		el.Attr["src"] = target
		if _, ok := s.readFrameSrc(el); ok {
			delete(s.frameNav, el)
			s.maybeNavigateFrame(el)
			return
		}
		if had {
			el.Attr["src"] = prev
		} else {
			delete(el.Attr, "src")
		}
	}
	s.framesMu.Lock()
	if cur := s.frames[el]; cur != nil {
		// A srcdoc publishFrame wrote is a snapshot of the document
		// being navigated away from (see navigateFrame).
		if cur.ran && cur.href != "about:srcdoc" {
			delete(el.Attr, "srcdoc")
		}
		delete(s.frameRoots, cur.root)
		delete(s.frames, el)
	}
	s.framesMu.Unlock()
	// Without the loader's mark, frameFor builds an empty document
	// instead of reading the old one back.
	delete(el.Attr, "data-asagao-src")
	s.frameFor(el)
	var ran, prevented bool
	s.fireOpts("load", el, &ran, &prevented, false)
}

// dispatchBeforeUnload fires beforeunload at this session's window
// (Issue #881): the listeners, then the onbeforeunload handler, whose
// non-null return value is converted with the realm's String while
// window.event is still the event; a non-empty result cancels it.
func (s *jswaniSession) dispatchBeforeUnload() {
	ev, st := s.newEvent(nil, "beforeunload", false, true, nil, nil)
	global := s.vm.GlobalObject()
	restore := s.pushCurrentEvent(ev.Val())
	defer restore()
	var ls []*listener
	for _, l := range s.listeners[s.winNode] {
		if l.typ == "beforeunload" {
			ls = append(ls, l)
		}
	}
	for _, l := range ls {
		if l.removed {
			continue
		}
		if l.once {
			s.removeListener(s.winNode, l)
		}
		if s.callListener("beforeunload listener", l, global.Val(), ev.Val()) {
			return
		}
	}
	fn, ok := jswani.AssertFunction(s.windowHandlerValue("onbeforeunload"))
	if !ok {
		return
	}
	res, err := fn(global.Val(), ev.Val())
	if err != nil {
		s.log("error", "onbeforeunload: "+formatJSError(err))
		return
	}
	if res.IsZero() || jswani.IsUndefined(res) || jswani.IsNull(res) {
		return
	}
	str, ok := jswani.AssertFunction(global.Get("String"))
	if !ok {
		return
	}
	sv, err := str(jswani.Undefined(), res)
	if err != nil {
		s.log("error", "onbeforeunload: "+formatJSError(err))
		return
	}
	if sv.String() != "" {
		st.prevented = true
	}
}

// maybeNavigateFrame queues a navigation of el when el is connected
// to this session's document, its src names a locally readable
// document, and the frame is not already showing that src. The
// navigation itself is a separate task: browsers never navigate a
// frame inside the mutation that asked for it.
func (s *jswaniSession) maybeNavigateFrame(el *dom.Node) {
	if s.baseDir == "" {
		return
	}
	src := strings.TrimSpace(el.Attr["src"])
	if src == "" || s.frameNav[el] == src {
		return
	}
	if !s.frameNavConnected(el) {
		return
	}
	if _, ok := s.readFrameSrc(el); !ok {
		return
	}
	s.frameNav[el] = src
	s.enqueueTaskNamed("framenav", func() { s.navigateFrame(el, src) })
}

// navigateFrame runs one queued navigation: the frame's document is
// rebuilt from the file src resolves to, its scripts run in its
// sub-session (runFrame, as for an initial frame), and the load
// event fires at the element. A navigation superseded by a newer
// src, or whose element has left the document, does nothing.
func (s *jswaniSession) navigateFrame(el *dom.Node, src string) {
	if strings.TrimSpace(el.Attr["src"]) != src || !s.frameNavConnected(el) {
		return
	}
	if _, ok := s.readFrameSrc(el); !ok {
		return
	}
	// Mark the element the way the loader marks a fetched frame, so
	// frameFor reads the document back and frameHref reports the
	// reference the script navigated to (fragment included).
	el.Attr["data-asagao-src"] = src
	// Drop the previous frame state, so contentDocument rebuilds
	// over the new document. A srcdoc attribute publishFrame wrote
	// for the old document goes with it: it is a snapshot of the
	// document being navigated away from, and its presence would
	// make runFrame treat the element as a srcdoc frame.
	s.framesMu.Lock()
	if old := s.frames[el]; old != nil {
		if old.ran {
			delete(el.Attr, "srcdoc")
		}
		delete(s.frameRoots, old.root)
		delete(s.frames, el)
	}
	s.framesMu.Unlock()
	s.runFrame(s.ctx, el)
	var ran, prevented bool
	s.fireOpts("load", el, &ran, &prevented, false)
}

// publishFrame writes the frame document's current tree into el's
// srcdoc attribute, for layout to draw. It runs on s's loop: the
// serialization itself happens on the sub-session's loop (which owns
// that tree), after the sub-session has refreshed its own nested
// frames, and only the resulting string crosses over.
func (s *jswaniSession) publishFrame(el *dom.Node, fr *frameState) {
	sub := fr.sub
	if sub == nil {
		return
	}
	sub.republishFrames()
	var snap string
	sub.sync(func() {
		// Serialize a copy: folding form state into the live tree
		// would rewrite the attributes and text the frame's own
		// scripts observe (Issue #819).
		clone := cloneTree(fr.subRoot, nil)
		materializeFormState(clone)
		snap = dom.Serialize(clone)
	})
	el.Attr["srcdoc"] = snap
}

// republishFrames refreshes the srcdoc snapshot of every frame this
// session has run, so changes a frame's later jobs (timers, fetch
// callbacks) made are drawn by the next layout. The host calls it
// through Session.RepublishFrames before laying out.
func (s *jswaniSession) republishFrames() {
	s.submit(func() {
		s.framesMu.Lock()
		ran := make(map[*dom.Node]*frameState, len(s.frames))
		for el, fr := range s.frames {
			if fr.ran {
				ran[el] = fr
			}
		}
		s.framesMu.Unlock()
		for el, fr := range ran {
			s.publishFrame(el, fr)
		}
	})
}

// materializeFormState folds the live form state (values and checkedness
// scripts set through properties, which dom.Serialize does not see) back
// into the tree's attributes and text, so the serialized frame document
// renders with the values its scripts left behind.
func materializeFormState(n *dom.Node) {
	switch n.Tag {
	case "textarea":
		if n.FormValue != nil {
			n.Children = []*dom.Node{{Text: *n.FormValue, Parent: n}}
		}
	case "input":
		if n.FormValue != nil {
			n.Attr["value"] = *n.FormValue
		}
		if n.FormChecked != nil {
			if *n.FormChecked {
				n.Attr["checked"] = ""
			} else {
				delete(n.Attr, "checked")
			}
		}
	case "option":
		if n.FormSelected != nil {
			if *n.FormSelected {
				n.Attr["selected"] = ""
			} else {
				delete(n.Attr, "selected")
			}
		}
	}
	for _, c := range n.Children {
		materializeFormState(c)
	}
}

// installFrames defines contentWindow / contentDocument on the iframe
// prototype, and the top-level window's frameElement and length.
func (s *jswaniSession) installFrames() {
	vm := s.vm
	global := vm.GlobalObject()
	isFrame := func(n *dom.Node) bool { return n != nil && (n.Tag == "iframe" || n.Tag == "frame") }
	define := func(proto *jswani.Object) {
		proto.DefineAccessorProperty("contentWindow", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			n := s.b.nodeOf(call.This)
			if !isFrame(n) {
				return jswani.Undefined()
			}
			// An iframe in a document without a browsing
			// context (a detached document) has no nested
			// browsing context: its contentWindow is null
			// (Issue #866).
			if s.b.noBrowse[s.b.ownerDocOf(n)] {
				return jswani.Null()
			}
			return s.frameFor(n).win.Val()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
		proto.DefineAccessorProperty("contentDocument", vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			n := s.b.nodeOf(call.This)
			if !isFrame(n) {
				return jswani.Undefined()
			}
			if s.b.noBrowse[s.b.ownerDocOf(n)] {
				return jswani.Null()
			}
			return s.frameFor(n).doc.Val()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
	// The interface table has no separate name for <frame>, so only
	// HTMLIFrameElement gets the accessors.
	if ctor, ok := vm.Get("HTMLIFrameElement").AsObject(); ok {
		if proto, ok := ctor.Get("prototype").AsObject(); ok {
			define(proto)
		}
	}

	global.Set("frameElement", jswani.Null())
	global.DefineAccessorProperty("length", vm.ToValue(func() int {
		count := 0
		var walk func(n *dom.Node)
		walk = func(n *dom.Node) {
			if isFrame(n) {
				count++
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(s.b.root)
		return count
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// Indexed access to the window's frames (frames[0] and
	// friends), in document order (Issue #876).
	for i := 0; i < maxInitialFrames; i++ {
		idx := i
		global.DefineAccessorProperty(strconv.Itoa(idx), vm.ToValue(func() jswani.Value {
			frames := framesIn(s.b.root)
			if idx >= len(frames) {
				return jswani.Undefined()
			}
			return s.frameFor(frames[idx]).win.Val()
		}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	}
}

// route returns the sub-session that owns node n, by the root of the
// tree n belongs to, or nil when n belongs to this session's own
// tree. Host calls carrying a node of a frame's tree are handed to
// the owning session, so the host only ever talks to the top
// session (Issue #819). The check recurses: a node of a nested
// frame routes to the direct sub-session, which routes it deeper.
func (s *jswaniSession) route(n *dom.Node) *jswaniSession {
	if n == nil {
		return nil
	}
	root := dom.RootOf(n)
	if root == nil || root == s.b.root {
		return nil
	}
	for _, sub := range s.subs() {
		if sub.b.root == root || sub.route(n) != nil {
			return sub
		}
	}
	return nil
}

// frameSession returns the sub-session running el's frame document,
// or nil when the frame has no live session.
func (s *jswaniSession) frameSession(el *dom.Node) sessionImpl {
	// No loop round trip: this is called from layout hooks running
	// on other sessions' loops, where waiting for this session's
	// loop could deadlock (Issue #819). The map read is safe under
	// framesMu; fr.sub is set once, before the frame can be laid
	// out.
	s.framesMu.Lock()
	var sub *jswaniSession
	if fr := s.frames[el]; fr != nil {
		sub = fr.sub
	}
	s.framesMu.Unlock()
	if sub != nil {
		return sub
	}
	// The element may belong to a nested frame's document: search
	// the sub-sessions recursively (Issue #819).
	for _, child := range s.subs() {
		if found := child.frameSession(el); found != nil {
			return found
		}
	}
	return nil
}

// inFrame reports whether n belongs to a frame's tree under this
// session (at any depth).
func (s *jswaniSession) inFrame(n *dom.Node) bool {
	return s.route(n) != nil
}

// cloneTree deep-copies a document tree for serialization: the copy
// shares the live form-state pointers (read-only here) but owns its
// nodes and attribute maps, so folding form state into it and
// serializing it never mutates the live tree.
func cloneTree(n, parent *dom.Node) *dom.Node {
	c := &dom.Node{
		Tag: n.Tag, Text: n.Text, Parent: parent, NS: n.NS, Prefix: n.Prefix,
		FormValue: n.FormValue, FormChecked: n.FormChecked, FormSelected: n.FormSelected,
	}
	if n.AttrNS != nil {
		c.AttrNS = make(map[string]dom.AttrNSInfo, len(n.AttrNS))
		for k, v := range n.AttrNS {
			c.AttrNS[k] = v
		}
	}
	if n.Attr != nil {
		c.Attr = make(map[string]string, len(n.Attr))
		for k, v := range n.Attr {
			c.Attr[k] = v
		}
	}
	c.AttrOrder = append(c.AttrOrder, n.AttrOrder...)
	for _, ch := range n.Children {
		c.Children = append(c.Children, cloneTree(ch, c))
	}
	return c
}
