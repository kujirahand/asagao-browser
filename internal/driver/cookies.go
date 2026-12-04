package driver

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Cookie is one cookie of the tab's jar, in the shape the W3C
// WebDriver cookie endpoints use. The standard library's cookie jar
// only reports the name and value of the cookies that match a URL,
// so Path / Domain / Expiry are only ever filled for cookies being
// added, never for cookies read back.
type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Path     string `json:"path,omitempty"`
	Domain   string `json:"domain,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
	Expiry   *int64 `json:"expiry,omitempty"`
	SameSite string `json:"sameSite,omitempty"`
}

// cookieJar returns the tab's cookie jar and the current page URL.
// Cookie operations act on the jar of the HTTP client the tab's
// loader was built with; a tab whose loader falls back to netload's
// shared default client has no reachable jar and reports
// UnsupportedOperationError. The current page must be http(s):
// cookies are scoped to it, as in WebDriver.
func (d *Driver) cookieJar() (http.CookieJar, *url.URL, error) {
	c := d.tab.HTTPClient()
	if c == nil || c.Jar == nil {
		return nil, nil, newError(UnsupportedOperationError, "cookies are unavailable: the tab's loader has no cookie jar")
	}
	u, err := url.Parse(d.tab.CurrentURL())
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, nil, newError(UnsupportedOperationError, "cookies need a current http(s) page, not %q", d.tab.CurrentURL())
	}
	return c.Jar, u, nil
}

// Cookies returns the cookies the jar would send to the current
// page's URL.
func (d *Driver) Cookies() ([]Cookie, error) {
	jar, u, err := d.cookieJar()
	if err != nil {
		return nil, err
	}
	cks := jar.Cookies(u)
	out := make([]Cookie, 0, len(cks))
	for _, c := range cks {
		out = append(out, Cookie{Name: c.Name, Value: c.Value})
	}
	return out, nil
}

// AddCookie adds c to the jar. The cookie is set for its Domain
// when one is given (under the current page's scheme), and for the
// current page's host otherwise. The change lives in the jar only:
// unlike cookies a server sets during a load, it is not written to
// the persistent cookie file.
func (d *Driver) AddCookie(c Cookie) error {
	jar, u, err := d.cookieJar()
	if err != nil {
		return err
	}
	if c.Name == "" {
		return newError(InvalidArgumentError, "cookie name is required")
	}
	if c.Domain != "" {
		// The W3C "invalid cookie domain" rule: a remote end may
		// only set cookies for the current page's host or one of
		// its parent domains.
		dom := strings.TrimPrefix(strings.ToLower(c.Domain), ".")
		host := strings.ToLower(u.Hostname())
		if host != dom && !strings.HasSuffix(host, "."+dom) {
			return newError(InvalidCookieDomainError, "cookie domain %q does not match the current page host %q", c.Domain, host)
		}
	}
	target := u
	if c.Domain != "" {
		target = &url.URL{Scheme: u.Scheme, Host: c.Domain, Path: "/"}
	}
	ck := &http.Cookie{
		Name:     c.Name,
		Value:    c.Value,
		Path:     c.Path,
		Domain:   c.Domain,
		Secure:   c.Secure,
		HttpOnly: c.HTTPOnly,
	}
	if ck.Path == "" {
		ck.Path = "/"
	}
	if c.Expiry != nil {
		ck.Expires = time.Unix(*c.Expiry, 0).UTC()
	}
	switch strings.ToLower(c.SameSite) {
	case "lax":
		ck.SameSite = http.SameSiteLaxMode
	case "strict":
		ck.SameSite = http.SameSiteStrictMode
	case "none":
		ck.SameSite = http.SameSiteNoneMode
	}
	jar.SetCookies(target, []*http.Cookie{ck})
	return nil
}

// DeleteCookie removes the cookie called name from the jar, at
// every path it may have been set with for the current host: the
// jar keys cookies by (name, domain, path) and does not reveal the
// path, so every ancestor path of the current URL is expired —
// exactly the set of paths whose cookies are visible here.
func (d *Driver) DeleteCookie(name string) error {
	jar, u, err := d.cookieJar()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	expire := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		jar.SetCookies(u, []*http.Cookie{{
			Name:    name,
			Path:    p,
			Expires: time.Unix(0, 0),
			MaxAge:  -1,
		}})
	}
	expire(u.Path)
	for p := defaultPath(u.Path); ; p = defaultPath(p) {
		expire(p)
		if p == "/" {
			break
		}
	}
	return nil
}

// DeleteAllCookies removes every cookie the jar would send to the
// current page's URL.
func (d *Driver) DeleteAllCookies() error {
	cks, err := d.Cookies()
	if err != nil {
		return err
	}
	for _, c := range cks {
		if err := d.DeleteCookie(c.Name); err != nil {
			return err
		}
	}
	return nil
}

// defaultPath is the RFC 6265 default-path of a URL path.
func defaultPath(p string) string {
	if p == "" || p[0] != '/' {
		return "/"
	}
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return "/"
}
