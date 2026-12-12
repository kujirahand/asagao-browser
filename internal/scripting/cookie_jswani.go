//go:build asagao_js

package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kujirahand/jswani-go/jswani"
)

// installCookies exposes document.cookie (getter/setter) and the global
// cookieStore (CookieStore API: get, getAll, set, delete, change event).
func (s *jswaniSession) installCookies() {
	vm := s.vm
	if s.cookies == nil {
		s.cookies = newJSCookieStore()
	}

	httpJar := func() http.CookieJar {
		c := s.getHTTPClient()
		if c == nil {
			return nil
		}
		return c.Jar
	}

	// document.cookie
	_ = s.b.doc.DefineAccessorProperty("cookie",
		vm.ToValue(func() string {
			return s.cookies.cookieHeader(s.currentURL(), s.clk.Now())
		}),
		vm.ToValue(func(call jswani.FunctionCall) jswani.Value {
			raw := call.Argument(0).String()
			s.cookies.setFromHeader(s.currentURL(), raw, s.clk.Now(), httpJar())
			return jswani.Undefined()
		}),
		jswani.FLAG_FALSE, jswani.FLAG_TRUE)

	// CookieStore prototype & constructor
	proto := vm.NewObject()
	proto.DefineDataPropertySymbol(jswani.SymToStringTag, vm.ToValue("CookieStore"),
		jswani.FLAG_FALSE, jswani.FLAG_FALSE, jswani.FLAG_TRUE)
	ctorVal := vm.ToValue(func(call jswani.ConstructorCall) *jswani.Object {
		panic(vm.NewTypeError("Illegal constructor"))
	})
	ctorObj := ctorVal.ToObject(vm)
	_ = ctorObj.Set("prototype", proto)
	_ = proto.Set("constructor", ctorObj)
	_ = vm.Set("CookieStore", ctorObj)

	csObj := vm.NewObject()
	_ = csObj.SetPrototype(proto)

	type csListener struct {
		val jswani.Value
		fn  jswani.Callable
	}
	var changeListeners []*csListener

	_ = csObj.Set("addEventListener", func(call jswani.FunctionCall) jswani.Value {
		if call.Argument(0).String() != "change" {
			return jswani.Undefined()
		}
		fn, ok := jswani.AssertFunction(call.Argument(1))
		if !ok {
			return jswani.Undefined()
		}
		for _, l := range changeListeners {
			if l.val.StrictEquals(call.Argument(1)) {
				return jswani.Undefined()
			}
		}
		changeListeners = append(changeListeners, &csListener{val: call.Argument(1), fn: fn})
		return jswani.Undefined()
	})
	_ = csObj.Set("removeEventListener", func(call jswani.FunctionCall) jswani.Value {
		if call.Argument(0).String() != "change" {
			return jswani.Undefined()
		}
		for i, l := range changeListeners {
			if l.val.StrictEquals(call.Argument(1)) {
				changeListeners = append(changeListeners[:i:i], changeListeners[i+1:]...)
				break
			}
		}
		return jswani.Undefined()
	})
	_ = csObj.Set("onchange", jswani.Null())

	toCookieItem := func(c *cookieEntry) *jswani.Object {
		o := vm.NewObject()
		_ = o.Set("name", c.Name)
		_ = o.Set("value", c.Value)
		if c.HostOnly || c.Domain == "" {
			_ = o.Set("domain", jswani.Null())
		} else {
			_ = o.Set("domain", c.Domain)
		}
		_ = o.Set("path", c.Path)
		if c.Expires != nil {
			_ = o.Set("expires", float64(c.Expires.UnixMilli()))
		} else {
			_ = o.Set("expires", jswani.Null())
		}
		_ = o.Set("secure", c.Secure)
		_ = o.Set("sameSite", c.SameSite)
		return o
	}

	fireChange := func(changed, deleted *cookieEntry) {
		if changed == nil && deleted == nil {
			return
		}
		ev := vm.NewObject()
		_ = ev.Set("type", "change")
		_ = ev.Set("target", csObj)
		_ = ev.Set("currentTarget", csObj)
		if changed != nil {
			_ = ev.Set("changed", vm.NewArray(toCookieItem(changed)))
		} else {
			_ = ev.Set("changed", vm.NewArray())
		}
		if deleted != nil {
			_ = ev.Set("deleted", vm.NewArray(toCookieItem(deleted)))
		} else {
			_ = ev.Set("deleted", vm.NewArray())
		}
		ls := append([]*csListener(nil), changeListeners...)
		for _, l := range ls {
			s.call("cookieStore change", l.fn, csObj.Val(), ev.Val())
		}
		if onCh := csObj.Get("onchange"); !onCh.IsZero() && !jswani.IsUndefined(onCh) && !jswani.IsNull(onCh) {
			if fn, ok := jswani.AssertFunction(onCh); ok {
				s.call("cookieStore onchange", fn, csObj.Val(), ev.Val())
			}
		}
	}

	parseQuery := func(arg jswani.Value) (name string, hasName bool, targetURL *url.URL, err error) {
		targetURL = s.currentURL()
		if arg.IsZero() || jswani.IsUndefined(arg) || jswani.IsNull(arg) {
			return "", false, targetURL, nil
		}
		if str, ok := arg.Export().(string); ok {
			return str, true, targetURL, nil
		}
		if o, ok := arg.AsObject(); ok {
			if nv := o.Get("name"); !nv.IsZero() && !jswani.IsUndefined(nv) && !jswani.IsNull(nv) {
				name = nv.String()
				hasName = true
			}
			if uv := o.Get("url"); !uv.IsZero() && !jswani.IsUndefined(uv) && !jswani.IsNull(uv) {
				raw := uv.String()
				parsed, perr := url.Parse(raw)
				if perr != nil {
					return "", false, nil, perr
				}
				if base := s.resolveBaseURL(); base != nil {
					parsed = base.ResolveReference(parsed)
					// The url option must stay on the document's origin;
					// otherwise one origin could read another's cookies.
					if newLocationParts(parsed).Origin != newLocationParts(targetURL).Origin {
						return "", false, nil, errCrossOriginCookieURL
					}
				}
				targetURL = parsed
			}
		}
		return name, hasName, targetURL, nil
	}

	_ = csObj.Set("get", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) == 0 {
			_ = reject(vm.NewTypeError("cookieStore.get: at least 1 argument required"))
			return vm.ToValue(p)
		}
		name, hasName, targetURL, err := parseQuery(call.Argument(0))
		if err != nil {
			_ = reject(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		list := s.cookies.match(targetURL, s.clk.Now())
		for _, c := range list {
			if !hasName || c.Name == name {
				_ = resolve(toCookieItem(c))
				return vm.ToValue(p)
			}
		}
		_ = resolve(jswani.Null())
		return vm.ToValue(p)
	})

	_ = csObj.Set("getAll", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		var arg jswani.Value
		if len(call.Arguments) > 0 {
			arg = call.Argument(0)
		}
		name, hasName, targetURL, err := parseQuery(arg)
		if err != nil {
			_ = reject(vm.NewTypeError(err.Error()))
			return vm.ToValue(p)
		}
		list := s.cookies.match(targetURL, s.clk.Now())
		var items []any
		for _, c := range list {
			if !hasName || c.Name == name {
				items = append(items, toCookieItem(c))
			}
		}
		_ = resolve(vm.NewArray(items...))
		return vm.ToValue(p)
	})

	_ = csObj.Set("set", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) == 0 {
			_ = reject(vm.NewTypeError("cookieStore.set: at least 1 argument required"))
			return vm.ToValue(p)
		}
		var entry cookieEntry
		entry.Path = "/"
		entry.SameSite = "lax"
		if str, ok := call.Argument(0).Export().(string); ok {
			if len(call.Arguments) < 2 {
				_ = reject(vm.NewTypeError("cookieStore.set: value is required"))
				return vm.ToValue(p)
			}
			entry.Name = str
			entry.Value = call.Argument(1).String()
		} else if o, ok := call.Argument(0).AsObject(); ok {
			if v := o.Get("name"); !v.IsZero() && !jswani.IsUndefined(v) {
				entry.Name = v.String()
			}
			if v := o.Get("value"); !v.IsZero() && !jswani.IsUndefined(v) {
				entry.Value = v.String()
			}
			if v := o.Get("domain"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
				entry.Domain = v.String()
			}
			if v := o.Get("path"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
				entry.Path = v.String()
			}
			if v := o.Get("sameSite"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
				ss := strings.ToLower(v.String())
				if ss == "strict" || ss == "lax" || ss == "none" {
					entry.SameSite = ss
				}
			}
			if v := o.Get("expires"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
				ms := int64(v.ToFloat())
				t := time.UnixMilli(ms).UTC()
				entry.Expires = &t
			}
		} else {
			_ = reject(vm.NewTypeError("cookieStore.set: invalid argument"))
			return vm.ToValue(p)
		}
		u := s.currentURL()
		changed, deleted, ok := s.cookies.setEntry(u, entry, s.clk.Now())
		if !ok {
			_ = reject(vm.NewTypeError("cookieStore.set: invalid cookie domain"))
			return vm.ToValue(p)
		}
		if jar := httpJar(); jar != nil && isHTTPURL(u) {
			hc := &http.Cookie{
				Name:   entry.Name,
				Value:  entry.Value,
				Domain: entry.Domain,
				Path:   entry.Path,
				Secure: entry.Secure,
			}
			if entry.Expires != nil {
				hc.Expires = *entry.Expires
			}
			jar.SetCookies(u, []*http.Cookie{hc})
		}
		fireChange(changed, deleted)
		_ = resolve(jswani.Undefined())
		return vm.ToValue(p)
	})

	_ = csObj.Set("delete", func(call jswani.FunctionCall) jswani.Value {
		p, resolve, reject := vm.NewPromise()
		if len(call.Arguments) == 0 {
			_ = reject(vm.NewTypeError("cookieStore.delete: at least 1 argument required"))
			return vm.ToValue(p)
		}
		var name, domain, path string
		if str, ok := call.Argument(0).Export().(string); ok {
			name = str
		} else if o, ok := call.Argument(0).AsObject(); ok {
			if v := o.Get("name"); !v.IsZero() && !jswani.IsUndefined(v) {
				name = v.String()
			}
			if v := o.Get("domain"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
				domain = v.String()
			}
			if v := o.Get("path"); !v.IsZero() && !jswani.IsUndefined(v) && !jswani.IsNull(v) {
				path = v.String()
			}
		} else {
			_ = reject(vm.NewTypeError("cookieStore.delete: invalid argument"))
			return vm.ToValue(p)
		}
		deleted := s.cookies.deleteByName(s.currentURL(), name, domain, path, httpJar())
		fireChange(nil, deleted)
		_ = resolve(jswani.Undefined())
		return vm.ToValue(p)
	})

	_ = vm.Set("cookieStore", csObj)
}
