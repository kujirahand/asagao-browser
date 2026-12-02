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
		q, _ := url.ParseQuery(raw)
		sp := vm.NewObject()
		sp.Set("get", func(name string) goja.Value {
			if v, ok := q[name]; ok && len(v) > 0 {
				return vm.ToValue(v[0])
			}
			return goja.Null()
		})
		sp.Set("getAll", func(name string) goja.Value {
			vals := make([]interface{}, len(q[name]))
			for i, v := range q[name] {
				vals[i] = v
			}
			return vm.NewArray(vals...)
		})
		sp.Set("has", func(name string) bool { _, ok := q[name]; return ok })
		sp.Set("toString", func() string { return q.Encode() })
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
