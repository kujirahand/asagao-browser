//go:build asagao_js

package scripting

import (
	"github.com/dop251/goja"
)

// installLocation exposes the page URL as location (window.location, the
// global) and document.location, plus document.URL. All attributes are
// read-only: navigating from a script is not supported yet, so assigning
// href and calling assign, replace or reload only log a warning.
func (s *gojaSession) installLocation() {
	vm := s.vm
	p := newLocationParts(s.pageURL)
	loc := vm.NewObject()
	ro := func(name, v string) {
		loc.DefineAccessorProperty(name, vm.ToValue(func() string { return v }),
			nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	ro("protocol", p.Protocol)
	ro("host", p.Host)
	ro("hostname", p.Hostname)
	ro("port", p.Port)
	ro("pathname", p.Pathname)
	ro("search", p.Search)
	ro("hash", p.Hash)
	ro("origin", p.Origin)
	unsupported := func(what string) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			msg := what + " is not supported (scripts cannot navigate yet)"
			if len(call.Arguments) > 0 {
				msg += ": " + call.Argument(0).String()
			}
			s.log("warn", msg)
			return goja.Undefined()
		}
	}
	loc.DefineAccessorProperty("href", vm.ToValue(func() string { return p.Href }),
		vm.ToValue(unsupported("setting location.href")), goja.FLAG_FALSE, goja.FLAG_TRUE)
	loc.Set("toString", func() string { return p.Href })
	loc.Set("assign", unsupported("location.assign"))
	loc.Set("replace", unsupported("location.replace"))
	loc.Set("reload", unsupported("location.reload"))

	vm.GlobalObject().DefineAccessorProperty("location", vm.ToValue(func() goja.Value { return loc }),
		vm.ToValue(unsupported("setting location")), goja.FLAG_FALSE, goja.FLAG_TRUE)
	s.b.doc.DefineAccessorProperty("location", vm.ToValue(func() goja.Value { return loc }),
		vm.ToValue(unsupported("setting document.location")), goja.FLAG_FALSE, goja.FLAG_TRUE)
	s.b.doc.Set("URL", p.Href)
}
