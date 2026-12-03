package scripting

import (
	"net/http"
	"net/url"
	"testing"
)

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestCORSSameOrigin(t *testing.T) {
	doc := mustParseURL(t, "https://example.com/dir/page.html")
	for _, tc := range []struct {
		target string
		want   bool
	}{
		{"https://example.com/api", true},
		{"https://example.com:443/api", true}, // default port is not part of the origin
		{"http://example.com/api", false},
		{"https://other.example/api", false},
		{"https://example.com:8443/api", false},
		{"https://sub.example.com/api", false},
	} {
		if got := corsSameOrigin(doc, mustParseURL(t, tc.target)); got != tc.want {
			t.Errorf("corsSameOrigin(doc, %q) = %v, want %v", tc.target, got, tc.want)
		}
	}
	// A file: document has an opaque origin: nothing is same-origin.
	fileDoc := mustParseURL(t, "file:///tmp/page.html")
	if corsSameOrigin(fileDoc, mustParseURL(t, "file:///tmp/other.html")) {
		t.Error("file: origins must never be same-origin")
	}
	if got := corsSerializedOrigin(fileDoc); got != "null" {
		t.Errorf("corsSerializedOrigin(file) = %q, want %q", got, "null")
	}
	if got := corsSerializedOrigin(doc); got != "https://example.com" {
		t.Errorf("corsSerializedOrigin(doc) = %q", got)
	}
}

func TestCORSIsSimpleRequest(t *testing.T) {
	for _, tc := range []struct {
		method  string
		headers http.Header
		want    bool
	}{
		{"GET", nil, true},
		{"HEAD", http.Header{"Accept": {"text/html"}}, true},
		{"POST", http.Header{"Content-Type": {"text/plain"}}, true},
		{"POST", http.Header{"Content-Type": {"text/plain; charset=utf-8"}}, true},
		{"POST", http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, true},
		{"POST", http.Header{"User-Agent": {"asagao"}}, true}, // engine-set header
		{"POST", http.Header{"Content-Type": {"application/json"}}, false},
		{"PUT", nil, false},
		{"DELETE", nil, false},
		{"GET", http.Header{"X-Custom": {"1"}}, false},
		{"GET", http.Header{"Authorization": {"Bearer x"}}, false},
	} {
		if got := corsIsSimpleRequest(tc.method, tc.headers); got != tc.want {
			t.Errorf("corsIsSimpleRequest(%q, %v) = %v, want %v", tc.method, tc.headers, got, tc.want)
		}
	}
	got := corsNonSafelistedHeaders(http.Header{
		"X-B":          {"1"},
		"X-A":          {"1"},
		"Content-Type": {"application/json"},
		"Accept":       {"*/*"},
		"User-Agent":   {"asagao"},
	})
	want := []string{"content-type", "x-a", "x-b"}
	if len(got) != len(want) {
		t.Fatalf("corsNonSafelistedHeaders = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("corsNonSafelistedHeaders = %v, want %v", got, want)
		}
	}
}

func TestCORSCheckResponse(t *testing.T) {
	const origin = "https://example.com"
	hdr := func(pairs ...string) http.Header {
		h := http.Header{}
		for i := 0; i+1 < len(pairs); i += 2 {
			h.Set(pairs[i], pairs[i+1])
		}
		return h
	}
	for _, tc := range []struct {
		name         string
		credentialed bool
		headers      http.Header
		wantErr      bool
	}{
		{"exact origin", false, hdr("Access-Control-Allow-Origin", origin), false},
		{"wildcard", false, hdr("Access-Control-Allow-Origin", "*"), false},
		{"missing", false, hdr(), true},
		{"other origin", false, hdr("Access-Control-Allow-Origin", "https://other.example"), true},
		{"credentialed exact with ACAC", true, hdr(
			"Access-Control-Allow-Origin", origin,
			"Access-Control-Allow-Credentials", "true"), false},
		{"credentialed wildcard rejected", true, hdr(
			"Access-Control-Allow-Origin", "*",
			"Access-Control-Allow-Credentials", "true"), true},
		{"credentialed without ACAC", true, hdr(
			"Access-Control-Allow-Origin", origin), true},
		{"credentialed ACAC false", true, hdr(
			"Access-Control-Allow-Origin", origin,
			"Access-Control-Allow-Credentials", "false"), true},
	} {
		err := corsCheckResponse(origin, tc.credentialed, tc.headers)
		if (err != nil) != tc.wantErr {
			t.Errorf("%s: corsCheckResponse err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
}

func TestCORSCheckPreflight(t *testing.T) {
	const origin = "https://example.com"
	base := http.Header{
		"Access-Control-Allow-Origin":  {origin},
		"Access-Control-Allow-Methods": {"GET, PUT"},
		"Access-Control-Allow-Headers": {"X-Custom, Content-Type"},
	}
	if err := corsCheckPreflight(origin, false, "PUT", []string{"x-custom"}, base); err != nil {
		t.Errorf("valid preflight rejected: %v", err)
	}
	if err := corsCheckPreflight(origin, false, "DELETE", nil, base); err == nil {
		t.Error("preflight with unlisted method passed")
	}
	if err := corsCheckPreflight(origin, false, "PUT", []string{"x-other"}, base); err == nil {
		t.Error("preflight with unlisted header passed")
	}
	wild := http.Header{
		"Access-Control-Allow-Origin":  {"*"},
		"Access-Control-Allow-Methods": {"*"},
		"Access-Control-Allow-Headers": {"*"},
	}
	if err := corsCheckPreflight(origin, false, "PUT", []string{"x-custom"}, wild); err != nil {
		t.Errorf("wildcard preflight (uncredentialed) rejected: %v", err)
	}
	if err := corsCheckPreflight(origin, true, "PUT", []string{"x-custom"}, wild); err == nil {
		t.Error("wildcard preflight passed for a credentialed request")
	}
	noACAO := http.Header{
		"Access-Control-Allow-Methods": {"PUT"},
	}
	if err := corsCheckPreflight(origin, false, "PUT", nil, noACAO); err == nil {
		t.Error("preflight without Access-Control-Allow-Origin passed")
	}
}

func TestCORSCheckResponseMultipleACAO(t *testing.T) {
	const origin = "https://example.com"
	h := http.Header{"Access-Control-Allow-Origin": {origin, "*"}}
	if err := corsCheckResponse(origin, false, h); err == nil {
		t.Error("multiple Access-Control-Allow-Origin values passed the CORS check")
	}
	combined := http.Header{"Access-Control-Allow-Origin": {origin + ", *"}}
	if err := corsCheckResponse(origin, false, combined); err == nil {
		t.Error("combined Access-Control-Allow-Origin value passed the CORS check")
	}
}

func TestCORSCheckPreflightAuthorizationWildcard(t *testing.T) {
	const origin = "https://example.com"
	wild := http.Header{
		"Access-Control-Allow-Origin":  {"*"},
		"Access-Control-Allow-Methods": {"*"},
		"Access-Control-Allow-Headers": {"*"},
	}
	if err := corsCheckPreflight(origin, false, "PUT", []string{"authorization"}, wild); err == nil {
		t.Error("wildcard Access-Control-Allow-Headers covered Authorization")
	}
	explicit := http.Header{
		"Access-Control-Allow-Origin":  {"*"},
		"Access-Control-Allow-Methods": {"*"},
		"Access-Control-Allow-Headers": {"Authorization"},
	}
	if err := corsCheckPreflight(origin, false, "PUT", []string{"authorization"}, explicit); err != nil {
		t.Errorf("explicitly listed Authorization rejected: %v", err)
	}
}

func TestCORSCheckPreflightMethodCaseSensitive(t *testing.T) {
	const origin = "https://example.com"
	h := http.Header{
		"Access-Control-Allow-Origin":  {origin},
		"Access-Control-Allow-Methods": {"put"},
	}
	if err := corsCheckPreflight(origin, false, "PUT", nil, h); err == nil {
		t.Error("lowercase Access-Control-Allow-Methods entry matched PUT")
	}
}

func TestCredentialsModeAllowsCookies(t *testing.T) {
	doc, _ := url.Parse("https://example.com/page")
	same, _ := url.Parse("https://example.com/data")
	cross, _ := url.Parse("https://other.example/data")
	for _, tc := range []struct {
		mode   credentialsMode
		target *url.URL
		want   bool
	}{
		{credentialsInclude, same, true},
		{credentialsInclude, cross, true},
		{credentialsOmit, same, false},
		{credentialsOmit, cross, false},
		{credentialsSameOrigin, same, true},
		{credentialsSameOrigin, cross, false},
	} {
		if got := tc.mode.allowsCookies(doc, tc.target); got != tc.want {
			t.Errorf("mode %d allowsCookies(%s) = %v, want %v", tc.mode, tc.target, got, tc.want)
		}
	}
}
