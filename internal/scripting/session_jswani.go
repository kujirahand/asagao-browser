//go:build asagao_js

package scripting

import (
	"context"
	"errors"
	"fmt"
	"image"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kujirahand/jswani-go/jswani"

	"github.com/kujirahand/asagao-browser/internal/css"
	"github.com/kujirahand/asagao-browser/internal/dom"
	"github.com/kujirahand/asagao-browser/internal/loadprofile"
	"github.com/kujirahand/asagao-browser/internal/webstorage"
)

// jswaniSession is a Session implementation on jswani. One goroutine (loop)
// owns the runtime, the timers and the listener table; every other
// goroutine reaches them only by handing the loop a job. The fields below
// the "loop-owned" marker must not be touched from anywhere else.
type jswaniSession struct {
	doc        *dom.Document
	pageURL    *url.URL
	store      *webstorage.Store
	bookmarks  BookmarksProvider // nil except on the internal bookmarks page (Issue #238)
	log        func(level, text string)
	clk        clock
	perfOrigin time.Time

	// winHandlers holds the WindowEventHandlers slots by property
	// name (Issue #881); see windowHandlerSlot.
	winHandlers map[string]*windowHandlerSlot

	timeLimit time.Duration
	memLimit  uint64
	// heapAlloc reports the process live heap size the memory guard
	// measures against. It is a field so tests can substitute a
	// scripted heap and exercise the memory policy deterministically
	// (Issue #562); production sessions use readHeapAlloc.
	heapAlloc func() uint64
	// collectGC is the forced collection used by the memory guard
	// (production: runtime.GC; tests substitute a counter).
	collectGC func()
	// lastBaselineCollect is the UnixNano time of the last forced
	// baseline collection in guardDelta.
	lastBaselineCollect atomic.Int64

	jobs       chan func()
	quit       chan struct{}
	done       chan struct{}
	closeOnce  sync.Once
	ctx        context.Context
	cancelCtx  context.CancelFunc
	loopID     atomic.Int64
	jobsDoneN  atomic.Int64
	dirtyJobsN atomic.Int64
	mutJobsN   atomic.Int64

	// docMutations counts document changes (loop goroutine only);
	// docMutationsSeen is its value at the last finishJob.
	docMutations     int64
	docMutationsSeen int64

	activeJobs   atomic.Int32
	pendingTasks atomic.Int32
	// pendingNet counts asynchronous network requests (fetch, XHR,
	// dynamic scripts and links, Cache.add) that have started but
	// whose completion job has not run yet (Issue #835). While one is
	// in flight the session is busy: its completion may change the
	// document, so a settle wait must not finish without it.
	pendingNet    atomic.Int32
	interruptFlag atomic.Bool
	// closing is set by close before it interrupts the current job, so a
	// job that starts afterwards interrupts itself at once instead of
	// running until its own time limit (see runWithGuard).
	closing atomic.Bool
	// limitMu guards limitEvents, the structured record of job-limit
	// firings behind Session.JobLimitEvents (Issue #888). The loop
	// goroutine appends at job end in runWithGuard; host goroutines
	// read through jobLimitEvents.
	limitMu     sync.Mutex
	limitEvents []JobLimitEvent
	geometryMu  sync.Mutex

	cbMu         sync.Mutex
	onJobDone    func()
	onNavigate   func(string, bool, bool)
	onSubmitForm func(form, submitter *dom.Node)
	// pendingSubmit is the latest form submission a script requested
	// before the host registered onSubmitForm (guarded by cbMu).
	pendingSubmit *pendingSubmission
	// inRequestSubmit is set while requestSubmit dispatches the submit
	// event; it is only touched on the loop goroutine.
	inRequestSubmit bool
	dialogHandler   DialogHandler
	hostWait        *hostWait // guarded by cbMu; see setHostWait
	// curGuard is the time/memory guard of the job currently running
	// on the loop goroutine, or nil between jobs. A modal dialog
	// (Issue #308) pauses it while the user answers: waiting for a
	// human must not eat the script's execution budget.
	guardMu  sync.Mutex
	curGuard *guardState
	// guardBaseline is the heap size guardDelta measured when the most
	// recent job started; memoryLimitStopsLoad judges an interrupted
	// script against it. Only touched on the loop goroutine.
	guardBaseline  uint64
	pendingNav     *pendingNavigation
	onSameDoc      func(SameDocNavigation)
	pendingSameDoc []SameDocNavigation
	sameDocMu      sync.Mutex
	httpMu         sync.Mutex
	httpClient     *http.Client

	// loop-owned
	vm              *jswani.Runtime
	stringify       jswani.Callable
	clipboard       func(ClipboardRequest) bool
	clipboardActive bool // scoped to one trusted host input, consumed on use
	// jobDirty records whether the job currently finishing did
	// something renderable; finishJob folds it into dirtyJobsN.
	jobDirty bool
	// microtasks holds queueMicrotask callbacks waiting for the next
	// microtask checkpoint (drainMicrotasks). It is deliberately NOT
	// implemented on top of Promise: see installScheduling.
	microtasks []jswani.Callable
	// tasks holds queued tasks (currently MessagePort deliveries) that
	// the event loop runs one at a time, each as its own job, so a task
	// boundary exists between deliveries (Issue #569). Loop-owned.
	tasks []queuedTask
	// togglePending maps a details element to the open state it had
	// before the first change whose toggle event has not been delivered
	// yet (queueToggle).
	togglePending map[*dom.Node]bool
	// curEvent is the event currently being dispatched, exposed as
	// window.event (zero between dispatches); eventReplaced and
	// eventReplacedVal hold the value a script assigned to
	// window.event, which then shadows curEvent for good, as the
	// [Replaceable] attribute does in browsers (Issue #881).
	curEvent         jswani.Value
	eventReplaced    bool
	eventReplacedVal jswani.Value
	curURL           *url.URL
	// referrer is the URL of the document that navigated to this one,
	// exposed as document.referrer; "" for a direct load (Issue #372).
	referrer string
	// domain is the value document.domain was set to; "" means it is
	// still the host name. Loop-owned.
	domain string
	// userAgent is the session's User-Agent as set by the host with
	// SetUserAgent; "" means DefaultUserAgent (Issue #393). The host
	// sets it once, right after the session is created. It is guarded
	// by uaMu rather than owned by the loop because some requests are
	// sent from helper goroutines (dynamic scripts, EventSource).
	uaMu      sync.Mutex
	userAgent string
	// langs is the host-configured language list (SetLanguages); nil
	// means DefaultLanguages (Issue #458). Guarded by uaMu like
	// userAgent.
	langs []string
	// defLangs memoizes DefaultLanguages for this session: resolving
	// the default can shell out to the OS on macOS, so it must not
	// happen on every navigator read or request. Guarded by uaMu.
	defLangs     []string
	hashNav      func(u *url.URL) // set by installHistory: push a history entry for a fragment change
	hashReplace  func(u *url.URL) // set by installHistory: replace the current history entry's URL
	histTraverse func(delta int, notify bool) bool
	cookies      *jsCookieStore
	respData     map[*jswani.Object]xhrResult
	blobs        map[*jswani.Object]*blobData
	blobProto    *jswani.Object
	fileProto    *jswani.Object
	readStreams  map[*jswani.Object]*readableStreamState
	writeStreams map[*jswani.Object]*writableStreamState
	rsProto      *jswani.Object
	wsProto      *jswani.Object
	mqls         []*mediaQueryList
	mqlProto     *jswani.Object
	mutObservers []*mutationObserver
	mutProto     *jswani.Object
	// mutPending is the pending mutation observers the next notify
	// takes, and mutCreationSeq the creation counter that gives each
	// observer its creation index (DOM 4.3, Issue #956).
	mutPending     map[*mutationObserver]bool
	mutCreationSeq int64
	// MutationRecord's prototype, and the Promise intrinsics
	// captured at install time so mutation delivery can ride the
	// engine's promise job queue (Issue #866); mutNotifyQueued marks
	// a queued notify mutation observers microtask. The slot* fields
	// are the signal slots for slotchange (slotchange_jswani.go,
	// Issue #956): slotSignalOrder / slotSignalSet hold the slots in
	// the order they were signalled in the current round, and the
	// notify swaps both out together, so each round follows its own
	// signal order.
	mutRecordProto    *jswani.Object
	mutPromiseResolve jswani.Callable
	mutPromiseThen    jswani.Callable
	mutNotifyQueued   bool
	slotSignalOrder   []*dom.Node
	slotSignalSet     map[*dom.Node]bool
	ioObservers       []*intersectionObserver
	ioProto           *jswani.Object
	ioEntryProto      *jswani.Object
	roObservers       []*resizeObserver
	roProto           *jswani.Object
	perfEntries       []perfEntry
	perfObservers     []*perfObserver
	perfObsProto      *jswani.Object
	sigProto          *jswani.Object
	// observableWhen is EventTarget.prototype.when of this realm.
	observableWhen jswani.Callable
	formDatas      map[*jswani.Object]*formDataState
	headersMap     map[*jswani.Object]*headersState
	hdrProto       *jswani.Object
	reqData        map[*jswani.Object]*jsRequestData
	reqProto       *jswani.Object
	respProto      *jswani.Object
	abHelper       jswani.Callable // lazily built ArrayBuffer constructor (crypto)
	// Web Crypto keys by their JS CryptoKey object (crypto_jswani.go).
	cryptoKeys     map[*jswani.Object]*cryptoKeyState
	cryptoKeyProto *jswani.Object
	// DOMException instance factory (domexception_jswani.go).
	domExcMake jswani.Callable
	// IDL sequence conversion for the Sanitizer API (sanitizer_jswani.go,
	// Issue #953).
	sanitizerSeq jswani.Callable
	// Trusted Types state: the interface prototypes, the default
	// policy and whether the document requires trusted types
	// (trustedtypes_jswani.go, Issue #958).
	tt *ttState
	// Canvas 2D (canvas_jswani.go; an OffscreenCanvas has a detached node):
	// bitmaps and context objects by element,
	// features already warned about, drawImage sources decoded by src (nil
	// when it failed), the interface prototypes, and the directory local
	// <img> files are read from.
	canvases       map[*dom.Node]*canvas2d
	canvasCtx      map[*dom.Node]*jswani.Object
	canvasWarned   map[string]bool
	canvasImgs     map[string]*image.RGBA
	ctxProto       *jswani.Object
	imgDataProto   *jswani.Object
	gradProto      *jswani.Object
	patProto       *jswani.Object
	imgBitmapProto *jswani.Object
	domMatrixProto *jswani.Object
	baseDir        string
	// getComputedStyle cascade cache (computedstyle_jswani.go),
	// invalidated by DOM mutations and viewport changes.
	stylesCache              *css.Computed
	stylesDirty              bool
	computedObjCache         map[*dom.Node]jswani.Value // one declaration object per node
	stylesViewW, stylesViewH float64
	b                        *docBinding
	docNode                  *dom.Node // stands for document in the listener table
	winNode                  *dom.Node // stands for window in the listener table
	// Listener-table keys for documents other than the main one
	// (docStandinFor), and the reverse lookup.
	docStandins map[*jswani.Object]*dom.Node
	standinDocs map[*dom.Node]*jswani.Object
	timers      map[int]*jsTimer
	nextID      int
	nextSeq     int
	listeners   map[*dom.Node][]*listener
	// Events (events_jswani.go, Issue #286): the event interface
	// prototypes, the set of elements whose click() is currently
	// running, and the element that currently holds script focus
	// (nil means no element; activeElement is body). Event states
	// live on the event objects themselves (eventStateSym).
	evProtos *eventProtos
	clicking map[*dom.Node]bool
	focused  *dom.Node
	// Transition / animation event generation (anim_jswani.go, Issue
	// #896): the elements whose style may have changed, whether the
	// style-change task is queued, and the per-element state.
	animPending map[*dom.Node]bool
	animQueued  bool
	animTracks  map[*dom.Node]*animTrack

	// platformProtoSet caches platformProtos (framebridge_jswani.go):
	// this session's DOM and event interface prototypes.
	platformProtoSet map[*jswani.Object]bool

	// started holds the script elements that have already run (the
	// parser's scripts, run by the host, plus dynamically inserted
	// ones), so re-inserting a node never runs it twice.
	started map[*dom.Node]bool
	// viewW / viewH are the viewport size in CSS px scripts see
	// (Issue #347); initialRan is set once the initial scripts started,
	// after which a size change fires window "resize".
	viewW, viewH float64
	initialRan   bool
	scriptNodes  []*dom.Node // tree nodes of the parser's scripts, by Document.Scripts index
	curScript    *dom.Node   // document.currentScript while a parser script runs
	scriptDepth  int         // nesting depth of dynamically inserted inline scripts
	// pendingDyn counts dynamically inserted external scripts still
	// being fetched; the window load event waits for them.
	pendingDyn int
	// pendingLink counts dynamically inserted links whose load / error
	// is not delivered yet (fetching or queued); the window load event
	// waits for them (linkload_jswani.go). linkNodes maps a handled
	// node to the URL it reserved, linkLoaded holds the URLs fetched
	// successfully, linkWaiting the in-flight URLs with their nodes.
	pendingLink int
	linkNodes   map[*dom.Node]string
	linkLoaded  map[string]bool
	linkFailed  map[string]bool // URLs whose fetch failed (error is replayed)
	linkWaiting map[string][]*dom.Node
	initialDone bool // the initial scripts and DOMContentLoaded are done
	loadFired   bool
	// readyState is document.readyState: "loading" while the initial
	// scripts run, "interactive" from just before DOMContentLoaded and
	// "complete" from just before the window load event.
	readyState string

	// modules is the ES module loader (module_loader_jswani.go).
	modules *moduleLoader

	// frames holds the iframe states by element, frameRoots by the root of
	// the frame's own document tree (frames_jswani.go). Written on
	// the loop; framesMu also lets the host read them (frameSession)
	// without a loop round trip, which could deadlock when the call
	// comes from another session's loop during a layout.
	frames     map[*dom.Node]*frameState
	frameRoots map[*dom.Node]*frameState
	framesMu   sync.Mutex

	// frameNav records the src each iframe was last navigated to by
	// a script (frames_jswani.go, dynamic navigation), so an
	// insertion or src change that changes nothing does not
	// navigate again. Loop-goroutine state, like frames' writers.
	frameNav map[*dom.Node]string

	// subSessions are the sessions created for the frame documents
	// this session loaded (Issue #817). Each runs its own realm over
	// the frame's document tree; their job counters fold into this
	// session's, and they are interrupted and closed with it. subsMu
	// guards the slice: entries are appended on the loop goroutine
	// and read from the host's goroutine.
	subSessions []*jswaniSession
	subsMu      sync.Mutex
	// reportingException is true while reportException is firing
	// an error event, so exceptions raised by error listeners are
	// only logged and error reporting cannot recurse.
	reportingException bool
	// park state (Issue #819): parkMu guards parkDepth and parkH.
	parkMu    sync.Mutex
	parkDepth int
	parkH     *parkHandle
	// frameDepth is this session's frame nesting level (0 for a
	// top-level document); it bounds sub-session creation.
	frameDepth int

	// Fully active lineage (fullyactive_jswani.go, Issue #881):
	// frameParent is the session whose document holds the iframe
	// element frameEl this session runs the document of; both are
	// set once by runFrame and nil for a top-level session.
	frameParent *jswaniSession
	frameEl     *dom.Node
	// frameDocs maps a frame's Document object (frameFor) to its
	// frame state, for docActive. Loop-owned.
	frameDocs map[*jswani.Object]*frameState
	// winStandins maps a frame's window object to its frame state,
	// and standinWins the window's listener-table key
	// (winStandinFor) back to the window. Loop-owned.
	winStandins map[*jswani.Object]*frameState
	standinWins map[*dom.Node]jswani.Value
	// translatedDocs maps a document object standing for another
	// session's document to that session; remoteHome maps a value of
	// this runtime that came from another session (a proxy and the
	// like) to the session it came from; foreignRoots maps the root
	// of a tree owned by another session to that session;
	// foreignNodes records nodes of another session's tree wrapped
	// in this runtime. All are filled by the cross-session bridge
	// (framebridge_jswani.go). Loop-owned.
	translatedDocs map[*jswani.Object]*jswaniSession
	remoteHome     map[*jswani.Object]*jswaniSession
	foreignRoots   map[*dom.Node]*jswaniSession
	foreignNodes   map[*dom.Node]bool
	// syncWait counts how many times this session's loop goroutine
	// is stopped in a synchronous wait on another session. While it
	// is above 0 this session's VM runs no JS, so the other side may
	// touch it directly (framebridge_jswani.go, Issue #881).
	syncWait atomic.Int32
	// bridge is the value-sharing bridge between a frame
	// sub-session and its parent session (framebridge_jswani.go,
	// Issue #881); nil for a top-level session.
	bridge *frameBridge
	// frameNavDoc maps an iframe to the srcdoc it last navigated to
	// (maybeNavigateSrcdoc, Issue #881). Loop-owned.
	frameNavDoc map[*dom.Node]string
}

type queuedTask struct {
	name string
	fn   func()
}

type jsTimer struct {
	id       int
	seq      int
	kind     timerKind
	name     string
	when     time.Time
	fn       jswani.Callable
	args     []jswani.Value
	makeArgs func() []jswani.Value
	// every is the repeat period of a setInterval timer; 0 for setTimeout.
	every time.Duration
}

type listener struct {
	typ     string
	val     jswani.Value
	fn      jswani.Callable
	capture bool
	once    bool
	// passive makes preventDefault a no-op while the listener runs.
	passive bool
	// home is the session the callback was created in; nil means the
	// session that registered it. A callback whose home document is
	// not fully active does not run (Issue #881).
	home *jswaniSession
	// slot is the handler slot behind a window onload / onerror
	// wrapper listener (nil for others): the realm of the handler it
	// holds decides whose window.event the call sets (Issue #881).
	slot *windowHandlerSlot
	// removed is set when the listener leaves the table, so a
	// dispatch iterating a snapshot of the table can skip it.
	removed bool
}

// readHeapAlloc is the production heapAlloc: the process live heap
// from runtime.ReadMemStats.
func readHeapAlloc() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// startSession builds the runtime and starts the loop.
func startSession(doc *dom.Document, pageURL *url.URL, store *webstorage.Store, log func(level, text string), clk clock, timeLimit time.Duration, memLimit uint64) *jswaniSession {
	if store == nil {
		store = webstorage.Memory()
	}
	if log == nil {
		log = func(string, string) {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &jswaniSession{
		doc: doc, pageURL: pageURL, curURL: cloneURL(pageURL), store: store, log: log, clk: clk,
		perfOrigin: clk.Now(),
		timeLimit:  timeLimit, memLimit: memLimit,
		readyState: "loading",
		heapAlloc:  readHeapAlloc,
		collectGC:  runtime.GC,
		jobs:       make(chan func()), quit: make(chan struct{}), done: make(chan struct{}),
		ctx: ctx, cancelCtx: cancel,
		vm:          jswani.New(),
		docNode:     &dom.Node{},
		winNode:     &dom.Node{},
		timers:      map[int]*jsTimer{},
		listeners:   map[*dom.Node][]*listener{},
		started:     map[*dom.Node]bool{},
		linkNodes:   map[*dom.Node]string{},
		linkLoaded:  map[string]bool{},
		linkFailed:  map[string]bool{},
		linkWaiting: map[string][]*dom.Node{},
		viewW:       1024,
		viewH:       768,
		clicking:    map[*dom.Node]bool{},
		animPending: map[*dom.Node]bool{},
		animTracks:  map[*dom.Node]*animTrack{},
		frames:      map[*dom.Node]*frameState{},
		frameRoots:  map[*dom.Node]*frameState{},
		frameNav:    map[*dom.Node]string{},
		frameDocs:   map[*jswani.Object]*frameState{},
		winStandins: map[*jswani.Object]*frameState{},
		standinWins: map[*dom.Node]jswani.Value{},

		translatedDocs: map[*jswani.Object]*jswaniSession{},
		remoteHome:     map[*jswani.Object]*jswaniSession{},
		foreignRoots:   map[*dom.Node]*jswaniSession{},
		foreignNodes:   map[*dom.Node]bool{},
		frameNavDoc:    map[*dom.Node]string{},
	}
	s.install()
	go s.loop()
	return s
}

// install sets up the globals. It runs before the loop starts, so it is
// the only code that touches loop-owned state from the caller's goroutine.
func (s *jswaniSession) install() {
	vm := s.vm
	s.stringify, _ = jswani.AssertFunction(vm.Get("String"))
	console := vm.NewObject()
	join := func(args []jswani.Value) string {
		parts := make([]string, len(args))
		for i, a := range args {
			parts[i] = a.String()
		}
		return strings.Join(parts, " ")
	}
	for _, level := range []string{"log", "info", "warn", "error"} {
		level := level
		console.Set(level, func(call jswani.FunctionCall) jswani.Value {
			s.log(level, join(call.Arguments))
			return jswani.Undefined()
		})
	}
	// The remaining standard methods approximate the browser: trace has no
	// stack, dir/dirxml/table print their arguments flat, group does not
	// indent, and clear/profile are no-ops.
	console.Set("debug", func(call jswani.FunctionCall) jswani.Value {
		s.log("debug", join(call.Arguments))
		return jswani.Undefined()
	})
	for _, name := range []string{"trace", "dir", "dirxml", "table", "group", "groupCollapsed"} {
		console.Set(name, func(call jswani.FunctionCall) jswani.Value {
			s.log("log", join(call.Arguments))
			return jswani.Undefined()
		})
	}
	for _, name := range []string{"groupEnd", "clear", "profile", "profileEnd"} {
		console.Set(name, func(call jswani.FunctionCall) jswani.Value { return jswani.Undefined() })
	}
	console.Set("assert", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) > 0 && call.Arguments[0].ToBoolean() {
			return jswani.Undefined()
		}
		msg := "Assertion failed"
		if len(call.Arguments) > 1 {
			msg += ": " + join(call.Arguments[1:])
		}
		s.log("error", msg)
		return jswani.Undefined()
	})
	label := func(call jswani.FunctionCall) string {
		if len(call.Arguments) > 0 && !jswani.IsUndefined(call.Arguments[0]) {
			return call.Arguments[0].String()
		}
		return "default"
	}
	counts := map[string]int{}
	console.Set("count", func(call jswani.FunctionCall) jswani.Value {
		l := label(call)
		counts[l]++
		s.log("log", fmt.Sprintf("%s: %d", l, counts[l]))
		return jswani.Undefined()
	})
	console.Set("countReset", func(call jswani.FunctionCall) jswani.Value {
		l := label(call)
		if _, ok := counts[l]; !ok {
			s.log("warn", fmt.Sprintf("Count for '%s' does not exist", l))
			return jswani.Undefined()
		}
		counts[l] = 0
		return jswani.Undefined()
	})
	timers := map[string]time.Time{}
	console.Set("time", func(call jswani.FunctionCall) jswani.Value {
		l := label(call)
		if _, ok := timers[l]; ok {
			s.log("warn", fmt.Sprintf("Timer '%s' already exists", l))
			return jswani.Undefined()
		}
		timers[l] = s.clk.Now()
		return jswani.Undefined()
	})
	elapsed := func(call jswani.FunctionCall, end bool) jswani.Value {
		l := label(call)
		start, ok := timers[l]
		if !ok {
			s.log("warn", fmt.Sprintf("Timer '%s' does not exist", l))
			return jswani.Undefined()
		}
		ms := float64(s.clk.Now().Sub(start)) / float64(time.Millisecond)
		text := fmt.Sprintf("%s: %gms", l, ms)
		if !end && len(call.Arguments) > 1 {
			text += " " + join(call.Arguments[1:])
		}
		s.log("log", text)
		if end {
			delete(timers, l)
		}
		return jswani.Undefined()
	}
	console.Set("timeLog", func(call jswani.FunctionCall) jswani.Value { return elapsed(call, false) })
	console.Set("timeEnd", func(call jswani.FunctionCall) jswani.Value { return elapsed(call, true) })
	vm.Set("console", console)
	s.b = installDocument(vm, s.doc, func(o *jswani.Object, n *dom.Node) {
		s.addEventMethods(o, n)
		s.addEventHandlers(o, n)
		s.addDispatchMethods(o, n)
		s.addDisclosureMembers(o, n)
		s.addRangeMembers(o, n)
		s.addCanvasMembers(o, n)
		s.addFormSubmitMethods(o, n)
	})
	// Nodes of another session's tree get a generic prototype
	// (framebridge_jswani.go, Issue #881).
	s.b.foreignProto = s.foreignProtoFor
	s.installCanvas()
	s.installDOMImplementation()
	s.installDOMParser()
	s.installSanitizer()
	s.installTrustedTypes()
	s.installXMLSerializer()
	s.installEvents()
	s.installEventTarget()
	s.installMatchMedia()
	s.installGetComputedStyle()
	s.installDialogs()
	s.addEventMethods(s.b.doc, s.docNode)
	s.addDispatchMethods(s.b.doc, s.docNode)
	s.addEventMethods(vm.GlobalObject(), s.winNode)
	s.addDispatchMethods(vm.GlobalObject(), s.winNode)
	s.installWindowHandlers()
	s.installWindowAnimHandlers()
	s.installWindowEvent()
	s.installActiveElement()
	s.b.scriptHook = s.onScriptInserted
	s.b.linkHook = s.onLinkInserted
	s.b.frameConnected = func(n *dom.Node) bool { return s.ownerFrame(n) != nil }
	s.b.onMutate = s.recordMutation
	s.b.slotChanged = s.signalSlotChange
	s.b.readyState = func() string { return s.readyState }
	s.b.onFormStateChange = func() {
		s.stylesDirty = true
		s.docMutations++
	}
	// The parser's script elements are run by the host through Run;
	// mark them so inserting one again does not run it a second time.
	// The parser keeps script elements out of the tree, so put a node
	// for each back where the markup had it (ScriptRef.Parent / Prev):
	// a script's parent and position are observable — the loader
	// pattern inserts next to the first script, document.currentScript
	// points at one of these nodes, and React hydration claims script
	// elements at their SSR positions (Issue #496). A ref without a
	// recorded position (built by hand, or its parent left the tree)
	// falls back to the end of <head>, the pre-#496 placement. Script
	// elements are display:none by the UA sheet, so a node placed in
	// the body is never laid out.
	host := findHead(s.b.root)
	if host == nil {
		host = s.b.root
	}
	lastPlaced := map[*dom.Node]*dom.Node{} // parent -> last node placed for it
	for _, ref := range s.doc.Scripts {
		n := &dom.Node{Tag: "script", NS: nsXHTML, Attr: map[string]string{}, ScriptNotForceAsync: true}
		for k, v := range ref.Attr {
			n.Attr[k] = v
		}
		delete(n.Attr, "data-asagao-src")
		if ref.HasType {
			n.Attr["type"] = ref.Type
		}
		if ref.OrigSrc != "" {
			n.Attr["src"] = ref.OrigSrc
		} else if ref.Src != "" {
			n.Attr["src"] = ref.Src
		} else if ref.Text != "" {
			n.Children = []*dom.Node{{Text: ref.Text, Parent: n}}
		}
		parent, at := host, len(host.Children)
		if ref.Parent != nil && connectedTo(ref.Parent, s.b.root) {
			parent = ref.Parent
			at = 0 // the script was the first kept child
			if ref.Prev != nil {
				if i := indexOfNode(parent.Children, ref.Prev); i >= 0 {
					at = i + 1
				} else {
					// The recorded sibling is gone (the parser's
					// page-break hoisting moved it); keep the right
					// parent and append.
					at = len(parent.Children)
				}
			}
			// Refs arrive in document order, so within one parent the
			// anchors never move backwards; still, never place a node
			// before one placed for the same parent a moment ago (two
			// scripts can share an anchor when only a dropped <style>
			// sat between them). Only positional placements take part:
			// a fallback node appended to <head> must not push a later
			// ref that really sits at the head's start behind it
			// (Codex Terra review).
			if last := lastPlaced[parent]; last != nil {
				if i := indexOfNode(parent.Children, last); i >= 0 && i+1 > at {
					at = i + 1
				}
			}
			lastPlaced[parent] = n
		}
		n.Parent = parent
		parent.Children = append(parent.Children, nil)
		copy(parent.Children[at+1:], parent.Children[at:])
		parent.Children[at] = n
		s.scriptNodes = append(s.scriptNodes, n)
	}
	s.b.doc.DefineAccessorProperty("currentScript", vm.ToValue(func() jswani.Value {
		return s.b.wrap(s.curScript)
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	tag := func(o *jswani.Object, name string) {
		o.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue(name), jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_FALSE)
	}
	tag(vm.GlobalObject(), "Window")
	tag(s.b.doc, "HTMLDocument")
	screen := vm.NewObject()
	for k, v := range map[string]int{"width": 1024, "height": 768, "availWidth": 1024, "availHeight": 768, "colorDepth": 24, "pixelDepth": 24} {
		screen.Set(k, v)
	}
	vm.Set("screen", screen)
	s.applyViewport()
	var mark func(n *dom.Node)
	mark = func(n *dom.Node) {
		if n.Tag == "script" {
			s.started[n] = true
		}
		for _, c := range n.Children {
			mark(c)
		}
	}
	mark(s.b.root)
	s.installLocation()
	s.installNamedWindowAccess()
	s.installHistory()
	s.installNavigator()
	s.installPerformance()
	s.installStorage()
	s.installCookies()
	s.installIndexedDB()
	s.installEncodingAndBlob()
	s.installStreams()
	s.installFetchTypes()
	s.installObservable()
	s.installXHR()
	s.installFetch()
	s.installCaches()
	s.installEventSource()
	s.installWebSocket()
	s.installDOMException()
	s.installCrypto()
	s.installURL()
	s.installScheduling()
	s.installReportError()
	s.installMessageChannel()
	s.installWindowPostMessage()
	s.installMutationObserver()
	s.installCustomElements()
	s.installCSSStyleSheet()
	s.installIntersectionObserver()
	s.installResizeObserver()
	s.installModules()
	s.installLocaleOverrides()
	s.installIntl()
	s.installFrames()

	vm.Set("setTimeout", func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("setTimeout: first argument is not a function"))
		}
		ms := call.Argument(1).ToFloat()
		if !(ms > 0) { // also catches NaN
			ms = 0
		}
		var args []jswani.Value
		if len(call.Arguments) > 2 {
			args = append(args, call.Arguments[2:]...)
		}
		s.nextID++
		s.nextSeq++
		t := &jsTimer{id: s.nextID, seq: s.nextSeq, fn: fn, args: args,
			when: s.clk.Now().Add(time.Duration(ms * float64(time.Millisecond)))}
		s.timers[t.id] = t
		return vm.ToValue(t.id)
	})
	setInterval := func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewTypeError("setInterval: first argument is not a function"))
		}
		ms := call.Argument(1).ToFloat()
		if !(ms >= 4) { // also catches NaN; keeps a 0ms interval from spinning
			ms = 4
		}
		var args []jswani.Value
		if len(call.Arguments) > 2 {
			args = append(args, call.Arguments[2:]...)
		}
		s.nextID++
		s.nextSeq++
		t := &jsTimer{id: s.nextID, seq: s.nextSeq, fn: fn, args: args,
			every: time.Duration(ms * float64(time.Millisecond))}
		t.when = s.clk.Now().Add(t.every)
		s.timers[t.id] = t
		return vm.ToValue(t.id)
	}
	vm.Set("setInterval", setInterval)
	vm.Set("clearTimeout", func(call jswani.FunctionCall) jswani.Value {
		if v := call.Argument(0); !jswani.IsUndefined(v) && !jswani.IsNull(v) {
			id := int(v.ToInteger())
			if t, ok := s.timers[id]; ok && t.kind == timerTimeout {
				delete(s.timers, id)
			}
		}
		return jswani.Undefined()
	})
	vm.Set("clearInterval", vm.Get("clearTimeout"))
}

// indexOfNode returns the index of n in list, or -1.
func indexOfNode(list []*dom.Node, n *dom.Node) int {
	for i, x := range list {
		if x == n {
			return i
		}
	}
	return -1
}

// addEventHandlers exposes common inline event handler content attributes
// and properties (onclick, oninput, onchange, onsubmit).
// installNamedWindowAccess installs the window named properties
// (Issue #866): an element with an id — or a name, for the elements
// the HTML Standard lists (a, applet, area, embed, form, frameset,
// iframe, frame, img, object) — becomes reachable as a bare global
// identifier. Browsers resolve these through a dedicated
// named-properties object in the window's prototype chain, live with
// the tree; asagao installs them once, at session setup, as plain
// global properties (elements a script adds later are not picked up,
// and a name the global already carries — a built-in like "document"
// — is never overwritten). Several elements sharing a name yield a
// collection, as in browsers.
//
// A single iframe or frame matched by its name attribute resolves to
// its frame's window rather than the element (Issue #881): the HTML
// Standard counts a child navigable among a Window's named objects
// only through its target name, which comes from the name attribute,
// and returns that navigable's WindowProxy. An iframe or frame
// matched only by its id is an ordinary named object, so its value is
// the element itself. The window is looked up on first read: the
// frame machinery is installed after this runs.
func (s *jswaniSession) installNamedWindowAccess() {
	b := s.b
	if b == nil || b.root == nil || b.liveColl == nil {
		return
	}
	type namedMatch struct {
		n      *dom.Node
		byName bool // matched by the name attribute, not only the id
	}
	named := map[string][]namedMatch{}
	var order []string
	add := func(name string, n *dom.Node, byName bool) {
		if name == "" {
			return
		}
		if _, ok := named[name]; !ok {
			order = append(order, name)
		}
		named[name] = append(named[name], namedMatch{n: n, byName: byName})
	}
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if isElementNode(n) {
			if id, ok := n.Attr["id"]; ok && id != "" {
				// An element whose name equals its id matches by name
				// as well, which is what decides the frame case.
				add(id, n, n.Attr["name"] == id)
			} else if nm, ok := n.Attr["name"]; ok && nm != "" {
				switch n.Tag {
				case "a", "applet", "area", "embed", "form", "frameset", "iframe", "frame", "img", "object":
					add(nm, n, true)
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(b.root)
	g := s.vm.GlobalObject()
	for _, name := range order {
		if v := g.Get(name); !v.IsZero() {
			continue
		}
		ms := named[name]
		if len(ms) == 1 && ms[0].byName && (ms[0].n.Tag == "iframe" || ms[0].n.Tag == "frame") {
			// An assignment replaces the accessor with a plain value,
			// as it would shadow a named property in browsers.
			el, name := ms[0].n, name
			getter := func() jswani.Value { return s.frameFor(el).win.Val() }
			setter := func(v jswani.Value) {
				_ = g.DefineDataProperty(name, v, jswani.FLAG_TRUE, jswani.FLAG_TRUE, jswani.FLAG_TRUE)
			}
			_ = g.DefineAccessorProperty(name, s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
		} else if len(ms) == 1 {
			_ = g.Set(name, b.wrap(ms[0].n))
		} else {
			snapshot := make([]*dom.Node, len(ms))
			for i, m := range ms {
				snapshot[i] = m.n
			}
			_ = g.Set(name, b.liveColl(func() []*dom.Node { return snapshot }))
		}
	}
}

func (s *jswaniSession) addEventHandlers(o *jswani.Object, n *dom.Node) {
	for _, prop := range []string{"onclick", "oninput", "onchange", "onsubmit", "onreset", "ontoggle"} {
		prop := prop
		var value jswani.Value = jswani.Null()
		var source string
		var fromProperty bool
		getter := func() jswani.Value {
			if fromProperty {
				return value
			}
			text, ok := n.Attr[prop]
			if !ok {
				return jswani.Null()
			}
			if value.IsZero() || jswani.IsNull(value) || source != text {
				source = text
				v, err := s.vm.RunString("(function(event){\n" + text + "\n})")
				if err != nil {
					s.log("error", prop+": "+formatJSError(err))
					value = jswani.Null()
				} else {
					value = v
				}
			}
			return value
		}
		setter := func(v jswani.Value) {
			fromProperty = true
			if _, ok := jswani.AssertFunction(v); ok {
				value = v
			} else {
				value = jswani.Null()
			}
		}
		_ = o.DefineAccessorProperty(prop, s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}

	// Legacy animation / transition handlers are property-only: each
	// property owns one stable bubble listener that calls the stored
	// handler. The prefixed and unprefixed names are independent.
	for _, h := range []struct{ prop, typ string }{
		{"onanimationstart", "animationstart"},
		{"onanimationend", "animationend"},
		{"onanimationiteration", "animationiteration"},
		{"ontransitionend", "transitionend"},
		{"onwebkitanimationstart", "webkitAnimationStart"},
		{"onwebkitanimationend", "webkitAnimationEnd"},
		{"onwebkitanimationiteration", "webkitAnimationIteration"},
		{"onwebkittransitionend", "webkitTransitionEnd"},
	} {
		prop, typ := h.prop, h.typ
		var value jswani.Value = jswani.Null()
		registered := false
		getter := func() jswani.Value { return value }
		setter := func(v jswani.Value) {
			if _, ok := jswani.AssertFunction(v); !ok {
				value = jswani.Null()
				return
			}
			value = v
			if registered {
				return
			}
			registered = true
			wrapperVal := s.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				if fn, ok := jswani.AssertFunction(value); ok {
					if _, err := fn(o.Val(), call.Argument(0)); err != nil {
						s.log("error", prop+": "+formatJSError(err))
					}
				}
				return jswani.Undefined()
			})
			wrapper, _ := jswani.AssertFunction(wrapperVal)
			s.listeners[n] = append(s.listeners[n], &listener{typ: typ, val: wrapperVal, fn: wrapper})
		}
		_ = o.DefineAccessorProperty(prop, s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}

	if n.Tag == "body" || n.Tag == "frameset" {
		s.addWindowHandlerForwarding(o, n)
	}
}

// windowHandlerSlot is the shared state behind one
// WindowEventHandlers attribute (onload, onblur, ...): the
// window's own property and the forwarding properties of body
// and frameset elements all read and write the same slot, as
// the HTML Standard's forwarding rules require (Issue #881).
type windowHandlerSlot struct {
	value        jswani.Value // the current handler, or null
	fromProperty bool         // value came from an IDL set, not a content attribute
	sourceNode   *dom.Node    // element whose content attribute produced value
	sourceText   string       // that attribute's text
	registered   bool         // the stable window listener is installed
}

// windowEventHandlerProps lists the WindowEventHandlers IDL
// attributes of the HTML Standard.
var windowEventHandlerProps = []string{
	"onafterprint", "onbeforeprint", "onbeforeunload", "onblur",
	"onerror", "onfocus", "onhashchange", "onlanguagechange",
	"onload", "onmessage", "onmessageerror", "onoffline",
	"ononline", "onpagehide", "onpageshow", "onpopstate",
	"onrejectionhandled", "onresize", "onscroll", "onstorage",
	"onunhandledrejection", "onunload",
}

// isWindowEventHandlerProp reports whether prop is one of
// windowEventHandlerProps.
func isWindowEventHandlerProp(prop string) bool {
	for _, p := range windowEventHandlerProps {
		if p == prop {
			return true
		}
	}
	return false
}

// windowHandlerSlot returns the slot of the WindowEventHandlers
// property prop ("onload", ...), creating it on first use.
func (s *jswaniSession) windowHandlerSlot(prop string) *windowHandlerSlot {
	if s.winHandlers == nil {
		s.winHandlers = make(map[string]*windowHandlerSlot)
	}
	slot, ok := s.winHandlers[prop]
	if !ok {
		slot = &windowHandlerSlot{value: jswani.Null()}
		s.winHandlers[prop] = slot
	}
	return slot
}

// windowHandlerValue is what reading prop on the window returns:
// the IDL-set value, or the handler compiled from a body/frameset
// content attribute, else null.
func (s *jswaniSession) windowHandlerValue(prop string) jswani.Value {
	slot := s.windowHandlerSlot(prop)
	if slot.fromProperty || slot.sourceNode != nil {
		return slot.value
	}
	return jswani.Null()
}

// setWindowHandlerProperty stores an IDL assignment to prop: a
// function becomes the handler, anything else clears it.
func (s *jswaniSession) setWindowHandlerProperty(prop string, v jswani.Value) {
	slot := s.windowHandlerSlot(prop)
	if _, ok := jswani.AssertFunction(v); ok {
		slot.value = v
	} else {
		slot.value = jswani.Null()
	}
	slot.fromProperty = true
	slot.sourceNode = nil
	slot.sourceText = ""
}

// compileWindowHandler compiles a WindowEventHandlers content
// attribute the way addEventHandlers compiles element handler
// attributes; a syntax error is logged and yields null.
func (s *jswaniSession) compileWindowHandler(prop, text string) jswani.Value {
	v, err := s.vm.RunString("(function(event){\n" + text + "\n})")
	if err != nil {
		s.log("error", prop+": "+formatJSError(err))
		return jswani.Null()
	}
	return v
}

// forwardsWindowHandlers reports whether the body/frameset n
// forwards its WindowEventHandlers to this window. A body in a
// document without a browsing context does not: dom_jswani.go
// pins its properties to null (Issue #866).
func (s *jswaniSession) forwardsWindowHandlers(n *dom.Node) bool {
	return s.b == nil || !s.b.noBrowse[s.b.ownerDocOf(n)]
}

// addWindowHandlerForwarding defines the WindowEventHandlers
// properties of a body or frameset element as views of the
// window's handler slots (Issue #881), and wraps setAttribute /
// removeAttribute so that a handler content attribute reaches the
// slot as soon as it is set, before the window side ever reads it.
func (s *jswaniSession) addWindowHandlerForwarding(o *jswani.Object, n *dom.Node) {
	if !s.forwardsWindowHandlers(n) {
		return
	}
	for _, prop := range windowEventHandlerProps {
		prop := prop
		getter := func() jswani.Value {
			slot := s.windowHandlerSlot(prop)
			if slot.fromProperty {
				return slot.value
			}
			text, ok := n.Attr[prop]
			if !ok {
				return jswani.Null()
			}
			if slot.sourceNode != n || slot.sourceText != text {
				slot.value = s.compileWindowHandler(prop, text)
				slot.sourceNode = n
				slot.sourceText = text
			}
			return slot.value
		}
		setter := func(v jswani.Value) { s.setWindowHandlerProperty(prop, v) }
		_ = o.DefineAccessorProperty(prop, s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}

	if setAttr, ok := jswani.AssertFunction(o.Get("setAttribute")); ok {
		o.Set("setAttribute", func(call jswani.FunctionCall) jswani.Value {
			res, err := setAttr(call.This, call.Arguments...)
			if err != nil {
				panic(err)
			}
			prop := strings.ToLower(call.Argument(0).String())
			if isWindowEventHandlerProp(prop) && s.forwardsWindowHandlers(n) {
				if text, ok := n.Attr[prop]; ok {
					slot := s.windowHandlerSlot(prop)
					slot.value = s.compileWindowHandler(prop, text)
					slot.fromProperty = false
					slot.sourceNode = n
					slot.sourceText = text
				}
			}
			return res
		})
	}
	if removeAttr, ok := jswani.AssertFunction(o.Get("removeAttribute")); ok {
		o.Set("removeAttribute", func(call jswani.FunctionCall) jswani.Value {
			res, err := removeAttr(call.This, call.Arguments...)
			if err != nil {
				panic(err)
			}
			prop := strings.ToLower(call.Argument(0).String())
			if isWindowEventHandlerProp(prop) {
				slot := s.windowHandlerSlot(prop)
				if !slot.fromProperty && slot.sourceNode == n {
					slot.value = jswani.Null()
					slot.sourceNode = nil
					slot.sourceText = ""
				}
			}
			return res
		})
	}
}

// installWindowHandlers exposes the window's onload handler
// property (Issue #876). Like the property-only element handlers
// in addEventHandlers, the property owns one stable listener on
// the window node that calls the stored handler; before this, a
// script assigning window.onload silently never ran, which also
// stalled pages (and WPT tests) that do their work in a load
// handler assigned as a property rather than a listener.
//
// window.onerror (Issue #881) works the same way, listening for
// error events. Its handler takes the special OnErrorEventHandler
// form for an ErrorEvent: it is called with (message, filename,
// lineno, colno, error), and a true return value cancels the event.
// An exception thrown by a handler is reported to the handler's own
// realm (windowHandlerError, Issue #881); reporting is not
// re-entrant, so a throwing onerror handler cannot recurse.
//
// The handler state lives in the windowHandlerSlot of each
// WindowEventHandlers name, shared with the forwarding properties
// of body and frameset elements (Issue #881). The names other than
// onload and onerror get plain slot accessors without a listener.
func (s *jswaniSession) installWindowHandlers() {
	s.installWindowHandler("load")
	s.installWindowHandler("error")
	global := s.vm.GlobalObject()
	for _, prop := range windowEventHandlerProps {
		if prop == "onload" || prop == "onerror" {
			continue
		}
		prop := prop
		getter := func() jswani.Value { return s.windowHandlerValue(prop) }
		setter := func(v jswani.Value) { s.setWindowHandlerProperty(prop, v) }
		_ = global.DefineAccessorProperty(prop, s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
}

// installWindowAnimHandlers exposes the animation / transition
// handler properties of GlobalEventHandlers (and their legacy webkit
// names) on the window (Issue #896). They work like the property-only
// element handlers in addEventHandlers: each property owns one stable
// listener on the window node that calls the stored handler. They are
// not WindowEventHandlers, so they have no windowHandlerSlot and no
// body / frameset forwarding.
func (s *jswaniSession) installWindowAnimHandlers() {
	global := s.vm.GlobalObject()
	for _, h := range []struct{ prop, typ string }{
		{"onanimationstart", "animationstart"},
		{"onanimationend", "animationend"},
		{"onanimationiteration", "animationiteration"},
		{"onanimationcancel", "animationcancel"},
		{"ontransitionrun", "transitionrun"},
		{"ontransitionstart", "transitionstart"},
		{"ontransitionend", "transitionend"},
		{"ontransitioncancel", "transitioncancel"},
		{"onwebkitanimationstart", "webkitAnimationStart"},
		{"onwebkitanimationend", "webkitAnimationEnd"},
		{"onwebkitanimationiteration", "webkitAnimationIteration"},
		{"onwebkittransitionend", "webkitTransitionEnd"},
	} {
		prop, typ := h.prop, h.typ
		var value jswani.Value = jswani.Null()
		registered := false
		getter := func() jswani.Value { return value }
		setter := func(v jswani.Value) {
			if _, ok := jswani.AssertFunction(v); !ok {
				value = jswani.Null()
				return
			}
			value = v
			if registered {
				return
			}
			registered = true
			wrapperVal := s.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
				if fn, ok := jswani.AssertFunction(value); ok {
					if _, err := fn(global.Val(), call.Argument(0)); err != nil {
						s.log("error", prop+": "+formatJSError(err))
					}
				}
				return jswani.Undefined()
			})
			wrapper, _ := jswani.AssertFunction(wrapperVal)
			s.listeners[s.winNode] = append(s.listeners[s.winNode], &listener{typ: typ, val: wrapperVal, fn: wrapper})
		}
		_ = global.DefineAccessorProperty(prop, s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
	}
}

// installWindowHandler defines the on<typ> handler property of
// installWindowHandlers on the global object.
func (s *jswaniSession) installWindowHandler(typ string) {
	global := s.vm.GlobalObject()
	prop := "on" + typ
	slot := s.windowHandlerSlot(prop)
	getter := func() jswani.Value { return slot.value }
	setter := func(v jswani.Value) {
		s.setWindowHandlerProperty(prop, v)
		if _, ok := jswani.AssertFunction(v); !ok {
			return
		}
		if slot.registered {
			return
		}
		slot.registered = true
		s.listeners[s.winNode] = append(s.listeners[s.winNode], s.windowHandlerListener(prop, typ, slot, global.Val()))
	}
	_ = global.DefineAccessorProperty(prop, s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
}

// windowHandlerListener builds the stable wrapper listener behind the
// on<typ> handler slot of a window (the top-level window, or a frame
// window, Issue #881): it reads the slot's current value at call time
// and calls it with this = thisVal, in the OnErrorEventHandler form for
// an ErrorEvent on "error". A handler exception is reported to the
// handler's own realm (Issue #881); an interrupt is only logged.
func (s *jswaniSession) windowHandlerListener(prop, typ string, slot *windowHandlerSlot, thisVal jswani.Value) *listener {
	wrapperVal := s.vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		fn, ok := jswani.AssertFunction(slot.value)
		if !ok {
			return jswani.Undefined()
		}
		args := []jswani.Value{call.Argument(0)}
		var evObj *jswani.Object
		isErrorEvent := false
		if typ == "error" {
			evObj, _ = call.Argument(0).AsObject()
			isErrorEvent = evObj != nil && s.evProtos != nil && s.evProtos.error != nil &&
				eventStateOf(evObj) != nil && isPrototypeIn(evObj, s.evProtos.error)
			if isErrorEvent {
				args = []jswani.Value{evObj.Get("message"), evObj.Get("filename"),
					evObj.Get("lineno"), evObj.Get("colno"), evObj.Get("error")}
			}
		}
		result, err := fn(thisVal, args...)
		if err != nil {
			s.windowHandlerError(prop, slot, err)
			return jswani.Undefined()
		}
		if isErrorEvent && !result.IsZero() && result.StrictEquals(s.vm.ToValue(true)) {
			if st := eventStateOf(evObj); st != nil && st.cancelable && !st.inPassive {
				st.prevented = true
			}
		}
		return jswani.Undefined()
	})
	wrapper, _ := jswani.AssertFunction(wrapperVal)
	return &listener{typ: typ, val: wrapperVal, fn: wrapper, slot: slot}
}

// windowHandlerError routes an error thrown by the handler in slot.
// A JS exception from a handler whose callback belongs to another
// realm is reported to that realm's own global (reportExceptionFor,
// Issue #881): the HTML Standard's "report an exception" targets the
// callback's realm, as event-global-is-still-set-when-reporting-
// exception-onerror pins down. When the handler's home is this window
// (or unknown) the exception is swallowed: an error handler throwing
// on its own window must not re-report to that same window, the
// long-standing anti-recursion behaviour for error events that
// TestWindowOnErrorAndRestore pins. Interrupts are only logged.
func (s *jswaniSession) windowHandlerError(prop string, slot *windowHandlerSlot, err error) {
	var ie *jswani.InterruptedError
	if errors.As(err, &ie) {
		s.log("error", prop+": "+ie.Error())
		return
	}
	if home := s.valueHome(slot.value); home != nil && home != s {
		if ex, ok := err.(*jswani.Exception); ok {
			s.reportExceptionFor(home, ex.Value())
		}
	}
}

// isPrototypeIn reports whether proto is on o's prototype chain.
func isPrototypeIn(o, proto *jswani.Object) bool {
	for p := o.Prototype(); p != nil; p = p.Prototype() {
		if p == proto {
			return true
		}
	}
	return false
}

// installWindowEvent defines window.event, the legacy current event
// (Issue #881): an own accessor of the global object that returns
// the event being dispatched (undefined between dispatches and while
// a listener inside a shadow tree runs). It is [Replaceable]: once a
// script assigns to it, the assigned value is returned from then on.
func (s *jswaniSession) installWindowEvent() {
	getter := func() jswani.Value {
		if s.eventReplaced {
			return s.eventReplacedVal
		}
		if s.curEvent.IsZero() {
			return jswani.Undefined()
		}
		return s.curEvent
	}
	setter := func(v jswani.Value) {
		s.eventReplaced = true
		s.eventReplacedVal = v
	}
	_ = s.vm.GlobalObject().DefineAccessorProperty("event", s.vm.ToValue(getter), s.vm.ToValue(setter), jswani.FLAG_TRUE, jswani.FLAG_TRUE)
}

// pushCurrentEvent makes v the current event (window.event) and
// returns the function that restores the previous one, so nested
// dispatches unwind correctly.
func (s *jswaniSession) pushCurrentEvent(v jswani.Value) func() {
	prev := s.curEvent
	s.curEvent = v
	return func() { s.curEvent = prev }
}

// pushEventForRealm sets the current event of the realm listener l
// runs in, for the duration of one listener call, and returns the
// restore function (Issue #881): window.event is per global, so a
// listener of a frame realm sees the event on the frame's window
// (translated across the bridge), not on this one. The realm is the
// callback's home, or for a window handler wrapper the home of the
// handler in its slot. Inside a shadow tree nothing is set (the HTML
// invoke rule), nor for a realm the bridge does not reach directly.
func (s *jswaniSession) pushEventForRealm(l *listener, ev *jswani.Object, shadow bool) func() {
	if shadow {
		return func() {}
	}
	home := l.home
	if l.slot != nil {
		if h := s.valueHome(l.slot.value); h != nil {
			home = h
		}
	}
	if home == nil || home == s {
		return s.pushCurrentEvent(ev.Val())
	}
	if fr := s.directFrameOf(home); fr != nil && home.bridge != nil {
		b := home.bridge
		translated := b.toSubValue(ev.Val())
		var restore func()
		b.intoSub(func() { restore = home.pushCurrentEvent(translated) })
		return func() {
			b.intoSub(func() {
				if restore != nil {
					restore()
				}
			})
		}
	}
	if p := s.frameParent; p != nil && p == home && s.bridge != nil {
		b := s.bridge
		var restore func()
		b.into(p, func() { restore = p.pushCurrentEvent(b.toParentValue(ev.Val())) })
		return func() {
			b.into(p, func() {
				if restore != nil {
					restore()
				}
			})
		}
	}
	return func() {}
}

// listenerOptions reads the third add/removeEventListener argument:
// a boolean (capture) or an options object ({capture, once}).
func listenerOptions(v jswani.Value) (capture, once bool) {
	capture, once, _, _ = listenerOptionsP(v)
	return capture, once
}

// listenerOptionsP is listenerOptions plus the passive option.
// passiveSet is false unless the options object has a "passive"
// property that is not undefined.
func listenerOptionsP(v jswani.Value) (capture, once, passive, passiveSet bool) {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return false, false, false, false
	}
	if o, ok := v.AsObject(); ok {
		if c := o.Get("capture"); !c.IsZero() {
			capture = c.ToBoolean()
		}
		if c := o.Get("once"); !c.IsZero() {
			once = c.ToBoolean()
		}
		if c := o.Get("passive"); !c.IsZero() && !jswani.IsUndefined(c) {
			passive, passiveSet = c.ToBoolean(), true
		}
		return capture, once, passive, passiveSet
	}
	return v.ToBoolean(), false, false, false
}

// listenerCallback converts the callback argument of an
// addEventListener call (the WebIDL EventListener callback
// interface): null or undefined means "no listener" and reports
// ok=false. A callable is returned as fn. Any other object is an
// EventListener object: fn is nil, and its handleEvent property
// is resolved at dispatch time (see callListener). Anything else
// is a TypeError, as WebIDL requires.
func (s *jswaniSession) listenerCallback(v jswani.Value) (fn jswani.Callable, ok bool) {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil, false
	}
	if fn, isFn := jswani.AssertFunction(v); isFn {
		return fn, true
	}
	if _, isObj := v.AsObject(); isObj {
		return nil, true
	}
	panic(s.vm.NewTypeError("addEventListener: callback is not callable"))
}

// defaultPassive resolves the effective passive flag of a new listener
// on n: an explicit option wins; otherwise touchstart / touchmove /
// wheel (and the legacy mousewheel) listeners on the root-level
// targets (window, document, html, body) are passive, as in browsers.
// touchend is deliberately not in the list: the intervention does not
// cover it (WPT dom/events/passive-by-default.html).
func (s *jswaniSession) defaultPassive(n *dom.Node, typ string, passiveSet, passive bool) bool {
	if passiveSet {
		return passive
	}
	switch typ {
	case "touchstart", "touchmove", "wheel", "mousewheel":
	default:
		return false
	}
	if n == nil {
		return false
	}
	return n == s.winNode || n == s.docNode || n == s.b.root || n.Tag == "html" || n.Tag == "body" || s.standinDocs[n] != nil
}

// docStandinFor returns the listener-table key standing for a
// document other than the session's main document (a clone, a
// new Document(), a createHTMLDocument result): such a document
// is an event target in its own right, and events dispatched in
// its tree propagate to it (Issue #881).
func (s *jswaniSession) docStandinFor(docObj *jswani.Object) *dom.Node {
	if s.docStandins == nil {
		s.docStandins = map[*jswani.Object]*dom.Node{}
		s.standinDocs = map[*dom.Node]*jswani.Object{}
	}
	if n, ok := s.docStandins[docObj]; ok {
		return n
	}
	n := &dom.Node{}
	s.docStandins[docObj] = n
	s.standinDocs[n] = docObj
	return n
}

// addEventMethods gives o (the JS object of n, or of document when n is
// docNode) addEventListener and removeEventListener.
func (s *jswaniSession) addEventMethods(o *jswani.Object, n *dom.Node) {
	o.Set("addEventListener", func(call jswani.FunctionCall) jswani.Value {
		typ := call.Argument(0).String()
		capture, once, passive, passiveSet := listenerOptionsP(call.Argument(2))
		fn, ok := s.listenerCallback(call.Argument(1))
		if !ok {
			return jswani.Undefined()
		}
		for _, l := range s.listeners[n] {
			if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
				return jswani.Undefined() // same listener twice is a no-op
			}
		}
		s.listeners[n] = append(s.listeners[n], &listener{typ: typ, val: call.Argument(1), fn: fn, capture: capture, once: once,
			passive: s.defaultPassive(n, typ, passiveSet, passive), home: s.valueHome(call.Argument(1))})
		return jswani.Undefined()
	})
	o.Set("removeEventListener", func(call jswani.FunctionCall) jswani.Value {
		typ := call.Argument(0).String()
		capture, _ := listenerOptions(call.Argument(2))
		for _, l := range s.listeners[n] {
			if l.typ == typ && l.capture == capture && l.val.StrictEquals(call.Argument(1)) {
				s.removeListener(n, l)
				break
			}
		}
		return jswani.Undefined()
	})
}

// loop is the event loop: it runs submitted jobs and due timers until Close.
// goid returns the current goroutine's id, parsed from its stack
// header. It only distinguishes the loop goroutine from all others.
func goid() int64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	fields := strings.Fields(string(buf[:n]))
	if len(fields) >= 2 {
		if id, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
			return id
		}
	}
	return -1
}

func (s *jswaniSession) loop() {
	s.loopID.Store(goid())
	defer close(s.done)
	// servicedLast records that the previous turn serviced host work
	// (quit / job / due timers) while tasks were pending.
	servicedLast := false
	for {
		if len(s.tasks) > 0 {
			// Alternate between waiting host work and tasks (Issue #569): a
			// pending task runs at least every other loop turn, and waiting
			// host work is delayed by at most one task, so neither a task
			// stream nor a self-re-registering timer or job stream starves
			// the other.
			if !servicedLast {
				select {
				case <-s.quit:
					return
				case job := <-s.jobs:
					s.interruptFlag.Store(false)
					job()
					servicedLast = true
					continue
				default:
				}
				if t := s.earliest(); t != nil && !t.when.After(s.clk.Now()) {
					s.fireDue()
					servicedLast = true
					continue
				}
			}
			// Exactly one task per loop turn. Mark active before
			// decrementing pendingTasks so Busy() never observes a
			// brief false gap between dequeue and execution.
			task := s.tasks[0]
			s.tasks[0] = queuedTask{}
			s.tasks = s.tasks[1:]
			s.activeJobs.Add(1)
			s.pendingTasks.Add(-1)
			s.runJobNamed(task.name, task.fn)
			s.activeJobs.Add(-1)
			servicedLast = false
			continue
		}
		servicedLast = false
		var tm clockTimer
		var fire <-chan time.Time
		if t := s.earliest(); t != nil {
			tm = s.clk.NewTimer(t.when.Sub(s.clk.Now()))
			fire = tm.C()
		}
		select {
		case <-s.quit:
			if tm != nil {
				tm.Stop()
			}
			return
		case job := <-s.jobs:
			s.interruptFlag.Store(false)
			job()
		case <-fire:
			s.fireDue()
		}
		if tm != nil {
			tm.Stop()
		}
	}
}

// enqueueTask queues fn to run as its own job on a later loop turn
// (Issue #569). It is only called on the loop goroutine, where all JS
// runs, so no wakeup is needed: the loop blocks only when the queue is
// empty.
func (s *jswaniSession) enqueueTask(fn func()) {
	s.enqueueTaskNamed("task", fn)
}

func (s *jswaniSession) enqueueTaskNamed(name string, fn func()) {
	s.tasks = append(s.tasks, queuedTask{name: name, fn: fn})
	s.pendingTasks.Add(1)
}

// earliest returns the next timer to fire, or nil.
func (s *jswaniSession) earliest() *jsTimer {
	var best *jsTimer
	for _, t := range s.timers {
		if best == nil || t.when.Before(best.when) || (t.when.Equal(best.when) && t.seq < best.seq) {
			best = t
		}
	}
	return best
}

// fireDue runs the timers that are due now, in order. Timers a callback
// schedules wait for the next turn of the loop, so setTimeout(f, 0)
// recursion cannot starve other jobs.
func (s *jswaniSession) fireDue() {
	defer s.interruptFlag.Store(false)
	now := s.clk.Now()
	var due []*jsTimer
	for _, t := range s.timers {
		if !t.when.After(now) {
			due = append(due, t)
		}
	}
	sort.Slice(due, func(i, j int) bool {
		if !due[i].when.Equal(due[j].when) {
			return due[i].when.Before(due[j].when)
		}
		return due[i].seq < due[j].seq
	})
	for _, t := range due {
		select {
		case <-s.quit:
			return
		default:
		}
		if s.interruptFlag.Swap(false) {
			return
		}
		if s.timers[t.id] != t { // cleared by an earlier callback
			continue
		}
		if t.every > 0 {
			// Re-arm before running so clearInterval from the callback wins.
			t.when = s.clk.Now().Add(t.every)
			s.nextSeq++
			t.seq = s.nextSeq
		} else {
			delete(s.timers, t.id)
		}
		name := t.name
		if name == "" {
			if t.every > 0 {
				name = "setInterval"
			} else {
				name = "setTimeout"
			}
		}
		args := t.args
		if t.makeArgs != nil {
			args = t.makeArgs()
		}
		s.runJobNamed(name, func() { s.call(name, t.fn, jswani.Undefined(), args...) })
	}
}

// runJob runs fn under the time limit and the per-job memory growth
// policy (runGuardedDelta), then resyncs the document and notifies the host. A runJob job always counts as
// document-dirty: it ran script code the session cannot audit.
// Queued microtasks are drained at the end of the job (a microtask
// checkpoint), inside the job's time budget.
func (s *jswaniSession) runJob(fn func()) {
	s.runJobNamed("other", fn)
}

func (s *jswaniSession) runJobNamed(kind string, fn func()) {
	s.activeJobs.Add(1)
	defer s.activeJobs.Add(-1)
	prof := loadprofile.Active()
	var start time.Time
	if prof != nil {
		start = time.Now()
	}
	s.runGuardedDeltaNamed(kind, s.timeLimit, func() {
		fn()
		// Skip observer re-evaluation and microtask drain when the
		// session is closing or the job was explicitly interrupted by
		// a settle timeout, so we do not trigger an extra layout pass
		// after timing out (Issue #706).
		if s.interruptFlag.Load() {
			return
		}
		select {
		case <-s.quit:
			return
		default:
		}
		// ResizeObserver re-evaluation does not depend on a
		// MutationObserver being registered: every job end is a
		// checkpoint, and its deliveries drain below (Issue #492,
		// Sol review).
		s.evaluateResizeObservers()
		s.drainMicrotasks()
	})
	s.jobDirty = true
	s.finishJob()
	if prof != nil {
		if kind == "" {
			kind = "other"
		}
		prof.AddCount("script.job."+kind, 1)
		prof.AddCount("script.jobMs."+kind, time.Since(start).Milliseconds())
	}
}

// runJobMaybe is runJob for host dispatches that may turn out to
// be no-ops: fn reports whether anything renderable happened (a
// listener ran or prevented the default). The job still finishes
// normally — JobsDone moves and the job-done callback fires, as
// hosts wait on both — but it does not count toward DirtyJobs
// when nothing ran, so the viewer does not relayout the whole
// page for a key press or click no script listened to (Issue
// #286 review follow-up). It uses the same memory policy as runJob.
func (s *jswaniSession) runJobMaybe(fn func() bool) {
	s.activeJobs.Add(1)
	defer s.activeJobs.Add(-1)
	dirty := false
	s.runGuardedDelta(s.timeLimit, func() { dirty = fn(); s.drainMicrotasks() })
	if dirty {
		s.jobDirty = true
	}
	s.finishJob()
}

// drainMicrotasks runs queued queueMicrotask callbacks in FIFO order
// until the queue is empty: a microtask checkpoint. A callback that
// throws is logged and draining continues, matching how a throwing
// microtask does not stop the queue in a browser. It returns the
// watchdog interrupt when a callback was interrupted (time or
// memory limit), in which case draining stops and the rest stay
// queued; it returns nil when the queue drained normally. Callers
// that only care about completion ignore the result.
func (s *jswaniSession) drainMicrotasks() (interrupt *jswani.InterruptedError) {
	for len(s.microtasks) > 0 {
		fn := s.microtasks[0]
		s.microtasks = s.microtasks[1:]
		if _, err := fn(jswani.Undefined()); err != nil {
			if ie, isInt := err.(*jswani.InterruptedError); isInt {
				return ie
			}
			s.log("error", fmt.Sprintf("queueMicrotask: %s", formatJSError(err)))
		}
	}
	s.microtasks = nil
	return nil
}

// memoryLimitStopsLoad applies the memory-limit policy after a
// script (or its microtask drain) was stopped by the memory
// watchdog: the watchdog samples the process heap, which includes
// unreachable allocations left by the interrupted script, so the
// heap is re-measured after a collection. It logs the outcome and
// reports whether the page load must stop: later scripts are skipped
// only when the heap stays at the absolute ceiling, or above the
// script's start heap plus memLimit, i.e. the script itself keeps more
// than its budget alive. A process whose baseline heap is merely high
// (font caches, other tabs) must not lose the rest of the page
// (Issue #779). A runaway script is still caught by this check.
func (s *jswaniSession) memoryLimitStopsLoad(name string, interrupted *jswani.InterruptedError) bool {
	runtime.GC()
	if s.memLimit == 0 {
		s.log("error", fmt.Sprintf("%s: %v (script stopped; continuing page load)", name, interrupted))
		return false
	}
	heap := s.heapAlloc()
	if heap < s.memLimit*memCeilingFactor && heap <= s.guardBaseline+s.memLimit {
		s.log("error", fmt.Sprintf("%s: %v (script stopped; continuing page load)", name, interrupted))
		return false
	}
	s.log("error", fmt.Sprintf("%s: %v (remaining scripts skipped)", name, interrupted))
	return true
}

// runGuardedDelta runs fn under the per-job growth policy of
// guardDelta and returns how long the guard spent paused (a modal
// dialog waiting for the user), so callers that keep their own
// deadline across several guarded runs can extend it.
func (s *jswaniSession) runGuardedDelta(limit time.Duration, fn func()) time.Duration {
	return s.runGuardedDeltaNamed("", limit, fn)
}

// runGuardedDeltaNamed is runGuardedDelta with the job's name,
// which a limit firing during the job is recorded against
// (JobLimitEvent.Job).
func (s *jswaniSession) runGuardedDeltaNamed(name string, limit time.Duration, fn func()) time.Duration {
	g := s.guardDelta(limit)
	g.jobName = name
	return s.runWithGuard(g, fn)
}

func (s *jswaniSession) runWithGuard(g *guardState, fn func()) time.Duration {
	s.guardMu.Lock()
	s.curGuard = g
	s.guardMu.Unlock()
	if s.closing.Load() {
		// close already interrupted whatever job was current then; a
		// job starting now (e.g. a timer that came due in between) must
		// not run on until its own time limit, and the previous job's
		// ClearInterrupt below would have wiped a pending interrupt
		// anyway. Interrupt this job before it starts.
		s.vm.Interrupt("session closed")
	}
	if s.interruptFlag.Load() {
		// A host Interrupt that arrived after this job became visible
		// as busy but before its guard was installed above found no
		// current guard to interrupt, so nothing would stop the job:
		// it would spin until its own time limit. The request is
		// latched in interruptFlag; honor it before the job starts,
		// like the closing case above.
		s.vm.Interrupt("time limit exceeded")
	}
	fn()
	g.stop()
	// Report the time-watchdog stages that fired during this job. The
	// timer goroutine cannot call s.log (it is not goroutine-safe), so
	// the stages are logged here, on the loop goroutine, at job end.
	g.mu.Lock()
	stage := g.stage
	memFired := g.memFired
	g.mu.Unlock()
	if stage > 3 {
		stage = 3
	}
	for st := 1; st <= stage; st++ {
		s.log("error", timeLimitStageMessage(st))
	}
	// The same firings in structured form, for hosts that judge the
	// job's output (Issue #888): a catchable stage-1 interrupt can be
	// swallowed by the job itself, so the log text and the job's own
	// results are the only other places it shows.
	if stage > 0 {
		s.recordLimitEvent(JobLimitEvent{Kind: "time", Stage: stage, Job: g.jobName})
	}
	if memFired {
		s.recordLimitEvent(JobLimitEvent{Kind: "memory", Job: g.jobName})
	}
	s.guardMu.Lock()
	if s.curGuard == g {
		s.curGuard = nil
	}
	s.guardMu.Unlock()
	s.vm.ClearInterrupt()
	return g.pausedTotal()
}

// recordLimitEvent appends one firing to the session's structured
// limit record. It runs on the loop goroutine at job end.
func (s *jswaniSession) recordLimitEvent(e JobLimitEvent) {
	s.limitMu.Lock()
	s.limitEvents = append(s.limitEvents, e)
	s.limitMu.Unlock()
}

// jobLimitEvents returns this session's recorded limit firings plus
// its frame sub-sessions', each session's events in firing order.
func (s *jswaniSession) jobLimitEvents() []JobLimitEvent {
	s.limitMu.Lock()
	out := append([]JobLimitEvent(nil), s.limitEvents...)
	s.limitMu.Unlock()
	for _, sub := range s.subs() {
		out = append(out, sub.jobLimitEvents()...)
	}
	return out
}

// pauseGuard suspends the current job's watchdog while a modal dialog
// waits for the user (Issue #308). It is a no-op between jobs.
func (s *jswaniSession) pauseGuard() {
	s.guardMu.Lock()
	g := s.curGuard
	s.guardMu.Unlock()
	if g != nil {
		g.pause()
	}
}

// resumeGuard restarts the watchdog paused by pauseGuard, with the
// time that was left when it paused.
func (s *jswaniSession) resumeGuard() {
	s.guardMu.Lock()
	g := s.curGuard
	s.guardMu.Unlock()
	if g != nil {
		g.resume()
	}
}

// interruptCurrent interrupts the job currently running on the loop
// goroutine, if any, honoring pause state.
func (s *jswaniSession) interruptCurrent(msg string) {
	s.guardMu.Lock()
	g := s.curGuard
	s.guardMu.Unlock()
	if g != nil {
		g.interrupt(msg)
	}
}

// forceInterruptCurrent interrupts the current job even while paused
// (used when closing the session).
func (s *jswaniSession) forceInterruptCurrent(msg string) {
	s.guardMu.Lock()
	g := s.curGuard
	s.guardMu.Unlock()
	if g != nil {
		g.mu.Lock()
		if !g.finished {
			s.vm.Interrupt(msg)
		}
		g.mu.Unlock()
	}
}

func (s *jswaniSession) finishJob() {
	canvasChanged := s.publishCanvases()
	resyncDocument(s.doc, s.b.root)
	s.jobsDoneN.Add(1)
	if canvasChanged || s.docMutations != s.docMutationsSeen {
		s.mutJobsN.Add(1)
		s.docMutationsSeen = s.docMutations
	}
	if s.jobDirty {
		s.dirtyJobsN.Add(1)
		s.jobDirty = false
	}
	s.cbMu.Lock()
	f := s.onJobDone
	s.cbMu.Unlock()
	if f != nil {
		f()
	}
}

// guardState is one job's time and memory watchdog. A modal dialog
// pauses it (Issue #308): the time a human spends reading and answering
// a dialog is not script execution time, so it must not consume the
// job's budget — otherwise every script that waits for an answer
// longer than the limit would be interrupted the moment the dialog
// closes.
type guardState struct {
	mu        sync.Mutex
	timer     *time.Timer
	deadline  time.Time
	remaining time.Duration
	paused    bool
	pausedAt  time.Time
	pausedFor time.Duration
	finished  bool
	interrupt func(string)
	done      chan struct{}
	// memThreshold is the process heap size (HeapAlloc) above which
	// the watchdog interrupts the job; 0 disables the memory watchdog.
	memThreshold uint64
	// limit is the job's time limit; each grace period of the staged time
	// watchdog derives from it.
	limit time.Duration
	// stage is how far the time watchdog has escalated: 0 = nothing
	// delivered yet, 1 = catchable interrupt delivered, 2 = hard
	// interrupt delivered, 3 = final interrupt delivered (the timer
	// keeps re-delivering at stage 3 until the job ends, so a job
	// that outlives a delivery — e.g. it was stuck in a native call
	// while the stages fired, or it runs several outermost calls
	// under this guard — is still stopped). The memory watchdog is
	// never staged.
	stage int
	// jobName names the job this guard watches (a script name, a
	// timer or task kind, "other"); a limit firing is recorded
	// against it in the session's JobLimitEvents (Issue #888).
	jobName string
	// memFired records that the memory watchdog fired during this
	// job (set by fireMemoryLimit), so runWithGuard can add the
	// firing to the session's JobLimitEvents. Guarded by mu.
	memFired bool
}

// fireMemoryLimit records and delivers a memory-limit interrupt:
// the watchdog's decision to fire is what runWithGuard reports, so
// the record is made here, at the two watchdog call sites, rather
// than in interrupt (which also carries host-requested interrupts
// that are not limit firings).
func (g *guardState) fireMemoryLimit() {
	g.mu.Lock()
	g.memFired = true
	g.mu.Unlock()
	g.interrupt("memory limit exceeded")
}

// pause stops the time limit clock and suspends memory sampling,
// remembering how much time was left.
func (g *guardState) pause() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.finished || g.paused {
		return
	}
	g.paused = true
	g.pausedAt = time.Now()
	g.remaining = time.Until(g.deadline)
	if g.remaining < 0 {
		g.remaining = 0
	}
	g.timer.Stop()
}

// resume restarts the clock with the time pause remembered.
func (g *guardState) resume() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.finished || !g.paused {
		return
	}
	g.paused = false
	g.pausedFor += time.Since(g.pausedAt)
	g.deadline = time.Now().Add(g.remaining)
	g.timer.Reset(g.remaining)
}

func (g *guardState) isPaused() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.paused
}

// pausedTotal reports the total time the guard spent paused.
func (g *guardState) pausedTotal() time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pausedFor
}

// stop disarms the watchdog. After it returns, no late interrupt can
// reach the runtime.
func (g *guardState) stop() {
	g.timer.Stop()
	if g.done != nil {
		close(g.done)
	}
	g.mu.Lock()
	g.finished = true
	g.mu.Unlock()
}

// guardDelta arms the time limit and a growth-based memory watchdog
// (Issue #496). The threshold is the heap at the start of the job plus
// memLimit, so a page whose live heap legitimately sits above memLimit
// does not have every later job interrupted. The threshold is capped at
// memCeilingFactor * memLimit, an absolute backstop against slow leaks
// that grow the heap by just under the budget in each job. A job that
// starts with the heap already at the ceiling is interrupted before it
// runs: the watchdog's first sample is 25ms in, so a chain of shorter
// jobs could otherwise cross the ceiling without ever being sampled.
func (s *jswaniSession) guardDelta(limit time.Duration) *guardState {
	var threshold uint64
	var heap uint64
	if s.memLimit > 0 {
		ceiling := s.memLimit * memCeilingFactor
		heap = s.heapAlloc()
		collected := false
		if heap > s.memLimit && s.mayCollectBaseline() {
			// HeapAlloc includes garbage; collect so the baseline is
			// the live heap exactly when it is high enough to matter.
			// Collecting on every job costs ~300ms on a large heap, so
			// within baselineCollectMinInterval the raw HeapAlloc
			// (garbage included) is reused as the baseline. That only
			// makes the growth budget slightly more lenient, bounded by
			// the garbage accumulated within the interval; the watchdog
			// still collects before interrupting, so the interrupt
			// decision stays exact.
			s.collectGC()
			heap = s.heapAlloc()
			collected = true
		}
		if heap >= ceiling && !collected {
			// A garbage-inflated reading must not trip the ceiling:
			// collect regardless of the throttle before deciding.
			s.lastBaselineCollect.Store(time.Now().UnixNano())
			s.collectGC()
			heap = s.heapAlloc()
		}
		threshold = min(heap+s.memLimit, ceiling)
		s.guardBaseline = heap
	}
	g := s.newGuard(limit, threshold)
	if heap >= s.memLimit*memCeilingFactor && s.memLimit > 0 {
		g.fireMemoryLimit()
	}
	return g
}

// baselineCollectMinInterval is the minimum interval between forced
// baseline collections in guardDelta.
const baselineCollectMinInterval = time.Second

// mayCollectBaseline reports whether guardDelta may force a baseline
// collection now, and if so records the time of that collection.
func (s *jswaniSession) mayCollectBaseline() bool {
	now := time.Now().UnixNano()
	last := s.lastBaselineCollect.Load()
	if now-last < int64(baselineCollectMinInterval) {
		return false
	}
	return s.lastBaselineCollect.CompareAndSwap(last, now)
}

// newGuard builds a guard with the time limit and, when memThreshold is
// non-zero, a watchdog that samples the process heap against it.
func (s *jswaniSession) newGuard(limit time.Duration, memThreshold uint64) *guardState {
	g := &guardState{deadline: time.Now().Add(limit), memThreshold: memThreshold, limit: limit}
	g.interrupt = func(msg string) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if !g.finished && !g.paused {
			s.vm.Interrupt(msg)
		}
	}
	// The timer keeps this callback across resume's Reset.
	g.timer = time.AfterFunc(limit, func() { g.fireTimeLimit(s) })
	if memThreshold > 0 {
		g.done = make(chan struct{})
		done := g.done
		go func() {
			tick := time.NewTicker(25 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-done:
					return
				case <-tick.C:
					if g.isPaused() {
						continue
					}
					s.geometryMu.Lock()
					heapNow := s.heapAlloc()
					if heapNow > memThreshold {
						// HeapAlloc includes garbage, such as what a
						// geometry layout leaves behind: count only what
						// survives a collection.
						runtime.GC()
						heapNow = s.heapAlloc()
					}
					s.geometryMu.Unlock()
					if heapNow > memThreshold {
						g.fireMemoryLimit()
						return
					}
				}
			}
		}()
	}
	return g
}

// fireTimeLimit is the time watchdog's timer callback. It escalates one
// stage per firing: a catchable interrupt, then (after a grace equal to
// the limit) the uncatchable one that still runs finally blocks, then
// (after hardInterruptGrace) the one that abandons finally blocks. At
// the final stage the timer keeps re-arming and re-delivering every
// hardInterruptGrace until the job ends: a delivery can be missed (the
// job was in a native call while the stages fired) or consumed by one
// of several outermost calls running under this guard, and the job
// must still be stopped. Nothing is delivered while the guard is
// finished or paused; resume re-arms the timer with the time left.
func (g *guardState) fireTimeLimit(s *jswaniSession) {
	g.mu.Lock()
	if g.finished || g.paused {
		g.mu.Unlock()
		return
	}
	g.stage++
	stage := g.stage
	if stage > 3 {
		stage = 3
	}
	switch stage {
	case 1:
		g.deadline = time.Now().Add(g.limit)
		g.timer.Reset(g.limit)
	case 2, 3:
		grace := hardInterruptGrace(g.limit)
		g.deadline = time.Now().Add(grace)
		g.timer.Reset(grace)
	}
	// Deliver under g.mu so stop() cannot be overtaken by a late interrupt.
	// The stage transition is only recorded here: s.log is not safe to
	// call from the timer goroutine, so runWithGuard logs the stages
	// that fired when the job ends, on the loop goroutine.
	s.vm.InterruptCatchable("time limit exceeded")
	g.mu.Unlock()
}

// timeLimitStageMessage describes one fired stage of the time watchdog
// for the session log.
func timeLimitStageMessage(stage int) string {
	switch stage {
	case 1:
		return "time limit exceeded: delivered as a catchable interrupt; the job may recover within the grace period"
	case 2:
		return "time limit exceeded: grace expired; interrupting the job"
	default:
		return "time limit exceeded: abandoning the job's cleanup"
	}
}

// formatJSError formats a jswani error for the console. For a JS exception,
// String() includes the stack trace; other errors use Error().
func formatJSError(err error) string {
	if ex, ok := err.(*jswani.Exception); ok {
		return strings.TrimRight(ex.String(), "\n")
	}
	return err.Error()
}

// call invokes fn, reporting an exception to the log. It returns true if
// the job was interrupted and should stop.
func (s *jswaniSession) call(name string, fn jswani.Callable, this jswani.Value, args ...jswani.Value) (interrupted bool) {
	_, err := fn(this, args...)
	if err == nil {
		return false
	}
	if _, ok := err.(*jswani.InterruptedError); ok {
		s.log("error", fmt.Sprintf("%s: %v", name, err))
		return true
	}
	s.log("error", fmt.Sprintf("%s: %s", name, formatJSError(err)))
	return false
}

// callListener invokes one event listener, following WebIDL's
// "call a user object's operation" for the EventListener callback
// interface: a callable callback is called directly with
// this = the current target; an object callback's handleEvent
// property is gotten fresh at every dispatch and called with
// this = the listener object itself. An exception — from the
// callback, from a throwing handleEvent getter, or for a
// non-callable handleEvent (a TypeError) — is reported as an
// error event on the window (see reportException) instead of
// propagating, as the DOM inner invoke step prescribes. It
// returns true only when the job was interrupted and the caller
// must stop dispatching.
func (s *jswaniSession) callListener(name string, l *listener, thisVal, evVal jswani.Value) (interrupted bool) {
	if l.fn != nil {
		_, err := l.fn(thisVal, evVal)
		return s.listenerError(name, l, err)
	}
	obj, _ := l.val.AsObject()
	if obj == nil {
		return false
	}
	var he jswani.Value
	if ex := s.vm.Try(func() { he = obj.Get("handleEvent") }); ex != nil {
		return s.listenerError(name, l, ex)
	}
	// Checking a revoked proxy for callability throws too (Issue #881).
	var fn jswani.Callable
	var ok bool
	if ex := s.vm.Try(func() { fn, ok = jswani.AssertFunction(he) }); ex != nil {
		return s.listenerError(name, l, ex)
	}
	if !ok {
		// The TypeError belongs to the listener's realm and goes to
		// that realm's window (Issue #881).
		const msg = "EventListener handleEvent is not callable"
		var tv jswani.Value
		if l.home != nil && l.home != s {
			tv = s.errorInRealm(l.home, msg)
		} else {
			tv = s.vm.NewTypeError(msg).Val()
		}
		s.reportExceptionFor(l.home, tv)
		return false
	}
	_, err := fn(l.val, evVal)
	return s.listenerError(name, l, err)
}

// listenerError routes an error from a listener invocation: an
// interrupt is only logged and stops the job; a JS exception is
// reported on the window of the listener's realm (Issue #881). It
// returns the interrupted flag.
func (s *jswaniSession) listenerError(name string, l *listener, err error) (interrupted bool) {
	if err == nil {
		return false
	}
	if _, ok := err.(*jswani.InterruptedError); ok {
		s.log("error", fmt.Sprintf("%s: %v", name, err))
		return true
	}
	if ex, ok := err.(*jswani.Exception); ok {
		var ie *jswani.InterruptedError
		if errors.As(ex, &ie) {
			s.log("error", fmt.Sprintf("%s: %v", name, ie))
			return true
		}
		v := ex.Value()
		if l != nil && l.home != nil && l.home != s {
			v = s.rehomeError(l.home, v)
			s.reportExceptionFor(l.home, v)
		} else {
			s.reportException(v)
		}
		return false
	}
	s.log("error", fmt.Sprintf("%s: %s", name, err.Error()))
	return false
}

// rehomeError returns the exception v a listener of realm home threw,
// as an error of that realm (Issue #881): a TypeError raised in this
// realm on the listener's behalf (an engine check while calling it) is
// replaced by a TypeError of home with the same message, translated
// back into this runtime. Other values are returned unchanged.
func (s *jswaniSession) rehomeError(home *jswaniSession, v jswani.Value) jswani.Value {
	if s.valueHome(v) == home {
		return v
	}
	o, ok := v.AsObject()
	if !ok || o == nil {
		return v
	}
	isTypeError, msg := false, ""
	_ = s.vm.Try(func() {
		if nv := o.Get("name"); !nv.IsZero() && nv.String() == "TypeError" {
			isTypeError = true
			if mv := o.Get("message"); !mv.IsZero() && !jswani.IsUndefined(mv) {
				msg = mv.String()
			}
		}
	})
	if !isTypeError {
		return v
	}
	return s.errorInRealm(home, msg)
}

// submit hands f to the loop and waits for it. It reports false, without
// running f, if the session is closed. The jobs channel is unbuffered, so
// a job the loop has taken always runs to completion.
func (s *jswaniSession) submit(f func()) bool {
	// A call from the loop goroutine itself (the log callback, the
	// OnJobDone callback, a host Sync nested in a job) would wait for
	// itself forever; run the work inline instead, which is exactly
	// where it belongs.
	if id := s.loopID.Load(); id != 0 && id == goid() {
		f()
		return true
	}
	ok := false
	if s.waitOnHost(func() { ok = s.submit(f) }) {
		return ok
	}
	// A parked session (see park) runs host work through its park job,
	// which is already waiting on the loop goroutine. If the park
	// ended while the work was being handed over, fall through to
	// the ordinary submit rather than dropping the work.
	if h := s.parkHandle(); h != nil && h.run(f) {
		return true
	}
	return s.submitRaw(f)
}

// beginNetwork marks the start of an asynchronous network request
// whose completion will be handed to the loop with submitNetworkJob
// (Issue #835). It must be called before the goroutine performing
// the request is launched, so Busy never observes the session as
// idle while the request is in flight.
func (s *jswaniSession) beginNetwork() {
	s.pendingNet.Add(1)
}

// endNetwork releases one beginNetwork count. It runs on the loop
// goroutine, from the completion closure submitNetworkJob builds, or
// from the requesting goroutine when the session was already closed
// and the completion closure will never run.
func (s *jswaniSession) endNetwork() {
	s.pendingNet.Add(-1)
}

// submitNetworkJob is submit for the completion of a request counted
// with beginNetwork: the count is held until the completion closure
// has run in full (so Busy covers the request and its job with no
// gap), and is released by the caller when submit reports the
// session was closed and the closure will not run.
func (s *jswaniSession) submitNetworkJob(f func()) {
	if s.submit(func() {
		defer s.endNetwork()
		f()
	}) {
		return
	}
	s.endNetwork()
}

// submitRaw is submit without the park routing: the park job itself
// is submitted this way, since the park it creates does not exist
// until the job runs.
func (s *jswaniSession) submitRaw(f func()) bool {
	fin := make(chan struct{})
	select {
	case s.jobs <- func() { defer close(fin); f() }:
	case <-s.quit:
		return false
	}
	<-fin
	return true
}

// parkHandle is one active park of a session (Issue #819): while a
// session is parked, its loop goroutine sits in the park job and runs
// only the functions handed to run, so a host goroutine can read the
// session's document tree (a viewer layout and rebuild inside the
// parent session's Sync) without racing the frame's own script jobs.
type parkHandle struct {
	req     chan func()
	release chan struct{}
	dead    chan struct{}
	started chan struct{}
}

// run executes f on the parked session's loop goroutine and waits for
// it. It reports false when the park has already ended.
func (h *parkHandle) run(f func()) bool {
	done := make(chan struct{})
	select {
	case h.req <- func() { defer close(done); f() }:
		<-done
		return true
	case <-h.dead:
		return false
	}
}

func (s *jswaniSession) parkHandle() *parkHandle {
	s.parkMu.Lock()
	defer s.parkMu.Unlock()
	return s.parkH
}

// parkSelf freezes this session's loop in a park job (refcounted: an
// outer park keeps inner parks in place). It waits until the park job
// is running, so on return no script job of this session can run
// until the matching unparkSelf.
func (s *jswaniSession) parkSelf() {
	s.parkMu.Lock()
	if s.parkDepth > 0 {
		// A park is being established (or is running): wait until
		// it has actually started so callers can rely on the
		// session being frozen once parkSelf returns.
		s.parkDepth++
		h := s.parkH
		s.parkMu.Unlock()
		select {
		case <-h.started:
		case <-s.done:
		}
		return
	}
	s.parkDepth = 1
	h := &parkHandle{req: make(chan func()), release: make(chan struct{}), dead: make(chan struct{}), started: make(chan struct{})}
	s.parkH = h
	s.parkMu.Unlock()
	go func() {
		ran := s.submitRaw(func() {
			close(h.started)
			defer close(h.dead)
			for {
				select {
				case fn := <-h.req:
					fn()
				case <-h.release:
					return
				case <-s.quit:
					return
				}
			}
		})
		if !ran {
			// The session closed before the park job could run:
			// release any run waiter instead of hanging it.
			close(h.dead)
		}
	}()
	select {
	case <-h.started:
	case <-s.done:
	}
}

// unparkSelf releases one level of parkSelf.
func (s *jswaniSession) unparkSelf() {
	s.parkMu.Lock()
	if s.parkDepth > 1 {
		s.parkDepth--
		s.parkMu.Unlock()
		return
	}
	s.parkDepth = 0
	h := s.parkH
	s.parkH = nil
	s.parkMu.Unlock()
	if h == nil {
		return
	}
	close(h.release)
	<-h.dead
}

// parkDescendants parks every sub-session, deepest first, so the
// whole frame tree of sessions is frozen. It returns the sessions
// it parked so the caller releases exactly the same set.
func (s *jswaniSession) parkDescendants() []*jswaniSession {
	var parked []*jswaniSession
	for _, sub := range s.subs() {
		parked = append(parked, sub.parkDescendants()...)
		sub.parkSelf()
		parked = append(parked, sub)
	}
	return parked
}

// unparkDescendants releases the sessions parkDescendants parked.
func unparkDescendants(parked []*jswaniSession) {
	for _, sub := range parked {
		sub.unparkSelf()
	}
}

// setReferrer records the referring document's URL for
// document.referrer. It goes through the job queue like the other
// host settings, so a value set before Run is in place before the
// initial scripts execute.
func (s *jswaniSession) setReferrer(u string) {
	s.submit(func() { s.referrer = u })
}

// setUserAgent records the host-configured User-Agent. Unlike the
// loop-owned settings it is applied directly under uaMu (the same
// pattern as setHTTPClient): requests sent from helper goroutines read
// it too, and the host sets it before the initial scripts run, so no
// job-queue ordering is needed.
func (s *jswaniSession) setUserAgent(u string) {
	s.uaMu.Lock()
	s.userAgent = u
	s.uaMu.Unlock()
}

// ua returns the session's effective User-Agent: the host-configured
// value, or DefaultUserAgent when none was set.
func (s *jswaniSession) ua() string {
	s.uaMu.Lock()
	u := s.userAgent
	s.uaMu.Unlock()
	return ResolveUserAgent(u)
}

// setLanguages records the host-configured language list, under uaMu
// for the same reason as setUserAgent. An empty list means "not set".
func (s *jswaniSession) setLanguages(langs []string) {
	s.uaMu.Lock()
	s.langs = append([]string(nil), langs...)
	s.uaMu.Unlock()
}

// languages returns a copy of the session's effective language list:
// the host-configured one, or DefaultLanguages when none was set. The
// default is resolved once per session and memoized (see defLangs).
func (s *jswaniSession) languages() []string {
	s.uaMu.Lock()
	defer s.uaMu.Unlock()
	if len(s.langs) == 0 {
		if s.defLangs == nil {
			s.defLangs = DefaultLanguages()
		}
		return append([]string(nil), s.defLangs...)
	}
	return append([]string(nil), s.langs...)
}

// acceptLanguage returns the default Accept-Language header value of
// the session's own requests.
func (s *jswaniSession) acceptLanguage() string {
	return AcceptLanguageHeader(s.languages())
}

// setViewport updates the size scripts see and, once the initial
// scripts have started, fires "resize" on window when it changed.
func (s *jswaniSession) setViewport(w, h float64) {
	if w <= 0 || h <= 0 {
		return
	}
	s.submit(func() {
		if w == s.viewW && h == s.viewH {
			// Same size, but the host lays the page out differently
			// (a text zoom, Issue #997): boxes may have moved.
			s.evaluateIntersectionObservers()
			s.evaluateResizeObservers()
			return
		}
		s.viewW, s.viewH = w, h
		s.applyViewport()
		s.evaluateIntersectionObservers()
		s.evaluateResizeObservers()
		if s.initialRan {
			s.runJob(func() {
				s.fireWindowEvent("resize", nil)
				s.fireMediaChanges()
			})
		} else {
			s.syncMediaMatches()
		}
	})
}

// applyViewport writes the viewport size into the window and screen
// globals. It runs on the loop goroutine.
func (s *jswaniSession) applyViewport() {
	g := s.vm.GlobalObject()
	w, h := s.viewW, s.viewH
	_ = g.Set("innerWidth", w)
	_ = g.Set("innerHeight", h)
	_ = g.Set("outerWidth", w)
	_ = g.Set("outerHeight", h)
	if scr, ok := g.Get("screen").AsObject(); ok {
		for k, v := range map[string]float64{"width": w, "height": h, "availWidth": w, "availHeight": h} {
			_ = scr.Set(k, v)
		}
	}
}

func (s *jswaniSession) setGeometry(f func(*dom.Node) Geometry) {
	s.submit(func() {
		if f == nil {
			s.b.geometry = nil
			return
		}
		s.b.geometry = func(n *dom.Node) Geometry {
			// Host layout can temporarily allocate fonts and image data.
			// Sample the JS budget outside this synchronous host call.
			s.geometryMu.Lock()
			defer s.geometryMu.Unlock()
			return f(n)
		}
	})
}

// document returns the session's parsed document.
func (s *jswaniSession) document() *dom.Document { return s.doc }

// sync runs fn on the loop like submit, but first parks every
// sub-session for the duration (Issue #819): hosts use Sync to lay
// out and read the whole document tree, frame trees included, and
// the park is what makes reading a frame's tree from this session's
// loop safe. When this session is itself parked, submit routes fn
// through the park job instead, and the descendants are already
// parked by the outer Sync.
func (s *jswaniSession) sync(fn func()) {
	// On the loop goroutine itself (which includes a park job
	// executing a request) there is nothing to hand off to.
	if id := s.loopID.Load(); id != 0 && id == goid() {
		fn()
		return
	}
	if s.waitOnHost(func() { s.sync(fn) }) {
		return
	}
	if h := s.parkHandle(); h != nil && h.run(fn) {
		return
	}
	if parked := s.parkDescendants(); len(parked) > 0 {
		defer unparkDescendants(parked)
	}
	s.submit(fn)
}

func (s *jswaniSession) jobsDone() int64 {
	n := s.jobsDoneN.Load()
	for _, sub := range s.subs() {
		n += sub.jobsDone()
	}
	return n
}

func (s *jswaniSession) dirtyJobs() int64 {
	n := s.dirtyJobsN.Load()
	for _, sub := range s.subs() {
		n += sub.dirtyJobs()
	}
	return n
}

func (s *jswaniSession) mutatingJobs() int64 {
	n := s.mutJobsN.Load()
	for _, sub := range s.subs() {
		n += sub.mutatingJobs()
	}
	return n
}

func (s *jswaniSession) busy() bool {
	if s.activeJobs.Load() > 0 || s.pendingTasks.Load() > 0 || s.pendingNet.Load() > 0 {
		return true
	}
	for _, sub := range s.subs() {
		if sub.busy() {
			return true
		}
	}
	return false
}

// subs returns a snapshot of the frame sub-sessions.
func (s *jswaniSession) subs() []*jswaniSession {
	s.subsMu.Lock()
	defer s.subsMu.Unlock()
	return append([]*jswaniSession(nil), s.subSessions...)
}

func (s *jswaniSession) interrupt() {
	s.interruptFlag.Store(true)
	s.interruptCurrent("time limit exceeded")
	for _, sub := range s.subs() {
		sub.interrupt()
	}
}

func (s *jswaniSession) run(scripts []Script) {
	s.runContext(context.Background(), scripts)
}

func (s *jswaniSession) runContext(ctx context.Context, scripts []Script) {
	if ctx == nil {
		ctx = context.Background()
	}
	var stopWatch chan struct{}
	if ctx.Done() != nil {
		stopWatch = make(chan struct{})
		defer close(stopWatch)
		go func() {
			select {
			case <-ctx.Done():
				s.interruptCurrent("time limit exceeded")
			case <-stopWatch:
			}
		}()
	}
	s.submit(func() {
		s.activeJobs.Add(1)
		defer s.activeJobs.Add(-1)
		defer s.finishJob()
		s.initialRan = true
		// Each initial script runs under the same per-job budget as
		// every other job (the engine's timeLimit). A script that
		// exceeds it is stopped and the remaining scripts still run:
		// compile time can dominate a large bundle, and one slow
		// script must not blank the whole page. Initial scripts use
		// the same per-job growth memory policy as callback jobs
		// (runGuardedDelta, Issues #496 and #779), so a high
		// process-wide baseline does not interrupt the first
		// script. The memory limit is the exception: when the heap
		// stays over the ceiling, or over the script's start heap
		// plus memLimit, after GC, later scripts are skipped.
		jobBudget := func() (time.Duration, bool) {
			if ctx.Err() != nil {
				return 0, false
			}
			limit := s.timeLimit
			if dl, ok := ctx.Deadline(); ok {
				rem := time.Until(dl)
				if rem <= 0 {
					return 0, false
				}
				if rem < limit {
					limit = rem
				}
			}
			return limit, true
		}
		for _, sc := range scripts {
			limit, ok := jobBudget()
			if !ok {
				s.log("warn", fmt.Sprintf("%s: context timed out (remaining scripts skipped)", sc.Name))
				return
			}
			var interrupted *jswani.InterruptedError
			var microInterrupt *jswani.InterruptedError
			s.runGuardedDeltaNamed(sc.Name, limit, func() {
				if !sc.module && sc.ref > 0 && sc.ref <= len(s.scriptNodes) {
					s.curScript = s.scriptNodes[sc.ref-1]
				}
				err := s.runPageScript(sc)
				s.curScript = nil
				if err != nil {
					if e, ok := err.(*jswani.InterruptedError); ok {
						interrupted = e
					} else {
						s.log("error", fmt.Sprintf("%s: %s", sc.Name, formatJSError(err)))
					}
				}
				if interrupted == nil {
					microInterrupt = s.drainMicrotasks()
				}
			})
			if ctx.Err() != nil {
				s.log("warn", fmt.Sprintf("%s: context timed out (remaining scripts skipped)", sc.Name))
				return
			}
			if interrupted == nil && microInterrupt != nil {
				// A microtask queued by this script was interrupted.
				// A memory interrupt follows the same policy as one in
				// the script itself; a time interrupt only stops this
				// script's drain.
				if microInterrupt.Value() == "memory limit exceeded" {
					if s.memoryLimitStopsLoad(sc.Name, microInterrupt) {
						return
					}
					continue
				}
				s.log("error", fmt.Sprintf("%s: script interrupted while draining microtasks (script stopped; continuing page load)", sc.Name))
				continue
			}
			if interrupted == nil {
				continue
			}
			if interrupted.Value() == "memory limit exceeded" {
				if s.memoryLimitStopsLoad(sc.Name, interrupted) {
					return
				}
				continue
			}
			s.log("error", fmt.Sprintf("%s: %v (script stopped; continuing page load)", sc.Name, interrupted))
		}
		// Frame documents loaded from a src run in their own sessions
		// after the main document's scripts, before its
		// DOMContentLoaded (Issue #817).
		s.runInitialFrames(ctx)
		limit, ok := jobBudget()
		if !ok {
			return
		}
		s.runGuardedDeltaNamed("DOMContentLoaded", limit, func() {
			// The document is parsed and its scripts have run: fire
			// DOMContentLoaded at the document. The window load
			// event additionally waits for any dynamically inserted
			// external scripts still being fetched.
			var ran, prevented bool
			s.readyState = "interactive"
			s.fire("readystatechange", s.docNode, &ran, &prevented)
			s.fire("DOMContentLoaded", s.docNode, &ran, &prevented)
			s.initialDone = true
			if s.drainMicrotasks() == nil {
				s.maybeFireLoad()
			}
		})
	})
}

// eval runs one piece of host-supplied code (Session.Eval) as a job on
// the loop, under the same limits as any other job.
func (s *jswaniSession) eval(source, name string) (string, bool, error) {
	var result string
	var has bool
	var err error
	ok := s.submit(func() {
		s.runJob(func() {
			v, rerr := s.vm.RunScript(name, source)
			if rerr != nil {
				if _, interrupted := rerr.(*jswani.InterruptedError); interrupted {
					err = rerr
				} else {
					err = fmt.Errorf("%s", formatJSError(rerr))
				}
				return
			}
			if !v.IsZero() && !jswani.IsUndefined(v) {
				if _, object := v.AsObject(); object {
					// Object conversion can run page code. Use a VM call so
					// exceptions and watchdog interrupts are returned as errors.
					v, rerr = s.stringify(jswani.Undefined(), v)
					if rerr != nil {
						err = fmt.Errorf("%s", formatJSError(rerr))
						return
					}
				}
				result, has = v.String(), true
			}
		})
	})
	if !ok {
		return "", false, fmt.Errorf("scripting session is closed")
	}
	return result, has, err
}

// evalBool runs one piece of host-supplied code (Session.EvalBool) as a
// job on the loop and returns the JavaScript truthiness of its completion
// value.
func (s *jswaniSession) evalBool(source, name string) (bool, error) {
	var truthy bool
	var err error
	ok := s.submit(func() {
		s.runJob(func() {
			v, rerr := s.vm.RunScript(name, source)
			if rerr != nil {
				if _, interrupted := rerr.(*jswani.InterruptedError); interrupted {
					err = rerr
				} else {
					err = fmt.Errorf("%s", formatJSError(rerr))
				}
				return
			}
			if !v.IsZero() {
				truthy = v.ToBoolean()
			}
		})
	})
	if !ok {
		return false, fmt.Errorf("scripting session is closed")
	}
	return truthy, err
}

// maybeFireLoad fires the window load event once the initial scripts
// are done and no dynamic external script is still loading.
func (s *jswaniSession) maybeFireLoad() {
	if !s.initialDone || s.loadFired || s.pendingDyn > 0 || s.pendingLink > 0 {
		return
	}
	s.loadFired = true
	s.readyState = "complete"
	var ran, prevented bool
	s.fire("readystatechange", s.docNode, &ran, &prevented)
	s.fire("load", s.winNode, &ran, &prevented)
}

func (s *jswaniSession) dispatchClick(n *dom.Node) (ran, prevented bool) {
	// Routing to a frame's session happens in dispatchMouse, which
	// this delegates to (Issue #819).
	// A host click is a MouseEvent with detail 1 (Issue #286); the
	// coordinates stay 0 unless the host uses DispatchMouse.
	return s.dispatchMouse("click", n, MouseData{Detail: 1})
}

func (s *jswaniSession) dispatchSubmit(n *dom.Node) bool {
	if sub := s.route(n); sub != nil {
		return sub.dispatchSubmit(n)
	}
	if n == nil {
		return false
	}
	ran, prevented := new(bool), false
	s.submit(func() {
		s.runJobMaybe(func() bool {
			s.fireFormEvent("submit", n, ran, &prevented)
			return *ran || prevented
		})
	})
	return prevented
}

func (s *jswaniSession) dispatchEvent(typ string, n *dom.Node) (ran, prevented bool) {
	if sub := s.route(n); sub != nil {
		return sub.dispatchEvent(typ, n)
	}
	s.dispatch(typ, n, &ran, &prevented)
	return ran, prevented
}

// requestCloseDialog implements Session.RequestCloseDialog.
func (s *jswaniSession) requestCloseDialog(n *dom.Node) bool {
	if sub := s.route(n); sub != nil {
		return sub.requestCloseDialog(n)
	}
	return s.requestCloseDialogHost(n)
}

// dispatchToggle queues a toggle event for a details or dialog whose
// open state the host changed outside of script (a summary click).
func (s *jswaniSession) dispatchToggle(n *dom.Node, wasOpen bool) {
	if n == nil {
		return
	}
	if sub := s.route(n); sub != nil {
		sub.dispatchToggle(n, wasOpen)
		return
	}
	s.submit(func() { s.queueToggle(n, wasOpen) })
}

// queueToggle queues a toggle event for n as a task, coalescing changes
// as the HTML standard's "queue a details toggle event task" does
// (Issue #198): while a delivery is pending, further changes add no
// event. The pending event keeps the state before the first change as
// its oldState, and its newState is read when it is delivered, so it
// reports the last state. Loop goroutine only.
func (s *jswaniSession) queueToggle(n *dom.Node, wasOpen bool) {
	if _, ok := s.togglePending[n]; ok {
		return
	}
	if s.togglePending == nil {
		s.togglePending = map[*dom.Node]bool{}
	}
	s.togglePending[n] = wasOpen
	s.enqueueTask(func() {
		first := s.togglePending[n]
		// Clear before firing so a change made by a listener queues a
		// new event.
		delete(s.togglePending, n)
		_, nowOpen := n.Attr["open"]
		s.fireToggleStates(n, first, nowOpen)
	})
}

// fireToggleStates fires a toggle event at n with the ToggleEvent state
// strings: oldState is the state before the change (wasOpen), newState
// the state after it (nowOpen). They can be equal for a coalesced event
// (open -> closed -> open). The event does not bubble.
func (s *jswaniSession) fireToggleStates(n *dom.Node, wasOpen, nowOpen bool) {
	state := func(open bool) string {
		if open {
			return "open"
		}
		return "closed"
	}
	oldState, newState := state(wasOpen), state(nowOpen)
	s.fireProps("toggle", n, new(bool), new(bool), false,
		map[string]string{"oldState": oldState, "newState": newState})
}

// dispatch fires an event of type typ at n and sets *ran if any listener
// ran, *prevented if one called preventDefault.
func (s *jswaniSession) dispatch(typ string, n *dom.Node, ran, prevented *bool) {
	if n == nil {
		return
	}
	s.submit(func() {
		s.runJobMaybe(func() bool {
			s.fire(typ, n, ran, prevented)
			return *ran || *prevented
		})
	})
}

// fire runs the listeners for one event along the path from n up through
// its ancestors to document and window (only if n is attached to the
// tree).
func (s *jswaniSession) fire(typ string, n *dom.Node, ran, prevented *bool) {
	s.fireOpts(typ, n, ran, prevented, true)
}

// fireOpts is fire; without bubbles only the listeners on n itself run.
func (s *jswaniSession) fireOpts(typ string, n *dom.Node, ran, prevented *bool, bubbles bool) {
	s.fireProps(typ, n, ran, prevented, bubbles, nil)
}

// fireProps is fireOpts with extra own properties set on the event
// object before dispatch (a toggle event's oldState / newState).
func (s *jswaniSession) fireProps(typ string, n *dom.Node, ran, prevented *bool, bubbles bool, props map[string]string) {
	var extra map[string]jswani.Value
	if len(props) > 0 {
		extra = make(map[string]jswani.Value, len(props))
		for k, v := range props {
			extra[k] = s.vm.ToValue(v)
		}
	}
	ev, st := s.newEvent(nil, typ, bubbles, true, nil, extra)
	// Events fired through fire are generated by the user agent
	// (host actions and activation behavior), never synthesized
	// by a script's dispatchEvent, so they are trusted.
	st.trusted = true
	s.dispatchEventInternal(ev, st, n, ran, prevented)
	*prevented = *prevented || st.prevented
}

// fireFormEvent fires a submit or reset event at the form element n
// as part of form submission or resetting (a submit control's
// activation behavior, form.requestSubmit()). Unlike the events of
// fire, it marks the event so dispatch skips listeners on other form
// elements in the propagation path (Issue #881).
func (s *jswaniSession) fireFormEvent(typ string, n *dom.Node, ran, prevented *bool) {
	ev, st := s.newEvent(nil, typ, true, true, nil, nil)
	st.trusted = true
	st.formFired = true
	s.dispatchEventInternal(ev, st, n, ran, prevented)
	*prevented = *prevented || st.prevented
}

func (s *jswaniSession) close() {
	if s.waitOnHost(s.close) {
		return
	}
	// Frame sub-sessions end with the session that created them.
	for _, sub := range s.subs() {
		sub.close()
	}
	s.closeOnce.Do(func() {
		s.closing.Store(true)
		s.cancelCtx()
		close(s.quit)
		s.forceInterruptCurrent("session closed")
	})
	// From the loop goroutine, waiting for done would wait for the
	// current job, which is this call: signal and return; the loop
	// exits when the job does.
	if id := s.loopID.Load(); id != 0 && id == goid() {
		return
	}
	<-s.done
	// The loop has exited, so no new sub-session can appear: close any
	// a job started after the snapshot above (the initial job may
	// still have been creating frame sessions when close began).
	for _, sub := range s.subs() {
		sub.close()
	}
}

func (s *jswaniSession) setOnJobDone(f func()) {
	s.cbMu.Lock()
	s.onJobDone = f
	s.cbMu.Unlock()
	// Frame sessions inherit the host callback (Issue #819): a
	// frame's timers and fetch completions must wake the host the
	// same way the top document's jobs do.
	for _, sub := range s.subs() {
		sub.setOnJobDone(f)
	}
}

type pendingNavigation struct {
	url     string
	replace bool
	reload  bool
}

func (s *jswaniSession) setOnNavigate(f func(string, bool, bool)) {
	s.cbMu.Lock()
	s.onNavigate = f
	var p *pendingNavigation
	if f != nil {
		p, s.pendingNav = s.pendingNav, nil
	}
	s.cbMu.Unlock()
	if p != nil {
		f(p.url, p.replace, p.reload)
	}
}

// requestNavigate delivers a script navigation request to the host, or
// remembers it (the last one wins) until the host registers a handler.
func (s *jswaniSession) requestNavigate(u *url.URL, replace, reload bool) {
	s.cbMu.Lock()
	f := s.onNavigate
	if f == nil {
		s.pendingNav = &pendingNavigation{url: u.String(), replace: replace, reload: reload}
	}
	s.cbMu.Unlock()
	if f != nil {
		f(u.String(), replace, reload)
	}
}

func (s *jswaniSession) setOnSameDocNavigate(f func(SameDocNavigation)) {
	// Hold sameDocMu across registration and the pending flush so a
	// concurrent notifySameDoc cannot overtake the queued events with
	// a newer one: it either queues before registration (and is part of
	// pending) or delivers after the flush.
	s.sameDocMu.Lock()
	defer s.sameDocMu.Unlock()
	s.cbMu.Lock()
	s.onSameDoc = f
	var pending []SameDocNavigation
	if f != nil {
		pending, s.pendingSameDoc = s.pendingSameDoc, nil
	}
	s.cbMu.Unlock()
	for _, ev := range pending {
		f(ev)
	}
}

func (s *jswaniSession) notifySameDoc(ev SameDocNavigation) {
	s.sameDocMu.Lock()
	defer s.sameDocMu.Unlock()
	s.cbMu.Lock()
	f := s.onSameDoc
	if f == nil {
		s.pendingSameDoc = append(s.pendingSameDoc, ev)
		s.cbMu.Unlock()
		return
	}
	s.cbMu.Unlock()
	f(ev)
}

func (s *jswaniSession) traverseHistory(delta int) bool {
	traversed := false
	submitted := s.submit(func() {
		s.runJob(func() {
			if s.histTraverse != nil {
				traversed = s.histTraverse(delta, false)
			}
		})
	})
	return submitted && traversed
}

func (s *jswaniSession) setHTTPClient(c *http.Client) {
	s.httpMu.Lock()
	s.httpClient = c
	s.httpMu.Unlock()
}

func (s *jswaniSession) getHTTPClient() *http.Client {
	s.httpMu.Lock()
	c := s.httpClient
	s.httpMu.Unlock()
	if c != nil {
		return c
	}
	return defaultXHRClient
}
