//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"

	"github.com/dop251/goja"
)

// installURL exposes a read-only URL constructor (Issue #77: loader scripts
// read their own tk / service query parameters with new URL(script.src)),
// and the document's character set.
func (s *gojaSession) installURL() {
	vm := s.vm
	s.b.doc.Set("characterSet", "UTF-8")
	s.b.doc.Set("charset", "UTF-8")
	newSearchParams := func(raw string) *goja.Object {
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
		sp := vm.NewObject()
		sp.Set("get", func(name string) goja.Value {
			for _, p := range pairs {
				if p.k == name {
					return vm.ToValue(p.v)
				}
			}
			return goja.Null()
		})
		sp.Set("getAll", func(name string) goja.Value {
			vals := []interface{}{}
			for _, p := range pairs {
				if p.k == name {
					vals = append(vals, p.v)
				}
			}
			return vm.NewArray(vals...)
		})
		sp.Set("has", func(name string) bool {
			for _, p := range pairs {
				if p.k == name {
					return true
				}
			}
			return false
		})
		sp.Set("append", func(name, value string) { pairs = append(pairs, pair{name, value}) })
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
		})
		sp.Set("delete", func(name string) {
			out := pairs[:0:0]
			for _, p := range pairs {
				if p.k != name {
					out = append(out, p)
				}
			}
			pairs = out
		})
		sp.Set("keys", func() goja.Value {
			vals := make([]interface{}, len(pairs))
			for i, p := range pairs {
				vals[i] = p.k
			}
			return vm.NewArray(vals...)
		})
		sp.Set("values", func() goja.Value {
			vals := make([]interface{}, len(pairs))
			for i, p := range pairs {
				vals[i] = p.v
			}
			return vm.NewArray(vals...)
		})
		sp.Set("entries", func() goja.Value {
			vals := make([]interface{}, len(pairs))
			for i, p := range pairs {
				vals[i] = vm.NewArray(p.k, p.v)
			}
			return vm.NewArray(vals...)
		})
		sp.Set("forEach", func(call goja.FunctionCall) goja.Value {
			fn, ok := goja.AssertFunction(call.Argument(0))
			if !ok {
				return goja.Undefined()
			}
			for _, p := range append([]pair(nil), pairs...) {
				_, _ = fn(call.Argument(1), vm.ToValue(p.v), vm.ToValue(p.k), sp)
			}
			return goja.Undefined()
		})
		sp.Set("toString", func() string {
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
		})
		return sp
	}
	vm.Set("URLSearchParams", func(call goja.ConstructorCall) *goja.Object {
		raw := ""
		if a := call.Argument(0); !goja.IsUndefined(a) && !goja.IsNull(a) {
			raw = strings.TrimPrefix(a.String(), "?")
		}
		sp := newSearchParams(raw)
		for _, k := range sp.Keys() {
			call.This.Set(k, sp.Get(k))
		}
		return nil
	})
	vm.Set("URL", func(call goja.ConstructorCall) *goja.Object {
		raw := call.Argument(0).String()
		var u *url.URL
		var err error
		if b := call.Argument(1); !goja.IsUndefined(b) && !goja.IsNull(b) {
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
		sp := newSearchParams(u.RawQuery)
		o.Set("searchParams", sp)
		return nil
	})
}
