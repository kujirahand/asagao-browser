//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"
)

// installURL exposes a read-only URL constructor (Issue #77: loader scripts
// read their own tk / service query parameters with new URL(script.src)).
// The document's character set is set by makeDocument (Issue #907: a
// <meta charset> in a document with a browsing context wins there).
func (s *jswaniSession) installURL() {
	vm := s.vm
	newSearchParams := func(raw string, sp *jswani.Object, update func(string)) *jswani.Object {
		// Ordered name/value pairs: positional queries such as "?Page&action"
		// depend on iteration order, so a map is not enough.
		type pair struct{ k, v string }
		var pairs []pair
		for _, part := range strings.Split(raw, "&") {
			if part == "" {
				continue
			}
			k, v, _ := strings.Cut(part, "=")
			if dk, err := url.QueryUnescape(k); err == nil {
				k = dk
			}
			if dv, err := url.QueryUnescape(v); err == nil {
				v = dv
			}
			pairs = append(pairs, pair{k, v})
		}
		serialize := func() string {
			var sb strings.Builder
			for i, p := range pairs {
				if i > 0 {
					sb.WriteByte('&')
				}
				sb.WriteString(url.QueryEscape(p.k))
				sb.WriteByte('=')
				sb.WriteString(url.QueryEscape(p.v))
			}
			return sb.String()
		}
		changed := func() {
			if update != nil {
				update(serialize())
			}
		}
		sp.Set("get", func(name string) jswani.Value {
			for _, p := range pairs {
				if p.k == name {
					return vm.ToValue(p.v)
				}
			}
			return jswani.Null()
		})
		sp.Set("getAll", func(name string) jswani.Value {
			vals := []interface{}{}
			for _, p := range pairs {
				if p.k == name {
					vals = append(vals, p.v)
				}
			}
			return vm.NewArray(vals...).Val()
		})
		sp.Set("has", func(name string) bool {
			for _, p := range pairs {
				if p.k == name {
					return true
				}
			}
			return false
		})
		sp.Set("append", func(name, value string) { pairs = append(pairs, pair{name, value}); changed() })
		sp.Set("set", func(name, value string) {
			out := pairs[:0:0]
			done := false
			for _, p := range pairs {
				if p.k != name {
					out = append(out, p)
				} else if !done {
					out = append(out, pair{name, value})
					done = true
				}
			}
			if !done {
				out = append(out, pair{name, value})
			}
			pairs = out
			changed()
		})
		sp.Set("delete", func(name string) {
			out := pairs[:0:0]
			for _, p := range pairs {
				if p.k != name {
					out = append(out, p)
				}
			}
			pairs = out
			changed()
		})
		iterator := func(kind string) *jswani.Object {
			it := vm.NewObject()
			index := 0
			done := false
			it.Set("next", func() *jswani.Object {
				result := vm.NewObject()
				if done || index >= len(pairs) {
					done = true
					result.Set("done", true)
					result.Set("value", jswani.Undefined())
					return result
				}
				p := pairs[index]
				index++
				result.Set("done", false)
				switch kind {
				case "keys":
					result.Set("value", p.k)
				case "values":
					result.Set("value", p.v)
				default:
					result.Set("value", vm.NewArray(p.k, p.v))
				}
				return result
			})
			it.SetSymbol(jswani.SymIterator, func() *jswani.Object { return it })
			return it
		}
		sp.Set("keys", func() *jswani.Object { return iterator("keys") })
		sp.Set("values", func() *jswani.Object { return iterator("values") })
		// [Symbol.iterator] must be the same function object as
		// entries (Web IDL iterable), so convert once and share it.
		entriesFn := vm.ToValue(func() *jswani.Object { return iterator("entries") })
		sp.Set("entries", entriesFn)
		sp.SetSymbol(jswani.SymIterator, entriesFn)
		sp.Set("forEach", func(call jswani.FunctionCall) jswani.Value {
			fn, ok := jswani.AssertFunction(call.Argument(0))
			if !ok {
				panic(vm.NewTypeError("callback is not a function"))
			}
			for i := 0; i < len(pairs); i++ {
				p := pairs[i]
				if _, err := fn(call.Argument(1), vm.ToValue(p.v), vm.ToValue(p.k), sp.Val()); err != nil {
					panic(err)
				}
			}
			return jswani.Undefined()
		})
		sp.Set("toString", serialize)
		return sp
	}
	vm.Set("URLSearchParams", func(call jswani.ConstructorCall) *jswani.Object {
		raw := ""
		if a := call.Argument(0); !jswani.IsUndefined(a) && !jswani.IsNull(a) {
			raw = strings.TrimPrefix(a.String(), "?")
		}
		newSearchParams(raw, call.This, nil)
		return nil
	})
	vm.Set("URL", func(call jswani.ConstructorCall) *jswani.Object {
		raw := call.Argument(0).String()
		var u *url.URL
		var err error
		if b := call.Argument(1); !jswani.IsUndefined(b) && !jswani.IsNull(b) {
			var base *url.URL
			if base, err = url.Parse(b.String()); err == nil {
				u, err = base.Parse(raw)
			}
		} else {
			u, err = url.Parse(raw)
			if err == nil && u.Scheme == "" {
				err = &url.Error{Op: "parse", URL: raw, Err: url.InvalidHostError("no scheme")}
			}
		}
		if err != nil {
			panic(vm.NewTypeError("Invalid URL: " + raw))
		}
		p := newLocationParts(u)
		o := call.This
		for k, v := range map[string]string{
			"href": p.Href, "protocol": p.Protocol, "host": p.Host, "hostname": p.Hostname,
			"port": p.Port, "pathname": p.Pathname, "search": p.Search, "hash": p.Hash, "origin": p.Origin,
		} {
			o.Set(k, v)
		}
		o.Set("toString", func() string { return p.Href })
		o.Set("toJSON", func() string { return p.Href })
		sp := newSearchParams(u.RawQuery, vm.NewObject(), func(query string) {
			u.RawQuery = query
			u.ForceQuery = false
			p = newLocationParts(u)
			o.Set("href", p.Href)
			o.Set("search", p.Search)
		})
		o.Set("searchParams", sp)
		return nil
	})
}
