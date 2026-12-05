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
// (assigning href, assign, replace, reload) is reported to the host through
// requestNavigate; fragment-only changes stay inside the session.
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

	setter := func(call goja.FunctionCall) goja.Value {
		s.navigateTo(call.Argument(0).String(), false)
		return goja.Undefined()
	}
	navFn := func(replace bool) func(goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 || goja.IsUndefined(call.Argument(0)) {
				return goja.Undefined()
			}
			s.navigateTo(call.Argument(0).String(), replace)
			return goja.Undefined()
		}
	}
	loc.DefineAccessorProperty("href", vm.ToValue(func() string { return parts().Href }),
		vm.ToValue(setter), goja.FLAG_FALSE, goja.FLAG_TRUE)
	loc.Set("toString", func() string { return parts().Href })
	loc.Set("assign", navFn(false))
	loc.Set("replace", navFn(true))
	loc.Set("reload", func() {
		if s.curURL == nil {
			s.log("warn", "location.reload is not supported without a page URL")
			return
		}
		s.requestNavigate(cloneURL(s.curURL), true, true)
	})

	vm.GlobalObject().DefineAccessorProperty("location", vm.ToValue(func() goja.Value { return loc }),
		vm.ToValue(setter), goja.FLAG_FALSE, goja.FLAG_TRUE)
	s.b.doc.DefineAccessorProperty("location", vm.ToValue(func() goja.Value { return loc }),
		vm.ToValue(setter), goja.FLAG_FALSE, goja.FLAG_TRUE)
	s.b.doc.DefineAccessorProperty("URL", vm.ToValue(func() string { return parts().Href }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
	// document.referrer is the referring document's URL and "" when
	// there was none; it is never undefined (Issue #372).
	s.b.doc.DefineAccessorProperty("referrer", vm.ToValue(func() string { return s.referrer }),
		nil, goja.FLAG_FALSE, goja.FLAG_TRUE)
}

// navigateTo resolves raw against the current URL and navigates there.
// Only http, https and file URLs are accepted. A change of the fragment
// alone is a same-document navigation handled in the session; anything
// else is handed to the host.
func (s *gojaSession) navigateTo(raw string, replace bool) {
	u, err := url.Parse(raw)
	if err != nil {
		s.log("warn", "location: invalid URL "+raw+": "+err.Error())
		return
	}
	if base := s.resolveBaseURL(); base != nil {
		u = base.ResolveReference(u)
	}
	switch u.Scheme {
	case "http", "https":
	case "file":
		// Like link navigation, a web page must not navigate to a
		// local file: file URLs are only reachable from file pages,
		// and a remote host part is never honored.
		if s.curURL == nil || s.curURL.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
			s.log("warn", "location: navigation to file: URLs is only allowed from file: pages: "+raw)
			return
		}
	default:
		s.log("warn", "location: navigation to "+u.Scheme+": URLs is not supported: "+raw)
		return
	}
	if cur := s.curURL; cur != nil && cur.Fragment != u.Fragment &&
		cur.Scheme == u.Scheme && cur.Host == u.Host &&
		cur.Path == u.Path && cur.RawQuery == u.RawQuery {
		oldHref := cur.String()
		resolved := cloneURL(u)
		if replace {
			if s.hashReplace != nil {
				s.hashReplace(resolved)
			} else {
				s.curURL = cloneURL(resolved)
			}
		} else if s.hashNav != nil {
			s.hashNav(resolved)
		} else {
			s.curURL = cloneURL(resolved)
		}
		newHref := resolved.String()
		s.scheduleInternalTask("hashchange", func() {
			s.fireWindowEvent("hashchange", map[string]goja.Value{
				"oldURL": s.vm.ToValue(oldHref),
				"newURL": s.vm.ToValue(newHref),
			})
		})
		return
	}
	s.requestNavigate(u, replace, false)
}
