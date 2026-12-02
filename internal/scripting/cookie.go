package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

// cookieEntry is one cookie managed by the scripting layer for document.cookie
// and the Cookie Store API.
type cookieEntry struct {
	Name     string
	Value    string
	Domain   string // normalized lowercase domain without leading dot; empty when host-only
	Host     string // request host (lowercase) where the cookie was set
	HostOnly bool
	Path     string
	Expires  *time.Time // nil for session cookie
	Secure   bool
	SameSite string // "strict", "lax", or "none"
}

func (c *cookieEntry) key() string {
	d := c.Domain
	if c.HostOnly {
		d = "host:" + c.Host
	}
	return c.Name + "\x00" + d + "\x00" + c.Path
}

// jsCookieStore holds cookies visible to scripts on a session and mirrors
// mutations to an optional http.CookieJar so fetch / XMLHttpRequest share the
// same cookie state.
type jsCookieStore struct {
	entries []*cookieEntry
	deleted map[string]bool // names explicitly deleted by JS
}

func newJSCookieStore() *jsCookieStore {
	return &jsCookieStore{deleted: map[string]bool{}}
}

func defaultCookiePathForURL(u *url.URL) string {
	if u == nil || u.Path == "" || !strings.HasPrefix(u.Path, "/") {
		return "/"
	}
	idx := strings.LastIndex(u.Path, "/")
	if idx <= 0 {
		return "/"
	}
	return u.Path[:idx]
}

func cookieHostForURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func cookieDomainMatches(host, domain string, hostOnly bool) bool {
	if hostOnly {
		return host == domain
	}
	if host == domain {
		return true
	}
	return strings.HasSuffix(host, "."+domain)
}

func cookiePathMatches(reqPath, cookiePath string) bool {
	if reqPath == "" {
		reqPath = "/"
	}
	if reqPath == cookiePath {
		return true
	}
	if strings.HasPrefix(reqPath, cookiePath) {
		if strings.HasSuffix(cookiePath, "/") {
			return true
		}
		if len(reqPath) > len(cookiePath) && reqPath[len(cookiePath)] == '/' {
			return true
		}
	}
	return false
}

func sameSiteString(ss http.SameSite) string {
	switch ss {
	case http.SameSiteStrictMode:
		return "strict"
	case http.SameSiteNoneMode:
		return "none"
	default:
		return "lax"
	}
}

func isHTTPURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	s := strings.ToLower(u.Scheme)
	return s == "http" || s == "https"
}

// setFromHeader parses a document.cookie assignment string (Set-Cookie syntax)
// and updates the store (and optional http.CookieJar).
func (cs *jsCookieStore) setFromHeader(u *url.URL, raw string, now time.Time, jar http.CookieJar) (changed, deleted *cookieEntry, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, false
	}
	// If there is no '=' before the first ';', treat the token as a nameless cookie value.
	firstPart := raw
	if semi := strings.IndexByte(raw, ';'); semi >= 0 {
		firstPart = raw[:semi]
	}
	if !strings.Contains(firstPart, "=") {
		raw = "=" + raw
	}
	ck, err := http.ParseSetCookie(raw)
	if err != nil {
		return nil, nil, false
	}
	// Scripts cannot create or overwrite HttpOnly cookies.
	if ck.HttpOnly {
		return nil, nil, false
	}
	entry := cookieEntry{
		Name:     ck.Name,
		Value:    ck.Value,
		Path:     ck.Path,
		Secure:   ck.Secure,
		SameSite: sameSiteString(ck.SameSite),
	}
	if ck.Domain != "" {
		entry.Domain = strings.ToLower(strings.TrimPrefix(ck.Domain, "."))
		entry.HostOnly = false
	} else {
		entry.HostOnly = true
	}
	// Determine expiry: in net/http, MaxAge < 0 means delete now (including Max-Age=0).
	if ck.MaxAge < 0 {
		past := now.Add(-time.Second)
		entry.Expires = &past
	} else if ck.MaxAge > 0 {
		exp := now.Add(time.Duration(ck.MaxAge) * time.Second)
		entry.Expires = &exp
	} else if !ck.Expires.IsZero() {
		exp := ck.Expires.UTC()
		entry.Expires = &exp
	}

	changed, deleted, ok = cs.setEntry(u, entry, now)
	if ok && jar != nil && isHTTPURL(u) {
		jar.SetCookies(u, []*http.Cookie{ck})
	}
	return changed, deleted, ok
}

// setEntry validates and applies a single cookie entry.
func (cs *jsCookieStore) setEntry(u *url.URL, e cookieEntry, now time.Time) (changed, deleted *cookieEntry, ok bool) {
	host := cookieHostForURL(u)
	e.Host = host
	if e.Domain == "" {
		e.HostOnly = true
		e.Domain = host
	} else {
		e.Domain = strings.ToLower(strings.TrimPrefix(e.Domain, "."))
		if host != "" && !cookieDomainMatches(host, e.Domain, false) {
			return nil, nil, false
		}
	}
	if e.Path == "" || !strings.HasPrefix(e.Path, "/") {
		e.Path = defaultCookiePathForURL(u)
	}
	if e.SameSite == "" {
		e.SameSite = "lax"
	}

	expired := e.Expires != nil && !e.Expires.After(now)
	k := e.key()
	for i, cur := range cs.entries {
		if cur.key() == k {
			if expired {
				cp := *cur
				cs.entries = append(cs.entries[:i], cs.entries[i+1:]...)
				cs.deleted[e.Name] = true
				return nil, &cp, true
			}
			cp := e
			cs.entries[i] = &cp
			delete(cs.deleted, e.Name)
			return &cp, nil, true
		}
	}
	if expired {
		cs.deleted[e.Name] = true
		return nil, &e, true
	}
	cp := e
	cs.entries = append(cs.entries, &cp)
	delete(cs.deleted, e.Name)
	return &cp, nil, true
}

// deleteByName removes cookies matching name (and optional domain/path).
func (cs *jsCookieStore) deleteByName(u *url.URL, name, domain, path string, jar http.CookieJar) *cookieEntry {
	hasPath := path != ""
	if !hasPath {
		path = "/"
	}
	normDomain := strings.ToLower(strings.TrimPrefix(domain, "."))
	var removed *cookieEntry
	kept := cs.entries[:0]
	for _, cur := range cs.entries {
		match := cur.Name == name
		if match && normDomain != "" && cur.Domain != normDomain {
			match = false
		}
		if match && hasPath && cur.Path != path {
			match = false
		}
		if match && removed == nil {
			cp := *cur
			removed = &cp
			continue
		}
		kept = append(kept, cur)
	}
	cs.entries = kept
	cs.deleted[name] = true
	if jar != nil && isHTTPURL(u) {
		jar.SetCookies(u, []*http.Cookie{{
			Name:   name,
			Value:  "",
			Domain: normDomain,
			Path:   path,
			MaxAge: -1,
		}})
	}
	return removed
}

// match returns all non-expired cookies applicable to u, merging any cookies
// from jar that were received via HTTP responses.
func (cs *jsCookieStore) match(u *url.URL, now time.Time, jar http.CookieJar) []*cookieEntry {
	host := cookieHostForURL(u)
	reqPath := "/"
	if u != nil && u.Path != "" {
		reqPath = u.Path
	}
	isHTTPS := u == nil || !strings.EqualFold(u.Scheme, "http")

	// Prune expired cookies first.
	live := cs.entries[:0]
	for _, c := range cs.entries {
		if c.Expires != nil && !c.Expires.After(now) {
			continue
		}
		live = append(live, c)
	}
	cs.entries = live

	var out []*cookieEntry
	seenNames := map[string]bool{}
	for _, c := range cs.entries {
		if c.Secure && !isHTTPS {
			continue
		}
		if host != "" && !cookieDomainMatches(host, c.Domain, c.HostOnly) {
			continue
		}
		if !cookiePathMatches(reqPath, c.Path) {
			continue
		}
		cp := *c
		out = append(out, &cp)
		seenNames[c.Name] = true
	}

	if jar != nil && isHTTPURL(u) {
		for _, hc := range jar.Cookies(u) {
			if seenNames[hc.Name] || cs.deleted[hc.Name] {
				continue
			}
			out = append(out, &cookieEntry{
				Name:     hc.Name,
				Value:    hc.Value,
				Domain:   host,
				Host:     host,
				HostOnly: true,
				Path:     "/",
				SameSite: "lax",
			})
		}
	}
	return out
}

// cookieHeader formats matching cookies as a document.cookie string.
func (cs *jsCookieStore) cookieHeader(u *url.URL, now time.Time, jar http.CookieJar) string {
	list := cs.match(u, now, jar)
	if len(list) == 0 {
		return ""
	}
	parts := make([]string, len(list))
	for i, c := range list {
		if c.Name == "" {
			parts[i] = c.Value
		} else {
			parts[i] = c.Name + "=" + c.Value
		}
	}
	return strings.Join(parts, "; ")
}
