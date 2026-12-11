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
	"sort"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/privnet"
	"github.com/kujirahand/asagao-browser/internal/reqguard"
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
	// Credentials is the request's credentials mode; it decides, per
	// hop, whether the cookie jar is used at all (Issue #245).
	Credentials credentialsMode
}

// credentialsModeForFlag maps the boolean withCredentials flag of XHR
// and EventSource onto a credentials mode.
func credentialsModeForFlag(credentialed bool) credentialsMode {
	if credentialed {
		return credentialsInclude
	}
	return credentialsSameOrigin
}

// executeCORSRequest performs r like executeXHR, but enforces CORS:
// cross-origin requests carry an Origin header, non-simple requests are
// preceded by a preflight, redirects are followed manually so every
// hop's response is CORS-checked before it is exposed, and a response
// that fails the check is reported as a network error (its body never
// reaches the script). A redirect hop that lands on a new cross-origin
// destination is preflighted before the request is sent there, and an
// author Authorization header is dropped when a redirect crosses
// origins. Same-origin requests behave exactly like executeXHR, except
// that a redirect hop leaving the origin is checked.
func executeCORSRequest(ctx context.Context, client *http.Client, r corsFetchRequest) xhrResult {
	docOrigin := corsSerializedOrigin(r.Doc)

	currentURL := r.Target
	originalOrigin := newLocationParts(r.Target).Origin
	method := r.Method
	body := r.Body
	// hdrs tracks the request headers across redirect hops; when a
	// redirect drops the body, Content-Type goes with it.
	hdrs := r.Headers
	noRedirectClient := corsNoRedirectClient(client)
	// noJarClient is used for hops the credentials mode does not cover:
	// without a jar the hop neither sends cookies nor stores the
	// response's Set-Cookie headers (Issue #245).
	noJarClient := corsNoRedirectClient(client)
	noJarClient.Jar = nil
	// preflighted records the origins already cleared by a preflight,
	// so each new cross-origin destination is checked exactly once.
	preflighted := map[string]bool{}

	for hop := 0; ; hop++ {
		// Private Network Access guard (Issue #251): a public page
		// must not reach private/loopback destinations. The check
		// runs per hop so a redirect from a public host into the LAN
		// is blocked as well, and it runs before any preflight so a
		// blocked destination is never contacted at all.
		if err := privnet.Check(r.Doc, currentURL); err != nil {
			return xhrResult{err: err}
		}
		currentCrossOrigin := !corsSameOrigin(r.Doc, currentURL)
		effectiveAuth := r.HasAuth && newLocationParts(currentURL).Origin == originalOrigin
		if currentCrossOrigin && !preflighted[newLocationParts(currentURL).Origin] {
			preflighted[newLocationParts(currentURL).Origin] = true
			if corsNeedsPreflight(method, hdrs, effectiveAuth) {
				if res := corsRunPreflight(ctx, client, docOrigin, currentURL, method, hdrs, effectiveAuth, r.Credentialed); res != nil {
					return *res
				}
			}
		}

		var bodyReader io.Reader
		if len(body) > 0 {
			bodyReader = bytes.NewReader(body)
		}
		useJar := r.Credentials.allowsCookies(r.Doc, currentURL)
		reqCtx := ctx
		if !useJar {
			// The persistence transport records Set-Cookie headers
			// independently of the jar; a hop without the jar must
			// not persist them either (Issue #245).
			reqCtx = reqguard.SuppressCookieStore(ctx)
		}
		req, err := http.NewRequestWithContext(reqCtx, method, currentURL.String(), bodyReader)
		if err != nil {
			return corsErrorResult(ctx, err)
		}
		req.Header = corsCloneHeaders(hdrs)
		req.Header.Del("Origin")
		if currentCrossOrigin {
			req.Header.Set("Origin", docOrigin)
		}
		if effectiveAuth {
			req.SetBasicAuth(r.User, r.Pass)
		}

		hopClient := noRedirectClient
		if !useJar {
			hopClient = noJarClient
		}
		resp, err := hopClient.Do(req)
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
			if newLocationParts(nextURL).Origin != newLocationParts(currentURL).Origin {
				// An author Authorization header must not leak to a
				// different origin across a redirect.
				hdrs = corsCloneHeaders(hdrs)
				hdrs.Del("Authorization")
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

// corsNeedsPreflight reports whether a cross-origin request with this
// method, headers and (effective) basic-auth state is non-simple and
// therefore needs a preflight. Basic auth counts: it puts an
// Authorization header on the wire even though it is not in hdrs.
func corsNeedsPreflight(method string, hdrs http.Header, hasAuth bool) bool {
	return hasAuth || !corsIsSimpleRequest(method, hdrs)
}

// corsRunPreflight sends the OPTIONS preflight for a request to target
// and validates the response. It returns nil on success, or the failed
// xhrResult to return to the caller.
func corsRunPreflight(ctx context.Context, client *http.Client, docOrigin string, target *url.URL, method string, hdrs http.Header, hasAuth, credentialed bool) *xhrResult {
	reqHeaders := corsNonSafelistedHeaders(hdrs)
	if hasAuth {
		found := false
		for _, name := range reqHeaders {
			if name == "authorization" {
				found = true
				break
			}
		}
		if !found {
			reqHeaders = append(reqHeaders, "authorization")
			sort.Strings(reqHeaders)
		}
	}
	// A preflight never carries credentials, so its response's
	// Set-Cookie headers must not reach the persistent store either.
	req, err := http.NewRequestWithContext(reqguard.SuppressCookieStore(ctx), http.MethodOptions, target.String(), nil)
	if err != nil {
		res := corsErrorResult(ctx, err)
		return &res
	}
	req.Header.Set("Origin", docOrigin)
	req.Header.Set("Access-Control-Request-Method", method)
	if len(reqHeaders) > 0 {
		req.Header.Set("Access-Control-Request-Headers", strings.Join(reqHeaders, ", "))
	}

	// A preflight never carries credentials: drop the cookie jar.
	preflightClient := corsNoRedirectClient(client)
	preflightClient.Jar = nil
	resp, err := preflightClient.Do(req)
	if err != nil {
		res := corsErrorResult(ctx, err)
		return &res
	}
	_, readErr := io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	closeErr := resp.Body.Close()
	if readErr != nil {
		res := corsErrorResult(ctx, readErr)
		return &res
	}
	if closeErr != nil {
		res := corsErrorResult(ctx, closeErr)
		return &res
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		res := xhrResult{err: fmt.Errorf("cors: preflight returned HTTP status %d", resp.StatusCode)}
		return &res
	}
	if err := corsCheckPreflight(docOrigin, credentialed, method, reqHeaders, resp.Header); err != nil {
		res := xhrResult{err: err}
		return &res
	}
	return nil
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
