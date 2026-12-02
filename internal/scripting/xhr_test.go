package scripting

import (
	"net/http"
	"net/url"
	"testing"
)

func TestResolveXHRURL(t *testing.T) {
	base, _ := url.Parse("https://example.com/dir/page.html")

	u, err := resolveXHRURL(base, "/api/data?x=1")
	if err != nil {
		t.Fatalf("resolve relative: %v", err)
	}
	if got, want := u.String(), "https://example.com/api/data?x=1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	u, err = resolveXHRURL(nil, "http://127.0.0.1:8080/ping")
	if err != nil {
		t.Fatalf("resolve absolute: %v", err)
	}
	if got, want := u.String(), "http://127.0.0.1:8080/ping"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	fileBase, _ := url.Parse("file:///tmp/index.html")
	for _, tc := range []struct {
		base *url.URL
		raw  string
	}{
		{fileBase, "secret.txt"},
		{base, "file:///etc/passwd"},
		{base, "javascript:alert(1)"},
		{nil, "/relative/without/base"},
	} {
		if _, err := resolveXHRURL(tc.base, tc.raw); err == nil {
			t.Errorf("resolveXHRURL(%v, %q) succeeded, want error", tc.base, tc.raw)
		}
	}
}

func TestNormalizeXHRMethod(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"get", "GET"},
		{"post", "POST"},
		{"Put", "PUT"},
		{"delete", "DELETE"},
		{"head", "HEAD"},
		{"options", "OPTIONS"},
		{"PATCH", "PATCH"},
	} {
		got, err := normalizeXHRMethod(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("normalizeXHRMethod(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "CONNECT", "trace", "TRACK", "GET POST", "BAD\r\n"} {
		if _, err := normalizeXHRMethod(bad); err == nil {
			t.Errorf("normalizeXHRMethod(%q) succeeded, want error", bad)
		}
	}
}

func TestForbiddenRequestHeaders(t *testing.T) {
	for _, h := range []string{"Host", "Cookie", "Origin", "Referer", "Sec-Fetch-Mode", "Proxy-Authorization"} {
		if !isForbiddenRequestHeader(h) {
			t.Errorf("isForbiddenRequestHeader(%q) = false, want true", h)
		}
	}
	for _, h := range []string{"Content-Type", "X-Requested-With", "Authorization", "Accept"} {
		if isForbiddenRequestHeader(h) {
			t.Errorf("isForbiddenRequestHeader(%q) = true, want false", h)
		}
	}
}

func TestFormatResponseHeaders(t *testing.T) {
	h := http.Header{
		"Content-Type": {"application/json"},
		"X-Multi":      {"a", "b"},
		"Set-Cookie":   {"sid=secret"},
	}
	got := formatResponseHeaders(h)
	want := "content-type: application/json\r\nx-multi: a, b\r\n"
	if got != want {
		t.Errorf("formatResponseHeaders =\n%q\nwant\n%q", got, want)
	}
	if v, ok := lookupResponseHeader(h, "content-type"); !ok || v != "application/json" {
		t.Errorf("lookupResponseHeader(content-type) = (%q, %v)", v, ok)
	}
	if _, ok := lookupResponseHeader(h, "Set-Cookie"); ok {
		t.Errorf("lookupResponseHeader(Set-Cookie) exposed cookie")
	}
}
