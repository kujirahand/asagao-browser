package httpcache

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// notModifiedSkip lists headers a 304 never contributes to the stored
// response: representation metadata (they describe the body, which a 304
// does not carry), cookies, and hop-by-hop headers.
var notModifiedSkip = map[string]bool{
	"Content-Length":      true,
	"Content-Encoding":    true,
	"Content-Type":        true,
	"Content-Language":    true,
	"Content-Range":       true,
	"Content-Md5":         true,
	"Etag":                true,
	"Last-Modified":       true,
	"Set-Cookie":          true,
	"Set-Cookie2":         true,
	"Connection":          true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
}

// MergeNotModified returns the stored headers updated with those of a 304
// response. Representation metadata, Set-Cookie and hop-by-hop headers of
// the 304 are ignored; Date keeps the newer of the two values; every other
// header of the 304 replaces the stored one. Neither argument is modified.
func MergeNotModified(stored, notModified http.Header) http.Header {
	out := stored.Clone()
	if out == nil {
		out = http.Header{}
	}
	for key, vals := range notModified {
		key = http.CanonicalHeaderKey(key)
		if notModifiedSkip[key] {
			continue
		}
		if key == "Date" {
			newer, ok := httpDate(notModified, "Date")
			if !ok {
				continue
			}
			if old, ok := httpDate(out, "Date"); ok && !newer.After(old) {
				continue
			}
		}
		out[key] = append([]string(nil), vals...)
	}
	return out
}

// VaryStorable reports whether the Vary header of a response permits
// storing it. The cache only keys on Accept-Encoding, so a response with no
// Vary or with Vary: Accept-Encoding alone is storable; any other field
// (and *) is not.
func VaryStorable(respHdr http.Header) bool {
	for _, line := range respHdr.Values("Vary") {
		for _, f := range splitList(line) {
			if f != "" && !strings.EqualFold(f, "Accept-Encoding") {
				return false
			}
		}
	}
	return true
}

// RequestControl is the cache-relevant reading of a request's
// Cache-Control (and legacy Pragma) headers.
type RequestControl struct {
	// NoStore: neither store the response nor answer from the cache.
	NoStore bool
	// Revalidate: a stored response must be revalidated with the origin
	// before use (no-cache, max-age=0, or Pragma: no-cache without
	// Cache-Control).
	Revalidate bool
	// MaxStale is how far past its lifetime a stored response may still be
	// served (max-stale=N). MaxStaleAny is set for a bare max-stale, which
	// accepts any staleness. Both are for the history mode.
	MaxStale    time.Duration
	MaxStaleAny bool
}

// ParseRequestControl interprets the cache directives of a request.
func ParseRequestControl(reqHdr http.Header) RequestControl {
	var rc RequestControl
	d := directives(reqHdr)
	if _, ok := d["no-store"]; ok {
		rc.NoStore = true
	}
	if _, ok := d["no-cache"]; ok {
		rc.Revalidate = true
	}
	if v, ok := d["max-age"]; ok {
		if secs, err := strconv.ParseUint(v, 10, 32); err != nil || secs == 0 {
			rc.Revalidate = true
		}
	}
	if len(reqHdr.Values("Cache-Control")) == 0 {
		for _, p := range splitList(strings.Join(reqHdr.Values("Pragma"), ",")) {
			if strings.EqualFold(p, "no-cache") {
				rc.Revalidate = true
			}
		}
	}
	if v, ok := d["max-stale"]; ok {
		if v == "" {
			rc.MaxStaleAny = true
		} else if secs, err := strconv.ParseUint(v, 10, 32); err == nil {
			rc.MaxStale = time.Duration(secs) * time.Second
		}
	}
	return rc
}

// RequiresRevalidation reports whether a stored response forbids serving
// it without revalidation: its Cache-Control carries no-cache or
// must-revalidate. A client's max-stale must not override either.
func RequiresRevalidation(respHdr http.Header) bool {
	dirs := directives(respHdr)
	_, noCache := dirs["no-cache"]
	_, mustReval := dirs["must-revalidate"]
	return noCache || mustReval
}
