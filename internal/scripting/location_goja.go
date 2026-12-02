//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"

	"github.com/dop251/goja"
)

// installLocation exposes the page URL as location (window.location, the
// global) and document.location, plus document.URL. Values reflect the live
// session URL so history.pushState / replaceState / traversal and
// location.hash updates are immediately visible. Full document navigation
// (assigning href, assign, replace, reload) is not supported yet and logs a
// warning.
func (s *gojaSession) installLocation() {
	vm := s.vm
	parts := func() locationParts { return newLocationParts(s.currentURL()) }
	loc := vm.NewObject()
	ro := func(name string, get func() string) {
		loc.DefineAccessorProperty(name, vm.ToValue(get),
			nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	ro("protocol", func() string { return parts().Protocol })
	ro("host", func() string { return parts().Host })
	ro("hostname", func() string { return parts().Hostname })
	ro("port", func() string { return parts().Port })
	ro("pathname", func() string { return parts().Pathname })
	ro("search", func() string { return parts().Search })
	ro("origin", func() string { return parts().Origin })

	loc.DefineAccessorProperty("hash",
		vm.ToValue(func() string { return parts().Hash }),
		vm.ToValue(func(call goja.FunctionCall) goja.Value {
			oldHref := parts().Href
			raw := call.Argument(0).String()
			frag := strings.TrimPrefix(raw, "#")
			u := cloneURL(s.currentURL())
			if u == nil {
				u = &url.URL{Scheme: "about", Opaque: "blank"}
			}
			if u.Fragment == frag {
				return goja.Undefined()
			}
			u.Fragment = frag
			if s.hashNav != nil {
				s.hashNav(u) // pushes a history entry and updates curURL
			} else {
				s.curURL = u
			}
			newHref := parts().Href
			s.scheduleInternalTask("hashchange", func() {
				s.fireWindowEvent("hashchange", map[string]goja.Value{
					"oldURL": vm.ToValue(oldHref),
					"newURL": vm.ToValue(newHref),
				})
			})
			return goja.Undefined()
		}),
		goja.FLAG_FALSE, goja.FLAG_TRUE)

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
	loc.DefineAccessorProperty("href", vm.ToValue(func() string { return parts().Href }),
		vm.ToValue(unsupported("setting location.href")), goja.FLAG_FALSE, goja.FLAG_TRUE)
	loc.Set("toString", func() string { return parts().Href })
	loc.Set("assign", unsupported("location.assign"))
	loc.Set("replace", unsupported("location.replace"))
	loc.Set("reload", unsupported("location.reload"))

	vm.GlobalObject().DefineAccessorProperty("location", vm.ToValue(func() goja.Value { return loc }),
		vm.ToValue(unsupported("setting location")), goja.FLAG_FALSE, goja.FLAG_TRUE)
	s.b.doc.DefineAccessorProperty("location", vm.ToValue(func() goja.Value { return loc }),
		vm.ToValue(unsupported("setting document.location")), goja.FLAG_FALSE, goja.FLAG_TRUE)
	s.b.doc.DefineAccessorProperty("URL", vm.ToValue(func() string { return parts().Href }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
}
