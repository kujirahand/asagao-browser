//go:build asagao_js

package scripting

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

type historyEntry struct {
	state any // cloned state value (JSON-shaped Go data); nil means null
	title string
	url   *url.URL
}

func cloneURL(u *url.URL) *url.URL {
	if u == nil {
		return nil
	}
	cp := *u
	if u.User != nil {
		user := *u.User
		cp.User = &user
	}
	return &cp
}

// cloneHistoryStateValue performs a structured clone of a history state
// value into plain Go data, so mutating the caller's object does not
// mutate stored history entries (and vice versa: each read of
// history.state materializes a fresh copy). ok is false for values the
// structured clone algorithm rejects (functions, cyclic objects, ...),
// which the caller turns into a DataCloneError.
func cloneHistoryStateValue(v jswani.Value) (any, bool) {
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return nil, true
	}
	if _, isFn := jswani.AssertFunction(v); isFn {
		return nil, false
	}
	exp := v.Export()
	switch exp.(type) {
	case bool, int64, float64, string:
		return exp, true
	}
	b, err := json.Marshal(exp)
	if err != nil {
		return nil, false
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, false
	}
	return out, true
}

// resolveHistoryURL resolves rawURL against base (the document's
// base URL) and verifies that the result stays on the same origin
// as docURL, the document's own URL (HTML Living Standard §7.2.7.5;
// Issue #176: with a <base href> the two can differ).
func resolveHistoryURL(docURL, base *url.URL, rawURL string) (*url.URL, error) {
	ref, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if base == nil {
		base = &url.URL{Scheme: "about", Opaque: "blank"}
	}
	if docURL == nil {
		docURL = base
	}
	resolved := base.ResolveReference(ref)
	baseParts := newLocationParts(docURL)
	resParts := newLocationParts(resolved)
	if baseParts.Origin != resParts.Origin {
		return nil, errSecurityOrigin
	}
	// For opaque origins (e.g. file: or about:blank), schemes must match.
	if baseParts.Origin == "null" && baseParts.Protocol != resParts.Protocol {
		return nil, errSecurityOrigin
	}
	return resolved, nil
}

type securityError string

func (e securityError) Error() string { return string(e) }

const errSecurityOrigin = securityError("Failed to execute state update on 'History': cannot create state with a different origin")

// installHistory exposes window.history (History interface) with in-session
// state entries (pushState, replaceState, back, forward, go, state, length,
// scrollRestoration) synchronized with window.location and document.URL.
func (s *jswaniSession) installHistory() {
	vm := s.vm
	entries := []historyEntry{{
		state: nil,
		title: "",
		url:   cloneURL(s.curURL),
	}}
	index := 0
	scrollRestoration := "auto"

	// A fragment change (location.hash assignment) is a same-document
	// navigation: it pushes a new entry carrying the current state.
	s.hashNav = func(u *url.URL) {
		entries = append(entries[:index+1], historyEntry{
			state: entries[index].state,
			title: entries[index].title,
			url:   cloneURL(u),
		})
		index++
		s.curURL = cloneURL(u)
		s.notifySameDoc(SameDocNavigation{URL: u.String()})
	}
	// A replace that only changes the fragment rewrites the current entry.
	s.hashReplace = func(u *url.URL) {
		entries[index].url = cloneURL(u)
		s.curURL = cloneURL(u)
		s.notifySameDoc(SameDocNavigation{URL: u.String(), Replace: true})
	}

	proto := vm.NewObject()
	proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("History"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	ctorVal := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		panic(vm.NewTypeError("Illegal constructor"))
	})
	ctorObj := ctorVal.ToObject(vm)
	_ = ctorObj.Set("prototype", proto)
	_ = proto.Set("constructor", ctorObj)
	_ = vm.Set("History", ctorObj)

	hist := vm.NewObject()
	_ = hist.SetPrototype(proto)

	_ = hist.DefineAccessorProperty("length",
		vm.ToValue(func() int { return len(entries) }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = hist.DefineAccessorProperty("state",
		vm.ToValue(func() jswani.Value {
			st := entries[index].state
			if st == nil {
				return jswani.Null()
			}
			return vm.ToValue(cloneIDBValue(st))
		}),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = hist.DefineAccessorProperty("scrollRestoration",
		vm.ToValue(func() string { return scrollRestoration }),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			v := call.Argument(0).String()
			if v == "auto" || v == "manual" {
				scrollRestoration = v
			}
			return jswani.Undefined()
		}),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	updateState := func(replace bool, call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) < 2 {
			name := "pushState"
			if replace {
				name = "replaceState"
			}
			panic(vm.NewTypeError("History." + name + ": at least 2 arguments required"))
		}
		stateVal, ok := cloneHistoryStateValue(call.Argument(0))
		if !ok {
			panic(s.namedError("DataCloneError", "History state could not be cloned"))
		}
		title := call.Argument(1).String()
		nextURL := cloneURL(s.curURL)
		if len(call.Arguments) >= 3 {
			arg := call.Argument(2)
			if !jswani.IsUndefined(arg) && !jswani.IsNull(arg) {
				raw := arg.String()
				if raw != "" {
					resolved, err := resolveHistoryURL(s.curURL, s.resolveBaseURL(), raw)
					if err != nil {
						if err == errSecurityOrigin {
							panic(s.namedError("SecurityError", err.Error()))
						}
						panic(s.namedError("SyntaxError", "Invalid URL: "+err.Error()))
					}
					nextURL = resolved
				}
			}
		}
		entry := historyEntry{state: stateVal, title: title, url: nextURL}
		if replace {
			entries[index] = entry
		} else {
			entries = append(entries[:index+1], entry)
			index++
		}
		s.curURL = cloneURL(nextURL)
		s.notifySameDoc(SameDocNavigation{URL: nextURL.String(), Replace: replace})
		return jswani.Undefined()
	}

	_ = hist.Set("pushState", func(call jswani.FunctionCall) jswani.Value {
		return updateState(false, call)
	})
	_ = hist.Set("replaceState", func(call jswani.FunctionCall) jswani.Value {
		return updateState(true, call)
	})

	traverseImpl := func(delta int, notify bool) bool {
		if delta == 0 {
			return false
		}
		target := index + delta
		if target < 0 || target >= len(entries) {
			return false
		}
		oldParts := newLocationParts(s.curURL)
		index = target
		s.curURL = cloneURL(entries[index].url)
		newParts := newLocationParts(s.curURL)
		targetEntry := entries[index]
		hashOnly := oldParts.Origin == newParts.Origin &&
			oldParts.Pathname == newParts.Pathname &&
			oldParts.Search == newParts.Search &&
			oldParts.Hash != newParts.Hash

		if notify {
			s.notifySameDoc(SameDocNavigation{URL: entries[index].url.String(), Delta: delta})
		}
		// Queue popstate (and hashchange if only hash changed) on the event loop.
		s.scheduleInternalTask("popstate", func() {
			stateVal := jswani.Value(jswani.Null())
			if targetEntry.state != nil {
				stateVal = vm.ToValue(cloneIDBValue(targetEntry.state))
			}
			s.fireWindowEvent("popstate", map[string]jswani.Value{
				"state": stateVal,
			})
			if hashOnly {
				s.fireWindowEvent("hashchange", map[string]jswani.Value{
					"oldURL": vm.ToValue(oldParts.Href),
					"newURL": vm.ToValue(newParts.Href),
				})
			}
		})
		return true
	}

	_ = hist.Set("go", func(call jswani.FunctionCall) jswani.Value {
		if len(call.Arguments) == 0 || jswani.IsUndefined(call.Argument(0)) || jswani.IsNull(call.Argument(0)) {
			return jswani.Undefined()
		}
		traverseImpl(int(call.Argument(0).ToInteger()), true)
		return jswani.Undefined()
	})
	_ = hist.Set("back", func(jswani.FunctionCall) jswani.Value {
		traverseImpl(-1, true)
		return jswani.Undefined()
	})
	_ = hist.Set("forward", func(jswani.FunctionCall) jswani.Value {
		traverseImpl(1, true)
		return jswani.Undefined()
	})

	s.histTraverse = traverseImpl
	_ = vm.Set("history", hist)
}

// scheduleInternalTask queues a zero-delay task on the session's timer queue
// so asynchronous browser events (popstate, hashchange, IDB callbacks, etc.)
// run on the next turn of the event loop without racing synchronous code.
func (s *jswaniSession) scheduleInternalTask(name string, fn func()) {
	s.nextID++
	s.nextSeq++
	wrapped := func(jswani.FunctionCall) jswani.Value {
		fn()
		return jswani.Undefined()
	}
	callable, _ := jswani.AssertFunction(s.vm.ToValue(wrapped))
	t := &jsTimer{
		id:   s.nextID,
		seq:  s.nextSeq,
		kind: timerInternal,
		name: name,
		when: s.clk.Now(),
		fn:   callable,
	}
	s.timers[t.id] = t
}

// fireWindowEvent dispatches a named event on window with optional extra
// properties attached to the event object.
func (s *jswaniSession) fireWindowEvent(typ string, props map[string]jswani.Value) {
	vm := s.vm
	ev := vm.NewObject()
	_ = ev.Set("type", typ)
	_ = ev.Set("target", vm.GlobalObject())
	_ = ev.Set("currentTarget", vm.GlobalObject())
	prevented := false
	_ = ev.Set("preventDefault", func() { prevented = true })
	_ = ev.DefineAccessorProperty("defaultPrevented",
		vm.ToValue(func() bool { return prevented }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	_ = ev.Set("stopPropagation", func() {})
	for k, v := range props {
		_ = ev.Set(k, v)
	}
	var ls []*listener
	for _, l := range s.listeners[s.winNode] {
		if l.typ == typ {
			ls = append(ls, l)
		}
	}
	for _, l := range ls {
		if s.callListener(typ+" listener", l, vm.GlobalObject().Val(), ev.Val()) {
			return
		}
	}
	// Also check window.on<typ> handler property if set.
	if onProp := vm.GlobalObject().Get("on" + typ); !onProp.IsZero() && !jswani.IsUndefined(onProp) && !jswani.IsNull(onProp) {
		if fn, ok := jswani.AssertFunction(onProp); ok {
			s.call("on"+typ, fn, vm.GlobalObject().Val(), ev.Val())
		}
	}
}

// currentURL returns the document's active URL (initially pageURL, updated by
// history.pushState / replaceState / traversal and location.hash).
func (s *jswaniSession) currentURL() *url.URL {
	return s.curURL
}

// resolveBaseURL returns the URL relative script URLs resolve
// against: the document's base URL — its <base href> resolved
// against the current document URL — or, with no usable <base href>,
// the current document URL itself (Issue #176). It is computed on
// each call, so a <base> element a script inserts or edits takes
// effect for later resolutions, as document.baseURI does. Origin,
// referrer and cookie decisions keep using currentURL; only
// resolution moves to the base.
func (s *jswaniSession) resolveBaseURL() *url.URL {
	fallback := s.curURL
	if s.doc == nil || fallback == nil {
		return fallback
	}
	href := s.doc.BaseHref()
	if href == "" {
		return fallback
	}
	ref, err := url.Parse(href)
	if err != nil {
		return fallback
	}
	// A data: or javascript: URL can never serve as a document
	// base; ignore such a <base href> rather than resolving
	// relative URLs against it (every consumer would reject the
	// results anyway, one by one).
	if strings.EqualFold(ref.Scheme, "data") || strings.EqualFold(ref.Scheme, "javascript") {
		return fallback
	}
	return fallback.ResolveReference(ref)
}

// Ensure time import is used if needed.
var _ = time.Duration(0)
