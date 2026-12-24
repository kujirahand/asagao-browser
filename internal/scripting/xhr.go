package scripting

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// resolveXHRURL resolves raw against base and requires an http or https
// scheme so scripts cannot read local files or invoke non-HTTP schemes.
// data: URLs are the one exception (Issue #907): their content is
// carried in the URL itself, so answering one reads no file and makes
// no network access, and the policy above still holds. file: and every
// other scheme stay rejected.
func resolveXHRURL(base *url.URL, raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "data" {
		return u, nil
	}
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported XMLHttpRequest scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("missing host in XMLHttpRequest URL %q", raw)
	}
	return u, nil
}

// normalizeXHRMethod validates an HTTP method token and uppercases the
// standard methods as required by the Fetch/XHR specifications.
func normalizeXHRMethod(method string) (string, error) {
	if method == "" {
		return "", fmt.Errorf("empty HTTP method")
	}
	for i := 0; i < len(method); i++ {
		if !isHTTPTokenChar(method[i]) {
			return "", fmt.Errorf("invalid HTTP method %q", method)
		}
	}
	upper := strings.ToUpper(method)
	switch upper {
	case "CONNECT", "TRACE", "TRACK":
		return "", fmt.Errorf("forbidden HTTP method %q", method)
	case "DELETE", "GET", "HEAD", "OPTIONS", "POST", "PUT":
		return upper, nil
	default:
		return method, nil
	}
}

func isHTTPTokenChar(c byte) bool {
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
		return true
	}
	switch c {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}

// isForbiddenRequestHeader reports whether name is a forbidden request
// header per the Fetch specification (ignored by setRequestHeader).
func isForbiddenRequestHeader(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "proxy-") || strings.HasPrefix(lower, "sec-") {
		return true
	}
	switch lower {
	case "accept-charset", "accept-encoding", "access-control-request-headers",
		"access-control-request-method", "connection", "content-length",
		"cookie", "cookie2", "date", "dnt", "expect", "host", "keep-alive",
		"origin", "referer", "set-cookie", "te", "trailer",
		"transfer-encoding", "upgrade", "via":
		return true
	}
	return false
}

// formatResponseHeaders formats HTTP response headers for
// XMLHttpRequest.getAllResponseHeaders(): lowercased names sorted
// alphabetically, values joined by ", ", terminated by "\r\n", excluding
// Set-Cookie headers.
func formatResponseHeaders(h http.Header) string {
	if len(h) == 0 {
		return ""
	}
	type pair struct {
		name string
		val  string
	}
	pairs := make([]pair, 0, len(h))
	for k, vals := range h {
		lower := strings.ToLower(k)
		if lower == "set-cookie" || lower == "set-cookie2" {
			continue
		}
		pairs = append(pairs, pair{name: lower, val: strings.Join(vals, ", ")})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].name < pairs[j].name })
	var b strings.Builder
	for _, p := range pairs {
		b.WriteString(p.name)
		b.WriteString(": ")
		b.WriteString(p.val)
		b.WriteString("\r\n")
	}
	return b.String()
}

// lookupResponseHeader returns the combined header value for name
// (case-insensitive) and whether it was present, excluding Set-Cookie.
func lookupResponseHeader(h http.Header, name string) (string, bool) {
	lower := strings.ToLower(name)
	if lower == "set-cookie" || lower == "set-cookie2" {
		return "", false
	}
	vals := h.Values(name)
	if len(vals) == 0 {
		return "", false
	}
	return strings.Join(vals, ", "), true
}

// statusTextFromResponse extracts the reason phrase from resp.Status (e.g.
// "200 OK" -> "OK"), falling back to http.StatusText.
func statusTextFromResponse(resp *http.Response) string {
	if resp == nil {
		return ""
	}
	if _, text, ok := strings.Cut(resp.Status, " "); ok && text != "" {
		return text
	}
	return http.StatusText(resp.StatusCode)
}
