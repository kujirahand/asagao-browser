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
// asagao_js tag; cors_goja.go performs the actual requests.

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
	switch name {
	case "accept", "accept-language", "content-language", "range":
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

// corsCheckResponse validates a (possibly cross-origin) response's
// Access-Control-Allow-Origin against the document origin. Credentialed
// requests never accept "*" and additionally require
// Access-Control-Allow-Credentials: true.
func corsCheckResponse(docOrigin string, credentialed bool, h http.Header) error {
	values := h.Values("Access-Control-Allow-Origin")
	if len(values) == 0 {
		return fmt.Errorf("cors: missing Access-Control-Allow-Origin")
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

	if !corsListContains(h.Values("Access-Control-Allow-Methods"), method, !credentialed) {
		return fmt.Errorf("cors: Access-Control-Allow-Methods does not allow method %q", method)
	}

	for _, name := range reqHeaders {
		if !corsListContains(h.Values("Access-Control-Allow-Headers"), name, !credentialed) {
			return fmt.Errorf("cors: Access-Control-Allow-Headers does not allow header %q", name)
		}
	}
	return nil
}

func corsListContains(values []string, want string, allowWildcard bool) bool {
	for _, value := range values {
		for _, entry := range strings.Split(value, ",") {
			entry = strings.TrimSpace(entry)
			if allowWildcard && entry == "*" {
				return true
			}
			if strings.EqualFold(entry, want) {
				return true
			}
		}
	}
	return false
}
