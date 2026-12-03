//go:build asagao_js

package scripting

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// corsFetchRequest describes one fetch/XHR request to run under the
// CORS protocol (see cors.go for the decision logic).
type corsFetchRequest struct {
	Doc          *url.URL
	Method       string
	Target       *url.URL
	Headers      http.Header
	Body         []byte
	User         string
	Pass         string
	HasAuth      bool
	Credentialed bool
}

// executeCORSRequest performs r like executeXHR, but enforces CORS:
// cross-origin requests carry an Origin header, non-simple requests are
// preceded by a preflight, redirects are followed manually so every
// hop's response is CORS-checked before it is exposed, and a response
// that fails the check is reported as a network error (its body never
// reaches the script). Same-origin requests behave exactly like
// executeXHR, except that a redirect hop leaving the origin is checked.
func executeCORSRequest(ctx context.Context, client *http.Client, r corsFetchRequest) xhrResult {
	docOrigin := corsSerializedOrigin(r.Doc)
	crossOrigin := !corsSameOrigin(r.Doc, r.Target)

	if crossOrigin && !corsIsSimpleRequest(r.Method, r.Headers) {
		reqHeaders := corsNonSafelistedHeaders(r.Headers)
		req, err := http.NewRequestWithContext(ctx, http.MethodOptions, r.Target.String(), nil)
		if err != nil {
			return corsErrorResult(ctx, err)
		}
		req.Header.Set("Origin", docOrigin)
		req.Header.Set("Access-Control-Request-Method", r.Method)
		if len(reqHeaders) > 0 {
			req.Header.Set("Access-Control-Request-Headers", strings.Join(reqHeaders, ", "))
		}

		// A preflight never carries credentials: drop the cookie jar.
		preflightClient := corsNoRedirectClient(client)
		preflightClient.Jar = nil
		resp, err := preflightClient.Do(req)
		if err != nil {
			return corsErrorResult(ctx, err)
		}
		_, readErr := io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		closeErr := resp.Body.Close()
		if readErr != nil {
			return corsErrorResult(ctx, readErr)
		}
		if closeErr != nil {
			return corsErrorResult(ctx, closeErr)
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return xhrResult{err: fmt.Errorf("cors: preflight returned HTTP status %d", resp.StatusCode)}
		}
		if err := corsCheckPreflight(docOrigin, r.Credentialed, r.Method, reqHeaders, resp.Header); err != nil {
			return xhrResult{err: err}
		}
	}

	currentURL := r.Target
	originalOrigin := newLocationParts(r.Target).Origin
	method := r.Method
	body := r.Body
	// hdrs tracks the request headers across redirect hops; when a
	// redirect drops the body, Content-Type goes with it.
	hdrs := r.Headers
	noRedirectClient := corsNoRedirectClient(client)

	for hop := 0; ; hop++ {
		var bodyReader io.Reader
		if len(body) > 0 {
			bodyReader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, currentURL.String(), bodyReader)
		if err != nil {
			return corsErrorResult(ctx, err)
		}
		req.Header = corsCloneHeaders(hdrs)
		req.Header.Del("Origin")
		currentCrossOrigin := !corsSameOrigin(r.Doc, currentURL)
		if currentCrossOrigin {
			req.Header.Set("Origin", docOrigin)
		}
		if r.HasAuth && (hop == 0 || newLocationParts(currentURL).Origin == originalOrigin) {
			req.SetBasicAuth(r.User, r.Pass)
		}

		resp, err := noRedirectClient.Do(req)
		if err != nil {
			return corsErrorResult(ctx, err)
		}

		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxXHRBytes+1))
		closeErr := resp.Body.Close()
		if readErr != nil {
			return corsErrorResult(ctx, readErr)
		}
		if closeErr != nil {
			return corsErrorResult(ctx, closeErr)
		}
		if int64(len(data)) > maxXHRBytes {
			return xhrResult{err: fmt.Errorf("response exceeds %d bytes", maxXHRBytes)}
		}

		if corsRedirectStatus(resp.StatusCode) && resp.Header.Get("Location") != "" {
			if hop >= 10 {
				return xhrResult{err: errors.New("stopped after 10 redirects")}
			}
			if currentCrossOrigin {
				if err := corsCheckResponse(docOrigin, r.Credentialed, resp.Header); err != nil {
					return xhrResult{err: err}
				}
			}

			location, err := url.Parse(resp.Header.Get("Location"))
			if err != nil {
				return xhrResult{err: fmt.Errorf("cors: invalid redirect URL: %w", err)}
			}
			nextURL := currentURL.ResolveReference(location)
			scheme := strings.ToLower(nextURL.Scheme)
			if (scheme != "http" && scheme != "https") || nextURL.Host == "" {
				return xhrResult{err: fmt.Errorf("cors: unsupported redirect URL %q", nextURL.String())}
			}

			switch resp.StatusCode {
			case http.StatusSeeOther:
				if method != http.MethodHead {
					method = http.MethodGet
					body = nil
				}
			case http.StatusMovedPermanently, http.StatusFound:
				if method == http.MethodPost {
					method = http.MethodGet
					body = nil
				}
			}
			if body == nil && len(r.Body) > 0 {
				hdrs = corsCloneHeaders(hdrs)
				hdrs.Del("Content-Type")
			}
			currentURL = nextURL
			continue
		}

		if currentCrossOrigin {
			if err := corsCheckResponse(docOrigin, r.Credentialed, resp.Header); err != nil {
				return xhrResult{err: err}
			}
		}
		return xhrResult{
			status:      resp.StatusCode,
			statusText:  statusTextFromResponse(resp),
			responseURL: currentURL.String(),
			headers:     resp.Header.Clone(),
			body:        data,
		}
	}
}

func corsCloneHeaders(h http.Header) http.Header {
	if h == nil {
		return make(http.Header)
	}
	return h.Clone()
}

func corsNoRedirectClient(base *http.Client) *http.Client {
	client := *base
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &client
}

func corsRedirectStatus(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	default:
		return false
	}
}

func corsErrorResult(ctx context.Context, err error) xhrResult {
	return xhrResult{
		err:      err,
		timedOut: errors.Is(ctx.Err(), context.DeadlineExceeded),
	}
}
