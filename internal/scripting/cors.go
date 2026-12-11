package scripting

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// CORS support (Issue #118). This file holds the pure decision logic of
// the Fetch spec's CORS protocol so it can be unit-tested without the
// asagao_js tag; cors_jswani.go performs the actual requests.

// corsSameOrigin reports whether target is same-origin with the document
// at doc. Opaque origins ("null", e.g. file: documents) are never
// same-origin with anything, matching the spec's opaque-origin rules.
func corsSameOrigin(doc, target *url.URL) bool {
	docOrigin := newLocationParts(doc).Origin
	return docOrigin != "null" && docOrigin == newLocationParts(target).Origin
}

// corsSerializedOrigin returns the value to send in an Origin header for
// a document at doc ("null" for opaque origins).
func corsSerializedOrigin(doc *url.URL) string {
	return newLocationParts(doc).Origin
}

// credentialsMode is a request's Fetch credentials mode. Boolean APIs
// (XMLHttpRequest and EventSource withCredentials) map onto it as
// same-origin (false) or include (true); only fetch has omit.
type credentialsMode int

const (
	credentialsSameOrigin credentialsMode = iota
	credentialsOmit
	credentialsInclude
)

// allowsCookies reports whether a request to target may carry cookies
// under this mode, given the document URL. The answer also governs
// Set-Cookie storage for the response: a request made with a jar-less
// client neither sends nor stores, which is exactly what the mode
// requires of a non-credentialed hop.
func (m credentialsMode) allowsCookies(doc, target *url.URL) bool {
	switch m {
	case credentialsInclude:
		return true
	case credentialsOmit:
		return false
	default:
		return corsSameOrigin(doc, target)
	}
}

// corsIsSimpleRequest reports whether the request is a CORS "simple
// request" (safelisted method and headers) that needs no preflight.
func corsIsSimpleRequest(method string, h http.Header) bool {
	switch strings.ToUpper(method) {
	case "GET", "HEAD", "POST":
	default:
		return false
	}
	return len(corsNonSafelistedHeaders(h)) == 0
}

// corsNonSafelistedHeaders lists the author headers that are not
// CORS-safelisted, for the Access-Control-Request-Headers preflight
// header. User-Agent is engine-set, not author-set, so it never counts.
func corsNonSafelistedHeaders(h http.Header) []string {
	names := make(map[string]struct{})
	for name, values := range h {
		lower := strings.ToLower(name)
		if lower == "user-agent" {
			continue
		}
		if corsSafelistedHeader(lower, values) {
			continue
		}
		names[lower] = struct{}{}
	}

	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func corsSafelistedHeader(name string, values []string) bool {
	// A safelisted header value must be at most 128 bytes, and a Range
	// header is safelisted only when it holds a single simple range.
	for _, value := range values {
		if len(value) > 128 {
			return false
		}
	}
	switch name {
	case "accept", "accept-language", "content-language":
		return true
	case "range":
		for _, value := range values {
			if !corsSimpleRangeValue(value) {
				return false
			}
		}
		return true
	case "content-type":
		for _, value := range values {
			mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
			switch mediaType {
			case "application/x-www-form-urlencoded", "multipart/form-data", "text/plain":
			default:
				return false
			}
		}
		return true
	default:
		return false
	}
}

// corsSimpleRangeValue reports whether value is a "simple range
// header value" per the Fetch spec: "bytes=" followed by a range start,
// a "-", and an optional range end, with no further ranges.
func corsSimpleRangeValue(value string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(value), "bytes=")
	if !ok {
		return false
	}
	start, end, ok := strings.Cut(rest, "-")
	if !ok || start == "" || strings.Contains(end, "-") {
		return false
	}
	for _, part := range []string{start, end} {
		for _, c := range part {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

// corsCheckResponse validates a (possibly cross-origin) response's
// Access-Control-Allow-Origin against the document origin. Credentialed
// requests never accept "*" and additionally require
// Access-Control-Allow-Credentials: true.
func corsCheckResponse(docOrigin string, credentialed bool, h http.Header) error {
	values := h.Values("Access-Control-Allow-Origin")
	if len(values) != 1 {
		// Zero is a missing opt-in; more than one header (which a
		// combined "a, b" value also represents) can never match.
		return fmt.Errorf("cors: missing or multiple Access-Control-Allow-Origin")
	}
	allowedOrigin := strings.TrimSpace(values[0])

	if credentialed {
		if allowedOrigin != docOrigin {
			return fmt.Errorf("cors: Access-Control-Allow-Origin %q does not match origin %q", allowedOrigin, docOrigin)
		}
		if !strings.EqualFold(strings.TrimSpace(h.Get("Access-Control-Allow-Credentials")), "true") {
			return fmt.Errorf("cors: credentialed response requires Access-Control-Allow-Credentials: true")
		}
		return nil
	}

	if allowedOrigin != "*" && allowedOrigin != docOrigin {
		return fmt.Errorf("cors: Access-Control-Allow-Origin %q does not allow origin %q", allowedOrigin, docOrigin)
	}
	return nil
}

// corsCheckPreflight validates a preflight response: the CORS check
// plus the requested method and headers against
// Access-Control-Allow-Methods / Access-Control-Allow-Headers.
func corsCheckPreflight(docOrigin string, credentialed bool, method string, reqHeaders []string, h http.Header) error {
	if err := corsCheckResponse(docOrigin, credentialed, h); err != nil {
		return err
	}

	if !corsMethodAllowed(h.Values("Access-Control-Allow-Methods"), method, !credentialed) {
		return fmt.Errorf("cors: Access-Control-Allow-Methods does not allow method %q", method)
	}

	for _, name := range reqHeaders {
		// A wildcard in Access-Control-Allow-Headers never covers
		// Authorization; it must be listed explicitly.
		allowWildcard := !credentialed && name != "authorization"
		if !corsHeaderAllowed(h.Values("Access-Control-Allow-Headers"), name, allowWildcard) {
			return fmt.Errorf("cors: Access-Control-Allow-Headers does not allow header %q", name)
		}
	}
	return nil
}

// corsMethodAllowed reports whether the Access-Control-Allow-Methods
// list allows method. Method names are compared case-sensitively, as
// the Fetch spec requires.
func corsMethodAllowed(values []string, method string, allowWildcard bool) bool {
	return corsListContains(values, method, allowWildcard, false)
}

// corsHeaderAllowed reports whether the Access-Control-Allow-Headers
// list allows the (lowercased) header name. Header names are compared
// case-insensitively.
func corsHeaderAllowed(values []string, name string, allowWildcard bool) bool {
	return corsListContains(values, name, allowWildcard, true)
}

func corsListContains(values []string, want string, allowWildcard, fold bool) bool {
	for _, value := range values {
		for _, entry := range strings.Split(value, ",") {
			entry = strings.TrimSpace(entry)
			if allowWildcard && entry == "*" {
				return true
			}
			if entry == want || (fold && strings.EqualFold(entry, want)) {
				return true
			}
		}
	}
	return false
}
