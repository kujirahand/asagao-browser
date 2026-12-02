//go:build asagao_js

package scripting

import (
	"encoding/json"
	"net/url"
	"time"

	"github.com/dop251/goja"
)

type historyEntry struct {
	state goja.Value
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

// cloneHistoryState performs a lightweight structured clone of a history state
// value so mutating the caller's object does not mutate stored history entries.
func cloneHistoryState(vm *goja.Runtime, v goja.Value) goja.Value {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return goja.Null()
	}
	exp := v.Export()
	switch exp.(type) {
	case bool, int64, float64, string:
		return vm.ToValue(exp)
	}
	b, err := json.Marshal(exp)
	if err != nil {
		return vm.ToValue(exp)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return vm.ToValue(exp)
	}
	return vm.ToValue(out)
}

// resolveHistoryURL resolves rawURL against base and verifies that the result
// stays on the same origin as base (HTML Living Standard §7.2.7.5).
func resolveHistoryURL(base *url.URL, rawURL string) (*url.URL, error) {
	ref, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	if base == nil {
		base = &url.URL{Scheme: "about", Opaque: "blank"}
	}
	resolved := base.ResolveReference(ref)
	baseParts := newLocationParts(base)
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
func (s *gojaSession) installHistory() {
	vm := s.vm
	entries := []historyEntry{{
		state: goja.Null(),
		title: "",
		url:   cloneURL(s.curURL),
	}}
	index := 0
	scrollRestoration := "auto"

	proto := vm.NewObject()
	proto.DefineDataPropertySymbol(goja.SymToStringTag, vm.ToValue("History"),
		goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)

	ctorVal := vm.ToValue(func(call goja.ConstructorCall) *goja.Object {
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
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	_ = hist.DefineAccessorProperty("state",
		vm.ToValue(func() goja.Value { return entries[index].state }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	_ = hist.DefineAccessorProperty("scrollRestoration",
		vm.ToValue(func() string { return scrollRestoration }),
		vm.ToValue(func(call goja.FunctionCall) goja.Value {
			v := call.Argument(0).String()
			if v == "auto" || v == "manual" {
				scrollRestoration = v
			}
			return goja.Undefined()
		}),
		goja.FLAG_FALSE, goja.FLAG_TRUE)

	updateState := func(replace bool, call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			name := "pushState"
			if replace {
				name = "replaceState"
			}
			panic(vm.NewTypeError("History." + name + ": at least 2 arguments required"))
		}
		stateVal := cloneHistoryState(vm, call.Argument(0))
		title := call.Argument(1).String()
		nextURL := cloneURL(s.curURL)
		if len(call.Arguments) >= 3 {
			arg := call.Argument(2)
			if !goja.IsUndefined(arg) && !goja.IsNull(arg) {
				raw := arg.String()
				if raw != "" {
					resolved, err := resolveHistoryURL(s.curURL, raw)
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
		return goja.Undefined()
	}

	_ = hist.Set("pushState", func(call goja.FunctionCall) goja.Value {
		return updateState(false, call)
	})
	_ = hist.Set("replaceState", func(call goja.FunctionCall) goja.Value {
		return updateState(true, call)
	})

	traverse := func(delta int) {
		if delta == 0 {
			return
		}
		target := index + delta
		if target < 0 || target >= len(entries) {
			return
		}
		oldParts := newLocationParts(s.curURL)
		index = target
		s.curURL = cloneURL(entries[index].url)
		newParts := newLocationParts(s.curURL)
		stateSnap := entries[index].state
		hashOnly := oldParts.Origin == newParts.Origin &&
			oldParts.Pathname == newParts.Pathname &&
			oldParts.Search == newParts.Search &&
			oldParts.Hash != newParts.Hash

		// Queue popstate (and hashchange if only hash changed) on the event loop.
		s.scheduleInternalTask("popstate", func() {
			s.fireWindowEvent("popstate", map[string]goja.Value{
				"state": stateSnap,
			})
			if hashOnly {
				s.fireWindowEvent("hashchange", map[string]goja.Value{
					"oldURL": vm.ToValue(oldParts.Href),
					"newURL": vm.ToValue(newParts.Href),
				})
			}
		})
	}

	_ = hist.Set("go", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 || goja.IsUndefined(call.Argument(0)) || goja.IsNull(call.Argument(0)) {
			return goja.Undefined()
		}
		traverse(int(call.Argument(0).ToInteger()))
		return goja.Undefined()
	})
	_ = hist.Set("back", func(goja.FunctionCall) goja.Value {
		traverse(-1)
		return goja.Undefined()
	})
	_ = hist.Set("forward", func(goja.FunctionCall) goja.Value {
		traverse(1)
		return goja.Undefined()
	})

	_ = vm.Set("history", hist)
}

// scheduleInternalTask queues a zero-delay task on the session's timer queue
// so asynchronous browser events (popstate, hashchange, IDB callbacks, etc.)
// run on the next turn of the event loop without racing synchronous code.
func (s *gojaSession) scheduleInternalTask(name string, fn func()) {
	s.nextID++
	s.nextSeq++
	wrapped := func(goja.FunctionCall) goja.Value {
		fn()
		return goja.Undefined()
	}
	callable, _ := goja.AssertFunction(s.vm.ToValue(wrapped))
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
func (s *gojaSession) fireWindowEvent(typ string, props map[string]goja.Value) {
	vm := s.vm
	ev := vm.NewObject()
	_ = ev.Set("type", typ)
	_ = ev.Set("target", vm.GlobalObject())
	_ = ev.Set("currentTarget", vm.GlobalObject())
	prevented := false
	_ = ev.Set("preventDefault", func() { prevented = true })
	_ = ev.DefineAccessorProperty("defaultPrevented",
		vm.ToValue(func() bool { return prevented }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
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
		if s.call(typ+" listener", l.fn, vm.GlobalObject(), ev) {
			return
		}
	}
	// Also check window.on<typ> handler property if set.
	if onProp := vm.GlobalObject().Get("on" + typ); onProp != nil && !goja.IsUndefined(onProp) && !goja.IsNull(onProp) {
		if fn, ok := goja.AssertFunction(onProp); ok {
			s.call("on"+typ, fn, vm.GlobalObject(), ev)
		}
	}
}

// currentURL returns the document's active URL (initially pageURL, updated by
// history.pushState / replaceState / traversal and location.hash).
func (s *gojaSession) currentURL() *url.URL {
	return s.curURL
}

// Ensure time import is used if needed.
var _ = time.Duration(0)
