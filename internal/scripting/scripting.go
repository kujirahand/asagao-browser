// Package scripting is the boundary between the browser and a JavaScript
// engine.
//
// Without a build tag the engine is always disabled. The build tag is
// asagao_js rather than js because js collides with GOOS=js (wasm). With
// asagao_js, a jswani-backed engine is used.
//
// Scripts see a read-only document (J-2): getElementById, querySelector,
// querySelectorAll, body, documentElement, title, and element objects with
// tagName, id, textContent, getAttribute and hasAttribute. Selectors are
// the subset internal/css understands (tag, .class, #id, descendant, and
// comma lists).
//
// Limitation: dom.Node keeps attributes in a map, so their source order
// is not preserved. The APIs that enumerate attributes (attributes,
// getAttributeNames) therefore return them in deterministic name order
// instead.
package scripting

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/bookmarks"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/form"
	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// Script is one piece of code to run.
type Script struct {
	// Source is the code.
	Source string
	// Name identifies the script in error messages: the src URL, or
	// "inline" for an inline script.
	Name string
	// ref is 1 + the index in dom.Document.Scripts, or 0 when unknown.
	// It lets the engine set document.currentScript.
	ref    int
	module bool
}

// SameDocNavigation describes a same-document history change. Delta == 0
// with Replace false is a new entry, Delta == 0 with Replace true rewrites
// the current entry, and Delta != 0 is a traversal by Delta. URL is the
// resulting URL.
type SameDocNavigation struct {
	URL     string
	Replace bool
	Delta   int
}

// Engine is the interface the rest of the browser uses to run scripts.
type Engine interface {
	// Enabled reports whether scripts can actually run.
	Enabled() bool
	// Run executes scripts in order in one shared environment. log receives
	// console output and errors; level is "log", "info", "warn" or "error".
	// doc is exposed to the scripts as document (read-only).
	Run(doc *dom.Document, scripts []Script, log func(level, text string))
}

// sessionImpl is the build-tag-selected implementation behind Session.
type sessionImpl interface {
	run(scripts []Script)
	runContext(ctx context.Context, scripts []Script)
	eval(source, name string) (string, bool, error)
	evalBool(source, name string) (bool, error)
	dispatchClick(n *dom.Node) (ran, prevented bool)
	dispatchSubmit(n *dom.Node) bool
	dispatchEvent(typ string, n *dom.Node) (ran, prevented bool)
	dispatchMouse(typ string, n *dom.Node, d MouseData) (ran, prevented bool)
	dispatchKey(typ string, n *dom.Node, d KeyData) (ran, prevented bool)
	focusElement(n *dom.Node) bool
	blurElement(n *dom.Node)
	focusedElement() *dom.Node
	setControlValue(n *dom.Node, value string, fireInput, fireChange bool)
	setEditableText(n *dom.Node, value string)
	dispatchToggle(n *dom.Node, wasOpen bool)
	requestCloseDialog(n *dom.Node) bool
	close()
	setOnJobDone(f func())
	setOnNavigate(f func(url string, replace, reload bool))
	setOnSubmitForm(f func(form, submitter *dom.Node))
	setOnSameDocNavigate(f func(SameDocNavigation))
	setDialogHandler(h DialogHandler)
	setHostWait(f func(done <-chan struct{}))
	traverseHistory(delta int) bool
	setHTTPClient(c *http.Client)
	setBaseDir(dir string)
	setGeometry(func(*dom.Node) Geometry)
	setViewport(width, height float64)
	setReferrer(u string)
	setUserAgent(u string)
	setLanguages(langs []string)
	setClipboard(func(ClipboardRequest) bool)
	sync(fn func())
	republishFrames()
	document() *dom.Document
	inFrame(n *dom.Node) bool
	frameSession(el *dom.Node) sessionImpl
	jobsDone() int64
	dirtyJobs() int64
	mutatingJobs() int64
	busy() bool
	interrupt()
	jobLimitEvents() []JobLimitEvent
}

// ClipboardTextLimit bounds clipboard text transferred to or from page scripts.
const ClipboardTextLimit = 1 << 20

// ClipboardRequest is a clipboard operation queued by an active page.
// Complete must be called from outside the script job. It is safe to call
// once the session has been closed; no JavaScript will run in that case.
type ClipboardRequest struct {
	Read     bool
	Text     string
	Complete func(text string, err error)
}

// SetClipboard lets a native viewer queue clipboard requests for this page.
// The handler must not block or access the clipboard itself on the JS loop.
func (s *Session) SetClipboard(f func(ClipboardRequest) bool) { s.impl.setClipboard(f) }

// Geometry holds element dimensions in CSS pixels.
type Geometry struct {
	X, Y, Width, Height       float64
	ClientWidth, ClientHeight float64
	HasBox                    bool
}

// SetGeometry installs a layout callback that runs on the JavaScript loop.
func (s *Session) SetGeometry(f func(*dom.Node) Geometry) { s.impl.setGeometry(f) }

// SetViewport sets the viewport size in CSS pixels that scripts see as
// window.innerWidth / innerHeight and screen.width / height (Issue #347).
// The default is 1024×768. When the size changes after the initial
// scripts were queued, a "resize" event fires on window. Sizes of zero
// or less are ignored.
func (s *Session) SetViewport(width, height float64) { s.impl.setViewport(width, height) }

// SetReferrer sets the URL scripts see as document.referrer: the page
// that navigated to this document, or "" when there was none (a direct
// load). The host sets it right after creating the session, before the
// initial scripts run (Issue #372).
func (s *Session) SetReferrer(u string) { s.impl.setReferrer(u) }

// SetUserAgent sets the User-Agent scripts see as navigator.userAgent
// and the value the session's own requests (fetch, XMLHttpRequest,
// dynamically loaded scripts, EventSource, WebSocket) send in their
// User-Agent header (Issue #393). The host sets it right after creating
// the session, before the initial scripts run. An empty string restores
// DefaultUserAgent. The value is assumed to have passed
// ValidateUserAgent; the host validates user configuration before
// calling this.
func (s *Session) SetUserAgent(u string) { s.impl.setUserAgent(u) }

// SetLanguages sets the language preference list scripts see as
// navigator.languages (its first entry is navigator.language) and the
// Accept-Language header the session's own requests send by default
// (Issue #458). The host sets it right after creating the session,
// before the initial scripts run. An empty list restores the default
// resolved from the environment (DefaultLanguages).
func (s *Session) SetLanguages(langs []string) { s.impl.setLanguages(langs) }

// Session is a page's script environment (J-4). With scripting enabled it
// keeps one JS runtime alive for the life of the page, owned by a
// dedicated event-loop goroutine: every piece of JS (initial scripts,
// timer callbacks, event listeners) runs there as a job, one at a time.
// Without the asagao_js tag every method does nothing and the Dispatch
// methods return false.
//
// Supported: setTimeout / clearTimeout, addEventListener /
// removeEventListener (with capture and once options) on elements,
// document and window (window also receives "load", the document
// "DOMContentLoaded", after the initial scripts), the event
// constructors (Event, CustomEvent, UIEvent, MouseEvent,
// KeyboardEvent, FocusEvent, InputEvent) and dispatchEvent, click(),
// focus() and blur() with document.activeElement (Issue #286),
// DOM queries and
// mutation (getElementById, querySelector(All), getElementsByTagName,
// createElement, appendChild, ...), innerHTML (get and set; the
// setter parses a fragment in the element's context), the DOM
// interface constructors (HTMLElement, HTMLScriptElement, ...)
// for instanceof checks, dynamically inserted scripts (inline
// ones run at once, external ones are fetched and run), load / error
// events on dynamically inserted stylesheet links, location
// (window.location, document.location) and document.URL
// (dynamically updated by history and location.hash; assign / replace /
// href assignment / reload are reported through SetOnNavigate), history
// (pushState / replaceState / back / forward / go / state),
// navigator (read-only), performance,
// localStorage / sessionStorage, document.cookie / cookieStore,
// caches (CacheStorage / Cache, in-memory), indexedDB
// (in-memory IDBFactory / IDBDatabase / IDBTransaction /
// IDBObjectStore / IDBIndex / IDBCursor / IDBKeyRange),
// XMLHttpRequest, fetch (with Headers / Request / Response /
// FormData / AbortController / AbortSignal, text / json /
// arrayBuffer / blob / formData / body ReadableStream / clone),
// EventSource (SSE), WebSocket (only in builds with the asagao_websocket
// tag; no compression), TextEncoder / TextDecoder, Blob / File / FileReader,
// Streams API (ReadableStream / WritableStream / TransformStream),
// atob / btoa / structuredClone, setTimeout / setInterval,
// queueMicrotask / requestAnimationFrame / requestIdleCallback, and the
// basic Web Crypto surface (crypto with getRandomValues,
// randomUUID and subtle.digest; the rest of SubtleCrypto is
// not implemented), and Canvas 2D stage 1 (canvas.getContext("2d"),
// toDataURL, ImageData; the bitmap is drawn by layout as an image, see
// dom.CanvasBitmapAttr).
//
// The loop mutates the DOM from its own goroutine, so a host must not read
// the tree (to lay it out, say) while a job may be running; SetOnJobDone
// is the signal that a job just finished. Run, Dispatch* and Close must
// not be called from inside a job or from the SetOnJobDone callback: they
// wait for the loop and would deadlock.
type Session struct {
	impl sessionImpl
}

// NewSession returns a Session for doc. pageURL is the document URL that
// scripts see as location and document.URL; nil means about:blank. store
// backs localStorage and sessionStorage (nil keeps both in memory only).
// log receives console output and errors; level is "log", "info", "warn" or
// "error". The caller must call Close when the page goes away.
func NewSession(doc *dom.Document, pageURL *url.URL, store *webstorage.Store, log func(level, text string)) *Session {
	return &Session{impl: newSession(doc, pageURL, store, log)}
}

// BookmarksProvider is the host-supplied backing store behind the
// privileged window.asagao.bookmarks API (Issue #238). The method set
// matches internal/bookmarks.Store. A provider is only ever handed to
// the session of the browser's internal bookmarks page: ordinary web
// pages get a plain NewSession and never see window.asagao.
type BookmarksProvider interface {
	List() []bookmarks.Entry
	Add(title, url string) (bool, error)
	Remove(url string) (bool, error)
	Update(url, title string) (bool, error)
	Edit(oldURL, newURL, title string) (bool, error)
	Contains(url string) bool
}

// NewSessionWithBookmarks is NewSession for the internal bookmarks
// page: its scripts can use window.asagao.bookmarks, backed by bm.
// A nil bm behaves exactly like NewSession.
func NewSessionWithBookmarks(doc *dom.Document, pageURL *url.URL, store *webstorage.Store, log func(level, text string), bm BookmarksProvider) *Session {
	return &Session{impl: newSessionBookmarks(doc, pageURL, store, log, bm)}
}

// JobLimitEvent records one firing of a job's resource limits: the
// session's watchdog interrupted (or tried to interrupt) a job for
// running past its wall-clock budget or growing the heap past its
// memory budget. Kind is "time" or "memory"; Stage is the time
// watchdog stage reached (1 = catchable interrupt delivered, 2 =
// grace expired, 3 = cleanup abandoned; 0 for memory, which is never
// staged); Job is the name of the job that was running (a script
// name, a timer or task kind, "other" for unnamed jobs, "" when the
// job kind has no name). The firings are also written to the session
// log as text; this is their structured form, for hosts that judge
// a job's output — a result produced while a limit fired is the
// limit's artifact, not the script's verdict (Issue #888).
type JobLimitEvent struct {
	Kind  string
	Stage int
	Job   string
}

// JobLimitEvents returns the job-limit firings recorded by this
// session (and its frame sub-sessions) so far, in firing order.
func (s *Session) JobLimitEvents() []JobLimitEvent { return s.impl.jobLimitEvents() }

// Run executes scripts in order as one job and waits for it to finish. An
// exception is reported to log and the next script runs; an interrupt
// (time or memory limit) skips the rest. The document is resynced when it
// ends.
func (s *Session) Run(scripts []Script) { s.impl.run(scripts) }

// RunContext is Run bounded by ctx: when ctx is cancelled or its deadline
// expires, the currently running initial script is interrupted and any
// remaining initial scripts are skipped (Issue #706).
func (s *Session) RunContext(ctx context.Context, scripts []Script) { s.impl.runContext(ctx, scripts) }

// ErrScriptingDisabled is returned by Eval in a build without the
// asagao_js tag: there is no JavaScript engine to run the code on.
var ErrScriptingDisabled = errors.New("scripting is disabled")

// Eval runs source as one job on the session's event loop and waits for
// it to finish, like a script the page itself loaded later. name
// identifies the code in error messages (a file name, or a label such
// as "-script #1"). It returns the completion value stringified and
// whether the code produced a value at all (undefined produces none).
// A JavaScript exception is returned as an error; the document is
// resynced either way, and timers or fetches the code started keep
// running as ordinary jobs the host can wait for with JobsDone.
func (s *Session) Eval(source, name string) (string, bool, error) {
	return s.impl.eval(source, name)
}

// EvalBool runs source as one job on the session's event loop, like Eval,
// and returns the JavaScript truthiness (ToBoolean) of its completion
// value.
func (s *Session) EvalBool(source, name string) (bool, error) {
	return s.impl.evalBool(source, name)
}

// DispatchClick fires a click event at n, propagating to its ancestors and
// then document, and waits for it to finish. It reports whether any
// listener ran, and whether one called preventDefault.
func (s *Session) DispatchClick(n *dom.Node) (ran, prevented bool) {
	return s.impl.dispatchClick(n)
}

// DispatchSubmit fires a submit event at n (normally a form) and waits for
// it to finish. It reports whether a listener called preventDefault.
func (s *Session) DispatchSubmit(n *dom.Node) bool { return s.impl.dispatchSubmit(n) }

// DispatchEvent fires a plain event of type typ (such as "input" or
// "change") at n, propagating to its ancestors and then document, and waits
// for it to finish. It reports whether any listener ran, and whether one
// called preventDefault.
func (s *Session) DispatchEvent(typ string, n *dom.Node) (ran, prevented bool) {
	return s.impl.dispatchEvent(typ, n)
}

// MouseData carries the detail properties of a mouse event the host
// dispatches (Issue #286): coordinates in CSS pixels relative to the
// page origin, the button that changed (0 = primary, 1 = middle,
// 2 = secondary; -1 for a plain move), the buttons currently held,
// the modifier keys, and the click count for click / dblclick.
type MouseData struct {
	ClientX, ClientY float64
	// OffsetX / OffsetY are the coordinates relative to the
	// target element's top-left corner, as MouseEvent.offsetX /
	// offsetY report them. A host that hit-tests (the viewer)
	// fills them in; other hosts leave them zero.
	OffsetX, OffsetY       float64
	ScreenX, ScreenY       float64
	Button                 int
	Buttons                int
	Ctrl, Alt, Shift, Meta bool
	Detail                 int
}

// KeyData carries the detail properties of a keyboard event the host
// dispatches (Issue #286): the key value ("a", "Enter", "ArrowLeft",
// ...), the physical code ("KeyA", "Enter", ...), modifier keys, and
// whether the event is an auto-repeat.
type KeyData struct {
	Key, Code              string
	Ctrl, Alt, Shift, Meta bool
	Repeat                 bool
}

// DispatchMouse fires a mouse event of type typ ("mousedown",
// "mouseup", "click", "mousemove", "mouseover", "mouseout", ...) at n
// with the detail properties of d, propagating like a real mouse
// event, and waits for it to finish. It reports whether any listener
// ran, and whether one called preventDefault.
func (s *Session) DispatchMouse(typ string, n *dom.Node, d MouseData) (ran, prevented bool) {
	return s.impl.dispatchMouse(typ, n, d)
}

// DispatchKey fires a keyboard event of type typ ("keydown" or
// "keyup") at n with the detail properties of d, propagating to its
// ancestors and then document and window, and waits for it to finish.
// It reports whether any listener ran, and whether one called
// preventDefault.
func (s *Session) DispatchKey(typ string, n *dom.Node, d KeyData) (ran, prevented bool) {
	return s.impl.dispatchKey(typ, n, d)
}

// FocusElement moves script focus to n as element.focus() would: the
// previously focused element receives blur and focusout, n receives
// focus and focusin, and document.activeElement follows. It reports
// whether focus actually moved (it does not move to a disabled or
// non-focusable element, or to the element already focused).
func (s *Session) FocusElement(n *dom.Node) bool { return s.impl.focusElement(n) }

// BlurElement removes script focus from n if n is the focused
// element, firing blur and focusout, as element.blur() would.
func (s *Session) BlurElement(n *dom.Node) { s.impl.blurElement(n) }

// FocusedElement returns the element that currently holds script
// focus, or nil when no element does (document.activeElement is the
// body then).
func (s *Session) FocusedElement() *dom.Node { return s.impl.focusedElement() }

// SetControlValue records a host-side edit of a text control (the
// viewer's editor widgets, a select choice): the value becomes the
// control's live value (form.ControlValue), then an "input" event
// fires when fireInput is set and a "change" event when fireChange
// is set, both at n. Setting the value from a script through the
// value property fires no events, as in browsers; this method is
// the host's user-edit path.
func (s *Session) SetControlValue(n *dom.Node, value string, fireInput, fireChange bool) {
	s.impl.setControlValue(n, value, fireInput, fireChange)
}

// SetEditableText applies a native editor's edit and dispatches input after
// updating the editable element's children.
func (s *Session) SetEditableText(n *dom.Node, value string) {
	s.impl.setEditableText(n, value)
}

// IsFocusable reports whether n can take script focus: a non-disabled
// button, input (other than type=hidden), select or textarea, a link
// with an href, or any element with a tabindex attribute. Disabled
// follows form.Disabled, so a control inside a disabled fieldset is
// not focusable either.
func IsFocusable(n *dom.Node) bool {
	if n == nil || n.IsText() {
		return false
	}
	if dom.PlaintextEditingHost(n) {
		return true
	}
	switch n.Tag {
	case "input":
		if strings.EqualFold(strings.TrimSpace(n.Attr["type"]), "hidden") {
			return false
		}
		return !form.Disabled(n)
	case "select", "textarea", "button":
		return !form.Disabled(n)
	}
	if _, ok := n.Attr["tabindex"]; ok {
		// The disabled attribute has no effect on elements that
		// are not form controls; tabindex alone makes them
		// focusable.
		return true
	}
	switch n.Tag {
	case "a", "area":
		_, ok := n.Attr["href"]
		return ok
	}
	return false
}

// DispatchToggle fires a toggle event at n, a details or dialog the host
// itself toggled (for example a summary click in the viewer), carrying
// oldState and newState derived from wasOpen, the state before the
// change. Unlike the Dispatch methods above it does not wait: the host
// has already applied the change.
func (s *Session) DispatchToggle(n *dom.Node, wasOpen bool) {
	s.impl.dispatchToggle(n, wasOpen)
}

// RequestCloseDialog asks the open dialog n to close, as the Escape key
// does: it fires a cancelable cancel event and, unless a listener
// prevented it, closes the dialog (clearing its modal state and firing
// close). It waits for the event and reports whether the dialog closed.
func (s *Session) RequestCloseDialog(n *dom.Node) bool {
	return s.impl.requestCloseDialog(n)
}

// Close stops the loop and discards all timers; a timer that has not yet
// fired never will. It may be called any number of times. Afterwards the
// Dispatch methods return false immediately.
func (s *Session) Close() { s.impl.close() }

// SetOnJobDone registers f to be called from the loop goroutine after each
// job (initial scripts, a timer, an event) finishes, so the host can
// schedule a redraw. f runs on the loop goroutine; calling back into the
// Session from it is safe (the call runs inline instead of queueing).
func (s *Session) SetOnJobDone(f func()) { s.impl.setOnJobDone(f) }

// SetOnNavigate registers f to be called when a script requests a full
// document navigation (location.assign, location.replace, assigning
// location.href or window.location, location.reload). url is the
// resolved absolute URL and replace is true for replace and reload.
// reload is true only for location.reload(); the host should bypass or
// revalidate its HTTP cache for such a load (the viewer uses CacheReload).
// f is normally called from the loop goroutine, but a navigation
// requested before f is registered (by an initial script, say) is
// delivered by the goroutine that registers f. f must therefore be
// safe to call from any goroutine; it must not call back into the
// Session and should hand the request to the host (for example via a
// channel). Registering a new handler replaces the previous one.
func (s *Session) SetOnNavigate(f func(url string, replace, reload bool)) { s.impl.setOnNavigate(f) }

// SetOnSubmitForm registers f to be called when a script submits a form
// with form.submit() or form.requestSubmit(). f is called from the loop
// goroutine; it must not call back into the Session and should hand the
// request to the host (for example via a channel). submitter is non-nil
// only for requestSubmit(submitter). The submit event has already been
// dispatched for requestSubmit (and f is not called when a handler
// cancels it); form.submit() dispatches no submit event. A submission
// requested before f is registered is kept (the latest one) and delivered
// when f is registered. Registering a new handler
// replaces the previous one.
func (s *Session) SetOnSubmitForm(f func(form, submitter *dom.Node)) { s.impl.setOnSubmitForm(f) }

// SetDialogHandler registers h to handle the dialogs a script requests
// with alert, confirm and prompt (Issue #308). h is called from the loop
// goroutine and blocks the script until it returns, exactly like a modal
// dialog blocks a real browser; it must therefore hand the request to the
// host's UI and wait for the user's answer without calling back into the
// Session. Registering nil restores the default behaviour: alert is only
// written to the session log, confirm returns false and prompt returns
// null. Registering a new handler replaces the previous one.
func (s *Session) SetDialogHandler(h DialogHandler) { s.impl.setDialogHandler(h) }

// SetHostWait registers how the calling goroutine, the host's UI
// goroutine, waits for the session (Issue #1004). Calls it makes from then
// on that wait for the loop (Sync, Close, SetViewport, the Dispatch
// methods, ...) call f instead of just blocking. f must return once done is
// closed; until then it can answer a dialog the script opened, which would
// otherwise wait for the UI goroutine while that waits for the script. f
// must not call back into the Session or touch state the waiting call
// shares with the script. Other goroutines are not affected. Registering
// nil restores plain blocking.
func (s *Session) SetHostWait(f func(done <-chan struct{})) { s.impl.setHostWait(f) }

// SetOnSameDocNavigate registers f to be called when a script changes the
// current document's history through a fragment navigation, pushState,
// replaceState, back, forward, or go. Notifications that happen before f
// is registered are queued and delivered in order by the goroutine that
// registers f. f must therefore be safe to call from any goroutine; it
// must not call back into the Session and should hand the request to the
// host (for example via a channel). Registering a new handler replaces the
// previous one.
func (s *Session) SetOnSameDocNavigate(f func(SameDocNavigation)) {
	s.impl.setOnSameDocNavigate(f)
}

// TraverseHistory performs a host-driven same-document history traversal.
// It does not call the SetOnSameDocNavigate handler because the host initiated
// the traversal and updates its own history model. It returns false when the
// target is out of range or scripting is disabled.
func (s *Session) TraverseHistory(delta int) bool { return s.impl.traverseHistory(delta) }

// SetHTTPClient sets the HTTP client used by XMLHttpRequest in this session.
// A nil client falls back to a default client with a 30s timeout.
func (s *Session) SetHTTPClient(c *http.Client) { s.impl.setHTTPClient(c) }

// SetBaseDir sets the directory that local image files are read from when
// a script draws an <img> element onto a canvas (drawImage). Files outside
// it are refused. With no directory set only data: URIs can be drawn.
func (s *Session) SetBaseDir(dir string) { s.impl.setBaseDir(dir) }

// Sync runs fn on the event-loop goroutine and waits for it, so host code
// that reads the DOM (layout, above all) never races a job mutating it.
// Called from the loop goroutine itself, fn runs inline.
func (s *Session) Sync(fn func()) { s.impl.sync(fn) }

// RepublishFrames refreshes what layout draws for the frames whose
// documents this session ran (Issue #817): later frame jobs may have
// changed those documents since their initial run.
func (s *Session) RepublishFrames() { s.impl.republishFrames() }

// Document returns the session's parsed document.
func (s *Session) Document() *dom.Document { return s.impl.document() }

// InFrame reports whether n belongs to the tree of a frame document
// this session runs (Issue #819). Hosts use it to keep a frame's own
// form submissions and navigations from being applied to the top
// page.
func (s *Session) InFrame(n *dom.Node) bool { return s.impl.inFrame(n) }

// FrameSession returns the sub-session running the document of the
// frame element el (Issue #817/#819), or nil when the frame has no
// live session (a srcdoc or local frame, or scripts are disabled).
func (s *Session) FrameSession(el *dom.Node) *Session {
	sub := s.impl.frameSession(el)
	if sub == nil {
		return nil
	}
	return &Session{impl: sub}
}

// JobsDone returns how many jobs have finished. It only ever increases,
// so the host can notice jobs it has not yet reacted to (for example a
// redraw it coalesced away) by comparing against a value it remembered.
func (s *Session) JobsDone() int64 { return s.impl.jobsDone() }

// DirtyJobs returns how many finished jobs did something that can
// change the rendering: script jobs in general, and host event
// dispatches in which a listener actually ran. A host dispatch no
// script listened to finishes as a job (JobsDone moves) but is not
// dirty, so a viewer watching DirtyJobs does not relayout for it.
func (s *Session) DirtyJobs() int64 { return s.impl.dirtyJobs() }

// MutatingJobs returns how many finished jobs changed the document (a DOM
// mutation, form state change or canvas redraw). It is what settle
// detection watches: a periodic timer that changes nothing does not move it.
func (s *Session) MutatingJobs() int64 { return s.impl.mutatingJobs() }

// Busy reports whether a script job is currently executing on the loop
// goroutine, queued tasks are waiting to run, or an asynchronous network
// request (fetch, XHR, a dynamic script or link, Cache.add) is still in
// flight whose completion job has not run yet. WaitSettleSession uses it
// to avoid mistaking a long-running job — or a page still waiting for a
// response that may change the document — for a quiet page (Issues #706
// and #835).
func (s *Session) Busy() bool { return s.impl.busy() }

// Interrupt aborts the script job currently executing on the loop
// goroutine, if any, without closing the session. Used when a settle
// wait times out so subsequent Sync or Close calls do not block waiting
// for a long-running job (Issue #706).
func (s *Session) Interrupt() { s.impl.interrupt() }

// New returns the Engine selected by the build tags.
func New() Engine {
	return newEngine()
}

// Collect returns the runnable scripts of doc. Classic scripts run first in
// document order, followed by module scripts and deferred external classic
// scripts in document order. DOMContentLoaded fires after the whole list,
// matching the HTML spec order. resolve maps a src value to the script's code;
// a script whose code cannot be obtained is skipped. It works with or without
// the build tag.
//
// Data blocks are skipped.
func Collect(doc *dom.Document, resolve func(src string) (string, bool)) []Script {
	var out, deferred []Script
	for idx, s := range doc.Scripts {
		_, fallback := s.Attr["nomodule"]
		if !IsPageScript(s.Type, fallback) {
			continue
		}
		sc := Script{Source: s.Text, Name: "inline", ref: idx + 1, module: isModuleType(s.Type)}
		if s.Src != "" {
			code, ok := resolve(s.Src)
			if !ok {
				continue
			}
			sc.Source, sc.Name = code, s.Src
		}
		_, hasDefer := s.Attr["defer"]
		if sc.module || (s.Src != "" && hasDefer) {
			deferred = append(deferred, sc)
		} else {
			out = append(out, sc)
		}
	}
	return append(out, deferred...)
}

// IsPageScript reports whether a document script should be loaded and run.
func IsPageScript(t string, noModule bool) bool {
	return isModuleType(t) || (!noModule && isJavaScriptType(t))
}

func isModuleType(t string) bool {
	return strings.EqualFold(strings.TrimSpace(t), "module")
}

func isJavaScriptType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", "text/javascript", "application/javascript",
		"text/ecmascript", "application/ecmascript":
		return true
	}
	return false
}
