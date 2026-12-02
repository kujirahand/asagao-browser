// Package httpcache holds the pure policy decisions of an HTTP cache
// (RFC 9111): whether a response may be stored, how long it stays fresh,
// and whether a stored copy is still fresh. It does no storage and no
// network I/O; it only looks at headers and times.
package httpcache

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// directives parses every Cache-Control field line in h into a map from
// lower-cased directive name to its value (quotes removed, empty for
// directives without an argument).
func directives(h http.Header) map[string]string {
	out := map[string]string{}
	for _, line := range h.Values("Cache-Control") {
		for _, part := range splitList(line) {
			name, val, _ := strings.Cut(part, "=")
			name = strings.ToLower(strings.TrimSpace(name))
			if name == "" {
				continue
			}
			val = strings.Trim(strings.TrimSpace(val), `"`)
			if _, dup := out[name]; !dup {
				out[name] = val
			}
		}
	}
	return out
}

// splitList splits a comma-separated header value, ignoring commas inside
// quoted strings, and trims each element.
func splitList(s string) []string {
	var parts []string
	var b strings.Builder
	quoted := false
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			// A quoted-pair: the rune is data, never a delimiter.
			escaped = false
			b.WriteRune(r)
		case quoted && r == '\\':
			escaped = true
			b.WriteRune(r)
		case r == '"':
			quoted = !quoted
			b.WriteRune(r)
		case r == ',' && !quoted:
			parts = append(parts, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	parts = append(parts, strings.TrimSpace(b.String()))
	return parts
}

// Storable reports whether a response to a request may be stored. Only GET
// responses are stored; requests carrying Authorization, no-store on either
// side, and Vary: * make the response unstorable. Only complete final
// responses are stored: 1xx, 206 and 304 never are. must-revalidate does not
// prevent storing.
func Storable(method string, reqHdr, respHdr http.Header, status int) bool {
	if method != http.MethodGet {
		return false
	}
	if status < 200 || status == http.StatusPartialContent || status == http.StatusNotModified {
		return false
	}
	if reqHdr.Get("Authorization") != "" {
		return false
	}
	if _, ok := directives(reqHdr)["no-store"]; ok {
		return false
	}
	if _, ok := directives(respHdr)["no-store"]; ok {
		return false
	}
	for _, line := range respHdr.Values("Vary") {
		for _, f := range splitList(line) {
			if f == "*" {
				return false
			}
		}
	}
	return true
}

// Lifetime returns the explicit freshness lifetime of a response. max-age
// takes precedence; otherwise Expires minus Date is used. ok is false when
// neither gives a usable value (no heuristic freshness). An invalid max-age
// or Expires value yields a zero lifetime (already stale), as RFC 9111
// requires. A negative lifetime is clamped to zero.
func Lifetime(respHdr http.Header) (time.Duration, bool) {
	if v, ok := directives(respHdr)["max-age"]; ok {
		secs, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return 0, true
		}
		return time.Duration(secs) * time.Second, true
	}
	if respHdr.Get("Expires") == "" {
		return 0, false
	}
	date, ok := httpDate(respHdr, "Date")
	if !ok {
		return 0, false
	}
	expires, ok := httpDate(respHdr, "Expires")
	if !ok {
		return 0, true
	}
	return max(expires.Sub(date), 0), true
}

// Fresh reports whether a response stored at storedAt can still be served
// at now without revalidation. The current age is the larger of the apparent
// age (storedAt - Date, 0 without Date) and the Age header, plus the time
// since storage. A response with no-cache or no explicit lifetime is never
// fresh.
func Fresh(respHdr http.Header, storedAt, now time.Time) bool {
	if _, ok := directives(respHdr)["no-cache"]; ok {
		return false
	}
	life, ok := Lifetime(respHdr)
	if !ok {
		return false
	}
	return currentAge(respHdr, storedAt, now) < life
}

// Staleness returns how long past its lifetime a response stored at
// storedAt is at now, or 0 while it is still fresh. A response without an
// explicit lifetime has a lifetime of zero, so its staleness is its age.
func Staleness(respHdr http.Header, storedAt, now time.Time) time.Duration {
	life, _ := Lifetime(respHdr)
	return max(currentAge(respHdr, storedAt, now)-life, 0)
}

func currentAge(respHdr http.Header, storedAt, now time.Time) time.Duration {
	var apparent time.Duration
	if date, ok := httpDate(respHdr, "Date"); ok {
		apparent = max(storedAt.Sub(date), 0)
	}
	var ageHdr time.Duration
	if v := strings.TrimSpace(respHdr.Get("Age")); v != "" {
		if secs, err := strconv.ParseUint(v, 10, 32); err == nil {
			ageHdr = time.Duration(secs) * time.Second
		}
	}
	return max(apparent, ageHdr) + max(now.Sub(storedAt), 0)
}

func httpDate(h http.Header, name string) (time.Time, bool) {
	v := h.Get(name)
	if v == "" {
		return time.Time{}, false
	}
	t, err := http.ParseTime(v)
	return t, err == nil
}
