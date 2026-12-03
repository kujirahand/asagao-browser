// Package scripting is the boundary between the browser and a JavaScript
// engine.
//
// Without a build tag the engine is always disabled. The build tag is
// asagao_js rather than js because js collides with GOOS=js (wasm). With
// asagao_js, a goja-backed engine is used.
//
// Scripts see a read-only document (J-2): getElementById, querySelector,
// querySelectorAll, body, documentElement, title, and element objects with
// tagName, id, textContent, getAttribute and hasAttribute. Selectors are
// the subset internal/css understands (tag, .class, #id, descendant, and
// comma lists).
//
// Limitation: dom.Node keeps attributes in a map, so their order is not
// preserved. Any API that enumerates attributes (attributes,
// getAttributeNames) would have an undefined order; none is provided.
package scripting

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/bookmarks"
	"github.com/kujirahand/asagao-browser/internal/dom"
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
	ref int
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
	eval(source, name string) (string, bool, error)
	dispatchClick(n *dom.Node) (ran, prevented bool)
	dispatchSubmit(n *dom.Node) bool
	dispatchEvent(typ string, n *dom.Node) (ran, prevented bool)
	dispatchToggle(n *dom.Node, wasOpen bool)
	close()
	setOnJobDone(f func())
	setOnNavigate(f func(url string, replace, reload bool))
	setOnSameDocNavigate(f func(SameDocNavigation))
	traverseHistory(delta int) bool
	setHTTPClient(c *http.Client)
	setBaseDir(dir string)
	setGeometry(func(*dom.Node) Geometry)
	sync(fn func())
	jobsDone() int64
}

// Geometry holds element dimensions in CSS pixels.
type Geometry struct {
	X, Y, Width, Height       float64
	ClientWidth, ClientHeight float64
}

// SetGeometry installs a layout callback that runs on the JavaScript loop.
func (s *Session) SetGeometry(f func(*dom.Node) Geometry) { s.impl.setGeometry(f) }

// Session is a page's script environment (J-4). With scripting enabled it
// keeps one JS runtime alive for the life of the page, owned by a
// dedicated event-loop goroutine: every piece of JS (initial scripts,
// timer callbacks, event listeners) runs there as a job, one at a time.
// Without the asagao_js tag every method does nothing and the Dispatch
// methods return false.
//
// Supported: setTimeout / clearTimeout, addEventListener /
// removeEventListener for "click" and "submit" on elements, document
// and window (window also receives "load", the document
// "DOMContentLoaded", after the initial scripts), DOM queries and
// mutation (getElementById, querySelector(All), getElementsByTagName,
// createElement, appendChild, ...), innerHTML (get and set; the
// setter parses a fragment in the element's context), the DOM
// interface constructors (HTMLElement, HTMLScriptElement, ...)
// for instanceof checks, dynamically inserted scripts (inline
// ones run at once, external ones are fetched and run), location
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

// Run executes scripts in order as one job and waits for it to finish. An
// exception is reported to log and the next script runs; an interrupt
// (time or memory limit) skips the rest. The document is resynced when it
// ends.
func (s *Session) Run(scripts []Script) { s.impl.run(scripts) }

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

// DispatchToggle fires a toggle event at n, a details or dialog the host
// itself toggled (for example a summary click in the viewer), carrying
// oldState and newState derived from wasOpen, the state before the
// change. Unlike the Dispatch methods above it does not wait: the host
// has already applied the change.
func (s *Session) DispatchToggle(n *dom.Node, wasOpen bool) {
	s.impl.dispatchToggle(n, wasOpen)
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

// JobsDone returns how many jobs have finished. It only ever increases,
// so the host can notice jobs it has not yet reacted to (for example a
// redraw it coalesced away) by comparing against a value it remembered.
func (s *Session) JobsDone() int64 { return s.impl.jobsDone() }

// New returns the Engine selected by the build tags.
func New() Engine {
	return newEngine()
}

// Collect returns the runnable scripts of doc in document order. resolve
// maps a src value to the script's code; a script whose code cannot be
// obtained is skipped. It works with or without the build tag.
//
// With a type attribute, only JavaScript MIME types (and the empty string)
// are run. type="module" is not supported at this stage and is skipped.
func Collect(doc *dom.Document, resolve func(src string) (string, bool)) []Script {
	var out []Script
	for idx, s := range doc.Scripts {
		if s.HasType && !isJavaScriptType(s.Type) {
			continue
		}
		if s.Src != "" {
			code, ok := resolve(s.Src)
			if !ok {
				continue
			}
			out = append(out, Script{Source: code, Name: s.Src, ref: idx + 1})
			continue
		}
		out = append(out, Script{Source: s.Text, Name: "inline", ref: idx + 1})
	}
	return out
}

// IsJavaScriptType reports whether a script type attribute names a
// JavaScript MIME type (or is empty). Other types, including "module",
// are not run. Fetchers use the same predicate so they never download a
// script that would not run.
func IsJavaScriptType(t string) bool {
	return isJavaScriptType(t)
}

func isJavaScriptType(t string) bool {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "", "text/javascript", "application/javascript",
		"text/ecmascript", "application/ecmascript":
		return true
	}
	return false
}
