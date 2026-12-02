package scripting

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
)

// Bounds mirroring browser cookie limits, so a page cannot grow the
// store without limit.
const (
	maxCookiePairBytes = 4096
	maxStoredCookies   = 1000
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
}

func newJSCookieStore() *jsCookieStore {
	return &jsCookieStore{}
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

var errCrossOriginCookieURL = errCookieURL("cookieStore: url must be on the document origin")

type errCookieURL string

func (e errCookieURL) Error() string { return string(e) }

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
	if len(e.Name)+len(e.Value) > maxCookiePairBytes {
		return nil, nil, false
	}
	// A Secure cookie cannot be set from an insecure origin (loopback
	// counts as trustworthy, as in browsers).
	if e.Secure && u != nil && strings.EqualFold(u.Scheme, "http") &&
		host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return nil, nil, false
	}
	if e.Domain == "" {
		e.HostOnly = true
		e.Domain = host
	} else {
		e.Domain = strings.ToLower(strings.TrimPrefix(e.Domain, "."))
		if host != "" && !cookieDomainMatches(host, e.Domain, false) {
			return nil, nil, false
		}
		// Cookies for a public suffix (e.g. Domain=com) would leak to
		// every origin under it; browsers reject them.
		if ps, _ := publicsuffix.PublicSuffix(e.Domain); ps == e.Domain {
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
				return nil, &cp, true
			}
			cp := e
			cs.entries[i] = &cp
			return &cp, nil, true
		}
	}
	if expired {
		return nil, &e, true
	}
	cp := e
	cs.entries = append(cs.entries, &cp)
	// Evict the oldest cookies beyond the store cap.
	for len(cs.entries) > maxStoredCookies {
		cs.entries = append(cs.entries[:0:0], cs.entries[1:]...)
	}
	return &cp, nil, true
}

// deleteByName removes the script-visible cookie with the requested identity.
func (cs *jsCookieStore) deleteByName(u *url.URL, name, domain, path string, jar http.CookieJar) *cookieEntry {
	identity := cookieEntry{
		Name: name, Domain: strings.ToLower(strings.TrimPrefix(domain, ".")),
		Host: cookieHostForURL(u), HostOnly: domain == "", Path: path,
	}
	if identity.Path == "" {
		identity.Path = "/"
	}
	for i, cur := range cs.entries {
		if cur.key() != identity.key() || !cookieDomainMatches(identity.Host, cur.Domain, cur.HostOnly) {
			continue
		}
		cs.entries = append(cs.entries[:i], cs.entries[i+1:]...)
		if jar != nil && isHTTPURL(u) {
			jar.SetCookies(u, []*http.Cookie{{
				Name: name, Domain: identity.Domain, Path: identity.Path, MaxAge: -1,
			}})
		}
		return cur
	}
	return nil
}

// match returns script-visible cookies. The HTTP jar does not preserve
// HttpOnly metadata in Cookies, so its entries cannot be exposed to scripts.
func (cs *jsCookieStore) match(u *url.URL, now time.Time) []*cookieEntry {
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
	}

	return out
}

// cookieHeader formats matching cookies as a document.cookie string.
func (cs *jsCookieStore) cookieHeader(u *url.URL, now time.Time) string {
	list := cs.match(u, now)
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
