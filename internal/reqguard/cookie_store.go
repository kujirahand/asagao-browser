package reqguard

import "context"

// Cookie-store suppression (Issue #245). The cookie-persistence
// transport in netload records every Set-Cookie header it sees into
// the on-disk store, independently of the client's cookie jar, so a
// request whose credentials mode forbids cookies (fetch with
// credentials "omit", a non-credentialed cross-origin hop, a CORS
// preflight) would still leak its response cookies into the store
// and back into the jar on the next launch. Such requests mark
// their context with SuppressCookieStore; the persistence transport
// checks CookieStoreSuppressed and skips recording. The marker
// lives here because reqguard is the request-path package shared by
// netload and scripting (scripting cannot import netload: netload
// already imports scripting).

type cookieStoreCtxKey struct{}

// SuppressCookieStore returns a context that forbids persisting the
// response's Set-Cookie headers for requests made with it.
func SuppressCookieStore(ctx context.Context) context.Context {
	return context.WithValue(ctx, cookieStoreCtxKey{}, true)
}

// CookieStoreSuppressed reports whether the request's context
// forbids persisting its response's Set-Cookie headers.
func CookieStoreSuppressed(ctx context.Context) bool {
	v, _ := ctx.Value(cookieStoreCtxKey{}).(bool)
	return v
}
