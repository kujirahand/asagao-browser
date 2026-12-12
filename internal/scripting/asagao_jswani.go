//go:build asagao_js

package scripting

import (
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

// window.asagao is Asagao's own extension API (Issue #238). It is NOT a
// web standard and is deliberately privileged: it is installed only on
// sessions created with NewSessionWithBookmarks, which the host uses
// solely for the internal bookmarks page (asagao:bookmarks). Ordinary
// web pages never see it — window.asagao stays undefined there, so no
// site can read or rewrite the user's bookmarks.
//
// The first (and currently only) namespace is bookmarks:
//
//	const items = await window.asagao.bookmarks.list();
//	await window.asagao.bookmarks.add({title, url});
//	await window.asagao.bookmarks.update(url, {title});
//	await window.asagao.bookmarks.remove(url);
//	const has = await window.asagao.bookmarks.contains(url);
//
// Every method returns a Promise. The store operations themselves are
// quick (an in-memory list plus a small file write), so they run
// synchronously on the loop goroutine and the promise resolves at
// once; the Promise shape keeps the API free to go truly async later.

// installAsagao defines window.asagao. It must run on the loop
// goroutine; the constructor calls it before any page script runs.
func (s *jswaniSession) installAsagao() {
	s.sync(func() {
		vm := s.vm
		bm := vm.NewObject()
		_ = bm.Set("list", func(call jswani.FunctionCall) jswani.Value {
			return s.bookmarkPromise(func() (jswani.Value, error) {
				entries := s.bookmarks.List()
				items := make([]any, len(entries))
				for i, e := range entries {
					items[i] = map[string]any{
						"title":   e.Title,
						"url":     e.URL,
						"addedAt": e.AddedAt.Format(time.RFC3339),
					}
				}
				return vm.ToValue(items), nil
			})
		})
		_ = bm.Set("add", func(call jswani.FunctionCall) jswani.Value {
			return s.bookmarkPromise(func() (jswani.Value, error) {
				title, url, err := s.bookmarkAddArgs(call)
				if err != nil {
					return jswani.Value{}, err
				}
				if _, err := s.bookmarks.Add(title, url); err != nil {
					return jswani.Value{}, err
				}
				return jswani.Undefined(), nil
			})
		})
		_ = bm.Set("remove", func(call jswani.FunctionCall) jswani.Value {
			return s.bookmarkPromise(func() (jswani.Value, error) {
				url, err := bookmarkURLArg(call)
				if err != nil {
					return jswani.Value{}, err
				}
				if _, err := s.bookmarks.Remove(url); err != nil {
					return jswani.Value{}, err
				}
				return jswani.Undefined(), nil
			})
		})
		_ = bm.Set("update", func(call jswani.FunctionCall) jswani.Value {
			return s.bookmarkPromise(func() (jswani.Value, error) {
				url, err := bookmarkURLArg(call)
				if err != nil {
					return jswani.Value{}, err
				}
				arg := call.Argument(1)
				if arg.IsZero() || jswani.IsUndefined(arg) || jswani.IsNull(arg) {
					return jswani.Value{}, errBookmarkTitle
				}
				obj := arg.ToObject(vm)
				title, newURL := "", ""
				if obj != nil {
					if v := obj.Get("title"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
						title = v.String()
					}
					if v := obj.Get("url"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
						newURL = v.String()
					}
				}
				// A url in the patch re-targets the entry (an empty
				// title then keeps the current one); without one,
				// update is the plain rename and needs a title.
				if newURL != "" && newURL != url {
					if _, err := s.bookmarks.Edit(url, newURL, title); err != nil {
						return jswani.Value{}, err
					}
					return jswani.Undefined(), nil
				}
				if title == "" {
					return jswani.Value{}, errBookmarkTitle
				}
				if _, err := s.bookmarks.Update(url, title); err != nil {
					return jswani.Value{}, err
				}
				return jswani.Undefined(), nil
			})
		})
		_ = bm.Set("contains", func(call jswani.FunctionCall) jswani.Value {
			return s.bookmarkPromise(func() (jswani.Value, error) {
				url, err := bookmarkURLArg(call)
				if err != nil {
					return jswani.Value{}, err
				}
				return vm.ToValue(s.bookmarks.Contains(url)), nil
			})
		})
		root := vm.NewObject()
		_ = root.Set("version", "1")
		_ = root.Set("bookmarks", bm)
		_ = vm.Set("asagao", root)
	})
}

var (
	errBookmarkArgs  = &bookmarkError{"bookmarks.add: an object with title and url is required"}
	errBookmarkURL   = &bookmarkError{"bookmarks: a url string is required"}
	errBookmarkTitle = &bookmarkError{"bookmarks.update: a title is required"}
)

type bookmarkError struct{ msg string }

func (e *bookmarkError) Error() string { return e.msg }

// bookmarkAddArgs reads the {title, url} object argument of bookmarks.add.
func (s *jswaniSession) bookmarkAddArgs(call jswani.FunctionCall) (title, url string, err error) {
	if len(call.Arguments) < 1 {
		return "", "", errBookmarkArgs
	}
	arg := call.Argument(0)
	if arg.IsZero() || jswani.IsUndefined(arg) || jswani.IsNull(arg) {
		return "", "", errBookmarkArgs
	}
	obj := arg.ToObject(s.vm)
	if obj == nil {
		return "", "", errBookmarkArgs
	}
	if v := obj.Get("title"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		title = v.String()
	}
	if v := obj.Get("url"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
		url = v.String()
	}
	if url == "" {
		return "", "", errBookmarkArgs
	}
	return title, url, nil
}

// bookmarkURLArg reads the plain url string argument used by
// remove / update / contains.
func bookmarkURLArg(call jswani.FunctionCall) (string, error) {
	if len(call.Arguments) < 1 {
		return "", errBookmarkURL
	}
	v := call.Argument(0)
	if v.IsZero() || jswani.IsUndefined(v) || jswani.IsNull(v) {
		return "", errBookmarkURL
	}
	u := v.String()
	if u == "" {
		return "", errBookmarkURL
	}
	return u, nil
}

// bookmarkPromise runs fn and settles a fresh promise with its result:
// resolved with the value, or rejected with a JS Error carrying the
// Go error's message.
func (s *jswaniSession) bookmarkPromise(fn func() (jswani.Value, error)) jswani.Value {
	vm := s.vm
	promise, resolve, reject := vm.NewPromise()
	v, err := fn()
	if err != nil {
		_ = reject(vm.NewGoError(err))
		return vm.ToValue(promise)
	}
	if v.IsZero() {
		v = jswani.Undefined()
	}
	_ = resolve(v)
	return vm.ToValue(promise)
}
