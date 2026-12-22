//go:build asagao_js

package scripting

import (
	"net/url"
	"strings"

	"github.com/kujirahand/jswani-go/jswani"
)

// encodeURLQuery percent-encodes the bytes of a resolved URL's
// query per the URL Standard's query percent-encode set (plus the
// apostrophe for special schemes). net/url prints RawQuery
// verbatim, so without this a non-ASCII query would serialize raw
// (ä) instead of percent-encoded (%C3%A4) (Issue #866). Existing
// %XX escapes pass through: '%' itself is not in the set.
func encodeURLQuery(q, scheme string) string {
	special := scheme == "http" || scheme == "https" || scheme == "ws" ||
		scheme == "wss" || scheme == "ftp" || scheme == "file"
	const hexd = "0123456789ABCDEF"
	var sb strings.Builder
	for i := 0; i < len(q); i++ {
		c := q[i]
		if c <= 0x1f || c > 0x7e || c == ' ' || c == '"' || c == '#' ||
			c == '<' || c == '>' || (special && c == '\'') {
			sb.WriteByte('%')
			sb.WriteByte(hexd[c>>4])
			sb.WriteByte(hexd[c&0xf])
		} else {
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

// installLocation exposes the page URL as location (window.location, the
// global) and document.location, plus document.URL. Values reflect the live
// session URL so history.pushState / replaceState / traversal and
// location.hash updates are immediately visible. Full document navigation
// (assigning href, assign, replace, reload) is reported to the host through
// requestNavigate; fragment-only changes stay inside the session.
func (s *jswaniSession) installLocation() {
	vm := s.vm
	parts := func() locationParts { return newLocationParts(s.currentURL()) }
	loc := vm.NewObject()
	ro := func(name string, get func() string) {
		loc.DefineAccessorProperty(name, vm.ToValue(get),
			jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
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
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			oldHref := parts().Href
			raw := call.Argument(0).String()
			frag := strings.TrimPrefix(raw, "#")
			u := cloneURL(s.currentURL())
			if u == nil {
				u = &url.URL{Scheme: "about", Opaque: "blank"}
			}
			if u.Fragment == frag {
				return jswani.Undefined()
			}
			u.Fragment = frag
			if s.hashNav != nil {
				s.hashNav(u) // pushes a history entry and updates curURL
			} else {
				s.curURL = u
			}
			newHref := parts().Href
			s.scheduleInternalTask("hashchange", func() {
				s.fireWindowEvent("hashchange", map[string]jswani.Value{
					"oldURL": vm.ToValue(oldHref),
					"newURL": vm.ToValue(newHref),
				})
			})
			return jswani.Undefined()
		}),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	setter := func(call jswani.FunctionCall) jswani.Value {
		s.navigateTo(call.Argument(0).String(), false)
		return jswani.Undefined()
	}
	navFn := func(replace bool) func(jswani.FunctionCall) jswani.Value {
		return func(call jswani.FunctionCall) jswani.Value {
			if len(call.Arguments) == 0 || jswani.IsUndefined(call.Argument(0)) {
				return jswani.Undefined()
			}
			s.navigateTo(call.Argument(0).String(), replace)
			return jswani.Undefined()
		}
	}
	loc.DefineAccessorProperty("href", vm.ToValue(func() string { return parts().Href }),
		vm.ToValue(setter), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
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

	vm.GlobalObject().DefineAccessorProperty("location", vm.ToValue(func() jswani.Value { return loc.Val() }),
		vm.ToValue(setter), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.b.doc.DefineAccessorProperty("location", vm.ToValue(func() jswani.Value { return loc.Val() }),
		vm.ToValue(setter), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.b.doc.DefineAccessorProperty("URL", vm.ToValue(func() string { return parts().Href }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// document.documentURI is the document URL, like URL.
	s.b.doc.DefineAccessorProperty("documentURI", vm.ToValue(func() string { return parts().Href }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// document.baseURI is the URL relative references resolve against:
	// the <base href> when there is one, else the document URL
	// (about:blank for a document without a URL).
	s.b.doc.DefineAccessorProperty("baseURI", vm.ToValue(func() string {
		if base := s.resolveBaseURL(); base != nil {
			return base.String()
		}
		return parts().Href
	}), jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	s.b.resolveHref = func(raw string) string {
		base := s.resolveBaseURL()
		ref, err := url.Parse(raw)
		if err != nil {
			return raw
		}
		if base == nil {
			// No document base (a detached document, or a session
			// without a URL): an absolute reference still
			// serializes per the URL Standard, query encoding
			// included; anything else is returned as written.
			if ref.IsAbs() {
				ref.RawQuery = encodeURLQuery(ref.RawQuery, ref.Scheme)
				return ref.String()
			}
			return raw
		}
		resolved := base.ResolveReference(ref)
		resolved.RawQuery = encodeURLQuery(resolved.RawQuery, resolved.Scheme)
		return resolved.String()
	}
	// document.referrer is the referring document's URL and "" when
	// there was none; it is never undefined (Issue #372).
	s.b.doc.DefineAccessorProperty("referrer", vm.ToValue(func() string { return s.referrer }),
		jswani.Value{}, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	// document.domain is the host name until a script relaxes it to a
	// parent domain, and "" for an opaque origin (Issue #582).
	s.b.doc.DefineAccessorProperty("domain", vm.ToValue(func() string {
		host, ok := originHostname(s.currentURL())
		if !ok {
			return ""
		}
		if s.domain != "" {
			return s.domain
		}
		return host
	}), vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
		host, ok := originHostname(s.currentURL())
		if !ok {
			panic(s.namedError("SecurityError", "document.domain cannot be set on a document with an opaque origin"))
		}
		value := call.Argument(0).String()
		if !validDocumentDomain(host, value) {
			panic(s.namedError("SecurityError", "document.domain cannot be set to "+value))
		}
		s.domain = strings.ToLower(value)
		return jswani.Undefined()
	}), jswani.FLAG_FALSE, jswani.FLAG_TRUE)
}

// navigateTo resolves raw against the current URL and navigates there.
// Only http, https and file URLs are accepted. A change of the fragment
// alone is a same-document navigation handled in the session; anything
// else is handed to the host.
func (s *jswaniSession) navigateTo(raw string, replace bool) {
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
			s.fireWindowEvent("hashchange", map[string]jswani.Value{
				"oldURL": s.vm.ToValue(oldHref),
				"newURL": s.vm.ToValue(newHref),
			})
		})
		return
	}
	s.requestNavigate(u, replace, false)
}
